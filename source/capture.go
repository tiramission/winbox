package main

import (
	"bytes"
	"image/color"

	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync"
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
	active                *selection
	pins                  []*pinWindow
	magnifier             bool
	disableSmartSelection bool
	// annotation defaults from settings.
	annotateColor  int
	annotateStroke int
	pinKeepZoom    bool
	pinKey         string
	// changed reports a pin was added or removed, so the tray menu can follow.
	changed func()
}

type pinWindow struct {
	window         *mygo.Window
	restoreOpacity float64
}

func (pin *pinWindow) setClickThrough(enabled bool) {
	window := pin.window
	if window.IgnoresMouseEvents() == enabled {
		return
	}
	if enabled {
		pin.restoreOpacity = window.Opacity()
		window.SetOpacity(pin.restoreOpacity * 0.7)
	} else {
		window.SetOpacity(pin.restoreOpacity)
	}
	window.SetIgnoreMouseEvents(enabled)
	window.Invalidate()
}

type screenFrame struct {
	bounds  image.Rectangle
	pixels  *image.RGBA
	picture *ui.Bitmap
	window  *mygo.Window
	index   int
}
type selection struct {
	modeBar       *mygo.Window
	pickWindow    bool
	windowBusy    bool
	windowOptions []winapi.CaptureWindow
	windowProblem string
	windowPixels  *image.RGBA
	windowPicture *ui.Bitmap
	frames        []screenFrame
	taskbars      []winapi.TaskbarState
	ready         bool
	previous      uintptr
	start         image.Point
	region        image.Rectangle
	dragging      bool
	adjusting     bool
	editStart     image.Point
	editOrigin    image.Rectangle
	editHandle    int
	hasCursor     bool
	cursor        image.Point
	toolbar       *mygo.Window
	problem       string
	// annotation state; tool owns the pointer while it is not none.
	tool        annotateTool
	color       int
	stroke      int
	annotations []annotation
	redo        []annotation
	// draftFlat is the in-flight annotation in screen pixel coordinates.
	draftFlat    *image.RGBA
	draftPicture *ui.Bitmap
	draftPoints  []image.Point
	mosaicColors map[image.Point]color.RGBA
	text         *textEdit
	// windowRect is the top-level window under the cursor during the pick
	// phase, highlighted and selected with a plain click.
	windowRect image.Rectangle
	// delay runs a countdown that ends in a full-monitor capture.
	delay *delayState
}

func (c *capture) begin() error {
	if c.active != nil {
		return nil
	}
	bounds, err := winapi.MonitorBounds()
	if err != nil {
		return err
	}
	s := &selection{previous: winapi.ForegroundWindow(), color: c.annotateColor, stroke: c.annotateStroke}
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
		s.frames = append(s.frames, screenFrame{index: len(s.frames), bounds: r, pixels: pix, picture: ui.NewBitmap(pix)})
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
	c.showCaptureModes(s, s.frames[active].bounds)
	return nil
}

