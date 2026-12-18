package winapi

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shlwapi              = windows.NewLazySystemDLL("shlwapi.dll")
	shLoadIndirectString = shlwapi.NewProc("SHLoadIndirectString")
)

// IndirectString resolves an indirect string resource such as
// @{PackageFullName?ms-resource://...} to the localized text Windows shows.
func IndirectString(source string) string {
	source = strings.TrimSpace(source)
	if source == "" || !strings.HasPrefix(source, "@{") {
		return ""
	}
	utf16, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return ""
	}
	buffer := make([]uint16, 512)
	hr, _, _ := shLoadIndirectString.Call(
		uintptr(unsafe.Pointer(utf16)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		0,
	)
	if int32(hr) < 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buffer))
}
