package main

import (
	"fmt"
	"image"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/icons"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

const (
	captureModeWidth        = 312
	captureModeHeight       = 42
	captureWindowRowHeight  = 44
	captureWindowListHeader = 34
	captureWindowListStatus = 27
	captureWindowListGap    = 6
)

func (c *capture) showCaptureModes(s *selection, monitor image.Rectangle) {
	const width, height = captureModeWidth, captureModeHeight
	s.modeBar = design.NewWindow(mygo.WindowOptions{
		Title: "截图模式", Width: width, Height: height, Hidden: true, Frameless: true,
		AlwaysOnTop: true, SkipTaskbar: true, Transparent: true,
		Content: design.FloatingView(func() {
			ui.Current().Root().Style(style.Background(style.Transparent))
			surface := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center))
			surface.OnHover(func(over bool) {
				if over && s.modeBar != nil && (s.hasCursor || !s.windowRect.Empty()) {
					s.modeBar.Update(func() {
						if c.active == s && s.modeBar != nil {
							s.hasCursor = false
							s.windowRect = image.Rectangle{}
							c.invalidateSelection(s)
						}
					})
				}
			})
			surface.Children(func() {
				windowMode := ui.NewMemo(func() bool { s.modeChanges.Get(); return s.pickWindow })
				displayMode := ui.NewMemo(func() bool { s.modeChanges.Get(); return s.pickDisplay })
				busy := func() bool { s.modeChanges.Get(); return s.windowBusy }
				design.FloatingPane(design.RadiusFloating,
					style.Of(style.Width(style.Fill), style.Height(captureModeHeight), style.NoShrink(true)),
					style.Of(style.Height(style.Fill), style.Direction(style.Horizontal), style.Padding(4), style.Gap(4), style.Align(style.Center)),
					func() {
						captureModeButton(icons.Crop(), "区域截图", func() bool { return !windowMode.Get() && !displayMode.Get() }, busy, func() { c.setCaptureMode(s, false) })
						captureModeButton(icons.Maximize(), "全屏截图", displayMode.Get, busy, func() { c.pickFullScreen(s, monitor) })
						captureModeButton(icons.AppWindow(), "窗口截图", windowMode.Get, busy, func() { c.setCaptureMode(s, true) })
					})
				ui.Show(windowMode, func() {
					ui.Box().Style(style.Height(captureWindowListGap), style.NoShrink(true))
					c.captureWindowList(s, monitor, busy)
				})
				ui.Show(displayMode, func() {
					ui.Box().Style(style.Height(captureWindowListGap), style.NoShrink(true))
					c.captureDisplayList(s)
				})
			})
		}),
	})
	hwnd := s.modeBar.NativeHandle()
	winapi.MakePixelWindow(hwnd)
	winapi.DisableActivation(hwnd)
	winapi.PlacePixels(hwnd, image.Rectangle{Min: monitor.Min, Max: monitor.Min.Add(image.Pt(width, height))})
	s.modeBar.SetSize(width, height)
	size := winapi.WindowPixels(hwnd).Size()
	at := image.Pt(monitor.Min.X+(monitor.Dx()-size.X)/2, monitor.Min.Y+12)
	bounds := image.Rectangle{Min: at, Max: at.Add(size)}
	winapi.PlacePixels(hwnd, bounds)
	s.modeBar.ShowInactive()
	winapi.PlacePixels(hwnd, bounds)
}

