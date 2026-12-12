package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"image/color"
	"reflect"
	"strings"
	"testing"
	"time"
)

// A link that lands as a block of its own is marked by the same insertion bar a
// dragged block shows: two accent DIP across the column, at the line the block
// takes, opened by the pointer resting.
func TestTheBlockDropPreviewPaintsTheInsertionBar(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.gutter(len("first paragraph"))
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if !preview.block {
		t.Fatalf("the preview of a block place is not a block one: %+v", preview)
	}
	// Before the pointer rests there is no bar: it opens with the gap.
	if preview.open != 0 {
		t.Fatalf("the bar opened before the pointer rested: %v", preview.open)
	}
	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	// Advance stops at the last display refresh before its end; the frame
	// that lands on the deadline is the one that shows the gap fully open.
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the bar opened to %v, want 1", open)
	}

	img := h.tt.Image()
	accent := h.e.lk.accent
	row := int(h.e.elemRect.Y+h.e.linkPreview.rect.Y-h.e.scroll.Y) + 1
	left := int(h.e.elemRect.X + h.e.colX)
	for _, px := range []int{left + 2, left + int(h.e.colW)/2, left + int(h.e.colW) - 3} {
		if !isColor(img.RGBAAt(px, row), accent) {
			t.Fatalf("the block preview painted %v at %d,%d, want the accent bar", img.RGBAAt(px, row), px, row)
		}
	}
	// The bar is the whole mark: the line the block would take is not painted
	// below it, and the column beyond the bar's ends stays clear.
	clearAt := img.RGBAAt(left+int(h.e.colW)-20, row+8)
	if img.RGBAAt(left+int(h.e.colW)-20, row-8) != clearAt {
		t.Fatalf("the block preview painted the line below the bar: %v below, %v above", img.RGBAAt(left+int(h.e.colW)-20, row+8), img.RGBAAt(left+int(h.e.colW)-20, row-8))
	}
	if isColor(img.RGBAAt(left-6, row), accent) {
		t.Fatal("the bar reaches into the gutter")
	}
}

// A link dropped into a table cell keeps the caret that marks the character,
// and the low-contrast gap that opens to the link's own width.
func TestTheInlineDropPreviewKeepsItsCaretAndGap(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if preview.block {
		t.Fatalf("a table cell takes the link inline, yet the preview is a block one: %+v", preview)
	}
	if preview.rect.W > 3 || preview.rect.H <= 0 {
		t.Fatalf("the inline preview is a block's box: %+v", preview)
	}
	img := h.tt.Image()
	caretX := int(h.e.elemRect.X+preview.rect.X) - 1
	caretY := int(h.e.elemRect.Y + preview.rect.Y + preview.rect.H/2 - h.e.scroll.Y)
	caret := img.RGBAAt(caretX, caretY)
	page := img.RGBAAt(caretX+40, caretY)
	if channelDistance(caret, page) < 6 {
		t.Fatalf("the inline preview painted no caret at %d,%d: %v", caretX, caretY, caret)
	}

	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	// Advance stops at the last display refresh before its end; the frame
	// that lands on the deadline is the one that shows the gap fully open.
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the gap opened to %v, want 1", open)
	}
	if width := h.e.linkPreview.width; width <= 2 {
		t.Fatalf("the opened gap is %v wide, no wider than a caret", width)
	}
	img = h.tt.Image()
	if gap := img.RGBAAt(caretX+6, caretY); channelDistance(gap, page) < 6 {
		t.Fatalf("the inline gap is not painted: %v", gap)
	}
}

// settleDrop rests the pointer so the preview opens its gap, and the next
// frame lays that gap out in the line.
func settleDrop(t *testing.T, h *dropHarness) {
	t.Helper()
	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the gap opened to %v, want 1", open)
	}
}

// withdrawDrop takes the pointer off the page, which withdraws the preview
// and lets the frame it asks for lay the document out again.
func withdrawDrop(t *testing.T, h *dropHarness, x float32) {
	t.Helper()
	h.tt.Move(x, 10)
	h.tt.Advance(16 * time.Millisecond)
	h.tt.Frame()
	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("the preview survived the pointer leaving the page: %+v", h.e.linkPreview)
	}
	if h.e.dropInline() != (inlineDrop{}) {
		t.Fatalf("the placeholder survived the pointer leaving the page: %+v", h.e.dropInline())
	}
}

// packedDropHarness builds a paragraph whose last line is nearly full, so a
// placeholder the width of a link needs one more line. The word count is
// found rather than written down: the paragraph must fill its line whatever
// the font measures.
func packedDropHarness(t *testing.T) (*dropHarness, string) {
	t.Helper()
	for n := 6; n < 80; n++ {
		source := strings.Repeat("alpha ", n) + "\n\nfooter\n"
		h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
		l := h.e.unitAt(0)
		if l == nil || l.view == nil || len(l.view.layout.Lines()) == 0 {
			continue
		}
		lines := l.view.layout.Lines()
		free := l.w - lines[len(lines)-1].Rect.W
		if free > 4 && free < 60 {
			return h, source
		}
	}
	t.Fatal("no paragraph packed tightly enough to take another line")
	return nil, ""
}

