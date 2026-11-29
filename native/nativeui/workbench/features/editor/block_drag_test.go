package editor

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The grip of one block, as the window shows it: a handle in the gutter left
// of the block's text, centred on the block's first line.
const (
	gripTestW    float32 = 10
	gripTestH    float32 = 24
	gripTestRoom float32 = 18
)

// theGrip is where the grip of the block starting at off belongs in the
// window, from the geometry the editor laid out.
func theGrip(t *testing.T, e *Editor, off int) ui.Rect {
	t.Helper()
	l := e.leafAt(off)
	if l == nil {
		t.Fatalf("no block at offset %d", off)
	}
	line, ok := e.caretRect(l.start)
	if !ok {
		t.Fatalf("no line geometry for the block at %d", off)
	}
	return ui.Rect{
		X: e.elemRect.X + max(l.x-gripTestRoom, 0),
		Y: e.elemRect.Y + line.Y + line.H/2 - gripTestH/2,
		W: gripTestW, H: gripTestH,
	}
}

// hoverBlock puts the pointer on the block starting at off and lets the frame
// that shows its grip build.
func hoverBlock(h *dropHarness, off int) ui.Rect {
	h.t.Helper()
	x, y := h.point(off)
	h.tt.Move(x, y)
	h.tt.Frame()
	return theGrip(h.t, h.e, off)
}

// gripShapes groups the pixels of box that differ from the page beside them
// into the shapes drawn on it: the grip's dots, or the plate they sit on.
func gripShapes(img *image.RGBA, box ui.Rect) []ui.Rect {
	if box.W <= 0 || box.H <= 0 {
		return nil
	}
	back := img.RGBAAt(int(box.X)-3, int(box.Y)+1)
	inked := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return absInt(int(c.R)-int(back.R)) > 4 || absInt(int(c.G)-int(back.G)) > 4 || absInt(int(c.B)-int(back.B)) > 4
	}
	x0, y0 := int(box.X), int(box.Y)
	x1, y1 := int(box.X+box.W), int(box.Y+box.H)
	seen := make(map[[2]int]bool)
	var out []ui.Rect
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if seen[[2]int{x, y}] || !inked(x, y) {
				continue
			}
			minX, minY, maxX, maxY := x, y, x, y
			queue := [][2]int{{x, y}}
			seen[[2]int{x, y}] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				minX, minY = min(minX, p[0]), min(minY, p[1])
				maxX, maxY = max(maxX, p[0]), max(maxY, p[1])
				for _, next := range [][2]int{{p[0] - 1, p[1]}, {p[0] + 1, p[1]}, {p[0], p[1] - 1}, {p[0], p[1] + 1}} {
					if next[0] < x0 || next[0] >= x1 || next[1] < y0 || next[1] >= y1 {
						continue
					}
					if !seen[next] && inked(next[0], next[1]) {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			out = append(out, ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)})
		}
	}
	return out
}

// distinct returns how many different values of key the shapes have, rounded
// to whole DIPs so that subpixel anti-aliasing does not split a column.
func distinct(shapes []ui.Rect, key func(ui.Rect) float32) int {
	seen := map[int]bool{}
	for _, r := range shapes {
		seen[int(math.Round(float64(key(r))))] = true
	}
	return len(seen)
}

// pressGrip presses the grip of the block starting at off, and drags it to the
// window point x, y.
func pressGrip(h *dropHarness, box ui.Rect, x, y float32) {
	h.t.Helper()
	fromX, fromY := box.X+box.W/2, box.Y+box.H/2
	h.tt.Press(fromX, fromY)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		h.tt.Move(fromX+(x-fromX)*f, fromY+(y-fromY)*f)
	}
	h.tt.Frame()
}

