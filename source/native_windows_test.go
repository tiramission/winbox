package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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
		w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 260, Height: 200, Frameless: true, Content: ui.View(func() {})})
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

func TestNativePinClickThrough(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	var checkErr error
	var lower, upper *mygo.Window
	var at image.Point
	mygo.RunOnMain(func() {
		screens, err := winapi.MonitorBounds()
		if err != nil {
			checkErr = err
			return
		}
		bounds := image.Rect(100, 100, 340, 300).Add(screens[0].Min)
		at = bounds.Min.Add(bounds.Size().Div(2))
		content := ui.View(func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(60, 120, 180))) })
		lower = mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, Content: content})
		upper = mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, Content: content})
		for _, window := range []*mygo.Window{lower, upper} {
			winapi.PlacePixels(window.NativeHandle(), bounds)
			window.ShowInactive()
			winapi.PlacePixels(window.NativeHandle(), bounds)
		}
	})
	if checkErr != nil {
		t.Fatal(checkErr)
	}
	defer mygo.RunOnMain(func() { upper.Destroy(); lower.Destroy() })
	user32 := windows.NewLazySystemDLL("user32.dll")
	windowFromPoint := user32.NewProc("WindowFromPoint")
	getAncestor := user32.NewProc("GetAncestor")
	waitHit := func(window *mygo.Window) {
		t.Helper()
		var hit, expected uintptr
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			mygo.RunOnMain(func() {
				expected = window.NativeHandle()
				hwnd, _, _ := windowFromPoint.Call(uintptr(uint32(at.X)) | uintptr(uint32(at.Y))<<32)
				hit, _, _ = getAncestor.Call(hwnd, 2)
			})
			if hit == expected {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("hit %v at %v, want %v", hit, at, expected)
	}
	waitHit(upper)
	pin := &pinWindow{window: upper}
	other := &pinWindow{window: lower}
	capturer := &capture{pins: []*pinWindow{pin, other}}
	mygo.RunOnMain(func() {
		upper.SetOpacity(0.6)
		pin.setClickThrough(true)
		pin.setClickThrough(true)
	})
	waitHit(lower)
	if upper.Opacity() != 0.42 {
		t.Fatalf("click-through opacity = %v, want 0.42", upper.Opacity())
	}
	mygo.RunOnMain(func() {
		other.setClickThrough(true)
		capturer.pinsMenu().Submenu[3].Submenu[0].Click(nil, nil)
	})
	waitHit(upper)
	if upper.IgnoresMouseEvents() || upper.Opacity() != 0.6 || !lower.IgnoresMouseEvents() {
		t.Fatal("restoring one pin did not preserve its opacity and the other pin's pass-through")
	}
}

func TestNativeCloseWindowHotkey(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	closed := make(chan struct{})
	var window *mygo.Window
	var registerErr error
	app := &application{preferences: config.Preferences{CommandHotkeys: config.DefaultCommandHotkeys()}}
	const testKey = "Ctrl+Alt+Shift+Q"
	for index, entry := range app.preferences.CommandHotkeys {
		if entry.ID == config.CloseWindowHotkeyID {
			app.preferences.CommandHotkeys[index].Key = testKey
		}
	}
	mygo.RunOnMain(func() {
		registerErr = app.registerCommandHotkey(config.CloseWindowHotkeyID, testKey)
		if registerErr == nil {
			window = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox close hotkey test", Width: 320, Height: 220, Content: ui.View(func() {})})
			window.OnClosed(func() { close(closed) })
			window.Focus()
		}
	})
	if registerErr != nil {
		t.Fatal(registerErr)
	}
	defer mygo.RunOnMain(func() {
		mygo.GlobalShortcut.Unregister(testKey)
		window.Destroy()
		app.shortcutHint.clear()
	})

	keyboardEvent := windows.NewLazySystemDLL("user32.dll").NewProc("keybd_event")
	const alt, control, shift, q, keyUp = 0x12, 0x11, 0x10, 0x51, 2
	if winapi.ForegroundWindow() != window.NativeHandle() {
		keyboardEvent.Call(alt, 0, 0, 0)
		keyboardEvent.Call(alt, 0, keyUp, 0)
		mygo.RunOnMain(window.Focus)
	}
	deadline := time.Now().Add(2 * time.Second)
	for winapi.ForegroundWindow() != window.NativeHandle() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if winapi.ForegroundWindow() != window.NativeHandle() {
		t.Fatal("test window did not receive foreground focus")
	}
	for _, key := range []uintptr{control, alt, shift, q} {
		keyboardEvent.Call(key, 0, 0, 0)
	}
	for _, key := range []uintptr{q, shift, alt, control} {
		keyboardEvent.Call(key, 0, keyUp, 0)
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("close shortcut did not close the test window")
	}
	var shown, inactive bool
	mygo.RunOnMain(func() {
		if hint := app.shortcutHint.window; hint != nil {
			shown = hint.IsVisible() && hint.IgnoresMouseEvents()
			inactive = winapi.ForegroundWindow() != hint.NativeHandle()
		}
	})
	if !shown || !inactive {
		t.Fatal("close shortcut did not show a non-activating shortcut hint")
	}
	expires := time.Now().Add(3 * time.Second)
	for time.Now().Before(expires) {
		var dismissed bool
		mygo.RunOnMain(func() { dismissed = app.shortcutHint.window == nil })
		if dismissed {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("shortcut hint did not close after fading out")
}

func TestNativeWindowsSearchHotkey(t *testing.T) {
	if os.Getenv("WINBOX_NATIVE_SMOKE") != "1" {
		t.Skip("requires WINBOX_NATIVE_SMOKE=1 in a desktop session")
	}
	const shortcut = "Ctrl+Space"
	app := &application{preferences: config.Preferences{
		CommandHotkeys:    config.DefaultCommandHotkeys(),
		HideShortcutHints: true,
	}}
	var registerErr error
	mygo.RunOnMain(func() {
		registerErr = app.registerCommandHotkey(config.WindowsSearchHotkeyID, shortcut)
	})
	if registerErr != nil {
		t.Fatal(registerErr)
	}
	defer mygo.RunOnMain(func() { mygo.GlobalShortcut.Unregister(shortcut) })
	user32 := windows.NewLazySystemDLL("user32.dll")
	keyboardEvent := user32.NewProc("keybd_event")
	foregroundBefore := winapi.ForegroundWindow()
	const control, space, escape, keyUp = 0x11, 0x20, 0x1B, 2
	keyboardEvent.Call(control, 0, 0, 0)
	keyboardEvent.Call(space, 0, 0, 0)
	keyboardEvent.Call(space, 0, keyUp, 0)
	keyboardEvent.Call(control, 0, keyUp, 0)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		foreground := winapi.ForegroundWindow()
		if foreground != 0 && foreground != foregroundBefore {
			var pid uint32
			if _, err := windows.GetWindowThreadProcessId(windows.HWND(foreground), &pid); err == nil {
				process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
				if err == nil {
					var path [1024]uint16
					size := uint32(len(path))
					err = windows.QueryFullProcessImageName(process, 0, &path[0], &size)
					windows.CloseHandle(process)
					if err == nil && filepath.Base(windows.UTF16ToString(path[:size])) == "SearchHost.exe" {
						keyboardEvent.Call(escape, 0, 0, 0)
						keyboardEvent.Call(escape, 0, keyUp, 0)
						return
					}
				}
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("Ctrl+Space did not bring Windows Search to the foreground")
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
