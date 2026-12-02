package winapi

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrElevationCancelled reports that the user dismissed the UAC prompt. The
// caller keeps its previous state instead of treating it as a failure.
var ErrElevationCancelled = errors.New("elevation was cancelled")

var shellExecuteEx = shell32.NewProc("ShellExecuteExW")

// shellExecuteInfo mirrors SHELLEXECUTEINFOW. Its natural alignment on 64-bit
// Windows matches this declaration, so the flags below reach the shell.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       windows.Handle
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    windows.Handle
	idList     unsafe.Pointer
	class      *uint16
	hkeyClass  windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

const (
	// seeMaskNoConsole asks for a process without a console window. A
	// development build is a console program, and its elevated helper would
	// otherwise flash a console window before the helper can hide it.
	seeMaskNoConsole = 0x00008000
	// swHide is the show command of a window-less process.
	swHide = 0
)

// RunElevated starts file with the shell's runas verb, so Windows shows its
// own consent prompt. WinBox never elevates itself: only the helper process
// this call starts runs with administrator rights. The helper has no window of
// its own, so the shell must not create a console for it.
func RunElevated(file, params string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var arguments *uint16
	if params != "" {
		arguments, err = windows.UTF16PtrFromString(params)
		if err != nil {
			return err
		}
	}
	info := shellExecuteInfo{
		size:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		mask:       seeMaskNoConsole,
		verb:       verb,
		file:       target,
		parameters: arguments,
		show:       swHide,
	}
	result, _, callErr := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if result == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return ErrElevationCancelled
		}
		if callErr == nil || callErr == windows.ERROR_SUCCESS {
			return errors.New("shell could not start the helper")
		}
		return callErr
	}
	if info.process != 0 {
		windows.CloseHandle(info.process)
	}
	return nil
}

// FileVersion reads the version resource of a Windows program, for example
// "1.4.1.1032". An empty string means the file has no readable version.
func FileVersion(path string) string {
	var zero windows.Handle
	size, err := windows.GetFileVersionInfoSize(path, &zero)
	if err != nil || size == 0 {
		return ""
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return ""
	}
	var block unsafe.Pointer
	var length uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&block), &length); err != nil || block == nil {
		return ""
	}
	// The root block is a VS_FIXEDFILEINFO: signature, struct version, file
	// version MS and LS, product version MS and LS, each two DWORDs.
	fields := (*[13]uint32)(block)
	const fixedSignature = 0xFEEF04BD
	if fields[0] != fixedSignature {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.%d", fields[2]>>16, fields[2]&0xFFFF, fields[3]>>16, fields[3]&0xFFFF)
}
