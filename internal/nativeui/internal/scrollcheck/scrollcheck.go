// Package scrollcheck gives feature tests one probe for the app's scroll-bar
// discipline: a bar exists only while the surface is actually scrolling, and
// it leaves no ghost behind when its window closes.
//
// It is test support, kept out of the feature packages because every surface
// should answer the same question the same way: rest, hover, one wheel move,
// then the indicator's decay.
package scrollcheck

import (
	"image"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// T is the part of *testing.T a probe uses, so this package stays usable
// without importing the testing package into a binary.
type T interface {
	Helper()
	Errorf(format string, args ...any)
}

// Probe runs the discipline against one surface.
//
// at is a point over the surface, strip the trailing gutter where only the
// bar can paint (so a difference between two frames at one offset is the
// bar, not the content), and moved reports whether the wheel moved the
// surface — the surface owns that state, so the caller passes the check.
func Probe(t T, tt *ui.Tester, at ui.Point, strip image.Rectangle, moved func() bool) {
	t.Helper()
	// A surface that reserves a bar lane measures its content after layout
	// and asks for one frame; run it before taking the resting picture.
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	rest := grab(tt)
	bounds := rest.Bounds()
	if strip.Empty() || strip.Intersect(bounds) != strip {
		t.Errorf("bar strip %v is outside the frame %v", strip, bounds)
		return
	}

	// Hover is not a scroll: crossing the surface must paint no bar.
	tt.Move(at.X, at.Y)
	tt.Frame()
	hover := grab(tt)
	if n := diff(rest, hover, strip); n != 0 {
		t.Errorf("the bar showed on hover: %d pixels changed in %v", n, strip)
	}

	tt.Scroll(at.X, at.Y, 0, 120)
	tt.Frame()
	during := grab(tt)
	if moved != nil && !moved() {
		t.Errorf("the wheel at %v did not move the surface", at)
	}

	// The bar's window closes with no further input. The content is at the
	// same offset in both frames, so the only difference is the bar itself.
	tt.Advance(scrollbar.VisibleFor + 120*time.Millisecond)
	tt.Frame()
	after := grab(tt)
	if n := diff(during, after, strip); n == 0 {
		t.Errorf("the bar did not show while the surface scrolled: %v unchanged", strip)
	}

	// One more window: a bar that kept repainting would change this frame.
	tt.Advance(time.Second)
	tt.Frame()
	later := grab(tt)
	if n := diff(after, later, strip); n != 0 {
		t.Errorf("the bar left a ghost after its window: %d pixels changed in %v", n, strip)
	}
}

// Quiet checks a surface that must never draw a bar, even while the wheel
// moves it: hover and a moved offset leave the trailing gutter untouched.
// moved is optional, as it is for Probe.
func Quiet(t T, tt *ui.Tester, at ui.Point, strip image.Rectangle, moved func() bool) {
	t.Helper()
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	rest := grab(tt)
	if strip.Empty() || strip.Intersect(rest.Bounds()) != strip {
		t.Errorf("bar strip %v is outside the frame %v", strip, rest.Bounds())
		return
	}
	tt.Move(at.X, at.Y)
	tt.Frame()
	if n := diff(rest, grab(tt), strip); n != 0 {
		t.Errorf("a surface that draws no bar painted one on hover: %d pixels in %v", n, strip)
	}
	tt.Scroll(at.X, at.Y, 0, 120)
	tt.Frame()
	during := grab(tt)
	if moved != nil && !moved() {
		t.Errorf("the wheel at %v did not move the surface", at)
	}
	tt.Advance(scrollbar.VisibleFor + 120*time.Millisecond)
	tt.Frame()
	if n := diff(during, grab(tt), strip); n != 0 {
		t.Errorf("a surface that draws no bar painted one while scrolling: %d pixels in %v", n, strip)
	}
}

// Diff reports how many pixels of a and b differ inside r, as a test can
// report why its bar was missing. It is exported for a surface that keeps a
// frame of its own.
func Diff(a, b *image.RGBA, r image.Rectangle) int {
	return diff(a, b, r)
}

// Grab copies the tester's current image, as a frame a test can compare
// against a later one without the toolkit reusing its buffer.
func Grab(tt *ui.Tester) *image.RGBA { return grab(tt) }

func grab(tt *ui.Tester) *image.RGBA {
	src := tt.Image()
	if src == nil {
		return &image.RGBA{}
	}
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return out
}

func diff(a, b *image.RGBA, r image.Rectangle) int {
	r = r.Intersect(a.Bounds()).Intersect(b.Bounds())
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if ca != cb {
				n++
			}
		}
	}
	return n
}