func (c *capture) captureWindowList(s *selection, monitor image.Rectangle, busy func() bool) {
	options := func() []winapi.CaptureWindow {
		s.modeChanges.Get()
		return s.windowOptions
	}
	design.FloatingPane(design.RadiusFloating,
		style.Of(style.Width(style.Fill)),
		style.Of(style.Direction(style.Vertical)),
		func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(captureWindowListHeader), style.NoShrink(true),
			style.Align(style.Center), style.Padding(0, 8, 0, 10)).Children(func() {
			ui.Text("选择窗口").Style(style.FontSize(design.FontButton), style.FontWeight(style.Bold), style.Grow(1))
			design.IconButton(icons.RefreshCw(), "刷新窗口列表", design.IconButtonCompact).
				Disabled(busy).OnClick(func() { c.refreshCaptureWindows(s) })
		})
		ui.Show(func() bool { return len(options()) == 0 }, func() {
			ui.Text("没有可捕获的窗口").Style(style.Height(captureWindowRowHeight), style.Padding(4, 10),
				style.FontSize(design.FontHint), style.TextColor(style.Palette.TextMuted))
		}, func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(func() float32 {
				return float32(min(6, len(options())) * captureWindowRowHeight)
			})).
				Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(0, 4)).Children(func() {
						ui.For(options, func(target winapi.CaptureWindow) uintptr { return target.Handle }, func(target winapi.CaptureWindow) {
							location := fmt.Sprintf("%d × %d · (%d, %d)", target.Bounds.Dx(), target.Bounds.Dy(), target.Bounds.Min.X, target.Bounds.Min.Y)
							if target.App != "" {
								location = target.App + " · " + location
							}
							design.Button("", design.ButtonGhost).Label(target.Title).Tooltip(target.Title+"\n"+location).
								Style(style.Width(style.Fill), style.Height(captureWindowRowHeight), style.MinWidth(0),
									style.Justify(style.Start), style.Padding(0, 7)).Disabled(busy).
								OnClick(func() { c.captureWindow(s, target.Handle, monitor.Min.Add(monitor.Size().Div(2))) }).
								Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(2)).Children(func() {
										ui.Text(target.Title).Style(style.FontSize(design.FontBody), style.FontWeight(style.Medium),
											style.NoWrap(true), style.MaxLines(1), style.Ellipsis("…"))
										ui.Text(location).Style(style.FontSize(design.FontHint), style.TextColor(style.Palette.TextMuted),
											style.NoWrap(true), style.MaxLines(1), style.Ellipsis("…"))
									})
								})
						})
					})
				})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(style.Palette.Text.Alpha(0.08)))
		ui.Box().Style(style.Width(style.Fill), style.Height(captureWindowListStatus-1), style.Padding(0, 10),
			style.Justify(style.Center)).Children(func() {
			ui.Text(func() string {
				s.modeChanges.Get()
				if s.windowProblem != "" {
					return s.windowProblem
				}
				return "也可直接点击屏幕上的窗口"
			}).Style(style.FontSize(design.FontHint), style.TextColor(style.Palette.TextMuted),
				style.NoWrap(true), style.MaxLines(1), style.Ellipsis("…")).TooltipTruncated()
		})
	})
}

func (c *capture) refreshCaptureWindows(s *selection) {
	s.windowOptions = winapi.CaptureWindows()
	rows := max(1, min(6, len(s.windowOptions)))
	s.modeBar.SetSize(captureModeWidth, captureModeHeight+captureWindowListGap+captureWindowListHeader+
		rows*captureWindowRowHeight+captureWindowListStatus+2)
	s.modeChanges.Update(func(n uint64) uint64 { return n + 1 })
}

func (c *capture) pickFullScreen(s *selection, monitor image.Rectangle) {
	if len(s.frames) == 1 {
		c.selectFullScreen(s, monitor)
		return
	}
	s.resetModeSelection(false, true)
	s.modeBar.SetSize(captureModeWidth, captureModeHeight+captureWindowListGap+captureWindowListHeader+
		min(6, len(s.frames))*captureWindowRowHeight+2)
	s.modeChanges.Update(func(n uint64) uint64 { return n + 1 })
	c.invalidateSelection(s)
}

