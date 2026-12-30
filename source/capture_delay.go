package main

import (
	"fmt"
	"image"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/icons"
	"github.com/tiramission/winbox/source/internal/winapi"
)

type delayState struct {
	window    *mygo.Window
	timer     *time.Timer
	deadline  time.Time
	remaining ui.Signal[int]
}

func (c *capture) startDelay(s *selection, seconds int) {
	if c.active != s || s.toolbar == nil || s.region.Empty() || s.dragging || s.draftFlat != nil || s.dialogOpen {
		return
	}
	if s.delay != nil {
		if s.delay.window != nil {
			c.resetDelay(s, s.delay, seconds)
		}
		return
	}
	c.commitText(s)
	s.problem = ""
	delay := &delayState{}
	s.delay = delay
	s.toolbar.Hide()
	s.hideDesktopOverlays()
	winapi.RestoreForeground(s.previous)

	const width, height = 290, 76
	delay.window = design.NewWindow(mygo.WindowOptions{
		Title: "延时截图", Width: width, Height: height, Frameless: true, Hidden: true,
		Transparent: true, AlwaysOnTop: true, SkipTaskbar: true, DisableResize: true,
		Content: design.FloatingView(func() {
			design.FloatingRoot(design.RadiusFloating)
			ui.Shortcut(0, ui.KeyEscape, func() { c.cancelDelay(s) })
			for _, option := range []struct {
				key     ui.Key
				seconds int
			}{{ui.Key1, 1}, {ui.Key3, 3}, {ui.Key5, 5}} {
				ui.Shortcut(ui.Shift, option.key, func() { c.resetDelay(s, delay, option.seconds) })
			}
			design.GlassFace(style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Direction(style.Vertical),
				style.Padding(6, 10), style.Gap(4)), func() {
				name := "当前选区"
				if s.windowTarget != 0 {
					name = "当前窗口"
				}
				ui.Row().Style(style.Align(style.Center), style.Gap(design.SpaceS)).Children(func() {
					ui.Icon(icons.Timer()).Style(style.Width(16), style.Height(16), style.TextColor(style.Palette.Accent))
					ui.Text(func() string { return fmt.Sprintf("%d 秒后重新捕获%s", delay.remaining.Get(), name) }).
						Style(style.FontSize(design.FontBody), style.FontWeight(style.Semibold))
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(4)).Children(func() {
					for _, duration := range []int{1, 3, 5} {
						design.Button(fmt.Sprintf("%d 秒", duration), design.ButtonGhost).
							Style(style.Padding(3, 8)).OnClick(func() { c.resetDelay(s, delay, duration) })
					}
					ui.Spacer()
					design.Button("取消", design.ButtonGhost).Style(style.Padding(3, 8)).OnClick(func() { c.cancelDelay(s) })
				})
			})
		}),
	})
	delay.window.OnClosed(func() {
		if c.active == s && s.delay == delay && delay.window != nil {
			delay.window = nil
			c.cancelDelay(s)
		}
	})
	area := winapi.MonitorWorkArea(winapi.CursorPosition())
	if !area.Empty() {
		hwnd := delay.window.NativeHandle()
		winapi.MakePixelWindow(hwnd)
		// Put the timer on the cursor's monitor before asking Windows for its DPI.
		winapi.PlacePixels(hwnd, image.Rectangle{Min: area.Min, Max: area.Min.Add(image.Pt(width, height))})
		dpi := int(winapi.DPIForWindow(hwnd))
		if dpi == 0 {
			dpi = 96
		}
		size := image.Pt((width*dpi+48)/96, (height*dpi+48)/96)
		at := image.Pt(max(area.Min.X, area.Max.X-size.X-12), area.Min.Y+12)
		winapi.PlacePixels(hwnd, image.Rectangle{Min: at, Max: at.Add(size)})
	}
	c.resetDelay(s, delay, seconds)
	delay.window.ShowInactive()
}

func (c *capture) resetDelay(s *selection, delay *delayState, seconds int) {
	if s.delay != delay || delay.window == nil || seconds <= 0 {
		return
	}
	if delay.timer != nil {
		delay.timer.Stop()
	}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	delay.deadline = deadline
	delay.remaining.Set(seconds)
	c.scheduleDelayTick(s, delay, deadline)
}

