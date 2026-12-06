package main

import (
	"image"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

type shortcutHint struct {
	window *mygo.Window
	timer  *time.Timer
}

func (a *application) showShortcutHint(key, action string) {
	if !a.preferences.HideShortcutHints {
		a.shortcutHint.show(key, action)
	}
}

const (
	shortcutHintFadeIn  = 160 * time.Millisecond
	shortcutHintHold    = 1450 * time.Millisecond
	shortcutHintFadeOut = 200 * time.Millisecond
)

func (hint *shortcutHint) show(key, action string) {
	hint.clear()
	area := winapi.MonitorWorkArea(winapi.CursorPosition())
	if area.Empty() {
		return
	}
	const initialWidth, height, padding, keyGap = 340, 64, 18, 4
	keys := strings.Split(key, "+")
	var window *mygo.Window
	var measuredWidth int
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: "WinBox 快捷键提示", Width: initialWidth, Height: height, Hidden: true,
		Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, IgnoreMouseEvents: true,
		Transparent: true, Vibrancy: mygo.VibrancyAcrylic, Content: ui.View(func(ctx *ui.Context) {
			theme.Apply(ctx)
			ctx.Root().Background(ui.Transparent)
			palette := ctx.Theme()
			textWidth, _ := ctx.MeasureText(0, ui.Span{Text: action, Size: design.FontBody, Weight: 700})
			contentWidth := textWidth + 2*padding + 2*design.SpaceS + 1 + float32(keyGap*(len(keys)-1))
			for _, part := range keys {
				keyWidth, _ := ctx.MeasureText(0, ui.Span{Text: part, Size: design.FontKeycap})
				contentWidth += max(float32(design.KeycapMinWidth), keyWidth+2*design.KeycapPadding+2)
			}
			width := min(480, int(math.Ceil(float64(contentWidth))))
			if width != measuredWidth {
				measuredWidth = width
				if window != nil {
					window.Update(func() {
						if hint.window == window && measuredWidth == width {
							placeShortcutHint(window, area, width, height)
						}
					})
				}
			}
			panel := ui.Row(ctx).Fill().Center().Gap(design.SpaceS).Padding(0, padding)
			if !ctx.Vibrancy() {
				panel.Radius(14).Background(palette.Background.Alpha(0.74)).Border(1, palette.Text.Alpha(0.12))
			}
			panel.Children(func() {
				ui.Row(ctx).Shrink(0).AlignItems(ui.Center).Gap(keyGap).Children(func() {
					for _, part := range keys {
						design.Keycap(ctx, part)
					}
				})
				ui.Box(ctx).Width(1).Height(20).Shrink(0).Background(palette.Border)
				components.Text(ctx, action).Shrink(1).MinWidth(0).FontSize(design.FontBody).
					Bold().TextColor(palette.Text).SingleLine().Ellipsis("…")
			})
		}),
	})
	hint.window = window
	hwnd := window.NativeHandle()
	winapi.MakePixelWindow(hwnd)
	winapi.RoundWindow(hwnd)
	winapi.DisableActivation(hwnd)
	winapi.PlacePixels(hwnd, image.Rectangle{Min: area.Min, Max: area.Min.Add(image.Pt(initialWidth, height))})
	width := measuredWidth
	if width == 0 {
		width = initialWidth
	}
	placeShortcutHint(window, area, width, height)
	window.SetOpacity(0)
	window.ShowInactive()
	hint.animate(window, time.Now())
}

func placeShortcutHint(window *mygo.Window, area image.Rectangle, width, height int) {
	hwnd := window.NativeHandle()
	dpi := max(96, int(winapi.DPIForWindow(hwnd)))
	margin := 32 * dpi / 96
	width = min(width, max(1, (area.Dx()-2*margin)*96/dpi))
	window.SetSize(width, height)
	size := winapi.WindowPixels(hwnd).Size()
	at := image.Pt(area.Min.X+(area.Dx()-size.X)/2, area.Max.Y-size.Y-margin)
	winapi.PlacePixels(hwnd, image.Rectangle{Min: at, Max: at.Add(size)})
}

func (hint *shortcutHint) animate(window *mygo.Window, started time.Time) {
	elapsed := time.Since(started)
	fadeOutAt := shortcutHintFadeIn + shortcutHintHold
	next := 16 * time.Millisecond
	switch {
	case elapsed < shortcutHintFadeIn:
		progress := float64(elapsed) / float64(shortcutHintFadeIn)
		window.SetOpacity(progress * (2 - progress))
	case elapsed < fadeOutAt:
		window.SetOpacity(1)
		next = fadeOutAt - elapsed
	case elapsed < fadeOutAt+shortcutHintFadeOut:
		progress := float64(elapsed-fadeOutAt) / float64(shortcutHintFadeOut)
		window.SetOpacity(1 - progress*progress)
	default:
		hint.clear()
		return
	}
	hint.timer = time.AfterFunc(next, func() {
		mygo.RunOnMain(func() {
			if hint.window == window {
				hint.animate(window, started)
			}
		})
	})
}

func (hint *shortcutHint) clear() {
	if hint.timer != nil {
		hint.timer.Stop()
		hint.timer = nil
	}
	if hint.window != nil {
		hint.window.Destroy()
		hint.window = nil
	}
}