// The settled gap is real layout: the words after the drop move right by the
// width of the link's label, and come back exactly when the pointer leaves.
func TestASettledDropPlaceholderMovesTheTextAfterIt(t *testing.T) {
	source := "alpha beta gamma delta\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	at := strings.Index(source, "beta")
	probe := strings.Index(source, "gamma")
	before, ok := h.e.caretRect(probe)
	if !ok {
		t.Fatalf("no caret geometry at %d before the drag", probe)
	}

	x, y := h.point(at)
	h.dragTo(x, y)
	h.tt.Frame()
	// The hover stage is still only paint: the line has not moved yet.
	if h.e.dropInline() != (inlineDrop{}) {
		t.Fatalf("the line was laid out for a gap before the pointer rested: %+v", h.e.dropInline())
	}
	settleDrop(t, h)

	if got := h.e.Source(); got != source {
		t.Fatalf("the placeholder changed the source: %q", got)
	}
	preview := h.e.linkPreview
	if preview.text != "Atlas Overview" {
		t.Fatalf("the placeholder's text is %q, want the link's label", preview.text)
	}
	band, ok := h.e.linkDropBand(preview)
	if !ok || len(band) != 1 {
		t.Fatalf("the settled placeholder laid out no band: %+v", band)
	}
	after, ok := h.e.caretRect(probe)
	if !ok {
		t.Fatalf("no caret geometry at %d with the placeholder", probe)
	}
	if shifted := after.X - before.X; abs(shifted-band[0].W) > 1 {
		t.Fatalf("the text after the drop moved %v, the placeholder is %v wide", shifted, band[0].W)
	}

	withdrawDrop(t, h, x)
	if got, ok := h.e.caretRect(probe); !ok || abs(got.X-before.X) > .01 {
		t.Fatalf("the text did not come back when the placeholder was withdrawn: %v, want %v", got.X, before.X)
	}
}

// A line already full when the pointer rests takes one more line for the
// link, and the blocks below it move down by exactly that line's height,
// until the placeholder is withdrawn.
func TestASettledDropPlaceholderWrapsTheParagraphAndPushesWhatFollows(t *testing.T) {
	h, source := packedDropHarness(t)
	l := h.e.unitAt(0)
	linesBefore := len(l.view.layout.Lines())
	footer := strings.Index(source, "footer")
	footerBefore := h.e.unitAt(footer)
	if footerBefore == nil {
		t.Fatalf("the document has no block below the paragraph")
	}
	yBefore := footerBefore.y
	at := len("alpha ")
	x, y := h.point(at)
	h.dragTo(x, y)
	h.tt.Frame()
	settleDrop(t, h)

	l = h.e.unitAt(at)
	if l == nil || l.view == nil {
		t.Fatalf("the paragraph has no view with a placeholder")
	}
	if linesAfter := len(l.view.layout.Lines()); linesAfter != linesBefore+1 {
		t.Fatalf("the paragraph has %d lines with the placeholder, want %d", linesAfter, linesBefore+1)
	}
	footerAfter := h.e.unitAt(footer)
	if footerAfter == nil {
		t.Fatalf("the block below the paragraph disappeared")
	}
	lineH := h.e.lk.size * h.e.lk.lh
	if moved := footerAfter.y - yBefore; abs(moved-lineH) > .6 {
		t.Fatalf("the block below moved %v, want one line's height %v", moved, lineH)
	}

	withdrawDrop(t, h, x)
	l = h.e.unitAt(at)
	if linesAfter := len(l.view.layout.Lines()); linesAfter != linesBefore {
		t.Fatalf("the paragraph kept %d lines after withdrawal, want %d", linesAfter, linesBefore)
	}
	if footerBack := h.e.unitAt(footer); footerBack == nil || abs(footerBack.y-yBefore) > .01 {
		t.Fatalf("the block below did not come back when the placeholder was withdrawn")
	}
}

// Releasing writes the link exactly where the placeholder kept its room, and
// the line lays out the same: the drop must not jump by a pixel.
func TestReleasingTheDropLeavesThePlaceholdersLayout(t *testing.T) {
	source := "alpha beta gamma delta\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	at := strings.Index(source, "beta")
	x, y := h.point(at)
	h.dragTo(x, y)
	h.tt.Frame()
	settleDrop(t, h)

	preview := h.e.linkPreview
	band, ok := h.e.linkDropBand(preview)
	if !ok {
		t.Fatalf("the settled placeholder laid out no band")
	}
	placeholder := h.e.unitAt(at)
	if placeholder == nil || placeholder.view == nil {
		t.Fatalf("the paragraph has no view with a placeholder")
	}
	linesBefore := placeholder.view.layout.Lines()

	h.tt.Release(x, y)
	h.tt.Frame()
	h.tt.Advance(16 * time.Millisecond)
	h.tt.Frame()

	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	written := h.e.Source()
	linkStart := strings.Index(written, link)
	if linkStart < 0 {
		t.Fatalf("the release wrote no link: %q", written)
	}
	l := h.e.unitAt(linkStart)
	if l == nil || l.view == nil {
		t.Fatalf("the link's line has no view")
	}
	linesAfter := l.view.layout.Lines()
	if len(linesAfter) != len(linesBefore) {
		t.Fatalf("the line has %d lines after the release, the placeholder had %d", len(linesAfter), len(linesBefore))
	}
	for i := range linesBefore {
		a, b := linesBefore[i], linesAfter[i]
		if abs(a.Rect.X-b.Rect.X) > 1 || abs(a.Rect.Y-b.Rect.Y) > 1 ||
			abs(a.Rect.W-b.Rect.W) > 1 || abs(a.Rect.H-b.Rect.H) > 1 {
			t.Fatalf("line %d moved on release: placeholder %+v, link %+v", i, a.Rect, b.Rect)
		}
	}
	// The link's own box is the box the placeholder painted.
	da, ok := l.view.disp.srcToDisp(linkStart - l.lineStart)
	if !ok {
		t.Fatalf("the link's first character has no display place")
	}
	dz, ok := l.view.disp.srcToDisp(linkStart + len(link) - l.lineStart)
	if !ok {
		t.Fatalf("the link's last character has no display place")
	}
	rects := l.view.layout.SelectionRects(ui.TextInputRange{Start: da, End: dz})
	if len(rects) != len(band) {
		t.Fatalf("the link paints %d boxes, the placeholder %d", len(rects), len(band))
	}
	for i := range rects {
		linkBox := rects[i]
		linkBox.X += l.x + l.view.tx
		linkBox.Y += l.y + l.view.ty
		if abs(linkBox.X-band[i].X) > 1 || abs(linkBox.Y-band[i].Y) > 1 ||
			abs(linkBox.W-band[i].W) > 1 || abs(linkBox.H-band[i].H) > 1 {
			t.Fatalf("the link's box %+v is not the placeholder's %+v", linkBox, band[i])
		}
	}
	if !h.e.Undo() || h.e.Source() != source {
		t.Fatalf("the drop is not one undo step: %q", h.e.Source())
	}
}

