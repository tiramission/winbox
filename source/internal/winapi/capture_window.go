package winapi

import (
	"image"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getAncestor     = user32.NewProc("GetAncestor")
	dwmGetWindowAtt = dwmapi.NewProc("DwmGetWindowAttribute")
	enumTopWindows  = user32.NewProc("EnumWindows")
	isWindowVisible = user32.NewProc("IsWindowVisible")
)

type atPoint struct{ X, Y int32 }
type screenRect struct{ Left, Top, Right, Bottom int32 }

const (
	gaRoot          = 2
	dwmwaBounds     = 9  // DWMWA_EXTENDED_FRAME_BOUNDS
	dwmwaCloaked    = 14 // DWMWA_CLOAKED
	wsExTransparent = 0x00000020
	wsExLayered     = 0x00080000
)

// WindowRectAt returns the bounds of the top-level window under a physical
// screen point, for the capture's window quick-pick. WinBox's own windows are
// skipped, so the selection overlay and pins never highlight themselves.
//
// The search walks the z-order with EnumWindows instead of WindowFromPoint:
// the selection overlay covers the whole screen and would answer
// WindowFromPoint first, hiding every window beneath it.
func WindowRectAt(screenPoint image.Point) (image.Rectangle, bool) {
	target := atPoint{X: int32(screenPoint.X), Y: int32(screenPoint.Y)}
	own := windows.GetCurrentProcessId()
	var found uintptr
	callback := windows.NewCallback(func(hwnd, lparam uintptr) uintptr {
		if found != 0 {
			return 0
		}
		if visible, _, _ := isWindowVisible.Call(hwnd); visible == 0 {
			return 1
		}
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
		if pid == own {
			return 1
		}
		var cloaked uint32
		if r, _, _ := dwmGetWindowAtt.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), 4); r != 0 && cloaked != 0 {
			return 1
		}
		var bounds screenRect
		if _, _, callErr := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds))); callErr != syscall.Errno(0) {
			return 1
		}
		if int(target.X) < int(bounds.Left) || int(target.X) >= int(bounds.Right) || int(target.Y) < int(bounds.Top) || int(target.Y) >= int(bounds.Bottom) {
			return 1
		}
		found = hwnd
		return 0
	})
	enumTopWindows.Call(callback, 0)
	if found == 0 {
		return image.Rectangle{}, false
	}
	if root, _, _ := getAncestor.Call(found, gaRoot); root != 0 {
		found = root
	}
	// The extended frame bounds exclude the invisible resize border that
	// GetWindowRect keeps, so the highlight matches what the user sees.
	var bounds screenRect
	if r, _, _ := dwmGetWindowAtt.Call(found, dwmwaBounds, uintptr(unsafe.Pointer(&bounds)), unsafe.Sizeof(bounds)); r == 0 {
		if _, _, callErr := getWindowRect.Call(found, uintptr(unsafe.Pointer(&bounds))); callErr != syscall.Errno(0) {
			return image.Rectangle{}, false
		}
	}
	result := image.Rect(int(bounds.Left), int(bounds.Top), int(bounds.Right), int(bounds.Bottom))
	if result.Empty() {
		return image.Rectangle{}, false
	}
	return result, true
}

// SetClickThrough makes a window transparent to the mouse, so clicks land on
// whatever is underneath it. Pins use it for their see-through mode.
func SetClickThrough(hwnd uintptr, on bool) {
	const gwlExStyle = ^uintptr(20) // GWL_EXSTYLE
	style, _, _ := getWindowLong.Call(hwnd, gwlExStyle)
	if on {
		style |= wsExTransparent | wsExLayered
	} else {
		style &^= wsExTransparent | wsExLayered
	}
	setWindowLong.Call(hwnd, gwlExStyle, style)
}
