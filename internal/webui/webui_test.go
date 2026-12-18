package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBuildCLIArgs(t *testing.T) {
	got := buildCLIArgs("https://example.test/book", " 我的 书 ", "iiif", `D:\书库`)
	want := []string{"--non-interactive", "--no-update-check", "--dir", `D:\书库`, "--name", "我的 书", "--downloader_mode", "2", "--dzi=false", "https://example.test/book"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
	got = buildCLIArgs("https://example.test", "", "auto", "/tmp/books")
	if strings.Contains(strings.Join(got, " "), "--name") || strings.Contains(strings.Join(got, " "), "--dzi=false") {
		t.Fatalf("auto mode got unexpected options: %#v", got)
	}
}

func TestValidateDownloadURL(t *testing.T) {
	for _, raw := range []string{
		"https://www.e-rara.ch/zuz/id/2109411",
		"http://127.0.0.1:8080/book",
	} {
		if _, err := validateDownloadURL(raw); err != nil {
			t.Errorf("valid URL %q rejected: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "not a url", "ftp://example.test/book", "https://example.test/a b", "file:///c:/secret"} {
		if _, err := validateDownloadURL(raw); err == nil {
			t.Errorf("bad URL %q accepted", raw)
		}
	}
}

func TestReadLogLines(t *testing.T) {
	input := "\x1b[2K下载 1/2\r下载 2/2\n\n\x1b[31m错误\x1b[0m\r\nplain \t line\n"
	var lines []string
	readLogLines(strings.NewReader(input), func(line string) { lines = append(lines, line) })
	want := []string{"下载 1/2", "下载 2/2", "错误", "plain   line"}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines = %#v, want %#v", lines, want)
	}
}

func TestServerLocalOriginGuardAndAssets(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("USERPROFILE", filepath.Join(tmp, "home"))
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("BOOKGET_DIR", "")
	server, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	response, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	home, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || !bytes.Contains(home, []byte("bookget")) || bytes.Contains(home, []byte("请从 bookget-ui.exe 启动界面")) {
		t.Fatalf("home page unavailable or still shows the old token dead-end: status=%d", response.StatusCode)
	}

	response, err = http.Get(ts.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	var state StateResponse
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || state.Platform == "" || len(state.Tasks) != 0 {
		t.Fatalf("unexpected state: status=%d %+v", response.StatusCode, state)
	}

	// A browser request from another site must not be able to stop the UI.
	request, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/shutdown", strings.NewReader("{}"))
	request.Header.Set("Origin", "https://evil.example")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site POST status = %d, want 403", response.StatusCode)
	}

	// DNS rebinding uses a non-loopback Host header even though it reaches
	// 127.0.0.1. It must not be treated as a trusted local UI.
	request, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/state", nil)
	request.Host = "evil.example"
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("non-loopback Host status = %d, want 403", response.StatusCode)
	}

	// Same-origin requests work without any token and survive a page reload.
	request, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/tasks/clear", strings.NewReader("{}"))
	request.Header.Set("Origin", ts.URL)
	request.Header.Set("Sec-Fetch-Site", "same-origin")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("same-origin POST status = %d, want 200", response.StatusCode)
	}

	for _, name := range []string{"app.css", "app.js"} {
		response, err := http.Get(ts.URL + "/assets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK || len(data) < 100 {
			t.Fatalf("asset %s: status=%d bytes=%d", name, response.StatusCode, len(data))
		}
	}
}

func TestScanLibrary(t *testing.T) {
	root := t.TempDir()
	book := filepath.Join(root, "天球运行论")
	if err := os.MkdirAll(filepath.Join(book, "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(book, "001.jpg"), bytes.Repeat([]byte("a"), 100))
	write(filepath.Join(book, "nested", "002.jpg"), bytes.Repeat([]byte("b"), 200))
	write(filepath.Join(book, "notes.txt"), []byte("not a book asset"))
	write(filepath.Join(root, "single.pdf"), bytes.Repeat([]byte("p"), 300))
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(root, ".cache", "x.jpg"), []byte("x"))
	// Give the single file a newer timestamp so ordering is deterministic.
	future := time.Now().Add(time.Minute)
	_ = os.Chtimes(filepath.Join(root, "single.pdf"), future, future)

	lib := scanLibrary(root)
	if lib.Total != 2 || len(lib.Books) != 2 {
		t.Fatalf("library = %+v", lib)
	}
	if lib.Books[0].Name != "single.pdf" || lib.Books[0].Kind != "file" {
		t.Fatalf("first book = %+v", lib.Books[0])
	}
	var folder *Book
	for i := range lib.Books {
		if lib.Books[i].Kind == "folder" {
			folder = &lib.Books[i]
		}
	}
	if folder == nil || folder.Name != "天球运行论" || folder.Files != 3 || folder.Size != 316 {
		t.Fatalf("folder summary = %+v", folder)
	}
	if lib.TotalSize != 616 {
		t.Fatalf("totalSize = %d, want 616", lib.TotalSize)
	}
}

func TestFolderAPI(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "子目录"), 0755); err != nil {
		t.Fatal(err)
	}
	server, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	response, err := http.Get(ts.URL + "/api/folders?path=" + url.QueryEscape(root))
	if err != nil {
		t.Fatal(err)
	}
	var listing FolderListing
	if err := json.NewDecoder(response.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || listing.Path != filepath.Clean(root) || len(listing.Entries) != 1 || listing.Entries[0].Name != "子目录" {
		t.Fatalf("folder listing: status=%d %+v", response.StatusCode, listing)
	}

	body := strings.NewReader(`{"parent":` + strconv.Quote(root) + `,"name":"新目录"}`)
	request, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/folders/create", body)
	request.Header.Set("Content-Type", "application/json")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusCreated || created.Path != filepath.Join(root, "新目录") {
		t.Fatalf("create folder: status=%d %+v", response.StatusCode, created)
	}
	if info, err := os.Stat(created.Path); err != nil || !info.IsDir() {
		t.Fatalf("created directory missing: %v", err)
	}
}