// The placeholder is display only: the source, the caret and a composition
// are the document's own, and the caret's stop at the drop is before the
// room the placeholder keeps.
func TestTheDropPlaceholderDoesNotEnterTheDocument(t *testing.T) {
	source := "alpha beta gamma delta\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	at := strings.Index(source, "beta")
	x, y := h.point(at)
	h.dragTo(x, y)
	h.tt.Frame()
	settleDrop(t, h)

	if got := h.e.Source(); got != source {
		t.Fatalf("the placeholder changed the source: %q", got)
	}
	band, ok := h.e.linkDropBand(h.e.linkPreview)
	if !ok || len(band) == 0 {
		t.Fatalf("the settled placeholder laid out no band")
	}
	if got := h.e.hitTest(band[0].X+band[0].W/2, band[0].Y+band[0].H/2); got != at {
		t.Fatalf("a point in the placeholder hit offset %d, want the drop %d", got, at)
	}

	// A caret at the drop sits before the placeholder's room; one character
	// further along sits after it.
	h.e.setCaret(at, false)
	if r, ok := h.e.caretRect(at); !ok || abs(r.X-band[0].X) > 1 {
		t.Fatalf("the caret at the drop is %v, the placeholder starts at %v", r.X, band[0].X)
	}
	h.e.setCaret(at+1, false)
	if r, ok := h.e.caretRect(at + 1); !ok || r.X < band[0].X+band[0].W-1 {
		t.Fatalf("the caret after the drop is %v, inside the placeholder ending at %v", r.X, band[0].X+band[0].W)
	}

	// A selection across the drop is the source's range, not the label's.
	h.e.Select(at, at+len("beta"))
	if got, want := h.e.SelectedText(), source[at:at+len("beta")]; got != want {
		t.Fatalf("the selection is %q, want the source's %q", got, want)
	}

	// A composition at the drop is drawn once and still leaves the source
	// alone: the placeholder is no editable text. The editor must be focused
	// for a view to show a composition, as a text field is when it is typed
	// into.
	h.e.Focus()
	h.tt.Frame()
	h.e.setCaret(at, false)
	h.e.imeClient.SetMarkedText(nil, "qq", ui.TextInputRange{Start: 2, End: 2})
	h.tt.Frame()
	if got := h.e.Source(); got != source {
		t.Fatalf("the composition changed the source: %q", got)
	}
	if got := h.e.compositionText(); got != "qq" {
		t.Fatalf("the composition is %q, want it marked", got)
	}
	drawn := 0
	for _, l := range h.e.leaves {
		if l.view == nil {
			continue
		}
		for _, p := range l.view.disp.pieces {
			if p.kind == pDeco && p.text == "qq" {
				drawn++
			}
		}
	}
	if drawn != 1 {
		t.Fatalf("the composition is drawn %d times, want once", drawn)
	}
	h.e.clearComposition()
	h.tt.Frame()
	if got := h.e.Source(); got != source {
		t.Fatalf("clearing the composition changed the source: %q", got)
	}
}

// dropHarness is an editor with somewhere to drag a note from.
type dropHarness struct {
	t  *testing.T
	e  *Editor
	tt *ui.Tester
}

func newDropHarness(t *testing.T, src string, opts Options) *dropHarness {
	t.Helper()
	return newDropHarnessFrom(t, src, opts,
		dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"}, "tree")
}

// newDropHarnessFrom is the harness with the value the fake source row
// carries, so a test can drag the exact item a real surface hands a zone.
func newDropHarnessFrom(t *testing.T, src string, opts Options, item dnd.Item, from string) *dropHarness {
	t.Helper()
	h := &dropHarness{t: t}
	h.e = New(src, editorTestOptions(opts))
	h.tt = ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			dnd.Carries(ui.Box().Style(s.Height(24), s.Width(s.Fill)).Label("dragger"), item, from)
			h.e.View().Style(s.Grow(1))
		})
	}, 900, 600)
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func (h *dropHarness) source() string { return h.e.Source() }

// point is where a source offset is in the window, a little inside its line.
func (h *dropHarness) point(off int) (float32, float32) {
	h.t.Helper()
	rect, ok := h.e.caretRect(off)
	if !ok {
		h.t.Fatalf("no caret geometry at offset %d", off)
	}
	return h.e.elemRect.X + rect.X + 2, h.e.elemRect.Y + rect.Y + rect.H/2
}

// gutter is a point left of the text the block at off starts with: the strip
// of a block where a drop means the whole block, not a character of it.
func (h *dropHarness) gutter(off int) (float32, float32) {
	h.t.Helper()
	l := h.e.leafAt(off)
	if l == nil {
		h.t.Fatalf("no block at offset %d", off)
	}
	rect, ok := h.e.caretRect(l.start)
	if !ok {
		h.t.Fatalf("no caret geometry at the start of the block at %d", off)
	}
	return h.e.elemRect.X + rect.X - 8, h.e.elemRect.Y + rect.Y + rect.H/2
}

// dragTo presses the drag source and moves onto x, y, as a pointer does.
func (h *dropHarness) dragTo(x, y float32) {
	h.t.Helper()
	src, ok := h.tt.Find("dragger")
	if !ok {
		h.t.Fatal("the drag source is missing")
	}
	fromX, fromY := src.X+20, src.Y+10
	h.tt.Press(fromX, fromY)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		h.tt.Move(fromX+(x-fromX)*f, fromY+(y-fromY)*f)
	}
}

