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
	active    *selection
	pins      []*pinWindow
	magnifier bool
	// annotation defaults from settings.
	annotateColor  int
	annotateStroke int
	pinKeepZoom    bool
	// changed reports a pin was added or removed, so the tray menu can follow.
	changed func()
}

// pinWindow is one on-screen pin and its see-through state.
type pinWindow struct {
	window *mygo.Window
	done   func()
	// through marks the mouse-transparent mode; the field lives here because a
	// click-through window receives no input to toggle itself.
	through bool
}
type screenFrame struct {
	bounds  image.Rectangle
	pixels  *image.RGBA
	picture *ui.Bitmap
	window  *mygo.Window
	index   int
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
	// annotation state; tool owns the pointer while it is not none.
	tool        annotateTool
	color       int
	stroke      int
	annotations []annotation
	redo        []annotation
	draft       *annotation
	text        *textEdit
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
		toPoint := func(g image.Point) ui.Point {
			return ui.Point{X: r.X + float32(g.X-f.bounds.Min.X)*dx, Y: r.Y + float32(g.Y-f.bounds.Min.Y)*dy}
		}
		toColor := func(c color.RGBA) ui.Color { return ui.Color{R: c.R, G: c.G, B: c.B, A: c.A} }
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
		// Annotations draw after the shade and the selection border, clipped to
		// the region, so a stroke never bleeds outside the selection.
		if !cropped.Empty() && (len(s.annotations) > 0 || s.draft != nil || s.text != nil) {
			regionOnFrame := toRect(s.region.Intersect(f.bounds))
			p.Clip(regionOnFrame, 0, func() {
				anns := s.annotations
				for i := range anns {
					a := &anns[i]
					switch a.tool {
					case toolRect:
						r2 := image.Rectangle{Min: a.points[0], Max: a.points[1]}
						normalizeRect(&r2)
						p.Stroke(toRect(r2), toColor(a.color), 0, a.width)
					case toolEllipse:
						r2 := image.Rectangle{Min: a.points[0], Max: a.points[1]}
						normalizeRect(&r2)
						cx := float32(r2.Min.X+r2.Max.X) / 2
						cy := float32(r2.Min.Y+r2.Max.Y) / 2
						rx := float32(r2.Dx()) / 2
						ry := float32(r2.Dy()) / 2
						if rx < 1 || ry < 1 {
							continue
						}
						segments := int(math.Pi*math.Hypot(float64(rx), float64(ry))/3) + 16
						radius := float32(a.width) / 2
						for k := 0; k <= segments; k++ {
							angle := 2 * math.Pi * float64(k) / float64(segments)
							pt := toPoint(image.Pt(int(float64(cx)+float64(rx)*math.Cos(angle)), int(float64(cy)+float64(ry)*math.Sin(angle))))
							p.Fill(ui.Rect{X: pt.X - radius, Y: pt.Y - radius, W: radius * 2, H: radius * 2}, toColor(a.color), radius)
						}
					case toolArrow:
						from, to := toPoint(a.points[0]), toPoint(a.points[1])
						drawPainterLine(p, from, to, float32(a.width)/2, toColor(a.color))
						angle := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
						length := 12 + float64(a.width)*2
						for _, side := range []float64{-1, 1} {
							dir := angle + math.Pi + side*0.45
							back := ui.Point{X: to.X + float32(length*math.Cos(dir)), Y: to.Y + float32(length*math.Sin(dir))}
							drawPainterLine(p, to, back, float32(a.width)/2+1, toColor(a.color))
						}
					case toolPen:
						prev := toPoint(a.points[0])
						for _, pt := range a.points[1:] {
							next := toPoint(pt)
							drawPainterLine(p, prev, next, float32(a.width)/2, toColor(a.color))
							prev = next
						}
					case toolText:
						if a.bitmap != nil && a.picture == nil {
							a.picture = ui.NewBitmap(a.bitmap)
						}
						if a.picture != nil {
							p.Image(a.picture, ui.Rect{X: toPoint(a.points[0]).X, Y: toPoint(a.points[0]).Y, W: float32(a.bitmap.Rect.Dx()), H: float32(a.bitmap.Rect.Dy())}, ui.FillBox)
						}
					case toolMosaic:
						if a.mosaicCache == nil {
							a.mosaicCache = map[image.Point]color.RGBA{}
						}
						radius := mosaicBrush(a.width)
						for _, pt := range a.points {
							bx, by := (pt.X-f.bounds.Min.X)/mosaicBlock, (pt.Y-f.bounds.Min.Y)/mosaicBlock
							r := int(math.Ceil(radius / mosaicBlock))
							for dy2 := -r; dy2 <= r; dy2++ {
								for dx2 := -r; dx2 <= r; dx2++ {
									key := image.Point{X: (bx + dx2) * mosaicBlock, Y: (by + dy2) * mosaicBlock}
									if _, ok := a.mosaicCache[key]; ok {
										p.Fill(toRect(image.Rectangle{Min: key, Max: key.Add(image.Pt(mosaicBlock, mosaicBlock))}), toColor(a.mosaicCache[key]), 0)
										continue
									}
									centre := image.Pt(key.X+mosaicBlock/2, key.Y+mosaicBlock/2)
									local := centre.Sub(f.bounds.Min)
									if local.X < 0 || local.Y < 0 || local.X >= f.pixels.Rect.Dx() || local.Y >= f.pixels.Rect.Dy() {
										continue
									}
									avg := averageColor(f.pixels, image.Rect(local.X, local.Y, local.X+mosaicBlock, local.Y+mosaicBlock))
									a.mosaicCache[key] = avg
									p.Fill(toRect(image.Rectangle{Min: key, Max: key.Add(image.Pt(mosaicBlock, mosaicBlock))}), toColor(avg), 0)
								}
							}
						}
					}
				}
				if s.draft != nil {
					d := s.draft
					switch d.tool {
					case toolRect:
						r2 := image.Rectangle{Min: d.points[0], Max: d.points[1]}
						normalizeRect(&r2)
						p.Stroke(toRect(r2), toColor(d.color), 0, d.width)
					case toolEllipse:
						r2 := image.Rectangle{Min: d.points[0], Max: d.points[1]}
						normalizeRect(&r2)
						cx := float32(r2.Min.X+r2.Max.X) / 2
						cy := float32(r2.Min.Y+r2.Max.Y) / 2
						rx := float32(r2.Dx()) / 2
						ry := float32(r2.Dy()) / 2
						if rx >= 1 && ry >= 1 {
							segments := int(math.Pi*math.Hypot(float64(rx), float64(ry))/3) + 16
							radius := float32(d.width) / 2
							for k := 0; k <= segments; k++ {
								angle := 2 * math.Pi * float64(k) / float64(segments)
								pt := toPoint(image.Pt(int(float64(cx)+float64(rx)*math.Cos(angle)), int(float64(cy)+float64(ry)*math.Sin(angle))))
								p.Fill(ui.Rect{X: pt.X - radius, Y: pt.Y - radius, W: radius * 2, H: radius * 2}, toColor(d.color), radius)
							}
						}
					case toolArrow:
						from, to := toPoint(d.points[0]), toPoint(d.points[1])
						drawPainterLine(p, from, to, float32(d.width)/2, toColor(d.color))
						angle := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
						length := 12 + float64(d.width)*2
						for _, side := range []float64{-1, 1} {
							dir := angle + math.Pi + side*0.45
							back := ui.Point{X: to.X + float32(length*math.Cos(dir)), Y: to.Y + float32(length*math.Sin(dir))}
							drawPainterLine(p, to, back, float32(d.width)/2+1, toColor(d.color))
						}
					case toolPen, toolMosaic:
						prev := toPoint(d.points[0])
						for _, pt := range d.points[1:] {
							next := toPoint(pt)
							drawPainterLine(p, prev, next, float32(mosaicBrush(d.width)/2), toColor(d.color))
							prev = next
						}
					}
				}
			})
		}
		// The text editor draws on the region so the typed text lands where the
		// user clicked.
		if s.text != nil {
			editorRect := image.Rect(s.text.at.X, s.text.at.Y, s.text.at.X+240, s.text.at.Y+40)
			if box := toRect(editorRect.Intersect(f.bounds)); box.W > 0 && box.H > 0 {
				if draft := rasterizeText(s.text.value+"|", annotateStrokes[s.stroke].fontSize, annotateColors[s.color]); draft != nil {
					p.Image(ui.NewBitmap(draft), ui.Rect{X: toPoint(s.text.at).X, Y: toPoint(s.text.at).Y, W: float32(draft.Rect.Dx()), H: float32(draft.Rect.Dy())}, ui.FillBox)
				}
			}
		}
		// A window under the cursor lights up during the pick phase, and a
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
		if s.delay != nil {
			// A countdown owns the screen until it fires or is cancelled.
			return true
		}
		if s.toolbar != nil {
			if s.tool != toolNone {
				// An annotation tool owns the pointer; selection gestures wait
				// until it is switched off.
				return c.annotatePointer(s, f, ev)
			}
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
				// The pick phase lights up the top-level window under the cursor
				// so a plain click can select it whole.
				if rect, ok := winapi.WindowRectAt(pointer()); ok {
					s.windowRect = rect
				} else {
					s.windowRect = image.Rectangle{}
				}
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
				// A click that barely moved picks the highlighted window whole.
				if delta := end.Sub(s.start); !s.windowRect.Empty() && abs(delta.X) <= 4 && abs(delta.Y) <= 4 {
					s.region = s.windowRect
				}
				if !s.region.Empty() {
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
	s.toolbar = mygo.NewWindow(mygo.WindowOptions{Title: "截图操作", Width: toolbarWidth, Height: 68, MinWidth: toolbarWidth, MinHeight: 68, MaxWidth: toolbarWidth, MaxHeight: 140, Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, Transparent: true, Content: ui.View(func(ctx *ui.Context) {
		theme.Apply(ctx)
		ctx.Root().Background(ui.Transparent)
		ctx.OnShortcut(0, ui.KeyEscape, func() { c.escapeCapture(s) })
		ctx.OnShortcut(ui.Ctrl, ui.KeyC, func() { c.copy(s) })
		ctx.OnShortcut(0, ui.KeyF2, func() { c.pin(s) })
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
		ctx.OnShortcut(0, ui.KeyF, func() { c.captureMonitor(s) })
		ctx.OnShortcut(0, ui.KeyD, func() { c.startDelay(s, 3) })
		for _, adjust := range []struct {
			key    ui.Key
			second int
		}{{ui.Key1, 1}, {ui.Key3, 3}, {ui.Key5, 5}} {
			second := adjust.second
			ctx.OnShortcut(ui.Shift, adjust.key, func() { c.startDelay(s, second) })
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
		ui.Box(ctx).Fill().Children(func() {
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
							annotateButton(ctx, lucide.Undo2(), "撤销标注 (Ctrl+Z)", false, func() { c.undoAnnotation(s) })
							annotateButton(ctx, lucide.Redo2(), "重做标注 (Ctrl+Shift+Z)", false, func() { c.redoAnnotation(s) })
							annotateSeparator(ctx)
							for _, mapping := range []struct {
								tool annotateTool
								icon func() *ui.SVG
							}{{toolRect, lucide.Square}, {toolEllipse, lucide.Circle}, {toolArrow, lucide.MoveUpRight}, {toolPen, lucide.Pencil}, {toolText, lucide.Type}, {toolMosaic, lucide.Grid3x3}} {
								m := mapping
								annotateButton(ctx, m.icon(), m.tool.label()+" ("+m.tool.hotkey()+")", s.tool == m.tool, func() { c.pickTool(s, m.tool) })
							}
							annotateSeparator(ctx)
							col := annotateColors[s.color]
							swatches := ui.Box(ctx).Size(24, 24).Radius(4).Center().Background(ui.Color{R: col.R, G: col.G, B: col.B, A: col.A}).Label("标注颜色 (Tab)：当前" + annotateColorNames[s.color])
							if swatches.Clicked() {
								c.cycleColor(s)
							}
							strokeLabel := []string{"细", "中", "粗"}[s.stroke]
							strokes := ui.Box(ctx).Size(24, 24).Radius(4).Center().Background(t.Text.Alpha(0.08)).Label("标注粗细 (1/2/3)：当前" + strokeLabel)
							strokes.Children(func() {
								components.Text(ctx, strokeLabel).FontSize(design.FontHint).TextColor(t.Text)
							})
							if strokes.Clicked() {
								c.pickStroke(s, (s.stroke+1)%len(annotateStrokes))
							}
							annotateSeparator(ctx)
							annotateButton(ctx, lucide.Copy(), "复制截图 (Ctrl+C)", false, func() { c.copy(s) })
							annotateButton(ctx, lucide.Pin(), "贴图 (F2)", false, func() { c.pin(s) })
							annotateButton(ctx, lucide.Maximize(), "全屏截图 (F)", false, func() { c.captureMonitor(s) })
							annotateButton(ctx, lucide.Timer(), "延时 3 秒 (D)", false, func() { c.startDelay(s, 3) })
							annotateSeparator(ctx)
							annotateButton(ctx, lucide.X(), "取消截图 (Esc)", false, c.closeSelection)
						})
					})
				})
				if extra != "" {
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
	c.commitText(s)
	var data bytes.Buffer
	err := png.Encode(&data, flatten(s.region, s.frames, s.annotations))
	if err == nil {
		err = mygo.Clipboard.WriteImage(data.Bytes())
	}
	if err != nil {
		s.problem = "复制失败，请重试。"
		s.toolbar.SetSize(toolbarSize(s).X, toolbarSize(s).Y)
		c.positionToolbar(s)
		s.toolbar.Invalidate()
		return
	}
	c.closeSelection()
}

func (c *capture) pin(s *selection) {
	region := s.region
	bitmap := ui.NewBitmap(flatten(region, s.frames, s.annotations))
	original := region
	c.closeSelection()
	var w *mygo.Window
	var start image.Point
	var initial image.Rectangle
	dragging := false
	opacity := 1.0
	// through marks the mouse-transparent mode. A click-through pin receives no
	// input, so only the tray or another pin's controls can clear it.
	through := false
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
				winapi.MoveResizePixels(w.NativeHandle(), centeredRect(centre, image.Pt(width, height)))
			})
		})
	}
	w = mygo.NewWindow(mygo.WindowOptions{Title: "WinBox 贴图", Width: 200, Height: 160, Frameless: true, Hidden: true, AlwaysOnTop: true, SkipTaskbar: true, Content: ui.View(func(ctx *ui.Context) {
		theme.Apply(ctx)
		t := ctx.Theme()
		frame := ui.Box(ctx).Fill().BorderWidth(1).BorderColor(t.Text.Alpha(0.18))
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
						winapi.MoveResizePixels(hwnd, centeredRect(centre, original.Size()))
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
			if frame.Hovered() || !shownAt.IsZero() {
				ui.Row(ctx).Absolute().Top(4).Right(4).Gap(design.SpaceXS).Children(func() {
					if !shownAt.IsZero() {
						label := fmt.Sprintf("%d%%", int(math.Round(scale*100)))
						box := ui.Box(ctx).Padding(5, 2).Radius(design.RadiusKeycap).Background(ui.Color{R: 26, G: 24, B: 21, A: 200})
						box.Children(func() {
							components.Text(ctx, label).FontSize(design.FontKeycap).TextColor(ui.Color{R: 255, G: 255, B: 255})
						})
					}
					components.IconButton(ctx, lucide.EyeOff(), "鼠标穿透：点击落到下层窗口，用托盘「贴图」找回", components.IconButtonCompact).OnClick(func() {
						through = true
						winapi.SetClickThrough(w.NativeHandle(), true)
						w.Invalidate()
						c.changed()
					})
					components.IconButton(ctx, lucide.X(), "关闭贴图", components.IconButtonCompact).OnClick(func() { w.Destroy() })
				})
			}
		})
	})})
	winapi.HideSystemChrome(w.NativeHandle())
	winapi.DisableActivation(w.NativeHandle())
	c.pins = append(c.pins, &pinWindow{window: w, done: func() {
		through = false
		winapi.SetClickThrough(w.NativeHandle(), false)
		w.Invalidate()
	}})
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
		if pin.through {
			pin.through = false
			pin.done()
		}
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

