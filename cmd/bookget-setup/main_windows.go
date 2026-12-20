//go:build windows && release

package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	setupVersion   = "0.1.10"
	appDisplayName = "Bookget GO+"
	shortcutName   = "Bookget GO+.lnk"

	mbYesNoCancel   = 0x00000003
	mbOK            = 0x00000000
	mbIconQuestion  = 0x00000020
	mbIconError     = 0x00000010
	mbSetForeground = 0x00010000
	idYes           = 6
	idNo            = 7
	idCancel        = 2
	createNoWindow  = 0x08000000
)

// The payload directory is populated by scripts/build-windows-release.ps1
// immediately before building with -tags release, then removed again.
//
//go:embed payload/bookget-ui.exe
var uiPayload []byte

//go:embed payload/bookget.exe
var cliPayload []byte

//go:embed payload/bookget.ico
var iconPayload []byte

var user32 = syscall.NewLazyDLL("user32.dll")
var procMessageBoxW = user32.NewProc("MessageBoxW")

func messageBox(text, title string, flags uint32) int {
	textPtr, _ := syscall.UTF16PtrFromString(text)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	ret, _, _ := procMessageBoxW.Call(
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		uintptr(flags),
	)
	return int(ret)
}

func defaultInstallDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("找不到 LOCALAPPDATA，无法确定当前用户的程序目录")
	}
	return filepath.Join(base, "Programs", "BookgetGOPlus"), nil
}

// knownFolder asks Windows for the real Desktop/Programs path, including
// redirects such as OneDrive Desktop. If PowerShell is unavailable, fall back
// to the conventional paths under USERPROFILE/APPDATA.
func knownFolder(name string) string {
	script := "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; [Environment]::GetFolderPath('" + name + "')"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if out, err := cmd.Output(); err == nil {
		if path := strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")); path != "" {
			return path
		}
	}
	if name == "Desktop" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Desktop")
		}
	}
	return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs")
}

func checkReplaceable(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("%s 正在被占用（可能界面还在运行），请先在设置中退出界面服务再重试", filepath.Base(path))
	}
	return f.Close()
}

func replaceFile(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".new-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 20; attempt++ {
		if renameErr = os.Rename(tmpName, target); renameErr == nil {
			cleanup = false
			return nil
		}
		// Windows can keep the old image mapped for a moment after the UI
		// process exits. Retry briefly instead of failing an otherwise valid
		// upgrade when someone closes the old UI just before running Setup.
		time.Sleep(150 * time.Millisecond)
	}
	return fmt.Errorf("替换 %s 失败: %w", filepath.Base(target), renameErr)
}

