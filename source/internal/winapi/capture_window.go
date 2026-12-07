package winapi

import (
	"errors"
	"image"
	"image/draw"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getAncestor          = user32.NewProc("GetAncestor")
	dwmGetWindowAtt      = dwmapi.NewProc("DwmGetWindowAttribute")
	enumTopWindows       = user32.NewProc("EnumWindows")
	isWindowVisible      = user32.NewProc("IsWindowVisible")
	isWindowIconic       = user32.NewProc("IsIconic")
	getWindowTitle       = user32.NewProc("GetWindowTextW")
	printWindow          = user32.NewProc("PrintWindow")
	getWindowRgn         = user32.NewProc("GetWindowRgn")
	createRectRgn        = gdi32.NewProc("CreateRectRgn")
	getRegionData        = gdi32.NewProc("GetRegionData")
	screenToClient       = user32.NewProc("ScreenToClient")
	childWindowFromPoint = user32.NewProc("ChildWindowFromPointEx")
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

type CaptureWindow struct {
	Handle uintptr
	Title  string
	App    string
	Bounds image.Rectangle
}

var collectCaptureWindows = windows.NewCallback(func(hwnd uintptr, results *[]CaptureWindow) uintptr {
	if !isCaptureWindow(hwnd) {
		return 1
	}
	shell, _, _ := getShellWindow.Call()
	style, _, _ := getWindowLong.Call(hwnd, ^uintptr(19))
	const toolWindow, appWindow, noActivate = 0x80, 0x40000, 0x08000000
	if hwnd == shell || (style&appWindow == 0 && style&(toolWindow|noActivate) != 0) {
		return 1
	}
	var title [512]uint16
	length, _, _ := getWindowTitle.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	if bounds := captureWindowBounds(hwnd); length != 0 && !bounds.Empty() {
		*results = append(*results, CaptureWindow{Handle: hwnd, Title: windows.UTF16ToString(title[:]), Bounds: bounds})
	}
	return 1
})

func CaptureWindows() []CaptureWindow {
	var results []CaptureWindow
	enumTopWindows.Call(collectCaptureWindows, uintptr(unsafe.Pointer(&results)))
	apps := map[uint32]string{}
	for i := range results {
		item := &results[i]
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(item.Handle), &pid)
		if app, ok := apps[pid]; ok {
			item.App = app
			continue
		}
		item.App = captureProcessName(pid)
		apps[pid] = item.App
	}
	return results
}

func captureProcessName(pid uint32) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	var path [1024]uint16
	length := uint32(len(path))
	if err := windows.QueryFullProcessImageName(process, 0, &path[0], &length); err != nil || length == 0 {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(path[:length]))
}

func isCaptureWindow(hwnd uintptr) bool {
	if visible, _, _ := isWindowVisible.Call(hwnd); visible == 0 {
		return false
	}
	if minimized, _, _ := isWindowIconic.Call(hwnd); minimized != 0 {
		return false
	}
	var pid uint32
	_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid == windows.GetCurrentProcessId() {
		return false
	}
	var cloaked uint32
	status, _, _ := dwmGetWindowAtt.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), 4)
	return status != 0 || cloaked == 0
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

// CaptureWindowAt walks the top-level z-order at a physical screen point,
// skipping WinBox windows so the capture overlay cannot hide the target.
func CaptureWindowAt(screenPoint image.Point) (uintptr, image.Rectangle) {
	pick := windowPick{point: screenPoint, owner: windows.GetCurrentProcessId()}
	enumTopWindows.Call(pickTopWindow, uintptr(unsafe.Pointer(&pick)))
	found := pick.found
	if found == 0 {
		return 0, image.Rectangle{}
	}
	if root, _, _ := getAncestor.Call(found, gaRoot); root != 0 {
		found = root
	}
	return found, captureWindowBounds(found)
}