func (c *capture) closeSelection() {
	s := c.active
	if s == nil {
		return
	}
	c.active = nil
	c.closeCaptureModes(s)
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
	theme.Apply(ctx)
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
		toRect := func(g image.Rectangle) ui.Rect {
			return ui.Rect{X: r.X + float32(g.Min.X-f.bounds.Min.X)*dx, Y: r.Y + float32(g.Min.Y-f.bounds.Min.Y)*dy, W: float32(g.Dx()) * dx, H: float32(g.Dy()) * dy}
		}
		p.Image(f.picture, r, ui.FillBox)
		cropped := s.region.Intersect(f.bounds)
		shade := ui.Color{A: 135}
		if s.windowPicture != nil {
			p.Fill(r, shade, 0)
			p.Image(s.windowPicture, toRect(s.region), ui.FillBox)
		} else if cropped.Empty() {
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
		// Annotations draw after the shade and the selection border, clipped
		// to the region, so a stroke never bleeds outside the selection. Each
		// committed annotation renders into its own bitmap once, and the
		// in-flight draft draws from a bounded buffer, so the live
		// overlay and the flattened output share the same pixels.
		if !cropped.Empty() && (len(s.annotations) > 0 || s.draftFlat != nil || s.text != nil) {
			regionOnFrame := toRect(s.region.Intersect(f.bounds))
			p.Clip(regionOnFrame, 0, func() {
				for i := range s.annotations {
					a := &s.annotations[i]
					a.artwork(s.mosaicBlockColor)
					if a.picture == nil && a.flat != nil {
						a.picture = ui.NewBitmap(a.flat)
					}
					if a.picture != nil {
						p.Image(a.picture, toRect(a.flat.Bounds().Add(a.flatOrigin)), ui.FillBox)
					}
				}
				if s.draftPicture != nil {
					p.Image(s.draftPicture, toRect(s.draftFlat.Bounds()), ui.FillBox)
				}
				if editor := s.text; editor != nil && editor.preview != nil {
					p.Image(editor.preview, toRect(editor.previewBounds.Add(editor.at)), ui.FillBox)
				}
			})
		}
		// plain click selects it whole.
		if s.toolbar == nil && !s.windowRect.Empty() && !s.dragging {
			p.Clip(r, 0, func() {
				hr := toRect(s.windowRect.Intersect(f.bounds))
				if hr.W > 0 && hr.H > 0 {
					p.Stroke(hr, accent, 0, 2)
					p.Stroke(ui.Rect{X: hr.X - 1, Y: hr.Y - 1, W: hr.W + 2, H: hr.H + 2}, ui.Color{A: 60}, 0, 1)
				}
			})
		}
		// Countdown screens dim with a big number while a delayed capture is
		// pending.
		if s.delay != nil && s.delay.frame == f.index {
			p.Fill(r, ui.Color{A: 70}, 0)
			label := strconv.Itoa(s.delay.remaining)
			const size float32 = 96
			w, h := p.MeasureText(0, ui.Span{Text: label, Size: size})
			p.Text(r.X+(r.W-w)/2, r.Y+(r.H-h)/2, label, size, ui.Color{R: 255, G: 255, B: 255, A: 235})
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
		if c.magnifier && s.hasCursor && s.cursor.In(f.bounds) {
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
		if !cropped.Empty() && s.region.Max.Sub(image.Pt(1, 1)).In(f.bounds) {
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
		if s.delay != nil {
			// A countdown owns the screen until it fires or is cancelled.
			return true
		}
		if s.pickWindow {
			return c.handleWindowPick(s, f, ev)
		}
		if s.toolbar != nil {
			if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp {
				point := winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y)
				if !point.In(s.region) {
					c.keepToolbarVisible(s)
				}
			}
			if s.tool != toolNone {
				// An annotation tool owns the pointer; selection gestures wait
				// until it is switched off.
				return c.annotatePointer(s, winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y), ev)
			}
			// Once the action bar owns keyboard input, the full-screen selector
			// must receive pointer events without becoming the active window.
			// Otherwise a click outside the selection (including the taskbar)
			// blurs the action bar and lets the shell change the z-order.
			if s.windowPixels == nil {
				return c.adjustSelection(s, f, ev)
			}
			return true
		}
		pointer := func() image.Point { return winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y) }
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			s.start = pointer()
			if !c.disableSmartSelection {
				s.windowRect = winapi.CaptureElementAt(s.start)
			}
			s.cursor, s.hasCursor = s.start, true
			s.dragging = true
		case ui.InputPointerMove:
			s.cursor, s.hasCursor = pointer(), true
			if !s.dragging {
				if !c.disableSmartSelection {
					s.windowRect = winapi.CaptureElementAt(s.cursor)
				}
				for _, frame := range s.frames {
					frame.window.Invalidate()
				}
				return true
			}
			s.region = selectionBounds(s.start, pointer()).Intersect(s.desktopBounds())
		case ui.InputPointerUp:
			if !s.dragging {
				return false
			}
			s.dragging = false
			s.region = image.Rectangle{}
			if !ev.Canceled {
				end := pointer()
				s.region = regionCaptureBounds(s.start, end, s.windowRect, !c.disableSmartSelection).Intersect(s.desktopBounds())
				if !s.region.Empty() {
					c.closeCaptureModes(s)
					s.hasCursor = false
					s.windowRect = image.Rectangle{}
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

func regionCaptureBounds(start, end image.Point, candidate image.Rectangle, smart bool) image.Rectangle {
	const clickSlop = 4
	delta := end.Sub(start)
	if smart && start.In(candidate) && delta.In(image.Rect(-clickSlop, -clickSlop, clickSlop+1, clickSlop+1)) {
		return candidate
	}
	return selectionBounds(start, end)
}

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
		// The action bar stays visible while the selection moves or resizes;
		// hiding it made annotation feel like the bar had vanished.
		return true
	case ui.InputPointerMove:
		if s.dragging {
			s.region = s.limitRegion(adjustedSelection(s.editOrigin, s.editHandle, s.editStart, pointer()), s.editHandle == selectionMove)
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
			s.region = s.limitRegion(adjustedSelection(s.editOrigin, s.editHandle, s.editStart, pointer()), s.editHandle == selectionMove)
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
	if s.toolbar != nil {
		c.positionToolbarAt(s, at)
		s.toolbar.ShowInactive()
		s.toolbar.Focus()
		s.toolbar.Invalidate()
		c.raiseSelection(s)
		return
	}
	s.toolbar = mygo.NewWindow(mygo.WindowOptions{Title: "截图操作", Width: toolbarWidth, Height: 68, MinWidth: toolbarWidth, MinHeight: 68, MaxWidth: toolbarWidth, MaxHeight: 140, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, Transparent: true, Content: ui.View(func(ctx *ui.Context) {
		theme.Apply(ctx)
		ctx.Root().Background(ui.Transparent)
		ctx.OnShortcut(ui.Ctrl, ui.KeyC, func() { c.copy(s) })
		if s.text == nil {
			ctx.OnShortcut(0, ui.KeyEscape, func() { c.escapeCapture(s) })
			for _, step := range []struct {
				key    ui.Key
				dx, dy int
			}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
				ctx.OnShortcut(0, step.key, func() { c.nudge(s, step.dx, step.dy, false) })
				ctx.OnShortcut(ui.Shift, step.key, func() { c.nudge(s, step.dx, step.dy, true) })
			}
			for _, mapping := range []struct {
				key  ui.Key
				tool annotateTool
			}{{ui.KeyR, toolRect}, {ui.KeyE, toolEllipse}, {ui.KeyA, toolArrow}, {ui.KeyP, toolPen}, {ui.KeyT, toolText}, {ui.KeyM, toolMosaic}} {
				tool := mapping.tool
				ctx.OnShortcut(0, mapping.key, func() { c.pickTool(s, tool) })
			}
			ctx.OnShortcut(0, ui.KeyTab, func() { c.cycleColor(s) })
			for _, stroke := range []struct {
				key   ui.Key
				index int
			}{{ui.Key1, 0}, {ui.Key2, 1}, {ui.Key3, 2}} {
				index := stroke.index
				ctx.OnShortcut(0, stroke.key, func() { c.pickStroke(s, index) })
			}
			ctx.OnShortcut(ui.Ctrl, ui.KeyZ, func() { c.undoAnnotation(s) })
			ctx.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyZ, func() { c.redoAnnotation(s) })
			ctx.OnShortcut(0, ui.KeyD, func() { c.startDelay(s, 3) })
			for _, adjust := range []struct {
				key    ui.Key
				second int
			}{{ui.Key1, 1}, {ui.Key3, 3}, {ui.Key5, 5}} {
				second := adjust.second
				if s.delay != nil {
					ctx.OnShortcut(ui.Shift, adjust.key, func() { c.startDelay(s, second) })
				}
			}
		}
		t := ctx.Theme()
		extra := ""
		switch {
		case s.text != nil:
			extra = "Enter 确认 · Esc 取消"
		case s.delay != nil:
			extra = fmt.Sprintf("延时截图 %d 秒…按 Esc 取消", s.delay.remaining)
		case s.problem != "":
			extra = s.problem
		}
		hint := ""
		button := func(icon *ui.SVG, label string, selected bool, action func()) {
			if annotateButton(ctx, icon, label, selected, action) {
				hint = label
			}
		}
		surface := ui.Box(ctx).Fill()
		pointerX, _, _ := surface.PointerPosition()
		surface.Children(func() {
			ui.Column(ctx).Fill().Children(func() {
				ui.Box(ctx).Width(toolbarWidth).Draw(func(p *ui.Painter, r ui.Rect) {
					const radius float32 = 4
					p.Shadow(r, radius, 0, 1, 4, 0, ui.Color{A: 34})
					p.Fill(r, t.Background.Alpha(.96), radius)
					p.Stroke(r, t.Border.Alpha(.8), radius, 1)
				}).Children(func() {
					ui.Column(ctx).Fill().Padding(4).Gap(3).Children(func() {
						if s.text != nil {
							c.annotateEditorRow(ctx, s)
							return
						}
						ui.Row(ctx).FillWidth().Center().Gap(2).Children(func() {
							button(lucide.Undo2(), "撤销标注 (Ctrl+Z)", false, func() { c.undoAnnotation(s) })
							button(lucide.Redo2(), "重做标注 (Ctrl+Shift+Z)", false, func() { c.redoAnnotation(s) })
							annotateSeparator(ctx)
							for _, mapping := range []struct {
								tool annotateTool
								icon func() *ui.SVG
							}{{toolRect, lucide.Square}, {toolEllipse, lucide.Circle}, {toolArrow, lucide.MoveUpRight}, {toolPen, lucide.Pencil}, {toolText, lucide.Type}, {toolMosaic, lucide.Grid3x3}} {
								m := mapping
								button(m.icon(), m.tool.label()+" ("+m.tool.hotkey()+")", s.tool == m.tool, func() { c.pickTool(s, m.tool) })
							}
							annotateSeparator(ctx)
							col := annotateColors[s.color]
							colorHint := "标注颜色 (Tab)：当前" + annotateColorNames[s.color]
							swatches := ui.ButtonBase(ctx).Size(24, 24).Radius(4).Center().Background(ui.Color{R: col.R, G: col.G, B: col.B, A: col.A}).Label(colorHint)
							if swatches.Hovered() {
								hint = colorHint
							}
							if swatches.Clicked() {
								c.cycleColor(s)
							}
							strokeLabel := []string{"细", "中", "粗"}[s.stroke]
							strokeHint := "标注粗细 (1/2/3)：当前" + strokeLabel
							strokes := ui.ButtonBase(ctx).Size(24, 24).Radius(4).Center().Background(t.Text.Alpha(0.08)).Label(strokeHint)
							if strokes.Hovered() {
								hint = strokeHint
							}
							strokes.Children(func() {
								components.Text(ctx, strokeLabel).FontSize(design.FontHint).TextColor(t.Text)
							})
							if strokes.Clicked() {
								c.pickStroke(s, (s.stroke+1)%len(annotateStrokes))
							}
							annotateSeparator(ctx)
							button(lucide.Copy(), "复制截图 (Ctrl+C)", false, func() { c.copy(s) })
							pinLabel := "贴图"
							if c.pinKey != "" {
								pinLabel += " (" + c.pinKey + ")"
							}
							button(lucide.Pin(), pinLabel, false, func() { c.pin(s) })
							button(lucide.Timer(), "延时 3 秒 (D)", false, func() { c.startDelay(s, 3) })
							annotateSeparator(ctx)
							button(lucide.X(), "取消截图 (Esc)", false, c.closeSelection)
						})
					})
				})
				if extra == "" && hint != "" {
					width, _ := ctx.MeasureText(0, ui.Span{Text: hint, Size: design.FontHint})
					width = min(float32(toolbarWidth-8), float32(math.Ceil(float64(width)))+20)
					left := min(max(pointerX-width/2, 4), toolbarWidth-width-4)
					ui.Box(ctx).Width(toolbarWidth).Height(28).Children(func() {
						ui.Box(ctx).Absolute().Left(left).Top(2).Width(width).Padding(3, 10).Radius(4).Center().Background(t.Background).Children(func() {
							components.Text(ctx, hint).FontSize(design.FontHint).TextColor(t.Text).SingleLine().Ellipsis("…")
						})
					})
				} else if extra != "" {
					ui.Box(ctx).Width(toolbarWidth).Height(30).Children(func() {
						ui.Column(ctx).Fill().Center().Children(func() {
							components.Text(ctx, extra).FontSize(design.FontHint).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
						})
					})
				}
			})
		})
	})})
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
func captureActionButton(ctx *ui.Context, icon *ui.SVG, label string, action func()) {
	t := ctx.Theme()
	b := ui.ButtonBase(ctx).Size(32, 32).Radius(4).TextColor(t.TextMuted).Label(label)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case b.Pressed():
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, t.Text.Alpha(.16), 4)
		case b.Hovered():
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, t.Text.Alpha(.09), 4)
		}
	}).Children(func() {
		ui.Box(ctx).Fill().Center().Children(func() { components.Icon(ctx, icon).Size(16, 16) })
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
	for _, f := range s.frames {
		if !at.In(f.bounds) {
			continue
		}
		dpi := int(winapi.DPIForWindow(f.window.NativeHandle()))
		bounds := toolbarBounds(s.region, f.bounds, toolbarSize(s), dpi)
		winapi.PlacePixels(s.toolbar.NativeHandle(), bounds)
		return
	}
}

func toolbarBounds(region, monitor image.Rectangle, size image.Point, dpi int) image.Rectangle {
	if dpi <= 0 {
		dpi = 96
	}
	pixels := image.Pt((size.X*dpi+48)/96, (size.Y*dpi+48)/96)
	xpos := region.Min.X + (region.Dx()-pixels.X)/2
	ypos := region.Max.Y + 10
	if ypos+pixels.Y > monitor.Max.Y {
		ypos = region.Min.Y - pixels.Y - 10
	}
	at := image.Pt(
		min(max(xpos, monitor.Min.X), max(monitor.Min.X, monitor.Max.X-pixels.X)),
		min(max(ypos, monitor.Min.Y), max(monitor.Min.Y, monitor.Max.Y-pixels.Y)),
	)
	return image.Rectangle{Min: at, Max: at.Add(pixels)}
}

func toolbarSize(s *selection) image.Point {
	switch {
	case s.text != nil, s.delay != nil, s.problem != "":
		return image.Pt(toolbarWidth, 72)
	}
	return image.Pt(toolbarWidth, 68)
}

func (c *capture) raiseSelection(s *selection) {
	for i := range s.frames {
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	if s.toolbar != nil {
		winapi.PlacePixels(s.toolbar.NativeHandle(), winapi.WindowPixels(s.toolbar.NativeHandle()))
	}
}

func (c *capture) keepToolbarVisible(s *selection) {
	s.toolbar.ShowInactive()
	hwnd := s.toolbar.NativeHandle()
	winapi.PlacePixels(hwnd, winapi.WindowPixels(hwnd))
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
	if c.active != s || s.delay != nil {
		return
	}
	c.commitText(s)
	var data bytes.Buffer
	err := png.Encode(&data, s.outputImage())
	if err == nil {
		err = mygo.Clipboard.WriteImage(data.Bytes())
	}
	if err != nil {
		s.problem = "复制失败，请重试。"
		c.positionToolbar(s)
		s.toolbar.Invalidate()
		return
	}
	c.closeSelection()
}

func (c *capture) pin(s *selection) {
	if c.active != s || s.delay != nil || s.region.Empty() {
		return
	}
	c.commitText(s)
	region := s.region
	pixels := s.outputImage()
	transparent := s.windowPixels != nil
	c.closeSelection()
	c.showPin(pixels, region, transparent)
}

func (c *capture) pinFromShortcut() bool {
	if s := c.active; s != nil {
		if s.delay != nil || s.windowBusy || s.dragging || s.draftFlat != nil {
			return false
		}
		if s.toolbar != nil && !s.region.Empty() {
			c.pin(s)
			return true
		}
	}
	data := mygo.Clipboard.ReadImage()
	if len(data) == 0 {
		return false
	}
	pixels, err := png.Decode(bytes.NewReader(data))
	if err != nil || pixels.Bounds().Empty() {
		return false
	}
	area := winapi.MonitorWorkArea(winapi.CursorPosition())
	if area.Empty() {
		return false
	}
	c.closeSelection()
	centre := area.Min.Add(area.Size().Div(2))
	c.showPin(pixels, centeredRect(centre, pixels.Bounds().Size()), true)
	return true
}

func (c *capture) showPin(pixels image.Image, region image.Rectangle, transparent bool) {
	bitmap := ui.NewBitmap(pixels)
	original := region
	pin := &pinWindow{}
	var w *mygo.Window
	var start image.Point
	var initial image.Rectangle
	dragging := false
	opacity := 1.0
	// shownAt is when the scale hint last appeared, zero when it is hidden.
	var shownAt time.Time
	// centre tracks the pin's current location so zoom and reset keep it there.
	centre := image.Pt(region.Min.X+region.Dx()/2, region.Min.Y+region.Dy()/2)
	scale := 1.0
	// savedScale holds the zoom the pin had before the last reset, so the
	// "上次缩放" basis can bring it back.
	savedScale := 1.0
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
				winapi.MoveResizePixels(w.NativeHandle(), centeredRect(centre, image.Pt(max(1, width), max(1, height))))
			})
		})
	}
	w = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 贴图", Width: 200, Height: 160, Frameless: true, Hidden: true, AlwaysOnTop: true, SkipTaskbar: true, Transparent: transparent, Content: ui.View(func(ctx *ui.Context) {
		theme.Apply(ctx)
		t := ctx.Theme()
		frame := ui.Box(ctx).Fill()
		if transparent {
			ctx.Root().Background(ui.Transparent)
		} else {
			frame.BorderWidth(1).BorderColor(t.Text.Alpha(0.18))
		}
		through := w.IgnoresMouseEvents()
		if through {
			frame.BorderColor(t.Accent.Alpha(0.9))
		}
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
						zoomMu.Lock()
						if c.pinKeepZoom {
							// Toggle between the two most recent zoom levels, so an
							// accidental double-click is undoable.
							if scale != 1 {
								savedScale = scale
								pendingScale = 1
							} else if savedScale != 1 {
								pendingScale = savedScale
							}
							scale = pendingScale
						} else {
							savedScale = scale
							pendingScale = 1
							scale = 1
						}
						zoomMu.Unlock()
						size := image.Pt(max(1, int(math.Round(float64(original.Dx())*scale))), max(1, int(math.Round(float64(original.Dy())*scale))))
						winapi.MoveResizePixels(hwnd, centeredRect(centre, size))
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
			})
			if !shownAt.IsZero() && ctx.Now().Sub(shownAt) > pinHintDuration {
				shownAt = time.Time{}
			}
			if through {
				ui.Box(ctx).Absolute().Top(4).Right(4).Size(22, 22).Center().Radius(design.RadiusKeycap).Background(t.Background).Children(func() {
					components.Icon(ctx, lucide.EyeOff()).Size(14, 14).TextColor(t.Accent)
				})
			} else if frame.Hovered() || !shownAt.IsZero() {
				ui.Row(ctx).Absolute().Top(4).Right(4).Gap(design.SpaceXS).Children(func() {
					if !shownAt.IsZero() {
						label := fmt.Sprintf("%d%%", int(math.Round(scale*100)))
						box := ui.Box(ctx).Padding(5, 2).Radius(design.RadiusKeycap).Background(ui.Color{R: 26, G: 24, B: 21, A: 200})
						box.Children(func() {
							components.Text(ctx, label).FontSize(design.FontKeycap).TextColor(ui.Color{R: 255, G: 255, B: 255})
						})
					}
					components.IconButton(ctx, lucide.EyeOff(), "鼠标穿透：点击落到下层窗口，用托盘「贴图」找回", components.IconButtonCompact).OnClick(func() {
						pin.setClickThrough(true)
						if c.changed != nil {
							c.changed()
						}
					})
					components.IconButton(ctx, lucide.X(), "关闭贴图", components.IconButtonCompact).OnClick(func() { w.Destroy() })
				})
			}
		})
	})})
	winapi.HideSystemChrome(w.NativeHandle())
	winapi.DisableActivation(w.NativeHandle())
	pin.window = w
	c.pins = append(c.pins, pin)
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

