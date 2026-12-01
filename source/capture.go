package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sync"
	"time"

	"github.com/Cyenoch/mygoicons/lucide"
	"github.com/Cyenoch/mygoui"
	"github.com/Cyenoch/mygoui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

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
	frames     []screenFrame
	taskbars   []winapi.TaskbarState
	ready      bool
	previous   uintptr
	start      image.Point
	region     image.Rectangle
	dragging   bool
	adjusting  bool
	editStart  image.Point
	editOrigin image.Rectangle
	editHandle int
	hasCursor  bool
	cursor     image.Point
	toolbar    *mygo.Window
	problem    string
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
		f.window = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 截图", Width: 200, Height: 200, Hidden: true, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Transparent: true, Content: ui.View(func(ctx *ui.Context) { c.overlay(ctx, s, f) })})
		f.window.OnClosed(func() {
			if c.active == s {
				c.closeSelection()
			}
		})
		winapi.HideSystemChrome(f.window.NativeHandle())
		winapi.PlacePixels(f.window.NativeHandle(), f.bounds)
	}
	// Show the full-screen overlays before lowering the shell taskbar so it
	// stays visible beneath the captured, shaded pixels without hide/show
	// animations.
	s.ready = true
	for i := range s.frames {
		s.frames[i].window.ShowInactive()
		// Reassert the monitor-sized topmost rectangle after showing. The
		// content stays transparent until every overlay has this geometry.
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	for i := range s.frames {
		s.frames[i].window.Invalidate()
	}
	s.frames[active].window.Focus()
	// Activating the selector can let the shell taskbar reclaim its
	// topmost position. Put every monitor overlay back above it afterward.
	for i := range s.frames {
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	s.taskbars = winapi.LowerTaskbars()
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
	winapi.RestoreTaskbars(s.taskbars)
	winapi.RestoreForeground(s.previous)
}

func (c *capture) overlay(ctx *ui.Context, s *selection, f *screenFrame) {
	design.Apply(ctx)
	ctx.Root().Background(ui.Transparent)
	if !s.ready {
		return
	}
	accent := ctx.Theme().Accent
	ctx.OnShortcut(0, ui.KeyEscape, c.closeSelection)
	cursor := ui.CursorCrosshair
	if s.toolbar != nil {
		cursor = selectionCursor(s, winapi.CursorPosition())
	}
	ui.Box(ctx).Fill().Cursor(cursor).Draw(func(p *ui.Painter, r ui.Rect) {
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
		if s.toolbar != nil {
			const handleSize float32 = 8
			for handle := 0; handle < selectionHandleCount; handle++ {
				point := selectionHandlePoint(s.region, handle)
				if point.X < f.bounds.Min.X || point.X > f.bounds.Max.X || point.Y < f.bounds.Min.Y || point.Y > f.bounds.Max.Y {
					continue
				}
				x := r.X + float32(point.X-f.bounds.Min.X)*dx
				y := r.Y + float32(point.Y-f.bounds.Min.Y)*dy
				outer := ui.Rect{X: x - handleSize/2, Y: y - handleSize/2, W: handleSize, H: handleSize}
				inner := ui.Rect{X: x - handleSize/2 + 1, Y: y - handleSize/2 + 1, W: handleSize - 2, H: handleSize - 2}
				p.Fill(outer, ui.Color{R: 255, G: 255, B: 255}, handleSize/2)
				p.Fill(inner, accent, handleSize/2-1)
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
			p.Shadow(ui.Rect{X: mx, Y: my, W: view, H: view}, 0, 0, 2, 6, 0, ui.Color{A: 70})
			p.Stroke(ui.Rect{X: mx, Y: my, W: view, H: view}, accent, 0, 1)
			p.Fill(ui.Rect{X: mx + view/2, Y: my + 8, W: 1, H: view - 16}, guideColor(accent), 0)
			p.Fill(ui.Rect{X: mx + 8, Y: my + view/2, W: view - 16, H: 1}, guideColor(accent), 0)
		}
		if !cropped.Empty() && s.region.Max.In(f.bounds) {
			label := fmt.Sprintf("%d × %d", s.region.Dx(), s.region.Dy())
			const labelSize float32 = 12
			textW, textH := p.MeasureText(0, ui.Span{Text: label, Size: labelSize})
			boxW, boxH := textW+16, max(float32(24), textH+10)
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
			p.Text(bx+(boxW-textW)/2, by+(boxH-textH)/2, label, labelSize, ui.Color{R: 255, G: 255, B: 255, A: 255})
		}
	}).HandleInput(func(ev ui.InputEvent) bool {
		if c.active != s {
			return false
		}
		if s.toolbar != nil {
			// Once the action bar owns keyboard input, the full-screen selector
			// must receive pointer events without becoming the active window.
			// Otherwise a click outside the selection (including the taskbar)
			// blurs the action bar and lets the shell change the z-order.
			return c.adjustSelection(s, f, ev)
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
					s.hasCursor = false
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

const (
	selectionHandleCount = 8
	selectionMove        = -1
	selectionMinSize     = 8
)

func selectionHandlePoint(r image.Rectangle, handle int) image.Point {
	midX, midY := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	switch handle {
	case 0:
		return r.Min
	case 1:
		return image.Pt(midX, r.Min.Y)
	case 2:
		return image.Pt(r.Max.X, r.Min.Y)
	case 3:
		return image.Pt(r.Max.X, midY)
	case 4:
		return r.Max
	case 5:
		return image.Pt(midX, r.Max.Y)
	case 6:
		return image.Pt(r.Min.X, r.Max.Y)
	default:
		return image.Pt(r.Min.X, midY)
	}
}

func selectionHandleAt(r image.Rectangle, point image.Point, tolerance int) int {
	for handle := 0; handle < selectionHandleCount; handle++ {
		at := selectionHandlePoint(r, handle)
		dx, dy := point.X-at.X, point.Y-at.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= tolerance && dy <= tolerance {
			return handle
		}
	}
	return selectionMove
}

func adjustedSelection(origin image.Rectangle, handle int, start, current image.Point) image.Rectangle {
	if handle == selectionMove {
		return origin.Add(current.Sub(start))
	}
	delta := current.Sub(start)
	r := origin
	switch handle {
	case 0:
		r.Min.X = min(origin.Min.X+delta.X, origin.Max.X-selectionMinSize)
		r.Min.Y = min(origin.Min.Y+delta.Y, origin.Max.Y-selectionMinSize)
	case 1:
		r.Min.Y = min(origin.Min.Y+delta.Y, origin.Max.Y-selectionMinSize)
	case 2:
		r.Max.X = max(origin.Max.X+delta.X, origin.Min.X+selectionMinSize)
		r.Min.Y = min(origin.Min.Y+delta.Y, origin.Max.Y-selectionMinSize)
	case 3:
		r.Max.X = max(origin.Max.X+delta.X, origin.Min.X+selectionMinSize)
	case 4:
		r.Max.X = max(origin.Max.X+delta.X, origin.Min.X+selectionMinSize)
		r.Max.Y = max(origin.Max.Y+delta.Y, origin.Min.Y+selectionMinSize)
	case 5:
		r.Max.Y = max(origin.Max.Y+delta.Y, origin.Min.Y+selectionMinSize)
	case 6:
		r.Min.X = min(origin.Min.X+delta.X, origin.Max.X-selectionMinSize)
		r.Max.Y = max(origin.Max.Y+delta.Y, origin.Min.Y+selectionMinSize)
	case 7:
		r.Min.X = min(origin.Min.X+delta.X, origin.Max.X-selectionMinSize)
	}
	return r
}

func (c *capture) adjustSelection(s *selection, f *screenFrame, ev ui.InputEvent) bool {
	pointer := func() image.Point { return winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y) }
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return true
		}
		point := pointer()
		handle := selectionHandleAt(s.region, point, 12)
		if handle == selectionMove && !point.In(s.region) {
			return true
		}
		s.editHandle, s.editStart, s.editOrigin = handle, point, s.region
		s.dragging, s.adjusting = true, true
		s.toolbar.Hide()
		return true
	case ui.InputPointerMove:
		if s.dragging {
			s.region = adjustedSelection(s.editOrigin, s.editHandle, s.editStart, pointer())
		}
		c.invalidateSelection(s)
		return true
	case ui.InputPointerUp:
		if !s.dragging {
			return true
		}
		s.dragging, s.adjusting = false, false
		if ev.Canceled {
			s.region = s.editOrigin
		} else {
			s.region = adjustedSelection(s.editOrigin, s.editHandle, s.editStart, pointer())
		}
		c.invalidateSelection(s)
		c.positionToolbar(s)
		s.toolbar.ShowInactive()
		s.toolbar.Focus()
		c.raiseSelection(s)
		return true
	case ui.InputScroll:
		return true
	default:
		return false
	}
}

func (c *capture) invalidateSelection(s *selection) {
	for i := range s.frames {
		s.frames[i].window.Invalidate()
	}
}

func selectionCursor(s *selection, point image.Point) ui.Cursor {
	handle := selectionMove
	if s.dragging {
		handle = s.editHandle
	} else {
		handle = selectionHandleAt(s.region, point, 12)
	}
	switch handle {
	case 0, 4:
		return ui.CursorResizeNWSE
	case 2, 6:
		return ui.CursorResizeNESW
	case 1, 5:
		return ui.CursorResizeNS
	case 3, 7:
		return ui.CursorResizeEW
	case selectionMove:
		if s.dragging || point.In(s.region) {
			return ui.CursorMove
		}
	}
	return ui.CursorDefault
}

func centeredRect(centre, size image.Point) image.Rectangle {
	return image.Rectangle{
		Min: image.Pt(centre.X-size.X/2, centre.Y-size.Y/2),
		Max: image.Pt(centre.X+(size.X-size.X/2), centre.Y+(size.Y-size.Y/2)),
	}
}

func (c *capture) showActions(s *selection, at image.Point) {
	const width, height = 112, 48
	s.toolbar = mygo.NewWindow(mygo.WindowOptions{Title: "截图操作", Width: width, Height: height, MinWidth: width, MinHeight: height, MaxWidth: 260, MaxHeight: 72, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, Transparent: true, Content: ui.View(c.actionBarView(s))})
	winapi.HideSystemChrome(s.toolbar.NativeHandle())
	s.toolbar.OnClosed(func() {
		if c.active == s {
			c.closeSelection()
		}
	})
	s.toolbar.OnBlur(func() {
		if c.active != s || s.adjusting || s.toolbar == nil {
			return
		}
		// A blur can happen when Windows raises the taskbar. Restore the
		// screenshot windows' z-order without reactivating the toolbar from
		// inside its own blur callback; doing so races the shell and can hide
		// the bar while the taskbar is being covered.
		c.raiseSelection(s)
	})
	for i := range s.frames {
		winapi.DisableActivation(s.frames[i].window.NativeHandle())
	}
	c.positionToolbarAt(s, at)
	s.toolbar.ShowInactive()
	s.toolbar.Focus()
	c.raiseSelection(s)
}

// actionBarView builds the native screenshot actions in a stable theme.
// Keeping the view separate lets headless tests check its labels and layout.
func (c *capture) actionBarView(s *selection) func(*ui.Context) {
	const width = 112
	return func(ctx *ui.Context) {
		design.Apply(ctx)
		ctx.Root().Background(ui.Transparent)
		ctx.OnShortcut(0, ui.KeyEscape, c.closeSelection)
		ctx.OnShortcut(ui.Ctrl, ui.KeyC, func() { c.copy(s) })
		ctx.OnShortcut(0, ui.KeyF2, func() { c.pin(s) })
		for _, step := range []struct {
			key    ui.Key
			dx, dy int
		}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
			ctx.OnShortcut(0, step.key, func() { c.nudge(s, step.dx, step.dy, false) })
			ctx.OnShortcut(ui.Shift, step.key, func() { c.nudge(s, step.dx, step.dy, true) })
		}
		t := ctx.Theme()
		panelHeight := 40
		panelWidth := float32(width)
		if s.problem != "" {
			panelHeight = 60
			panelWidth = 260
		}
		ui.Box(ctx).Fill().Children(func() {
			ui.Column(ctx).Fill().Center().Children(func() {
				ui.Box(ctx).Width(panelWidth).Height(float32(panelHeight)).Draw(func(p *ui.Painter, r ui.Rect) {
					const radius float32 = 4
					p.Shadow(r, radius, 0, 1, 4, 0, ui.Color{A: 34})
					p.Fill(r, t.Background.Alpha(.96), radius)
					p.Stroke(r, t.Border.Alpha(.8), radius, 1)
				}).Children(func() {
					ui.Column(ctx).Fill().Center().Padding(4).Gap(2).Children(func() {
						ui.Row(ctx).FillWidth().Center().Gap(2).Children(func() {
							captureActionButton(ctx, lucide.Copy(), "复制截图", func() { c.copy(s) })
							captureActionButton(ctx, lucide.Pin(), "贴图", func() { c.pin(s) })
							ui.Box(ctx).Width(1).Height(16).Shrink(0).Background(t.Border)
							captureActionButton(ctx, lucide.X(), "取消截图", c.closeSelection)
						})
						if s.problem != "" {
							mygoui.Typography(ctx, s.problem, mygoui.TypographyOptions{Type: theme.TypeBodySM})
						}
					})
				})
			})
		})
	}
}

func captureActionButton(ctx *ui.Context, icon *ui.SVG, label string, action func()) {
	t := ctx.Theme()
	b := ui.ButtonBase(ctx).Size(32, 32).Radius(4).TextColor(t.Text).Label(label)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case b.Pressed():
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, t.Text.Alpha(.16), 4)
		case b.Hovered():
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, t.Text.Alpha(.09), 4)
		}
	}).Children(func() {
		ui.Box(ctx).Fill().Center().Children(func() { ui.Icon(ctx, icon).Size(16, 16) })
	})
	if b.Clicked() {
		action()
	}
}

