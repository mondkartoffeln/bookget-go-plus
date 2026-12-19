//go:build windows

package webui

import (
	"os"
	"strings"
	"testing"
)

func TestOpenPathUsesDefaultApplicationForFiles(t *testing.T) {
	source, err := os.ReadFile("platform_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	if strings.Contains(text, "explorer.exe") || strings.Contains(text, "/select,") {
		t.Fatal("openPath must not reveal files with explorer /select; files should open in their default app")
	}
	if !strings.Contains(text, "windows.ShellExecute") {
		t.Fatal("openPath should hand targets to ShellExecute with the open verb")
	}
}

func TestExplorerTitleMatchesFolder(t *testing.T) {
	cases := []struct {
		title, folder string
		want          bool
	}{
		{"古今算學叢書第三", "古今算學叢書第三", true},
		{"古今算學叢書第三 - File Explorer", "古今算學叢書第三", true},
		{"古今算學叢書第三 - 文件资源管理器", "古今算學叢書第三", true},
		{"other folder", "古今算學叢書第三", false},
		{"", "古今算學叢書第三", false},
		{"古今算學叢書第三", "", false},
	}
	for _, tc := range cases {
		if got := explorerTitleMatches(tc.title, tc.folder); got != tc.want {
			t.Errorf("explorerTitleMatches(%q, %q) = %v, want %v", tc.title, tc.folder, got, tc.want)
		}
	}
}
