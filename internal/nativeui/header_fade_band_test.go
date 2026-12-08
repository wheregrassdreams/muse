package nativeui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
)

// TestHeaderFadeBandProfile pins the band's shape: crisp content at the top
// is measurably blurred, the blur has decayed to the plain page by
// Header+Reach, and nothing below the band is touched. The reach is Craft's,
// so a change that makes the band deeper again fails here.
func TestHeaderFadeBandProfile(t *testing.T) {
	a := New()
	a.setHeaderFade(true)
	paper, ink, photo := ui.RGB(251, 251, 251), ui.RGB(32, 32, 32), ui.RGB(128, 128, 128)
	frame := func(scrollY float32) *ui.Tester {
		probe := ui.NewTester(func(c *ui.Context) {
			var page ui.Element
			page = ui.Column(c).Fill().Background(paper)
			a.editorEdge(c, ui.Rect{W: 200, H: 400}, scrollY)
			page.Children(func() {
				// Text on the far side of the photo, so it cannot bleed into
				// the photo's edge: the band has to carry both.
				ui.Column(c).Absolute().Left(150).Top(0).Width(30).Bottom(0).Children(func() {
					for y := 0; y < 400; y += 4 {
						ui.Box(c).Height(2).FillWidth().Background(ink)
						ui.Box(c).Height(2).FillWidth().Background(paper)
					}
				})
				ui.Box(c).Absolute().Left(120).Top(0).Right(0).Bottom(0).Background(photo)
			})
		}, 200, 400)
		probe.Frame()
		return probe
	}
	plain, blurred := frame(0).Image(), frame(300).Image()

	// edgeWidth is the 10-90% width of the paper to photo step on row y: the
	// band must soften the step into a ramp, neither leave it a hard line nor
	// spread it wider than the ruler it was matched to.
	edgeWidth := func(img *image.RGBA, y int) int {
		level := func(x0, x1 int) float64 {
			best, worst := -1.0, 1e9
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				v := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
				best, worst = max(best, v), min(worst, v)
			}
			return (best + worst) / 2
		}
		hi, lo := level(70, 90), level(138, 146)
		last, first := -1, -1
		for x := 60; x < 146; x++ {
			c := img.RGBAAt(x, y)
			v := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
			if v >= hi-0.1*(hi-lo) {
				last = x
			}
			if first < 0 && v <= hi-0.9*(hi-lo) {
				first = x
			}
		}
		return first - last
	}

	maxDiff := func(y int) int {
		worst := 0
		for x := 0; x < 188; x++ {
			p, q := plain.RGBAAt(x, y), blurred.RGBAAt(x, y)
			for _, d := range []int{
				int(absf(float32(p.R) - float32(q.R))),
				int(absf(float32(p.G) - float32(q.G))),
				int(absf(float32(p.B) - float32(q.B))),
			} {
				if d > worst {
					worst = d
				}
			}
		}
		return worst
	}

	band := int(editorHeaderH + overflowfade.FadeReach)
	if got := maxDiff(4); got < 30 {
		t.Fatalf("the band is not measurable at the top: max difference %d", got)
	}
	if got := edgeWidth(blurred, 4); got < 6 || got > 20 {
		t.Fatalf("the band's edge is %d DIP across; want a soft step, not a hard line and not wider than Craft's", got)
	}
	if deep, shallow := maxDiff(band/2), maxDiff(band*4/5); deep <= 1 || shallow <= 1 || deep <= shallow {
		t.Fatalf("the band does not decay across its reach: %d at %d, %d at %d", deep, band/2, shallow, band*4/5)
	}
	if got := maxDiff(band); got > 1 {
		t.Fatalf("the band still shows at its own reach y=%d: max difference %d", band, got)
	}
	for y := band + 1; y < band+80; y++ {
		for x := 0; x < 200; x++ {
			if p, q := plain.RGBAAt(x, y), blurred.RGBAAt(x, y); p != q {
				t.Fatalf("the band reaches below its reach at (%d, %d): %v against %v", x, y, q, p)
			}
		}
	}
}
