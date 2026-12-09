package editor

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/blockactions"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestTableSourceActionIsTheSharedButton: a table's source control is the
// shared 24 DIP block action, not a glyph: the registered code-xml mark in the
// family's paper plate, inside the table's own top-right corner — inset from
// its top and right edges, clear of the column handles and the add-column
// button.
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
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the table's source action is missing; texts=%v", h.tt.Texts())
	}
	if !rectNear(action, ui.Rect{X: action.X, Y: action.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("source action = %.1f×%.1f, want the %v DIP button", action.W, action.H, actionbutton.DefaultSize)
	}
	inset := blockactions.DefaultPadding
	tableLeft := h.e.elemRect.X + tbl.x
	tableTop := h.e.elemRect.Y - h.e.scroll.Y + tbl.y
	tableWidth := tableViewportWidth(tbl)
	tableRight := tableLeft + tableWidth
	tableBox := ui.Rect{X: tableLeft, Y: tableTop, W: tableWidth, H: tbl.h}
	want := ui.Rect{X: tableRight - inset - actionbutton.DefaultSize, Y: tableTop + inset, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}
	if !rectNear(action, want) {
		t.Fatalf("source action = %+v, want %+v (table box %+v)", action, want, tableBox)
	}
	// The control never leaves the table: all four edges are inside its box,
	// and none of it stands above the top border.
	if !rectInside(action, tableBox) || action.Y < tableTop {
		t.Fatalf("source action = %+v, want it inside the table box %+v", action, tableBox)
	}
	// The top column handles are 20×14 handles over each column, 18 DIPs above
	// the border; the add-column button starts six DIPs before the right edge.
	// The row's inset leaves the button between them.
	for col := 0; col+1 < len(tbl.geom.colX); col++ {
		left := max(tbl.x, tbl.x-tbl.horizontal.Offset+tbl.geom.colX[col])
		right := min(tbl.x+tableWidth, tbl.x-tbl.horizontal.Offset+tbl.geom.colX[col+1])
		if right <= left {
			continue
		}
		handle := ui.Rect{X: h.e.elemRect.X + (left+right)/2 - 10, Y: tableTop - 18, W: 20, H: 14}
		if rectsOverlap(action, handle) {
			t.Fatalf("source action %+v covers the column handle %+v", action, handle)
		}
	}
	if plus := (ui.Rect{X: tableRight - 6, Y: tableTop, W: 24, H: tbl.h}); rectsOverlap(action, plus) {
		t.Fatalf("source action %+v covers the add-column button %+v", action, plus)
	}

	img := h.tt.Image()
	page := rgbaAt(img, 900, 600)
	// The table is on paper, so the plate is the page's paper at 72 %: a flat
	// chip whose fill is the page it sits on.
	wantFill := theme.Paper(false).Alpha(actionbutton.FillOpacity).Over(page)
	fill := rgbaAt(img, int(math.Round(float64(action.X)))+4, int(math.Round(float64(action.Y+action.H/2))))
	if fill != wantFill {
		t.Fatalf("source action fill = %+v, want the paper plate %+v over the page", fill, wantFill)
	}
	extreme, inked, coverage := markInk(img, action, icons.SourceMark(), wantFill)
	wantInk := theme.SidebarIcon(false).Over(wantFill)
	if abs8(extreme.R, wantInk.R) > 12 || abs8(extreme.G, wantInk.G) > 12 || abs8(extreme.B, wantInk.B) > 12 {
		t.Fatalf("fullest glyph pixel = %+v, want the icon ink %+v", extreme, wantInk)
	}
	if inked < coverage/2 {
		t.Fatalf("%d inked pixels, want at least half the code-xml asset's %d", inked, coverage)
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
	action, ok = h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the source view has no source action; texts=%v", h.tt.Texts())
	}
	// The source lines take the table's place, so the control stays inside
	// their box too instead of riding above them.
	sourceBox := ui.Rect{
		X: h.e.elemRect.X + l.x,
		Y: h.e.elemRect.Y - h.e.scroll.Y + l.y,
		W: l.w, H: l.h,
	}
	if !rectInside(action, sourceBox) {
		t.Fatalf("source-view action = %+v, want it inside the source box %+v", action, sourceBox)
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
	source, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the picture's source action is missing; texts=%v", h.tt.Texts())
	}
	if !rectNear(source, ui.Rect{X: source.X, Y: source.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("source action = %.1f×%.1f, want the %v DIP button", source.W, source.H, actionbutton.DefaultSize)
	}
	controls := 0
	for _, text := range h.tt.Texts() {
		if text == i18n.EditorSourceAction() {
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
	// A page that starts near the top leaves no strip above the picture:
	// only the on-screen part of the old chip's box can be checked.
	if chip.Y < 0 {
		chip.H += chip.Y
		chip.Y = 0
	}
	if ink(h, chip) {
		t.Fatal("the old </> chip is still painted above the picture")
	}
}

// rectInside reports whether inner lies within outer, edges included.
func rectInside(inner, outer ui.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}

// rectsOverlap reports whether two boxes share any area.
func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// TestTableSourceActionIsOnThePaperPlate: the table's row sits on the page,
// so its plate is paper, not a material that samples the backdrop. In dark
// the plate is the raised dark paper the family uses on every block.
func TestTableSourceActionIsOnThePaperPlate(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| a | b |"
	h := newHarness(t, src)
	h.tt.SetDark(true)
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
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the table's source action is missing; texts=%v", h.tt.Texts())
	}
	img := h.tt.Image()
	x := int(math.Round(float64(action.X)))
	y := int(math.Round(float64(action.Y + action.H/2)))
	backdrop := rgbaAt(img, x-4, y)
	got := rgbaAt(img, x+4, y)
	paper := theme.Paper(true).Mix(ui.RGB(255, 255, 255), actionbutton.DarkPaperLift)
	want := paper.Alpha(actionbutton.FillOpacity).Over(backdrop)
	for _, channel := range [][2]uint8{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}} {
		if diff := int(channel[0]) - int(channel[1]); diff < -2 || diff > 2 {
			t.Fatalf("source action fill = %+v, want the raised dark paper at 72%% %+v", got, want)
		}
	}
}
