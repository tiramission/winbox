package winapi

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	iidShellItem                = windows.GUID{
		Data1: 0x43826D1E,
		Data2: 0xE718,
		Data3: 0x42EE,
		Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE},
	}
)

const sigdnNormalDisplay = 0

// ShellAppsDisplayName returns the name the Start menu and AppsFolder show
// for a packaged app entry such as PackageFamilyName!AppId.
func ShellAppsDisplayName(appID string) string {
	appID = strings.TrimSpace(strings.TrimPrefix(appID, shellAppsFolderPrefix))
	if appID == "" || strings.Contains(appID, "\\") {
		return ""
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := oleInitialize.Call(0)
	if int32(hr) < 0 && uint32(hr) != rpcChangedMode {
		return ""
	}
	if int32(hr) >= 0 {
		defer oleUninitialize.Call()
	}

	target, err := windows.UTF16PtrFromString(shellAppsFolderPrefix + appID)
	if err != nil {
		return ""
	}
	var item unsafe.Pointer
	hr, _, _ = shCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(target)),
		0,
		uintptr(unsafe.Pointer(&iidShellItem)),
		uintptr(unsafe.Pointer(&item)),
	)
	runtime.KeepAlive(target)
	if int32(hr) < 0 || item == nil {
		return ""
	}
	defer comMethod(item, 2)
	var display *uint16
	hr = comMethod(item, 5, sigdnNormalDisplay, uintptr(unsafe.Pointer(&display)))
	if int32(hr) < 0 || display == nil {
		return ""
	}
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(display)))
	return strings.TrimSpace(windows.UTF16ToString(unsafe.Slice(display, 32768)))
}
