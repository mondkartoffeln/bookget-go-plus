package webui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"bookget/pkg/safefile"
	"bookget/pkg/userconfig"
)

//go:embed web/*
var webAssets embed.FS

const cookieName = "bookget_ui_session"

type Options struct {
	CLIPath string
	Version string
	Token   string
}

type Server struct {
	token         string
	version       string
	cliPath       string
	tasks         *TaskManager
	shutdown      chan struct{}
	shutdownOnce  sync.Once
	configPath    string
	configDir     string
	configWarning string
	envOverride   bool

	mu          sync.RWMutex
	downloadDir string
}

type TaskCounts struct {
	Total     int `json:"total"`
	Running   int `json:"running"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
	Stopped   int `json:"stopped"`
}

type StateResponse struct {
	Version      string     `json:"version"`
	Platform     string     `json:"platform"`
	DownloadDir  string     `json:"downloadDir"`
	DefaultDir   string     `json:"defaultDir"`
	ConfigPath   string     `json:"configPath,omitempty"`
	ConfigDir    string     `json:"configDir,omitempty"`
	ConfigError  string     `json:"configError,omitempty"`
	EnvOverride  bool       `json:"envOverride"`
	CLIPath      string     `json:"cliPath"`
	CLIReady     bool       `json:"cliReady"`
	Tasks        []TaskView `json:"tasks"`
	Counts       TaskCounts `json:"counts"`
	Running      int        `json:"running"`
	ShutdownNote string     `json:"shutdownNote,omitempty"`
}

type Book struct {
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	Size    int64     `json:"size"`
	Files   int       `json:"files"`
	ModTime time.Time `json:"modTime"`
}

type LibraryResponse struct {
	Root       string `json:"root"`
	Books      []Book `json:"books"`
	Total      int    `json:"total"`
	Shown      int    `json:"shown"`
	TotalSize  int64  `json:"totalSize"`
	ScanMillis int64  `json:"scanMillis"`
}

func New(opts Options) (*Server, error) {
	token := opts.Token
	if token == "" {
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return nil, err
		}
		token = hex.EncodeToString(raw[:])
	}
	version := opts.Version
	if version == "" {
		version = "0.1.0"
	}
	s := &Server{
		token:    token,
		version:  version,
		shutdown: make(chan struct{}),
	}
	s.cliPath = findCLI(opts.CLIPath)
	s.tasks = NewTaskManager(s.cliPath)

	dir, err := userconfig.Dir()
	if err == nil {
		s.configDir = dir
	}
	if path, err := userconfig.Path(); err == nil {
		s.configPath = path
	}
	cfg, found, loadErr := userconfig.Load()
	s.downloadDir = userconfig.DefaultDownloadDir()
	if loadErr != nil {
		s.configWarning = "个人设置无法读取，界面暂时使用默认下载目录"
	} else if found && strings.TrimSpace(cfg.DownloadDir) != "" {
		s.downloadDir = strings.TrimSpace(cfg.DownloadDir)
	}
	if envDir := strings.TrimSpace(os.Getenv("BOOKGET_DIR")); envDir != "" {
		if abs, err := filepath.Abs(envDir); err == nil {
			s.downloadDir = abs
		} else {
			s.downloadDir = envDir
		}
		s.envOverride = true
	}
	return s, nil
}

func (s *Server) Token() string { return s.token }

// OpenURL opens a local or web address with the platform's URL handler.
func OpenURL(rawURL string) error { return openURL(rawURL) }

func (s *Server) ShutdownRequested() <-chan struct{} { return s.shutdown }

// Close stops child CLI processes owned by this UI session.
func (s *Server) Close() {
	if s.tasks != nil {
		s.tasks.StopAll()
	}
}

func findCLI(explicit string) string {
	check := func(path string) string {
		if path == "" {
			return ""
		}
		fi, err := os.Stat(path)
		if err == nil && !fi.IsDir() {
			if abs, err := filepath.Abs(path); err == nil {
				return abs
			}
			return path
		}
		return ""
	}
	if p := check(explicit); p != "" {
		return p
	}
	if p := check(os.Getenv("BOOKGET_CLI")); p != "" {
		return p
	}
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	names := []string{"bookget.exe", "bookget"}
	if runtime.GOOS != "windows" {
		names = []string{"bookget-linux", "bookget"}
	}
	for _, dir := range dirs {
		for _, name := range names {
			if p := check(filepath.Join(dir, name)); p != "" {
				return p
			}
		}
		if p := check(filepath.Join(dir, "dist", "windows-amd64", "bookget.exe")); p != "" {
			return p
		}
		if p := check(filepath.Join(dir, "dist", "linux-amd64", "bookget-linux")); p != "" {
			return p
		}
	}
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func (s *Server) Handler() http.Handler {
	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(sub))))
	mux.HandleFunc("/api/", s.requireToken(s.handleAPI))
	mux.HandleFunc("/", s.handleRoot)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.Method != http.MethodGet && r.Method != http.MethodPost && r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodGet {
			h.Set("Cache-Control", "no-store")
		} else {
			h.Set("Cache-Control", "no-store")
		}
		mux.ServeHTTP(w, r)
	})
}

func secureEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Server) authorized(r *http.Request) bool {
	if secureEqual(r.Header.Get("X-Bookget-Token"), s.token) {
		return true
	}
	c, err := r.Cookie(cookieName)
	return err == nil && secureEqual(c.Value, s.token)
}

func (s *Server) requireToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			apiError(w, http.StatusUnauthorized, "界面会话已失效，请重新启动 bookget-ui")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if supplied := r.URL.Query().Get("token"); supplied != "" {
		if !secureEqual(supplied, s.token) {
			http.Error(w, "无效的界面会话", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     cookieName,
			Value:    s.token,
			Path:     "/",
			MaxAge:   12 * 60 * 60,
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if !s.authorized(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><title>bookget GO+</title><body><h2>请从 bookget-ui.exe 启动界面</h2><p>打开界面会生成一次性入口地址。直接访问这个地址无法取得下载权限。</p></body>`)
		return
	}
	index, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "界面资源缺失", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(index)
}