func (c *capture) positionToolbar(s *selection) {
	centre := image.Pt(s.region.Min.X+s.region.Dx()/2, s.region.Min.Y+s.region.Dy()/2)
	for _, f := range s.frames {
		if centre.In(f.bounds) {
			c.positionToolbarAt(s, centre)
			return
		}
	}
	for _, f := range s.frames {
		if !s.region.Intersect(f.bounds).Empty() {
			c.positionToolbarAt(s, f.bounds.Min.Add(f.bounds.Size().Div(2)))
			return
		}
	}
}

func (c *capture) positionToolbarAt(s *selection, at image.Point) {
	size := toolbarSize(s)
	for _, f := range s.frames {
		if !at.In(f.bounds) {
			continue
		}
		hwnd := s.toolbar.NativeHandle()
		winapi.PlacePixels(hwnd, image.Rect(f.bounds.Min.X, f.bounds.Min.Y, f.bounds.Min.X+size.X, f.bounds.Min.Y+size.Y))
		s.toolbar.SetSize(size.X, size.Y)
		size := winapi.WindowPixels(hwnd).Size()
		x := s.region.Min.X + (s.region.Dx()-size.X)/2
		y := s.region.Max.Y + 10
		if y+size.Y > f.bounds.Max.Y {
			y = s.region.Min.Y - size.Y - 10
		}
		x = min(max(x, f.bounds.Min.X), max(f.bounds.Min.X, f.bounds.Max.X-size.X))
		y = min(max(y, f.bounds.Min.Y), max(f.bounds.Min.Y, f.bounds.Max.Y-size.Y))
		winapi.PlacePixels(hwnd, image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(size)})
		return
	}
}