func (c *capture) forgetPin(target *mygo.Window) {
	kept := c.pins[:0]
	for _, pin := range c.pins {
		if pin.window != target {
			kept = append(kept, pin)
		}
	}
	c.pins = kept
	if c.changed != nil {
		c.changed()
	}
}

func (c *capture) closePins() {
	for _, pin := range append([]*pinWindow(nil), c.pins...) {
		pin.window.Destroy()
	}
	c.pins = nil
	if c.changed != nil {
		c.changed()
	}
}

// showPins brings every pin above the desktop and clears the mouse-transparent
// mode, so the pins answer input again and can be managed.
func (c *capture) showPins() {
	for _, pin := range c.pins {
		pin.setClickThrough(false)
		pin.window.SetAlwaysOnTop(false)
		pin.window.SetAlwaysOnTop(true)
		pin.window.ShowInactive()
	}
}

func guideColor(accent ui.Color) ui.Color {
	return ui.Color{R: accent.R, G: accent.G, B: accent.B, A: 90}
}

// nudge moves the selection by one pixel, or resizes it from the bottom-right
// when resize is set.
func (c *capture) nudge(s *selection, dx, dy int, resize bool) {
	if s == nil || s.region.Empty() || s.windowPixels != nil || s.delay != nil || s.dragging || s.draftFlat != nil {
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
	s.region = s.limitRegion(next, !resize)
	for _, frame := range s.frames {
		frame.window.Invalidate()
	}
	if s.toolbar != nil {
		c.positionToolbar(s)
		c.raiseSelection(s)
	}
}

func (s *selection) desktopBounds() image.Rectangle {
	var desktop image.Rectangle
	for _, frame := range s.frames {
		desktop = desktop.Union(frame.bounds)
	}
	return desktop
}

func (s *selection) limitRegion(next image.Rectangle, moving bool) image.Rectangle {
	desktop := s.desktopBounds()
	if moving {
		at := image.Pt(
			min(max(next.Min.X, desktop.Min.X), max(desktop.Min.X, desktop.Max.X-next.Dx())),
			min(max(next.Min.Y, desktop.Min.Y), max(desktop.Min.Y, desktop.Max.Y-next.Dy())),
		)
		next = next.Add(at.Sub(next.Min))
	}
	next = next.Intersect(desktop)
	if !moving && (next.Dx() < min(s.region.Dx(), selectionMinSize) || next.Dy() < min(s.region.Dy(), selectionMinSize)) {
		return s.region
	}
	for _, frame := range s.frames {
		if next.Overlaps(frame.bounds) {
			return next
		}
	}
	return s.region
}

// annotateEditorRow is the row the text tool edits in. A real text field keeps
// IME composition and Enter handling predictable.
func (c *capture) annotateEditorRow(ctx *ui.Context, s *selection) {
	t := ctx.Theme()
	editor := s.text
	ui.Row(ctx).FillWidth().Gap(3).AlignItems(ui.Center).Children(func() {
		ctx.Key("annotation-text")
		box := components.TextBox(ctx, &editor.value, components.TextBoxOptions{}).Label("标注文字").Placeholder("输入标注文字，Enter 确认").FillWidth().AutoFocus()
		box.OnChange(func() { c.updateTextPreview(s) })
		box.OnSubmit(func() { c.commitText(s) })
		if !box.Composing() {
			ctx.OnShortcut(0, ui.KeyEscape, func() { c.finishTextEdit(s) })
		}
		components.IconButton(ctx, lucide.Check(), "确认文字", components.IconButtonCompact).OnClick(func() { c.commitText(s) })
		ui.Box(ctx).Width(1).Height(16).Shrink(0).Background(t.Border)
		components.IconButton(ctx, lucide.X(), "取消文字 (Esc)", components.IconButtonCompact).OnClick(func() { c.finishTextEdit(s) })
	})
}

// annotateButton is one action-bar button; selected draws an accent fill so
// the active tool and toggles read at a glance.
func annotateButton(ctx *ui.Context, icon *ui.SVG, label string, selected bool, action func()) bool {
	t := ctx.Theme()
	b := ui.ButtonBase(ctx).Size(26, 26).Radius(4).Label(label)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case selected:
			p.Fill(r, t.Accent.Alpha(0.24), 4)
			p.Stroke(r, t.Accent.Alpha(0.5), 4, 1)
		case b.Pressed():
			p.Fill(ui.Rect{X: r.X + 3, Y: r.Y + 3, W: r.W - 6, H: r.H - 6}, t.Text.Alpha(0.16), 4)
		case b.Hovered():
			p.Fill(ui.Rect{X: r.X + 3, Y: r.Y + 3, W: r.W - 6, H: r.H - 6}, t.Text.Alpha(0.09), 4)
		}
	}).Children(func() {
		ui.Box(ctx).Fill().Center().Children(func() {
			components.Icon(ctx, icon).Size(15, 15).TextColor(t.Text)
		})
	})
	hovered := b.Hovered()
	if b.Clicked() {
		action()
	}
	return hovered
}