const (
	tableDoc = "| Name | Value |\n| --- | --- |\n| Alpha | one |\n"
	// cellEnd is the end of the body cell's text, where a drop reads best.
	cellEnd = len("| Name | Value |\n| --- | --- |\n| Alpha")
)

func TestDroppingANoteWritesALinkInACell(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	if !h.e.OffsetInCell(cellEnd) {
		t.Fatalf("offset %d is not in a cell; the fixture changed", cellEnd)
	}
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset < 0 {
		t.Fatalf("no drop preview at %v,%v, a cell ends at offset %d", x, y, cellEnd)
	}
	if !h.e.OffsetInCell(h.e.linkPreview.offset) {
		t.Fatalf("the preview points at %d, outside every cell", h.e.linkPreview.offset)
	}

	h.tt.Release(x, y)
	h.tt.Frame()

	after := h.source()
	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	at := strings.Index(after, link)
	if at < 0 {
		t.Fatalf("the drop wrote no link: %q", after)
	}
	if !h.e.OffsetInCell(at) && !h.e.OffsetInCell(at+len(link)) {
		t.Fatalf("the link landed at %d, outside the cell: %q", at, after)
	}
	if want := "| Name | Value |\n| --- | --- |\n| Alpha"; !strings.HasPrefix(after, want) {
		t.Fatalf("the table structure changed: %q", after)
	}
	if !h.e.Undo() || h.source() != tableDoc {
		t.Fatalf("the drop is not one undo step: %q", h.source())
	}
}

const (
	proseDoc = "first paragraph\n\nsecond paragraph\n"
	fenceDoc = "before\n\n```go\ncode here\n```\n\nafter\n"
	metaDoc  = "---\ntitle: note\n---\n\nbody\n"
)

func TestDroppingANoteWritesALinkBlockOnAParagraph(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16, Wikilinks: true})
	end := len("first paragraph")
	x, y := h.gutter(end)
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if preview.offset < 0 {
		t.Fatalf("no drop preview on a paragraph at %v,%v", x, y)
	}
	if preview.offset != end {
		t.Fatalf("the preview points at %d, want the end of the first paragraph %d", preview.offset, end)
	}
	if preview.rect.H <= 0 || preview.rect.W <= 0 {
		t.Fatalf("the block preview has no line box: %+v", preview)
	}

	h.tt.Release(x, y)
	h.tt.Frame()

	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	want := "first paragraph\n\n" + link + "\n\nsecond paragraph\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop wrote %q, want %q", got, want)
	}
	if got, want := h.e.Caret(), strings.Index(want, link)+len(link); got != want {
		t.Fatalf("the caret is at %d, want %d, after the link", got, want)
	}
	// The preview marked the line the link really took, not a line near it.
	linkStart := strings.Index(want, link)
	l := h.e.leafAt(linkStart + 1)
	if l == nil {
		t.Fatalf("the link's line has no block to compare the preview with")
	}
	if abs(l.y-preview.rect.Y) > .5 {
		t.Fatalf("the preview marked y %v, the link's line is at %v", preview.rect.Y, l.y)
	}
	if !h.e.Undo() || h.source() != proseDoc {
		t.Fatalf("the drop is not one undo step: %q", h.source())
	}
}

func TestADropInsideACodeFenceIsIllegal(t *testing.T) {
	h := newDropHarness(t, fenceDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(strings.Index(fenceDoc, "code here") + 4)
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("a code fence offered a drop at %d", h.e.linkPreview.offset)
	}
	// A refused drop shows no preview. The not-allowed cursor is set on the
	// document surface, but a press freezes the toolkit's hover at the drag
	// source, so the headless tester cannot read it during the drag.
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != fenceDoc {
		t.Fatalf("a drop inside a code fence wrote %q", got)
	}
}

// A fence without its closing line runs to the end of the source: the line
// below its last one is still code, and a block written there would be code.
func TestADropBelowAnUnclosedFenceIsIllegal(t *testing.T) {
	source := "before\n\n```\ncode\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(len(source))
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("an unclosed fence offered a drop at %d", h.e.linkPreview.offset)
	}
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != source {
		t.Fatalf("a drop below an unclosed fence wrote %q", got)
	}
}

func TestADropOnTheFrontmatterIsIllegal(t *testing.T) {
	h := newDropHarness(t, metaDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(strings.Index(metaDoc, "title") + 2)
	h.dragTo(x, y)
	h.tt.Frame()

	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("the frontmatter offered a drop at %d", h.e.linkPreview.offset)
	}
	// As with the fence: no preview is the headless half of the refusal.
	h.tt.Release(x, y)
	h.tt.Frame()
	if got := h.source(); got != metaDoc {
		t.Fatalf("a drop on the frontmatter wrote %q", got)
	}
}

func TestTheDropPreviewOpensAGapAfterThePointerRests(t *testing.T) {
	h := newDropHarness(t, proseDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(len("first paragraph"))
	h.dragTo(x, y)
	h.tt.Frame()

	// The frame the pointer stops in is the caret: a place, not yet room.
	if h.e.linkPreview.open != 0 {
		t.Fatalf("the gap opened before the pointer rested: %v", h.e.linkPreview.open)
	}
	if h.e.linkPreview.width <= 0 || h.e.linkPreview.rect.H <= 0 {
		t.Fatalf("the caret preview has no geometry: %+v", h.e.linkPreview)
	}

	h.tt.Advance(linkDropDwell + linkDropOpenFor/2)
	if open := h.e.linkPreview.open; open <= 0 || open >= 1 {
		t.Fatalf("half way through the opening the gap is %v, want between 0 and 1", open)
	}
	h.tt.Advance(linkDropOpenFor)
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("after resting the gap is %v, want 1", open)
	}
	if width := h.e.linkPreview.width; width <= 2 {
		t.Fatalf("the opened gap is %v wide, no wider than a caret", width)
	}

	// Moving to another block returns the preview to a caret there, and the
	// drag is still in flight: letting go still writes.
	x2, y2 := h.point(len("first paragraph\n\nsecond paragraph"))
	h.tt.Move(x2, y2)
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 0 {
		t.Fatalf("after the pointer moved the gap stayed open at %v", open)
	}
	if at := h.e.linkPreview.offset; at != len("first paragraph\n\nsecond paragraph") {
		t.Fatalf("after moving the preview points at %d, want the end of the second block", at)
	}
	h.tt.Release(x2, y2)
	h.tt.Frame()
	if !strings.Contains(h.source(), "[[Projects/Atlas/Overview|Atlas Overview]]") {
		t.Fatalf("the drop after moving wrote nothing: %q", h.source())
	}
}

