package contextmenu

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/winapi"
)

var (
	shell32Preview                 = windows.NewLazySystemDLL("shell32.dll")
	shCreateItemFromParsingName    = shell32Preview.NewProc("SHCreateItemFromParsingName")
	shCreateShellItemArrayFromItem = shell32Preview.NewProc("SHCreateShellItemArrayFromShellItem")
	iidPreviewShellItem            = ole.NewGUID("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
	iidPreviewShellItemArray       = ole.NewGUID("{B63EA76D-1F85-456F-A19C-48159EFA858B}")
	iidPreviewExplorerCommand      = ole.NewGUID("{A08CE4D0-FA25-44AB-B57C-C7B1C323E0B9}")
)

// PreviewItem is the menu text and icon Windows returns for one registered
// command. SampleType is the declared item type of the representative file,
// folder, or drive passed to the command; commands are never invoked.
type PreviewItem struct {
	Verb       string
	CLSID      string
	SampleType string
	Title      string
	IconRef    string
	Icon       image.Image
	Problem    string
}

type previewSamples struct {
	directory string
	files     map[string]string
	arrays    map[string]unsafe.Pointer
}

// Preview asks each command in pkg what Explorer would show for a
// representative item of its declared scope. It only calls GetTitle and
// GetIcon; no command is run.
func Preview(pkg Package) ([]PreviewItem, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		return nil, fmt.Errorf("initialize COM: %w", err)
	}
	defer ole.CoUninitialize()

	samples := &previewSamples{files: map[string]string{}, arrays: map[string]unsafe.Pointer{}}
	defer samples.cleanup()
	objects := map[string]*ole.IUnknown{}
	defer func() {
		for _, object := range objects {
			object.Release()
		}
	}()
	icons := map[string]*image.RGBA{}

	items := make([]PreviewItem, 0, len(pkg.Items))
	for _, command := range pkg.Items {
		item := PreviewItem{Verb: command.Verb, CLSID: command.CLSID}
		sample, ok := previewSampleType(command.Types)
		if !ok {
			item.Problem = "该适用范围暂不支持预览"
			items = append(items, item)
			continue
		}
		item.SampleType = sample
		array, err := samples.shellItemArray(sample)
		if err != nil {
			item.Problem = "无法创建示例项目"
			items = append(items, item)
			continue
		}
		key := strings.ToUpper(command.CLSID)
		object, exists := objects[key]
		if !exists && key != "" {
			clsid, err := ole.CLSIDFromString("{" + command.CLSID + "}")
			if err == nil {
				object, err = ole.CreateInstance(clsid, iidPreviewExplorerCommand)
			}
			if err != nil || object == nil {
				item.Problem = fmt.Sprintf("无法激活菜单命令（0x%08X）", hresultOf(err))
				items = append(items, item)
				continue
			}
			objects[key] = object
		}
		if object == nil {
			item.Problem = "菜单命令缺少 CLSID"
			items = append(items, item)
			continue
		}
		pointer := unsafe.Pointer(object)
		var titlePointer *uint16
		hr := callExplorerCommand(pointer, 3, uintptr(array), uintptr(unsafe.Pointer(&titlePointer)))
		title := validPreviewTitle(takeCoTaskString(titlePointer))
		if hr != 0 || title == "" {
			item.Problem = "未返回菜单文字"
			if hr != 0 {
				item.Problem = fmt.Sprintf("读取菜单文字失败（0x%08X）", uint32(hr))
			} else if title == "" {
				item.Problem = "未返回有效的菜单文字"
			}
		} else {
			item.Title = title
		}
		var iconPointer *uint16
		iconHR := callExplorerCommand(pointer, 4, uintptr(array), uintptr(unsafe.Pointer(&iconPointer)))
		item.IconRef = takeCoTaskString(iconPointer)
		if iconHR == 0 && item.IconRef != "" {
			icon, cached := icons[item.IconRef]
			if !cached {
				icon = winapi.ResourceIcon(item.IconRef)
				icons[item.IconRef] = icon
			}
			item.Icon = icon
		}
		items = append(items, item)
	}
	return items, nil
}

func validPreviewTitle(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len([]rune(value)) > 200 {
		return ""
	}
	for _, r := range value {
		if r == '\uFFFD' || r == '\uFFFE' || r == '\uFFFF' || r < 0x20 || (r >= 0x7F && r < 0xA0) {
			return ""
		}
	}
	return value
}