func makeShortcut(link, target, workDir, icon string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		return err
	}
	script := `$ErrorActionPreference='Stop'
$shell=New-Object -ComObject WScript.Shell
$s=$shell.CreateShortcut($env:BOOKGET_LINK)
$s.TargetPath=$env:BOOKGET_TARGET
$s.WorkingDirectory=$env:BOOKGET_WORKDIR
$s.IconLocation=$env:BOOKGET_ICON
$s.Description=$env:BOOKGET_DESC
$s.WindowStyle=1
$s.Save()`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.Env = append(os.Environ(),
		"BOOKGET_LINK="+link,
		"BOOKGET_TARGET="+target,
		"BOOKGET_WORKDIR="+workDir,
		"BOOKGET_ICON="+icon+",0",
		"BOOKGET_DESC="+appDisplayName+" 书库下载台",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("创建快捷方式失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func install(installDir, desktopDir, startMenuDir string, desktopIcon bool) error {
	uiTarget := filepath.Join(installDir, "bookget-ui.exe")
	cliTarget := filepath.Join(installDir, "bookget.exe")
	iconTarget := filepath.Join(installDir, "bookget.ico")

	// Check locks before replacing anything, so an upgrade cannot leave a
	// half-new installation behind.
	for _, target := range []string{uiTarget, cliTarget, iconTarget} {
		if err := checkReplaceable(target); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(installDir, 0755); err != nil {
		return err
	}
	if err := replaceFile(uiTarget, uiPayload); err != nil {
		return err
	}
	if err := replaceFile(cliTarget, cliPayload); err != nil {
		return err
	}
	if err := replaceFile(iconTarget, iconPayload); err != nil {
		return err
	}

	startLink := filepath.Join(startMenuDir, shortcutName)
	if err := makeShortcut(startLink, uiTarget, installDir, iconTarget); err != nil {
		return err
	}
	if desktopIcon {
		desktopLink := filepath.Join(desktopDir, shortcutName)
		if err := makeShortcut(desktopLink, uiTarget, installDir, iconTarget); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	silent := flag.Bool("silent", false, "不显示询问框，供自动化安装测试使用")
	desktopChoice := flag.String("desktop", "ask", "silent 模式下是否创建桌面图标: yes 或 no")
	installDirFlag := flag.String("install-dir", "", "安装目录（默认当前用户的 LocalAppData）")
	desktopDirFlag := flag.String("desktop-dir", "", "桌面目录（默认由 Windows 的已知文件夹决定）")
	startMenuDirFlag := flag.String("start-menu-dir", "", "开始菜单程序目录（默认由 Windows 决定）")
	noLaunch := flag.Bool("no-launch", false, "安装后不自动启动界面（测试用）")
	showVersion := flag.Bool("version", false, "显示安装程序版本")
	flag.Parse()
	if *showVersion {
		fmt.Printf("Bookget GO+ installer %s\n", setupVersion)
		return
	}
	desktop := ""
	if *silent {
		desktop = strings.ToLower(strings.TrimSpace(*desktopChoice))
		if desktop != "yes" && desktop != "no" {
			fmt.Fprintln(os.Stderr, "--silent 模式需要 --desktop=yes 或 --desktop=no")
			os.Exit(2)
		}
	} else {
		answer := messageBox(
			"是否安装 "+appDisplayName+"？\r\n\r\n"+
				"「是」：安装，并在桌面创建图标\r\n"+
				"「否」：安装，但不在桌面创建图标\r\n"+
				"「取消」：退出安装",
			appDisplayName+" 安装",
			mbYesNoCancel|mbIconQuestion|mbSetForeground,
		)
		if answer == idCancel || (answer != idYes && answer != idNo) {
			return
		}
		if answer == idYes {
			desktop = "yes"
		} else {
			desktop = "no"
		}
	}

	installDir := strings.TrimSpace(*installDirFlag)
	if installDir == "" {
		var err error
		installDir, err = defaultInstallDir()
		if err != nil {
			if *silent {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			messageBox(err.Error(), appDisplayName+" 安装失败", mbOK|mbIconError|mbSetForeground)
			return
		}
	}
	startMenuDir := strings.TrimSpace(*startMenuDirFlag)
	if startMenuDir == "" {
		startMenuDir = knownFolder("Programs")
	}
	desktopDir := strings.TrimSpace(*desktopDirFlag)
	if desktopDir == "" && desktop == "yes" {
		desktopDir = knownFolder("Desktop")
	}

	if err := install(installDir, desktopDir, startMenuDir, desktop == "yes"); err != nil {
		if *silent {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		messageBox("安装没有完成：\r\n\r\n"+err.Error(), appDisplayName+" 安装失败", mbOK|mbIconError|mbSetForeground)
		return
	}
	fmt.Printf("installed %s at %s\n", appDisplayName, installDir)

	if !*noLaunch {
		uiTarget := filepath.Join(installDir, "bookget-ui.exe")
		cmd := exec.Command(uiTarget)
		cmd.Dir = installDir
		if err := cmd.Start(); err != nil {
			if *silent {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			messageBox("已经安装完成，但打开界面失败：\r\n\r\n"+err.Error(), appDisplayName, mbOK|mbIconError|mbSetForeground)
		}
	}
}
