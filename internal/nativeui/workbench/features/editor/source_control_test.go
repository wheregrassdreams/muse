package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// ink reports whether anything is painted inside r.
func ink(h *harness, r ui.Rect) bool {
	img := h.tt.Image()
	bg := img.RGBAAt(900, 600)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if img.RGBAAt(x, y) != bg {
				return true
			}
		}
	}
	return false
}

// TestASourceControlShowsABlockAsMarkdown: a block draws itself, and its
// source action at the top right corner — the shared action row's code-xml
// button — shows the Markdown it is written as: the table stops being cells
// and becomes the lines of its source, which is what the caret then edits.
func TestASourceControlShowsABlockAsMarkdown(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| a | b |"
	h := newHarness(t, src)
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	if tbl == nil {
		t.Fatal("the source made no table")
	}
	if _, ok := h.tt.Find(i18n.EditorSourceAction()); ok {
		t.Fatal("the control is drawn before the pointer is on the block")
	}
	// The pointer on the block shows its tools.
	h.tt.Move(h.e.colX+40, tbl.y+20-h.e.scroll.Y)
	h.frame()
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the control is not drawn while the pointer is on the block; texts=%v", h.tt.Texts())
	}
	// The control turns the block into its source.
	h.tt.ClickAt(action.X+action.W/2, action.Y+action.H/2)
	h.frame()
	l := h.e.leafAt(h.e.Caret())
	if l == nil || l.kind != kRaw || l.view == nil {
		t.Fatalf("the block is not its source: %+v", l)
	}
	if !strings.Contains(l.view.disp.text, "| --- |") {
		t.Fatalf("the source shows %q", l.view.disp.text)
	}
	for _, u := range h.e.units() {
		if u.table != nil {
			t.Fatal("the table's cells are still units while it shows its source")
		}
	}
	// And back again, from the row that stays on the source view.
	action, ok = h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatal("the source view has no source control")
	}
	h.tt.ClickAt(action.X+action.W/2, action.Y+action.H/2)
	h.frame()
	back := false
	for _, x := range h.e.leaves {
		if x.kind == kTable && x.tab != nil {
			back = true
		}
	}
	if !back {
		t.Fatal("the control did not draw the table again")
	}
}

// TestTheControlGoesWithThePointer: the tools belong to the block the
// pointer is on, and leave with it.
func TestTheControlGoesWithThePointer(t *testing.T) {
	h := newHarness(t, "前\n\n| 甲 | 乙 |\n| --- | --- |\n| a | b |\n\n后")
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	h.tt.Move(h.e.colX+40, tbl.y+20-h.e.scroll.Y)
	h.frame()
	if h.e.hoverBlock != tbl.lineStart {
		t.Fatalf("hoverBlock = %d, want the table at %d", h.e.hoverBlock, tbl.lineStart)
	}
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatal("the control is not drawn while the pointer is on the block")
	}
	h.tt.Move(h.e.colX+40, tbl.y+tbl.h+80-h.e.scroll.Y)
	h.frame()
	if h.e.hoverBlock != -1 {
		t.Fatalf("hoverBlock = %d, want none", h.e.hoverBlock)
	}
	if _, ok := h.tt.Find(i18n.EditorSourceAction()); ok {
		t.Fatal("the control stayed after the pointer left the block")
	}
	if ink(h, action) {
		t.Fatal("ink stayed where the control was after the pointer left the block")
	}
}

// TestABlockIsSelectedWhole: a block that draws as one thing is one unit of
// the source too — a triple click on a table or on a picture of its own
// takes its whole lines, markers and all, and the break that ends the last
// of them. Deleting it then takes the block, not half a row.
func TestABlockIsSelectedWhole(t *testing.T) {
	for _, src := range []string{
		"前\n\n| 甲 | 乙 |\n| --- | --- |\n| a | b |\n\n后",
		"前\n\n![图](a.png)\n\n后",
	} {
		h := newHarness(t, src)
		s, z := h.e.blockRangeAt(len("前\n\n") + 1)
		if !strings.HasSuffix(src[s:z], "\n") {
			t.Fatalf("%q: the block's range %d..%d is %q, without its last break", src, s, z, src[s:z])
		}
		h.e.Select(s, z)
		h.frame()
		h.key(0, ui.KeyBackspace)
		if got := h.e.Source(); got != "前\n\n\n后" {
			t.Fatalf("%q: deleting the block left %q", src, got)
		}
	}
}

// TestAPictureHasASourceControlToo: a picture of its own has the same
// control at its corner: it shows the tag it is written as, and draws the
// picture under it, until the control puts it back.
func TestAPictureHasASourceControlToo(t *testing.T) {
	h := newHarness(t, "前\n\n![图](a.png)\n\n后")
	var pic *leaf
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) {
			pic = l
		}
	}
	if pic == nil {
		t.Fatal("no picture block")
	}
	disp := func() string {
		for _, l := range h.e.leaves {
			if l.start == pic.start && l.view != nil {
				return l.view.disp.text
			}
		}
		return ""
	}
	if got := disp(); got != "￼" {
		t.Fatalf("the picture draws %q, want the object alone", got)
	}
	if !pressPictureTag(h) {
		t.Fatal("the drawing picture has no source control")
	}
	h.frame()
	if got := disp(); !strings.Contains(got, "![图](a.png)") {
		t.Fatalf("the control showed %q, want the tag", got)
	}
	if !pressPictureTag(h) {
		t.Fatal("the revealed picture has no way back")
	}
	h.frame()
	if got := disp(); got != "￼" {
		t.Fatalf("the control put back %q, want the picture again", got)
	}
}
