package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/egoist/mygo/ui"
)

// annotateTool is one drawing mode of the selection's annotation bar.
type annotateTool int

const (
	toolNone annotateTool = iota
	toolRect
	toolEllipse
	toolArrow
	toolPen
	toolText
	toolMosaic
)

// annotateColors is the fixed palette: four colors chosen to read on any
// screen content in both themes.
var annotateColors = []color.RGBA{
	{R: 0xE5, G: 0x48, B: 0x4D, A: 255}, // red
	{R: 0xFF, G: 0xC5, B: 0x3D, A: 255}, // yellow
	{R: 0x3E, G: 0x63, B: 0xDD, A: 255}, // blue
	{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}, // white
}

var annotateColorNames = []string{"红色", "黄色", "蓝色", "白色"}

// annotateStrokes maps a stroke slot to a pixel width and the text size that
// keeps labels in proportion to the strokes around them.
var annotateStrokes = []struct {
	width    float32
	fontSize int
}{
	{2, 16},
	{4, 21},
	{6, 27},
}

// annotation is one committed drawing operation, stored in the screen
// coordinates the selection uses so every frame can render its share.
type annotation struct {
	tool   annotateTool
	color  color.RGBA
	width  float32
	points []image.Point
	text   string
	// bitmap carries the rasterized glyphs of a text annotation.
	bitmap *image.RGBA
	// picture caches the UI bitmap of a text annotation for the live overlay.
	picture *ui.Bitmap
	// mosaicCache keeps the averaged color of each touched block, computed
	// once from the base pixels.
	mosaicCache map[image.Point]color.RGBA
}

// textEdit is the in-progress text annotation.
type textEdit struct {
	at    image.Point
	value string
}

// delayState is a running countdown capture.
type delayState struct {
	frame     int
	remaining int
	total     int
}

func (t annotateTool) label() string {
	switch t {
	case toolRect:
		return "矩形"
	case toolEllipse:
		return "椭圆"
	case toolArrow:
		return "箭头"
	case toolPen:
		return "画笔"
	case toolText:
		return "文字"
	case toolMosaic:
		return "马赛克"
	}
	return "无"
}

// --- text rasterization -----------------------------------------------------

var (
	textFontOnce  sync.Once
	textFontBytes []byte
	textFontErr   error
	textFaces     map[int]font.Face
	textFaceMu    sync.Mutex
)

// loadTextFont reads a system font that covers Chinese text. Everything ships
// no font files; Windows always has one of these.
func loadTextFont() {
	textFontOnce.Do(func() {
		candidates := []string{"msyh.ttc", "msyhbd.ttc", "simhei.ttf", "segoeui.ttf", "arial.ttf"}
		for _, name := range candidates {
			data, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "Fonts", name))
			if err == nil {
				textFontBytes = data
				return
			}
		}
		textFontErr = os.ErrNotExist
	})
}

// textFace returns a face of the requested pixel size, reusing parsed fonts
// across sizes.
func textFace(size int) (font.Face, error) {
	loadTextFont()
	if textFontErr != nil {
		return nil, textFontErr
	}
	textFaceMu.Lock()
	defer textFaceMu.Unlock()
	if textFaces == nil {
		textFaces = map[int]font.Face{}
	}
	if face, ok := textFaces[size]; ok {
		return face, nil
	}
	faces, err := opentype.ParseCollection(textFontBytes)
	if err != nil {
		single, singleErr := opentype.Parse(textFontBytes)
		if singleErr != nil {
			return nil, singleErr
		}
		return newOpentypeFace(single, size)
	}
	font0, fontErr := faces.Font(0)
	if fontErr != nil {
		return nil, fontErr
	}
	return newOpentypeFace(font0, size)
}

func newOpentypeFace(f *opentype.Font, size int) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     96,
		Hinting: font.HintingFull,
	})
}