func annotateSeparator(ctx *ui.Context) {
	ui.Box(ctx).Width(1).Height(16).Shrink(0).Background(ctx.Theme().Border)
}

// annotatePointer handles the pointer while an annotation tool is active; the
// selection move/resize gestures are suspended for the time being.
func (c *capture) annotatePointer(s *selection, pointer image.Point, ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return true
		}
		if !pointer.In(s.region) {
			return true
		}
		if s.text != nil {
			c.commitText(s)
			return true
		}
		if s.tool == toolText {
			s.text = &textEdit{at: pointer}
			c.updateTextPreview(s)
			c.refreshTextEditor(s)
			return true
		}
		s.draftFlat = image.NewRGBA(image.Rectangle{})
		s.draftPicture = nil
		switch s.tool {
		case toolPen, toolMosaic:
			s.draftPoints = []image.Point{pointer}
		default:
			s.draftPoints = []image.Point{pointer, pointer}
		}
		c.invalidateCapture(s)
		return true
	case ui.InputPointerMove:
		if s.draftFlat == nil {
			return true
		}
		c.moveAnnotation(s, pointer)
		c.invalidateSelection(s)
		return true
	case ui.InputPointerUp:
		if ev.Button != 0 || s.draftFlat == nil {
			return true
		}
		if ev.Canceled {
			s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
			c.invalidateSelection(s)
			return true
		}
		c.moveAnnotation(s, pointer)
		c.finishAnnotation(s)
		return true
	case ui.InputScroll:
		return true
	default:
		return false
	}
}

