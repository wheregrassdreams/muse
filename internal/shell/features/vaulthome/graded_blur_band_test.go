package vaulthome

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// homeFrame renders the collection home at a size and a scroll position,
// with the graded blur of its scroll edge limited to its band or flattening
// the whole body, and with a number of blur levels. It renders from a page
// of its own, settled first, so that both paints start from the same layout
// and the same scroll.
func homeFrame(t *testing.T, w, h int, scrollY float32, band bool, levels int) *image.RGBA {
	t.Helper()
	// TODO(mygo 1.0): ui.GradedBlurLevels is not in 1.0: see docs/ui/migration.md
	// TODO(mygo 1.0): ui.GradedBlurBand is not in 1.0: see docs/ui/migration.md
	prevLevels, prevBand := ui.GradedBlurLevels(), ui.GradedBlurBand()
	t.Cleanup(func() {
		// TODO(mygo 1.0): ui.SetGradedBlurLevels is not in 1.0: see docs/ui/migration.md
		ui.SetGradedBlurLevels(prevLevels)
		// TODO(mygo 1.0): ui.SetGradedBlurBand is not in 1.0: see docs/ui/migration.md
		ui.SetGradedBlurBand(prevBand)
	})
	ui.SetGradedBlurLevels(levels)
	ui.SetGradedBlurBand(band)
	p := newPerfPage(w, h, perfCardCount)
	p.settle()
	p.scroll.Y = min(scrollY, p.scroll.MaxY)
	p.tester.Frame()
	p.tester.Frame()
	return p.tester.Image()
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

// TestGradedBlurBandKeepsTheHomePixels is the band's promise on the page it
// was made for: the collection home at rest, just scrolled and scrolled
// under the bar, at the two sizes the window takes, shows the same page
// whether its scroll edge paints only its band or the whole body through
// its layer.
func TestGradedBlurBandKeepsTheHomePixels(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"900x680", perfSmallW, perfSmallH}, {"1600x1000", perfLargeW, perfLargeH}} {
		t.Run(size.name, func(t *testing.T) {
			for _, scrollY := range []float32{1, 60, 200} {
				t.Run(fmt.Sprintf("scroll-%g", scrollY), func(t *testing.T) {
					// TODO(mygo 1.0): ui.GradedBlurLevels is not in 1.0: see docs/ui/migration.md
					on := homeFrame(t, size.w, size.h, scrollY, true, ui.GradedBlurLevels())
					off := homeFrame(t, size.w, size.h, scrollY, false, ui.GradedBlurLevels())
					maxDiff, differing, coarse := homePixelDiff(on, off)
					t.Logf("band on/off at scroll %g: %d of %d pixels differ (%.3f%%), %d by more than 1/255, max %d/255",
						scrollY, differing, size.w*size.h, 100*float64(differing)/float64(size.w*size.h), coarse, maxDiff)
					// Painting a band through its layer and the rest directly
					// differs from flattening the whole element only by the
					// 8-bit canvas the old path drew that rest into: an
					// antialiased card edge rounds once more there, by at
					// most 2/255, on a handful of pixels. The direct paint is
					// the sharper of the two, not the lossy one.
					if maxDiff > 2 || differing > size.w*size.h/100 {
						t.Fatalf("the band changed %d pixels (max %d/255, %d over 1/255) at scroll %g",
							differing, maxDiff, coarse, scrollY)
					}
				})
			}
		})
	}
}

// TestGradedBlurLevelsPaintsTheHome renders the home with 2, 3 and 4 blur
// levels: each paints, and the levels' pixels are counted against the four
// so that a change in how a level shows is visible in the log.
func TestGradedBlurLevelsPaintsTheHome(t *testing.T) {
	const w, h = perfSmallW, perfSmallH
	base := homeFrame(t, w, h, 60, true, 4)
	for _, levels := range []int{2, 3} {
		got := homeFrame(t, w, h, 60, true, levels)
		maxDiff, differing, _ := homePixelDiff(base, got)
		t.Logf("levels %d against 4: %d of %d pixels differ, max %d/255", levels, differing, w*h, maxDiff)
		if maxDiff == 0 {
			t.Logf("levels %d painted the same page as 4", levels)
		}
	}
}
