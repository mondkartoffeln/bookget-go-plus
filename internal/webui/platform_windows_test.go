//go:build windows

package webui

import "testing"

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
