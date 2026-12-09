package main

import (
	"fmt"
	"image"
	"image/color"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tiramission/winbox/source/internal/design"
	"github.com/tiramission/winbox/source/internal/winapi"
)

type capture struct {
	active                *selection
	pins                  []*pinWindow
	nextPinID             int
	magnifier             bool
	disableSmartSelection bool
	// annotation defaults from settings.
	annotateColor  int
	annotateStroke int
	pinKeepZoom    bool
	pinKey         string
	// changed reports a pin was added or removed, so the tray menu can follow.
	changed  func()
	feedback func(string)
}

type screenFrame struct {
	canvas  ui.Element
	cursor  *ui.Signal[style.CursorShape]
	bounds  image.Rectangle
	pixels  *image.RGBA
	picture *ui.Bitmap
	window  *mygo.Window
}
type selection struct {
	toolbarChanges  ui.Signal[uint64]
	modeChanges     ui.Signal[uint64]
	modeBar         *mygo.Window
	pickWindow      bool
	pickDisplay     bool
	windowBusy      bool
	windowOptions   []winapi.CaptureWindow
	windowProblem   string
	windowPixels    *image.RGBA
	windowPicture   *ui.Bitmap
	windowTarget    uintptr
	frames          []screenFrame
	taskbars        []winapi.TaskbarState
	ready           bool
	previous        uintptr
	start           image.Point
	region          image.Rectangle
	dragging        bool
	adjusting       bool
	editStart       image.Point
	editOrigin      image.Rectangle
	editHandle      int
	hasCursor       bool
	cursor          image.Point
	toolbar         *mygo.Window
	dialogOpen      bool
	confirmReselect ui.Signal[bool]
	problem         string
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
	// delay runs while the desktop is available for interaction.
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
		s.frames = append(s.frames, screenFrame{
			bounds: r, pixels: pix, picture: ui.NewBitmap(pix),
			cursor: ui.NewSignal(style.CursorCrosshair),
		})
	}
	c.active = s
	for i := range s.frames {
		f := &s.frames[i]
		f.window = design.NewWindow(mygo.WindowOptions{Title: "WinBox 截图", Width: 200, Height: 200, Hidden: true, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Transparent: true, Content: design.FloatingView(func() { c.overlay(s, f) })})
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
		s.frames[i].canvas.Repaint()
	}
	s.frames[active].window.Focus()
	// Activating the selector can let the shell taskbar reclaim its
	// topmost position. Put every monitor overlay back above it afterward.
	for i := range s.frames {
		winapi.PlacePixels(s.frames[i].window.NativeHandle(), s.frames[i].bounds)
	}
	s.taskbars = winapi.LowerTaskbars(s.taskbars)
	c.showCaptureModes(s, s.frames[active].bounds)
	return nil
}

