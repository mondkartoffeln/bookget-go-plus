// Package bookdir owns the mapping between a book and its manually chosen
// output folder. Choosing and persisting a name happens in one place instead
// of in every site adapter.
package bookdir

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"bookget/pkg/safefile"
	"bookget/pkg/terminal"
)

const maxNameRunes = 120

var invalidNameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f\x7f]`)

type stateFile struct {
	Version int               `json:"version"`
	Folders map[string]string `json:"folders"`
}

type Registry struct {
	mu      sync.Mutex
	root    string
	path    string
	folders map[string]string
}

func isReservedWindowsName(name string) bool {
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.ToUpper(strings.TrimRight(base, " ."))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 {
		if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
			return base[3] >= '1' && base[3] <= '9'
		}
	}
	return false
}

// SafeName returns a name that can be used as one directory component on both
// Windows and Unix. The same restrictive rules are applied on every platform so
// synchronising a library between Windows and Ubuntu does not change names.
func SafeName(input, fallback string) string {
	clean := func(s string) string {
		s = strings.TrimSpace(s)
		s = invalidNameChars.ReplaceAllString(s, "_")
		s = strings.TrimRight(s, " .")
		return s
	}
	name := clean(input)
	if name == "" || name == "." || name == ".." {
		name = clean(fallback)
	}
	if name == "" || name == "." || name == ".." {
		name = fmt.Sprintf("book_%d", time.Now().UnixNano())
	}
	if isReservedWindowsName(name) {
		name = "_" + name
	}
	runes := []rune(name)
	if len(runes) > maxNameRunes {
		name = strings.TrimRight(string(runes[:maxNameRunes]), " .")
		if name == "" {
			name = fmt.Sprintf("book_%d", time.Now().UnixNano())
		}
	}
	return name
}

// Open loads the folder registry. A corrupt registry is an error rather than
// an empty map: silently replacing it would make later runs allocate new
// folders for every cached book.
func Open(root, statePath string) (*Registry, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("下载根目录为空")
	}
	if strings.TrimSpace(statePath) == "" {
		return nil, errors.New("目录映射文件路径为空")
	}
	r := &Registry{
		root:    root,
		path:    statePath,
		folders: make(map[string]string),
	}
	data, err := os.ReadFile(statePath)
	if err == nil {
		var s stateFile
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("读取目录映射 %s 失败: %w", statePath, err)
		}
		if s.Version != 0 && s.Version != 1 {
			return nil, fmt.Errorf("目录映射 %s 的版本不受支持", statePath)
		}
		for k, v := range s.Folders {
			if v != "" {
				r.folders[k] = v
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	// The previous local fork kept {"data": {"raw-url": "folder"}} beside
	// the downloads. Import it read-only so upgrading does not lose choices.
	legacy := filepath.Join(root, ".manifest_map.json")
	if data, err := os.ReadFile(legacy); err == nil {
		var old struct {
			Data map[string]string `json:"data"`
		}
		if json.Unmarshal(data, &old) == nil {
			for k, v := range old.Data {
				if _, exists := r.folders[k]; !exists && v != "" {
					r.folders[k] = v
				}
			}
		}
	}
	return r, nil
}

func (r *Registry) saveLocked() error {
	s := stateFile{Version: 1, Folders: r.folders}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return safefile.WriteFileAtomic(r.path, data, 0600)
}

func validStoredName(name string) bool {
	return name != "" && name != "." && name != ".." &&
		filepath.Base(name) == name && filepath.IsLocal(name)
}

func (r *Registry) pathFor(name string) (string, error) {
	if !validStoredName(name) {
		return "", fmt.Errorf("不安全的文件夹名: %q", name)
	}
	rootAbs, err := filepath.Abs(r.root)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(rootAbs, name))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("文件夹不在下载根目录内: %q", name)
	}
	return target, nil
}

func (r *Registry) nameClaimed(name, exceptKey string) bool {
	for k, v := range r.folders {
		if k != exceptKey && v == name {
			return true
		}
	}
	target, err := r.pathFor(name)
	if err != nil {
		return true
	}
	if _, statErr := os.Stat(target); statErr == nil {
		return true
	} else {
		return !errors.Is(statErr, os.ErrNotExist)
	}
}

func (r *Registry) uniqueLocked(wanted, fallback, key string) (string, error) {
	base := SafeName(wanted, fallback)
	for i := 1; i <= 1000; i++ {
		name := base
		if i > 1 {
			suffix := fmt.Sprintf("-%02d", i)
			runes := []rune(base)
			room := maxNameRunes - utf8.RuneCountInString(suffix)
			if len(runes) > room {
				runes = runes[:room]
			}
			name = strings.TrimRight(string(runes), " .") + suffix
		}
		if !r.nameClaimed(name, key) {
			return name, nil
		}
	}
	return "", fmt.Errorf("无法为 %q 找到不重名的文件夹名", wanted)
}

// Folder returns the existing mapped folder for key or allocates one. If
// interactive is true and there is no saved mapping or explicit name, it may
// ask once for a folder name. The prompt is serialised with this registry's
// lock, so concurrent workers cannot interleave prompts or lose map updates.
func (r *Registry) Folder(key, requested, fallback, prompt string, interactive bool) (string, error) {
	if strings.TrimSpace(key) == "" {
		return "", errors.New("书籍映射键为空")
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if old, ok := r.folders[key]; ok {
		if validStoredName(old) {
			target, err := r.pathFor(old)
			if err == nil {
				if err := os.MkdirAll(target, 0755); err == nil {
					return old, nil
				}
			}
		}
		// Corrupt or unusable entry: drop it rather than returning a path that
		// could escape the download root.
		delete(r.folders, key)
	}

	wanted := strings.TrimSpace(requested)
	if wanted == "" && interactive {
		if prompt == "" {
			prompt = "请输入保存该书籍的文件夹名"
		}
		fmt.Printf("\n%s（直接回车使用默认: %s）: ", prompt, fallback)
		line, err := terminal.ReadLine("")
		if err == nil || line != "" {
			wanted = strings.TrimSpace(line)
		}
	}
	name, err := r.uniqueLocked(wanted, fallback, key)
	if err != nil {
		return "", err
	}
	target, err := r.pathFor(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(target, 0755); err != nil {
		return "", err
	}
	r.folders[key] = name
	if err := r.saveLocked(); err != nil {
		delete(r.folders, key)
		return "", fmt.Errorf("保存目录映射失败: %w", err)
	}
	return name, nil
}

func (r *Registry) Root() string { return r.root }

// The application normally has one registry created during startup. Tests use
// Open directly and never touch this package-level instance.
var shared *Registry

func Init(root, statePath string) error {
	r, err := Open(root, statePath)
	if err != nil {
		return err
	}
	shared = r
	return nil
}

// ResolveFolder is the adapter-facing wrapper around the process registry.
func ResolveFolder(key, requested, fallback, prompt string, interactive bool) (string, error) {
	if shared == nil {
		return "", errors.New("目录映射尚未初始化")
	}
	return shared.Folder(key, requested, fallback, prompt, interactive)
}

func Root() string {
	if shared == nil {
		return ""
	}
	return shared.root
}
