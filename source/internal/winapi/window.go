package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	dwmapi                = windows.NewLazySystemDLL("dwmapi.dll")
	dwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmcpRound                  = 2
	dwmColorNone                = 0xFFFFFFFE
)

// roundWindow asks DWM for Windows 11's rounded corners and removes the
// accent border so only the window background shows at the edges.
func RoundWindow(hwnd uintptr) {
	preference := int32(dwmcpRound)
	dwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&preference)), 4)
	border := uint32(dwmColorNone)
	dwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&border)), 4)
}

// hideSystemChrome turns a window into a plain popup: no caption, no window
// buttons, no menu, so only the drawn content remains. It keeps visibility and
// the existing activation behavior.
func HideSystemChrome(hwnd uintptr) {
	const (
		gwlStyle                  = ^uintptr(15)
		wsOverlappedWindow        = 0x00CF0000
		wsPopup                   = 0x80000000
		wsVisible                 = 0x10000000
		wsClipSiblings            = 0x04000000
		swpFrameChangedNoActivate = 0x0033
	)
	style, _, _ := getWindowLong.Call(hwnd, gwlStyle)
	setWindowLong.Call(hwnd, gwlStyle, style&^wsOverlappedWindow|wsPopup|wsVisible|wsClipSiblings)
	setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpFrameChangedNoActivate)
}

// trimCaption removes the window menu and the window buttons a thick-framed
// window exposes to accessibility, while keeping the resize frame DWM rounds.
func TrimCaption(hwnd uintptr) {
	const (
		gwlStyle                  = ^uintptr(15)
		wsCaption                 = 0x00C00000
		wsSysMenu                 = 0x00080000
		wsMinimizeBox             = 0x00020000
		wsMaximizeBox             = 0x00010000
		swpFrameChangedNoActivate = 0x0033
	)
	style, _, _ := getWindowLong.Call(hwnd, gwlStyle)
	setWindowLong.Call(hwnd, gwlStyle, style&^(wsCaption|wsSysMenu|wsMinimizeBox|wsMaximizeBox))
	setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpFrameChangedNoActivate)
}
