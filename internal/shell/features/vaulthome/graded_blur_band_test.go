package vaulthome

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The pre-1.0 graded blur painted a band whose sigma ramped to zero at the
// band's edge; 1.0 has no band-limited variant. The home now asks for
// Element.Blur + Element.Mask, which keeps the dissolved top edge but blurs
// the whole body at one sigma (see Render). These tests pin what survives:
// the edge paints only while the page is scrolled, and it visibly changes
// the page then.

// homeFrame renders the collection home at a size and a scroll position,
// with the scroll edge on or off. It renders from a page of its own, settled
// first, so both paints start from the same layout and the same scroll.
func homeFrame(t *testing.T, w, h int, scrollY float32, edge bool) *image.RGBA {
	t.Helper()
	p := newEdgePage(w, h, edge)
	p.settle()
	if scrollY > 0 {
		p.scroll.ScrollTo(0, min(scrollY, p.scroll.MaxY()))
		p.settle()
	}
	return p.tester.Image()
}

// newEdgePage is newPerfPage with the scroll edge's state chosen before the
// tester binds the view.
func newEdgePage(w, h int, edge bool) *perfPage {
	p := &perfPage{width: w, height: h, scroll: ui.NewScrollState()}
	p.model = ViewModel{
		Title: "All notes", CountLabel: fmt.Sprintf("%d notes", perfCardCount),
		Mode: Grid, Cards: perfCards(perfCardCount),
		Scroll: p.scroll, Grid: &p.grid, ScrollEdge: edge,
	}
	p.tester = ui.NewTester(func() { Render(p.model, nil) }, float32(w), float32(h))
	return p
}

// homePixelDiff returns the largest channel difference between a and b,
// how many pixels differ at all, and how many differ by more than 1/255.
func homePixelDiff(a, b *image.RGBA) (maxDiff, differing, coarse int) {
	ra, rb := a.Rect, b.Rect
	if ra != rb {
		return 255, ra.Dx() * ra.Dy(), ra.Dx() * ra.Dy()
	}
	for y := ra.Min.Y; y < ra.Max.Y; y++ {
		for x := ra.Min.X; x < ra.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			d := 0
			for _, c := range [][2]uint8{{p.R, q.R}, {p.G, q.G}, {p.B, q.B}, {p.A, q.A}} {
				d = max(d, int(abs32(float32(c[0])-float32(c[1]))))
			}
			if d > 0 {
				differing++
			}
			if d > 1 {
				coarse++
			}
			maxDiff = max(maxDiff, d)
		}
	}
	return maxDiff, differing, coarse
}

// TestScrollEdgeIsIgnoredAtRest: the first row never fades for nothing, so a
// page at its top paints the same with the edge on and off.
func TestScrollEdgeIsIgnoredAtRest(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"900x680", perfSmallW, perfSmallH}, {"1600x1000", perfLargeW, perfLargeH}} {
		t.Run(size.name, func(t *testing.T) {
			on := homeFrame(t, size.w, size.h, 0, true)
			off := homeFrame(t, size.w, size.h, 0, false)
			maxDiff, differing, coarse := homePixelDiff(on, off)
			if maxDiff != 0 || differing != 0 {
				t.Fatalf("the resting edge changed %d pixels (max %d/255, %d over 1/255)",
					differing, maxDiff, coarse)
			}
		})
	}
}

// TestScrollEdgeBlursAndFadesTheHome: once the page is scrolled, the edge
// blurs the top of the body and masks it away, so the same scroll paints
// differently with the edge on and off.
func TestScrollEdgeBlursAndFadesTheHome(t *testing.T) {
	const w, h = perfSmallW, perfSmallH
	for _, scrollY := range []float32{1, 60, 200} {
		t.Run(fmt.Sprintf("scroll-%g", scrollY), func(t *testing.T) {
			on := homeFrame(t, w, h, scrollY, true)
			off := homeFrame(t, w, h, scrollY, false)
			maxDiff, differing, _ := homePixelDiff(on, off)
			t.Logf("edge on/off at scroll %g: %d of %d pixels differ (%.3f%%), max %d/255",
				scrollY, differing, w*h, 100*float64(differing)/float64(w*h), maxDiff)
			if maxDiff == 0 || differing == 0 {
				t.Fatalf("the scrolled edge painted the page unchanged at scroll %g", scrollY)
			}
		})
	}
}