func (c *capture) closeSelection() {
	s := c.active
	if s == nil {
		return
	}
	c.active = nil
	s.closeDelay()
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

func (c *capture) overlay(s *selection, f *screenFrame) {
	ui.Current().Root().Style(style.Background(style.Transparent))

	ui.Shortcut(0, ui.KeyEscape, func() { c.escapeCapture(s) })
	ui.Box().Ref(&f.canvas).Style(style.Width(style.Fill), style.Height(style.Fill), style.Cursor(func() style.CursorShape {
		return f.cursor.Get()
	})).Draw(func(p *ui.Painter, r ui.Rect) {
		if !s.ready {
			return
		}
		accent := p.Theme().Accent
		dx, dy := r.W/float32(f.bounds.Dx()), r.H/float32(f.bounds.Dy())
		toRect := func(g image.Rectangle) ui.Rect {
			return ui.Rect{X: r.X + float32(g.Min.X-f.bounds.Min.X)*dx, Y: r.Y + float32(g.Min.Y-f.bounds.Min.Y)*dy, W: float32(g.Dx()) * dx, H: float32(g.Dy()) * dy}
		}
		p.Image(f.picture, r, ui.FillBox)
		cropped := s.region.Intersect(f.bounds)
		shade := style.RGBA(0, 0, 0, 135.0/255)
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
				p.Border(ui.Rect{X: edge.X - 1, Y: edge.Y - 1, W: edge.W + 2, H: edge.H + 2}, style.RGBA(0, 0, 0, 60.0/255), 1, 0)
				p.Border(edge, accent, 2, 0)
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
					p.Border(hr, accent, 2, 0)
					p.Border(ui.Rect{X: hr.X - 1, Y: hr.Y - 1, W: hr.W + 2, H: hr.H + 2}, style.RGBA(0, 0, 0, 60.0/255), 1, 0)
				}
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
				p.Fill(outer, style.RGB(255, 255, 255), handleSize/2)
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
			p.Shadow(ui.Rect{X: mx, Y: my, W: view, H: view}, 0, 0, 2, 6, 0, style.RGBA(0, 0, 0, 70.0/255))
			p.Border(ui.Rect{X: mx, Y: my, W: view, H: view}, accent, 1, 0)
			p.Fill(ui.Rect{X: mx + view/2, Y: my + 8, W: 1, H: view - 16}, guideColor(accent), 0)
			p.Fill(ui.Rect{X: mx + 8, Y: my + view/2, W: view - 16, H: 1}, guideColor(accent), 0)
		}
		if !cropped.Empty() && s.region.Max.Sub(image.Pt(1, 1)).In(f.bounds) {
			label := fmt.Sprintf("%d × %d", s.region.Dx(), s.region.Dy())
			const labelSize float32 = 12
			text := ui.ShapeText(label, style.FontSize(labelSize), 0)
			textW, textH := text.Width, text.Height
			boxW, boxH := textW+16, max(float32(24), textH+10)
			bx := r.X + float32(s.region.Max.X-f.bounds.Min.X)*dx - boxW
			by := r.Y + float32(s.region.Max.Y-f.bounds.Min.Y)*dy + 8
			if by+boxH > r.Y+r.H {
				by = r.Y + float32(s.region.Max.Y-f.bounds.Min.Y)*dy - boxH - 8
			}
			bx = max(r.X+4, min(bx, r.X+r.W-boxW-4))
			by = max(r.Y+4, min(by, r.Y+r.H-boxH-4))
			p.Shadow(ui.Rect{X: bx, Y: by, W: boxW, H: boxH}, 6, 0, 2, 6, 0, style.RGBA(0, 0, 0, 60.0/255))
			p.Fill(ui.Rect{X: bx, Y: by, W: boxW, H: boxH}, style.RGBA(26, 24, 21, 232.0/255), 6)
			p.Border(ui.Rect{X: bx, Y: by, W: boxW, H: boxH}, style.RGBA(255, 255, 255, 30.0/255), 1, 6)
			p.Text(text, bx+(boxW-textW)/2, by+(boxH-textH)/2, style.RGBA(255, 255, 255, 255.0/255))
		}
	})
	bindCapturePointer(f.canvas, func(ev captureInput) bool {
		if c.active != s {
			return false
		}
		if s.toolbar != nil {
			point := winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y)
			switch {
			case s.windowPixels == nil && (s.adjusting || s.tool == toolNone || ev.Mods&ui.Shift != 0):
				f.cursor.Set(selectionCursor(s, point))
			case s.tool != toolNone && point.In(s.region):
				f.cursor.Set(style.CursorCrosshair)
			default:
				f.cursor.Set(style.CursorDefault)
			}
		}
		if s.delay != nil || s.dialogOpen || s.confirmReselect.Peek() {
			return true
		}
		if s.pickWindow {
			return c.handleWindowPick(s, f, ev)
		}
		if s.pickDisplay {
			if ev.Kind == captureMove {
				s.windowRect = f.bounds
				c.invalidateSelection(s)
			}
			if ev.Kind == captureRelease && ev.Button == 0 && !ev.Canceled {
				point := winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y)
				for _, frame := range s.frames {
					if point.In(frame.bounds) {
						c.selectFullScreen(s, frame.bounds)
						break
					}
				}
			}
			return true
		}
		if s.toolbar != nil {
			if s.windowPixels == nil && (s.adjusting || (ev.Kind == capturePress && ev.Mods&ui.Shift != 0 && s.text == nil)) {
				return c.adjustSelection(s, f, ev)
			}
			if ev.Kind == capturePress || ev.Kind == captureRelease {
				point := winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y)
				if !point.In(s.region) {
					c.keepToolbarVisible(s)
				}
			}
			if s.tool != toolNone {
				// Unmodified pointer gestures draw with the active tool.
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
		case capturePress:
			if ev.Button != 0 {
				return false
			}
			s.start = pointer()
			if !c.disableSmartSelection {
				s.windowRect = winapi.CaptureElementAt(s.start)
			}
			s.cursor, s.hasCursor = s.start, true
			s.dragging = true
		case captureMove:
			s.cursor, s.hasCursor = pointer(), true
			if !s.dragging {
				if !c.disableSmartSelection {
					s.windowRect = winapi.CaptureElementAt(s.cursor)
				}
				for _, frame := range s.frames {
					frame.canvas.Repaint()
				}
				return true
			}
			s.region = selectionBounds(s.start, pointer()).Intersect(s.desktopBounds())
		case captureRelease:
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
			frame.canvas.Repaint()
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

func (c *capture) adjustSelection(s *selection, f *screenFrame, ev captureInput) bool {
	pointer := func() image.Point { return winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y) }
	switch ev.Kind {
	case capturePress:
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
	case captureMove:
		if s.dragging {
			s.region = s.limitRegion(adjustedSelection(s.editOrigin, s.editHandle, s.editStart, pointer()), s.editHandle == selectionMove)
		}
		c.invalidateSelection(s)
		return true
	case captureRelease:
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
	case captureScroll:
		return true
	default:
		return false
	}
}

func (c *capture) invalidateSelection(s *selection) {
	for i := range s.frames {
		s.frames[i].canvas.Repaint()
	}
}

func selectionCursor(s *selection, point image.Point) style.CursorShape {
	handle := selectionMove
	if s.dragging {
		handle = s.editHandle
	} else {
		handle = selectionHandleAt(s.region, point, 12)
	}
	switch handle {
	case 0, 4:
		return style.CursorResizeNWSE
	case 2, 6:
		return style.CursorResizeNESW
	case 1, 5:
		return style.CursorResizeNS
	case 3, 7:
		return style.CursorResizeEW
	case selectionMove:
		if s.dragging || point.In(s.region) {
			return style.CursorMove
		}
	}
	return style.CursorDefault
}

func guideColor(accent style.Color) style.Color {
	return style.RGBA(accent.R, accent.G, accent.B, 0.35294117647058826)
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
		frame.canvas.Repaint()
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
