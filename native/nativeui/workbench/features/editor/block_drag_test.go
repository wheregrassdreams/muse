package editor

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The grip of one block, as the window shows it: a handle in the gutter left
// of the block's text, level with the block's first line.
const (
	gripTestW    float32 = 12
	gripTestH    float32 = 26
	gripTestRoom float32 = 20
)

// theGrip is where the grip of the block starting at off belongs in the
// window, from the geometry the editor laid out: on the block's first line, and
// never below the middle of the block's box.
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
	y := min(line.Y+line.H/2, l.y+l.h/2)
	return ui.Rect{
		X: e.elemRect.X + max(l.x-gripTestRoom, 0),
		Y: e.elemRect.Y + y - gripTestH/2,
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
// into the shapes drawn on it: the grip's dots.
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
// lucide dots, no plate, and nothing over a table or off the document.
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
		// A dot of lucide's grip at the block's scale: about 4 DIP of ink,
		// still a dot rather than a glyph.
		if dot.W > 6 || dot.H > 6 {
			t.Fatalf("a dot is %vx%v DIP, want a dot and not a glyph", dot.W, dot.H)
		}
	}

	// On the handle itself the dots deepen, and the pointer says the press
	// there is a drag. No plate is drawn: the ink alone marks the handle.
	h.tt.Move(box.X+box.W/2, box.Y+box.H/2)
	h.tt.Frame()
	if shapes := gripShapes(h.tt.Image(), box); len(shapes) != 6 {
		t.Fatalf("the handle made %d shapes, want the six dots: %+v", len(shapes), shapes)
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

	// The bar fades in over the first frames: let it arrive, then read it.
	h.tt.Advance(200 * time.Millisecond)

	// The geometry is painted: two DIP of accent, edge to edge across the
	// column.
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

// The boundary above or below a block is its own place: the bar marks it, but
// the release writes nothing, and no undo step is left behind.
func TestAMoveOntoItsOwnPlaceChangesNothing(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, second.lineStart)
	// A little way down, still inside the block's own lines.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h-3
	pressGrip(h, box, toX, toY)
	// The bar is eager: it marks the nearest boundary even where the drop
	// refuses, so that a drag always shows where it is pointing.
	if bar := h.e.blockDrag.bar; bar.W <= 0 {
		t.Fatalf("the drag marks no boundary at the block's own place")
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
	// The bar fades in over the first frames: let it arrive before reading it.
	h.tt.Advance(200 * time.Millisecond)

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

// pictureDropHarness opens a picture in a drop harness and waits for its
// bitmap: the box a picture takes arrives asynchronously.
func pictureDropHarness(t *testing.T, src string) (*dropHarness, imageHit) {
	t.Helper()
	dir := flatPicture(t, color.RGBA{R: 120, G: 120, B: 120, A: 255})
	h := newDropHarness(t, src, Options{FontSize: 16})
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.tt.Frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, h.e.imageHits[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(time.Millisecond)
	}
}

// shapesExtent is the box covering every shape.
func shapesExtent(shapes []ui.Rect) ui.Rect {
	if len(shapes) == 0 {
		return ui.Rect{}
	}
	ext := shapes[0]
	for _, s := range shapes[1:] {
		ext.X, ext.Y = min(ext.X, s.X), min(ext.Y, s.Y)
		ext.W, ext.H = max(ext.X+ext.W, s.X+s.W)-ext.X, max(ext.Y+ext.H, s.Y+s.H)-ext.Y
	}
	return ext
}

// luma is a pixel's brightness, as the eye reads it.
func luma(c color.RGBA) float64 {
	return .299*float64(c.R) + .587*float64(c.G) + .114*float64(c.B)
}

// meanLuma is the average brightness of a window box.
func meanLuma(img *image.RGBA, box ui.Rect) float64 {
	if box.W <= 0 || box.H <= 0 {
		return 0
	}
	var sum, n float64
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			sum, n = sum+luma(img.RGBAAt(x, y)), n+1
		}
	}
	return sum / n
}