func toolbarSize(s *selection) image.Point {
	if s.problem != "" {
		return image.Pt(260, 72)
	}
	return image.Pt(112, 48)
}

func (c *capture) raiseSelection(s *selection) {
	for i := range s.frames {
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	if s.toolbar != nil {
		winapi.PlacePixels(s.toolbar.NativeHandle(), winapi.WindowPixels(s.toolbar.NativeHandle()))
	}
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
		s.toolbar.SetSize(260, 72)
		c.positionToolbar(s)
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
	// centre tracks the pin's current location so zoom and reset keep it there.
	centre := image.Pt(region.Min.X+region.Dx()/2, region.Min.Y+region.Dy()/2)
	scale := 1.0
	var zoomMu sync.Mutex
	pendingScale := scale
	zoomScheduled := false
	pinClosed := false
	scheduleZoom := func(next float64) {
		zoomMu.Lock()
		pendingScale = next
		if zoomScheduled {
			zoomMu.Unlock()
			return
		}
		zoomScheduled = true
		zoomMu.Unlock()

		// Wheel events often arrive in a burst. Apply only the latest target
		// size once per short interval so the window and bitmap are not resized
		// and rendered for every individual event.
		time.AfterFunc(12*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				zoomMu.Lock()
				if pinClosed {
					zoomScheduled = false
					zoomMu.Unlock()
					return
				}
				target := pendingScale
				zoomScheduled = false
				zoomMu.Unlock()

				scale = target
				width := int(math.Round(float64(original.Dx()) * target))
				height := int(math.Round(float64(original.Dy()) * target))
				winapi.MoveResizePixels(w.NativeHandle(), centeredRect(centre, image.Pt(width, height)))
			})
		})
	}
	w = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 贴图", Width: 200, Height: 160, Frameless: true, Hidden: true, AlwaysOnTop: true, SkipTaskbar: true, Content: ui.View(func(ctx *ui.Context) {
		pinWindowView(ctx, bitmap, &scale, &shownAt, func(ev ui.InputEvent) bool {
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
					winapi.MoveResizePixels(hwnd, centeredRect(centre, original.Size()))
					scale = 1
					zoomMu.Lock()
					pendingScale = 1
					zoomMu.Unlock()
					shownAt = time.Time{}
					return true
				}
				start, initial, dragging = winapi.PointerPixels(hwnd, ev.X, ev.Y), winapi.WindowPixels(hwnd), true
			case ui.InputPointerMove:
				if !dragging {
					return false
				}
				rect := initial.Add(winapi.CursorPosition().Sub(start))
				winapi.MoveResizePixels(hwnd, rect)
				centre = image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
			case ui.InputPointerUp:
				if !dragging {
					return false
				}
				dragging = false
				if !ev.Canceled {
					rect := initial.Add(winapi.CursorPosition().Sub(start))
					winapi.MoveResizePixels(hwnd, rect)
					centre = image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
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
				zoomMu.Lock()
				next := pendingScale * math.Pow(1.18, math.Copysign(1, float64(-ev.DY)))
				zoomMu.Unlock()
				width := int(math.Round(float64(original.Dx()) * next))
				height := int(math.Round(float64(original.Dy()) * next))
				if max(width, height) > 8192 || max(width, height) < 32 {
					return true
				}
				scheduleZoom(next)
				shownAt = ctx.Now()
				ctx.After(pinHintDuration)
				return true
			default:
				return false
			}
			return true
		}, func() { w.Destroy() })
	})})
	winapi.HideSystemChrome(w.NativeHandle())
	winapi.DisableActivation(w.NativeHandle())
	c.pins = append(c.pins, w)
	w.OnClosed(func() {
		zoomMu.Lock()
		pinClosed = true
		zoomMu.Unlock()
		c.forgetPin(w)
	})
	winapi.PlacePixels(w.NativeHandle(), region)
	w.ShowInactive()
	winapi.PlacePixels(w.NativeHandle(), region)

	if c.changed != nil {
		c.changed()
	}
}