// rasterizeText draws text onto a transparent image sized to it, so the live
// overlay and the flattened output share the exact same pixels.
func rasterizeText(text string, size int, col color.RGBA) *image.RGBA {
	if text == "" {
		return nil
	}
	face, err := textFace(size)
	if err != nil {
		return nil
	}
	measure := &font.Drawer{Face: face}
	width := measure.MeasureString(text).Ceil()
	margin := size/3 + 2
	img := image.NewRGBA(image.Rect(0, 0, width+margin*2, size+margin*2))
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(margin, margin+size-size/6),
	}
	d.DrawString(text)
	return img
}

// --- drawing primitives on a region-local image ------------------------------

func fillCircle(dst *image.RGBA, cx, cy, radius float64, col color.RGBA) {
	if radius < 0.5 {
		radius = 0.5
	}
	for y := int(math.Floor(cy - radius)); y <= int(math.Ceil(cy+radius)); y++ {
		for x := int(math.Floor(cx - radius)); x <= int(math.Ceil(cx+radius)); x++ {
			if x < dst.Rect.Min.X || x >= dst.Rect.Max.X || y < dst.Rect.Min.Y || y >= dst.Rect.Max.Y {
				continue
			}
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= radius*radius {
				blendPixel(dst, x, y, col)
			}
		}
	}
}

// thickLine strokes a segment with round caps by stamping circles along it.
func thickLine(dst *image.RGBA, a, b image.Point, radius float64, col color.RGBA) {
	length := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
	steps := int(length/2) + 1
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := float64(a.X) + (float64(b.X-a.X))*t
		y := float64(a.Y) + (float64(b.Y-a.Y))*t
		fillCircle(dst, x, y, radius, col)
	}
}

func fillRectPixels(dst *image.RGBA, r image.Rectangle, col color.RGBA) {
	r = r.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			blendPixel(dst, x, y, col)
		}
	}
}

func blendPixel(dst *image.RGBA, x, y int, col color.RGBA) {
	i := dst.PixOffset(x, y)
	srcA := uint32(col.A)
	if srcA == 255 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = col.R, col.G, col.B, 255
		return
	}
	dstA := uint32(dst.Pix[i+3])
	outA := srcA + dstA*(255-srcA)/255
	if outA == 0 {
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = 0, 0, 0, 0
		return
	}
	channels := []byte{col.R, col.G, col.B}
	for c, ch := range channels {
		src := uint32(ch) * srcA
		back := uint32(dst.Pix[i+c]) * dstA * (255 - srcA) / 255
		dst.Pix[i+c] = byte((src + back) / outA)
	}
	dst.Pix[i+3] = byte(outA)
}

// --- annotation rendering ----------------------------------------------------

// drawAnnotation renders one annotation onto a region-local image. The base is
// the flattened capture without annotations, which mosaic blocks sample from.
func drawAnnotation(dst *image.RGBA, a *annotation, base *image.RGBA) {
	offset := dst.Rect.Min
	half := float64(a.width) / 2
	local := func(p image.Point) image.Point { return p.Sub(offset) }
	switch a.tool {
	case toolRect:
		r := image.Rectangle{Min: local(a.points[0]), Max: local(a.points[1])}
		normalizeRect(&r)
		w := int(a.width)
		fillRectPixels(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), a.color)
		fillRectPixels(dst, image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), a.color)
		fillRectPixels(dst, image.Rect(r.Min.X, r.Min.Y+w, r.Min.X+w, r.Max.Y-w), a.color)
		fillRectPixels(dst, image.Rect(r.Max.X-w, r.Min.Y+w, r.Max.X, r.Max.Y-w), a.color)
	case toolEllipse:
		drawEllipseOutline(dst, local(a.points[0]), local(a.points[1]), a.width, a.color)
	case toolArrow:
		drawArrow(dst, local(a.points[0]), local(a.points[1]), a.width, a.color)
	case toolPen:
		points := make([]image.Point, 0, len(a.points))
		for _, p := range a.points {
			points = append(points, local(p))
		}
		drawPen(dst, points, half, a.color)
	case toolText:
		if a.bitmap != nil {
			at := local(a.points[0])
			draw.Draw(dst, image.Rect(at.X, at.Y, at.X+a.bitmap.Rect.Dx(), at.Y+a.bitmap.Rect.Dy()), a.bitmap, image.Point{}, draw.Over)
		}
	case toolMosaic:
		drawMosaic(dst, a, base, offset)
	}
}

