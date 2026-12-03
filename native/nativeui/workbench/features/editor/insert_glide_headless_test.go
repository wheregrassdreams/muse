package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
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

// TestDeletingAtTheBottomScrollsOneWay: the jitter the reader sees at the end
// of the document is the viewport's, not the glide's, so it must move in one
// direction and never come back.
func TestDeletingAtTheBottomScrollsOneWay(t *testing.T) {
	h := newHarness(t, tallNote(40))
	h.e.scroll.Y = max(h.e.docH-h.e.viewH, 0)
	h.frame()
	last := h.e.visibleLeaves[len(h.e.visibleLeaves)-1]
	h.e.setSessionSelection(last.start, last.start)
	h.frame()
	before := h.e.scroll.Y
	h.e.backspace(false)
	line := h.e.lk.size * h.e.lk.lh
	seen := []float32{before}
	for i := 0; i < 12; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
		seen = append(seen, h.e.scroll.Y)
	}
	dir := float32(0)
	for i := 1; i < len(seen); i++ {
		d := seen[i] - seen[i-1]
		if abs(d) < 0.5 {
			continue
		}
		if dir == 0 {
			dir = d
			continue
		}
		if d*dir < 0 {
			t.Fatalf("the viewport reversed while closing a line: %v", seen)
		}
	}
	if total := abs(seen[len(seen)-1] - before); total > 2*line {
		t.Fatalf("closing one line moved the viewport %.1f DIP, more than two lines: %v", total, seen)
	}
}

// TestBackspaceInAListDoesNotDip: the reported case is a list, not a plain
// paragraph: closing the blank line after an item must pull the items under it
// up without any of them dipping first.
func TestBackspaceInAListDoesNotDip(t *testing.T) {
	src := "1. 第一项内容比较长，会换行成两行来模拟真实的样子，后面还有更多文字\n" +
		"2. 第二项\n" +
		"3. 第三项\n" +
		"4. 第四项\n" +
		"5. 第五项\n" +
		"6. 第六项内容\n" +
		"\n"
	h := newHarness(t, src)
	h.frame()
	// The caret goes to the blank line after item 6 — the place the screenshot
	// shows — and backspace closes it.
	blank := strings.LastIndex(src, "\n\n") + 1
	h.e.setSessionSelection(blank, blank)
	h.frame()
	watch := h.e.visibleLeaves[len(h.e.visibleLeaves)-1]
	before := paintedY(h.e, watch)
	h.e.backspace(false)
	worst := before
	for i := 0; i < 12; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
		if vis := h.e.visibleLeaves; len(vis) > 0 {
			if y := paintedY(h.e, vis[len(vis)-1]); y > worst {
				worst = y
			}
		}
	}
	if dip := worst - before; dip > 1 {
		t.Fatalf("a list item dipped %.1f DIP while the blank line closed (%.1f -> %.1f)", dip, before, worst)
	}
}

// TestBackspaceKeyInAListDoesNotDip drives the key event, not the editing
// primitive: the input path also reveals the caret, and that is the part the
// tests that called backspace directly never exercised.
func TestBackspaceKeyInAListDoesNotDip(t *testing.T) {
	src := "1. 第一项内容比较长，会换行成两行来模拟真实的样子，后面还有更多文字\n" +
		"2. 第二项\n" +
		"3. 第三项\n" +
		"4. 第四项\n" +
		"5. 第五项\n" +
		"6. 第六项内容\n" +
		"\n"
	h := newHarness(t, src)
	h.frame()
	blank := strings.LastIndex(src, "\n\n") + 1
	h.e.setSessionSelection(blank, blank)
	h.frame()
	before := paintedY(h.e, h.e.visibleLeaves[len(h.e.visibleLeaves)-1])
	h.key(0, ui.KeyBackspace)
	worst := before
	for i := 0; i < 12; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
		if vis := h.e.visibleLeaves; len(vis) > 0 {
			if y := paintedY(h.e, vis[len(vis)-1]); y > worst {
				worst = y
			}
		}
	}
	if dip := worst - before; dip > 1 {
		t.Fatalf("a list item dipped %.1f DIP under a real key press (%.1f -> %.1f)", dip, before, worst)
	}
}
