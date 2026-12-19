//go:build windows

package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

type explorerWindowSearch struct {
	folder string
	hwnd   uintptr
}

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procGetCurrentThreadID       = kernel32.NewProc("GetCurrentThreadId")

	explorerWindowCallback = syscall.NewCallback(func(hwnd, statePtr uintptr) uintptr {
		const (
			cabinetWindowClass  = "CabinetWClass"
			explorerWindowClass = "ExploreWClass"
		)
		state := (*explorerWindowSearch)(unsafe.Pointer(statePtr))
		if !windows.IsWindowVisible(windows.HWND(hwnd)) {
			return 1
		}
		var className [64]uint16
		n, _ := windows.GetClassName(windows.HWND(hwnd), &className[0], int32(len(className)))
		class := syscall.UTF16ToString(className[:n])
		if class != cabinetWindowClass && class != explorerWindowClass {
			return 1
		}
		title := windowText(hwnd)
		if !explorerTitleMatches(title, state.folder) {
			return 1
		}
		state.hwnd = hwnd
		return 0
	})
)

func windowText(hwnd uintptr) string {
	var buf [512]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func explorerTitleMatches(title, folder string) bool {
	title = strings.TrimSpace(title)
	folder = strings.TrimSpace(folder)
	if title == "" || folder == "" {
		return false
	}
	if strings.EqualFold(title, folder) {
		return true
	}
	// Some Explorer versions use "<folder> - File Explorer" (localized).
	return strings.HasPrefix(strings.ToLower(title), strings.ToLower(folder)+" - ")
}

func findExplorerWindow(folder string) uintptr {
	state := explorerWindowSearch{folder: folder}
	_ = windows.EnumWindows(explorerWindowCallback, unsafe.Pointer(&state))
	return state.hwnd
}

func forceForeground(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	foreground, _, _ := procGetForegroundWindow.Call()
	if foreground == hwnd {
		return
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, windows.SW_RESTORE)
	} else {
		_, _, _ = procShowWindow.Call(hwnd, windows.SW_SHOW)
	}
	currentThread, _, _ := procGetCurrentThreadID.Call()
	foregroundThread, _, _ := procGetWindowThreadProcessID.Call(foreground, 0)
	attached := false
	if foregroundThread != 0 && foregroundThread != currentThread {
		attachResult, _, _ := procAttachThreadInput.Call(foregroundThread, currentThread, 1)
		attached = attachResult != 0
		if attached {
			defer procAttachThreadInput.Call(foregroundThread, currentThread, 0)
		}
	}
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
}

func showExplorerWindow(folder string) {
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		if hwnd := findExplorerWindow(folder); hwnd != 0 {
			forceForeground(hwnd)
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func openURL(rawURL string) error {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", rawURL).Start()
}

func openPath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		// ShellExecute registers the new Explorer window with the shell's
		// foreground handoff.  Then explicitly restore/focus the matching
		// CabinetWClass window so it is visible instead of just flashing in the
		// taskbar when the browser is in front.
		verb, err := syscall.UTF16PtrFromString("open")
		if err != nil {
			return err
		}
		file, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		if err := windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL); err != nil {
			return err
		}
		showExplorerWindow(filepath.Base(filepath.Clean(path)))
		return nil
	}
	// The file action means "show in its folder", not "open the file".
	// explorer.exe returns a non-zero exit code in some successful cases, so
	// Start (rather than Run) is the correct check here.
	if err := exec.Command("explorer.exe", "/select,", path).Start(); err != nil {
		return err
	}
	showExplorerWindow(filepath.Base(filepath.Dir(path)))
	return nil
}