func CaptureElementAt(point image.Point) image.Rectangle {
	hwnd, bounds := CaptureWindowAt(point)
	if !point.In(bounds) {
		return image.Rectangle{}
	}
	shell, _, _ := getShellWindow.Call()
	if hwnd == shell {
		return image.Rectangle{}
	}
	const skipInvisibleOrTransparent = 0x0005
	for depth := 0; depth < 16; depth++ {
		client := [2]int32{int32(point.X), int32(point.Y)}
		if ok, _, _ := screenToClient.Call(hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
			break
		}
		packed := uintptr(uint32(client[0])) | uintptr(uint32(client[1]))<<32
		child, _, _ := childWindowFromPoint.Call(hwnd, packed, skipInvisibleOrTransparent)
		if child == 0 || child == hwnd {
			break
		}
		childBounds := WindowPixels(child).Intersect(bounds)
		if !point.In(childBounds) {
			break
		}
		hwnd, bounds = child, childBounds
	}
	return bounds
}

func captureWindowBounds(hwnd uintptr) image.Rectangle {
	// The extended frame bounds exclude the invisible resize border that
	// GetWindowRect keeps, so the highlight matches what the user sees.
	var bounds screenRect
	if r, _, _ := dwmGetWindowAtt.Call(hwnd, dwmwaBounds, uintptr(unsafe.Pointer(&bounds)), unsafe.Sizeof(bounds)); r != 0 {
		if ok, _, _ := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
			return image.Rectangle{}
		}
	}
	return image.Rect(int(bounds.Left), int(bounds.Top), int(bounds.Right), int(bounds.Bottom))
}

func GrabWindow(hwnd uintptr) (*image.RGBA, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !isCaptureWindow(hwnd) {
		return nil, errors.New("窗口已关闭、最小化或不可捕获")
	}
	outer := WindowPixels(hwnd)
	bounds := captureWindowBounds(hwnd).Intersect(outer)
	if bounds.Empty() {
		return nil, errors.New("窗口已关闭或不可捕获")
	}
	if pixels := grabGraphicsWindow(hwnd, outer, bounds); pixels != nil {
		return clipWindowRegion(hwnd, outer.Min, pixels), nil
	}
	pixels, err := grabPixels(outer, func(dc, _ uintptr) error {
		const fullContent = 2
		if ok, _, _ := printWindow.Call(hwnd, dc, fullContent); ok == 0 {
			return errors.New("该窗口不支持直接截图")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return clipWindowRegion(hwnd, outer.Min, pixels.SubImage(bounds).(*image.RGBA)), nil
}

func clipWindowRegion(hwnd uintptr, origin image.Point, pixels *image.RGBA) *image.RGBA {
	region, _, _ := createRectRgn.Call(0, 0, 0, 0)
	if region == 0 {
		return pixels
	}
	defer deleteObject.Call(region)
	if kind, _, _ := getWindowRgn.Call(hwnd, region); kind < 2 {
		return pixels
	}
	type regionDataHeader struct {
		size, kind, count, bytes uint32
		bounds                   nativeRect
	}
	headerSize := unsafe.Sizeof(regionDataHeader{})
	length, _, _ := getRegionData.Call(region, 0, 0)
	if length < headerSize || length > 16<<20 {
		return pixels
	}
	data := make([]byte, length)
	if size, _, _ := getRegionData.Call(region, length, uintptr(unsafe.Pointer(&data[0]))); size != length {
		return pixels
	}
	info := (*regionDataHeader)(unsafe.Pointer(&data[0]))
	if uintptr(info.count) > (length-headerSize)/unsafe.Sizeof(nativeRect{}) {
		return pixels
	}
	result := image.NewRGBA(pixels.Bounds())
	for _, rect := range unsafe.Slice((*nativeRect)(unsafe.Add(unsafe.Pointer(&data[0]), headerSize)), int(info.count)) {
		part := rect.image().Add(origin).Intersect(result.Bounds())
		draw.Draw(result, part, pixels, part.Min, draw.Src)
	}
	return result
}
