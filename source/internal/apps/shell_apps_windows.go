package apps

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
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

	clsidShellLink = ole.NewGUID("{00021401-0000-0000-C000-000000000046}")
	iidShellLinkW  = ole.NewGUID("{000214F9-0000-0000-C000-000000000046}")
	iidPersistFile = ole.NewGUID("{0000010B-0000-0000-C000-000000000046}")
)

// classifyShortcutTargets resolves each shortcut once and labels its
// actual application type. AppUserModelID and WindowsApps targets are packaged apps.
func classifyShortcutTargets(entries []Target) []Target {
	if len(entries) == 0 {
		return entries
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := coInitializeEx.Call(0, coInitApartmentThreaded)
	if int32(hr) < 0 && uint32(hr) != rpcChangedMode {
		return entries
	}
	if int32(hr) >= 0 {
		defer coUninitialize.Call()
	}

	link, err := ole.CreateInstance(clsidShellLink, iidShellLinkW)
	if err != nil {
		return entries
	}
	defer link.Release()
	var file *ole.IUnknown
	if err := link.PutQueryInterface(iidPersistFile, &file); err != nil {
		return entries
	}
	defer file.Release()

	for i := range entries {
		path, err := windows.UTF16PtrFromString(entries[i].Path)
		if err != nil {
			continue
		}
		if _, err := callCOMMethod(unsafe.Pointer(file), 5, uintptr(unsafe.Pointer(path)), 0); err != nil {
			continue
		}
		targetBuffer := make([]uint16, 32768)
		if _, err := callCOMMethod(unsafe.Pointer(link), 3, uintptr(unsafe.Pointer(&targetBuffer[0])), uintptr(len(targetBuffer)), 0, 0); err != nil {
			continue
		}
		argumentBuffer := make([]uint16, 32768)
		if _, err := callCOMMethod(unsafe.Pointer(link), 10, uintptr(unsafe.Pointer(&argumentBuffer[0])), uintptr(len(argumentBuffer))); err != nil {
			continue
		}
		targetPath := windows.UTF16ToString(targetBuffer)
		arguments := windows.UTF16ToString(argumentBuffer)
		runtime.KeepAlive(path)
		runtime.KeepAlive(targetBuffer)
		runtime.KeepAlive(argumentBuffer)

		appID := findShellAppID(targetPath, arguments)
		location, packaged := shortcutPackageLocation(appID, targetPath)
		entries[i].TargetPath = targetPath
		entries[i].arguments = arguments
		if packaged {
			entries[i].Kind = KindPackaged
			entries[i].DetailPath = location
			if appID != "" {
				entries[i].TargetPath = "shell:AppsFolder\\" + appID
				if strings.EqualFold(strings.Trim(strings.TrimSpace(arguments), "\""), entries[i].TargetPath) {
					entries[i].arguments = ""
				}
			}
		}
	}
	return entries
}

func findShellAppID(targetPath, arguments string) string {
	for _, value := range []string{arguments, targetPath} {
		lower := strings.ToLower(value)
		prefix := "shell:appsfolder" + string(rune(92))
		if index := strings.Index(lower, prefix); index >= 0 {
			candidate := strings.TrimSpace(value[index+len(prefix):])
			candidate = strings.Trim(candidate, string(rune(92))+"\"'")
			if end := strings.IndexAny(candidate, " \t\r\n\"'"); end >= 0 {
				candidate = candidate[:end]
			}
			if strings.Contains(candidate, "!") {
				return candidate
			}
		}
	}
	return ""
}

func shortcutPackageLocation(appID, targetPath string) (string, bool) {
	if appID != "" {
		family := strings.SplitN(appID, "!", 2)[0]
		location, _ := packageInstallLocation(family)
		return location, true
	}
	marker := string(rune(92)) + "windowsapps" + string(rune(92))
	lower := strings.ToLower(targetPath)
	index := strings.Index(lower, marker)
	if index < 0 {
		return "", false
	}
	remainder := targetPath[index+len(marker):]
	packageFullName := strings.SplitN(remainder, string(rune(92)), 2)[0]
	if strings.Contains(packageFullName, "_") {
		location, _ := packagePathByFullName(packageFullName)
		return location, true
	}
	// Per-user execution aliases in WindowsApps are matched with their AppsFolder entry later.
	return "", true
}

func packagePathByFullName(packageFullName string) (string, error) {
	name, err := windows.UTF16PtrFromString(packageFullName)
	if err != nil {
		return "", err
	}
	location, err := packagePath(name)
	runtime.KeepAlive(name)
	return location, err
}

func callCOMMethod(object unsafe.Pointer, slot uintptr, args ...uintptr) (uintptr, error) {
	vtable := *(*unsafe.Pointer)(object)
	method := *(*uintptr)(unsafe.Add(vtable, slot*unsafe.Sizeof(uintptr(0))))
	callArgs := append([]uintptr{uintptr(object)}, args...)
	hr, _, _ := syscall.SyscallN(method, callArgs...)
	runtime.KeepAlive(object)
	if int32(hr) < 0 {
		return hr, fmt.Errorf("COM method failed: HRESULT 0x%08X", uint32(hr))
	}
	return hr, nil
}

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
