package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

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
