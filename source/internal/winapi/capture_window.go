package winapi

import (
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getAncestor     = user32.NewProc("GetAncestor")
	dwmGetWindowAtt = dwmapi.NewProc("DwmGetWindowAttribute")
	enumTopWindows  = user32.NewProc("EnumWindows")
	isWindowVisible = user32.NewProc("IsWindowVisible")
)

type screenRect struct{ Left, Top, Right, Bottom int32 }

const (
	gaRoot       = 2
	dwmwaBounds  = 9  // DWMWA_EXTENDED_FRAME_BOUNDS
	dwmwaCloaked = 14 // DWMWA_CLOAKED
)

type windowPick struct {
	point image.Point
	owner uint32
	found uintptr
}

var pickTopWindow = windows.NewCallback(func(hwnd uintptr, pick *windowPick) uintptr {
	if visible, _, _ := isWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	var pid uint32
	_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid == pick.owner {
		return 1
	}
	var cloaked uint32
	if r, _, _ := dwmGetWindowAtt.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), 4); r == 0 && cloaked != 0 {
		return 1
	}
	var bounds screenRect
	if ok, _, _ := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return 1
	}
	if !pick.point.In(image.Rect(int(bounds.Left), int(bounds.Top), int(bounds.Right), int(bounds.Bottom))) {
		return 1
	}
	pick.found = hwnd
	return 0
})

// WindowRectAt walks the top-level z-order at a physical screen point,
// skipping WinBox windows so the capture overlay cannot hide the target.
func WindowRectAt(screenPoint image.Point) (image.Rectangle, bool) {
	pick := windowPick{point: screenPoint, owner: windows.GetCurrentProcessId()}
	enumTopWindows.Call(pickTopWindow, uintptr(unsafe.Pointer(&pick)))
	found := pick.found
	if found == 0 {
		return image.Rectangle{}, false
	}
	if root, _, _ := getAncestor.Call(found, gaRoot); root != 0 {
		found = root
	}
	// The extended frame bounds exclude the invisible resize border that
	// GetWindowRect keeps, so the highlight matches what the user sees.
	var bounds screenRect
	if r, _, _ := dwmGetWindowAtt.Call(found, dwmwaBounds, uintptr(unsafe.Pointer(&bounds)), unsafe.Sizeof(bounds)); r != 0 {
		if ok, _, _ := getWindowRect.Call(found, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
			return image.Rectangle{}, false
		}
	}
	result := image.Rect(int(bounds.Left), int(bounds.Top), int(bounds.Right), int(bounds.Bottom))
	if result.Empty() {
		return image.Rectangle{}, false
	}
	return result, true
}
