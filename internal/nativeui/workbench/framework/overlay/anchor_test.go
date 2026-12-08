package overlay

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestAnchorResolvesThroughTheResolverEveryTime: the anchor asks the document
// again on each call, so a page that scrolled between two calls gets the new
// rect and an anchor with no place on screen reports so.
func TestAnchorResolvesThroughTheResolverEveryTime(t *testing.T) {
	anchor := Anchor{Note: "note.md", From: 10, To: 24}
	var y float32
	calls := 0
	resolve := func(got Anchor) (ui.Rect, bool) {
		calls++
		if got != anchor {
			t.Fatalf("resolver got %+v, want %+v", got, anchor)
		}
		if y < 0 {
			return ui.Rect{}, false
		}
		return ui.Rect{X: 40, Y: y, W: 80, H: 18}, true
	}

	y = 120
	first, ok := anchor.Rect(resolve)
	if !ok || first.Y != 120 {
		t.Fatalf("first resolution = %+v, %v", first, ok)
	}
	y = 20
	second, ok := anchor.Rect(resolve)
	if !ok || second.Y != 20 {
		t.Fatalf("second resolution = %+v, %v; the anchor kept the first frame's rect", second, ok)
	}
	if calls != 2 {
		t.Fatalf("resolver called %d times, want once per frame", calls)
	}

	y = -1
	if _, ok := anchor.Rect(resolve); ok {
		t.Fatal("an anchor scrolled out of view still resolved")
	}
}

// TestAnchorRejectsAPlaceNotInADocument: no note, no offsets, or a reversed
// range is not a place, and an overlay holding one draws nothing rather than
// guessing at the screen.
func TestAnchorRejectsAPlaceNotInADocument(t *testing.T) {
	resolve := func(Anchor) (ui.Rect, bool) { return ui.Rect{W: 1, H: 1}, true }
	for _, anchor := range []Anchor{
		{},
		{From: 4, To: 8},
		{Note: "note.md", From: -1, To: 4},
		{Note: "note.md", From: 8, To: 4},
	} {
		if anchor.Valid() {
			t.Fatalf("anchor %+v is valid", anchor)
		}
		if _, ok := anchor.Rect(resolve); ok {
			t.Fatalf("invalid anchor %+v resolved", anchor)
		}
	}
	if _, ok := (Anchor{Note: "note.md", From: 4, To: 8}).Rect(nil); ok {
		t.Fatal("an anchor resolved without a document to resolve it in")
	}
	if !(Anchor{Note: "note.md", From: 4, To: 4}).Valid() {
		t.Fatal("a caret anchor is a place in the document")
	}
}