// The preview is painted, not only computed: the gap is the thing the user
// reads to judge where a link lands.
func TestTheDropPreviewPaintsItsGap(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()
	preview := h.e.linkPreview
	if preview.offset < 0 || preview.rect.H <= 0 {
		t.Fatalf("no preview to paint: %+v", preview)
	}
	pixelX := int(h.e.elemRect.X + preview.rect.X + 2)
	pixelY := int(h.e.elemRect.Y + preview.rect.Y + preview.rect.H/2)
	closed := h.tt.Image().RGBAAt(pixelX, pixelY)

	h.tt.Advance(linkDropDwell + linkDropOpenFor)
	// Advance stops at the last display refresh before its end; the frame
	// that lands on the deadline is the one that shows the gap fully open.
	h.tt.Frame()
	if open := h.e.linkPreview.open; open != 1 {
		t.Fatalf("the gap did not open: %v", open)
	}
	opened := h.tt.Image().RGBAAt(pixelX, pixelY)
	if distance := channelDistance(closed, opened); distance < 6 {
		t.Fatalf("the open gap paints %v, the closed one %v: distance %d", opened, closed, distance)
	}
}

// channelDistance is how far two colors are apart, summed over the channels.
func channelDistance(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B)) + absInt(int(a.A)-int(b.A))
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func TestTheDropPreviewEndsWithTheDrag(t *testing.T) {
	h := newDropHarness(t, tableDoc, Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset < 0 {
		t.Fatal("no preview while the drag is in flight")
	}
	h.tt.Release(x, y)
	h.tt.Frame()
	h.tt.Advance(2 * time.Second)
	if h.e.linkPreview.offset >= 0 {
		t.Fatalf("the preview survived the drop: %+v", h.e.linkPreview)
	}
}

func TestMarkdownPreferenceWritesAMarkdownLink(t *testing.T) {
	h := newDropHarness(t, tableDoc,
		Options{FontSize: 16, Wikilinks: false, AssetRoot: "/vault", CurrentPath: "/vault/Notes/Current.md"})
	x, y := h.point(cellEnd)
	h.dragTo(x, y)
	h.tt.Release(x, y)
	h.tt.Frame()
	want := "[Atlas Overview](../Projects/Atlas/Overview.md)"
	if got := h.source(); !strings.Contains(got, want) {
		t.Fatalf("markdown drop = %q, want a link %q", got, want)
	}
}

func TestLinkDropTextFollowsThePreference(t *testing.T) {
	e := New("", editorTestOptions(Options{
		Wikilinks: true, AssetRoot: "/vault", CurrentPath: "/vault/Notes/Current.md",
	}))
	item := dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"}
	if got, want := e.linkDropText(item), "[[Projects/Atlas/Overview|Atlas Overview]]"; got != want {
		t.Fatalf("wiki link = %q, want %q", got, want)
	}
	opts := e.Options()
	opts.Wikilinks = false
	e.SetOptions(opts)
	if got, want := e.linkDropText(item), "[Atlas Overview](../Projects/Atlas/Overview.md)"; got != want {
		t.Fatalf("markdown link = %q, want %q", got, want)
	}
	image := dnd.Item{Kind: dnd.File, ID: "Attachments/flow chart.webp", Label: "flow chart"}
	if got, want := e.linkDropText(image), "![flow chart](<../Attachments/flow chart.webp>)"; got != want {
		t.Fatalf("markdown image = %q, want %q", got, want)
	}
	if got := e.linkDropText(dnd.Item{Kind: dnd.Folder, ID: "Projects"}); got != "" {
		t.Fatalf("a folder wrote %q", got)
	}
}

// The zone takes the value a real source hands it, not a bare item: a
// dnd.Carried built by dnd.Carries, with the surface it left, and writes the
// link linkfmt makes of it.
func TestADraggedCarriedNoteReachesTheEditorZone(t *testing.T) {
	h := newDropHarnessFrom(t, proseDoc, Options{FontSize: 16, Wikilinks: true},
		dnd.Item{Kind: dnd.Note, ID: "Notes/Target.md", Label: "Target"}, "tree")
	x, y := h.gutter(len("first paragraph\n\nsecond paragraph"))
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset < 0 {
		t.Fatalf("the carried note found no place at %v,%v", x, y)
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "first paragraph\n\nsecond paragraph\n\n[[Notes/Target]]\n"
	if got := h.source(); got != want {
		t.Fatalf("the carried note wrote %q, want %q", got, want)
	}
}

// A list is one block, not a stack of paragraphs: the link goes after all of
// it, so the drop cannot split the list in two.
func TestALinkDroppedOnAListGoesAfterTheWholeList(t *testing.T) {
	source := "- one\n- two\n\npara\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.gutter(len("- one"))
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset != len("- one\n- two") {
		t.Fatalf("the preview points at %d, want the end of the list %d",
			h.e.linkPreview.offset, len("- one\n- two"))
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "- one\n- two\n\n[[Projects/Atlas/Overview|Atlas Overview]]\n\npara\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop on a list wrote %q, want %q", got, want)
	}
}

// Two blocks can sit on neighbouring lines, as a heading and its paragraph do.
// The link's own blank line after it keeps the next block separate.
func TestALinkDroppedBetweenAdjacentBlocksStaysItsOwnBlock(t *testing.T) {
	source := "# Heading\ntext right after\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	x, y := h.gutter(len("# Heading"))
	h.dragTo(x, y)
	h.tt.Frame()
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "# Heading\n\n[[Projects/Atlas/Overview|Atlas Overview]]\n\ntext right after\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop between adjacent blocks wrote %q, want %q", got, want)
	}
}

