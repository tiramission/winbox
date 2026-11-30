package winapi

import (
	"image"
	"image/color"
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
	var ii iconInfo
	if ok, _, _ := getIconInfo.Call(info.icon, uintptr(unsafe.Pointer(&ii))); ok == 0 || ii.color == 0 {
		return nil
	}
	defer deleteObject.Call(ii.color)
	if ii.mask != 0 {
		defer deleteObject.Call(ii.mask)
	}
	var bm gdiBitmap
	getObject.Call(ii.color, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	if bm.width <= 0 || bm.height <= 0 {
		return nil
	}
	w, h := int(bm.width), int(bm.height)
	if w > 256 || h > 256 {
		return nil
	}
	rgba := readBitmap(ii.color, w, h)
	if rgba == nil {
		return nil
	}
	if !hasAlpha(rgba) && ii.mask != 0 {
		applyMask(rgba, ii.mask)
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