// darkestLuma is the brightness of the darkest pixel of a box: its ink.
func darkestLuma(img *image.RGBA, box ui.Rect) float64 {
	best := math.Inf(1)
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			best = min(best, luma(img.RGBAAt(x, y)))
		}
	}
	return best
}

// inkLimit is the brightest a pixel can be and still count as a block's ink:
// plainly darker than the page, plainly lighter than nothing.
const inkLimit = 120

// darkPixels counts the pixels of a box darker than inkLimit.
func darkPixels(img *image.RGBA, box ui.Rect, limit float64) int {
	n := 0
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if luma(img.RGBAAt(x, y)) < limit {
				n++
			}
		}
	}
	return n
}

// rgba is a theme colour as a pixel.
func rgba(c ui.Color) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A} }

// colorDistance is how far apart two colours are, channel by channel.
func colorDistance(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B))
}

// barRows lists the window rows where the column at x is the accent itself:
// the bar's two DIP of ink, as opposed to its glow.
func barRows(img *image.RGBA, x, y0, y1 int, accent ui.Color) []int {
	var rows []int
	for y := max(y0, 0); y <= y1 && y < img.Bounds().Dy(); y++ {
		if isColor(img.RGBAAt(x, y), accent) {
			rows = append(rows, y)
		}
	}
	return rows
}

// brightestBarRow is the row of the bar's ink, even when it is on the way
// between two boundaries and covers no whole pixel: the row closest to the
// accent between y0 and y1.
func brightestBarRow(img *image.RGBA, x, y0, y1 int, accent ui.Color) (int, bool) {
	best, bestD := 0, 1<<30
	for y := max(y0, 0); y <= y1; y++ {
		if d := colorDistance(img.RGBAAt(x, y), rgba(accent)); d < bestD {
			best, bestD = y, d
		}
	}
	return best, bestD < 40
}

// blockBoxWindow is where a top-level block shows in the window.
func blockBoxWindow(e *Editor, start int) (ui.Rect, bool) {
	for _, b := range e.visibleBlocks() {
		if start >= b.start && start <= b.end {
			return ui.Rect{X: e.elemRect.X + e.colX, Y: e.elemRect.Y + b.top - e.scroll.Y, W: e.colW, H: b.bottom - b.top}, true
		}
	}
	return ui.Rect{}, false
}

// A block that draws as a box is marked at its middle, not on a caret it does
// not show: a picture's caret stands below the picture, and a grip put on it
// hangs under the block instead of marking it.
func TestAGripMarksABlockBoxAtItsMiddle(t *testing.T) {
	h, hit := pictureDropHarness(t, "![flat](flat.png)")
	l := hit.leaf
	r, ok := h.e.blockGripRect(l)
	if !ok {
		t.Fatal("the picture has no grip")
	}
	centre := l.y + l.h/2
	got := r.Y + r.H/2
	if math.Abs(float64(got-centre)) > 2 {
		t.Fatalf("the picture's grip is centred on y %v, want the box's middle %v", got, centre)
	}
	if got > centre+.01 {
		t.Fatalf("the picture's grip is below the box's middle: %v > %v", got, centre)
	}
	// The first-line rule this replaces put the grip below the picture: the
	// fixture has to keep that shape, or this test proves nothing.
	if line, ok := h.e.caretRect(l.start); !ok || line.Y+line.H/2 <= centre {
		t.Fatalf("the picture's caret is not below its box: the fixture no longer shows the bug")
	}

	// The dots are painted at that middle, over the picture's own box.
	x := h.e.elemRect.X + hit.box.X + 10
	y := h.e.elemRect.Y - h.e.scroll.Y + hit.box.Y + hit.box.H/2
	h.tt.Move(x, y)
	h.tt.Frame()
	box := ui.Rect{X: h.e.elemRect.X + r.X, Y: h.e.elemRect.Y + r.Y - h.e.scroll.Y, W: r.W, H: r.H}
	dots := gripShapes(h.tt.Image(), box)
	if len(dots) != 6 {
		t.Fatalf("the picture's grip is %d shapes, want the six dots: %+v", len(dots), dots)
	}
	if ext := shapesExtent(dots); math.Abs(float64(ext.Y+ext.H/2-(h.e.elemRect.Y+centre-h.e.scroll.Y))) > 2 {
		t.Fatalf("the picture's dots are centred on y %v, want the box's middle %v", ext.Y+ext.H/2, h.e.elemRect.Y+centre-h.e.scroll.Y)
	}

	// A table is a box too: its own edge handles keep the gutter's grip away,
	// but the geometry a block object takes is the same.
	th := newDropHarness(t, tableDoc, Options{FontSize: 16})
	tl := th.e.leafAt(0)
	tr, ok := th.e.blockGripRect(tl)
	if !ok {
		t.Fatal("the table has no grip geometry")
	}
	tcentre := tl.y + tl.h/2
	if got := tr.Y + tr.H/2; math.Abs(float64(got-tcentre)) > 2 || got > tcentre+.01 {
		t.Fatalf("the table's grip is centred on y %v, want the box's middle %v", got, tcentre)
	}

	// Text keeps its grip on its first line.
	ph := newDropHarness(t, proseDoc, Options{FontSize: 16})
	pl := ph.e.leafAt(0)
	pr, ok := ph.e.blockGripRect(pl)
	if !ok {
		t.Fatal("the paragraph has no grip geometry")
	}
	line, ok := ph.e.caretRect(pl.start)
	if !ok {
		t.Fatal("the paragraph has no line geometry")
	}
	if math.Abs(float64(pr.Y+pr.H/2-(line.Y+line.H/2))) > .5 {
		t.Fatalf("the paragraph's grip is centred on y %v, want its first line %v", pr.Y+pr.H/2, line.Y+line.H/2)
	}
}