func TestALinkDroppedOnAnEmptyDocumentIsTheDocument(t *testing.T) {
	h := newDropHarness(t, "", Options{FontSize: 16, Wikilinks: true})
	x, y := h.point(0)
	h.dragTo(x, y)
	h.tt.Frame()
	if h.e.linkPreview.offset < 0 {
		t.Fatalf("an empty document offered no place at %v,%v", x, y)
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	want := "[[Projects/Atlas/Overview|Atlas Overview]]"
	if got := h.source(); got != want {
		t.Fatalf("the drop on an empty document wrote %q, want %q", got, want)
	}
}

// A line of text takes the link where the pointer is: the caret picks the
// character it follows, and the link joins the line rather than a new block.
func TestDroppingANoteWritesALinkBetweenWords(t *testing.T) {
	source := "first paragraph\n\nsecond paragraph\n"
	h := newDropHarness(t, source, Options{FontSize: 16, Wikilinks: true})
	at := strings.Index(source, "second") + len("second")
	x, y := h.point(at)
	h.dragTo(x, y)
	h.tt.Frame()

	preview := h.e.linkPreview
	if preview.offset != at {
		t.Fatalf("the inline preview points at %d, want %d", preview.offset, at)
	}
	if preview.rect.W > 3 {
		t.Fatalf("the inline preview is a block's box: %+v", preview.rect)
	}
	h.tt.Release(x, y)
	h.tt.Frame()

	link := "[[Projects/Atlas/Overview|Atlas Overview]]"
	want := "first paragraph\n\nsecond" + link + " paragraph\n"
	if got := h.source(); got != want {
		t.Fatalf("the drop wrote %q, want %q", got, want)
	}
	if got, want := h.e.Caret(), at+len(link); got != want {
		t.Fatalf("the caret is at %d, want %d, after the link", got, want)
	}
	if !h.e.Undo() || h.source() != source {
		t.Fatalf("the drop is not one undo step: %q", h.source())
	}
}

const linkStyleFixture = "[网页](https://example.test) [[found|有效]] [[missing|失效]] [[pending|未知]]"

func TestExternalLinkIconStaysOutsideSourceMapping(t *testing.T) {
	const src = "前文 [网页](https://example.test) [文件](note.md) [标题](#section) [邮件](mailto:a@example.test) 后文 [[note|内链]]"
	h := newHarness(t, src)
	h.caretAt(0)
	l := h.e.leaves[0]
	if externalMarks(l.view.disp) != 1 {
		t.Fatalf("external link has no inline mark: %q", l.view.disp.text)
	}
	from, to := strings.Index(src, "[网页]"), strings.Index(src, ")")+1
	iconCount, iconAt := 0, -1
	for _, p := range l.view.disp.pieces {
		if p.obj != nil && p.obj.linkMark {
			iconCount++
			if p.kind != pDeco || p.s0 != p.s1 {
				t.Fatalf("external icon occupies source bytes: %+v", p)
			}
			iconAt = p.d0
			rects := l.view.layout.SelectionRects(ui.TextInputRange{Start: p.d0, End: p.d1})
			if len(rects) == 0 || rects[0].W <= 0 {
				t.Fatal("external icon has no inline layout geometry")
			}
			img := h.tt.Image()
			inked := 0
			for py := int(l.y + l.view.ty + rects[0].Y); py < int(l.y+l.view.ty+rects[0].Y+rects[0].H); py++ {
				for px := int(l.x + l.view.tx + rects[0].X); px < int(l.x+l.view.tx+rects[0].X+rects[0].W); px++ {
					if pixel := img.RGBAAt(px, py); !sameRGB(pixel, ui.LightTheme().Background) {
						inked++
					}
				}
			}
			if inked == 0 {
				t.Fatal("external icon has no rendered pixels in its inline geometry")
			}
			if p.span.Underline || p.span.DottedUnderline {
				t.Fatalf("external mark inherited the label's underline: %+v", p.span)
			}
		}
	}
	if iconCount != 1 {
		t.Fatalf("external icon count=%d, want one", iconCount)
	}
	if got := l.view.disp.dispToSrc(iconAt, false) + l.lineStart; got != to {
		t.Fatalf("icon maps to byte %d, want adjacent source boundary %d", got, to)
	}
	if got := externalMarks(l.view.disp); got != 1 {
		t.Fatalf("relative, heading, mailto or wiki links received an external mark: %q", l.view.disp.text)
	}
	h.shot("link-external-icon")
	h.e.setSessionSelection(from, to)
	h.frame()
	if externalMarks(h.e.leaves[0].view.disp) != 0 {
		t.Fatalf("source-expanded link retained its mark: %q", h.e.leaves[0].view.disp.text)
	}
	if got, want := h.e.SelectedText(), src[from:to]; got != want {
		t.Fatalf("selection=%q, want source bytes %q", got, want)
	}
	if !h.e.Copy() {
		t.Fatal("copy failed")
	}
	if got, _ := h.clip.Read(transfer.Text); string(got) != src[from:to] {
		t.Fatalf("copied=%q, want only source bytes %q", got, src[from:to])
	}
	if h.e.Source() != src {
		t.Fatalf("decoration changed source: %q", h.e.Source())
	}
}

func TestWikiLinkResolverDistinguishesValidInvalidAndUnknown(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, linkStyleFixture)
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() { h.e.View().Style(s.Grow(1)) })
			}, 1000, 700)
			opts := h.e.Options()
			opts.LinkRevision = 1
			opts.ResolveWikiLink = func(_, target string) inlineui.LinkTargetState {
				switch target {
				case "found":
					return inlineui.LinkTargetValid
				case "missing":
					return inlineui.LinkTargetInvalid
				default:
					return inlineui.LinkTargetUnknown
				}
			}
			h.e.SetOptions(opts)
			h.frame()
			valid := linkStyleAt(t, h.e, strings.Index(h.e.Source(), "有效"))
			invalid := linkStyleAt(t, h.e, strings.Index(h.e.Source(), "失效"))
			unknown := linkStyleAt(t, h.e, strings.Index(h.e.Source(), "未知"))
			want := markdownui.InlineLinkColorFor(h.e.lk.accent, dark)
			if valid.Color != want || valid.Underline || valid.DottedUnderline {
				t.Fatalf("valid wiki style=%+v, want link ink and no rest underline %v", valid, want)
			}
			if !invalid.DottedUnderline || !invalid.Underline || invalid.Color == want {
				t.Fatalf("invalid wiki style=%+v, want subdued dotted link", invalid)
			}
			if unknown.Color != want || unknown.Underline || unknown.DottedUnderline {
				t.Fatalf("unknown wiki state was treated as invalid: %+v", unknown)
			}
			h.shot("link-states-" + name)

			// A changed index revision must rebuild cached link styling even
			// when the source and target text are unchanged.
			state := inlineui.LinkTargetInvalid
			opts = h.e.Options()
			opts.LinkRevision++
			opts.ResolveWikiLink = func(_, _ string) inlineui.LinkTargetState { return state }
			h.e.SetOptions(opts)
			h.frame()
			if got := linkStyleAt(t, h.e, strings.Index(h.e.Source(), "有效")); !got.DottedUnderline {
				t.Fatalf("updated resolver state stayed cached: %+v", got)
			}
			state = inlineui.LinkTargetValid
			opts = h.e.Options()
			opts.LinkContext = "another-note.md"
			opts.ResolveWikiLink = func(_, _ string) inlineui.LinkTargetState { return state }
			h.e.SetOptions(opts)
			h.frame()
			if got := linkStyleAt(t, h.e, strings.Index(h.e.Source(), "有效")); got.DottedUnderline {
				t.Fatalf("resolver context change left stale link style: %+v", got)
			}
			opts = h.e.Options()
			opts.LinkRevision++
			opts.ResolveWikiLink = nil
			h.e.SetOptions(opts)
			h.frame()
			if got := linkStyleAt(t, h.e, strings.Index(h.e.Source(), "失效")); got.DottedUnderline {
				t.Fatalf("nil resolver was treated as invalid: %+v", got)
			}
		})
	}
}

