package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/theme"

	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

// pinHintDuration is how long a pin shows its scale after the wheel moves.
const pinHintDuration = 600 * time.Millisecond

type capture struct {
	active    *selection
	pins      []*mygo.Window
	magnifier bool
	// changed reports a pin was added or removed, so the tray menu can follow.
	changed func()
}
type screenFrame struct {
	bounds  image.Rectangle
	pixels  *image.RGBA
	picture *ui.Bitmap
	window  *mygo.Window
}
type selection struct {
	frames    []screenFrame
	previous  uintptr
	start     image.Point
	region    image.Rectangle
	dragging  bool
	hasCursor bool
	cursor    image.Point
	toolbar   *mygo.Window
	problem   string
}

func (c *capture) begin() error {
	if c.active != nil {
		return nil
	}
	bounds, err := winapi.MonitorBounds()
	if err != nil {
		return err
	}
	s := &selection{previous: winapi.ForegroundWindow()}
	active := 0
	cursor := winapi.CursorPosition()
	for _, r := range bounds {
		if cursor.In(r) {
			active = len(s.frames)
		}
		pix, err := winapi.Grab(r)
		if err != nil {
			return err
		}
		s.frames = append(s.frames, screenFrame{bounds: r, pixels: pix, picture: ui.NewBitmap(pix)})
	}
	c.active = s
	for i := range s.frames {
		f := &s.frames[i]
		f.window = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 截图", Width: 200, Height: 200, Hidden: true, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, BackgroundColor: "#000000", Content: ui.View(func(ctx *ui.Context) { c.overlay(ctx, s, f) })})
		f.window.OnClosed(func() {
			if c.active == s {
				c.closeSelection()
			}
		})
		winapi.HideSystemChrome(f.window.NativeHandle())
		winapi.PlacePixels(f.window.NativeHandle(), f.bounds)
	}
	for i := range s.frames {
		s.frames[i].window.ShowInactive()
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	s.frames[active].window.Focus()
	return nil
}

func (c *capture) closeSelection() {
	s := c.active
	if s == nil {
		return
	}
	c.active = nil
	if s.toolbar != nil {
		s.toolbar.Destroy()
	}
	for _, f := range s.frames {
		if f.window != nil {
			f.window.Destroy()
		}
	}
	winapi.RestoreForeground(s.previous)
}

func (c *capture) overlay(ctx *ui.Context, s *selection, f *screenFrame) {
	theme.Apply(ctx)
	accent := ctx.Theme().Accent
	ctx.OnShortcut(0, ui.KeyEscape, c.closeSelection)
	ui.Box(ctx).Fill().Cursor(ui.CursorCrosshair).Draw(func(p *ui.Painter, r ui.Rect) {
		dx, dy := r.W/float32(f.bounds.Dx()), r.H/float32(f.bounds.Dy())
		p.Image(f.picture, r, ui.FillBox)
		cropped := s.region.Intersect(f.bounds)
		shade := ui.Color{A: 135}
		if cropped.Empty() {
			p.Fill(r, shade, 0)
		} else {
			left, right := float32(cropped.Min.X-f.bounds.Min.X)*dx, float32(cropped.Max.X-f.bounds.Min.X)*dx
			top, bottom := float32(cropped.Min.Y-f.bounds.Min.Y)*dy, float32(cropped.Max.Y-f.bounds.Min.Y)*dy
			for _, band := range []ui.Rect{{X: r.X, Y: r.Y, W: r.W, H: top}, {X: r.X, Y: r.Y + bottom, W: r.W, H: r.H - bottom}, {X: r.X, Y: r.Y + top, W: left, H: bottom - top}, {X: r.X + right, Y: r.Y + top, W: r.W - right, H: bottom - top}} {
				p.Fill(band, shade, 0)
			}
			// Clip to the screen so a cross-screen selection has no border at the seam.
			p.Clip(r, 0, func() {
				full := s.region.Sub(f.bounds.Min)
				edge := ui.Rect{X: r.X + float32(full.Min.X)*dx, Y: r.Y + float32(full.Min.Y)*dy, W: float32(full.Dx()) * dx, H: float32(full.Dy()) * dy}
				// A dark hairline under the accent keeps the outline visible on
				// light content without changing its weight.
				p.Stroke(ui.Rect{X: edge.X - 1, Y: edge.Y - 1, W: edge.W + 2, H: edge.H + 2}, ui.Color{A: 60}, 0, 1)
				p.Stroke(edge, accent, 0, 2)
			})
		}
		if s.hasCursor && cropped.Empty() == false || s.hasCursor && s.dragging {
			cx := r.X + float32(s.cursor.X-f.bounds.Min.X)*dx
			cy := r.Y + float32(s.cursor.Y-f.bounds.Min.Y)*dy
			guide := guideColor(accent)
			if cx >= r.X && cx <= r.X+r.W {
				p.Fill(ui.Rect{X: cx, Y: r.Y, W: 1, H: r.H}, guide, 0)
			}
			if cy >= r.Y && cy <= r.Y+r.H {
				p.Fill(ui.Rect{X: r.X, Y: cy, W: r.W, H: 1}, guide, 0)
			}
		}
		if c.magnifier && s.hasCursor {
			cx := r.X + float32(s.cursor.X-f.bounds.Min.X)*dx
			cy := r.Y + float32(s.cursor.Y-f.bounds.Min.Y)*dy
			const view, sample float32 = 96, 16
			mx, my := cx+18, cy+18
			if mx+view > r.X+r.W {
				mx = cx - view - 18
			}
			if my+view > r.Y+r.H {
				my = cy - view - 18
			}
			sx := float32(s.cursor.X-f.bounds.Min.X) - sample/2
			sy := float32(s.cursor.Y-f.bounds.Min.Y) - sample/2
			sx = max(0, min(sx, float32(f.bounds.Dx())-sample))
			sy = max(0, min(sy, float32(f.bounds.Dy())-sample))
			p.ImageRegion(f.picture, ui.Rect{X: sx, Y: sy, W: sample, H: sample}, ui.Rect{X: mx, Y: my, W: view, H: view}, ui.ImageOptions{})
			p.Shadow(ui.Rect{X: mx, Y: my, W: view, H: view}, 8, 0, 2, 6, 0, ui.Color{A: 70})
			p.Stroke(ui.Rect{X: mx, Y: my, W: view, H: view}, accent, 8, 1)
			p.Fill(ui.Rect{X: mx + view/2, Y: my + 8, W: 1, H: view - 16}, guideColor(accent), 0)
			p.Fill(ui.Rect{X: mx + 8, Y: my + view/2, W: view - 16, H: 1}, guideColor(accent), 0)
		}
		if !cropped.Empty() && s.region.Max.In(f.bounds) {
			label := fmt.Sprintf("%d × %d", s.region.Dx(), s.region.Dy())
			const labelSize float32 = 12
			boxW, boxH := float32(len(label))*7.4+16, float32(24)
			bx := r.X + float32(s.region.Max.X-f.bounds.Min.X)*dx - boxW
			by := r.Y + float32(s.region.Max.Y-f.bounds.Min.Y)*dy + 8
			if by+boxH > r.Y+r.H {
				by = r.Y + float32(s.region.Max.Y-f.bounds.Min.Y)*dy - boxH - 8
			}
			bx = max(r.X+4, min(bx, r.X+r.W-boxW-4))
			by = max(r.Y+4, min(by, r.Y+r.H-boxH-4))
			p.Shadow(ui.Rect{X: bx, Y: by, W: boxW, H: boxH}, 6, 0, 2, 6, 0, ui.Color{A: 60})
			p.Fill(ui.Rect{X: bx, Y: by, W: boxW, H: boxH}, ui.Color{R: 26, G: 24, B: 21, A: 232}, 6)
			p.Stroke(ui.Rect{X: bx, Y: by, W: boxW, H: boxH}, ui.Color{R: 255, G: 255, B: 255, A: 30}, 6, 1)
			p.Text(bx+8, by+5, label, labelSize, ui.Color{R: 255, G: 255, B: 255, A: 255})
		}
	}).HandleInput(func(ev ui.InputEvent) bool {
		if c.active != s || s.toolbar != nil {
			return false
		}
		pointer := func() image.Point { return winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y) }
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			s.start = pointer()
			s.cursor, s.hasCursor = s.start, true
			s.dragging = true
		case ui.InputPointerMove:
			s.cursor, s.hasCursor = pointer(), true
			if !s.dragging {
				for _, frame := range s.frames {
					frame.window.Invalidate()
				}
				return true
			}
			s.region = selectionBounds(s.start, pointer())
		case ui.InputPointerUp:
			if !s.dragging {
				return false
			}
			s.dragging = false
			s.region = image.Rectangle{}
			if !ev.Canceled {
				end := pointer()
				s.region = selectionBounds(s.start, end)
				if !s.region.Empty() {
					c.showActions(s, end)
				}
			}
		default:
			return false
		}
		for _, frame := range s.frames {
			frame.window.Invalidate()
		}
		return true
	})
}

