//go:build !windows

package webui

import (
	"os/exec"
)

func configureCommand(cmd *exec.Cmd) {}

func openURL(rawURL string) error {
	return exec.Command("xdg-open", rawURL).Start()
}

func openPath(path string) error {
	return exec.Command("xdg-open", path).Start()
}