func drawRectOutlinePixels(dst *image.RGBA, r image.Rectangle, width float32, col color.RGBA) {
	normalizeRect(&r)
	w := int(width)
	fillRectPixels(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), col)
	fillRectPixels(dst, image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), col)
	fillRectPixels(dst, image.Rect(r.Min.X, r.Min.Y+w, r.Min.X+w, r.Max.Y-w), col)
	fillRectPixels(dst, image.Rect(r.Max.X-w, r.Min.Y+w, r.Max.X, r.Max.Y-w), col)
}

func drawEllipseOutline(dst *image.RGBA, a, b image.Point, width float32, col color.RGBA) {
	r := image.Rectangle{Min: a, Max: b}
	normalizeRect(&r)
	cx := float64(r.Min.X+r.Max.X) / 2
	cy := float64(r.Min.Y+r.Max.Y) / 2
	rx := float64(r.Dx()) / 2
	ry := float64(r.Dy()) / 2
	if rx < 1 || ry < 1 {
		return
	}
	segments := int(math.Pi*math.Hypot(rx, ry)/3) + 16
	half := float64(width) / 2
	prev := image.Pt(int(cx+rx), int(cy))
	for i := 1; i <= segments; i++ {
		angle := 2 * math.Pi * float64(i) / float64(segments)
		pt := image.Pt(int(cx+rx*math.Cos(angle)), int(cy+ry*math.Sin(angle)))
		thickLine(dst, prev, pt, half, col)
		prev = pt
	}
}

func drawPen(dst *image.RGBA, points []image.Point, radius float64, col color.RGBA) {
	for i := 1; i < len(points); i++ {
		thickLine(dst, points[i-1], points[i], radius, col)
	}
	if len(points) == 1 {
		fillCircle(dst, float64(points[0].X), float64(points[0].Y), radius, col)
	}
}

func drawArrow(dst *image.RGBA, from, to image.Point, width float32, col color.RGBA) {
	half := float64(width) / 2
	thickLine(dst, from, to, half, col)
	// The head is a chevron: two segments going back from the tip.
	angle := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
	length := 12 + float64(width)*2
	spread := 0.45
	for _, side := range []float64{-1, 1} {
		dir := angle + math.Pi + side*spread
		back := image.Pt(int(float64(to.X)+length*math.Cos(dir)), int(float64(to.Y)+length*math.Sin(dir)))
		thickLine(dst, to, back, half+1, col)
	}
}

const mosaicBlock = 10

// drawMosaic fills every block the stroke touches with the average color of
// that block in the base image. Averages are cached on the annotation, so
// repeated renders do not re-read the pixels.
func drawMosaic(dst *image.RGBA, a *annotation, base *image.RGBA, offset image.Point) {
	if a.mosaicCache == nil {
		a.mosaicCache = map[image.Point]color.RGBA{}
	}
	radius := mosaicBrush(a.width)
	touched := map[image.Point]bool{}
	for _, pt := range a.points {
		p := pt.Sub(offset)
		bx, by := p.X/mosaicBlock, p.Y/mosaicBlock
		r := int(math.Ceil(radius / mosaicBlock))
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				centre := image.Pt((bx+dx)*mosaicBlock+mosaicBlock/2, (by+dy)*mosaicBlock+mosaicBlock/2)
				if math.Hypot(float64(centre.X-p.X), float64(centre.Y-p.Y)) <= radius {
					touched[image.Pt((bx+dx)*mosaicBlock, (by+dy)*mosaicBlock)] = true
				}
			}
		}
	}
	for key := range touched {
		col, ok := a.mosaicCache[key]
		if !ok {
			col = averageColor(base, image.Rect(key.X, key.Y, key.X+mosaicBlock, key.Y+mosaicBlock))
			a.mosaicCache[key] = col
		}
		fillRectPixels(dst, image.Rect(key.X, key.Y, key.X+mosaicBlock, key.Y+mosaicBlock), col)
	}
}

