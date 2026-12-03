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
