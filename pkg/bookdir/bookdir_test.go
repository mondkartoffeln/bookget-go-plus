package bookdir

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSafeNameCrossPlatform(t *testing.T) {
	cases := map[string]string{
		"卷一":            "卷一",
		"a/b:c*?":       "a_b_c__",
		"CON":           "_CON",
		"nul.txt":       "_nul.txt",
		"name. ":        "name",
		"  a<b>c|d?  ":  "a_b_c_d_",
		"COM1":          "_COM1",
		"normal folder": "normal folder",
	}
	for in, want := range cases {
		if got := SafeName(in, "fallback"); got != want {
			t.Errorf("SafeName(%q)=%q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", ".", "..", "  "} {
		got := SafeName(in, "fallback")
		if got != "fallback" {
			t.Errorf("unsafe empty name %q gave %q", in, got)
		}
	}
	if got := SafeName("..", "book"); got != "book" {
		t.Fatalf("traversal name escaped: %q", got)
	}
}

func TestFolderMappingPersistsAndCollisionsAreUnique(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(t.TempDir(), "config", "folders.json")
	r, err := Open(root, state)
	if err != nil {
		t.Fatal(err)
	}
	name, err := r.Folder("book:a", "卷一: 上", "fallback", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if name != "卷一_ 上" && name != "卷一_上" {
		// Windows's invalid ':' is replaced; a following space is preserved.
		if !strings.HasPrefix(name, "卷一") || strings.ContainsAny(name, `:\/`) {
			t.Fatalf("unsafe allocated name: %q", name)
		}
	}
	if fi, err := os.Stat(filepath.Join(root, name)); err != nil || !fi.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}

	r2, err := Open(root, state)
	if err != nil {
		t.Fatal(err)
	}
	again, err := r2.Folder("book:a", "另一个名字", "fallback", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if again != name {
		t.Fatalf("mapping did not persist: got %q, want %q", again, name)
	}

	other, err := r2.Folder("book:b", "", name, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if other == name || !strings.HasPrefix(other, name+"-") {
		t.Fatalf("collision did not get suffix: first=%q second=%q", name, other)
	}
}

func TestFolderConcurrentDoesNotLoseMappings(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(t.TempDir(), "folders.json")
	r, err := Open(root, state)
	if err != nil {
		t.Fatal(err)
	}
	const n = 24
	names := make(chan string, n)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name, err := r.Folder(fmt.Sprintf("book:%d", i), "same", "fallback", "", false)
			if err != nil {
				errs <- err
				return
			}
			names <- name
		}(i)
	}
	wg.Wait()
	close(names)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for name := range names {
		if seen[name] {
			t.Fatalf("duplicate folder allocated: %q", name)
		}
		seen[name] = true
	}
	if len(seen) != n {
		t.Fatalf("got %d names, want %d", len(seen), n)
	}
	r2, err := Open(root, state)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		got, err := r2.Folder(fmt.Sprintf("book:%d", i), "", "fallback", "", false)
		if err != nil {
			t.Fatal(err)
		}
		if !seen[got] {
			t.Fatalf("mapping for book:%d lost: %q", i, got)
		}
	}
}

func TestCorruptRegistryIsAnError(t *testing.T) {
	state := filepath.Join(t.TempDir(), "folders.json")
	if err := os.WriteFile(state, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.TempDir(), state); err == nil {
		t.Fatal("corrupt registry was silently accepted")
	}
}
