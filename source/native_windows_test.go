package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"golang.org/x/sys/windows"

	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/winapi"
)

func TestMain(m *testing.M) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "winbox-smoke-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	mygo.App.SetName("WinBox native smoke")
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.OnWindowAllClosed(func() {})
	result := make(chan int, 1)
	mygo.App.WhenReady(func() { go func() { result <- m.Run(); mygo.App.Quit() }() })
	code := 1
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = <-result
	}
	if err := os.Remove(filepath.Join(dir, "window-state.json")); err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, err)
	}
	_ = os.Remove(dir)
	os.Exit(code)
}

func TestNativeCaptureGeometry(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	var checkErr error
	mygo.RunOnMain(func() {
		screens, err := winapi.MonitorBounds()
		if err != nil {
			checkErr = err
			return
		}
		r := screens[0]
		pixels, err := winapi.Grab(r)
		if err != nil {
			checkErr = err
			return
		}
		if pixels.Bounds() != r || pixels.RGBAAt(r.Min.X, r.Min.Y).A != 255 {
			checkErr = fmt.Errorf("capture bounds %v for monitor %v", pixels.Bounds(), r)
			return
		}
		w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 260, Height: 200, Frameless: true, Content: ui.View(func(*ui.Context) {})})
		defer w.Destroy()
		hwnd := w.NativeHandle()
		winapi.MakePixelWindow(hwnd)
		winapi.DisableActivation(hwnd)
		target := image.Rectangle{Min: r.Min.Add(image.Pt(96, 96)), Max: r.Min.Add(image.Pt(396, 336))}
		winapi.PlacePixels(hwnd, target)
		if actual := winapi.WindowPixels(hwnd); actual != target {
			checkErr = fmt.Errorf("pixel rectangle %v, want %v", actual, target)
			return
		}
		dpi := winapi.DPIForWindow(hwnd)
		if dpi == 0 {
			checkErr = fmt.Errorf("window has no DPI")
			return
		}
		if p := winapi.PointerPixels(hwnd, 96, 48); p != target.Min.Add(image.Pt(int(dpi), int((dpi+1)/2))) {
			checkErr = fmt.Errorf("pointer mapped to %v at %d DPI", p, dpi)
			return
		}
		t.Logf("captured %d monitor(s), tested window geometry at %d DPI with %v", len(screens), dpi, target)
	})
	if checkErr != nil {
		t.Fatal(checkErr)
	}
}

func TestNativeHotkeyConflictPreservesOriginal(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	var checkErr error
	mygo.RunOnMain(func() {
		const old = "Ctrl+Alt+Shift+F9"
		const next = "Ctrl+Alt+Shift+F10"
		const testID = 0x3421
		u32 := windows.NewLazySystemDLL("user32.dll")
		reg := u32.NewProc("RegisterHotKey")
		unreg := u32.NewProc("UnregisterHotKey")
		if ok, _, err := reg.Call(0, testID, 0x4007, 0x79); ok == 0 {
			checkErr = fmt.Errorf("reserve test hotkey: %w", err)
			return
		}
		defer unreg.Call(0, testID)
		a := application{path: path, preferences: config.Preferences{Features: [2]config.Feature{{Enabled: true, Key: old}, {Key: "Ctrl+Shift+F1"}}}}
		if err := a.register(0, old); err != nil {
			checkErr = err
			return
		}
		defer mygo.GlobalShortcut.Unregister(old)
		defer mygo.GlobalShortcut.Unregister(next)
		a.runtimeKeys[0] = old
		a.updateFeature(0, config.Feature{Enabled: true, Key: next})
		if a.problems[0] == "" || a.runtimeKeys[0] != old || !mygo.GlobalShortcut.IsRegistered(old) {
			checkErr = fmt.Errorf("conflict did not preserve original: active %q, error %q", a.runtimeKeys[0], a.problems[0])
			return
		}
		unreg.Call(0, testID)
		a.updateFeature(0, config.Feature{Enabled: true, Key: next})
		saved, err := config.Load(path)
		if err != nil || a.problems[0] != "" || saved.Features[0].Key != next || mygo.GlobalShortcut.IsRegistered(old) {
			checkErr = fmt.Errorf("replacement was not persisted: %q, %q, %v", saved.Features[0].Key, a.problems[0], err)
			return
		}
		t.Log("Windows rejected a separately reserved hotkey; original stayed registered until the replacement succeeded and was saved")
	})
	if checkErr != nil {
		t.Fatal(checkErr)
	}
}

func TestNativeShellImage(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	img := winapi.ShellImage(`shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`)
	if img == nil {
		t.Skip("Windows returned no image for the calculator app")
	}
	if img.Bounds().Dx() < 16 || img.Bounds().Dy() < 16 {
		t.Fatalf("icon too small: %v", img.Bounds())
	}
	t.Logf("UWP icon %v", img.Bounds())
}
