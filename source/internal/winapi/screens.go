package winapi

import (
	"fmt"
	"image"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gdi32               = windows.NewLazySystemDLL("gdi32.dll")
	enumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	getDC               = user32.NewProc("GetDC")
	releaseDC           = user32.NewProc("ReleaseDC")
	getCursorPos        = user32.NewProc("GetCursorPos")
	getDPIForWindow     = user32.NewProc("GetDpiForWindow")
	getWindowRect       = user32.NewProc("GetWindowRect")
	setWindowPos        = user32.NewProc("SetWindowPos")
	getWindowLong       = user32.NewProc("GetWindowLongPtrW")
	setWindowLong       = user32.NewProc("SetWindowLongPtrW")
	createCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	deleteDC            = gdi32.NewProc("DeleteDC")
	createDIBSection    = gdi32.NewProc("CreateDIBSection")
	selectObject        = gdi32.NewProc("SelectObject")
	deleteObject        = gdi32.NewProc("DeleteObject")
	bitBlt              = gdi32.NewProc("BitBlt")
	flushGDI            = gdi32.NewProc("GdiFlush")
	dwmFlush            = dwmapi.NewProc("DwmFlush")
	monitorFromPoint    = user32.NewProc("MonitorFromPoint")
	getMonitorInfo      = user32.NewProc("GetMonitorInfoW")
)

func MonitorWorkArea(point image.Point) image.Rectangle {
	const nearest = 2
	packed := uintptr(uint32(point.X)) | uintptr(uint32(point.Y))<<32
	monitor, _, _ := monitorFromPoint.Call(packed, nearest)
	info := struct {
		size         uint32
		bounds, work nativeRect
		flags        uint32
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
		return info.work.image()
	}
	return image.Rectangle{}
}

func FlushDesktopComposition() {
	dwmFlush.Call()
}

type nativeRect struct{ Left, Top, Right, Bottom int32 }

func (r nativeRect) image() image.Rectangle {
	return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
}

// EnumDisplayMonitors calls back synchronously on the UI thread.
var collectMonitor = windows.NewCallback(func(_ uintptr, _ uintptr, rect *nativeRect, result *[]image.Rectangle) uintptr {
	*result = append(*result, rect.image())
	return 1
})

func MonitorBounds() ([]image.Rectangle, error) {
	var monitors []image.Rectangle
	if ok, _, err := enumDisplayMonitors.Call(0, 0, collectMonitor, uintptr(unsafe.Pointer(&monitors))); ok == 0 {
		return nil, fmt.Errorf("枚举显示器：%w", err)
	}
	if len(monitors) == 0 {
		return nil, fmt.Errorf("未找到显示器")
	}
	return monitors, nil
}

func CursorPosition() image.Point {
	var p [2]int32
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return image.Pt(int(p[0]), int(p[1]))
}

func WindowPixels(hwnd uintptr) image.Rectangle {
	var r nativeRect
	getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r.image()
}

func PointerPixels(hwnd uintptr, x, y float32) image.Point {
	dpi, _, _ := getDPIForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	scale := float64(dpi) / 96
	offset := image.Pt(int(math.Round(float64(x)*scale)), int(math.Round(float64(y)*scale)))
	return WindowPixels(hwnd).Min.Add(offset)
}

func PlacePixels(hwnd uintptr, r image.Rectangle) {
	const noActivate = 0x10
	setWindowPos.Call(hwnd, ^uintptr(0), uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), noActivate)
}

// MoveResizePixels keeps the window's current z-order and activation state.
// Use it for repeated geometry updates after a window has already been shown.
func MoveResizePixels(hwnd uintptr, r image.Rectangle) {
	const noActivate = 0x10
	const noZOrder = 0x4
	setWindowPos.Call(hwnd, 0, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), noActivate|noZOrder)
}

// Remove the invisible resize frame so the image fills the requested pixels.
func MakePixelWindow(hwnd uintptr) {
	const styleIndex = ^uintptr(15)
	const overlappedWindow = 0x00cf0000
	const popup = 0x80000000
	const frameChangedNoMoveOrActivate = 0x3f
	style, _, _ := getWindowLong.Call(hwnd, styleIndex)
	setWindowLong.Call(hwnd, styleIndex, style&^overlappedWindow|popup)
	setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, frameChangedNoMoveOrActivate)
}

func DisableActivation(hwnd uintptr) {
	SetWindowActivation(hwnd, false)
}

func SetWindowActivation(hwnd uintptr, enabled bool) {
	const exStyle = ^uintptr(19)
	const noActivate = 0x08000000
	flags, _, _ := getWindowLong.Call(hwnd, exStyle)
	if enabled {
		flags &^= noActivate
	} else {
		flags |= noActivate
	}
	setWindowLong.Call(hwnd, exStyle, flags)
}

type bitmapHeader struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, sizeImage uint32
	xPixels, yPixels       int32
	used, important        uint32
}

func Grab(r image.Rectangle) (*image.RGBA, error) {
	return grabPixels(r, func(dc, screen uintptr) error {
		const captureBlt = 0x40cc0020
		if ok, _, err := bitBlt.Call(dc, 0, 0, uintptr(r.Dx()), uintptr(r.Dy()), screen, uintptr(r.Min.X), uintptr(r.Min.Y), captureBlt); ok == 0 {
			return fmt.Errorf("读取桌面像素：%w", err)
		}
		return nil
	})
}

func grabPixels(r image.Rectangle, render func(dc, screen uintptr) error) (*image.RGBA, error) {
	screen, _, err := getDC.Call(0)
	if screen == 0 {
		return nil, fmt.Errorf("打开桌面设备：%w", err)
	}
	defer releaseDC.Call(0, screen)
	dc, _, err := createCompatibleDC.Call(screen)
	if dc == 0 {
		return nil, fmt.Errorf("创建截图设备：%w", err)
	}
	defer deleteDC.Call(dc)
	info := bitmapHeader{size: 40, width: int32(r.Dx()), height: -int32(r.Dy()), planes: 1, bits: 32}
	var pixels *byte
	bmp, _, err := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bmp == 0 || pixels == nil {
		return nil, fmt.Errorf("创建截图位图：%w", err)
	}
	defer deleteObject.Call(bmp)
	original, _, err := selectObject.Call(dc, bmp)
	if original == 0 || original == ^uintptr(0) {
		return nil, fmt.Errorf("选取截图位图：%w", err)
	}
	defer selectObject.Call(dc, original)
	if err := render(dc, screen); err != nil {
		return nil, err
	}
	flushGDI.Call()
	img := image.NewRGBA(r)
	raw := unsafe.Slice(pixels, len(img.Pix))
	for i := 0; i < len(raw); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = raw[i+2], raw[i+1], raw[i], 255
	}
	return img, nil
}

func DPIForWindow(hwnd uintptr) uintptr {
	dpi, _, _ := getDPIForWindow.Call(hwnd)
	return dpi
}
