package editor

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExternalMarkGeometryAtThePageType(t *testing.T) {
	w, h, descent := ExternalMarkBox(15)
	if h < 11 || h > 11.5 {
		t.Fatalf("mark height at 15 DIP = %.2f, want 0.75 em", h)
	}
	if gap := w - h; math.Abs(float64(gap-2.7)) > .01 {
		t.Fatalf("mark gap at 15 DIP = %.2f, want 0.18 em", gap)
	}
	if descent <= 1 || descent >= 2 {
		t.Fatalf("mark descent at 15 DIP = %.2f, want the x-height centre below the baseline", descent)
	}
	if got := ExternalMarkStroke(15); got < 1.05 || got > 1.2 {
		t.Fatalf("mark stroke at 15 DIP = %.2f, want the Lucide 2.0 stroke near one pixel", got)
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

func TestExternalMarkHangsOnlyAtBlockEnd(t *testing.T) {
	for _, tc := range []struct {
		src       string
		wantWidth float32
		name      string
	}{
		{"[link](https://example.test)\n\nend", ExternalMarkGap(15), "block end"},
		{"[link](https://example.test) tail\n\nend", 15*0.18 + 15*0.75, "followed by text"},
	} {
		h := newHarness(t, tc.src)
		h.caretAt(len(tc.src))
		opts := h.e.Options()
		opts.FontSize = 15
		h.e.SetOptions(opts)
		h.frame()
		l := h.e.leaves[0]
		var mark *piece
		for i := range l.view.disp.pieces {
			if l.view.disp.pieces[i].obj != nil && l.view.disp.pieces[i].obj.linkMark {
				mark = &l.view.disp.pieces[i]
				break
			}
		}
		if mark == nil {
			t.Fatalf("%s: no external mark", tc.name)
		}
		if math.Abs(float64(mark.span.ObjectWidth-tc.wantWidth)) > .01 {
			t.Fatalf("%s: mark advance = %.2f, want %.2f", tc.name, mark.span.ObjectWidth, tc.wantWidth)
		}
	}
}