func (c *capture) moveAnnotation(s *selection, pointer image.Point) {
	pointer.X = min(max(pointer.X, s.region.Min.X), s.region.Max.X-1)
	pointer.Y = min(max(pointer.Y, s.region.Min.Y), s.region.Max.Y-1)
	last := s.draftPoints[len(s.draftPoints)-1]
	if last == pointer {
		return
	}
	col := annotateColors[s.color]
	width := annotateStrokes[s.stroke].width
	switch s.tool {
	case toolPen, toolMosaic:
		s.draftPoints = append(s.draftPoints, pointer)
		stroke := annotation{tool: s.tool, width: width}
		part := selectionBounds(last, pointer).Inset(-stroke.margin()).Intersect(s.region)
		if !part.In(s.draftFlat.Bounds()) {
			bounds := s.draftFlat.Bounds().Union(part.Inset(-32)).Intersect(s.region)
			buffer := image.NewRGBA(bounds)
			draw.Draw(buffer, s.draftFlat.Bounds(), s.draftFlat, s.draftFlat.Bounds().Min, draw.Src)
			s.draftFlat = buffer
		}
		if s.tool == toolPen {
			thickLine(s.draftFlat, last, pointer, float64(width)/2, col)
		} else {
			mosaicStroke(s.draftFlat, last, pointer, width, image.Point{}, s.mosaicBlockColor)
		}
	default:
		s.draftPoints[1] = pointer
		shape := annotation{tool: s.tool, color: col, width: width, points: s.draftPoints}
		s.draftFlat = shape.artworkInto(s.mosaicBlockColor, s.draftFlat)
		s.draftFlat.Rect = s.draftFlat.Rect.Add(shape.flatOrigin)
	}
	if s.draftPicture == nil {
		s.draftPicture = ui.NewBitmap(s.draftFlat)
	} else {
		s.draftPicture.Update(s.draftFlat)
	}
}

