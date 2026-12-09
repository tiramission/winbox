package main

import (
	"image"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	shortcutHintFadeIn  = 180 * time.Millisecond
	shortcutHintHold    = 1500 * time.Millisecond
	shortcutHintFadeOut = 220 * time.Millisecond

	// The window is exactly the card, so its rounded corners cut the desktop
	// and nothing else shows around it.
	shortcutHintPadding = 14
	shortcutHintInset   = 16
	shortcutHintGap     = 11
	shortcutHintBar     = 3
	shortcutHintRadius  = 14
	// shortcutHintTitle is the room the action name takes, and
	// shortcutHintLine the room the keycaps take under it.
	shortcutHintTitle = 21
	shortcutHintLine  = 19
	// shortcutHintRise is how far, in DIPs, the card travels while it fades in.
	shortcutHintRise = 10
)

// show draws one shortcut as a small floating card: an accent mark, what the
// shortcut does and the keys that trigger it. The window stays click-through
// and never takes the focus, so it can appear over whatever the shortcut just
// opened.
func (hint *shortcutHint) show(key, action string) {
	hint.clear()
	area := winapi.MonitorWorkArea(winapi.CursorPosition())
	if area.Empty() {
		return
	}
	const initialWidth = 200
	var keys []string
	if key != "" {
		keys = strings.Split(key, "+")
	}
	// A message without keys (a failed action, say) is a single line.
	height := 2*shortcutHintPadding + shortcutHintTitle
	if len(keys) != 0 {
		height += design.SpaceXS + shortcutHintLine
	}
	var window *mygo.Window
	var measuredWidth int
	window = design.NewWindow(mygo.WindowOptions{
		Title: "WinBox 快捷键提示", Width: initialWidth, Height: height, Hidden: true,
		Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, IgnoreMouseEvents: true,
		Transparent: true, Content: design.View(func() {
			ui.Current().Root().Style(s.Background(s.Transparent))

			// Measure both lines before laying them out, so the card hugs its
			// content instead of leaving a wide empty half.
			titleWidth := ui.ShapeText(action, s.Of(s.FontSize(design.FontCard), s.FontWeight(s.Bold)), 0).Width
			var keysWidth float32
			for i, part := range keys {
				if i > 0 {
					keysWidth += design.SpaceXS
				}
				keyWidth := ui.ShapeText(part, s.Of(s.FontSize(design.FontKeycap), s.FontWeight(s.Semibold)), 0).Width
				keysWidth += max(float32(design.KeycapHintMinWidth), keyWidth+2*design.KeycapHintPadding+2)
			}
			width := int(math.Ceil(float64(2*shortcutHintInset + shortcutHintBar + shortcutHintGap + max(titleWidth, keysWidth))))
			width = max(min(width, 460), 96)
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

			card := ui.Row().Style(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Align(s.Center), s.Gap(shortcutHintGap),
				s.Padding(0, shortcutHintInset),
				s.Radius(shortcutHintRadius),
			)
			card.Style(
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Text.Alpha(0.12)),
			)
			card.Children(func() {
				// The accent mark identifies WinBox without an app icon and
				// anchors the two lines beside it.
				barHeight := float32(shortcutHintTitle + design.SpaceXS + shortcutHintLine)
				if len(keys) == 0 {
					barHeight = shortcutHintTitle
				}
				ui.Box().Style(
					s.Width(shortcutHintBar), s.Height(barHeight), s.NoShrink(true),
					s.Radius(shortcutHintBar/2), s.Background(design.Accent),
				)
				ui.Column().Style(s.Shrink(1), s.MinWidth(0), s.Gap(design.SpaceXS), s.Justify(s.Center)).Children(func() {
					ui.Text(action).Style(
						s.Shrink(1), s.MinWidth(0), s.Height(shortcutHintTitle),
						s.FontSize(design.FontCard), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text),
						s.NoWrap(true), s.MaxLines(1), s.Ellipsis("…"),
					)
					if len(keys) != 0 {
						ui.Row().Style(s.Height(shortcutHintLine), s.Align(s.Center), s.Gap(design.SpaceXS)).Children(func() {
							for _, part := range keys {
								design.KeycapHint(part)
							}
						})
					}
				})
			})
		}),
	})
	hint.window = window
	hwnd := window.NativeHandle()
	winapi.MakePixelWindow(hwnd)
	winapi.RoundWindow(hwnd)
	winapi.DisableActivation(hwnd)
	width := measuredWidth
	if width == 0 {
		width = initialWidth
	}
	target := placeShortcutHint(window, area, width, height)
	window.SetOpacity(0)
	window.ShowInactive()
	hint.animate(window, target, time.Now())
}

// placeShortcutHint sizes the window to width and puts it at the bottom of the
// monitor's work area, centred, and returns the rectangle in screen pixels.
func placeShortcutHint(window *mygo.Window, area image.Rectangle, width, height int) image.Rectangle {
	hwnd := window.NativeHandle()
	dpi := max(96, int(winapi.DPIForWindow(hwnd)))
	margin := 32 * dpi / 96
	width = min(width, max(1, (area.Dx()-2*margin)*96/dpi))
	window.SetSize(width, height)
	size := winapi.WindowPixels(hwnd).Size()
	at := image.Pt(area.Min.X+(area.Dx()-size.X)/2, area.Max.Y-size.Y-margin)
	target := image.Rectangle{Min: at, Max: at.Add(size)}
	winapi.PlacePixels(hwnd, target)
	return target
}

// animate fades the card in while it rises the last few pixels, holds it, then
// fades it out with a slight drift upwards.
func (hint *shortcutHint) animate(window *mygo.Window, target image.Rectangle, started time.Time) {
	if window.IsDestroyed() {
		return
	}
	elapsed := time.Since(started)
	fadeOutAt := shortcutHintFadeIn + shortcutHintHold
	next := 16 * time.Millisecond
	dpi := max(96, int(winapi.DPIForWindow(window.NativeHandle())))
	rise := shortcutHintRise * dpi / 96
	offset := 0
	switch {
	case elapsed < shortcutHintFadeIn:
		progress := float64(elapsed) / float64(shortcutHintFadeIn)
		eased := 1 - math.Pow(1-progress, 3)
		window.SetOpacity(eased)
		offset = int(math.Round(float64(rise) * (1 - eased)))
	case elapsed < fadeOutAt:
		window.SetOpacity(1)
		next = fadeOutAt - elapsed
	case elapsed < fadeOutAt+shortcutHintFadeOut:
		progress := float64(elapsed-fadeOutAt) / float64(shortcutHintFadeOut)
		window.SetOpacity(1 - progress*progress)
		offset = -int(math.Round(float64(rise) * 0.4 * progress))
	default:
		hint.clear()
		return
	}
	winapi.PlacePixels(window.NativeHandle(), target.Add(image.Pt(0, offset)))
	hint.timer = time.AfterFunc(next, func() {
		mygo.RunOnMain(func() {
			if hint.window == window {
				hint.animate(window, target, started)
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
