package gradedblur_test

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/plugins/gradedblur"
)

// at returns the pixel at x, y of img.
func at(img *image.RGBA, x, y int) [4]uint8 {
	o := img.PixOffset(x, y)
	return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
}

// transition counts the pixels of a column between the white above and the
// black below a sharp edge: how far the blur spreads it.
func transition(img *image.RGBA, x, y0, y1 int) int {
	n := 0
	for y := y0; y < y1; y++ {
		if v := int(at(img, x, y)[0]); v > 20 && v < 235 {
			n++
		}
	}
	return n
}

// TestMaskGradientSetsTheSigma blurs a sharp edge by a mask that runs from
// opaque on the left to clear on the right: the edge spreads where the mask
// is opaque and stays sharp where it is clear (Angle 90, so the sigma changes
// across the columns and the edge is horizontal).
func TestMaskGradientSetsTheSigma(t *testing.T) {
	const w, h = 240, 80
	content := func(c *ui.Context) {
		ui.Column(c).Width(w).Height(h).Children(func() {
			ui.Box(c).Width(w).Height(h / 2).Background(ui.RGB(255, 255, 255))
			ui.Box(c).Width(w).Height(h / 2).Background(ui.RGB(0, 0, 0))
		})
	}
	tint := gradedblur.Tint{Angle: 90, Sigma: 8, Stops: []gradedblur.Stop{
		{Alpha: 1, At: 0}, {Alpha: 0, At: 1},
	}}
	img := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Width(w).Height(h).Effect(tint).Children(func() { content(c) })
	}, w, h).Image()
	// Columns away from the sides, where the blur reads transparency.
	left := transition(img, 20, 0, h)
	middle := transition(img, 120, 0, h)
	right := transition(img, 220, 0, h)
	t.Logf("edge spread at sigma opaque, half, clear: %d, %d, %d", left, middle, right)
	if left <= middle || middle <= right {
		t.Errorf("edge spread %d, %d, %d along the mask: want it to shrink from opaque to clear", left, middle, right)
	}
	if right > 4 {
		t.Errorf("the clear mask spread the edge over %d pixels, want it as it is", right)
	}
}

// TestAlphaStaysTheElements checks that a translucent element comes through a
// blur still translucent: the shader reads and writes premultiplied pixels, so
// it must not grow an opaque block. Over white a 50% red stays a red blend,
// over black it darkens; an opaque result would look the same on both.
func TestAlphaStaysTheElements(t *testing.T) {
	const half = 64
	tint := gradedblur.Tint{Sigma: 4}
	over := func(bg ui.Color) [4]uint8 {
		view := func(c *ui.Context) {
			ui.Box(c).Fill().Background(bg).Children(func() {
				ui.Row(c).Width(2 * half).Height(half).Children(func() {
					ui.Box(c).Width(half).Height(half).Background(ui.RGBA(255, 0, 0, 0.5)).Effect(tint)
					ui.Box(c).Width(half).Height(half).Background(ui.RGBA(255, 0, 0, 0.5))
				})
			})
		}
		img := ui.NewTester(view, 2*half, half).Image()
		blurred := at(img, half/2, half/2)
		plain := at(img, half+half/2, half/2)
		if blurred != plain {
			t.Errorf("blurred translucent red %v over %v, want the element's own %v", blurred, bg, plain)
		}
		return blurred
	}
	white, black := over(ui.RGB(255, 255, 255)), over(ui.RGB(0, 0, 0))
	t.Logf("over white %v, over black %v", white, black)
	if white == black {
		t.Errorf("the blur reads the same over white and black: it lost the element's alpha (%v)", white)
	}
	if white[0] < 250 || white[1] < 120 || white[1] > 136 {
		t.Errorf("over white %v, want the red at half alpha blended into white", white)
	}
	if black[0] < 120 || black[0] > 136 || black[1] > 4 || black[2] > 4 {
		t.Errorf("over black %v, want the red at half alpha blended into black", black)
	}
}

// TestClearMaskLeavesTheLayerAsItIs draws the same content twice, once under
// a mask whose sigma is zero below its first stop: every pixel there must be
// the element's own, not a blurred approximation of it.
func TestClearMaskLeavesTheLayerAsItIs(t *testing.T) {
	const w, h = 80, 60
	tint := gradedblur.Tint{Angle: 180, Sigma: 6, Stops: []gradedblur.Stop{
		{Alpha: 1, At: 0}, {Alpha: 0, At: 0.5},
	}}
	content := func(c *ui.Context) {
		ui.Box(c).Width(w).Height(h).Background(ui.RGB(20, 120, 200)).Children(func() {
			ui.Box(c).Width(30).Height(h).Background(ui.RGB(250, 250, 250))
		})
	}
	view := func(c *ui.Context) {
		ui.Row(c).Width(2 * w).Height(h).Children(func() {
			ui.Box(c).Width(w).Height(h).Effect(tint).Children(func() { content(c) })
			ui.Box(c).Width(w).Height(h).Children(func() { content(c) })
		})
	}
	img := ui.NewTester(view, 2*w, h).Image()
	// The row below the mask's first stop is clear: sigma is zero there.
	for y := h/2 + 2; y < h; y++ {
		for x := 20; x < 40; x++ {
			got := at(img, x, y)
			want := at(img, w+x, y)
			if got != want {
				t.Fatalf("(%d, %d) = %v under the clear mask, want the element's own %v", x, y, got, want)
			}
		}
	}
}
