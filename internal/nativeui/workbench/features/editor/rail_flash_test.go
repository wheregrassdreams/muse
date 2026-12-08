package editor

import (
	"image"
	"testing"
	"time"
)

// TestTheJumpFlashHoldsThenFadesToNothing: the landing wash arrives at a quiet
// twelve percent of the accent, holds, and decays monotonically to zero.
func TestTheJumpFlashHoldsThenFadesToNothing(t *testing.T) {
	start := railFlashAlpha(0)
	if start <= 0 || start > 0.14 {
		t.Fatalf("the flash starts at %.3f, want a quiet positive ink", start)
	}
	prev := start
	for d := time.Duration(0); d <= 1500*time.Millisecond; d += 10 * time.Millisecond {
		alpha := railFlashAlpha(d)
		if alpha > prev+1e-6 {
			t.Fatalf("the flash rose at %v: %.4f after %.4f", d, alpha, prev)
		}
		prev = alpha
	}
	if got := railFlashAlpha(railFlashHold); got != start {
		t.Fatalf("held ink = %.3f at the end of the hold, want %.3f", got, start)
	}
	if got := railFlashAlpha(railFlashHold + 10*time.Millisecond); got >= start {
		t.Fatalf("the fade did not start after the hold: %.3f", got)
	}
	if got := railFlashAlpha(railFlashHold + railFlashFade); got != 0 {
		t.Fatalf("the flash is %.3f at the end of its fade, want 0", got)
	}
	if got := railFlashAlpha(2 * time.Second); got != 0 {
		t.Fatalf("the flash is %.3f long after its fade, want 0", got)
	}
}

// copyFrame keeps a frame's pixels: the tester reuses its surface.
func copyFrame(img *image.RGBA) *image.RGBA {
	if img == nil {
		return nil
	}
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

// diffRows lists the rows whose pixels differ between two frames.
func diffRows(a, b *image.RGBA) []int {
	var rows []int
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			i := a.PixOffset(x, y)
			if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
				rows = append(rows, y)
				break
			}
		}
	}
	return rows
}

// headingBand is a heading's line box in window rows, as the frame draws it.
func headingBand(e *Editor, off int) (top, bottom int) {
	l := e.leafAt(off)
	if l == nil {
		return 0, 0
	}
	y := l.y - e.scroll.Y + e.elemRect.Y
	return int(y) - 2, int(y+l.h) + 2
}

// TestTheJumpFlashMovesToTheLatestHeading: the wash is one mark — a second
// jump moves it, and the heading it left is clean again.
func TestTheJumpFlashMovesToTheLatestHeading(t *testing.T) {
	h := newHarness(t, compactRailDoc(4))
	h.frame()
	base := copyFrame(h.tt.Image())
	leaves := h.e.railLeaves
	if len(leaves) < 3 {
		t.Fatalf("need three headings, got %d", len(leaves))
	}
	now := h.tt.Now()
	h.e.railFlash = railFlash{offset: leaves[1].start, at: now}
	h.frame()
	first := diffRows(base, h.tt.Image())
	if len(first) == 0 {
		t.Fatal("the first jump left no wash")
	}
	top, bottom := headingBand(h.e, leaves[1].start)
	for _, y := range first {
		if y < top || y > bottom {
			t.Fatalf("row %d is outside the first heading's band %d..%d", y, top, bottom)
		}
	}
	h.e.railFlash = railFlash{offset: leaves[2].start, at: now}
	h.frame()
	second := diffRows(base, h.tt.Image())
	if len(second) == 0 {
		t.Fatal("the second jump left no wash")
	}
	top2, bottom2 := headingBand(h.e, leaves[2].start)
	for _, y := range second {
		if y < top2 || y > bottom2 {
			t.Fatalf("row %d is outside the second heading's band %d..%d", y, top2, bottom2)
		}
	}
	for _, y := range second {
		if y >= top && y <= bottom {
			t.Fatalf("row %d still carries the first heading's wash: two washes", y)
		}
	}
}

// TestTheJumpFlashFadesOnThePage: the same wash is weaker after the hold and
// gone by the end of the fade.
func TestTheJumpFlashFadesOnThePage(t *testing.T) {
	h := newHarness(t, compactRailDoc(3))
	h.frame()
	base := copyFrame(h.tt.Image())
	leaf := h.e.railLeaves[1]
	h.e.railFlash = railFlash{offset: leaf.start, at: h.tt.Now()}
	h.frame()
	full := copyFrame(h.tt.Image())
	h.tt.Advance(railFlashHold + railFlashFade/2)
	h.frame()
	half := copyFrame(h.tt.Image())
	h.tt.Advance(railFlashFade)
	h.frame()
	gone := copyFrame(h.tt.Image())
	if d := diffRows(full, half); len(d) == 0 {
		t.Fatal("the wash did not change between arrival and half-fade")
	}
	if d := diffRows(base, gone); len(d) != 0 {
		t.Fatalf("the wash is still on the page %d rows after its fade", len(d))
	}
	if d := diffRows(base, half); len(d) == 0 {
		t.Fatal("the half-faded wash vanished early")
	}
}
