package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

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
		for i, r := range screens {
			pixels, err := winapi.Grab(r)
			if err != nil {
				checkErr = fmt.Errorf("capture monitor %d %v: %w", i, r, err)
				return
			}
			if pixels.Bounds() != r || pixels.RGBAAt(r.Min.X, r.Min.Y).A != 255 {
				checkErr = fmt.Errorf("capture bounds %v for monitor %d %v", pixels.Bounds(), i, r)
				return
			}
			t.Logf("captured monitor %d at %v", i, r)
		}
		r := screens[0]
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
		t.Logf("tested window geometry at %d DPI with %v across %d monitor(s)", dpi, target, len(screens))
	})
	if checkErr != nil {
		t.Fatal(checkErr)
	}
}

// TestNativeMonitorWindowGeometry checks physical placement and per-window DIP
// conversion on every connected monitor without reading desktop pixels.
func TestNativeMonitorWindowGeometry(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	var checkErr error
	mygo.RunOnMain(func() {
		monitors, err := winapi.MonitorBounds()
		if err != nil {
			checkErr = err
			return
		}
		for i, monitor := range monitors {
			width, height := min(260, monitor.Dx()), min(200, monitor.Dy())
			if width < 96 || height < 48 {
				checkErr = fmt.Errorf("monitor %d is too small for pointer geometry check: %v", i, monitor)
				return
			}
			target := image.Rectangle{Min: monitor.Min, Max: monitor.Min.Add(image.Pt(width, height))}
			w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: width, Height: height, Frameless: true, Content: ui.View(func(*ui.Context) {})})
			func() {
				defer w.Destroy()
				hwnd := w.NativeHandle()
				winapi.MakePixelWindow(hwnd)
				winapi.DisableActivation(hwnd)
				winapi.PlacePixels(hwnd, target)
				if actual := winapi.WindowPixels(hwnd); actual != target {
					checkErr = fmt.Errorf("monitor %d window rectangle %v, want %v", i, actual, target)
					return
				}
				dpi := winapi.DPIForWindow(hwnd)
				if dpi == 0 {
					checkErr = fmt.Errorf("monitor %d window has no DPI", i)
					return
				}
				want := target.Min.Add(image.Pt(int(dpi), int((dpi+1)/2)))
				if got := winapi.PointerPixels(hwnd, 96, 48); got != want {
					checkErr = fmt.Errorf("monitor %d pointer mapped to %v at %d DPI, want %v", i, got, dpi, want)
					return
				}
				t.Logf("monitor %d: %v at %d DPI; pixel placement and DIP conversion passed", i, monitor, dpi)
			}()
			if checkErr != nil {
				return
			}
		}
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

func TestNativeHotkeyOpensAndFocusesLauncher(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" || os.Getenv("WINBOX_NATIVE_HOTKEY") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 and WINBOX_NATIVE_HOTKEY=1; press the test chord in the desktop session")
	}
	const key = "Ctrl+Alt+Shift+F9"
	app := application{preferences: config.Preferences{Search: config.SearchOptions{Limit: 8}}}
	app.launcher.preferences = &app.preferences
	registered := make(chan error, 1)
	mygo.RunOnMain(func() { registered <- app.register(0, key) })
	if err := <-registered; err != nil {
		t.Skipf("test hotkey is already reserved: %v", err)
	}
	t.Cleanup(func() {
		done := make(chan struct{})
		mygo.RunOnMain(func() {
			mygo.GlobalShortcut.Unregister(key)
			if app.launcher.window != nil {
				app.launcher.window.Hide()
				app.launcher.window.Destroy()
				app.launcher.window = nil
			}
			close(done)
		})
		<-done
	})

	t.Logf("press %s in the WinBox desktop now", key)
	deadline := time.Now().Add(30 * time.Second)
	var visible, focused bool
	for time.Now().Before(deadline) {
		state := make(chan [2]bool, 1)
		mygo.RunOnMain(func() {
			w := app.launcher.window
			state <- [2]bool{w != nil && w.IsVisible(), w != nil && w.IsFocused()}
		})
		result := <-state
		visible, focused = result[0], result[1]
		if visible && focused {
			t.Log("registered global hotkey opened and focused the launcher")
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("registered hotkey did not open and focus launcher: visible=%v focused=%v", visible, focused)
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