func TestLinkHoverHighlightsOnlyCurrentLink(t *testing.T) {
	const src = "[first](https://same.test) and [second](https://same.test)   tail"
	h := newHarness(t, src)
	// The caret must not sit in either link: a caret inside a link is a hover
	// of its own, which the test below covers.
	h.caretAt(len(src))
	first := strings.Index(src, "first")
	second := strings.Index(src, "second")
	if got := linkStyleAt(t, h.e, first); got.Color == (s.Color{}) {
		t.Fatal("first link has no style")
	}
	x, y := pointForSource(t, h.e, first+2)
	beforeSource, beforeAnchor, beforeCaret := h.e.Source(), h.e.Session.Selection().Anchor, h.e.Caret()
	beforeLines := h.e.leaves[0].view.layout.Lines()
	h.e.hover(x, y)
	h.frame()
	settleLinkHover(h)
	if h.e.Source() != beforeSource || h.e.Session.Selection().Anchor != beforeAnchor || h.e.Caret() != beforeCaret {
		t.Fatalf("hover changed source or selection: source=%q anchor=%d caret=%d", h.e.Source(), h.e.Session.Selection().Anchor, h.e.Caret())
	}
	if after := h.e.leaves[0].view.layout.Lines(); !reflect.DeepEqual(after, beforeLines) {
		t.Fatalf("hover changed link geometry: before=%v after=%v", beforeLines, after)
	}
	firstStyle := linkStyleAt(t, h.e, first)
	secondStyle := linkStyleAt(t, h.e, second)
	if firstStyle.Color == secondStyle.Color {
		t.Fatalf("hover did not distinguish the pointed link: first=%+v second=%+v", firstStyle, secondStyle)
	}
	baseColor := markdownui.InlineLinkColorFor(h.e.lk.accent, h.e.lk.dark)
	x, y = pointForSource(t, h.e, second+2)
	h.e.hover(x, y)
	h.frame()
	settleLinkHover(h)
	if h.e.Source() != beforeSource || h.e.Session.Selection().Anchor != beforeAnchor || h.e.Caret() != beforeCaret {
		t.Fatalf("moving hover changed source or selection: source=%q anchor=%d caret=%d", h.e.Source(), h.e.Session.Selection().Anchor, h.e.Caret())
	}
	if after := h.e.leaves[0].view.layout.Lines(); !reflect.DeepEqual(after, beforeLines) {
		t.Fatalf("moving hover changed link geometry: before=%v after=%v", beforeLines, after)
	}
	if a, b := linkStyleAt(t, h.e, first), linkStyleAt(t, h.e, second); a.Color != baseColor || b.Color == baseColor || a.Color == b.Color {
		t.Fatalf("moving hover between equal-URL links did not move the highlight: first=%+v second=%+v", a, b)
	}
	h.shot("link-hover-first")
	h.e.hover(980, 680)
	h.frame()
	settleLinkHover(h)
	if a, b := linkStyleAt(t, h.e, first), linkStyleAt(t, h.e, second); a.Color != b.Color {
		t.Fatalf("link hover did not clear after leaving: first=%+v second=%+v", a, b)
	}
	x, y = pointForSource(t, h.e, strings.Index(src, "   tail")+1)
	h.e.hover(x, y)
	h.frame()
	settleLinkHover(h)
	if a, b := linkStyleAt(t, h.e, first), linkStyleAt(t, h.e, second); a.Color != b.Color {
		t.Fatalf("link hover remained active in trailing paragraph whitespace: first=%+v second=%+v", a, b)
	}
}

