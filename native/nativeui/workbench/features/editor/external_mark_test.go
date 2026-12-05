package editor

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExternalMarkGeometryAtThePageType(t *testing.T) {
	w, h, descent := ExternalMarkBox(15)
	if h < 8.5 || h > 9 {
		t.Fatalf("mark height at 15 DIP = %.2f, want about 0.58 em", h)
	}
	if gap := w - h; math.Abs(float64(gap-2.25)) > .01 {
		t.Fatalf("mark gap at 15 DIP = %.2f, want 0.15 em", gap)
	}
	if descent <= 0 || descent >= 1 {
		t.Fatalf("mark descent at 15 DIP = %.2f, want the x-height centre below the baseline", descent)
	}
	if got := ExternalMarkStroke(15); got < .55 || got > .7 {
		t.Fatalf("mark stroke at 15 DIP = %.2f, want the Solar 1.5 stroke", got)
	}
}

func TestExternalMarkPointsStayInsideTheirBox(t *testing.T) {
	r := ui.Rect{X: 100, Y: 40, W: 11, H: 9}
	points := externalMarkPoints(r)
	if len(points) < 20 {
		t.Fatalf("mark points = %d, want the box and the arrow", len(points))
	}
	stroke := ExternalMarkStroke(15) / 2
	for _, p := range points {
		if math.IsNaN(float64(p[0])) {
			continue
		}
		if p[0] < r.X-0.01 || p[0] > r.X+r.W+0.01 || p[1] < r.Y-0.01 || p[1] > r.Y+r.H+0.01 {
			t.Fatalf("mark point %v escapes its box %+v (stroke %.2f)", p, r, stroke)
		}
	}
}