// The gutter's grip is a touch bigger than the table's — 7 by 13 DIP of ink,
// between the old 6 by 10 and the size that read too big.
func TestTheGripsInkIsABlockSizeGrip(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	box := hoverBlock(h, len("first paragraph\n\n"))
	dots := gripShapes(h.tt.Image(), box)
	if len(dots) != 6 {
		t.Fatalf("the grip is %d shapes, want six dots: %+v", len(dots), dots)
	}
	ext := shapesExtent(dots)
	if ext.W < 7 || ext.W > 9 || ext.H < 13 || ext.H > 15 {
		t.Fatalf("the grip's ink spans %vx%v DIP, want about 7x13", ext.W, ext.H)
	}
	// It stays inside the hit box it is drawn for.
	if ext.X < box.X || ext.Y < box.Y || ext.X+ext.W > box.X+box.W || ext.Y+ext.H > box.Y+box.H {
		t.Fatalf("the grip's ink %+v leaves the handle's box %+v", ext, box)
	}
}

// The dots read louder as the pointer and the hand ask for them, from the same
// ramp the drawer's handle reads.
func TestTheGripsInkDeepensUnderThePointerAndInTheHand(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := len("first paragraph\n\n")
	// At rest: the pointer is on the block, not on the handle.
	box := hoverBlock(h, second)
	h.tt.Advance(200 * time.Millisecond)
	rest := darkestLuma(h.tt.Image(), box)
	// Under the pointer, on the handle itself.
	h.tt.Move(box.X+box.W/2, box.Y+box.H/2)
	h.tt.Frame()
	h.tt.Advance(200 * time.Millisecond)
	hover := darkestLuma(h.tt.Image(), box)
	// In the hand: pressed and carried off the handle.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+h.e.leafAt(second).y+30
	pressGrip(h, box, toX, toY)
	h.tt.Advance(200 * time.Millisecond)
	held := darkestLuma(h.tt.Image(), box)

	if !(rest > hover && hover > held) {
		t.Fatalf("the dots' darkest pixel is at rest %v, under the pointer %v, in the hand %v: want it darker each time", rest, hover, held)
	}
	if rest-hover < 4 || hover-held < 4 {
		t.Fatalf("the ink barely changes: %v, %v, %v", rest, hover, held)
	}
}

