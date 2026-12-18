package webui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestListFoldersOnlyShowsVisibleDirectories(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"古籍", "Beta", "alpha", ".hidden"} {
		if err := os.Mkdir(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "note.txt"), []byte("not a folder"), 0644); err != nil {
		t.Fatal(err)
	}
	listing, err := listFolders(root)
	if err != nil {
		t.Fatal(err)
	}
	if listing.Path != filepath.Clean(root) {
		t.Fatalf("path = %q, want %q", listing.Path, root)
	}
	var names []string
	for _, entry := range listing.Entries {
		names = append(names, entry.Name)
	}
	if want := []string{"alpha", "Beta", "古籍"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("entries = %#v, want %#v", names, want)
	}
	if len(listing.Crumbs) == 0 || listing.Crumbs[len(listing.Crumbs)-1].Path != listing.Path {
		t.Fatalf("unexpected crumbs: %#v", listing.Crumbs)
	}
	if len(listing.Places) == 0 || listing.Places[0].Name != "此电脑" {
		t.Fatalf("missing computer place: %#v", listing.Places)
	}
}

func TestListFoldersRootAndErrors(t *testing.T) {
	roots, err := listFolders("")
	if err != nil {
		t.Fatal(err)
	}
	if roots.Path != "" || len(roots.Crumbs) != 1 || roots.Crumbs[0].Name != "此电脑" {
		t.Fatalf("unexpected roots: %#v", roots)
	}
	if _, err := listFolders(filepath.Join(t.TempDir(), "missing-folder")); err == nil || !strings.Contains(err.Error(), "找不到") {
		t.Fatalf("missing directory error = %v", err)
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	_ = os.WriteFile(file, []byte("x"), 0644)
	if _, err := listFolders(file); err == nil || !strings.Contains(err.Error(), "不是文件夹") {
		t.Fatalf("file path error = %v", err)
	}
}

func TestCreateFolder(t *testing.T) {
	root := t.TempDir()
	created, err := createFolder(root, "新目录")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "新目录"); created != want {
		t.Fatalf("created = %q, want %q", created, want)
	}
	if info, err := os.Stat(created); err != nil || !info.IsDir() {
		t.Fatalf("created folder missing: %v", err)
	}
	if _, err := createFolder(root, "新目录"); err == nil || !strings.Contains(err.Error(), "同名") {
		t.Fatalf("existing folder error = %v", err)
	}
	if _, err := createFolder(root, "a/b"); err == nil {
		t.Fatal("a name with a path separator must be rejected")
	}
	if _, err := createFolder("", "x"); err == nil {
		t.Fatal("empty parent must be rejected")
	}
}
