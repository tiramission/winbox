package winapi

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var getForegroundWindow = user32.NewProc("GetForegroundWindow")
var setForegroundWindow = user32.NewProc("SetForegroundWindow")

func ForegroundWindow() uintptr { value, _, _ := getForegroundWindow.Call(); return value }
func RestoreForeground(hwnd uintptr) {
	if hwnd != 0 {
		setForegroundWindow.Call(hwnd)
	}
}

func SetStartup(enabled bool) error {
	const runKey = "Software\\Microsoft\\Windows\\CurrentVersion\\Run"
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if !enabled {
		err = key.DeleteValue("WinBox")
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return key.SetStringValue("WinBox", syscall.EscapeArg(exe))
}

func HiddenProcess() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}