// The block a drag carries fades into the page: from the first dragged frame it
// is a pale copy of itself, and the rest of the document stays as it is.
func TestTheDraggedBlockFadesIntoThePage(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	second := h.e.leafAt(len("first paragraph\n\n"))
	box, ok := blockBoxWindow(h.e, first.lineStart)
	if !ok {
		t.Fatal("the first block has no box in the window")
	}
	before := h.tt.Image()
	// Drag the block down past the end of the document, so the bar and the
	// card stay clear of the box this test reads.
	gripBox := hoverBlock(h, first.lineStart)
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h+10
	pressGrip(h, gripBox, toX, toY)
	h.tt.Frame()
	after := h.tt.Image()

	if ink := darkPixels(before, box, inkLimit); ink == 0 {
		t.Fatal("the first block has no ink to fade: the fixture changed")
	}
	if ink := darkPixels(after, box, inkLimit); ink != 0 {
		t.Fatalf("%d inked pixels are left on the dragged block: the source did not fade", ink)
	}
	if wasDark, nowDark := darkestLuma(before, box), darkestLuma(after, box); nowDark-wasDark < 40 {
		t.Fatalf("the dragged block's darkest pixel is %v, was %v: the text did not fade", nowDark, wasDark)
	}
	// The rest of the document keeps its ink.
	other, ok := blockBoxWindow(h.e, second.lineStart)
	if !ok {
		t.Fatal("the second block has no box in the window")
	}
	if wasInk, nowInk := darkPixels(before, other, inkLimit), darkPixels(after, other, inkLimit); wasInk != nowInk {
		t.Fatalf("the second block's ink went from %d pixels to %d while the first one was dragged", wasInk, nowInk)
	}
}

