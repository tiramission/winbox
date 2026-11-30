package winapi

import (
	"image"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                  = windows.NewLazySystemDLL("ole32.dll")
	oleInitialize          = ole32.NewProc("OleInitialize")
	oleUninitialize        = ole32.NewProc("OleUninitialize")
	coTaskMemFree          = ole32.NewProc("CoTaskMemFree")
	shParseDisplayName     = shell32.NewProc("SHParseDisplayName")
	shBindToParent         = shell32.NewProc("SHBindToParent")
	ilCombine              = shell32.NewProc("ILCombine")
	shCreateItemFromIDList = shell32.NewProc("SHCreateItemFromIDList")
)

var (
	iidShellItemImageFactory = windows.GUID{
		Data1: 0xBCC18B79,
		Data2: 0xBA16,
		Data3: 0x442F,
		Data4: [8]byte{0x80, 0xC4, 0x8A, 0x59, 0xC3, 0x0C, 0x46, 0x3B},
	}
	iidShellFolder = windows.GUID{
		Data1: 0x000214E6,
		Data2: 0x0000,
		Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
)

const (
	rpcChangedMode        = 0x80010106
	shellAppsFolderPrefix = "shell:AppsFolder\\"
)

func comMethod(object unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(object)
	entry := *(*uintptr)(unsafe.Add(vtable, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	call := append([]uintptr{uintptr(object)}, args...)
	result, _, _ := syscall.SyscallN(entry, call...)
	return result
}

// ShellImage asks the Windows shell for the image of shell:AppsFolder\<AppID>,
// at 32 pixels per side.
func ShellImage(path string) *image.RGBA {
	appID := strings.TrimPrefix(path, shellAppsFolderPrefix)
	if appID == "" || strings.Contains(appID, "\\") {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := oleInitialize.Call(0)
	if int32(hr) < 0 && uint32(hr) != rpcChangedMode {
		return nil
	}
	defer oleUninitialize.Call()
	name, err := windows.UTF16PtrFromString("shell:AppsFolder")
	if err != nil {
		return nil
	}
	var apps unsafe.Pointer
	var folderAttrs uint32
	hr, _, _ = shParseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&apps)), 0, uintptr(unsafe.Pointer(&folderAttrs)))
	if int32(hr) < 0 || apps == nil {
		return nil
	}
	defer coTaskMemFree.Call(uintptr(apps))
	var desktop, appsChild unsafe.Pointer
	hr, _, _ = shBindToParent.Call(uintptr(apps), uintptr(unsafe.Pointer(&iidShellFolder)), uintptr(unsafe.Pointer(&desktop)), uintptr(unsafe.Pointer(&appsChild)))
	if int32(hr) < 0 || desktop == nil || appsChild == nil {
		return nil
	}
	defer comMethod(desktop, 2)
	var folder unsafe.Pointer
	hr = comMethod(desktop, 5, uintptr(appsChild), 0, uintptr(unsafe.Pointer(&iidShellFolder)), uintptr(unsafe.Pointer(&folder)))
	if int32(hr) < 0 || folder == nil {
		return nil
	}
	defer comMethod(folder, 2)
	childName, err := windows.UTF16PtrFromString(appID)
	if err != nil {
		return nil
	}
	var eaten, attributes uint32
	var child unsafe.Pointer
	hr = comMethod(folder, 3, 0, 0, uintptr(unsafe.Pointer(childName)), uintptr(unsafe.Pointer(&eaten)), uintptr(unsafe.Pointer(&child)), uintptr(unsafe.Pointer(&attributes)))
	if int32(hr) < 0 || child == nil {
		return nil
	}
	defer coTaskMemFree.Call(uintptr(child))
	absolute, _, _ := ilCombine.Call(uintptr(apps), uintptr(child))
	if absolute == 0 {
		return nil
	}
	defer coTaskMemFree.Call(absolute)
	var factory unsafe.Pointer
	hr, _, _ = shCreateItemFromIDList.Call(absolute, uintptr(unsafe.Pointer(&iidShellItemImageFactory)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 || factory == nil {
		return nil
	}
	defer comMethod(factory, 2)
	const side = 48
	size := uintptr(side) | uintptr(side)<<32
	var bitmap uintptr
	hr = comMethod(factory, 3, size, 0, uintptr(unsafe.Pointer(&bitmap)))
	if int32(hr) < 0 || bitmap == 0 {
		return nil
	}
	defer deleteObject.Call(bitmap)
	var info gdiBitmap
	getObject.Call(bitmap, unsafe.Sizeof(info), uintptr(unsafe.Pointer(&info)))
	if info.width <= 0 || info.height <= 0 {
		return nil
	}
	img := readBitmap(bitmap, int(info.width), int(info.height))
	if img == nil {
		return nil
	}
	if !hasAlpha(img) {
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img
}