func (c *capture) finishAnnotation(s *selection) {
	points := s.draftPoints
	tool := s.tool
	s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
	defer c.invalidateSelection(s)
	switch tool {
	case toolRect, toolEllipse:
		r := image.Rectangle{Min: points[0], Max: points[1]}
		normalizeRect(&r)
		if r.Dx() < 3 || r.Dy() < 3 {
			return
		}
		points = []image.Point{r.Min, r.Max}
	case toolArrow:
		if math.Hypot(float64(points[1].X-points[0].X), float64(points[1].Y-points[0].Y)) < 8 {
			return
		}
	case toolPen, toolMosaic:
		if len(points) < 2 {
			return
		}
	}
	s.annotations = append(s.annotations, annotation{
		tool: tool, color: annotateColors[s.color], width: annotateStrokes[s.stroke].width, points: points,
	})
	s.redo = nil
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

// invalidateCapture redraws every selection overlay and keeps the action bar
// above them, so it can never slip behind the full-screen shade mid-session.
func (c *capture) invalidateCapture(s *selection) {
	c.invalidateSelection(s)
	c.raiseSelection(s)
}

// startDelay begins a countdown that ends in a full-monitor capture of the
// monitor under the cursor. Another press with a new duration reschedules.
func (c *capture) startDelay(s *selection, seconds int) {
	if c.active != s || seconds <= 0 || s.dragging {
		return
	}
	cursor := winapi.CursorPosition()
	frame := -1
	for i, f := range s.frames {
		if cursor.In(f.bounds) {
			frame = i
			break
		}
	}
	if frame < 0 {
		return
	}
	delay := &delayState{frame: frame, remaining: seconds}
	s.delay = delay
	s.problem = ""
	s.text = nil
	s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
	c.invalidateCapture(s)
	c.positionToolbar(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() { c.tickDelay(s, delay) })
	})
}

