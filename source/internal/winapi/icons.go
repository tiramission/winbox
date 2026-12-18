package winapi

import (
	"image"
	"image/color"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32                = windows.NewLazySystemDLL("shell32.dll")
	shGetFileInfo          = shell32.NewProc("SHGetFileInfoW")
	getIconInfo            = user32.NewProc("GetIconInfo")
	getObject              = gdi32.NewProc("GetObjectW")
	getDIBits              = gdi32.NewProc("GetDIBits")
	createCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	destroyIcon            = user32.NewProc("DestroyIcon")
	extractIconEx          = shell32.NewProc("ExtractIconExW")
)

type shFileInfo struct {
	icon        uintptr
	iconIndex   int32
	attributes  uint32
	displayName [260]uint16
	typeName    [80]uint16
}

// iconInfo mirrors ICONINFO: BOOL, two DWORD hotspots, then the mask and the
// color bitmap. The pointers are 8-byte aligned on 64-bit Windows.
type iconInfo struct {
	isIcon   int32
	hotspotX uint32
	hotspotY uint32
	mask     uintptr
	color    uintptr
}

type gdiBitmap struct {
	kind       int32
	width      int32
	height     int32
	widthBytes int32
	planes     uint16
	bitsPixel  uint16
	bits       unsafe.Pointer
}

type bitmapInfoHeader struct {
	size          uint32
	width, height int32
	planes, bits  uint16
	compression   uint32
	sizeImage     uint32
	xPixels       int32
	yPixels       int32
	used          uint32
	important     uint32
}

// shellIcon returns the file or application icon at 32 pixels per side.
func ShellIcon(path string) *image.RGBA {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var info shFileInfo
	const shgfiIcon = 0x100
	result, _, _ := shGetFileInfo.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), shgfiIcon)
	if result == 0 || info.icon == 0 {
		return nil
	}
	defer destroyIcon.Call(info.icon)
	return iconImage(info.icon)
}

// ResourceIcon extracts the icon named by a shell icon reference such as
// "C:\path\app.exe,-101" or a plain file path. It falls back to the file's
// shell icon when the indexed resource cannot be extracted.
func ResourceIcon(reference string) *image.RGBA {
	file, index := splitIconReference(reference)
	if file == "" {
		return nil
	}
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return nil
	}
	var large uintptr
	count, _, _ := extractIconEx.Call(uintptr(unsafe.Pointer(name)), uintptr(int32(index)), uintptr(unsafe.Pointer(&large)), 0, 1)
	runtime.KeepAlive(name)
	if count > 0 && large != 0 {
		defer destroyIcon.Call(large)
		if img := iconImage(large); img != nil {
			return img
		}
	}
	return ShellIcon(file)
}

func splitIconReference(reference string) (string, int) {
	reference = strings.Trim(strings.TrimSpace(reference), "\"")
	if reference == "" {
		return "", 0
	}
	if comma := strings.LastIndex(reference, ","); comma > 0 {
		if index, err := strconv.Atoi(strings.TrimSpace(reference[comma+1:])); err == nil {
			file := strings.TrimSpace(strings.Trim(reference[:comma], "\""))
			return file, index
		}
	}
	return strings.Trim(reference, "\""), 0
}

func iconImage(icon uintptr) *image.RGBA {
	var info iconInfo
	if ok, _, _ := getIconInfo.Call(icon, uintptr(unsafe.Pointer(&info))); ok == 0 || info.color == 0 {
		return nil
	}
	defer deleteObject.Call(info.color)
	if info.mask != 0 {
		defer deleteObject.Call(info.mask)
	}
	var bitmap gdiBitmap
	getObject.Call(info.color, unsafe.Sizeof(bitmap), uintptr(unsafe.Pointer(&bitmap)))
	if bitmap.width <= 0 || bitmap.height <= 0 {
		return nil
	}
	width, height := int(bitmap.width), int(bitmap.height)
	if width > 256 || height > 256 {
		return nil
	}
	rgba := readBitmap(info.color, width, height)
	if rgba == nil {
		return nil
	}
	if !hasAlpha(rgba) && info.mask != 0 {
		applyMask(rgba, info.mask)
	}
	return rgba
}

func readBitmap(hbm uintptr, width, height int) *image.RGBA {
	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer deleteDC.Call(dc)
	header := bitmapInfoHeader{size: 40, width: int32(width), height: -int32(height), planes: 1, bits: 32}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	rows, _, _ := getDIBits.Call(dc, hbm, 0, uintptr(height), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&header)), 0)
	if rows == 0 {
		return nil
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
	}
	return img
}

func hasAlpha(img *image.RGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return true
		}
	}
	return false
}

// applyMask gives icons without an alpha channel their transparency from the
// icon's monochrome mask.
func applyMask(img *image.RGBA, mask uintptr) {
	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return
	}
	defer deleteDC.Call(dc)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	colorBmp, _, _ := createCompatibleBitmap.Call(dc, uintptr(w), uintptr(h))
	if colorBmp == 0 {
		return
	}
	defer deleteObject.Call(colorBmp)
	original, _, _ := selectObject.Call(dc, colorBmp)
	if original == 0 {
		return
	}
	defer selectObject.Call(dc, original)
	const srcCopy = 0x00CC0020
	if ok, _, _ := bitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), 0, 0, 0, srcCopy); ok == 0 {
		return
	}
	maskSource, _, _ := createCompatibleDC.Call(0)
	if maskSource == 0 {
		return
	}
	defer deleteDC.Call(maskSource)
	selected, _, _ := selectObject.Call(maskSource, mask)
	if selected == 0 {
		return
	}
	defer selectObject.Call(maskSource, selected)
	if ok, _, _ := bitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), maskSource, 0, 0, srcCopy); ok == 0 {
		return
	}
	maskPixels := readBitmap(colorBmp, w, h)
	if maskPixels == nil {
		return
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if maskPixels.RGBAAt(x, y).R == 0 {
				img.SetRGBA(x, y, color.RGBA{R: img.RGBAAt(x, y).R, G: img.RGBAAt(x, y).G, B: img.RGBAAt(x, y).B, A: 255})
			}
		}
	}
}
