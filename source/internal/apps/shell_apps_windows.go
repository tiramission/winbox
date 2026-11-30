package apps

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

const (
	coInitApartmentThreaded = 2
	rpcChangedMode          = 0x80010106
	errorInsufficientBuffer = 122
	appModelErrorNoPackage  = 15700
)

var (
	coInitializeEx           = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")
	coUninitialize           = windows.NewLazySystemDLL("ole32.dll").NewProc("CoUninitialize")
	getPackagesByFamily      = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackagesByPackageFamily")
	getPackagePathByFullName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackagePathByFullName")
)

// queryStartAppsNative enumerates AppsFolder through the Windows Shell and
// resolves package paths through the Windows AppModel APIs, without PowerShell.
func queryStartAppsNative() ([]startApp, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := coInitializeEx.Call(0, coInitApartmentThreaded)
	if int32(hr) < 0 && uint32(hr) != rpcChangedMode {
		return nil, fmt.Errorf("initialize COM: HRESULT 0x%08X", uint32(hr))
	}
	if int32(hr) >= 0 {
		defer coUninitialize.Call()
	}

	unknown, err := oleutil.CreateObject("Shell.Application")
	if err != nil {
		return nil, fmt.Errorf("create Shell.Application: %w", err)
	}
	defer unknown.Release()
	shell, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, fmt.Errorf("get Shell.Application dispatch: %w", err)
	}
	defer shell.Release()

	folderValue, err := oleutil.CallMethod(shell, "Namespace", "shell:AppsFolder")
	if err != nil {
		return nil, fmt.Errorf("open AppsFolder: %w", err)
	}
	defer folderValue.Clear()
	folder := folderValue.ToIDispatch()
	if folder == nil {
		return nil, fmt.Errorf("AppsFolder returned no shell folder")
	}

	itemsValue, err := oleutil.CallMethod(folder, "Items")
	if err != nil {
		return nil, fmt.Errorf("enumerate AppsFolder items: %w", err)
	}
	defer itemsValue.Clear()
	items := itemsValue.ToIDispatch()
	if items == nil {
		return nil, fmt.Errorf("AppsFolder returned no item collection")
	}

	countValue, err := oleutil.GetProperty(items, "Count")
	if err != nil {
		return nil, fmt.Errorf("read AppsFolder item count: %w", err)
	}
	count, ok := countValue.Value().(int32)
	_ = countValue.Clear()
	if !ok || count < 0 {
		return nil, fmt.Errorf("invalid AppsFolder item count")
	}

	apps := make([]startApp, 0, count)
	seen := make(map[string]bool)
	for i := int32(0); i < count; i++ {
		itemValue, err := oleutil.CallMethod(items, "Item", i)
		if err != nil {
			continue
		}
		item := itemValue.ToIDispatch()
		if item == nil {
			_ = itemValue.Clear()
			continue
		}

		name, nameErr := dispatchString(item, "Name")
		appID, pathErr := dispatchString(item, "Path")
		_ = itemValue.Clear()
		if nameErr != nil || pathErr != nil || name == "" || !strings.Contains(appID, "!") {
			continue
		}
		key := strings.ToLower(appID)
		if seen[key] {
			continue
		}
		seen[key] = true
		family := strings.SplitN(appID, "!", 2)[0]
		location, _ := packageInstallLocation(family)
		apps = append(apps, startApp{Name: name, AppID: appID, InstallLocation: location})
	}
	return apps, nil
}

func dispatchString(dispatch *ole.IDispatch, property string) (string, error) {
	value, err := oleutil.GetProperty(dispatch, property)
	if err != nil {
		return "", err
	}
	defer value.Clear()
	return value.ToString(), nil
}

func packageInstallLocation(packageFamily string) (string, error) {
	family, err := windows.UTF16PtrFromString(packageFamily)
	if err != nil {
		return "", err
	}

	var count, bufferLength uint32
	result, _, _ := getPackagesByFamily.Call(
		uintptr(unsafe.Pointer(family)),
		uintptr(unsafe.Pointer(&count)),
		0,
		uintptr(unsafe.Pointer(&bufferLength)),
		0,
	)
	if uint32(result) == appModelErrorNoPackage || bufferLength == 0 || count == 0 {
		return "", nil
	}
	if uint32(result) != errorInsufficientBuffer {
		return "", fmt.Errorf("GetPackagesByPackageFamily sizing failed: %d", uint32(result))
	}

	fullNames := make([]*uint16, count)
	buffer := make([]uint16, bufferLength)
	result, _, _ = getPackagesByFamily.Call(
		uintptr(unsafe.Pointer(family)),
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&fullNames[0])),
		uintptr(unsafe.Pointer(&bufferLength)),
		uintptr(unsafe.Pointer(&buffer[0])),
	)
	runtime.KeepAlive(family)
	runtime.KeepAlive(fullNames)
	runtime.KeepAlive(buffer)
	if uint32(result) != 0 {
		return "", fmt.Errorf("GetPackagesByPackageFamily failed: %d", uint32(result))
	}

	for _, fullName := range fullNames[:count] {
		if fullName == nil {
			continue
		}
		location, err := packagePath(fullName)
		if err == nil && location != "" {
			return location, nil
		}
	}
	return "", nil
}

func packagePath(packageFullName *uint16) (string, error) {
	var length uint32
	result, _, _ := getPackagePathByFullName.Call(
		uintptr(unsafe.Pointer(packageFullName)),
		uintptr(unsafe.Pointer(&length)),
		0,
	)
	if uint32(result) == appModelErrorNoPackage || length == 0 {
		return "", nil
	}
	if uint32(result) != errorInsufficientBuffer {
		return "", fmt.Errorf("GetPackagePathByFullName sizing failed: %d", uint32(result))
	}
	path := make([]uint16, length)
	result, _, _ = getPackagePathByFullName.Call(
		uintptr(unsafe.Pointer(packageFullName)),
		uintptr(unsafe.Pointer(&length)),
		uintptr(unsafe.Pointer(&path[0])),
	)
	runtime.KeepAlive(packageFullName)
	runtime.KeepAlive(path)
	if uint32(result) != 0 {
		return "", fmt.Errorf("GetPackagePathByFullName failed: %d", uint32(result))
	}
	return windows.UTF16ToString(path), nil
}