// annotateEditorRow is the row the text tool edits in. A real text field keeps
// IME composition and Enter handling predictable.
func (c *capture) annotateEditorRow(ctx *ui.Context, s *selection) {
	t := ctx.Theme()
	editor := s.text
	ui.Row(ctx).FillWidth().Gap(3).AlignItems(ui.Center).Children(func() {
		box := components.TextBox(ctx, &editor.value, components.TextBoxOptions{}).Label("标注文字").Placeholder("输入标注文字，Enter 确认").FillWidth()
		box.OnSubmit(func() { c.commitText(s) })
		components.IconButton(ctx, lucide.Check(), "确认文字", components.IconButtonCompact).OnClick(func() { c.commitText(s) })
		ui.Box(ctx).Width(1).Height(16).Shrink(0).Background(t.Border)
		components.IconButton(ctx, lucide.X(), "取消文字 (Esc)", components.IconButtonCompact).OnClick(func() {
			s.text = nil
			if s.toolbar != nil {
				s.toolbar.Invalidate()
				s.toolbar.SetSize(toolbarSize(s).X, toolbarSize(s).Y)
				c.positionToolbar(s)
			}
		})
	})
}

// annotateButton is one action-bar button; selected draws an accent fill so
// the active tool and toggles read at a glance.
func annotateButton(ctx *ui.Context, icon *ui.SVG, label string, selected bool, action func()) {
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
	if b.Clicked() {
		action()
	}
}