func apiError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(r *http.Request, out any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 64*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return errors.New("请求格式不正确")
	}
	return nil
}

func (s *Server) downloadDirectory() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.downloadDir
}

func (s *Server) state() StateResponse {
	views := s.tasks.Snapshot()
	s.mu.RLock()
	downloadDir := s.downloadDir
	configWarning := s.configWarning
	s.mu.RUnlock()
	var counts TaskCounts
	counts.Total = len(views)
	for _, t := range views {
		switch t.Status {
		case TaskRunning:
			counts.Running++
		case TaskCompleted:
			counts.Completed++
		case TaskFailed:
			counts.Failed++
		case TaskStopped:
			counts.Stopped++
		}
	}
	return StateResponse{
		Version:     s.version,
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		DownloadDir: downloadDir,
		DefaultDir:  userconfig.DefaultDownloadDir(),
		ConfigPath:  s.configPath,
		ConfigDir:   s.configDir,
		ConfigError: configWarning,
		EnvOverride: s.envOverride,
		CLIPath:     s.cliPath,
		CLIReady:    s.cliPath != "",
		Tasks:       views,
		Counts:      counts,
		Running:     counts.Running,
	}
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/api/state" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.state())
	case path == "/api/download" && r.Method == http.MethodPost:
		s.handleDownload(w, r)
	case path == "/api/tasks/clear" && r.Method == http.MethodPost:
		removed := s.tasks.ClearFinished()
		writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
	case strings.HasPrefix(path, "/api/tasks/") && strings.HasSuffix(path, "/stop") && r.Method == http.MethodPost:
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/tasks/"), "/stop")
		if err := s.tasks.Stop(id); err != nil {
			apiError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case strings.HasPrefix(path, "/api/tasks/") && r.Method == http.MethodGet:
		id := strings.TrimPrefix(path, "/api/tasks/")
		detail, ok := s.tasks.Get(id)
		if !ok {
			apiError(w, http.StatusNotFound, "找不到这个下载任务")
			return
		}
		writeJSON(w, http.StatusOK, detail)
	case path == "/api/library" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.library())
	case path == "/api/library/open" && r.Method == http.MethodPost:
		s.handleOpen(w, r)
	case path == "/api/settings" && r.Method == http.MethodPost:
		s.handleSettings(w, r)
	case path == "/api/pick-directory" && r.Method == http.MethodPost:
		path, err := pickDirectory(s.downloadDirectory())
		if err != nil {
			apiError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": path})
	case path == "/api/shutdown" && r.Method == http.MethodPost:
		s.shutdownOnce.Do(func() { close(s.shutdown) })
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		apiError(w, http.StatusNotFound, "接口不存在")
	}
}

