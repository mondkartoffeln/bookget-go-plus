//go:build windows

package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func pickDirectory(start string) (string, error) {
	const ps = `[Console]::OutputEncoding=[System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$d=New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description="选择 bookget 的下载目录"
$d.ShowNewFolderButton=$true
$d.SelectedPath=$env:BOOKGET_PICK_START
if($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK){[Console]::Out.Write($d.SelectedPath)}`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", ps)
	cmd.Env = append(os.Environ(), "BOOKGET_PICK_START="+start)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	if path := strings.TrimSpace(string(out)); path != "" {
		if abs, absErr := filepath.Abs(path); absErr == nil {
			return abs, nil
		}
		return path, nil
	}
	return "", nil
}
