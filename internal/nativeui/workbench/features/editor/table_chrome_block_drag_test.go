package editor

import (
	"testing"
)

// The table's add-row strip is an overlay under its last row, and it takes the
// release before the block drag's own drop zone does. A block let go just under
// a table has to move: while one is in the hand the page, not the chrome, takes
// the pointer.
func TestABlockDroppedJustBelowATableMoves(t *testing.T) {
	const src = "para text\n\n" + tableDoc
	h := newDropHarness(t, src, Options{FontSize: 16})
	table := documentTestTable(t, h.e)
	first := h.e.leafAt(0)
	if first == nil || first.lineStart != 0 {
		t.Fatal("the fixture lost its first paragraph")
	}
	box := hoverBlock(h, first.lineStart)
	// Eight DIP under the last row: inside the add-row control's band, which
	// used to take the pointer-up first.
	x := h.e.elemRect.X + table.x + 20
	y := h.e.elemRect.Y + table.y + table.h - h.e.scroll.Y + 8
	pressGrip(h, box, x, y)
	h.tt.Release(x, y)
	h.tt.Frame()
	h.tt.Frame()

	want := tableDoc + "\npara text\n"
	if got := h.source(); got != want {
		t.Fatalf("a block dropped under the table wrote %q, want %q", got, want)
	}
	if !h.e.Undo() || h.source() != src {
		t.Fatalf("the move was not one undo step: %q", h.source())
	}
	if h.e.Undo() {
		t.Fatal("the move took more than one undo step")
	}
}

// With no block in the hand the table's own controls are back: the add-row
// strip under the last row still inserts a row.
func TestTheAddRowControlWorksAgainAfterABlockDrag(t *testing.T) {
	const src = "para text\n\n" + tableDoc
	h := newDropHarness(t, src, Options{FontSize: 16})
	table := documentTestTable(t, h.e)
	x := h.e.elemRect.X + table.x + 20
	y := h.e.elemRect.Y + table.y + table.h - h.e.scroll.Y + 8

	// A block drag first, let go over the document, so the chrome was skipped
	// on that frame.
	first := h.e.leafAt(0)
	box := hoverBlock(h, first.lineStart)
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+40
	pressGrip(h, box, toX, toY)
	h.tt.Release(toX, toY)
	h.tt.Frame()
	h.tt.Frame()
	if h.e.blockDragLive() {
		t.Fatal("the block drag did not end")
	}

	before := h.source()
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	if h.source() == before {
		t.Fatal("the add-row control did not insert a row once the drag was over")
	}
}
