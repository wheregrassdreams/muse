package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// tableSourceHarness opens a document with a table and returns the table's
// source offset.
func tableSourceHarness(t *testing.T) (*harness, int) {
	t.Helper()
	src := "before\n\n| 甲 | 乙 |\n| --- | --- |\n| 丙 | 丁 |\n\nafter"
	h := newHarness(t, src)
	h.frame()
	h.frame()
	return h, strings.Index(src, "| 甲")
}

func rawTableLeaf(h *harness, lineStart int) *leaf {
	for _, l := range h.e.leaves {
		if l.lineStart == lineStart {
			return l
		}
	}
	return nil
}

func TestTableSourceWearsTheSlot(t *testing.T) {
	h, tableAt := tableSourceHarness(t)
	table := h.e.leafAt(tableAt)
	if table == nil || table.kind != kTable {
		t.Fatalf("the document does not start with a table: %+v", table)
	}
	afterAt := strings.Index(h.e.Source(), "after")
	beforeAfterY := h.e.leafAt(afterAt).y

	h.e.toggleSource(table)
	h.frame()
	h.frame()
	raw := rawTableLeaf(h, tableAt)
	if raw == nil || raw.kind != kRaw || !h.e.tableSourceOpen(raw) {
		t.Fatalf("the table did not open as raw source: %+v", raw)
	}
	slot := h.e.tableSourceSlot(raw, raw.view)
	if slot.W != h.e.colW || slot.X != h.e.colX {
		t.Fatalf("table source slot = %+v, want the text column %v..%v", slot, h.e.colX, h.e.colX+h.e.colW)
	}
	screen := screenBox(h, slot)
	// The top padding is left of the first raw line: the slot shows there.
	got := rgbaAt(h.tt.Image(), int(screen.X)+12, int(screen.Y)+4)
	if got != theme.Slot(false) {
		t.Fatalf("table source slot = %+v, want %+v (slot %+v)", got, theme.Slot(false), screen)
	}
	if after := h.e.leafAt(afterAt).y; after != beforeAfterY {
		t.Fatalf("opening the table source moved the block below it: %v -> %v", beforeAfterY, after)
	}

	h.e.toggleSource(raw)
	h.frame()
	h.frame()
	rendered := rawTableLeaf(h, tableAt)
	if rendered == nil || rendered.kind != kTable {
		t.Fatalf("the table did not return to its grid: %+v", rendered)
	}
	above := ui.Rect{
		X: h.e.colX,
		Y: rendered.y - h.e.lk.size*slotPaddingEm + 4,
		W: h.e.colW,
		H: 1,
	}
	aboveScreen := screenBox(h, above)
	img := h.tt.Image()
	got = rgbaAt(img, int(aboveScreen.X)+12, int(aboveScreen.Y))
	page := rgbaAt(img, int(aboveScreen.X+aboveScreen.W)-20, int(aboveScreen.Y))
	if got != page || got == theme.Slot(false) {
		t.Fatalf("the rendered table drew a slot above itself: %+v, want the page %+v", got, page)
	}
	if after := h.e.leafAt(afterAt).y; after != beforeAfterY {
		t.Fatalf("closing the table source moved the block below it: %v -> %v", beforeAfterY, after)
	}
}

// TestSelectedTableSourceWearsTheSelection pins that a selected raw table is a
// selected block: the slot takes the accent tint and the 1.5 DIP accent
// outline a selected picture gets, instead of losing the selection the moment
// the grid shows its source.
func TestSelectedTableSourceWearsTheSelection(t *testing.T) {
	h, tableAt := tableSourceHarness(t)
	table := h.e.leafAt(tableAt)
	h.e.toggleSource(table)
	h.frame()
	h.frame()
	raw := rawTableLeaf(h, tableAt)
	if raw == nil || !h.e.tableSourceOpen(raw) {
		t.Fatalf("the table did not open as raw source: %+v", raw)
	}
	h.e.selectBlock(raw)
	h.frame()
	h.frame()

	slot := h.e.tableSourceSlot(raw, raw.view)
	screen := screenBox(h, slot)
	img := h.tt.Image()
	// The slot's top padding is above the first raw line, so the tint there is
	// the slot fill and the selection, with no glyph in the way.
	fillX, fillY := int(screen.X)+12, int(screen.Y)+4
	gotFill := rgbaAt(img, fillX, fillY)
	wantFill := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(h.e.lk.dark))
	if !nearColor(gotFill, wantFill, 2) {
		t.Fatalf("selected table source fill = %+v, want %+v (slot %+v)", gotFill, wantFill, screen)
	}

	// The outline is stroked on the slot's own top edge, in front of the tint
	// it is drawn over, so the expected ink is the accent border over that
	// tint rather than over the bare slot.
	wantBorder := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), gotFill)
	midX := int(screen.X + screen.W/2)
	found := false
	for y := int(math.Round(float64(screen.Y))) - 2; y <= int(math.Round(float64(screen.Y)))+3; y++ {
		if nearColor(rgbaAt(img, midX, y), wantBorder, 6) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no accent outline on the selected table source's top edge (slot %+v, border %+v)", screen, wantBorder)
	}

	// Unselecting takes the tint back to the plain slot.
	h.e.selectedBlockSet = false
	h.frame()
	if got := rgbaAt(h.tt.Image(), fillX, fillY); got != theme.Slot(h.e.lk.dark) {
		t.Fatalf("unselected table source = %+v, want the slot %+v", got, theme.Slot(h.e.lk.dark))
	}
}
