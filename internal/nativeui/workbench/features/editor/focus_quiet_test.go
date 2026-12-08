package editor

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
)

// quietFocusDoc puts a table and a picture well down a long document, so a
// press on either can only leave the view alone if the focus it gives back
// does not also reveal the editor (mygo #1629, #1660).
func quietFocusDoc(t *testing.T) (*dropHarness, int, int) {
	t.Helper()
	dir, name := writePicture(t, 160, 80, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	var b strings.Builder
	for i := 0; i < 24; i++ {
		fmt.Fprintf(&b, "第 %d 段，用来把表格推到下面去。\n\n", i)
	}
	tableAt := b.Len()
	b.WriteString("| 甲 | 乙 |\n| --- | --- |\n| a | b |\n| c | d |\n\n")
	for i := 0; i < 6; i++ {
		fmt.Fprintf(&b, "表后 %d 段，给控件下面留出余地。\n\n", i)
	}
	imageAt := b.Len()
	b.WriteString("![图](" + name + ")\n\n")
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "尾段 %d，给控件下面留出余地。\n\n", i)
	}
	h := newDropHarness(t, b.String(), Options{FontSize: 16, BaseDir: dir})
	quietCaret(h, 0)
	h.tt.Frame()
	return h, tableAt, imageAt
}

// quietCaret puts the caret at off, as a click would, and lets the view reveal
// it before a test scrolls somewhere else.
func quietCaret(h *dropHarness, off int) {
	h.e.dropPhantom()
	h.e.setSessionSelection(off, off)
	h.e.wantReveal = true
	h.tt.Frame()
}

// quietScroll puts the document at y and lets two frames settle it: the first
// reads the new offset, the second the one the layout made from it.
func quietScroll(h *dropHarness, y float32) float32 {
	h.e.scroll.Y = y
	h.tt.Frame()
	h.tt.Frame()
	return h.e.scroll.Y
}

// quietLeaf is the leaf starting at off, laid out by the last frame.
func quietLeaf(t *testing.T, h *dropHarness, off int) *leaf {
	t.Helper()
	l := h.e.leafAt(off)
	if l == nil {
		t.Fatalf("no leaf at %d", off)
	}
	return l
}