func annotateSeparator(ctx *ui.Context) {
	ui.Box(ctx).Width(1).Height(16).Shrink(0).Background(ctx.Theme().Border)
}

// annotatePointer handles the pointer while an annotation tool is active; the
// selection move/resize gestures are suspended for the time being.
func (c *capture) annotatePointer(s *selection, f *screenFrame, ev ui.InputEvent) bool {
	pointer := winapi.PointerPixels(f.window.NativeHandle(), ev.X, ev.Y)
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return true
		}
		if s.text != nil {
			c.commitText(s)
			c.invalidateCapture(s)
			if s.toolbar != nil {
				s.toolbar.Invalidate()
			}
			return true
		}
		if !pointer.In(s.region) {
			s.tool = toolNone
			c.invalidateCapture(s)
			return true
		}
		switch s.tool {
		case toolPen, toolMosaic:
			s.draft = &annotation{tool: s.tool, color: annotateColors[s.color], width: annotateStrokes[s.stroke].width, points: []image.Point{pointer}}
		case toolText:
			s.text = &textEdit{at: pointer, value: ""}
			if s.toolbar != nil {
				s.toolbar.SetSize(toolbarSize(s).X, toolbarSize(s).Y)
				c.positionToolbar(s)
				s.toolbar.Invalidate()
			}
		default:
			s.draft = &annotation{tool: s.tool, color: annotateColors[s.color], width: annotateStrokes[s.stroke].width, points: []image.Point{pointer, pointer}}
		}
		c.invalidateCapture(s)
		return true
	case ui.InputPointerMove:
		if s.draft == nil {
			return true
		}
		switch s.draft.tool {
		case toolPen, toolMosaic:
			if last := s.draft.points[len(s.draft.points)-1]; last != pointer {
				s.draft.points = append(s.draft.points, pointer)
			}
		default:
			s.draft.points[1] = pointer
		}
		c.invalidateCapture(s)
		return true
	case ui.InputPointerUp:
		if s.draft == nil {
			return true
		}
		draft := s.draft
		s.draft = nil
		switch draft.tool {
		case toolRect, toolEllipse:
			r := image.Rectangle{Min: draft.points[0], Max: draft.points[1]}
			normalizeRect(&r)
			if r.Dx() < 3 || r.Dy() < 3 {
				return true
			}
			draft.points = []image.Point{r.Min, r.Max}
		case toolArrow:
			if math.Hypot(float64(draft.points[1].X-draft.points[0].X), float64(draft.points[1].Y-draft.points[0].Y)) < 8 {
				return true
			}
		case toolPen, toolMosaic:
			if len(draft.points) < 2 {
				return true
			}
		}
		s.annotations = append(s.annotations, *draft)
		s.redo = nil
		c.invalidateCapture(s)
		if s.toolbar != nil {
			s.toolbar.Invalidate()
		}
		return true
	case ui.InputScroll:
		return true
	default:
		return false
	}
}

