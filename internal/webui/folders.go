package webui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FolderItem is one clickable location in the in-page directory chooser.
type FolderItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// FolderListing is a read-only view of one directory. An empty Path means the
// computer's root list (drives on Windows).
type FolderListing struct {
	Path    string       `json:"path"`
	Parent  string       `json:"parent"`
	Entries []FolderItem `json:"entries"`
	Crumbs  []FolderItem `json:"crumbs"`
	Places  []FolderItem `json:"places"`
}

func folderDisplayName(path string) string {
	cleaned := filepath.Clean(path)
	volume := filepath.VolumeName(cleaned)
	trimmed := strings.TrimRight(cleaned, string(os.PathSeparator))
	volumeTrimmed := strings.TrimRight(volume, string(os.PathSeparator))
	if trimmed == "" {
		return "根目录"
	}
	if volume != "" && strings.EqualFold(trimmed, volumeTrimmed) {
		if len(volume) == 2 && volume[1] == ':' {
			return strings.ToUpper(volume[:1]) + " 盘"
		}
		return volume
	}
	return filepath.Base(trimmed)
}

func folderParent(path string) string {
	cleaned := filepath.Clean(path)
	volume := strings.TrimRight(filepath.VolumeName(cleaned), string(os.PathSeparator))
	trimmed := strings.TrimRight(cleaned, string(os.PathSeparator))
	if trimmed == "" || (volume != "" && strings.EqualFold(trimmed, volume)) {
		return ""
	}
	parent := filepath.Dir(trimmed)
	if parent == trimmed {
		return ""
	}
	return parent
}

func folderCrumbs(path string) []FolderItem {
	var reversed []FolderItem
	for current := filepath.Clean(path); ; {
		reversed = append(reversed, FolderItem{Name: folderDisplayName(current), Path: current})
		parent := folderParent(current)
		if parent == "" {
			break
		}
		current = parent
	}
	crumbs := make([]FolderItem, len(reversed))
	for i := range reversed {
		crumbs[i] = reversed[len(reversed)-1-i]
	}
	return crumbs
}

func folderPlaces() []FolderItem {
	places := []FolderItem{{Name: "此电脑", Path: ""}}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return places
	}
	add := func(name, path string) {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			places = append(places, FolderItem{Name: name, Path: path})
		}
	}
	add("个人目录", home)
	add("下载", filepath.Join(home, "Downloads"))
	add("桌面", filepath.Join(home, "Desktop"))
	add("文档", filepath.Join(home, "Documents"))
	return places
}

func listFolders(rawPath string) (FolderListing, error) {
	rawPath = strings.TrimSpace(rawPath)
	listing := FolderListing{Places: folderPlaces(), Entries: []FolderItem{}, Crumbs: []FolderItem{}}
	if rawPath == "" {
		listing.Crumbs = []FolderItem{{Name: "此电脑", Path: ""}}
		roots := folderRoots()
		if len(roots) == 0 {
			return listing, errors.New("找不到可访问的磁盘")
		}
		listing.Entries = roots
		return listing, nil
	}
	absolute, err := filepath.Abs(rawPath)
	if err != nil {
		return listing, errors.New("这个路径无效，请重新选择")
	}
	info, err := os.Stat(absolute)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return listing, errors.New("找不到这个文件夹，请换一个位置")
		}
		if errors.Is(err, os.ErrPermission) {
			return listing, errors.New("没有权限查看这个文件夹")
		}
		return listing, fmt.Errorf("无法查看这个文件夹：%w", err)
	}
	if !info.IsDir() {
		return listing, errors.New("这个位置不是文件夹")
	}
	dirEntries, err := os.ReadDir(absolute)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return listing, errors.New("没有权限查看这个文件夹")
		}
		return listing, fmt.Errorf("无法读取这个文件夹：%w", err)
	}
	for _, entry := range dirEntries {
		if !entry.IsDir() || isHiddenFolder(entry.Name(), entry) {
			continue
		}
		listing.Entries = append(listing.Entries, FolderItem{
			Name: entry.Name(),
			Path: filepath.Join(absolute, entry.Name()),
		})
	}
	sort.SliceStable(listing.Entries, func(i, j int) bool {
		return strings.ToLower(listing.Entries[i].Name) < strings.ToLower(listing.Entries[j].Name)
	})
	listing.Path = absolute
	listing.Parent = folderParent(absolute)
	listing.Crumbs = folderCrumbs(absolute)
	return listing, nil
}

func createFolder(parent, name string) (string, error) {
	parent = strings.TrimSpace(parent)
	if parent == "" {
		return "", errors.New("请先进入一个磁盘或文件夹")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("请输入新文件夹名称")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `<>:"/\|?*`) || strings.HasSuffix(name, ".") {
		return "", errors.New("文件夹名称包含不能使用的字符")
	}
	absolute, err := filepath.Abs(parent)
	if err != nil {
		return "", errors.New("当前路径无效，请重新选择")
	}
	info, err := os.Stat(absolute)
	if err != nil || !info.IsDir() {
		return "", errors.New("当前文件夹不存在，请重新选择")
	}
	target := filepath.Join(absolute, name)
	if _, err := os.Stat(target); err == nil {
		return "", errors.New("这里已经有同名文件夹")
	}
	if err := os.Mkdir(target, 0755); err != nil {
		return "", fmt.Errorf("新建文件夹失败：%w", err)
	}
	return target, nil
}
