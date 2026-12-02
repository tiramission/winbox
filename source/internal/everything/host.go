package everything

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/winapi"
)

// waitTimeout is WAIT_TIMEOUT, the value WaitForSingleObject returns when the
// handle is still unsignaled after the requested time.
const waitTimeout uint32 = 0x102

const (
	hostMarker  = "host.pid"
	stopRequest = "host.stop"
	// hiddenWindow keeps a console program of Everything or ES from
	// allocating its own console window.
	hiddenWindow = windows.CREATE_NO_WINDOW
)

// StartHost launches the elevated helper that owns Everything's lifetime. This
// is the only place WinBox asks for administrator rights, and it only runs when
// the user presses the button in settings. The directory travels with the
// arguments because an elevated process started by the shell does not share
// WinBox's environment, so it must not derive the install path itself.
func StartHost(dir, program string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if info, err := os.Stat(program); err != nil || info.IsDir() {
		return fmt.Errorf("尚未安装 Everything")
	}
	params := fmt.Sprintf("--everything-host %d --everything-program %s --everything-dir %s",
		windows.GetCurrentProcessId(), syscall.EscapeArg(program), syscall.EscapeArg(dir))
	return winapi.RunElevated(executable, params)
}

// StopHost asks the running helper to finish. Everything never outlives
// WinBox, so this always stops the instance.
func StopHost(dir string) error {
	return os.WriteFile(filepath.Join(dir, stopRequest), []byte("stop"), 0o600)
}

// HostActive reports whether the helper left its marker, which decides between
// "starting" and "not running" in the settings page.
func HostActive(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, hostMarker))
	return err == nil
}

// RunHost is the elevated helper. It starts Everything as its child, waits for
// either WinBox or Everything to finish, and then leaves nothing behind: the
// only process that can end an elevated Everything is another elevated one.
// An empty program selects the copy WinBox manages, and an empty directory the
// one of this process.
func RunHost(parentPID uint32, program, dir string) error {
	if dir == "" {
		resolved, err := Dir()
		if err != nil {
			return err
		}
		dir = resolved
	}
	return runHost(dir, parentPID, program)
}

func runHost(dir string, parentPID uint32, program string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	stopFile := filepath.Join(dir, stopRequest)
	// A stop request left over from an earlier host is not meant for this one.
	_ = os.Remove(stopFile)
	marker := filepath.Join(dir, hostMarker)
	if err := os.WriteFile(marker, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	defer os.Remove(marker)
	defer os.Remove(stopFile)

	// Only one helper may own the instance. A second launch just leaves.
	mutexName, _ := windows.UTF16PtrFromString(`Local\WinBox-Everything-Host`)
	mutex, err := windows.CreateMutex(nil, false, mutexName)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil
	}
	if err == nil {
		defer windows.CloseHandle(mutex)
	}

	parent, err := windows.OpenProcess(windows.SYNCHRONIZE, false, parentPID)
	if err != nil {
		return fmt.Errorf("无法监视 WinBox 进程：%w", err)
	}
	defer windows.CloseHandle(parent)

	if program == "" {
		program = filepath.Join(dir, "everything.exe")
	}
	if _, err := os.Stat(program); err != nil {
		return fmt.Errorf("尚未安装 Everything")
	}
	config := filepath.Join(dir, "Everything.ini")
	database := filepath.Join(dir, "Everything.db")

	health, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	running := instanceRunning(health, filepath.Join(dir, "es.exe"))
	cancel()

	var child windows.Handle
	if !running {
		_ = prepareConfig(dir)
		cmd := exec.Command(program, "-instance", Instance, "-config", config, "-db", database, "-startup")
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: hiddenWindow}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("无法启动 Everything：%w", err)
		}
		defer func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
				_, _ = cmd.Process.Wait()
			}
		}()
		if handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid)); err == nil {
			child = handle
			defer windows.CloseHandle(child)
		}
	}

	handles := []windows.Handle{parent}
	if child != 0 {
		handles = append(handles, child)
	}
	for {
		event, waitErr := windows.WaitForMultipleObjects(handles, false, 150)
		switch {
		case waitErr == nil && event == windows.WAIT_OBJECT_0:
			// WinBox is gone.
			return stopEverything(program, dir, child)
		case waitErr == nil && event == windows.WAIT_OBJECT_0+1:
			// Everything ended on its own; nothing to clean up.
			return nil
		case waitErr != nil && !errors.Is(waitErr, windows.ERROR_TIMEOUT):
			// A handle stopped working. Take Everything down rather than
			// leave it running with no one watching it.
			_ = stopEverything(program, dir, child)
			return waitErr
		}
		if _, readErr := os.ReadFile(stopFile); readErr == nil {
			_ = os.Remove(stopFile)
			return stopEverything(program, dir, child)
		}
	}
}

// stopEverything asks the instance to exit and terminates it if it does not
// answer. Everything can hang while the database is busy, so this never waits
// without a bound.
// stopEverything asks the instance to exit and waits for it, terminating only a
// process that hangs. Everything 1.4.1.1032 never returns from "-exit -wait"
// and leaves the instance running, so the wait is done on the process handle
// instead.
func stopEverything(program, dir string, child windows.Handle) error {
	_ = StopInstance(program, dir)
	if child == 0 {
		return nil
	}
	// A normal exit saves the database and closes within a few hundred
	// milliseconds; this bound only covers a hung process.
	event, err := windows.WaitForSingleObject(child, 3000)
	if err == nil && event == waitTimeout {
		_ = windows.TerminateProcess(child, 1)
	}
	return nil
}

func instanceRunning(ctx context.Context, esPath string) bool {
	if _, err := os.Stat(esPath); err != nil {
		return false
	}
	cmd := exec.CommandContext(ctx, esPath, "-instance", Instance, "-get-everything-version")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: hiddenWindow}
	return cmd.Run() == nil
}

// StopInstance asks a running instance to exit without a helper watching it.
// It returns once the request is sent; the caller waits for the process itself.
func StopInstance(program, dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "-instance", Instance, "-exit")
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: hiddenWindow}
	return cmd.Run()
}
