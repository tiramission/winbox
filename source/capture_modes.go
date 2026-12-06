package main

import (
	"image"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

const (
	captureModeWidth       = 366
	captureModeHeight      = 76
	captureWindowRowHeight = 32
)

func (c *capture) showCaptureModes(s *selection, monitor image.Rectangle) {
	const width, height = captureModeWidth, captureModeHeight
	s.modeBar = mygo.NewWindow(mygo.WindowOptions{
		Title: "截图模式", Width: width, Height: height, Hidden: true, Frameless: true,
		AlwaysOnTop: true, SkipTaskbar: true, Transparent: true,
		Content: ui.View(func(ctx *ui.Context) {
			theme.Apply(ctx)
			ctx.Root().Background(ui.Transparent)
			palette := ctx.Theme()
			surface := ui.Column(ctx).Fill().AlignItems(ui.Center)
			if _, _, over := surface.PointerPosition(); over && s.modeBar != nil && (s.hasCursor || !s.windowRect.Empty()) {
				s.modeBar.Update(func() {
					if c.active == s && s.modeBar != nil {
						s.hasCursor = false
						s.windowRect = image.Rectangle{}
						c.invalidateSelection(s)
					}
				})
			}
			surface.Children(func() {
				ui.Column(ctx).FillWidth().Padding(3, 6).Radius(12).
					Background(palette.Background).Border(1, palette.Border).Children(func() {
					ui.Row(ctx).FillWidth().Center().Gap(2).Children(func() {
						captureModeButton(ctx, lucide.Scan(), "区域截图", !s.pickWindow, s.windowBusy, func() { c.setCaptureMode(s, false) })
						captureModeButton(ctx, lucide.Maximize(), "全屏截图", false, s.windowBusy, func() { c.selectFullScreen(s, monitor) })
						captureModeButton(ctx, lucide.AppWindow(), "窗口截图", s.pickWindow, s.windowBusy, func() { c.setCaptureMode(s, true) })
					})
					if s.windowProblem != "" {
						components.Text(ctx, s.windowProblem).FontSize(design.FontHint).FillWidth().TextAlign(ui.Center).
							Padding(2, 6).TextColor(palette.TextMuted).SingleLine().Ellipsis("…")
					}
					if s.pickWindow {
						c.captureWindowList(ctx, s, monitor)
					}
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

func (c *capture) captureWindowList(ctx *ui.Context, s *selection, monitor image.Rectangle) {
	palette := ctx.Theme()
	ui.Box(ctx).FillWidth().Height(1).Background(palette.Border)
	ui.Row(ctx).FillWidth().AlignItems(ui.Center).Padding(0, 6).Children(func() {
		components.Text(ctx, "选择窗口").FontSize(design.FontHint).Bold().Grow(1)
		components.IconButton(ctx, lucide.RefreshCw(), "刷新窗口列表", components.IconButtonCompact).
			Disabled(s.windowBusy).OnClick(func() { c.refreshCaptureWindows(s) })
	})
	if len(s.windowOptions) == 0 {
		components.Text(ctx, "没有可捕获的窗口").FontSize(design.FontHint).
			Padding(6).TextColor(palette.TextMuted)
		return
	}
	components.ScrollView(ctx, components.ScrollViewOptions{}).FillWidth().Height(float32(min(6, len(s.windowOptions)) * captureWindowRowHeight)).
		Children(func() {
			for _, target := range s.windowOptions {
				ctx.Key(target.Handle)
				components.Button(ctx, "", components.ButtonGhost).Label(target.Title).FillWidth().MinWidth(0).
					Height(captureWindowRowHeight).Padding(0, 8).Disabled(s.windowBusy).
					OnClick(func() { c.captureWindow(s, target.Handle, monitor.Min.Add(monitor.Size().Div(2))) }).
					Children(func() {
						ui.Row(ctx).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							components.Icon(ctx, lucide.AppWindow()).Size(15, 15).Shrink(0).TextColor(palette.TextMuted)
							components.Text(ctx, target.Title).FontSize(design.FontBody).MinWidth(0).Grow(1).SingleLine().Ellipsis("…")
						})
					})
			}
		})
}

func (c *capture) refreshCaptureWindows(s *selection) {
	s.windowOptions = winapi.CaptureWindows()
	s.modeBar.SetSize(captureModeWidth, captureModeHeight+32+max(1, min(6, len(s.windowOptions)))*captureWindowRowHeight)
	s.modeBar.Invalidate()
}

func captureModeButton(ctx *ui.Context, icon *ui.SVG, label string, selected, disabled bool, action func()) {
	palette := ctx.Theme()
	button := components.Button(ctx, "", components.ButtonGhost).Label(label).Grow(1).Padding(8, 6).
		Background(ui.Transparent).Disabled(disabled).OnClick(action)
	foreground := palette.TextMuted
	switch {
	case button.Pressed():
		foreground = palette.AccentPressed
	case selected || button.Hovered():
		foreground = palette.Accent
	}
	button.Children(func() {
		ui.Row(ctx).Center().Gap(5).Children(func() {
			components.Icon(ctx, icon).Size(15, 15).TextColor(foreground)
			components.Text(ctx, label).FontSize(design.FontHint).Bold().TextColor(foreground).SingleLine()
		})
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
	s.pickWindow = window
	s.dragging, s.hasCursor = false, false
	s.windowRect, s.region = image.Rectangle{}, image.Rectangle{}
	s.windowProblem = ""
	if window {
		s.windowProblem = "从列表选择，或直接点击屏幕上的窗口"
		c.refreshCaptureWindows(s)
	} else {
		s.windowOptions = nil
		s.modeBar.SetSize(captureModeWidth, captureModeHeight)
	}
	s.modeBar.Invalidate()
	c.invalidateSelection(s)
}

func (c *capture) selectFullScreen(s *selection, monitor image.Rectangle) {
	s.region = monitor
	s.hasCursor = false
	c.closeCaptureModes(s)
	c.showActions(s, monitor.Min.Add(monitor.Size().Div(2)))
	c.invalidateSelection(s)
}

func (c *capture) handleWindowPick(s *selection, frame *screenFrame, ev ui.InputEvent) bool {
	if s.windowBusy {
		return true
	}
	point := winapi.PointerPixels(frame.window.NativeHandle(), ev.X, ev.Y)
	switch ev.Kind {
	case ui.InputPointerMove:
		_, s.windowRect = winapi.CaptureWindowAt(point)
		c.invalidateSelection(s)
	case ui.InputPointerUp:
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
	s.modeBar.Invalidate()
	go func() {
		pixels, err := winapi.GrabWindow(hwnd)
		mygo.RunOnMain(func() {
			if c.active != s {
				return
			}
			s.windowBusy = false
			if err != nil {
				s.windowProblem = err.Error()
				s.modeBar.Invalidate()
				return
			}
			s.windowPixels = pixels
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
