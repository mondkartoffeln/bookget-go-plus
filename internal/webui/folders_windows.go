//go:build windows

package webui

import (
	"os"
	"strings"
	"syscall"
)

func folderRoots() []FolderItem {
	roots := make([]FolderItem, 0, 4)
	for drive := byte('A'); drive <= 'Z'; drive++ {
		root := string(drive) + `:\`
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			roots = append(roots, FolderItem{Name: string(drive) + " 盘", Path: root})
		}
	}
	return roots
}

func isHiddenFolder(name string, entry os.DirEntry) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if info, err := entry.Info(); err == nil {
		if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
			return data.FileAttributes&(0x2|0x4) != 0 // hidden or system
		}
	}
	return false
}