// The gutter shows a grip on the block under the pointer, and only there: six
// dots of the table's handle shape, a plate when the pointer is on the handle
// itself, and nothing over a table or off the document.
func TestTheGutterGripMarksTheBlockUnderThePointer(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := len("first paragraph\n\n")

	// Nothing in the gutter before the pointer is on a block.
	if shapes := gripShapes(h.tt.Image(), theGrip(t, h.e, second)); len(shapes) != 0 {
		t.Fatalf("the gutter drew %d shapes without the pointer on a block: %+v", len(shapes), shapes)
	}

	box := hoverBlock(h, second)
	dots := gripShapes(h.tt.Image(), box)
	if len(dots) != 6 {
		t.Fatalf("the grip is %d shapes, want the six dots: %+v", len(dots), dots)
	}
	if cols, rows := distinct(dots, func(r ui.Rect) float32 { return r.X + r.W/2 }), distinct(dots, func(r ui.Rect) float32 { return r.Y + r.H/2 }); cols != 2 || rows != 3 {
		t.Fatalf("the dots form %d columns by %d rows, want 2 by 3: %+v", cols, rows, dots)
	}
	for _, dot := range dots {
		if dot.W > 4 || dot.H > 4 {
			t.Fatalf("a dot is %vx%v DIP, want a dot and not a glyph", dot.W, dot.H)
		}
	}

	// On the handle itself the dots sit on a plate, and the pointer says the
	// press there is a drag.
	h.tt.Move(box.X+box.W/2, box.Y+box.H/2)
	h.tt.Frame()
	if shapes := gripShapes(h.tt.Image(), box); len(shapes) != 1 {
		t.Fatalf("the handle's plate made %d shapes, want one: %+v", len(shapes), shapes)
	}
	if got := h.tt.Cursor(); got != ui.CursorGrab {
		t.Fatalf("the pointer over the handle is %v, want the grab cursor", got)
	}

	// A press without a move takes the block whole, and the caret stays out of
	// the text it selected.
	h.tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	h.tt.Frame()
	if a, z := h.e.selection(); a != second || z != len(strings.TrimRight(proseDoc, "\n")) {
		t.Fatalf("the handle's click selected %d..%d, want the second block %d..%d", a, z, second, len(strings.TrimRight(proseDoc, "\n")))
	}

	// A press on the text is still a caret.
	x, y := h.point(second + 3)
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	if got := h.e.Caret(); got != second+3 {
		t.Fatalf("a press on the text put the caret at %d, want %d", got, second+3)
	}

	// Off the document there is no handle: the row above the editor is not one.
	h.tt.Move(box.X+20, 8)
	h.tt.Frame()
	if shapes := gripShapes(h.tt.Image(), box); len(shapes) != 0 {
		t.Fatalf("the grip outlived the pointer leaving the document: %+v", shapes)
	}

	// A table has its own edge handles, and its rows are no blocks.
	table := newDropHarness(t, tableDoc, Options{FontSize: 16})
	x, y = table.point(cellEnd)
	table.tt.Move(x, y)
	table.tt.Frame()
	if _, _, ok := table.e.blockGrip(ui.Point{X: x, Y: y - table.e.elemRect.Y}); ok {
		t.Fatal("a table offered a block grip")
	}
}

// While a block is dragged, the bar marks the boundary it would land in: the
// start of the next block's line, two accent DIP across the text column.
func TestADraggedGripShowsTheInsertionBar(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first, second := h.e.leafAt(0), h.e.leafAt(len("first paragraph\n\n"))
	if first == nil || second == nil {
		t.Fatal("the fixture lost a paragraph")
	}
	box := hoverBlock(h, first.lineStart)
	// Drag past the middle of the second block: the boundary below it wins.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-2
	pressGrip(h, box, toX, toY)

	bar := h.e.blockDrag.bar
	if want := second.y + second.h; math.Abs(float64(bar.Y+1-want)) > .5 {
		t.Fatalf("the bar marks y %v, want the boundary at %v", bar.Y+1, want)
	}
	if bar.X != h.e.colX || bar.W != h.e.colW {
		t.Fatalf("the bar spans x %v..%v, want the text column %v..%v", bar.X, bar.X+bar.W, h.e.colX, h.e.colX+h.e.colW)
	}

	// The geometry is painted: two DIP of accent, edge to edge across the
	// column, and nothing above the line.
	img := h.tt.Image()
	accent := h.e.lk.accent
	midX := int(h.e.elemRect.X + bar.X + bar.W/2)
	top := int(h.e.elemRect.Y + bar.Y - h.e.scroll.Y)
	var rows []int
	for y := top; y <= top+int(bar.H)+1; y++ {
		if isColor(img.RGBAAt(midX, y), accent) {
			rows = append(rows, y)
		}
	}
	if len(rows) != 2 || rows[1] != rows[0]+1 {
		t.Fatalf("the bar painted rows %v, want two adjacent DIP at y %d: %v", rows, top, img.RGBAAt(midX, top))
	}
	for _, x := range []int{int(h.e.elemRect.X+bar.X) + 2, midX, int(h.e.elemRect.X+bar.X+bar.W) - 3} {
		if !isColor(img.RGBAAt(x, rows[0]), accent) {
			t.Fatalf("the bar is missing at x %d: %v", x, img.RGBAAt(x, rows[0]))
		}
	}
	if isColor(img.RGBAAt(midX, rows[0]-3), accent) {
		t.Fatal("the bar painted above the boundary it marks")
	}
}

// isColor reports whether a pixel is the colour, allowing the rounding of a
// rasterised fill.
func isColor(c color.RGBA, want ui.Color) bool {
	return absInt(int(c.R)-int(want.R)) <= 2 && absInt(int(c.G)-int(want.G)) <= 2 && absInt(int(c.B)-int(want.B)) <= 2
}