func (c *capture) tickDelay(s *selection, delay *delayState) {
	if c.active != s || s.delay != delay {
		return
	}
	delay.remaining--
	if delay.remaining <= 0 {
		s.delay = nil
		c.finishDelay(s, delay.frame)
		return
	}
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() { c.tickDelay(s, delay) })
	})
}

func (c *capture) finishDelay(s *selection, target int) {
	cursor := winapi.CursorPosition()
	s.toolbar.Hide()
	for _, frame := range s.frames {
		frame.window.Hide()
	}
	winapi.RestoreTaskbars(s.taskbars)
	winapi.FlushDesktopComposition()
	pixels := make([]*image.RGBA, len(s.frames))
	s.problem = ""
	for index, frame := range s.frames {
		if cursor.In(frame.bounds) {
			target = index
		}
		fresh, err := winapi.Grab(frame.bounds)
		if err != nil {
			s.problem = "延时截图失败，请重试。"
			break
		}
		pixels[index] = fresh
	}
	if s.problem == "" {
		s.windowPixels, s.windowPicture = nil, nil
		for index := range s.frames {
			frame := &s.frames[index]
			frame.pixels = pixels[index]
			frame.picture.Update(frame.pixels)
		}
		s.region = s.frames[target].bounds
		s.annotations, s.redo, s.mosaicColors = nil, nil, nil
	}
	for _, frame := range s.frames {
		frame.window.ShowInactive()
	}
	c.invalidateSelection(s)
	centre := s.region.Min.Add(s.region.Size().Div(2))
	c.showActions(s, centre)
	c.positionToolbar(s)
	s.taskbars = winapi.LowerTaskbars()
}

// commitText turns the editor's value into a text annotation.
func (c *capture) commitText(s *selection) {
	if s.text == nil {
		return
	}
	value := strings.TrimRight(s.text.value, " ")
	if pixels := rasterizeText(value, annotateStrokes[s.stroke].fontSize, annotateColors[s.color]); pixels != nil {
		s.annotations = append(s.annotations, annotation{
			flat:       pixels,
			flatOrigin: s.text.at,
		})
		s.redo = nil
	}
	c.finishTextEdit(s)
}

func (c *capture) updateTextPreview(s *selection) {
	editor := s.text
	if editor == nil {
		return
	}
	if pixels := rasterizeText(editor.value+"|", annotateStrokes[s.stroke].fontSize, annotateColors[s.color]); pixels != nil {
		editor.previewBounds = pixels.Bounds()
		if editor.preview == nil {
			editor.preview = ui.NewBitmap(pixels)
		} else {
			editor.preview.Update(pixels)
		}
	}
	c.invalidateSelection(s)
}

