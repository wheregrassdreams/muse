package editor

import (
	"testing"
	"time"
)

// TestEnterGlidesTheTextBelow: a line inserted anywhere makes room, and the
// blocks under it start where they were.
func TestEnterGlidesTheTextBelow(t *testing.T) {
	h := newHarness(t, "one\n\ntwo\n\nthree")
	h.caretAt(len("one"))
	h.e.enter(false)
	h.frame()
	if h.e.insertGlide.down <= 0 {
		t.Fatalf("no glide recorded: %+v", h.e.insertGlide)
	}
	if h.e.insertGlide.fromY <= 0 {
		t.Fatalf("glide anchored at the top: %+v", h.e.insertGlide)
	}
	if !h.e.gliding(time.Now()) {
		t.Fatal("the glide is not running")
	}
	// The block under the insertion is painted above where it belongs.
	var offset float32
	for _, l := range h.e.visibleLeaves {
		if o := h.e.glideOffset(l, time.Now()); o != 0 {
			offset = o
			break
		}
	}
	if offset >= 0 {
		t.Fatalf("no block glides below the insertion: %+v", h.e.insertGlide)
	}
}

// TestDeletingALineGlidesTheTextBelow: closing a line takes the room back, and
// the blocks under it start below where they belong.
func TestDeletingALineGlidesTheTextBelow(t *testing.T) {
	h := newHarness(t, "one\n\ntwo\n\nthree")
	h.caretAt(len("one\n\n"))
	h.e.backspace(false)
	h.frame()
	if h.e.insertGlide.down >= 0 {
		t.Fatalf("deletion recorded as room made: %+v", h.e.insertGlide)
	}
	var offset float32
	for _, l := range h.e.visibleLeaves {
		if o := h.e.glideOffset(l, time.Now()); o != 0 {
			offset = o
			break
		}
	}
	if offset <= 0 {
		t.Fatalf("no block glides up after the deletion: %+v", h.e.insertGlide)
	}
}

// TestALinewiseDeleteGlide: a whole line taken away by an operator — the vim
// way — leaves the caret between blocks, and the glide must still find the
// block that took the room back.
func TestALinewiseDeleteGlide(t *testing.T) {
	h := newHarness(t, "one\n\ntwo\n\nthree")
	h.caretAt(len("one\n\n"))
	h.e.replace(len("one\n\n"), len("one\n\ntwo\n"), "")
	h.frame()
	if h.e.insertGlide.down >= 0 {
		t.Fatalf("linewise delete recorded no room lost: %+v", h.e.insertGlide)
	}
	if h.e.anchorLeafForGlide() == nil {
		t.Fatal("no anchor block for the glide")
	}
}

// TestVimLinewiseDeleteGlides: the operator the keyboard actually runs must
// start the glide, not only the primitive it happens to call.
func TestVimLinewiseDeleteGlides(t *testing.T) {
	h := newHarness(t, "one\n\ntwo\n\nthree")
	h.caretAt(len("one\n\n"))
	if !h.e.applyVimLinewiseOperator("d") {
		t.Skip("the harness has no linewise operator to run")
	}
	h.frame()
	if h.e.insertGlide.down >= 0 {
		t.Fatalf("vim linewise delete recorded no room lost: %+v", h.e.insertGlide)
	}
	var offset float32
	for _, l := range h.e.visibleLeaves {
		if o := h.e.glideOffset(l, time.Now()); o != 0 {
			offset = o
			break
		}
	}
	if offset <= 0 {
		t.Fatalf("no block glides up after the vim delete: %+v", h.e.insertGlide)
	}
}