type downloadRequest struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	Mode string `json:"mode"`
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	var req downloadRequest
	if err := decodeJSON(r, &req); err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Mode == "" {
		req.Mode = "auto"
	}
	view, err := s.tasks.Start(req.URL, req.Name, req.Mode, s.downloadDirectory())
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"task": view})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if s.envOverride {
		apiError(w, http.StatusConflict, "环境变量 BOOKGET_DIR 正在指定下载目录。请取消它后，再从界面保存设置。")
		return
	}
	var req struct {
		DownloadDir string `json:"downloadDir"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	dir, err := normalizeDirectory(req.DownloadDir)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := safefile.EnsureWritableDir(dir); err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := userconfig.Save(userconfig.Config{DownloadDir: dir}); err != nil {
		apiError(w, http.StatusInternalServerError, "无法保存设置: "+err.Error())
		return
	}
	s.mu.Lock()
	s.downloadDir = dir
	s.configWarning = ""
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.state())
}

func normalizeDirectory(raw string) (string, error) {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		return "", errors.New("下载目录不能为空")
	}
	if strings.HasPrefix(dir, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, strings.TrimLeft(dir, "~\\/"))
		}
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("请填写绝对路径，例如 D:\\书库")
	}
	return filepath.Clean(dir), nil
}

func (s *Server) library() LibraryResponse {
	root := s.downloadDirectory()
	start := time.Now()
	lib := scanLibrary(root)
	lib.ScanMillis = time.Since(start).Milliseconds()
	return lib
}

func scanLibrary(root string) LibraryResponse {
	lib := LibraryResponse{Root: root, Books: make([]Book, 0)}
	entries, err := os.ReadDir(root)
	if err != nil {
		return lib
	}
	var all []Book
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(root, name)
		if entry.IsDir() {
			b := Book{Name: name, Kind: "folder", ModTime: modTimeOf(entry, full)}
			_ = filepath.WalkDir(full, func(path string, d os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return nil
				}
				if d.IsDir() {
					if path != full && strings.HasPrefix(d.Name(), ".") {
						return filepath.SkipDir
					}
					return nil
				}
				info, infoErr := d.Info()
				if infoErr != nil {
					return nil
				}
				b.Size += info.Size()
				b.Files++
				if info.ModTime().After(b.ModTime) {
					b.ModTime = info.ModTime()
				}
				return nil
			})
			all = append(all, b)
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".jpg", ".jpeg", ".png", ".gif", ".pdf", ".tif", ".tiff", ".webp":
			if fi, err := entry.Info(); err == nil {
				all = append(all, Book{Name: name, Kind: "file", Size: fi.Size(), Files: 1, ModTime: fi.ModTime()})
			}
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].ModTime.Equal(all[j].ModTime) {
			return all[i].Name < all[j].Name
		}
		return all[i].ModTime.After(all[j].ModTime)
	})
	lib.Total = len(all)
	for _, b := range all {
		lib.TotalSize += b.Size
	}
	if len(all) > 200 {
		lib.Books = all[:200]
	} else {
		lib.Books = all
	}
	lib.Shown = len(lib.Books)
	return lib
}

func modTimeOf(entry os.DirEntry, full string) time.Time {
	if info, err := entry.Info(); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}
	root := s.downloadDirectory()
	target := root
	if req.Name != "" {
		if filepath.Base(req.Name) != req.Name || !filepath.IsLocal(req.Name) {
			apiError(w, http.StatusBadRequest, "无效的文件夹名")
			return
		}
		target = filepath.Join(root, req.Name)
		if _, err := os.Stat(target); err != nil {
			apiError(w, http.StatusNotFound, "这个文件夹不存在，可能已被移动")
			return
		}
	}
	if err := openPath(target); err != nil {
		apiError(w, http.StatusInternalServerError, "无法打开目录: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ShutdownNote is a placeholder for UI copy and future cleanup instructions.
const ShutdownNote = "界面服务已退出。下载完成的内容仍保留在下载目录。"
