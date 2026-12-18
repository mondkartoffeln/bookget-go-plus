//go:build windows

package webui

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func openURL(rawURL string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", rawURL).Start()
}

func openPath(path string) error {
	// explorer.exe returns a non-zero exit code in some successful cases, so
	// Start (rather than Run) is the correct check here.
	return exec.Command("explorer.exe", path).Start()
}