func pinWindowView(ctx *ui.Context, bitmap *ui.Bitmap, scale *float64, shownAt *time.Time, onImageInput func(ui.InputEvent) bool, close func()) {
	design.Apply(ctx)
	t := ctx.Theme()
	frame := ui.Box(ctx).Fill().BorderWidth(1).BorderColor(t.Text.Alpha(0.18))
	frame.Children(func() {
		ui.Image(ctx, bitmap).Fill().Cursor(ui.CursorGrab).HandleInput(onImageInput)
		if !shownAt.IsZero() && ctx.Now().Sub(*shownAt) > pinHintDuration {
			*shownAt = time.Time{}
		}
		if frame.Hovered() || !shownAt.IsZero() {
			ui.Row(ctx).Absolute().Top(4).Right(4).Gap(design.SpaceXS).Children(func() {
				if !shownAt.IsZero() {
					label := fmt.Sprintf("%d%%", int(math.Round(*scale*100)))
					mygoui.Badge(ctx, mygoui.BadgeOptions{Label: label, Variant: mygoui.BadgePrimary, Size: mygoui.BadgeSmall})
				}
				design.IconButton(ctx, lucide.X(), "关闭贴图", close)
			})
		}
	})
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
	if s.toolbar != nil {
		c.positionToolbar(s)
		c.raiseSelection(s)
	}
}
