package winapi

import (
	"image"
	"testing"
)

func TestMapPointerToPixelsUsesMonitorDPIAndNegativeOrigin(t *testing.T) {
	tests := []struct {
		name   string
		bounds image.Rectangle
		dpi    uintptr
		x, y   float32
		want   image.Point
	}{
		{
			name:   "left 150 percent monitor",
			bounds: image.Rect(-2880, -120, 0, 1680), dpi: 144,
			x: 96, y: 48, want: image.Pt(-2736, -48),
		},
		{
			name:   "primary 100 percent monitor",
			bounds: image.Rect(0, 0, 1920, 1080), dpi: 96,
			x: 96, y: 48, want: image.Pt(96, 48),
		},
		{
			name:   "missing DPI falls back to 96",
			bounds: image.Rect(-1920, 0, 0, 1080), dpi: 0,
			x: 96, y: 48, want: image.Pt(-1824, 48),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mapPointerToPixels(tt.bounds, tt.dpi, tt.x, tt.y); got != tt.want {
				t.Fatalf("mapPointerToPixels(%v, %d, %v, %v) = %v, want %v", tt.bounds, tt.dpi, tt.x, tt.y, got, tt.want)
			}
		})
	}
}