func (c *capture) captureDisplayList(s *selection) {
	design.FloatingPane(design.RadiusFloating,
		style.Of(style.Width(style.Fill)),
		style.Of(style.Direction(style.Vertical)),
		func() {
		ui.Text("选择显示器").Style(style.Width(style.Fill), style.Height(captureWindowListHeader),
			style.Padding(8, 10, 0), style.FontSize(design.FontButton), style.FontWeight(style.Bold))
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(min(6, len(s.frames))*captureWindowRowHeight)).
			Children(func() {
				for index, frame := range s.frames {
					bounds := frame.bounds
					label := fmt.Sprintf("屏幕 %d", index+1)
					if bounds.Min == (image.Point{}) {
						label += " · 主屏幕"
					}
					detail := fmt.Sprintf("%d × %d · (%d, %d)", bounds.Dx(), bounds.Dy(), bounds.Min.X, bounds.Min.Y)
					design.Button("", design.ButtonGhost).Label(label).Style(style.Width(style.Fill),
						style.Height(captureWindowRowHeight), style.Justify(style.Start), style.Padding(0, 10)).
						OnHover(func(over bool) {
							if over {
								s.windowRect = bounds
							} else if s.windowRect == bounds {
								s.windowRect = image.Rectangle{}
							}
							c.invalidateSelection(s)
						}).OnClick(func() { c.selectFullScreen(s, bounds) }).Children(func() {
						ui.Column().Style(style.Gap(2)).Children(func() {
							ui.Text(label).Style(style.FontSize(design.FontBody), style.FontWeight(style.Medium))
							ui.Text(detail).Style(style.FontSize(design.FontHint), style.TextColor(style.Palette.TextMuted))
						})
					})
				}
			})
	})
}

func captureModeButton(icon *ui.SVG, label string, selected, disabled func() bool, action func()) {
	button := design.Button("", design.ButtonGhost).Label(label).
		Style(style.Grow(1), style.Height(32), style.Padding(0, 6), style.Radius(8), style.Gap(5)).
		Disabled(disabled).OnClick(action)
	if selected != nil {
		button.Style(style.When(selected,
			style.Background(style.Palette.Accent.Alpha(0.16)),
			style.Hover(style.Background(style.Palette.Accent.Alpha(0.20))),
			style.Pressed(style.Background(style.Palette.Accent.Alpha(0.24)))))
	}
	button.Children(func() {
		glyph := ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted))
		text := ui.Text(label).Style(style.FontSize(design.FontButton), style.TextColor(style.Palette.TextMuted),
			style.NoWrap(true), style.MaxLines(1))
		if selected != nil {
			glyph.Style(style.When(selected, style.TextColor(style.Palette.Accent)))
			text.Style(style.When(selected, style.TextColor(style.Palette.Text), style.FontWeight(style.Semibold)))
		}
	})
}

func (c *capture) closeCaptureModes(s *selection) {
	if s.modeBar != nil {
		bar := s.modeBar
		s.modeBar = nil
		bar.Destroy()
	}
}

func (c *capture) setCaptureMode(s *selection, window bool) {
	s.resetModeSelection(window, false)
	if window {
		c.refreshCaptureWindows(s)
	} else {
		s.windowOptions = nil
		s.modeBar.SetSize(captureModeWidth, captureModeHeight)
		s.modeChanges.Update(func(n uint64) uint64 { return n + 1 })
	}
	c.invalidateSelection(s)
}

func (s *selection) resetModeSelection(window, display bool) {
	s.pickWindow, s.pickDisplay = window, display
	s.dragging, s.hasCursor = false, false
	s.windowRect, s.region = image.Rectangle{}, image.Rectangle{}
	s.windowOptions, s.windowProblem = nil, ""
}

func (c *capture) selectFullScreen(s *selection, monitor image.Rectangle) {
	s.region = monitor
	s.pickDisplay = false
	s.windowRect = image.Rectangle{}
	s.hasCursor = false
	c.closeCaptureModes(s)
	c.showActions(s, monitor.Min.Add(monitor.Size().Div(2)))
	c.invalidateSelection(s)
}