func selectionBounds(a, b image.Point) image.Rectangle { return image.Rect(a.X, a.Y, b.X, b.Y) }

func (c *capture) showActions(s *selection, at image.Point) {
	const width, height = 236, 60
	s.toolbar = mygo.NewWindow(mygo.WindowOptions{Title: "截图操作", Width: width, Height: height, MinWidth: width, MinHeight: height, MaxWidth: width, MaxHeight: height, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, Transparent: true, Content: ui.View(func(ctx *ui.Context) {
		theme.Apply(ctx)
		ctx.OnShortcut(0, ui.KeyEscape, c.closeSelection)
		ctx.OnShortcut(0, ui.KeyEnter, func() { c.copy(s) })
		ctx.OnShortcut(ui.Ctrl, ui.KeyT, func() { c.pin(s) })
		for _, step := range []struct {
			key    ui.Key
			dx, dy int
		}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
			ctx.OnShortcut(0, step.key, func() { c.nudge(s, step.dx, step.dy, false) })
			ctx.OnShortcut(ui.Shift, step.key, func() { c.nudge(s, step.dx, step.dy, true) })
		}
		ui.Column(ctx).Fill().Padding(8).Gap(6).Children(func() {
			group := components.FloatingButtonGroup(ctx, "截图操作", components.FloatingButtonGroupRaised, ui.Horizontal, []components.FloatingButtonGroupItem{
				{ID: "copy", Label: "复制", Icon: lucide.Copy, Shortcut: "Enter"},
				{ID: "pin", Label: "贴图", Icon: lucide.Pin, Shortcut: "Ctrl+T"},
				{Separator: true},
				{ID: "cancel", Label: "取消", Icon: lucide.X, IconOnly: true, Shortcut: "Esc"},
			})
			switch group.Clicked() {
			case "copy":
				c.copy(s)
			case "pin":
				c.pin(s)
			case "cancel":
				c.closeSelection()
			}
			if s.problem != "" {
				components.Text(ctx, s.problem).FontSize(design.FontHint).Wrap()
			}
		})
	})})
	winapi.HideSystemChrome(s.toolbar.NativeHandle())
	winapi.RoundWindow(s.toolbar.NativeHandle())
	s.toolbar.OnClosed(func() {
		if c.active == s {
			c.closeSelection()
		}
	})
	// Reposition after creation so Windows applies the target monitor's DPI.
	for _, f := range s.frames {
		if !at.In(f.bounds) {
			continue
		}
		winapi.PlacePixels(s.toolbar.NativeHandle(), image.Rect(at.X, at.Y, at.X+width, at.Y+height))
		s.toolbar.SetSize(width, height)
		size := winapi.WindowPixels(s.toolbar.NativeHandle()).Size()
		x := min(max(at.X+10, f.bounds.Min.X), max(f.bounds.Min.X, f.bounds.Max.X-size.X))
		y := at.Y + 10
		if y+size.Y > f.bounds.Max.Y {
			y = max(f.bounds.Min.Y, at.Y-size.Y-10)
		}
		winapi.PlacePixels(s.toolbar.NativeHandle(), image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(size)})
		break
	}
	s.toolbar.Show()
	s.toolbar.Focus()
}