func hresultOf(err error) uint32 {
	if oleErr, ok := err.(*ole.OleError); ok {
		return uint32(oleErr.Code())
	}
	return uint32(ole.E_FAIL)
}

func callExplorerCommand(object unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(object)
	method := *(*uintptr)(unsafe.Add(vtable, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	callArgs := append([]uintptr{uintptr(object)}, args...)
	result, _, _ := syscall.SyscallN(method, callArgs...)
	runtime.KeepAlive(object)
	return result
}

func releaseCOM(object unsafe.Pointer) {
	if object != nil {
		callExplorerCommand(object, 2)
	}
}

func takeCoTaskString(pointer *uint16) string {
	if pointer == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(pointer))
	return strings.TrimSpace(windows.UTF16ToString(unsafe.Slice(pointer, 32768)))
}

func previewSampleType(types []string) (string, bool) {
	var directory, allFiles, background, drive string
	var extension string
	for _, raw := range types {
		kind := strings.TrimSpace(raw)
		lower := strings.ToLower(kind)
		switch lower {
		case "*":
			if allFiles == "" {
				allFiles = kind
			}
		case "directory":
			if directory == "" {
				directory = kind
			}
		case "directory\\background":
			if background == "" {
				background = kind
			}
		case "drive":
			if drive == "" {
				drive = kind
			}
		default:
			if strings.HasPrefix(lower, ".") {
				if extension == "" || (!preferredExtension(strings.ToLower(extension)) && preferredExtension(lower)) {
					extension = kind
				}
			}
		}
	}
	switch {
	case extension != "":
		return extension, true
	case directory != "":
		return directory, true
	case allFiles != "":
		return allFiles, true
	case background != "":
		return background, true
	case drive != "":
		return drive, true
	}
	return "", false
}

func preferredExtension(kind string) bool {
	switch kind {
	case ".jpg", ".png", ".mp4", ".txt", ".zip", ".pdf":
		return true
	}
	return false
}

func (samples *previewSamples) shellItemArray(sampleType string) (unsafe.Pointer, error) {
	key := strings.ToLower(sampleType)
	if array, ok := samples.arrays[key]; ok {
		return array, nil
	}
	path, err := samples.path(sampleType)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var item unsafe.Pointer
	hr, _, _ := shCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(iidPreviewShellItem)),
		uintptr(unsafe.Pointer(&item)),
	)
	runtime.KeepAlive(name)
	if int32(hr) < 0 || item == nil {
		return nil, fmt.Errorf("create shell item: 0x%08X", uint32(hr))
	}
	defer releaseCOM(item)
	var array unsafe.Pointer
	hr, _, _ = shCreateShellItemArrayFromItem.Call(
		uintptr(item),
		uintptr(unsafe.Pointer(iidPreviewShellItemArray)),
		uintptr(unsafe.Pointer(&array)),
	)
	if int32(hr) < 0 || array == nil {
		return nil, fmt.Errorf("create shell item array: 0x%08X", uint32(hr))
	}
	samples.arrays[key] = array
	return array, nil
}

func (samples *previewSamples) path(sampleType string) (string, error) {
	kind := strings.TrimSpace(sampleType)
	lower := strings.ToLower(kind)
	switch {
	case lower == "drive":
		drive := os.Getenv("SystemDrive")
		if drive == "" {
			drive = "C:"
		}
		return drive + "\\", nil
	case lower == "directory" || lower == "directory\\background":
		if samples.directory == "" {
			directory, err := os.MkdirTemp("", "winbox-context-preview-*")
			if err != nil {
				return "", err
			}
			samples.directory = directory
		}
		return samples.directory, nil
	case lower == "*":
		return samples.tempFile("")
	case strings.HasPrefix(lower, "."):
		return samples.tempFile(kind)
	}
	return "", fmt.Errorf("unsupported sample type: %s", sampleType)
}

func (samples *previewSamples) tempFile(extension string) (string, error) {
	key := strings.ToLower(extension)
	if path, ok := samples.files[key]; ok {
		return path, nil
	}
	pattern := "winbox-context-preview-*" + extension
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	path := file.Name()
	file.Close()
	samples.files[key] = path
	return path, nil
}

func (samples *previewSamples) cleanup() {
	for _, array := range samples.arrays {
		releaseCOM(array)
	}
	for _, file := range samples.files {
		_ = os.Remove(file)
	}
	if samples.directory != "" {
		_ = os.RemoveAll(samples.directory)
	}
}