// TestAPressOnTheAddRowControlKeepsTheView: the plus under a table's last row
// gives the keyboard back without scrolling the page to the editor's top.
func TestAPressOnTheAddRowControlKeepsTheView(t *testing.T) {
	h, tableAt, _ := quietFocusDoc(t)
	tab := quietLeaf(t, h, tableAt)
	if tab.kind != kTable {
		t.Fatalf("the fixture's table is a %v leaf", tab.kind)
	}
	quietCaret(h, tableAt)
	h.tt.Frame()
	before := quietScroll(h, tab.y+5)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	x := h.e.elemRect.X + tab.x + 20
	y := h.e.elemRect.Y + tab.y + tab.h + 8
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	h.tt.Frame()
	if h.e.scroll.Y != before {
		t.Fatalf("the add-row control scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y)
	}
	if got := h.e.Caret(); got < tab.lineStart || got > blockEnd(h.e.Source(), tab) {
		t.Fatalf("the add-row control left the caret at %d, outside the table at %d", got, tab.lineStart)
	}
	if !strings.Contains(h.e.Source(), "|   |   |") {
		t.Fatalf("the add-row control did not add a row: %q", h.e.Source())
	}
}

// TestAPressOnARowHandleKeepsTheView: a table's row handle selects the row by
// a press, and the press must not carry the page to the editor's top.
func TestAPressOnARowHandleKeepsTheView(t *testing.T) {
	h, tableAt, _ := quietFocusDoc(t)
	tab := quietLeaf(t, h, tableAt)
	quietCaret(h, tableAt)
	h.tt.Frame()
	before := quietScroll(h, tab.y+5)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	x := h.e.elemRect.X + tab.x - 18 + 7
	y := h.e.elemRect.Y + tab.y + (tab.geom.rowY[0]+tab.geom.rowY[1])/2
	h.tt.Press(x, y)
	h.tt.Frame()
	if h.e.tableHandleDrag == nil {
		t.Fatal("the row handle took no press")
	}
	if h.e.scroll.Y != before {
		t.Fatalf("the row handle scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y)
	}
	h.tt.Release(x, y)
	h.tt.Frame()
	if h.e.scroll.Y != before {
		t.Fatalf("releasing the row handle scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y)
	}
	if got := h.e.Caret(); got < tab.lineStart || got > blockEnd(h.e.Source(), tab) {
		t.Fatalf("the row handle left the caret at %d, outside the table at %d", got, tab.lineStart)
	}
}

// TestAPressOnTheGutterGripKeepsTheView: the grip takes the block whole, and
// the press that starts it leaves the page where the person was reading.
func TestAPressOnTheGutterGripKeepsTheView(t *testing.T) {
	h, tableAt, _ := quietFocusDoc(t)
	tab := quietLeaf(t, h, tableAt)
	before := quietScroll(h, tab.y+200)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	target := quietVisibleBlock(t, h)
	px, py := quietBlockPoint(t, h, target.lineStart)
	h.tt.Move(px, py)
	h.tt.Frame()
	box, ok := h.e.blockGripRect(target)
	if !ok {
		t.Fatal("the visible block has no grip")
	}
	gx := h.e.elemRect.X + box.X + box.W/2
	gy := h.e.elemRect.Y + box.Y + box.H/2

	h.tt.Press(gx, gy)
	h.tt.Frame()
	if h.e.scroll.Y != before {
		t.Fatalf("pressing the grip scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y)
	}
	h.tt.Release(gx, gy)
	h.tt.Frame()
	h.tt.Frame()
	if h.e.scroll.Y != before {
		t.Fatalf("clicking the grip scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y)
	}
	if !h.e.blockSelected(target) {
		t.Fatal("clicking the grip did not take its block whole")
	}
	if got := h.e.Caret(); got < target.lineStart || got > blockEnd(h.e.Source(), target) {
		t.Fatalf("the grip's click left the caret at %d, outside the block at %d", got, target.lineStart)
	}
}

// TestAClickThatSelectsABlockKeepsTheView: a press on a picture's body is the
// block-select click, and it must not scroll the page to the block it took.
func TestAClickThatSelectsABlockKeepsTheView(t *testing.T) {
	h, _, imageAt := quietFocusDoc(t)
	pic := quietLeaf(t, h, imageAt)
	if !h.e.pictureBlock(pic) {
		t.Fatal("the fixture's picture is not a picture block")
	}
	before := quietScroll(h, pic.y-100)
	if before < 500 {
		t.Fatalf("the test window is not scrolled well down: %.1f", before)
	}
	if len(h.e.imageHits) == 0 {
		t.Fatal("the picture has no painted hit box")
	}
	hit := h.e.imageHits[0]
	x := h.e.elemRect.X + hit.box.X + hit.box.W/2
	y := h.e.elemRect.Y + hit.box.Y + hit.box.H/2
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	h.tt.Frame()
	if h.e.scroll.Y != before {
		t.Fatalf("selecting the block scrolled the view: %.1f -> %.1f", before, h.e.scroll.Y)
	}
	if !h.e.blockSelected(pic) {
		t.Fatal("a press on the picture did not select its block")
	}
	if got := h.e.Caret(); got < pic.lineStart || got > blockEnd(h.e.Source(), pic) {
		t.Fatalf("the block-select click left the caret at %d, outside the block at %d", got, pic.lineStart)
	}
}

// quietVisibleBlock is the first block whose first line the view shows with
// room around it, so its grip is on screen.
func quietVisibleBlock(t *testing.T, h *dropHarness) *leaf {
	t.Helper()
	for _, l := range h.e.leaves {
		if l.y <= h.e.scroll.Y+100 || l.y+l.h >= h.e.scroll.Y+h.e.viewH-100 {
			continue
		}
		if l.tab != nil {
			continue
		}
		return l
	}
	t.Fatal("no block is visible below the table")
	return nil
}

// quietBlockPoint is where the block's first line sits in the window.
func quietBlockPoint(t *testing.T, h *dropHarness, off int) (float32, float32) {
	t.Helper()
	r, ok := h.e.caretRect(off)
	if !ok {
		t.Fatalf("no caret geometry at %d", off)
	}
	return h.e.elemRect.X + r.X + 2, h.e.elemRect.Y + r.Y + r.H/2
}