func TestLinkHoverPreservesUpstreamSoftWrapCaret(t *testing.T) {
	src := strings.Repeat("Long prose keeps a stable visual column across wraps. ", 5) + "[target](https://example.test)"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 280
	h.e.SetOptions(opts)
	h.frame()
	l := h.e.leafAt(0)
	lines := l.view.layout.Lines()
	if len(lines) < 2 {
		t.Fatal("fixture did not wrap")
	}
	off := l.view.disp.dispToSrc(lines[0].End, false) + l.lineStart
	_ = h.e.Session.SetSelection(editormodel.Selection{Anchor: off, Head: off})
	h.e.upstream = true
	h.frame()
	before, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("upstream caret has no geometry")
	}
	beforeLines := l.view.layout.Lines()
	x, y := pointForSource(t, h.e, strings.Index(src, "target")+2)
	anchor, caret := h.e.Session.Selection().Anchor, h.e.Caret()
	h.e.hover(x, y)
	h.frame()
	after, ok := h.e.caretRect(off)
	if !ok || after != before {
		t.Fatalf("hover moved soft-wrap caret geometry: off=%d upstream=%v before=%+v after=%+v lines=%v/%v ok=%v", off, h.e.upstream, before, after, beforeLines, h.e.leafAt(0).view.layout.Lines(), ok)
	}
	if !h.e.upstream || h.e.Session.Selection().Anchor != anchor || h.e.Caret() != caret || h.e.Source() != src {
		t.Fatalf("hover changed editing state: upstream=%v anchor=%d caret=%d", h.e.upstream, h.e.Session.Selection().Anchor, h.e.Caret())
	}
}

func TestLinkHoverRemainsReadableInDarkTheme(t *testing.T) {
	const src = "[link](https://example.test)"
	h := newHarness(t, src)
	theme := ui.DarkTheme()
	h.tt = ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() { h.e.View().Style(s.Grow(1)) })
	}, 1000, 700)
	h.frame()
	x, y := pointForSource(t, h.e, strings.Index(src, "link")+1)
	h.e.hover(x, y)
	h.frame()
	settleLinkHover(h)
	sp := linkStyleAt(t, h.e, strings.Index(src, "link"))
	if sp.Color == markdownui.InlineLinkColorFor(h.e.lk.accent, true) {
		t.Fatal("dark-theme link hover did not change the current link")
	}
	if contrast := contrastOn(sp.Color, s.Transparent, theme.Background); contrast < 4.5 {
		t.Fatalf("dark-theme hovered link contrast %.2f is too low", contrast)
	}
}

// settleLinkHover advances the editor's 150 ms link lift to its end.
func settleLinkHover(h *harness) {
	for i := 0; i < 12; i++ {
		h.tt.Advance(20 * time.Millisecond)
		h.frame()
	}
}

// externalMarks counts painted external marks in a display.
func externalMarks(d display) int {
	n := 0
	for _, p := range d.pieces {
		if p.obj != nil && p.obj.linkMark {
			n++
		}
	}
	return n
}

func linkStyleAt(t *testing.T, e *Editor, off int) ui.Span {
	t.Helper()
	l := e.leafAt(off)
	for _, p := range l.view.disp.pieces {
		if p.kind == pText && p.s0+l.lineStart <= off && off < p.s1+l.lineStart {
			return p.span
		}
	}
	t.Fatalf("no text style at source byte %d", off)
	return ui.Span{}
}

func pointForSource(t *testing.T, e *Editor, off int) (float32, float32) {
	t.Helper()
	l := e.leafAt(off)
	d, ok := l.view.disp.srcToDisp(off - l.lineStart)
	if !ok {
		t.Fatalf("source offset %d has no display position", off)
	}
	rects := l.view.layout.SelectionRects(ui.TextInputRange{Start: d, End: d + 1})
	if len(rects) == 0 {
		t.Fatalf("source offset %d has no hit rectangle", off)
	}
	r := rects[0]
	return l.x + l.view.tx + r.X + r.W/2, l.y + l.view.ty + r.Y + r.H/2
}

func TestCaretInsideALinkIsItsHover(t *testing.T) {
	const src = "[one](note.md)   tail"
	h := newHarness(t, src)
	h.caretAt(len(src))
	h.frame()
	settleLinkHover(h)
	base := linkStyleAt(t, h.e, strings.Index(src, "one"))
	if base.Underline {
		t.Fatalf("internal link at rest is underlined: %+v", base)
	}
	// The caret in the label is the reader standing in the link: it takes the
	// hover ink and underline, with no pointer involved.
	h.caretAt(strings.Index(src, "one") + 1)
	h.frame()
	settleLinkHover(h)
	inside := linkStyleAt(t, h.e, strings.Index(src, "one"))
	if inside.Color == base.Color || !inside.Underline {
		t.Fatalf("caret in link = %+v, want hover ink and underline", inside)
	}
	// Leaving the link lowers it again.
	h.caretAt(len(src))
	h.frame()
	settleLinkHover(h)
	if after := linkStyleAt(t, h.e, strings.Index(src, "one")); after.Color != base.Color || after.Underline {
		t.Fatalf("caret left link = %+v, want rest ink", after)
	}
}