// The block a drag carries is shown on a card beside the pointer, in the
// window's overlay: it is not there before the drag, it follows the pointer,
// and it takes no input.
func TestTheDragShowsTheBlocksFirstLineBesideThePointer(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	if h.tt.HasText("first paragraph") {
		t.Fatal("the card's text is already in the window before the drag")
	}
	gripBox := hoverBlock(h, first.lineStart)
	// The blank page below the document, where nothing else shows.
	pX, pY := h.e.elemRect.X+h.e.colX+20, h.e.elemRect.Y+400
	pressGrip(h, gripBox, pX, pY)

	card, ok := h.tt.Find("first paragraph")
	if !ok {
		t.Fatal("the drag shows no card with the block's first line")
	}
	if card.X < pX || card.X > pX+40 || card.Y < pY || card.Y > pY+40 {
		t.Fatalf("the card's text is at %v,%v, want it just down and right of the pointer at %v,%v", card.X, card.Y, pX, pY)
	}
	// It is painted, not only built: its text has ink.
	ink := 0
	for y := int(card.Y); y < int(card.Y+card.H); y++ {
		for x := int(card.X); x < int(card.X+card.W); x++ {
			if luma(h.tt.Image().RGBAAt(x, y)) < 160 {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Fatal("the card's text is built but painted nowhere")
	}

	// It follows the pointer.
	h.tt.Move(pX, pY+60)
	h.tt.Frame()
	moved, ok := h.tt.Find("first paragraph")
	if !ok {
		t.Fatal("the card left while the drag is still in flight")
	}
	if moved.Y-card.Y < 58 || moved.Y-card.Y > 62 {
		t.Fatalf("the card moved %v DIP for a pointer that moved 60", moved.Y-card.Y)
	}

	// It takes no input: a press on its paper reaches the document under it.
	// The editor's text surface is the only element that records a press, and
	// the card is above it, so a press the editor hears is one that went
	// through the card.
	pressX, pressY := moved.X+4, moved.Y+4
	h.tt.Press(pressX, pressY)
	h.tt.Frame()
	want := ui.Point{X: pressX - h.e.elemRect.X, Y: pressY - h.e.elemRect.Y + h.e.scroll.Y}
	if got := (ui.Point{X: h.e.pointerX, Y: h.e.pointerY}); got != want {
		t.Fatalf("a press on the card reached the editor as %+v, want the document's %+v", got, want)
	}
}

// A drag always marks the nearest boundary, from its first frame: at the
// block's own place, which still refuses the drop, and at the document's first
// boundary when the pointer is above the first block.
func TestTheBarIsThereFromTheFirstDraggedFrame(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	box := hoverBlock(h, first.lineStart)
	// Over the block's own lines: the drop refuses this boundary.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+first.y+first.h-2
	pressGrip(h, box, toX, toY)
	if bar := h.e.blockDrag.bar; bar.W <= 0 {
		t.Fatal("the drag marks no boundary at the block's own place")
	}
	h.tt.Advance(200 * time.Millisecond)
	bar := h.e.blockDrag.bar
	midX := int(h.e.elemRect.X + bar.X + bar.W/2)
	top := int(h.e.elemRect.Y + bar.Y - h.e.scroll.Y)
	if rows := barRows(h.tt.Image(), midX, top-2, top+int(bar.H)+2, h.e.lk.accent); len(rows) != 2 {
		t.Fatalf("the bar at the block's own place painted rows %v, want two: %v", rows, h.e.lk.accent)
	}

	// Above the first block the bar is clamped to the document's first
	// boundary.
	h2 := newDropHarness(t, proseDoc, Options{FontSize: 16})
	second := h2.e.leafAt(len("first paragraph\n\n"))
	box2 := hoverBlock(h2, second.lineStart)
	pressGrip(h2, box2, h2.e.elemRect.X+h2.e.colX+200, h2.e.elemRect.Y+2)
	want := h2.e.visibleBlocks()[0].top
	if got := h2.e.blockDrag.bar.Y + 1; math.Abs(float64(got-want)) > .5 {
		t.Fatalf("the bar sits at y %v above the first block, want the document's first boundary %v", got, want)
	}
	// The pointer is above the document's text but the drag still marks it.
	h2.tt.Advance(200 * time.Millisecond)
	top2 := int(h2.e.elemRect.Y + h2.e.blockDrag.bar.Y - h2.e.scroll.Y)
	mid2 := int(h2.e.elemRect.X + h2.e.colX + h2.e.colW/2)
	if rows := barRows(h2.tt.Image(), mid2, top2-2, top2+6, h2.e.lk.accent); len(rows) != 2 {
		t.Fatalf("the clamped bar painted rows %v, want two", rows)
	}
}

// The bar is lit: the accent of its line spills a few DIP around it, instead of
// the page colour.
func TestTheBarGlowsAroundItsLine(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16})
	first := h.e.leafAt(0)
	second := h.e.leafAt(len("first paragraph\n\n"))
	box := hoverBlock(h, first.lineStart)
	pressGrip(h, box, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+second.y+second.h+10)
	h.tt.Advance(200 * time.Millisecond)

	bar := h.e.blockDrag.bar
	img := h.tt.Image()
	accent := h.e.lk.accent
	midX := int(h.e.elemRect.X + bar.X + bar.W/2)
	row := int(h.e.elemRect.Y + bar.Y + 1 - h.e.scroll.Y)
	// The page beside the bar's line, clear of the glow's reach.
	page := img.RGBAAt(int(h.e.elemRect.X)+2, row)
	pageDistance := colorDistance(page, rgba(accent))
	for _, y := range []int{row - 3, row + 4} {
		got := img.RGBAAt(midX, y)
		if got == page {
			t.Fatalf("the pixel %d DIP from the bar is the page colour: the bar does not glow", absInt(y-row))
		}
		if colorDistance(got, rgba(accent)) >= pageDistance {
			t.Fatalf("the pixel %d DIP from the bar is %v, not tinted toward the accent %v", absInt(y-row), got, accent)
		}
	}
}