func mosaicBrush(width float32) float64 {
	return 14 + float64(width)*3
}

// averageColor blends the block of the base image the rectangle covers.
func averageColor(base *image.RGBA, r image.Rectangle) color.RGBA {
	r = r.Intersect(base.Rect)
	var sr, sg, sb, sa uint64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := base.PixOffset(x, y)
			sr += uint64(base.Pix[i])
			sg += uint64(base.Pix[i+1])
			sb += uint64(base.Pix[i+2])
			sa += uint64(base.Pix[i+3])
		}
	}
	n := uint64(max(1, r.Dx()*r.Dy()))
	return color.RGBA{R: byte(sr / n), G: byte(sg / n), B: byte(sb / n), A: byte(sa / n)}
}

func normalizeRect(r *image.Rectangle) {
	if r.Max.X < r.Min.X {
		r.Min.X, r.Max.X = r.Max.X, r.Min.X
	}
	if r.Max.Y < r.Min.Y {
		r.Min.Y, r.Max.Y = r.Max.Y, r.Min.Y
	}
}

// --- flatten ------------------------------------------------------------------

// flatten composites the captured frames with every annotation into the image
// that copy and pin hand out.
func flatten(region image.Rectangle, frames []screenFrame, annotations []annotation) *image.RGBA {
	base := cropFrames(region, frames)
	for i := range annotations {
		drawAnnotation(base, &annotations[i], base)
	}
	return base
}

// --- capture state machine ----------------------------------------------------

// toolbarWidth is the fixed width of the two-row action bar.
const toolbarWidth = 320

// pickTool selects or toggles an annotation tool and clears any draft.
func (c *capture) pickTool(s *selection, tool annotateTool) {
	if s.text != nil {
		s.text = nil
	}
	if s.tool == tool {
		s.tool = toolNone
	} else {
		s.tool = tool
		s.draft = nil
	}
	c.invalidateCapture(s)
}

func (c *capture) cycleColor(s *selection) {
	s.color = (s.color + 1) % len(annotateColors)
	c.invalidateCapture(s)
}

func (c *capture) pickStroke(s *selection, index int) {
	if index < 0 || index >= len(annotateStrokes) {
		return
	}
	s.stroke = index
	c.invalidateCapture(s)
}

func (c *capture) undoAnnotation(s *selection) {
	if len(s.annotations) == 0 {
		return
	}
	last := s.annotations[len(s.annotations)-1]
	s.annotations = s.annotations[:len(s.annotations)-1]
	s.redo = append(s.redo, last)
	c.invalidateCapture(s)
}

func (c *capture) redoAnnotation(s *selection) {
	if len(s.redo) == 0 {
		return
	}
	last := s.redo[len(s.redo)-1]
	s.redo = s.redo[:len(s.redo)-1]
	s.annotations = append(s.annotations, last)
	c.invalidateCapture(s)
}

// escapeCapture is the single Esc handler: first it backs out of whatever
// annotation state is active, then it closes the selection.
func (c *capture) escapeCapture(s *selection) {
	switch {
	case s.delay != nil:
		s.delay = nil
		c.invalidateCapture(s)
	case s.text != nil:
		s.text = nil
		c.invalidateCapture(s)
	case s.draft != nil:
		s.draft = nil
		s.tool = toolNone
		c.invalidateCapture(s)
	case s.tool != toolNone:
		s.tool = toolNone
		c.invalidateCapture(s)
	default:
		c.closeSelection()
	}
}

// captureMonitor makes the monitor under the cursor the whole selection.