// Releasing the grip moves the block's source lines to the boundary the bar
// marked, in one undo step, and leaves the caret at the moved block's start.
func TestReleasingTheGripMovesTheParagraph(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, first.lineStart)
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-2
	pressGrip(h, box, toX, toY)
	h.tt.Release(toX, toY)
	h.tt.Frame()

	want := "second paragraph\n\nfirst paragraph\n"
	if got := h.source(); got != want {
		t.Fatalf("the move wrote %q, want %q", got, want)
	}
	if got, at := h.e.Caret(), len("second paragraph\n\n"); got != at {
		t.Fatalf("the caret is at %d, want the moved block's start %d", got, at)
	}
	if !h.e.Undo() || h.source() != proseDoc {
		t.Fatalf("one undo did not restore the document: %q", h.source())
	}
	if h.e.Undo() {
		t.Fatal("the move took more than one undo step")
	}
}

// A list is one block: its handle drags every item, and a block put at the end
// of the document still has exactly one blank line between it and the block
// above.
func TestAWholeListMovesAsOneBlock(t *testing.T) {
	const src = "- one\n- two\n\npara\n"
	h := newDropHarness(t, src, Options{FontSize: 16})
	list := h.e.leafAt(0)
	para := h.e.leafAt(len("- one\n- two\n\n"))
	if list == nil || para == nil || len(list.conts) == 0 {
		t.Fatal("the fixture is not a list and a paragraph")
	}
	box := hoverBlock(h, list.lineStart)
	// The end of the document: the last block's bottom is the last boundary.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+para.y+para.h
	pressGrip(h, box, toX, toY)
	if want := para.y + para.h; math.Abs(float64(h.e.blockDrag.bar.Y+1-want)) > .5 {
		t.Fatalf("the bar marks y %v, want the end of the document at %v", h.e.blockDrag.bar.Y+1, want)
	}
	h.tt.Release(toX, toY)
	h.tt.Frame()

	want := "para\n\n- one\n- two\n"
	if got := h.source(); got != want {
		t.Fatalf("the list move wrote %q, want %q", got, want)
	}
	if strings.Count(want, "\n\n") != 1 || strings.Count(h.source(), "\n\n") != 1 {
		t.Fatalf("the move changed the blank lines between blocks: %q", h.source())
	}
	// The caret is on the moved list's first line, wherever its marker leaves
	// it.
	if l := h.e.leafAt(h.e.Caret()); l == nil || l.lineStart != len("para\n\n") {
		t.Fatalf("the caret is at %d, not on the moved list at line %d", h.e.Caret(), len("para\n\n"))
	}
	if !h.e.Undo() || h.source() != src {
		t.Fatalf("one undo did not restore the list: %q", h.source())
	}
}

// The boundary above or below a block is its own place: the bar says nothing
// there, the release writes nothing, and no undo step is left behind.
func TestAMoveOntoItsOwnPlaceChangesNothing(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, second.lineStart)
	// A little way down, still inside the block's own lines.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-3
	pressGrip(h, box, toX, toY)
	if bar := h.e.blockDrag.bar; bar.W > 0 {
		t.Fatalf("the bar marked the block's own place: %+v", bar)
	}
	h.tt.Release(toX, toY)
	h.tt.Frame()
	if got := h.source(); got != proseDoc {
		t.Fatalf("a move onto the block's own place wrote %q", got)
	}
	if h.e.Undo() {
		t.Fatal("a move onto the block's own place left an undo step")
	}
}

// The bar belongs to the document and not to the viewport: with the document
// scrolled, it is painted where the window shows the boundary.
func TestTheInsertionBarTravelsWithTheDocument(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&b, "paragraph %d\n\n", i)
	}
	h := newDropHarness(t, b.String(), Options{FontSize: 16})
	h.e.scroll.Y = 160
	h.tt.Frame()
	var first, next *leaf
	for _, l := range h.e.leaves {
		if l.isLine() {
			continue
		}
		if first == nil {
			// Below the top edge, so the pointer can reach its line.
			if l.y >= h.e.scroll.Y {
				first = l
			}
			continue
		}
		next = l
		break
	}
	if first == nil || next == nil {
		t.Fatal("the fixture has no two blocks in view")
	}
	box := hoverBlock(h, first.lineStart)
	pressGrip(h, box, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+next.y+next.h+40)

	bar := h.e.blockDrag.bar
	if bar.W <= 0 || bar.Y+1 <= h.e.scroll.Y {
		t.Fatalf("the drag marked no boundary in view: %+v", bar)
	}
	img := h.tt.Image()
	row := int(h.e.elemRect.Y + bar.Y + 1)
	left := int(h.e.elemRect.X + h.e.colX)
	for _, x := range []int{left + 2, left + int(h.e.colW)/2, left + int(h.e.colW) - 3} {
		if !isColor(img.RGBAAt(x, row), h.e.lk.accent) {
			t.Fatalf("the bar is not painted where the window shows it, at %d,%d: %v", x, row, img.RGBAAt(x, row))
		}
	}
}
