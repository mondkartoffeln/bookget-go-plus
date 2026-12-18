//go:build !windows

package webui

import (
	"errors"
	"os/exec"
)

func configureCommand(cmd *exec.Cmd) {}

func openURL(rawURL string) error {
	return exec.Command("xdg-open", rawURL).Start()
}

func openPath(path string) error {
	return exec.Command("xdg-open", path).Start()
}

func pickDirectory(string) (string, error) {
	return "", errors.New("目录选择器目前仅支持 Windows，请在设置中直接填写绝对路径")
}
