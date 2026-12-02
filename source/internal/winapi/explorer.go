package winapi

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shOpenFolderAndSelectItems = shell32.NewProc("SHOpenFolderAndSelectItems")

func SelectInExplorer(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := oleInitialize.Call(0)
	if int32(hr) >= 0 {
		defer oleUninitialize.Call()
	} else if uint32(hr) != rpcChangedMode {
		return fmt.Errorf("初始化 Windows Shell (0x%08X)", uint32(hr))
	}

	var item uintptr
	hr, _, _ = shParseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
	if int32(hr) < 0 || item == 0 {
		return fmt.Errorf("解析程序路径 (0x%08X)", uint32(hr))
	}
	defer coTaskMemFree.Call(item)

	hr, _, _ = shOpenFolderAndSelectItems.Call(item, 0, 0, 0)
	if int32(hr) < 0 {
		return fmt.Errorf("打开资源管理器 (0x%08X)", uint32(hr))
	}
	return nil
}
