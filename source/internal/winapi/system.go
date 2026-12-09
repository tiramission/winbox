package winapi

import (
	"errors"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var getForegroundWindow = user32.NewProc("GetForegroundWindow")
var setForegroundWindow = user32.NewProc("SetForegroundWindow")
var getShellWindow = user32.NewProc("GetShellWindow")
var postWindowMessage = user32.NewProc("PostMessageW")
var findWindow = user32.NewProc("FindWindowW")
var enumWindows = user32.NewProc("EnumWindows")
var getClassName = user32.NewProc("GetClassNameW")

func ForegroundWindow() uintptr { value, _, _ := getForegroundWindow.Call(); return value }

func OpenWindowsSearch() error {
	return windows.ShellExecute(0, nil, windows.StringToUTF16Ptr("ms-search:"), nil, nil, windows.SW_SHOWNORMAL)
}

func CloseForegroundWindow() {
	hwnd := ForegroundWindow()
	shell, _, _ := getShellWindow.Call()
	if hwnd != 0 && hwnd != shell {
		const wmClose = 0x0010
		postWindowMessage.Call(hwnd, wmClose, 0, 0)
	}
}

func RestoreForeground(hwnd uintptr) {
	if hwnd != 0 {
		setForegroundWindow.Call(hwnd)
	}
}

// TaskbarState records a taskbar's topmost state while a screenshot overlay
// temporarily covers it.
type TaskbarState struct {
	hwnd    uintptr
	topmost bool
}

var collectTaskbars = windows.NewCallback(func(hwnd uintptr, result *[]uintptr) uintptr {
	class := make([]uint16, 128)
	n, _, _ := getClassName.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	name := windows.UTF16ToString(class[:n])
	if name == "Shell_TrayWnd" || name == "Shell_SecondaryTrayWnd" {
		*result = append(*result, hwnd)
	}
	return 1
})

// LowerTaskbars moves taskbars behind the screenshot overlays without hiding
// them. On repeated calls, original preserves each taskbar's pre-capture state.
func LowerTaskbars(original []TaskbarState) []TaskbarState {
	var handles []uintptr
	if primary, _, _ := findWindow.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Shell_TrayWnd"))), 0); primary != 0 {
		handles = append(handles, primary)
	}
	enumWindows.Call(collectTaskbars, uintptr(unsafe.Pointer(&handles)))
	states := make([]TaskbarState, 0, len(handles))
	seen := make(map[uintptr]bool, len(handles))
	for _, hwnd := range handles {
		if hwnd == 0 || seen[hwnd] {
			continue
		}
		seen[hwnd] = true
		exStyle, _, _ := getWindowLong.Call(hwnd, ^uintptr(19)) // GWL_EXSTYLE
		topmost := exStyle&0x00000008 != 0                      // WS_EX_TOPMOST
		state := TaskbarState{hwnd: hwnd, topmost: topmost}
		for _, previous := range original {
			if previous.hwnd == hwnd {
				state = previous
				break
			}
		}
		states = append(states, state)
		if topmost {
			setWindowPos.Call(hwnd, ^uintptr(1), 0, 0, 0, 0, 0x0013) // HWND_NOTOPMOST | SWP_NOACTIVATE | SWP_NOMOVE | SWP_NOSIZE
		}
	}
	return states
}

// RestoreTaskbars restores taskbars that were topmost before capture.
func RestoreTaskbars(states []TaskbarState) {
	for _, state := range states {
		if state.topmost {
			setWindowPos.Call(state.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x0013) // HWND_TOPMOST | SWP_NOACTIVATE | SWP_NOMOVE | SWP_NOSIZE
		}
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
