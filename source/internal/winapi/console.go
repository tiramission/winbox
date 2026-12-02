package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	getConsoleWindow     = kernel32.NewProc("GetConsoleWindow")
	getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	showWindow           = user32.NewProc("ShowWindow")
)


// HideOwnConsole hides the console window of a console-subsystem build when
// this process is the only one attached to it, as when the program is started
// from Explorer or as the elevated helper. A console shared with a terminal or
// a batch file stays visible, so development output is not lost.
func HideOwnConsole() {
	hwnd, _, _ := getConsoleWindow.Call()
	if hwnd == 0 {
		return
	}
	var pids [4]uint32
	count, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if count == 1 {
		showWindow.Call(hwnd, swHide)
	}
}
