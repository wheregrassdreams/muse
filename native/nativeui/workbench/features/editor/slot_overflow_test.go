package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// rawSourceScrollHarness opens a table whose first row is rowWords words long,
// in a 600-wide column, then shows its Markdown source.
func rawSourceScrollHarness(t *testing.T, rowWords int) (h *harness, raw *leaf, beforeAfterY float32, afterAt int) {
	t.Helper()
	long := strings.Repeat("word ", rowWords)
	src := "before\n\n| head | other |\n| --- | --- |\n| " + long + " | b |\n| short | row |\n\nafter the table\n\nlast line"
	h = newHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 600
	h.e.SetOptions(opts)
	h.frame()
	h.frame()
	if h.e.colW > 700 {
		t.Fatalf("the fixture's column is %.0f wide, want about 600", h.e.colW)
	}
	tableAt := strings.Index(src, "| head")
	table := h.e.leafAt(tableAt)
	if table == nil || table.kind != kTable {
		t.Fatalf("the fixture did not start with a table: %+v", table)
	}
	afterAt = strings.Index(src, "after the table")
	beforeAfterY = h.e.leafAt(afterAt).y
	h.e.toggleSource(table)
	h.frame()
	h.frame()
	raw = rawTableLeaf(h, tableAt)
	if raw == nil || raw.kind != kRaw || !h.e.tableSourceOpen(raw) {
		t.Fatalf("the table did not open as raw source: %+v", raw)
	}
	return h, raw, beforeAfterY, afterAt
}

// rawLineBand is the window band a raw source line is painted in.
func rawLineBand(h *harness, raw *leaf, i int) (top, bottom float32) {
	lines := raw.view.layout.Lines()
	if i >= len(lines) || i < 0 {
		return 0, 0
	}
	y := h.e.elemRect.Y + raw.y + raw.view.ty + lines[i].Rect.Y
	return y, y + lines[i].Rect.H
}

// inkRightmost is the rightmost dark pixel of a window band: where the last
// glyph of a line ends. The slot's surface is light, so the source text is the
// dark thing in it; the slot's own rounded edge is light too and does not count.
func inkRightmost(img *image.RGBA, x0, x1 int, top, bottom int) int {
	right := -1
	for y := max(top, img.Bounds().Min.Y); y < min(bottom, img.Bounds().Max.Y); y++ {
		for x := max(x0, img.Bounds().Min.X); x < min(x1, img.Bounds().Max.X); x++ {
			c := rgbaAt(img, x, y)
			if int(c.R)+int(c.G)+int(c.B) < 3*140 {
				right = max(right, x)
			}
		}
	}
	return right
}

func TestRawTableSourceKeepsOneLinePerSourceLine(t *testing.T) {
	h, raw, beforeAfterY, afterAt := rawSourceScrollHarness(t, 80)
	lines := raw.view.layout.Lines()
	source := raw.codeLines()
	if len(source) < 4 {
		t.Fatalf("the fixture's source has %d lines, want a header, a rule and two rows", len(source))
	}
	if len(lines) != len(source) {
		t.Fatalf("the raw source wrapped: %d laid out lines for %d source lines", len(lines), len(source))
	}
	// The long row is wider than the column, so the slot has room to scroll.
	if got, box := blockContentWidth(raw), blockViewport(raw); got <= box.W {
		t.Fatalf("the raw source is not wider than its slot: %.0f in %.0f", got, box.W)
	}
	// The slot hugs the lines it holds, not the wrapped count or the grid.
	slot := h.e.tableSourceSlot(raw, raw.view)
	pad := h.e.lk.size * slotPaddingEm
	if want := raw.view.h + 2*pad; abs(slot.H-want) > .5 {
		t.Fatalf("the raw slot is %.1f tall, want the %d lines' %.1f", slot.H, len(lines), want)
	}
	if after := h.e.leafAt(afterAt).y; after != beforeAfterY {
		t.Fatalf("opening the raw source moved the block below it: %v -> %v", beforeAfterY, after)
	}
}

