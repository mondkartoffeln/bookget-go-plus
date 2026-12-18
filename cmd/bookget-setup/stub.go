//go:build !release

package main

import (
	"fmt"
	"os"
)

// The real installer embeds the release binaries and is built by
// scripts/build-windows-release.ps1 with -tags release.
func main() {
	fmt.Fprintln(os.Stderr, "bookget-setup 是 Release 构建专用目标；请使用 scripts/build-windows-release.ps1。")
	os.Exit(1)
}