// The bar moves between boundaries instead of jumping: stepped frame by frame,
// its y passes through values between the two.
func TestTheBarSlidesBetweenBoundaries(t *testing.T) {
	const src = "one\n\ntwo\n\nthree\n\nfour\n"
	h := newDropHarness(t, src, Options{FontSize: 16})
	l0 := h.e.leafAt(0)
	blocks := h.e.visibleBlocks()
	if len(blocks) < 4 {
		t.Fatalf("the fixture is %d blocks, want four", len(blocks))
	}
	box := hoverBlock(h, l0.lineStart)
	// First boundary after the first block: between it and the second.
	pressGrip(h, box, h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+blocks[1].top-1)
	h.tt.Advance(200 * time.Millisecond)
	before := h.e.blockDrag.bar
	img := h.tt.Image()
	midX := int(h.e.elemRect.X + before.X + before.W/2)
	accent := h.e.lk.accent
	lo := int(h.e.elemRect.Y + before.Y - 30)
	hi := int(h.e.elemRect.Y + blocks[3].top + 30)
	y0, ok := brightestBarRow(img, midX, lo, hi, accent)
	if !ok {
		t.Fatal("the bar is not painted at its first boundary")
	}

	// Move the pointer to the boundary above the last block.
	h.tt.Move(h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+blocks[3].top-1)
	h.tt.Frame()
	target := h.e.blockDrag.bar
	if target.Y == before.Y {
		t.Fatalf("the boundary did not change: %v", target)
	}
	wantY := int(h.e.elemRect.Y + target.Y + 1)
	var between []int
	for step := 0; step < 12; step++ {
		h.tt.Advance(20 * time.Millisecond)
		if y, ok := brightestBarRow(h.tt.Image(), midX, lo, hi, accent); ok && y != y0 && y != wantY && (y-y0)*(y-wantY) < 0 {
			between = append(between, y)
		}
	}
	if len(between) == 0 {
		t.Fatalf("the bar jumped from y %d to y %d without an intermediate frame", y0, wantY)
	}
	h.tt.Advance(200 * time.Millisecond)
	final, ok := brightestBarRow(h.tt.Image(), midX, lo, hi, accent)
	if !ok || absInt(final-wantY) > 2 {
		t.Fatalf("the bar settled at y %d, want %d", final, wantY)
	}
}

// assertDragEnded is the state a surface must be in once a drag is over,
// whatever ended it: nothing of the grip, the bar, the card or the drop zone
// left, and the grip back under the pointer.
func assertDragEnded(t *testing.T, h *dropHarness, why string) {
	t.Helper()
	if h.e.blockDrag.from >= 0 || h.e.blockDrag.held || h.e.blockDrag.dragging {
		t.Fatalf("%s left a drag behind: from=%d held=%v dragging=%v", why, h.e.blockDrag.from, h.e.blockDrag.held, h.e.blockDrag.dragging)
	}
	if bar := h.e.blockDrag.bar; bar.W > 0 || bar.H > 0 {
		t.Fatalf("%s left the bar painted: %+v", why, bar)
	}
	if h.e.blockDragLive() {
		t.Fatalf("%s left the drop zone built", why)
	}
	if h.tt.HasText("first paragraph") {
		t.Fatalf("%s left the card drawn", why)
	}
	blocks := h.e.visibleBlocks()
	if len(blocks) == 0 {
		t.Fatalf("%s emptied the document", why)
	}
	// A table shows its own edge handles instead of a grip, so point at a
	// block that does have one.
	last := blocks[0]
	for _, b := range blocks {
		if l := h.e.leafAt(b.start); l != nil && l.kind != kTable {
			last = b
		}
	}
	x, y := h.point(last.start)
	h.tt.Move(x, y)
	h.tt.Frame()
	pointer := ui.Point{X: x - h.e.elemRect.X, Y: y - h.e.elemRect.Y + h.e.scroll.Y}
	if _, l, ok := h.e.blockGrip(pointer); !ok || l == nil || l.lineStart != last.start {
		t.Fatalf("%s left the grip pinned: the handle under the pointer is %v, want the block at %d", why, l, last.start)
	}
}

// assertTheEditorStillTakesInput types and drags again, as a user would after
// a move: text must reach the document and a second drag must work.
func assertTheEditorStillTakesInput(t *testing.T, h *dropHarness, why string) {
	t.Helper()
	h.e.Focus()
	h.tt.Frame()
	before, caret := h.source(), h.e.Caret()
	h.tt.Type("x")
	if h.source() == before || h.e.Caret() == caret {
		t.Fatalf("%s left the document taking no text: source %q, caret %d from %d", why, h.source(), h.e.Caret(), caret)
	}
	typing := h.source()
	blocks := h.e.visibleBlocks()
	if len(blocks) < 2 {
		t.Fatalf("%s left %d blocks", why, len(blocks))
	}
	// The first block, carried past the last one: any document with two blocks
	// moves it.
	box := hoverBlock(h, blocks[0].start)
	// Clear of a table's add-row strip, which is table chrome and takes the
	// pointer for itself.
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+blocks[len(blocks)-1].bottom+30
	pressGrip(h, box, toX, toY)
	h.tt.Release(toX, toY)
	h.tt.Frame()
	h.tt.Frame()
	if h.source() == typing {
		t.Fatalf("%s left a second drag unable to move a block", why)
	}
	assertDragEnded(t, h, why+" then a second drag")
}