func (c *capture) finishTextEdit(s *selection) {
	s.text = nil
	c.invalidateSelection(s)
	c.refreshTextEditor(s)
}

func (c *capture) refreshTextEditor(s *selection) {
	if s.toolbar != nil {
		c.positionToolbar(s)
		s.toolbar.Invalidate()
	}
}

// toolbarWidth is the fixed width of the single-row action bar.
const toolbarWidth = 436

// pickTool selects or toggles an annotation tool and clears any draft.
func (c *capture) pickTool(s *selection, tool annotateTool) {
	if s.text != nil {
		c.finishTextEdit(s)
	}
	if s.tool == tool {
		s.tool = toolNone
	} else {
		s.tool = tool
	}
	s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

func (c *capture) cycleColor(s *selection) {
	s.color = (s.color + 1) % len(annotateColors)
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

func (c *capture) pickStroke(s *selection, index int) {
	if index < 0 || index >= len(annotateStrokes) {
		return
	}
	s.stroke = index
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

func (c *capture) undoAnnotation(s *selection) {
	if len(s.annotations) == 0 {
		return
	}
	last := s.annotations[len(s.annotations)-1]
	s.annotations = s.annotations[:len(s.annotations)-1]
	s.redo = append(s.redo, last)
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

func (c *capture) redoAnnotation(s *selection) {
	if len(s.redo) == 0 {
		return
	}
	last := s.redo[len(s.redo)-1]
	s.redo = s.redo[:len(s.redo)-1]
	s.annotations = append(s.annotations, last)
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

// escapeCapture is the single Esc handler: first it backs out of whatever
// annotation state is active, then it closes the selection.
func (c *capture) escapeCapture(s *selection) {
	switch {
	case s.delay != nil:
		s.delay = nil
		c.invalidateCapture(s)
		c.positionToolbar(s)
	case s.text != nil:
		c.finishTextEdit(s)
		return
	case s.draftFlat != nil:
		s.draftFlat, s.draftPicture, s.draftPoints = nil, nil, nil
		s.tool = toolNone
		c.invalidateCapture(s)
	case s.tool != toolNone:
		s.tool = toolNone
		c.invalidateCapture(s)
	default:
		c.closeSelection()
	}
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

// mosaicStroke paints one mosaic segment into the draft buffer, averaging the
// blocks it touches over every screen frame the selection spans.
func mosaicStroke(dst *image.RGBA, from, to image.Point, width float32, origin image.Point, sample func(image.Point) color.RGBA) {
	radius := mosaicBrush(width)
	length := math.Hypot(float64(to.X-from.X), float64(to.Y-from.Y))
	steps := int(length/2) + 1
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pt := image.Pt(int(float64(from.X)+(float64(to.X-from.X))*t), int(float64(from.Y)+(float64(to.Y-from.Y))*t))
		bx := (pt.X - (pt.X%mosaicBlock+mosaicBlock)%mosaicBlock) / mosaicBlock
		by := (pt.Y - (pt.Y%mosaicBlock+mosaicBlock)%mosaicBlock) / mosaicBlock
		r := int(math.Ceil(radius / mosaicBlock))
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				key := image.Point{X: (bx + dx) * mosaicBlock, Y: (by + dy) * mosaicBlock}
				centre := image.Pt(key.X+mosaicBlock/2, key.Y+mosaicBlock/2)
				if math.Hypot(float64(centre.X-pt.X), float64(centre.Y-pt.Y)) > radius {
					continue
				}
				at := image.Rectangle{Min: key, Max: key.Add(image.Pt(mosaicBlock, mosaicBlock))}.Sub(origin)
				if at.Overlaps(dst.Bounds()) {
					fillRectPixels(dst, at, sample(key))
				}
			}
		}
	}
}

// mosaicBlockColor answers (and remembers) the averaged color of one mosaic
// block for the current selection, sampled from every frame the block spans.
func (s *selection) mosaicBlockColor(key image.Point) color.RGBA {
	if s.mosaicColors == nil {
		s.mosaicColors = map[image.Point]color.RGBA{}
	}
	if col, ok := s.mosaicColors[key]; ok {
		return col
	}
	var sr, sg, sb, sa uint64
	n := uint64(0)
	frames := s.frames
	if s.windowPixels != nil {
		frames = []screenFrame{{bounds: s.windowPixels.Bounds(), pixels: s.windowPixels}}
	}
	for _, f := range frames {
		part := image.Rect(key.X, key.Y, key.X+mosaicBlock, key.Y+mosaicBlock).Intersect(f.bounds)
		if part.Empty() {
			continue
		}
		for y := part.Min.Y; y < part.Max.Y; y++ {
			for x := part.Min.X; x < part.Max.X; x++ {
				i := f.pixels.PixOffset(x, y)
				sr += uint64(f.pixels.Pix[i])
				sg += uint64(f.pixels.Pix[i+1])
				sb += uint64(f.pixels.Pix[i+2])
				sa += uint64(f.pixels.Pix[i+3])
			}
		}
		n += uint64(part.Dx() * part.Dy())
	}
	if n == 0 {
		return color.RGBA{}
	}
	col := color.RGBA{R: byte(sr / n), G: byte(sg / n), B: byte(sb / n), A: byte(sa / n)}
	s.mosaicColors[key] = col
	return col
}