func (c *capture) scheduleDelayTick(s *selection, delay *delayState, deadline time.Time) {
	delay.timer = time.AfterFunc(min(time.Second, time.Until(deadline)), func() {
		mygo.RunOnMain(func() { c.tickDelay(s, delay, deadline) })
	})
}

func (c *capture) tickDelay(s *selection, delay *delayState, deadline time.Time) {
	if c.active != s || s.delay != delay || delay.deadline != deadline {
		return
	}
	if remaining := time.Until(deadline); remaining > 0 {
		delay.remaining.Set(int((remaining + time.Second - 1) / time.Second))
		c.scheduleDelayTick(s, delay, deadline)
	} else {
		c.finishDelay(s, delay)
	}
}

func (s *selection) closeDelay() {
	delay := s.delay
	s.delay = nil
	if delay == nil {
		return
	}
	if delay.timer != nil {
		delay.timer.Stop()
	}
	if delay.window != nil {
		delay.window.Destroy()
	}
}

func (c *capture) cancelDelay(s *selection) {
	if c.active != s || s.delay == nil {
		return
	}
	c.rememberDelayForeground(s, s.delay)
	s.closeDelay()
	c.resumeCapture(s)
}

func (c *capture) rememberDelayForeground(s *selection, delay *delayState) {
	if hwnd := winapi.ForegroundWindow(); hwnd != 0 &&
		(delay.window == nil || hwnd != delay.window.NativeHandle()) {
		s.previous = hwnd
	}
}

func (c *capture) finishDelay(s *selection, delay *delayState) {
	c.rememberDelayForeground(s, delay)
	window := delay.window
	delay.window = nil
	if window != nil {
		window.Destroy()
	}
	winapi.FlushDesktopComposition()
	if hwnd := s.windowTarget; hwnd != 0 {
		go func() {
			pixels, err := winapi.GrabWindow(hwnd)
			mygo.RunOnMain(func() {
				if c.active != s || s.delay != delay {
					return
				}
				if err != nil {
					s.problem = "延时截图失败：" + err.Error()
				} else {
					s.replaceWindowImage(pixels)
				}
				s.closeDelay()
				c.resumeCapture(s)
			})
		}()
		return
	}
	// Keep the frozen desktop coherent, including pixels just outside the
	// selection that can become visible if it is resized afterwards.
	pixels := make([]*image.RGBA, len(s.frames))
	for i, frame := range s.frames {
		fresh, err := winapi.Grab(frame.bounds)
		if err != nil {
			s.problem = "延时截图失败：" + err.Error()
			s.closeDelay()
			c.resumeCapture(s)
			return
		}
		pixels[i] = fresh
	}
	for i := range s.frames {
		frame := &s.frames[i]
		frame.pixels = pixels[i]
		frame.picture.Update(frame.pixels)
	}
	s.resetMosaic()
	s.closeDelay()
	c.resumeCapture(s)
}

func (s *selection) replaceWindowImage(pixels *image.RGBA) {
	offset := pixels.Bounds().Min.Sub(s.region.Min)
	for _, annotations := range [][]annotation{s.annotations, s.redo} {
		for i := range annotations {
			a := &annotations[i]
			for j := range a.points {
				a.points[j] = a.points[j].Add(offset)
			}
			a.flatOrigin = a.flatOrigin.Add(offset)
		}
	}
	s.region = pixels.Bounds()
	s.windowPixels = pixels
	s.windowPicture = ui.NewBitmap(pixels)
	s.resetMosaic()
}

func (s *selection) resetMosaic() {
	s.mosaicColors = nil
	for _, annotations := range [][]annotation{s.annotations, s.redo} {
		for i := range annotations {
			a := &annotations[i]
			if a.tool == toolMosaic {
				a.flat, a.picture = nil, nil
			}
		}
	}
}

func (c *capture) resumeCapture(s *selection) {
	for _, frame := range s.frames {
		frame.window.ShowInactive()
	}
	s.taskbars = winapi.LowerTaskbars(s.taskbars)
	c.invalidateSelection(s)
	c.positionToolbar(s)
	s.toolbar.ShowInactive()
	s.toolbar.Focus()
	s.toolbarChanges.Update(func(n uint64) uint64 { return n + 1 })
	c.raiseSelection(s)
}

func (s *selection) hideDesktopOverlays() {
	for _, frame := range s.frames {
		frame.window.Hide()
	}
	winapi.RestoreTaskbars(s.taskbars)
	s.taskbars = nil
}
