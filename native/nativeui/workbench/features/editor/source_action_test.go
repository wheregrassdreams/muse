package editor

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/actionbutton"
	"muse/theme"
)

// TestTableSourceActionIsTheSharedButton: a table's source control is the
// shared 30 DIP block action, not a glyph: the code-xml icon in the token's
// translucent paper, at the table's outer top-right corner — above the header
// row, past the right edge, clear of the column handles.
func TestTableSourceActionIsTheSharedButton(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| a | b |"
	h := newHarness(t, src)
	h.frame()
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	if tbl == nil {
		t.Fatal("the source made no table")
	}
	h.tt.Move(h.e.colX+40, tbl.y+20-h.e.scroll.Y)
	h.frame()
	action, ok := h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatalf("the table's source action is missing; texts=%v", h.tt.Texts())
	}
	if !rectNear(action, ui.Rect{X: action.X, Y: action.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("source action = %.1f×%.1f, want the %v DIP button", action.W, action.H, actionbutton.DefaultSize)
	}
	tableTop := h.e.elemRect.Y - h.e.scroll.Y + tbl.y
	tableRight := h.e.elemRect.X + tbl.x + tableViewportWidth(tbl)
	want := ui.Rect{X: tableRight + 6, Y: tableTop - actionbutton.DefaultSize, W: 30, H: 30}
	if !rectNear(action, want) {
		t.Fatalf("source action = %+v, want %+v (table top-right %v,%v)", action, want, tableRight, tableTop)
	}
	if action.Y+action.H > tableTop+0.01 {
		t.Fatalf("source action ends at %.1f, overlapping the header row at %.1f", action.Y+action.H, tableTop)
	}
	if action.X < tableRight {
		t.Fatalf("source action starts at %.1f, inside the column handles ending at %.1f", action.X, tableRight)
	}

	img := h.tt.Image()
	page := rgbaAt(img, 900, 600)
	paper := theme.Paper(false)
	blend := func(fg, bg uint8) uint8 {
		return uint8(float32(fg)*actionbutton.FillOpacity + float32(bg)*(1-actionbutton.FillOpacity) + .5)
	}
	wantFill := ui.RGB(blend(paper.R, page.R), blend(paper.G, page.G), blend(paper.B, page.B))
	fill := rgbaAt(img, int(math.Round(float64(action.X)))+5, int(math.Round(float64(action.Y+action.H/2))))
	if fill != wantFill {
		t.Fatalf("source action fill = %+v, want the translucent paper %+v over the page", fill, wantFill)
	}
	matched, solid := iconInkMatch(img, action, "code-xml")
	if solid == 0 {
		t.Fatal("the code-xml icon has no coverage")
	}
	if matched*10 < solid*9 {
		t.Fatalf("%d of %d solid code-xml pixels are inked, want at least 90%%", matched, solid)
	}

	// The click shows the table as its Markdown, keeps the caret, and the same
	// row on the source view puts it back.
	caret := h.e.Caret()
	h.tt.ClickAt(action.X+action.W/2, action.Y+action.H/2)
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the source action moved the caret: %d -> %d", caret, h.e.Caret())
	}
	l := h.e.leafAt(h.e.Caret())
	if l == nil || l.kind != kRaw || l.view == nil || !strings.Contains(l.view.disp.text, "| --- |") {
		t.Fatalf("the source action did not show the table's source: %+v", l)
	}
	if h.e.Source() != src {
		t.Fatalf("showing the source changed it: %q", h.e.Source())
	}
	action, ok = h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatalf("the source view has no source action; texts=%v", h.tt.Texts())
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
		t.Fatal("the source action did not draw the table again")
	}
}

// TestAPictureDropsTheOldChip: a picture's source control is the action row's
// button on the picture; the old `</>` chip above it is gone, so the picture
// offers exactly one source control.
func TestAPictureDropsTheOldChip(t *testing.T) {
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, color.RGBA{R: 90, G: 120, B: 150, A: 255}))
	hoverPicture(h, hit)
	source, ok := h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatalf("the picture's source action is missing; texts=%v", h.tt.Texts())
	}
	if !rectNear(source, ui.Rect{X: source.X, Y: source.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("source action = %.1f×%.1f, want the %v DIP button", source.W, source.H, actionbutton.DefaultSize)
	}
	controls := 0
	for _, text := range h.tt.Texts() {
		if text == locales.EditorSourceAction() {
			controls++
		}
	}
	if controls != 1 {
		t.Fatalf("the picture shows %d source controls, want the action row's one", controls)
	}
	// Where the old chip rode, above the picture's top-right corner, the page
	// now shows through: no plate, border, or `</>` text.
	box := pictureWindowBox(h, hit)
	chipH := h.e.lk.size * 1.5
	chipW := chipH * 1.7
	// The chip's last two DIPs covered the picture's edge, so only the strip
	// above the picture must stay clear of its plate and border.
	chip := ui.Rect{X: box.X + box.W - chipW - 2, Y: box.Y - chipH + 2, W: chipW, H: chipH - 2}
	if ink(h, chip) {
		t.Fatal("the old </> chip is still painted above the picture")
	}
}
