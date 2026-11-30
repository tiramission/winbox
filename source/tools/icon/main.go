//go:build ignore

package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/oneo-me/onevra/source/theme"
)

type canvas struct {
	img   *image.RGBA
	scale int
}

func newCanvas(size, supersample int) *canvas {
	return &canvas{img: image.NewRGBA(image.Rect(0, 0, size*supersample, size*supersample)), scale: supersample}
}

func (c *canvas) blend(x, y int, col color.RGBA) {
	dst := c.img.RGBAAt(x, y)
	a := float64(col.A) / 255
	dst.R = uint8(float64(col.R)*a + float64(dst.R)*(1-a))
	dst.G = uint8(float64(col.G)*a + float64(dst.G)*(1-a))
	dst.B = uint8(float64(col.B)*a + float64(dst.B)*(1-a))
	dst.A = uint8(math.Min(255, float64(dst.A)+float64(col.A)))
	c.img.SetRGBA(x, y, dst)
}

func roundRectInside(x, y, left, top, right, bottom, radius float64) bool {
	if x < left || x > right || y < top || y > bottom {
		return false
	}
	cx := math.Min(math.Max(x, left+radius), right-radius)
	cy := math.Min(math.Max(y, top+radius), bottom-radius)
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= radius*radius
}

func (c *canvas) fillRoundRect(left, top, right, bottom, radius float64, col color.RGBA) {
	s := c.scale
	for py := int(top * float64(s)); py < int(bottom*float64(s)); py++ {
		for px := int(left * float64(s)); px < int(right*float64(s)); px++ {
			inside := 0
			for sy := 0; sy < s; sy++ {
				for sx := 0; sx < s; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/float64(s)) / float64(s)
					y := (float64(py) + (float64(sy)+0.5)/float64(s)) / float64(s)
					if roundRectInside(x, y, left, top, right, bottom, radius) {
						inside++
					}
				}
			}
			if inside == 0 {
				continue
			}
			edge := col
			edge.A = uint8(float64(col.A) * float64(inside) / float64(s*s))
			c.blend(px, py, edge)
		}
	}
}

func (c *canvas) downscale() *image.RGBA {
	s := c.scale
	w := c.img.Bounds().Dx() / s
	out := image.NewRGBA(image.Rect(0, 0, w, w))
	for y := 0; y < w; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, a int
			for sy := 0; sy < s; sy++ {
				for sx := 0; sx < s; sx++ {
					px := c.img.RGBAAt(x*s+sx, y*s+sy)
					r += int(px.R) * int(px.A)
					g += int(px.G) * int(px.A)
					b += int(px.B) * int(px.A)
					a += int(px.A)
				}
			}
			if a == 0 {
				continue
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / (s * s))})
		}
	}
	return out
}

func render(size int) *image.RGBA {
	const design = 1024.0
	k := float64(size) / design
	c := newCanvas(size, 8)
	accent := theme.LightPalette().Accent
	brand := color.RGBA{accent.R, accent.G, accent.B, 255}
	white := color.RGBA{255, 255, 255, 255}

	c.fillRoundRect(32*k, 32*k, 992*k, 992*k, 224*k, brand)
	c.fillRoundRect(232*k, 236*k, 690*k, 694*k, 92*k, white)
	c.fillRoundRect(292*k, 296*k, 630*k, 634*k, 46*k, brand)
	c.fillRoundRect(398*k, 402*k, 862*k, 810*k, 128*k, brand)
	c.fillRoundRect(448*k, 452*k, 812*k, 760*k, 84*k, white)
	return c.downscale()
}

func write(path string, img *image.RGBA) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	file, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		panic(err)
	}
}

func main() {
	write("assets/icon.png", render(1024))
	write("assets/tray.png", render(32))
}