func TestRawTableSourceIsClippedAtTheSlotEdge(t *testing.T) {
	h, raw, _, _ := rawSourceScrollHarness(t, 80)
	slot := h.e.painterBox(h.e.tableSourceSlot(raw, raw.view))
	top, bottom := rawLineBand(h, raw, 2) // the long row
	img := h.tt.Image()
	mid := int((top + bottom) / 2)
	if mid <= 0 || mid >= 700 {
		t.Fatalf("the long row is not in view: band %.0f..%.0f", top, bottom)
	}
	// The page stays page just beyond the slot: the long line is cut at the
	// slot's right edge rather than drawn into the margin.
	page := rgbaAt(img, int(h.e.elemRect.X)+4, mid)
	for x := int(slot.X+slot.W) + 3; x < int(slot.X+slot.W)+12; x++ {
		if got := rgbaAt(img, x, mid); got != page {
			t.Fatalf("the raw source paints past its slot at x=%d: %+v, page %+v (slot %+v)", x, got, page, slot)
		}
	}
	// And inside the slot the long row is text, not wrapped into the next
	// row's band: the band holds ink beyond the column's middle.
	if inkRightmost(img, int(slot.X), int(slot.X+slot.W), int(top), int(bottom)) < int(slot.X+slot.W/2) {
		t.Fatalf("the long row does not reach across the slot: slot %+v band %.0f..%.0f", slot, top, bottom)
	}
}

func TestRawTableSourceScrollsAcrossWithTheWheel(t *testing.T) {
	h, raw, beforeAfterY, afterAt := rawSourceScrollHarness(t, 80)
	last := len(raw.codeLines()) - 1
	top, bottom := rawLineBand(h, raw, last)
	slot := h.e.painterBox(h.e.tableSourceSlot(raw, raw.view))
	before := inkRightmost(h.tt.Image(), int(slot.X), int(slot.X+slot.W), int(top), int(bottom))
	// A caret inside the block, not on its edge: the block boundary belongs
	// to the table's own caret, which does not scroll with the raw lines.
	caretAt := raw.codeLines()[0].off + len(raw.codeLines()[0].text) + 1
	caretBefore, ok := h.e.caretRect(caretAt)
	if !ok {
		t.Fatal("the raw source has no caret")
	}

	scrolled := h.e.scrollBlock(ui.InputEvent{Kind: ui.InputScroll, X: raw.x + 10, Y: raw.y + 10, DX: 40})
	h.frame()
	if !scrolled {
		t.Fatal("the wheel over the raw source did not scroll it across")
	}
	if got := raw.horizontal.Offset; abs(got-40) > .5 {
		t.Fatalf("the raw source's content offset = %.1f, want 40", got)
	}
	caretAfter, _ := h.e.caretRect(caretAt)
	if got := caretBefore.X - caretAfter.X; abs(got-40) > .5 {
		t.Fatalf("the caret moved %.1f across, want 40", got)
	}
	after := inkRightmost(h.tt.Image(), int(slot.X), int(slot.X+slot.W), int(top), int(bottom))
	if got := float32(before - after); abs(got-40) > 2 {
		t.Fatalf("the last raw line moved %.1f px across, want 40 (ink %d -> %d)", got, before, after)
	}
	// Scrolling the source across is not a vertical reflow.
	if after := h.e.leafAt(afterAt).y; after != beforeAfterY {
		t.Fatalf("scrolling the raw source moved the block below it: %v -> %v", beforeAfterY, after)
	}
}

func TestRawTableSourceCaretStillLandsInItsLines(t *testing.T) {
	h, raw, _, _ := rawSourceScrollHarness(t, 80)
	long := raw.codeLines()[2]
	top, bottom := rawLineBand(h, raw, 2)
	x := h.e.elemRect.X + raw.x + 6
	y := (top + bottom) / 2
	h.tt.ClickAt(x, y)
	h.frame()
	got := h.e.Caret()
	if got < long.off || got > long.off+len(long.text) {
		t.Fatalf("a click in the raw source landed at %d, outside line %d..%d", got, long.off, long.off+len(long.text))
	}
	// A selection over the line reads the source it shows.
	h.e.setSessionSelection(long.off, long.off+7)
	h.frame()
	if got, want := h.e.SelectedText(), long.text[:7]; got != want {
		t.Fatalf("selecting inside the raw source gave %q, want %q", got, want)
	}
}

func TestAPictureSlotStillWrapsAndDoesNotScroll(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	leaf := h.e.leafAt(imageAt)
	if got := h.e.slotOverflow(leaf); got != SlotWrap {
		t.Fatalf("the picture slot asks for overflow %v, want SlotWrap", got)
	}
	if got, box := blockContentWidth(leaf), blockViewport(leaf); got != box.W {
		t.Fatalf("the picture slot's content is %.0f wide in a %.0f slot: it would scroll", got, box.W)
	}
	if h.e.tableSourceOpen(leaf) {
		t.Fatal("a picture leaf reads as an open table source")
	}
}