func cropFrames(region image.Rectangle, frames []screenFrame) *image.RGBA {
	result := image.NewRGBA(image.Rectangle{Max: region.Size()})
	for _, f := range frames {
		source := region.Intersect(f.bounds)
		if !source.Empty() {
			draw.Draw(result, source.Sub(region.Min), f.pixels, source.Min, draw.Src)
		}
	}
	return result
}

func (c *capture) copy(s *selection) {
	var data bytes.Buffer
	err := png.Encode(&data, cropFrames(s.region, s.frames))
	if err == nil {
		err = mygo.Clipboard.WriteImage(data.Bytes())
	}
	if err != nil {
		s.problem = "复制失败，请重试。"
		s.toolbar.SetSize(236, 88)
		s.toolbar.Invalidate()
		return
	}
	c.closeSelection()
}

func (c *capture) pin(s *selection) {
	region := s.region
	bitmap := ui.NewBitmap(cropFrames(region, s.frames))
	original := region
	c.closeSelection()
	var w *mygo.Window
	var start image.Point
	var initial image.Rectangle
	var dragging bool
	opacity := 1.0
	// shownAt is when the scale hint last appeared, zero when it is hidden.
	var shownAt time.Time
	// base is the region the current zoom started from, so scaling stays
	// centred instead of drifting towards the bottom-right corner.
	base := region
	scale := 1.0
	w = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 贴图", Width: 200, Height: 160, Frameless: true, Hidden: true, AlwaysOnTop: true, SkipTaskbar: true, Content: ui.View(func(ctx *ui.Context) {
		theme.Apply(ctx)
		t := ctx.Theme()
		frame := ui.Box(ctx).Fill().BorderWidth(1).BorderColor(t.Text.Alpha(0.18))
		frame.Children(func() {
			components.Image(ctx, bitmap).Fill().Cursor(ui.CursorGrab).HandleInput(func(ev ui.InputEvent) bool {
				hwnd := w.NativeHandle()
				switch ev.Kind {
				case ui.InputPointerDown:
					if ev.Button == 1 {
						w.Destroy()
						return true
					}
					if ev.Button != 0 {
						return false
					}
					if ev.Clicks >= 2 {
						winapi.PlacePixels(hwnd, original)
						base, scale = original, 1
						shownAt = time.Time{}
						return true
					}
					start, initial, dragging = winapi.PointerPixels(hwnd, ev.X, ev.Y), winapi.WindowPixels(hwnd), true
				case ui.InputPointerMove:
					if !dragging {
						return false
					}
					winapi.PlacePixels(hwnd, initial.Add(winapi.CursorPosition().Sub(start)))
				case ui.InputPointerUp:
					if !dragging {
						return false
					}
					dragging = false
					if !ev.Canceled {
						winapi.PlacePixels(hwnd, initial.Add(winapi.CursorPosition().Sub(start)))
					}
				case ui.InputScroll:
					if ev.DY == 0 {
						return false
					}
					if ev.Mods&ui.Alt != 0 {
						opacity = min(1, max(0.25, opacity+math.Copysign(0.1, float64(-ev.DY))))
						w.SetOpacity(opacity)
						return true
					}
					next := scale * math.Pow(1.18, math.Copysign(1, float64(-ev.DY)))
					width := int(math.Round(float64(original.Dx()) * next))
					height := int(math.Round(float64(original.Dy()) * next))
					if max(width, height) > 8192 || max(width, height) < 32 {
						return true
					}
					scale = next
					// Grow around the centre of the original crop.
					centre := base.Min.Add(image.Pt(base.Dx()/2, base.Dy()/2))
					rect := image.Rectangle{Min: centre.Sub(image.Pt(width/2, height/2)), Max: centre.Add(image.Pt(width-width/2, height-height/2))}
					winapi.PlacePixels(hwnd, rect)
					shownAt = ctx.Now()
					w.Invalidate()
					ctx.After(pinHintDuration)
					return true
				default:
					return false
				}
				return true
			})
			if !shownAt.IsZero() && ctx.Now().Sub(shownAt) > pinHintDuration {
				shownAt = time.Time{}
			}
			if frame.Hovered() || !shownAt.IsZero() {
				ui.Row(ctx).Absolute().Top(4).Right(4).Gap(design.SpaceXS).Children(func() {
					if !shownAt.IsZero() {
						label := fmt.Sprintf("%d%%", int(math.Round(scale*100)))
						box := ui.Box(ctx).Padding(5, 2).Radius(design.RadiusKeycap).Background(ui.Color{R: 26, G: 24, B: 21, A: 200})
						box.Children(func() {
							components.Text(ctx, label).FontSize(design.FontKeycap).TextColor(ui.Color{R: 255, G: 255, B: 255})
						})
					}
					components.IconButton(ctx, lucide.X(), "关闭贴图", components.IconButtonCompact).OnClick(func() { w.Destroy() })
				})
			}
		})
	})})
	winapi.HideSystemChrome(w.NativeHandle())
	winapi.DisableActivation(w.NativeHandle())
	c.pins = append(c.pins, w)
	w.OnClosed(func() {
		c.forgetPin(w)
	})
	winapi.PlacePixels(w.NativeHandle(), region)
	w.ShowInactive()
	winapi.PlacePixels(w.NativeHandle(), region)

	if c.changed != nil {
		c.changed()
	}
}