func (c *capture) handleWindowPick(s *selection, frame *screenFrame, ev captureInput) bool {
	if s.windowBusy {
		return true
	}
	point := winapi.PointerPixels(frame.window.NativeHandle(), ev.X, ev.Y)
	switch ev.Kind {
	case captureMove:
		_, s.windowRect = winapi.CaptureWindowAt(point)
		c.invalidateSelection(s)
	case captureRelease:
		if ev.Button != 0 || ev.Canceled {
			return true
		}
		hwnd, bounds := winapi.CaptureWindowAt(point)
		if hwnd == 0 || bounds.Empty() {
			return true
		}
		c.captureWindow(s, hwnd, point)
	}
	return true
}

func (c *capture) captureWindow(s *selection, hwnd uintptr, at image.Point) {
	if c.active != s || s.windowBusy {
		return
	}
	s.windowBusy = true
	s.windowProblem = "正在捕获窗口…"
	s.modeChanges.Update(func(n uint64) uint64 { return n + 1 })
	go func() {
		pixels, err := winapi.GrabWindow(hwnd)
		mygo.RunOnMain(func() {
			if c.active != s {
				return
			}
			s.windowBusy = false
			if err != nil {
				s.windowProblem = err.Error()
				s.modeChanges.Update(func(n uint64) uint64 { return n + 1 })
				return
			}
			s.windowPixels = pixels
			s.windowTarget = hwnd
			s.region = pixels.Bounds()
			s.pickWindow = false
			s.windowPicture = ui.NewBitmap(s.outputImage())
			c.closeCaptureModes(s)
			c.showActions(s, at)
			c.positionToolbar(s)
			c.invalidateSelection(s)
		})
	}()
}

func (c *capture) reselect(s *selection) {
	if c.active != s || s.toolbar == nil {
		return
	}
	oldToolbar := s.toolbar
	s.toolbar = nil
	oldToolbar.Destroy()
	s.confirmReselect.Set(false)
	s.region, s.windowRect = image.Rectangle{}, image.Rectangle{}
	s.windowTarget, s.windowPixels, s.windowPicture = 0, nil, nil
	s.text, s.delay = nil, nil
	s.annotations, s.redo, s.mosaicColors = nil, nil, nil
	s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
	s.tool, s.problem = toolNone, ""
	s.dragging, s.adjusting, s.hasCursor = false, false, false
	s.pickWindow, s.pickDisplay = false, false
	s.windowOptions, s.windowProblem = nil, ""
	cursor := winapi.CursorPosition()
	active := 0
	for i, frame := range s.frames {
		frame.cursor.Set(style.CursorCrosshair)
		winapi.SetWindowActivation(frame.window.NativeHandle(), true)
		if cursor.In(frame.bounds) {
			active = i
		}
	}
	frame := s.frames[active]
	frame.window.Focus()
	c.invalidateCapture(s)
	c.showCaptureModes(s, frame.bounds)
	// The shell can raise its taskbars when the old toolbar loses activation.
	// Cover them again after the mode bar is shown, retaining the original
	// z-order that closeSelection must restore.
	s.taskbars = winapi.LowerTaskbars(s.taskbars)
}

func (s *selection) outputImage() *image.RGBA {
	if s.windowPixels == nil {
		return flatten(s.region, s.frames, s.annotations)
	}
	source := s.windowPixels
	pixels := flatten(s.region, []screenFrame{{bounds: s.region, pixels: source}}, s.annotations)
	if len(s.annotations) == 0 {
		return pixels
	}
	for row := 0; row < s.region.Dy(); row++ {
		for column := 0; column < s.region.Dx()*4; column += 4 {
			target := row*pixels.Stride + column
			alpha := source.Pix[row*source.Stride+column+3]
			resultAlpha := pixels.Pix[target+3]
			if resultAlpha > alpha {
				for channel := 0; channel < 3; channel++ {
					pixels.Pix[target+channel] = uint8(uint32(pixels.Pix[target+channel]) * uint32(alpha) / uint32(resultAlpha))
				}
				pixels.Pix[target+3] = alpha
			}
		}
	}
	return pixels
}
