package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/config"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

type setupPhase uint8

const (
	setupReady setupPhase = iota
	setupWorking
	setupDone
	setupPartial
)

const (
	setupWidth           = 540
	setupInstallHeight   = 360
	setupUninstallHeight = 420
)

func main() {
	os.Exit(run())
}

func run() int {
	request, err := parseRequest(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	configDirectory, err := os.UserConfigDir()
	if err == nil {
		if preferences, err := config.Load(filepath.Join(configDirectory, userDataFolder, "settings.json")); err == nil {
			design.SetAccent(preferences.AccentColor)
		}
	}
	mygo.App.SetName("WinBox Setup")
	var window *mygo.Window
	phase := ui.NewSignal(setupReady)
	action := "安装"
	height := setupInstallHeight
	if request.uninstall {
		action = "卸载"
		height = setupUninstallHeight
	}
	mygo.App.WhenReady(func() {
		window = design.NewWindow(mygo.WindowOptions{
			Title: action + " WinBox", Width: setupWidth, Height: height, MinWidth: setupWidth, MinHeight: height,
			Frameless: true, Hidden: true, Transparent: true, Content: design.View(func() {
				setupView(func() *mygo.Window { return window }, request, action, configDirectory, phase)
			}),
		})
		winapi.RoundWindow(window.NativeHandle())
		winapi.TrimCaption(window.NativeHandle())
		window.OnClose(func(event *mygo.CloseEvent) {
			if phase.Peek() == setupWorking {
				event.PreventDefault()
			}
		})
		window.OnClosed(mygo.App.Quit)
		window.Show()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if phase.Peek() == setupDone {
		return 0
	}
	if phase.Peek() == setupPartial {
		return 2
	}
	return 1
}