// invalidateCapture redraws every selection overlay and keeps the action bar
// above them, so it can never slip behind the full-screen shade mid-session.
func (c *capture) invalidateCapture(s *selection) {
	c.invalidateSelection(s)
	c.raiseSelection(s)
}

func (c *capture) captureMonitor(s *selection) {
	s.delay = nil
	s.text = nil
	s.draft = nil
	cursor := winapi.CursorPosition()
	for i, f := range s.frames {
		if cursor.In(f.bounds) {
			s.region = f.bounds
			_ = i
			break
		}
	}
	if s.region.Empty() {
		return
	}
	c.invalidateCapture(s)
	c.positionToolbar(s)
	c.raiseSelection(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
}

// startDelay begins a countdown that ends in a full-monitor capture of the
// monitor under the cursor. Another press with a new duration reschedules.
func (c *capture) startDelay(s *selection, seconds int) {
	if seconds <= 0 {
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
	s.delay = &delayState{frame: frame, remaining: seconds, total: seconds}
	s.text = nil
	s.draft = nil
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() { c.tickDelay(s) })
	})
}

func (c *capture) tickDelay(s *selection) {
	if c.active != s || s.delay == nil {
		return
	}
	s.delay.remaining--
	if s.delay.remaining <= 0 {
		frame := s.frames[s.delay.frame]
		s.delay = nil
		s.region = frame.bounds
		c.invalidateCapture(s)
		c.showActions(s, frame.bounds.Min.Add(frame.bounds.Size().Div(2)))
		return
	}
	c.invalidateCapture(s)
	if s.toolbar != nil {
		s.toolbar.Invalidate()
	}
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() { c.tickDelay(s) })
	})
}

