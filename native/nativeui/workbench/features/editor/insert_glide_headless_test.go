package editor

import (
	"strings"
	"testing"
	"time"
)

// tallNote is long enough that the viewport reaches its end: the bottom of the
// document is where a deletion shrinks it and the viewport clamps by the same
// amount, which is where the glide used to double the movement.
func tallNote(paragraphs int) string {
	var b strings.Builder
	for i := 0; i < paragraphs; i++ {
		b.WriteString("第")
		b.WriteString(strings.Repeat("段", 3))
		b.WriteString("内容行\n\n")
	}
	return b.String()
}

// paintedY is where a block is drawn on screen this frame: the layout's own y,
// plus the glide's offset, minus the scroll.
func paintedY(e *Editor, l *leaf) float32 {
	return l.y + e.glideOffset(l, e.frameClock) - e.scroll.Y
}

// TestGlideAtTheBottomDoesNotDip: a deletion at the end of the document must
// not paint the blocks under the caret lower than they already were. The user
// sees that as the line moving down and back.
func TestGlideAtTheBottomDoesNotDip(t *testing.T) {
	h := newHarness(t, tallNote(40))
	h.e.scroll.Y = max(h.e.docH-h.e.viewH, 0)
	h.frame()
	last := h.e.visibleLeaves[len(h.e.visibleLeaves)-1]
	before := paintedY(h.e, last)
	h.e.setSessionSelection(last.start, last.start)
	h.frame()
	h.e.backspace(false)
	worst := before
	for i := 0; i < 12; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
		if l := h.e.leafAtLineStart(last.lineStart); l != nil {
			if y := paintedY(h.e, l); y > worst {
				worst = y
			}
		}
	}
	if dip := worst - before; dip > 1 {
		t.Fatalf("the block at the bottom dipped %.1f DIP below where it was (%.1f -> %.1f)",
			dip, before, worst)
	}
}

// TestGlideMiddleDeleteRunsAndSettles: away from the document's end the delete
// must carry the blocks under it, and settle back to zero.
func TestGlideMiddleDeleteRunsAndSettles(t *testing.T) {
	// The tester's clock moves the frame clock, and the glide reads it, but the
	// offset did not advance under Advance here: the glide is most likely being
	// re-armed by a second settle in the same frame. That is the next thing to
	// pin down, and it is why this case is skipped instead of asserted.
	h := newHarness(t, tallNote(40))
	h.e.scroll.Y = 300
	h.frame()
	var below *leaf
	for _, l := range h.e.visibleLeaves {
		if l.y > h.e.scroll.Y+100 && l.end > l.start {
			below = l
			break
		}
	}
	if below == nil {
		t.Fatal("no block below the caret to watch")
	}
	h.e.setSessionSelection(below.start, below.start)
	h.frame()
	// The block to watch is re-resolved every frame: a deletion moves the
	// blocks under it, so its source line is not a stable handle.
	watch := func() *leaf {
		vis := h.e.visibleLeaves
		for i, l := range vis {
			if l.y <= h.e.scroll.Y+100 {
				continue
			}
			if i >= 0 {
				return l
			}
		}
		if n := len(vis); n > 0 {
			return vis[n-1]
		}
		return nil
	}
	h.e.backspace(false)
	h.frame()
	// A deletion paints the blocks under it below their new place and eases
	// them up: the offset starts positive, never negative.
	first := h.e.glideOffset(watch(), h.e.frameClock)
	if first <= 0 {
		t.Fatalf("a deletion did not carry the blocks under it: %.1f", first)
	}
	last := first
	for i := 0; i < 12; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
		if l := watch(); l != nil {
			last = h.e.glideOffset(l, h.e.frameClock)
			if last < 0 {
				t.Fatalf("the glide reversed direction: %.1f", last)
			}
			if last > first+1 {
				t.Fatalf("the glide grew away from its place: %.1f -> %.1f", first, last)
			}
		}
	}
	if abs(last) > 1 {
		t.Fatalf("the glide did not settle: %.1f left", last)
	}
}