func (c *capture) forgetPin(w *mygo.Window) {
	kept := c.pins[:0]
	for _, pin := range c.pins {
		if pin != w {
			kept = append(kept, pin)
		}
	}
	c.pins = kept
	if c.changed != nil {
		c.changed()
	}
}

func (c *capture) closePins() {
	for _, pin := range append([]*mygo.Window(nil), c.pins...) {
		pin.Destroy()
	}
	c.pins = nil
	if c.changed != nil {
		c.changed()
	}
}

func (c *capture) showPins() {
	for _, pin := range c.pins {
		pin.SetAlwaysOnTop(false)
		pin.SetAlwaysOnTop(true)
		pin.ShowInactive()
	}
}

func guideColor(accent ui.Color) ui.Color {
	return ui.Color{R: accent.R, G: accent.G, B: accent.B, A: 90}
}

// nudge moves the selection by one pixel, or resizes it from the bottom-right
// when resize is set.
func (c *capture) nudge(s *selection, dx, dy int, resize bool) {
	if s == nil || s.region.Empty() {
		return
	}
	next := s.region
	if resize {
		next.Max = next.Max.Add(image.Pt(dx, dy))
		if next.Dx() < 8 || next.Dy() < 8 {
			return
		}
	} else {
		next = next.Add(image.Pt(dx, dy))
	}
	s.region = next
	for _, frame := range s.frames {
		frame.window.Invalidate()
	}
}
