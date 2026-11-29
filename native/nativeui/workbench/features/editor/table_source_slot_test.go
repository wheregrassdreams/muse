package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/theme"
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
