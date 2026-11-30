package overflowfade

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

var (
	paper = ui.RGB(255, 255, 255)
	ink   = ui.RGB(255, 0, 0)
	bar   = ui.RGB(0, 0, 200)
)

func channelDiff(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

// TestCutFollowsTheScrollState pins the one rule every surface leans on: an
// edge fades only while there is more content in that direction.
func TestCutFollowsTheScrollState(t *testing.T) {
	for _, tc := range []struct {
		name        string
		offset, max float32
		overflow    bool
		wantStart   bool
		wantEnd     bool
	}{
		{"fits", 0, 0, false, false, false},
		{"at the start", 0, 120, true, false, true},
		{"in the middle", 40, 120, true, true, true},
		{"at the end", 120, 120, true, true, false},
		{"one pixel short of the end", 119.8, 120, true, true, false},
		{"overflowing but not measured yet", 0, 0, true, false, true},
		{"scrolled but not measured", 10, 0, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, end := Cut(tc.offset, tc.max, tc.overflow)
			if start != tc.wantStart || end != tc.wantEnd {
				t.Fatalf("Cut(%v, %v, %v) = %v, %v; want %v, %v",
					tc.offset, tc.max, tc.overflow, start, end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestShowPaintsOnlyTheEdgesItIsGiven: no edge, no ink; an edge fades from the
// surface's own colour into the content.
func TestShowPaintsOnlyTheEdgesItIsGiven(t *testing.T) {
	shot := func(edges Edges) func(x, y int) color.RGBA {
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(paper).Children(func() {
				Show(c, ui.Rect{}, Fade{Edges: edges, Reach: 20, Tint: ink})
			})
		}, 200, 100)
		return func(x, y int) color.RGBA { return tester.Image().RGBAAt(x, y) }
	}
	none := shot(Edges{})
	if got := none(10, 95); channelDiff(got, color.RGBA{255, 255, 255, 255}) > 2 {
		t.Fatalf("an edge-less fade painted %v", got)
	}
	fitted := func() color.RGBA {
		start, end := Cut(0, 0, false)
		return shot(Edges{Top: start, Bottom: end})(10, 95)
	}()
	if channelDiff(fitted, color.RGBA{255, 255, 255, 255}) > 2 {
		t.Fatalf("content that fits got a fade at its foot: %v", fitted)
	}
	bottom := shot(Edges{Bottom: true})
	if got := bottom(10, 98); got.R < 200 || got.G > 40 {
		t.Fatalf("the foot did not fade into the tint: %v", got)
	}
	if got := bottom(10, 70); got.G < 200 {
		t.Fatalf("the fade reached past its reach: %v at y=70", got)
	}
	top := shot(Edges{Top: true})
	if got := top(10, 1); got.R < 200 || got.G > 40 {
		t.Fatalf("the head did not fade into the tint: %v", got)
	}
	left := shot(Edges{Left: true})
	if got := left(1, 50); got.R < 200 || got.G > 40 {
		t.Fatalf("the left edge did not fade into the tint: %v", got)
	}
	right := shot(Edges{Right: true})
	if got := right(198, 50); got.R < 200 || got.G > 40 {
		t.Fatalf("the right edge did not fade into the tint: %v", got)
	}
}

// TestShowLeavesTheScrollbarAlone is the invariant the surfaces fixed by hand:
// a vertical fade stops at KeepOut, so the overlay bar's band keeps its colour
// where it crosses the fade and above it.
func TestShowLeavesTheScrollbarAlone(t *testing.T) {
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(paper).Children(func() {
			// The bar the app paints: 6 DIP wide, 3 DIP inside the edge.
			ui.Box(c).Absolute().Right(3).Top(0).Width(6).Height(100).Background(bar)
			Show(c, ui.Rect{}, Fade{
				Edges: Edges{Top: true, Bottom: true}, Reach: 20, Tint: ink, KeepOut: 10,
			})
		})
	}, 200, 100)
	img := tester.Image()
	inBand := img.RGBAAt(193, 99)
	above := img.RGBAAt(193, 50)
	if channelDiff(inBand, above) > 2 {
		t.Fatalf("the bar fades under the fade: %v in the band, %v above it", inBand, above)
	}
	if channelDiff(inBand, color.RGBA{0, 0, 200, 255}) > 4 {
		t.Fatalf("the band is not the bar's own colour: %v", inBand)
	}
	// The fade still reaches the viewport, one DIP short of the band.
	if got := img.RGBAAt(188, 99); got.R < 180 || got.G > 60 {
		t.Fatalf("the fade stops short of the bar's band: %v at x=188", got)
	}
}
