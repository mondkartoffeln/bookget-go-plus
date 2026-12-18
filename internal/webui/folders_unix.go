//go:build !windows

package webui

import (
	"os"
	"strings"
)

func folderRoots() []FolderItem {
	return []FolderItem{{Name: "根目录", Path: "/"}}
}

func isHiddenFolder(name string, _ os.DirEntry) bool {
	return strings.HasPrefix(name, ".")
}