// commitText turns the editor's value into a text annotation.
func (c *capture) commitText(s *selection) {
	if s.text == nil {
		return
	}
	value := strings.TrimRight(s.text.value, " ")
	if value != "" {
		size := annotateStrokes[s.stroke].fontSize
		s.annotations = append(s.annotations, annotation{
			tool:   toolText,
			color:  annotateColors[s.color],
			width:  float32(annotateStrokes[s.stroke].width),
			points: []image.Point{s.text.at},
			text:   value,
			bitmap: rasterizeText(value, size, annotateColors[s.color]),
		})
		s.redo = nil
	}
	s.text = nil
	if s.toolbar != nil {
		s.toolbar.SetSize(toolbarSize(s).X, toolbarSize(s).Y)
		c.positionToolbar(s)
		s.toolbar.Invalidate()
	}
}

// hotkey returns the keyboard shortcut that picks the tool.
func (t annotateTool) hotkey() string {
	switch t {
	case toolRect:
		return "R"
	case toolEllipse:
		return "E"
	case toolArrow:
		return "A"
	case toolPen:
		return "P"
	case toolText:
		return "T"
	case toolMosaic:
		return "M"
	}
	return ""
}

// drawPainterLine strokes a segment with round caps out of filled circles, the
// only primitive the painter offers for arbitrary lines.
func drawPainterLine(p *ui.Painter, a, b ui.Point, radius float32, c ui.Color) {
	length := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
	steps := int(length/2) + 1
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		x := a.X + (b.X-a.X)*t
		y := a.Y + (b.Y-a.Y)*t
		p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}, c, radius)
	}
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