// A block drag can end in places its handle never hears about: the drop zone,
// outside the window, another surface's chrome, or on a table's own handles.
// Every one of them must leave the surface clean, so that the next press and
// the next drag behave as if nothing happened.
func TestAFinishedBlockDragLeavesNothingBehind(t *testing.T) {
	const chrome = "para text\n\n" + tableDoc
	cases := []struct {
		name string
		doc  string
		// start begins the drag; nil presses the grip and carries it to to.
		start func(h *dropHarness, box ui.Rect, to ui.Point)
		end   func(h *dropHarness, box ui.Rect, to ui.Point)
		want  string
	}{
		{
			name: "release over the document",
			doc:  proseDoc,
			end:  func(h *dropHarness, _ ui.Rect, to ui.Point) { h.tt.Release(to.X, to.Y) },
			want: "second paragraph\n\nfirst paragraph\n",
		},
		{
			name: "release on the block's own place",
			doc:  proseDoc,
			end: func(h *dropHarness, _ ui.Rect, _ ui.Point) {
				// Still inside the first block's own lines: the drop refuses.
				h.tt.Release(h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+h.e.leafAt(0).y+4)
			},
			want: proseDoc,
		},
		{
			name: "release outside the window",
			doc:  proseDoc,
			end:  func(h *dropHarness, _ ui.Rect, _ ui.Point) { h.tt.Release(-200, 700) },
			want: proseDoc,
		},
		{
			name: "release over another surface",
			doc:  proseDoc,
			end:  func(h *dropHarness, _ ui.Rect, _ ui.Point) { h.tt.Release(200, 8) },
			want: proseDoc,
		},
		{
			name: "release over the table's own handles",
			doc:  chrome,
			end: func(h *dropHarness, _ ui.Rect, _ ui.Point) {
				table := h.e.leafAt(len("para text\n\n"))
				h.tt.Release(h.e.elemRect.X+table.x-18+7, h.e.elemRect.Y+table.y-h.e.scroll.Y+10)
			},
			want: chrome,
		},
		{
			name: "a press that never moved",
			doc:  proseDoc,
			start: func(h *dropHarness, box ui.Rect, _ ui.Point) {
				h.tt.Press(box.X+box.W/2, box.Y+box.H/2)
			},
			end: func(h *dropHarness, box ui.Rect, _ ui.Point) {
				h.tt.Release(box.X+box.W/2, box.Y+box.H/2)
			},
			want: proseDoc,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newDropHarness(t, tc.doc, Options{FontSize: 16})
			first := h.e.leafAt(0)
			box := hoverBlock(h, first.lineStart)
			to := ui.Point{X: h.e.elemRect.X + h.e.colX + 200, Y: h.e.elemRect.Y + 400}
			// Somewhere the drop would take the block: past the last block
			// of this document, or over the table.
			blocks := h.e.visibleBlocks()
			to.Y = h.e.elemRect.Y + blocks[len(blocks)-1].bottom + 10
			if tc.doc == chrome {
				to.Y = h.e.elemRect.Y + blocks[1].top + 10
			}
			if tc.start != nil {
				tc.start(h, box, to)
			} else {
				pressGrip(h, box, to.X, to.Y)
			}
			tc.end(h, box, to)
			h.tt.Frame()
			h.tt.Frame()
			if got := h.source(); got != tc.want {
				t.Fatalf("%s wrote %q, want %q", tc.name, got, tc.want)
			}
			assertDragEnded(t, h, tc.name)
			assertTheEditorStillTakesInput(t, h, tc.name)
		})
	}
}
