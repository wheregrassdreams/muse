package editor

import (
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	"github.com/wheregrassdreams/tarn/i18n"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// differingClusters groups the pixels of area that differ from base, so a test
// can count dots on a plate instead of guessing where the painter put them.
func differingClusters(img *image.RGBA, area image.Rectangle, base color.RGBA) []image.Rectangle {
	var out []image.Rectangle
	seen := map[image.Point]bool{}
	inked := func(p image.Point) bool {
		if !p.In(area) {
			return false
		}
		c := img.RGBAAt(p.X, p.Y)
		diff := absDiff(int(c.R)-int(base.R)) + absDiff(int(c.G)-int(base.G)) + absDiff(int(c.B)-int(base.B))
		return diff > 60
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			start := image.Point{X: x, Y: y}
			if seen[start] || !inked(start) {
				continue
			}
			box := image.Rect(x, y, x+1, y+1)
			queue := []image.Point{start}
			seen[start] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				box = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for _, next := range []image.Point{
					{X: p.X - 1, Y: p.Y}, {X: p.X + 1, Y: p.Y},
					{X: p.X, Y: p.Y - 1}, {X: p.X, Y: p.Y + 1},
				} {
					if !seen[next] && inked(next) {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			out = append(out, box)
		}
	}
	return out
}

func absDiff(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// plateClusterCentres groups clusters by the whole-pixel centre of their axes,
// as subpixel antialiasing can nudge one dot's box but not its place.
func plateClusterCentres(cs []image.Rectangle) (columns, rows map[int]bool) {
	columns, rows = map[int]bool{}, map[int]bool{}
	for _, c := range cs {
		columns[int(math.Round(float64(c.Min.X+c.Max.X)/2))] = true
		rows[int(math.Round(float64(c.Min.Y+c.Max.Y)/2))] = true
	}
	return columns, rows
}

// TestCellMenuDrawsAKebabWhileHandlesKeepTheGrip: the small button at a
// cell's edge opens a menu, so it draws the three dots of a kebab, on the
// same 12×24 plate. A row or column handle still draws the six-dot grip,
// because that one really is a drag handle.
func TestCellMenuDrawsAKebabWhileHandlesKeepTheGrip(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| one | two |")
	h.frame()
	menu, ok := h.tt.Find(i18n.EditorTableCellAlignment(2, 1))
	if !ok {
		t.Fatalf("the cell menu is missing; texts=%v", h.tt.Texts())
	}
	if menu.W != 12 || menu.H != 24 {
		t.Fatalf("cell menu plate = %.0f×%.0f, want the 12×24 button", menu.W, menu.H)
	}
	h.tt.MoveTo(ui.Point{X: menu.X + menu.W/2, Y: menu.Y + menu.H/2})
	h.frame()
	menu, _ = h.tt.Find(i18n.EditorTableCellAlignment(2, 1))
	img := h.tt.Image()
	left, top := int(math.Round(float64(menu.X))), int(math.Round(float64(menu.Y)))
	area := image.Rect(left, top, left+12, top+24).Inset(2)
	wantPlate := theme.MarkdownColors(false).TableControlBackground
	plate := img.RGBAAt(int(math.Round(float64(menu.X+menu.W/2))), top+2)
	if plate != wantPlate {
		t.Fatalf("cell menu plate = %+v, want the table control background %+v", plate, wantPlate)
	}
	dots := differingClusters(img, area, plate)
	if len(dots) != 3 {
		t.Fatalf("cell menu = %d inked clusters, want the kebab's three dots: %+v", len(dots), dots)
	}
	columns, rows := plateClusterCentres(dots)
	if len(columns) != 1 || len(rows) != 3 {
		t.Fatalf("kebab grid = %d columns × %d rows, want 1 × 3: %+v", len(columns), len(rows), dots)
	}

	// A row handle keeps the six-dot grip: its 10×24 plate shows two columns
	// of three dots.
	row, ok := h.tt.Find(i18n.EditorSelectRow(1))
	if !ok {
		t.Fatalf("the first row handle is missing; texts=%v", h.tt.Texts())
	}
	h.tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	h.frame()
	row, _ = h.tt.Find(i18n.EditorSelectRow(1))
	img = h.tt.Image()
	cx, cy := row.X+row.W/2, row.Y+row.H/2
	rowPlate := image.Rect(int(math.Round(float64(cx-5))), int(math.Round(float64(cy-12))),
		int(math.Round(float64(cx+5))), int(math.Round(float64(cy+12))))
	rowDots := differingClusters(img, rowPlate, wantPlate)
	if len(rowDots) != 6 {
		t.Fatalf("row handle = %d inked clusters, want the six-dot grip: %+v", len(rowDots), rowDots)
	}
	columns, rows = plateClusterCentres(rowDots)
	if len(columns) != 2 || len(rows) != 3 {
		t.Fatalf("row grip grid = %d columns × %d rows, want 2 × 3: %+v", len(columns), len(rows), rowDots)
	}

	// A column handle does too: three columns of two dots on its 24×10 plate.
	column, ok := h.tt.Find(i18n.EditorSelectColumn(1))
	if !ok {
		t.Fatalf("the first column handle is missing; texts=%v", h.tt.Texts())
	}
	h.tt.MoveTo(ui.Point{X: column.X + column.W/2, Y: column.Y + column.H/2})
	h.frame()
	column, _ = h.tt.Find(i18n.EditorSelectColumn(1))
	img = h.tt.Image()
	cx, cy = column.X+column.W/2, column.Y+column.H/2
	columnPlate := image.Rect(int(math.Round(float64(cx-12))), int(math.Round(float64(cy-5))),
		int(math.Round(float64(cx+12))), int(math.Round(float64(cy+5))))
	columnDots := differingClusters(img, columnPlate, wantPlate)
	if len(columnDots) != 6 {
		t.Fatalf("column handle = %d inked clusters, want the six-dot grip: %+v", len(columnDots), columnDots)
	}
	columns, rows = plateClusterCentres(columnDots)
	if len(columns) != 3 || len(rows) != 2 {
		t.Fatalf("column grip grid = %d columns × %d rows, want 3 × 2: %+v", len(columns), len(rows), columnDots)
	}
}

// The table's add-row strip is an overlay under its last row, and it takes the
// release before the block drag's own drop zone does. A block let go just under
// a table has to move: while one is in the hand the page, not the chrome, takes
// the pointer.
func TestABlockDroppedJustBelowATableMoves(t *testing.T) {
	const src = "para text\n\n" + tableDoc
	h := newDropHarness(t, src, Options{FontSize: 16})
	table := documentTestTable(t, h.e)
	first := h.e.leafAt(0)
	if first == nil || first.lineStart != 0 {
		t.Fatal("the fixture lost its first paragraph")
	}
	box := hoverBlock(h, first.lineStart)
	// Eight DIP under the last row: inside the add-row control's band, which
	// used to take the pointer-up first.
	x := h.e.elemRect.X + table.x + 20
	y := h.e.elemRect.Y + table.y + table.h - h.e.scroll.Y() + 8
	pressGrip(h, box, x, y)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.tt.Frame()
	h.tt.Frame()

	want := tableDoc + "\npara text\n"
	if got := h.source(); got != want {
		t.Fatalf("a block dropped under the table wrote %q, want %q", got, want)
	}
	if !h.e.Undo() || h.source() != src {
		t.Fatalf("the move was not one undo step: %q", h.source())
	}
	if h.e.Undo() {
		t.Fatal("the move took more than one undo step")
	}
}

// With no block in the hand the table's own controls are back: the add-row
// strip under the last row still inserts a row.
func TestTheAddRowControlWorksAgainAfterABlockDrag(t *testing.T) {
	const src = "para text\n\n" + tableDoc
	h := newDropHarness(t, src, Options{FontSize: 16})
	table := documentTestTable(t, h.e)
	x := h.e.elemRect.X + table.x + 20
	y := h.e.elemRect.Y + table.y + table.h - h.e.scroll.Y() + 8

	// A block drag first, let go over the document, so the chrome was skipped
	// on that frame.
	first := h.e.leafAt(0)
	box := hoverBlock(h, first.lineStart)
	toX, toY := h.e.elemRect.X+h.e.colX+200, h.e.elemRect.Y+40
	pressGrip(h, box, toX, toY)
	h.tt.Release(ui.Point{X: toX, Y: toY})
	h.tt.Frame()
	h.tt.Frame()
	if h.e.blockDragLive() {
		t.Fatal("the block drag did not end")
	}

	before := h.source()
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.tt.Frame()
	if h.source() == before {
		t.Fatal("the add-row control did not insert a row once the drag was over")
	}
}

// testTableRegion builds a structural selection through the editor domain
// model, then projects it into the component's private adapter state.
func testTableRegion(leaf *leaf, anchorRow, anchorCol, focusRow, focusCol int, right bool) *tableSelection {
	if leaf == nil || leaf.tab == nil {
		return nil
	}
	region := (tablemodel.Grid{
		LineStart: leaf.lineStart,
		Rows:      len(leaf.tab.rows),
		Cols:      leaf.tab.cols(),
	}).Region(
		tablemodel.Cell{Row: anchorRow, Col: anchorCol},
		tablemodel.Cell{Row: focusRow, Col: focusCol},
		right,
	)
	if region == nil {
		return nil
	}
	return tableSelectionFromSnapshot(region)
}

const previewTableSource = "Before.\n\n" +
	"| Name | Value | Note |\n" +
	"| :--- | :---: | ---: |\n" +
	"| a \\| b | 1 |\n" +
	"| 中文 | 2 | a longer cell |\n" +
	"\nAfter.\n"

func snapshotOf(t *testing.T, h *harness, table *leaf) TableSnapshot {
	t.Helper()
	var got TableSnapshot
	var calls int
	opts := h.e.Options()
	opts.OnTablePreview = func(snapshot TableSnapshot) {
		got, calls = snapshot, calls+1
	}
	h.e.SetOptions(opts)
	if !h.e.previewTable(table.lineStart) {
		t.Fatal("previewTable reported no table")
	}
	if calls != 1 {
		t.Fatalf("OnTablePreview called %d times", calls)
	}
	return got
}

func TestTablePreviewSnapshotCopiesHeaderRaggedRowsAndAlignments(t *testing.T) {
	h := newHarness(t, previewTableSource)
	table := documentTestTable(t, h.e)
	snapshot := snapshotOf(t, h, table)
	if want := []string{"Name", "Value", "Note"}; !reflect.DeepEqual(snapshot.Cells[0], want) {
		t.Fatalf("header = %q, want %q", snapshot.Cells[0], want)
	}
	if snapshot.HeaderRows != 1 {
		t.Fatalf("header rows = %d, want 1", snapshot.HeaderRows)
	}
	if len(snapshot.Cells) != 3 {
		t.Fatalf("rows = %d, want header plus two body rows: %q", len(snapshot.Cells), snapshot.Cells)
	}
	if got := snapshot.Cells[1][0]; got != `a \| b` {
		t.Fatalf("escaped pipe cell = %q, want the source text", got)
	}
	if len(snapshot.Cells[1]) != 3 || snapshot.Cells[1][2] != "" {
		t.Fatalf("ragged row = %q, want three cells padded with an empty one", snapshot.Cells[1])
	}
	if got := snapshot.Cells[2][0]; got != "中文" {
		t.Fatalf("CJK cell = %q", got)
	}
	wantAlign := []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight}
	if !reflect.DeepEqual(snapshot.Alignments, wantAlign) {
		t.Fatalf("alignments = %v, want %v", snapshot.Alignments, wantAlign)
	}
	if snapshot.Rows() != 3 || snapshot.Columns() != 3 {
		t.Fatalf("snapshot shape = %d × %d", snapshot.Rows(), snapshot.Columns())
	}
}

func TestTablePreviewSnapshotIgnoresTheCaret(t *testing.T) {
	h := newHarness(t, previewTableSource)
	table := documentTestTable(t, h.e)
	inside := snapshotOf(t, h, table)

	h.caretAt(len(h.e.Source()))
	outside := snapshotOf(t, h, table)
	if !reflect.DeepEqual(inside, outside) {
		t.Fatalf("caret changed the snapshot:\n inside %q\n outside %q", inside.Cells, outside.Cells)
	}
}

func TestTablePreviewSnapshotIsDetachedFromLaterEdits(t *testing.T) {
	h := newHarness(t, previewTableSource)
	table := documentTestTable(t, h.e)
	snapshot := snapshotOf(t, h, table)
	before := snapshot.Cells[1][0]

	offset := strings.Index(h.e.Source(), `a \| b`)
	if offset < 0 {
		t.Fatal("escaped cell not found in the source")
	}
	h.caretAt(offset + 1)
	h.typ("X")
	h.frame()
	if !strings.Contains(h.e.Source(), "aX") {
		t.Fatalf("the test edit did not reach the source: %q", h.e.Source())
	}
	if got := snapshot.Cells[1][0]; got != before {
		t.Fatalf("snapshot cell changed after an edit: %q, want %q", got, before)
	}
	if got := snapshotOf(t, h, table).Cells[1][0]; got == before {
		t.Fatalf("a new snapshot still holds the old text %q", got)
	}
}

func TestTablePreviewOptionIgnoresNonTableLines(t *testing.T) {
	h := newHarness(t, previewTableSource)
	calls := 0
	opts := h.e.Options()
	opts.OnTablePreview = func(TableSnapshot) { calls++ }
	h.e.SetOptions(opts)
	if h.e.previewTable(0) {
		t.Fatal("previewTable accepted a paragraph line")
	}
	if calls != 0 {
		t.Fatalf("OnTablePreview called %d times for a paragraph", calls)
	}
}

func TestTablePreviewActionOpensTheWholeTableFromTheHoverRow(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| one | two |\n\nAfter.\n"
	h := newHarness(t, src)
	var got TableSnapshot
	opts := h.e.Options()
	opts.OnTablePreview = func(snapshot TableSnapshot) { got = snapshot }
	h.e.SetOptions(opts)
	h.frame()
	table := documentTestTable(t, h.e)
	h.tt.MoveTo(ui.Point{X: h.e.colX + 40, Y: table.y + 20 - h.e.scroll.Y()})
	h.frame()
	action, ok := h.tt.Find(i18n.EditorTablePreviewAction())
	if !ok {
		t.Fatalf("the table hover row has no preview action; texts=%v", h.tt.Texts())
	}
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	if len(got.Cells) != 2 || got.Cells[0][0] != "甲" || got.Cells[1][1] != "two" {
		t.Fatalf("preview snapshot = %q, want the header and body rows", got.Cells)
	}
	if h.e.Source() != src {
		t.Fatalf("previewing changed the source: %q", h.e.Source())
	}
}

// The editor keeps a canonical cell view; tablemodel.Selection is the wire
// value shared with commands and history. The codec must round-trip every
// shape without growing a second source of truth.
func TestTableSelectionViewRoundTripsEngineValue(t *testing.T) {
	cases := []*tableSelection{
		{lineStart: 10, anchorRow: 0, anchorCol: 0, focusRow: 0, focusCol: 0, cellRegion: true, axis: tableCells, right: true, origin: tablemodel.SelectionOriginText},
		{lineStart: 10, anchorRow: 1, anchorCol: 2, focusRow: 3, focusCol: 1, cellRegion: true, axis: tableCells, right: false, origin: tablemodel.SelectionOriginVisualText},
		{lineStart: 20, anchorRow: 2, focusRow: 4, axis: tableRows, activeRow: 4, right: true, origin: tablemodel.SelectionOriginTable},
		{lineStart: 20, anchorCol: 3, focusCol: 1, axis: tableColumns, activeRow: 2, right: false, origin: tablemodel.SelectionOriginTable},
		{lineStart: 20, anchorRow: 0, anchorCol: 0, focusRow: 5, focusCol: 3, cellRegion: true, axis: tableWhole, right: true, origin: tablemodel.SelectionOriginText},
	}
	for _, want := range cases {
		wire := tableSelectionSnapshot(want)
		if wire == nil {
			t.Fatalf("snapshot of %+v is nil", want)
		}
		got := tableSelectionFromSnapshot(wire)
		if got == nil {
			t.Fatalf("restore of %+v is nil", wire)
		}
		if got.lineStart != want.lineStart || got.cellRegion != want.cellRegion || got.axis != want.axis ||
			got.anchorRow != want.anchorRow || got.anchorCol != want.anchorCol ||
			got.focusRow != want.focusRow || got.focusCol != want.focusCol ||
			got.activeRow != want.activeRow || got.right != want.right || got.origin != want.origin {
			t.Fatalf("round trip %+v -> %+v", want, got)
		}
		if got.firstIndex() != want.firstIndex() || got.lastIndex() != want.lastIndex() ||
			got.anchorIndex() != want.anchorIndex() || got.activeIndex() != want.activeIndex() {
			t.Fatalf("derived bounds changed in round trip %+v -> %+v", want, got)
		}
	}
}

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
	h.e.selectedObject = nil
	h.frame()
	if got := rgbaAt(h.tt.Image(), fillX, fillY); got != theme.Slot(h.e.lk.dark) {
		t.Fatalf("unselected table source = %+v, want the slot %+v", got, theme.Slot(h.e.lk.dark))
	}
}

func TestCellAlignmentMenuTargetsDisplayedColumnAndKeepsTextSelection(t *testing.T) {
	const src = "| A | B | C |\n| --- | --- | --- |\n| one | two | three |\n\noutside selection"
	h := newHarness(t, src)
	e := h.e
	a := strings.Index(src, "outside")
	e.Select(a, a+len("outside"))
	h.frame()
	beforeScroll := e.scroll.Y()
	if err := h.tt.Click(i18n.EditorTableCellAlignment(2, 2)); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if err := h.tt.ChooseMenuItem("居中（此列）"); err != nil {
		t.Fatal(err)
	}
	h.frame()
	table := documentTestTable(t, e)
	if table.tab.align[1] != syntax.IncrementalAlignCenter || table.tab.align[0] != syntax.IncrementalAlignNone || table.tab.align[2] != syntax.IncrementalAlignNone {
		t.Fatalf("cell menu aligned the caret's table/column instead of its target: %v", table.tab.align)
	}
	if e.SelectedText() != "outside" || e.scroll.Y() != beforeScroll {
		t.Fatalf("cell alignment moved text selection or viewport: %q scroll=%v", e.SelectedText(), e.scroll.Y())
	}
	if !e.Undo() || e.Source() != src || e.SelectedText() != "outside" {
		t.Fatal("alignment did not undo as one source edit with the original selection")
	}
}

func TestColumnAlignmentPreservesForeignTableStructureThroughUndoRedo(t *testing.T) {
	const first = "| A | B |\n| ----- | ----- |\n| one | two |"
	const second = "| C | D |\n| --- | --- |\n| three | four |"
	const src = first + "\n\n" + second
	h := newHarness(t, src)
	e := h.e
	e.SetKeymap("vim")
	var tables []*leaf
	for _, l := range e.leaves {
		if l.kind == kTable {
			tables = append(tables, l)
		}
	}
	if len(tables) != 2 {
		t.Fatal("fixture must contain two tables")
	}
	e.vimController().SetMode(helix.ModeBlockVisual)
	e.selectTableAxis(tables[1], tableColumns, 1, 1, false)
	e.tableSelection.activeRow = 1
	selected := e.SelectedText()
	if _, err := e.tableUI().Dispatch(tableui.Action{
		Kind: tableui.AlignColumn, LineStart: tables[0].lineStart,
		Focus: tablemodel.Cell{Row: 0, Col: 0}, Alignment: tablemodel.AlignmentRight,
	}); err != nil {
		t.Fatalf("align first table column: %v", err)
	}
	updated := e.Source()
	check := func() {
		t.Helper()
		if s := e.tableSelection; s == nil || s.lineStart != strings.Index(e.Source(), "| C |") || s.axis != tableColumns || s.firstIndex() != 1 || s.lastIndex() != 1 || s.activeRow != 1 || e.SelectedText() != selected || e.vimController().Mode() != helix.ModeBlockVisual {
			t.Fatalf("formatting lost the foreign table's structural focus: %s", tableSelectionState(e))
		}
	}
	check()
	if !e.Undo() || e.Source() != src {
		t.Fatal("column alignment undo failed")
	}
	check()
	if !e.Redo() || e.Source() != updated {
		t.Fatal("column alignment redo failed")
	}
	check()
}

func TestTableChromeHoverAndHandlesKeepNativeSelection(t *testing.T) {
	const src = "|   |   |   |\n| --- | --- | --- |\n|   |   |   |\n|   |   |   |\n|   |   |   |\n\nafter"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 16})}
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 1000, 600)
			h.frame()
			h.focus()
			h.e.Select(len(src), len(src))
			h.frame()
			table := documentTestTable(t, h.e)
			h.shot("table-idle-" + name)
			beforeCaret := h.e.Caret()
			h.tt.MoveTo(ui.Point{X: table.x + table.geom.w - 2, Y: table.y + table.h/2})
			h.frame()
			h.shot("table-add-column-capsule-" + name)
			if h.e.Caret() != beforeCaret || h.e.Source() != src {
				t.Fatal("table control hover changed the caret or Markdown")
			}
			h.tt.MoveTo(ui.Point{X: table.x + table.geom.w/2, Y: table.y + table.h + 8})
			h.frame()
			h.shot("table-add-row-capsule-" + name)
			if err := h.tt.Click("选择第 2 行"); err != nil {
				t.Fatal(err)
			}
			h.frame()
			if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 {
				t.Fatalf("border handle did not create a native row selection: %s", tableSelectionState(h.e))
			}
			h.shot("table-selected-row-" + name)
			h.e.selectTableAxis(table, tableColumns, 1, 1, false)
			h.frame()
			h.shot("table-selected-column-" + name)
			if h.e.Source() != src {
				t.Fatal("row/column chrome wrote selection state into Markdown")
			}
		})
	}
}

func TestWrappedCellHoverUsesContainingRowAndOnlyExposedEdges(t *testing.T) {
	src := "above\n\n| Left | Middle | Right |\n| --- | --- | --- |\n| " + strings.Repeat("一行比较长的内容，用来观察换行。", 8) + " | code | 42 |\n| last | math | end |\n\n" + strings.Repeat("trailing paragraph\n\n", 24)
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 420
	h.e.SetOptions(opts)
	h.frame()
	table := documentTestTable(t, h.e)
	g := table.geom
	if len(table.tab.rows[1][0].view.layout.Lines()) < 3 {
		t.Fatalf("fixture must exercise a tall, wrapped body row: rows=%v cols=%v width=%v", g.rowY, g.colW, table.w)
	}
	h.e.scroll.ScrollTo(h.e.scroll.X(), table.y+g.rowY[1]-100)
	h.e.wantReveal = false
	h.frame()
	h.tt.MoveTo(ui.Point{X: 950, Y: 550})
	h.frame()
	rowCenter := table.y + (g.rowY[1]+g.rowY[2])/2 - h.e.scroll.Y()
	nextCenter := table.y + (g.rowY[2]+g.rowY[3])/2 - h.e.scroll.Y()
	x := int(table.x)
	baseRow := h.tt.Image().RGBAAt(x, int(rowCenter))
	baseNext := h.tt.Image().RGBAAt(x, int(nextCenter))
	for _, tc := range []struct {
		name             string
		row, col         int
		yFraction        float32
		wantRow, wantCol int
	}{
		{"wrapped first column lower half", 1, 0, .85, 1, -1},
		{"first row middle column", 0, 1, .5, -1, 1},
		{"top left corner", 0, 0, .5, 0, 0},
		{"interior wrapped cell", 1, 1, .85, -1, -1},
	} {
		// A wide table may expose only part of this column. Hover a real
		// visible fragment, rather than a point outside the block viewport.
		left := max(table.x, tableContentX(table)+g.colX[tc.col])
		right := min(table.x+tableViewportWidth(table), tableContentX(table)+g.colX[tc.col+1])
		if right <= left {
			t.Fatalf("%s: fixture column is completely outside the viewport", tc.name)
		}
		px := (left + right) / 2
		py := table.y + g.rowY[tc.row] + (g.rowY[tc.row+1]-g.rowY[tc.row])*tc.yFraction
		// The source action floats inside the table's corner, so leave the
		// table first: a move already over that button would keep the last
		// cell's pointer. Off the table, the button is gone and the move
		// reaches the cell before the button comes back over it.
		h.tt.MoveTo(ui.Point{X: 950, Y: 550})
		h.frame()
		h.tt.MoveTo(ui.Point{X: px, Y: py - h.e.scroll.Y()})
		h.frame()
		row, col := tableHoverAxes(table, h.e.pointerX, h.e.pointerY)
		if row != tc.wantRow || col != tc.wantCol {
			t.Fatalf("%s: hover axes=(%d,%d), want=(%d,%d), pointer=(%v,%v)", tc.name, row, col, tc.wantRow, tc.wantCol, h.e.pointerX, h.e.pointerY)
		}
		if tc.row == 1 && tc.col == 0 {
			if h.tt.Image().RGBAAt(x, int(rowCenter)) == baseRow || h.tt.Image().RGBAAt(x, int(nextCenter)) != baseNext {
				t.Fatal("wrapped-row hover marker was missing or painted on the next row")
			}
			h.shot("table-wrapped-first-column-hover")
		}
		if tc.row == 1 && tc.col == 1 {
			if h.tt.Image().RGBAAt(x, int(rowCenter)) != baseRow {
				t.Fatal("interior cell retained the left-edge hover marker")
			}
			h.shot("table-interior-cell-no-edge-hover")
		}
	}
	// The surface scrolls beneath a stationary pointer. No new mouse move
	// should be required to move the indicator to the newly hovered row.
	px := table.x + g.colW[0]/2
	py := table.y + g.rowY[1] + (g.rowY[2]-g.rowY[1])*.85
	h.tt.MoveTo(ui.Point{X: px, Y: py - h.e.scroll.Y()})
	h.frame()
	delta := (g.rowY[2]-g.rowY[1])*.15 + (g.rowY[3]-g.rowY[2])*.3
	h.e.scroll.ScrollTo(h.e.scroll.X(), h.e.scroll.Y()+delta)
	h.frame()
	h.frame()
	newNextCenter := table.y + (g.rowY[2]+g.rowY[3])/2 - h.e.scroll.Y()
	if h.tt.Image().RGBAAt(x, int(newNextCenter)) == baseNext {
		t.Fatal("stationary pointer retained a stale hover row after scrolling")
	}
	h.shot("table-stationary-pointer-after-scroll")
	h.tt.MoveTo(ui.Point{X: 1100, Y: 500})
	h.frame()
	if h.tt.Image().RGBAAt(x, int(newNextCenter)) != baseNext {
		t.Fatal("table hover indicator remained after the pointer left the editor")
	}
}

func TestMixedDocumentRangeProjectsOnlyTableIntersection(t *testing.T) {
	h := newHarness(t, documentTable)
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	end := blockEnd(h.e.Source(), table)
	firstCell := table.tab.rows[0][0]
	insideFirstCell := firstCell.start + len("左")
	lastRow := table.tab.rows[len(table.tab.rows)-1]
	lastCell := lastRow[len(lastRow)-1]
	source := h.e.Source()
	for _, tc := range []struct {
		name          string
		anchor, caret int
		wantRegion    bool
	}{
		{name: "enters from before", anchor: 0, caret: insideFirstCell, wantRegion: true},
		{name: "leaves after", anchor: insideFirstCell, caret: len(h.e.Source()), wantRegion: true},
		{name: "starts at table boundary", anchor: table.lineStart, caret: firstCell.start},
		{name: "ends at table boundary", anchor: lastCell.start, caret: end},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, offset := range []int{tc.anchor, tc.caret} {
				if offset < 0 || offset > len(source) || offset < len(source) && !utf8.RuneStart(source[offset]) {
					t.Fatalf("fixture offset %d is not a UTF-8 source boundary", offset)
				}
			}
			h.e.setSessionSelection(tc.anchor, tc.caret)
			selection := h.e.Session.Selection()
			if selection.Anchor != tc.anchor || selection.Head != tc.caret {
				t.Fatalf("fixture selection rejected: got [%d,%d), want [%d,%d)", selection.Anchor, selection.Head, tc.anchor, tc.caret)
			}
			h.e.tableSelection = nil
			h.e.tableBridge = nil
			got := h.e.tableStructureSelection(table)
			if tc.wantRegion && (got == nil || !got.cellRegion) {
				t.Fatalf("cross-boundary range did not become a cell region: %+v", got)
			}
			if !tc.wantRegion && got != nil {
				a, z := h.e.selection()
				t.Fatalf("ordinary range projected a partial table structure: %+v, range=[%d,%d)", got, a, z)
			}
			if tc.wantRegion {
				parts := h.e.selectionParts()
				found := false
				foundOuterText := false
				for _, part := range parts {
					found = found || part.structure != nil && part.structure.cellRegion
					foundOuterText = foundOuterText || part.structure == nil
				}
				if !found {
					t.Fatalf("mixed range did not split into an external text part and cell region: %+v", parts)
				}
				if tc.name == "enters from before" {
					if !foundOuterText {
						t.Fatalf("external text selection was lost: %+v", parts)
					}
					for _, row := range table.tab.rows {
						for _, cell := range row {
							if a, z := h.e.textSelectionForUnit(&leaf{table: table, start: cell.start, end: cell.end}); a != 0 || z != 0 {
								t.Fatalf("table text selection leaked beneath its structure mode: cell=[%d,%d) text=[%d,%d)", cell.start, cell.end, a, z)
							}
						}
					}
					if a, z := h.e.textSelectionForUnit(h.e.leaves[0]); a == z {
						t.Fatal("external paragraph did not retain its text selection")
					}
					h.shot("mixed-selection-cell-region-and-external-text")
				}
			}
		})
	}
	h.e.setSessionSelection(0, len(h.e.Source()))
	if got := h.e.tableStructureSelection(table); got == nil || got.axis != tableWhole {
		t.Fatalf("range containing complete table lost whole-table semantics: %+v (table [%d,%d))", got, table.lineStart, end)
	}
}

const documentTable = "before\n\n| 左对齐 | 居中 | 右对齐 |\n| :--- | :---: | ---: |\n| 甲 | `code` | 42 |\n| 双链 | $x^2$ | 注释 |\n\nafter"

func documentTestTable(t *testing.T, e *Editor) *leaf {
	t.Helper()
	e.layoutIfNeeded()
	for _, l := range e.leaves {
		if l.kind == kTable {
			return l
		}
	}
	t.Fatalf("no table in %q", e.Source())
	return nil
}

func TestCopyAllTableRowsPastesCompleteTable(t *testing.T) {
	for _, axis := range []tableAxis{tableRows, tableWhole, tableColumns} {
		t.Run(string(rune('0'+axis)), func(t *testing.T) {
			h := newHarness(t, documentTable)
			table := documentTestTable(t, h.e)
			last := len(table.tab.rows) - 1
			if axis == tableColumns {
				last = table.tab.cols() - 1
			}
			h.e.selectTableAxis(table, axis, 0, last, false)
			if !h.e.Copy() {
				t.Fatal("copy failed")
			}
			md, _ := h.clip.Read(transfer.Markdown)
			html, _ := h.clip.Read(transfer.HTML)
			if !strings.Contains(string(html), "<table>") {
				t.Fatalf("clipboard is not a table: %q", md)
			}
			dst := newHarness(t, "")
			dst.clip = h.clip
			dst.e.Paste(false)
			pasted := documentTestTable(t, dst.e)
			dst.shot("pasted-complete-table")
			if len(pasted.tab.rows) != len(table.tab.rows) || pasted.tab.cols() != table.tab.cols() {
				t.Fatalf("pasted dimensions differ: %q", dst.e.Source())
			}
			for c, align := range table.tab.align {
				if pasted.tab.align[c] != align {
					t.Fatalf("alignment lost in column %d: %q", c, dst.e.Source())
				}
			}
			// Replacing the same structural selection must not escape the
			// Markdown as if it were a single cell's text.
			h.e.Paste(false)
			if got := documentTestTable(t, h.e); len(got.tab.rows) != len(table.tab.rows) {
				t.Fatalf("structural paste replacement damaged table: %q", h.e.Source())
			}
		})
	}
}

func TestDocumentSelectionUsesTableStructure(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		h := newHarness(t, documentTable)
		table := documentTestTable(t, h.e)
		h.e.setSessionSelection(0, len(documentTable))
		if reverse {
			h.e.setSessionSelection(h.e.Caret(), h.e.Session.Selection().Anchor)
		}
		h.e.structuralSelectionForRange()
		h.frame()
		parts := h.e.selectionParts()
		if len(parts) != 3 || parts[0].structure != nil || parts[1].structure == nil || parts[1].structure.axis != tableWhole || parts[2].structure != nil {
			t.Fatalf("selection did not compose text/table/text: %+v", parts)
		}
		if got := h.e.SelectedText(); got != documentTable {
			t.Fatalf("mixed selection lost surrounding text: %q", got)
		}
		for _, row := range table.tab.rows {
			for _, cell := range row {
				if cell.view != nil && cell.view.params.selection != [2]int{} {
					t.Fatalf("table structure also received text selection: %+v", cell.view.params.selection)
				}
			}
		}
		h.shot("document-table-structure")
		if !h.e.Cut() || h.e.Source() != "" || !h.e.Undo() || h.e.Source() != documentTable {
			t.Fatal("mixed cut/undo did not preserve the document")
		}
	}
}

func TestDocumentVerticalSelectionCrossesTableAtomically(t *testing.T) {
	for _, dir := range []int{-1, 1} {
		h := newHarness(t, documentTable)
		table := documentTestTable(t, h.e)
		h.e.SetKeymap("vim")
		h.e.vimController().SetMode(helix.ModeVisual)
		start := 0
		key, back := "j", "k"
		if dir < 0 {
			start, key, back = len(documentTable)-len("after"), "k", "j"
		}
		h.e.setSessionSelection(start, start)
		moves, seen := 0, false
		for ; moves < 12; moves++ {
			h.e.modalText(key)
			focus := h.e.selectionFocus()
			t.Logf("%s %d: %s", key, moves+1, tableSelectionState(h.e))
			if focus >= table.lineStart && focus <= blockEnd(h.e.Source(), table) {
				seen = true
				if s := h.e.tableStructureSelection(table); s == nil || s.axis != tableWhole {
					t.Fatalf("vertical document motion entered cell content: %s", tableSelectionState(h.e))
				}
			}
			if seen && (dir > 0 && focus > blockEnd(h.e.Source(), table) || dir < 0 && focus < table.lineStart) {
				moves++
				break
			}
		}
		if !seen || moves >= 12 {
			t.Fatal("did not cross table")
		}
		for i := 0; i < moves; i++ {
			h.e.modalText(back)
		}
		if h.e.Session.Selection().Anchor != start || h.e.Caret() != start || h.e.tableStructureSelection(table) != nil {
			t.Fatalf("reverse motion did not shrink to original paragraph: %s", tableSelectionState(h.e))
		}
	}
}

func TestDocumentSelectionComposesMultipleTables(t *testing.T) {
	src := documentTable + "\n\n" + documentTable
	h := newHarness(t, src)
	h.e.SelectAll()
	h.frame()
	count := 0
	for _, part := range h.e.selectionParts() {
		if part.structure != nil {
			count++
			if part.structure.axis != tableWhole {
				t.Fatal("complete table became partial structure")
			}
		}
	}
	if count != 2 || h.e.SelectedText() != src {
		t.Fatalf("multiple-table selection count=%d text=%q", count, h.e.SelectedText())
	}
}

func TestWholeTableRegisterPastesAsSeparateTable(t *testing.T) {
	for _, inTable := range []bool{false, true} {
		for _, before := range []bool{false, true} {
			h := newHarness(t, documentTable)
			table := documentTestTable(t, h.e)
			h.e.modal.registerTable = h.e.tableRegisterForSelection(table, &tableSelection{lineStart: table.lineStart, axis: tableRows, anchorRow: 0, focusRow: len(table.tab.rows) - 1})
			h.e.setSessionHead(len(documentTable))
			if inTable {
				h.e.setSessionHead(table.tab.rows[1][0].start)
			}
			if !h.e.pasteTableRegister(before) {
				t.Fatal("register paste failed")
			}
			h.e.layoutIfNeeded()
			count := 0
			for _, l := range h.e.leaves {
				if l.kind == kTable {
					count++
					if len(l.tab.rows) != 3 {
						t.Fatalf("pasted table merged or lost rows: %q", h.e.Source())
					}
				}
			}
			if count != 2 {
				t.Fatalf("want two tables, got %d: %q", count, h.e.Source())
			}
		}
	}
}

func TestStructuralSelectionBoundaryCanLeaveTable(t *testing.T) {
	for _, dir := range []int{-1, 1} {
		for _, modal := range []bool{false, true} {
			h := newHarness(t, documentTable)
			table := documentTestTable(t, h.e)
			if modal {
				h.e.SetKeymap("vim")
				h.e.vimController().SetMode(helix.ModeVisual)
			}
			anchor, active := 0, len(table.tab.rows)-1
			if dir < 0 {
				anchor, active = active, anchor
			}
			h.e.selectTableAxis(table, tableRows, anchor, active, false)
			if modal {
				key := "j"
				if dir < 0 {
					key = "k"
				}
				h.e.modalText(key)
			} else {
				key := ui.KeyDown
				if dir < 0 {
					key = ui.KeyUp
				}
				h.key(ui.Shift, key)
			}
			if dir < 0 && h.e.selectionFocus() >= table.lineStart || dir > 0 && h.e.selectionFocus() <= blockEnd(h.e.Source(), table) {
				t.Fatalf("boundary stayed inside table dir=%d modal=%v: %s", dir, modal, tableSelectionState(h.e))
			}
			a, z := h.e.selection()
			if a > table.lineStart || z < blockEnd(h.e.Source(), table) {
				t.Fatalf("leaving lost the selected table: %s", tableSelectionState(h.e))
			}
		}
	}
}

func TestStructuralSelectionCanLeaveDocumentEdge(t *testing.T) {
	for _, dir := range []int{-1, 1} {
		src := "| a | b |\n| --- | --- |\n| 1 | 2 |"
		h := newHarness(t, src)
		table := documentTestTable(t, h.e)
		h.e.SetKeymap("vim")
		h.e.vimController().SetMode(helix.ModeVisual)
		first, last := 0, len(table.tab.rows)-1
		key, back := "j", "k"
		if dir < 0 {
			first, last, key, back = last, first, "k", "j"
		}
		h.e.selectTableAxis(table, tableRows, first, last, false)
		h.e.modalText(key)
		h.frame()
		table = documentTestTable(t, h.e)
		if h.e.phantom == nil || !h.e.leafIsPhantom(h.e.Caret()) || h.e.SelectedText() != src {
			t.Fatalf("table edge cannot enter outside empty paragraph: %s", tableSelectionState(h.e))
		}
		r, ok := h.e.caretRect(h.e.Caret())
		if !ok || dir > 0 && r.Y < table.y+table.h || dir < 0 && r.Y >= table.y {
			t.Fatalf("caret did not render outside table: %+v table y=%f h=%f", r, table.y, table.h)
		}
		h.e.modalText(back)
		if h.e.phantom != nil || h.e.tableStructureSelection(documentTestTable(t, h.e)) == nil {
			t.Fatal("reverse did not reenter table structure")
		}
		h.e.modalText(key)
		h.e.insertText("replacement")
		if h.e.Source() != "replacement" || !h.e.Undo() || h.e.Source() != src {
			t.Fatalf("outside-head replacement/undo damaged range: %q", h.e.Source())
		}
	}
}

func TestTableEdgesControls(t *testing.T) {
	const table = "| X | 0 |\n| :--- | ---: |\n| a\\|b |  |"
	for _, dark := range []bool{false, true} {
		for _, column := range []bool{false, true} {
			t.Run(map[bool]string{false: "row", true: "column"}[column], func(t *testing.T) {
				src := table + "\n\n" + strings.Repeat("paragraph\n\n", 18) + table + "\n\nselected text"
				h := newHarness(t, src)
				e := h.e
				if dark {
					e = New(src, Options{FontSize: 16})
					h.e = e
					theme := ui.DarkTheme()
					h.tt = ui.NewTester(func() {
						// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { e.View().Style(style.Grow(1)) })
					}, 1000, 700)
					h.frame()
					h.focus()
				}
				e.setSessionSelection(len(src)-13, len(src)-4)
				e.wantReveal = false
				h.frame()
				var target *leaf
				for _, l := range e.leaves {
					if l.tab != nil {
						target = l
					}
				}
				e.scroll.ScrollTo(e.scroll.X(), target.y-100)
				h.frame()
				x, y := target.x+target.geom.w/2, target.y-e.scroll.Y()+target.geom.rowY[len(target.geom.rowY)-1]-2
				label, name := "在下方新增行", "table-edge-row"
				if column {
					x, y = target.x+target.geom.w-2, target.y-e.scroll.Y()+15
					label, name = "在右侧新增列", "table-edge-column"
				}
				rows, cols := len(target.tab.rows), target.tab.cols()
				align := append([]syntax.IncrementalAlign(nil), target.tab.align...)
				a, b, scroll := e.Session.Selection().Anchor, e.Caret(), e.scroll.Y()
				h.tt.MoveTo(ui.Point{X: x, Y: y})
				h.frame()
				h.tt.Advance(time.Second)
				if dark {
					name += "-dark"
				}
				h.shot(name)
				if err := h.tt.Click(label); err != nil {
					t.Fatal(err)
				}
				h.frame()
				var got *leaf
				for _, l := range e.leaves {
					if l.tab != nil {
						got = l
					}
				}
				wr, wc := rows+1, cols
				if column {
					wr, wc = rows, cols+1
				}
				if got == nil || len(got.tab.rows) != wr || got.tab.cols() != wc {
					gotRows, gotCols := 0, 0
					if got != nil {
						gotRows, gotCols = len(got.tab.rows), got.tab.cols()
					}
					t.Fatalf("parsed table dimensions: got rows=%d cols=%d want rows=%d cols=%d source=%q", gotRows, gotCols, wr, wc, e.Source())
				}
				for i, a := range align {
					if got.tab.align[i] != a {
						t.Fatal("alignment changed")
					}
				}
				if !strings.Contains(e.Source(), "a\\|b") {
					t.Fatal("escaped cell changed")
				}
				if e.Source() == src {
					t.Fatal("control did not edit source")
				}
				if !strings.HasPrefix(e.Source(), table+"\n\n") {
					t.Fatal("edited wrong table")
				}
				if e.Source()[e.Session.Selection().Anchor:e.Caret()] != src[a:b] {
					t.Fatal("selection changed")
				}
				if e.scroll.Y() != scroll {
					t.Fatalf("scroll changed: %v -> %v", scroll, e.scroll.Y())
				}
				if !e.focused {
					t.Fatal("lost editing focus")
				}
				if !e.Undo() {
					t.Fatal("missing undo")
				}
				h.frame()
				h.want(src)
				if e.Session.Selection().Anchor != a || e.Caret() != b {
					t.Fatal("undo selection")
				}
			})
		}
	}

}

func TestTableEdgeWithoutOuterPipes(t *testing.T) {
	h := newHarness(t, "X | Y\n:--- | ---:\na\\|b | \n\nafter")
	e := h.e
	var target *leaf
	for _, l := range e.leaves {
		if l.tab != nil {
			target = l
		}
	}
	if target == nil {
		t.Fatal("missing table")
	}
	result, err := (editorTableUIHost{editor: e}).EdgeAction(tableui.Action{Kind: tableui.AddColumn, LineStart: target.lineStart})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed {
		t.Fatal("AddColumn did not change source")
	}
	h.frame()
	for _, l := range e.leaves {
		if l.tab != nil {
			if l.tab.cols() != 3 {
				t.Fatalf("cols %d source %s", l.tab.cols(), e.Source())
			}
			return
		}
	}
	t.Fatal("lost table")
}

func TestTableEdgeAddRowBeforeBlankLine(t *testing.T) {
	const src = "| A | B |\n| --- | --- |\n| x | y |\n\nafter"
	h := newHarness(t, src)
	var target *leaf
	for _, l := range h.e.leaves {
		if l.tab != nil {
			target = l
			break
		}
	}
	if target == nil {
		t.Fatal("missing table")
	}
	result, err := (editorTableUIHost{editor: h.e}).EdgeAction(tableui.Action{Kind: tableui.AddRow, LineStart: target.lineStart})
	if err != nil || !result.Changed {
		t.Fatalf("add row: result=%+v err=%v", result, err)
	}
	h.frame()
	if want := "| A | B |\n| --- | --- |\n| x | y |\n|   |   |\n\nafter"; h.e.Source() != want {
		t.Fatalf("source after add row = %q, want %q", h.e.Source(), want)
	}
}

func TestTableEdgeHoverLeaves(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n|  |  |")
	var l *leaf
	for _, v := range h.e.leaves {
		if v.tab != nil {
			l = v
		}
	}
	x, y := l.x+l.geom.w/2, l.y+l.geom.rowY[len(l.geom.rowY)-1]+12
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.frame()
	on := h.tt.Image().At(int(x), int(y))
	h.tt.MoveTo(ui.Point{X: 900, Y: 600})
	h.frame()
	off := h.tt.Image().At(int(x), int(y))
	if on == off {
		t.Fatal("hover strip did not disappear")
	}
}

func TestTableEdgeScrollStaysWithEditor(t *testing.T) {
	src := "| A | B |\n| --- | --- |\n|  |  |\n\n" + strings.Repeat("paragraph\n\n", 80)
	e := New(src, Options{FontSize: 16})
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var other ui.ScrollState
	var viewport ui.Rect
	tt := ui.NewTester(func() {
		ui.Row().Style(style.Width(800), style.Height(600)).Children(func() {
			ui.Column().Style(style.Width(500), style.Height(style.Fill)).Children(func() {
				e.View().Style(style.Grow(1))
				viewport = e.scrollHandle.Bounds()
			})
			ui.Column().Style(style.Width(300), style.Height(style.Fill)).Children(func() {
				ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(&other).Children(func() {
					for range 80 {
						ui.Text("other panel content").Style(style.Height(24))
					}
				})
			})
		})
	}, 1000, 600)
	tt.Frame()
	tt.Frame()
	var table *leaf
	for _, l := range e.leaves {
		if l.tab != nil {
			table = l
			break
		}
	}
	if table == nil || e.scroll.MaxY() <= 0 || viewport.W <= 0 || viewport.H <= 0 {
		t.Fatalf("editor table or scroll range missing: table=%v max=%v viewport=%+v", table != nil, e.scroll.MaxY(), viewport)
	}
	x := viewport.X + table.x + table.geom.w/2
	y := viewport.Y + table.y - e.scroll.Y() + table.geom.rowY[len(table.geom.rowY)-1] - 2
	before := e.scroll.Y()
	otherBefore := other.Y()
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Wheel(ui.Point{X: x, Y: y}, 0, 80, false, 0)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if e.scroll.Y() <= before {
		t.Fatalf("wheel over table edge left editor at %v", e.scroll.Y())
	}
	if other.Y() != otherBefore {
		t.Fatalf("wheel over table edge scrolled other panel: %v -> %v", otherBefore, other.Y())
	}
}

func TestClickInTableToHeadingSpacingTargetsBlankLine(t *testing.T) {
	const src = "| 左对齐 | 居中 | 右对齐 |\n| --- | --- | --- |\n| 甲 | 乙 | 3 |\n| 一行比较长的内容，用来看看换行 | `code` | 42 |\n| [[双链]] | $x^2$ | 注释 而已 |\n\n## 代码\n\n```go\nfunc main() {\n    println(\"hello, muse\")\n}\n```"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	var table, blank, heading *leaf
	for _, l := range h.e.leaves {
		switch l.kind {
		case kTable:
			table = l
		case kBlank:
			if table != nil && heading == nil && blank == nil {
				blank = l
			}
		case kHeading:
			heading = l
		}
	}
	if table == nil || blank == nil || heading == nil {
		t.Fatalf("fixture parse failed: table=%v blank=%v heading=%v", table != nil, blank != nil, heading != nil)
	}
	if table.view != nil {
		t.Fatal("fixture should exercise a geom-backed table without a text view")
	}
	lastRow := table.tab.rows[len(table.tab.rows)-1]
	h.e.setCaret(lastRow[0].start, false)
	h.e.modalText("j")
	if h.e.Caret() != blank.start {
		t.Fatalf("Vim j from the final table row landed at %d, want the existing blank row at %d", h.e.Caret(), blank.start)
	}
	// The heading's section margin makes this point visually empty and outside
	// the blank leaf itself. It should still resolve to the actual source blank
	// line, rather than the heading text or an invented position in the table.
	y := blank.y + blank.h + (heading.y-blank.y-blank.h)*0.65
	if h.e.onALine(y) {
		t.Fatalf("fixture click y %.1f unexpectedly falls on a leaf", y)
	}
	h.tt.ClickAt(ui.Point{X: h.e.colX + 30, Y: y})
	h.frame()
	if h.e.Caret() != blank.start || h.e.phantom != nil {
		t.Fatalf("gap click landed at %d (phantom=%v), want existing blank row at %d", h.e.Caret(), h.e.phantom, blank.start)
	}
	if got := h.e.leafAt(h.e.Caret()); got == nil || got.kind != kBlank {
		t.Fatalf("gap click landed in unit kind %v, want the existing blank row", got)
	}
	h.shot("table-gap-click-mapped-blank")

	// Removing that visible empty row must not delete bytes from the table's
	// final source row or destroy the parsed table structure.
	h.e.modalText("V")
	h.e.modalText("d")
	if got := h.e.Source(); got != "| 左对齐 | 居中 | 右对齐 |\n| --- | --- | --- |\n| 甲 | 乙 | 3 |\n| 一行比较长的内容，用来看看换行 | `code` | 42 |\n| [[双链]] | $x^2$ | 注释 而已 |\n## 代码\n\n```go\nfunc main() {\n    println(\"hello, muse\")\n}\n```" {
		t.Fatalf("linewise delete changed unexpected source: %q", got)
	}
	table = nil
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			table = l
			break
		}
	}
	if table == nil {
		t.Fatal("deleting the gap line made the preceding table render as raw Markdown")
	}
}

const headerBoundarySource = "Before paragraph.\n\n| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| attachment | source | creator | license |\n| next | next | next | next |\n\nAfter paragraph."

func pointerPlaceVimCaret(t *testing.T, h *harness, needle string, delta int) {
	t.Helper()
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	off := strings.Index(h.e.Source(), needle) + delta
	caret, ok := h.e.caretRect(off)
	if !ok {
		t.Fatalf("no caret geometry for %q at %d", needle, off)
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
}

func physicalVim(t *testing.T, h *harness, key ui.Key, text string, mods ui.Modifiers) {
	t.Helper()
	h.tt.Key(mods, key)
	h.frame()
	h.tt.Type(text)
	h.frame()
}

func TestTextVisualHFromBodyLicenseAcrossWrappedTableTracksSelectionState(t *testing.T) {
	src := "Before paragraph.\n\n| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| another file | [File:A](https://example.test) | Public-domain artist | Public domain |\n\nAfter paragraph."
	h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
	h.e.SetKeymap("vim")
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { h.e.View().Style(style.Grow(1)) })
	}, 1040, 520)
	h.frame()
	h.frame()
	h.e.Focus()
	h.frame()
	table := documentTestTable(t, h.e)
	start := table.tab.rows[1][3].start + 2
	caret, ok := h.e.caretRect(start)
	if !ok {
		t.Fatal("wrapped body License caret geometry unavailable")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	physicalVim(t, h, ui.KeyV, "v", 0)
	for i := 0; i < 240; i++ {
		physicalVim(t, h, ui.KeyH, "h", 0)
		table = documentTestTable(t, h.e)
		_, row, col := cellAt(table, h.e.Caret())
		if row == 0 && col == 1 {
			if h.e.tableSelection != nil && h.e.vimController().Mode() == helix.ModeVisual && h.e.vimController().View().VimTextVisualActive {
				t.Fatalf("mixed active visual+table selection at Source header: selection=%+v bridge=%+v ranges=%+v", h.e.tableSelection, h.e.tableBridge, h.e.SelectionRanges())
			}
			return
		}
		if row < 0 {
			if h.e.tableSelection != nil || h.e.tableDocumentRegion == nil || h.e.tableDocumentRegion.firstIndex() != 0 || h.e.tableDocumentRegion.lastIndex() != 1 {
				t.Fatalf("leaving table lost the active header/body region alongside external text selection after h=%d: selection=%+v documentRegion=%+v bridge=%+v ranges=%+v", i+1, h.e.tableSelection, h.e.tableDocumentRegion, h.e.tableBridge, h.e.SelectionRanges())
			}
			return
		}
	}
	t.Fatalf("240 h motions did not reach Source header or table boundary; caret=%d selection=%+v documentRegion=%+v bridge=%+v ranges=%+v", h.e.Caret(), h.e.tableSelection, h.e.tableDocumentRegion, h.e.tableBridge, h.e.SelectionRanges())
}

func TestTextVisualHAfterPointerClickInWrappedLicenseCellBlankArea(t *testing.T) {
	src := "Before paragraph.\n\n| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| another file | [File:A](https://example.test) | Public-domain artist | Public domain |\n\nAfter paragraph."
	h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
	h.e.SetKeymap("vim")
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { h.e.View().Style(style.Grow(1)) })
	}, 1040, 520)
	h.frame()
	table := documentTestTable(t, h.e)
	left, right := table.geom.colX[3], table.geom.colX[4]
	top, bottom := table.geom.rowY[1], table.geom.rowY[2]
	// The link is laid out at the top of the tall row. This point is well below
	// its rendered text but still inside the License cell, matching the report.
	x := table.x + (left+right)*0.5
	y := table.y + top + (bottom-top)*0.78 - h.e.scroll.Y()
	if row, col, inside := tableCellIndexAt(table, x, y); !inside || row != 1 || col != 3 {
		t.Fatalf("blank-area test point maps to (%d,%d), inside=%v", row, col, inside)
	}
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	_, row, col := cellAt(table, h.e.Caret())
	if row != 1 || col != 3 {
		t.Fatalf("blank-area click caret mapped to (%d,%d), want body License (1,3), caret=%d", row, col, h.e.Caret())
	}
	physicalVim(t, h, ui.KeyV, "v", 0)
	for i := 0; i < 10; i++ {
		physicalVim(t, h, ui.KeyH, "h", 0)
	}
}

func TestVimHorizontalMotionFromBodyLicenseToHeaderSourceKeepsRow(t *testing.T) {
	h := newHarness(t, headerBoundarySource)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[1][3]
	off := cell.start + 2
	caret, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("body License caret geometry unavailable")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	_, row, col := cellAt(table, h.e.Caret())
	if row != 1 || col != 3 {
		t.Fatalf("pointer landed at (%d,%d), want first body row License cell", row, col)
	}
	physicalVim(t, h, ui.KeyV, "V", ui.Shift)
	for i := 0; i < 48; i++ {
		physicalVim(t, h, ui.KeyH, "h", 0)
	}
}

// Lowercase v starts as a text selection. Moving left from the rightmost body
// cell should promote to a cell rectangle as soon as the focus crosses a cell;
// subsequent h motions must keep the same anchor and never leave a stale
// header text caret paired with a body-only structural highlight.
func TestVimTextVisualHorizontalMotionFromBodyLicenseKeepsCellFocusConsistent(t *testing.T) {
	h := newHarness(t, headerBoundarySource)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	caret, ok := h.e.caretRect(table.tab.rows[1][3].start + 2)
	if !ok {
		t.Fatal("body License caret geometry unavailable")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	physicalVim(t, h, ui.KeyV, "v", 0)
	for i := 0; i < 120; i++ {
		physicalVim(t, h, ui.KeyH, "h", 0)
		if s := h.e.tableSelection; s != nil && s.cellRegion {
			if s.lineStart != table.lineStart || s.anchorRow != 1 || s.anchorCol != 3 {
				t.Fatalf("h%d changed the lowercase-v anchor: %+v", i+1, s)
			}
		}
		if i == 3 {
			h.shot("body-license-v-leftmost-cell")
		}
	}
	if s := h.e.tableSelection; s != nil && s.cellRegion && s.anchorRow != s.focusRow {
		t.Fatalf("horizontal motion changed row focus unexpectedly: %+v", s)
	}
	h.shot("body-license-v-left")
}

func TestNormalVimHorizontalMotionFromBodyLicense(t *testing.T) {
	h := newHarness(t, headerBoundarySource)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[1][3]
	caret, ok := h.e.caretRect(cell.start + 2)
	if !ok {
		t.Fatal("body License caret geometry unavailable")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	for i := 0; i < 80; i++ {
		physicalVim(t, h, ui.KeyH, "h", 0)
	}
}

func TestBodyLicenseVimVKHRetainsHeaderAndBodyRows(t *testing.T) {
	h := newHarness(t, headerBoundarySource)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	caret, ok := h.e.caretRect(table.tab.rows[1][3].start + 2)
	if !ok {
		t.Fatal("body License caret geometry unavailable")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	physicalVim(t, h, ui.KeyV, "V", ui.Shift)
	physicalVim(t, h, ui.KeyK, "k", 0)
	for i := 0; i < 20; i++ {
		physicalVim(t, h, ui.KeyH, "h", 0)
	}
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
		t.Fatalf("Vk followed by horizontal motion omitted header row: %+v", s)
	}
}

func TestHeaderVimSelectionBoundaryRoundTrips(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cell  string
		delta int
	}{
		{name: "first-header-column", cell: "Local file", delta: 2},
		{name: "middle-header-column", cell: "Source page", delta: 3},
		{name: "last-header-column", cell: "License", delta: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, headerBoundarySource)
			pointerPlaceVimCaret(t, h, tc.cell, tc.delta)
			physicalVim(t, h, ui.KeyV, "V", ui.Shift)
			physicalVim(t, h, ui.KeyJ, "j", 0)
			if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
				t.Fatalf("Vj omitted header: %+v", s)
			}
			physicalVim(t, h, ui.KeyK, "k", 0)
			if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 0 {
				t.Fatalf("Vjk did not shrink to header: %+v", s)
			}
		})
	}
}

func TestHeaderVimSelectionLeavesAndReturnsAcrossTableBoundary(t *testing.T) {
	h := newHarness(t, headerBoundarySource)
	pointerPlaceVimCaret(t, h, "Source page", 3)
	physicalVim(t, h, ui.KeyV, "V", ui.Shift)
	physicalVim(t, h, ui.KeyJ, "j", 0)
	physicalVim(t, h, ui.KeyJ, "j", 0)
	physicalVim(t, h, ui.KeyJ, "j", 0)
	physicalVim(t, h, ui.KeyK, "k", 0)
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 2 {
		t.Fatalf("returning into table lost header row selection: %+v", s)
	}
}

// This follows the screenshot-shaped path: put the caret with a pointer in a
// wrapped header cell, then deliver Vim's physical key and text events.
func TestPointerPlacedWrappedHeaderVJKeepsHeaderRowSelected(t *testing.T) {
	src := "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| another file | [File:A](https://example.test) | Public-domain artist | Public domain |"
	h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
	h.e.SetKeymap("vim")
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { h.e.View().Style(style.Grow(1)) })
	}, 1040, 520)
	h.frame()
	h.frame()
	h.e.Focus()
	h.frame()
	off := strings.Index(src, "Source") + 2
	caret, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("header caret geometry unavailable")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	table := documentTestTable(t, h.e)
	_, row, col := cellAt(table, h.e.Caret())
	if row != 0 || col != 1 {
		t.Fatalf("pointer landed at (%d,%d), expected header cell (0,1)", row, col)
	}
	h.tt.Key(ui.Shift, ui.KeyV)
	h.frame()
	h.tt.Type("V")
	h.frame()
	h.tt.Key(0, ui.KeyJ)
	h.frame()
	h.tt.Type("j")
	h.frame()
	s := h.e.tableSelection
	if s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
		t.Fatalf("Vj from wrapped header omitted header row: %+v", s)
	}
	h.tt.Key(0, ui.KeyK)
	h.frame()
	h.tt.Type("k")
	h.frame()
	s = h.e.tableSelection
	if s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 0 {
		t.Fatalf("Vjk did not shrink back to header row: %+v", s)
	}
}

func TestLowercaseVHorizontalCellSelectionThemes(t *testing.T) {
	src := "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| another file | [File:A](https://example.test) | Public-domain artist | Public domain |"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
			h.e.SetKeymap("vim")
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 1040, 520)
			h.frame()
			h.e.Focus()
			h.frame()
			table := documentTestTable(t, h.e)
			rowTop, rowBottom := table.geom.rowY[1], table.geom.rowY[2]
			x := table.x + (table.geom.colX[3]+table.geom.colX[4])/2
			y := table.y + rowTop + (rowBottom-rowTop)*0.78 - h.e.scroll.Y()
			h.tt.MoveTo(ui.Point{X: x, Y: y})
			h.tt.Press(ui.Point{X: x, Y: y}, 0)
			h.tt.Release(ui.Point{X: x, Y: y})
			h.frame()
			_, row, col := cellAt(table, h.e.Caret())
			if row != 1 || col != 3 {
				t.Fatalf("blank License click landed at (%d,%d), want (1,3)", row, col)
			}
			h.tt.Key(0, ui.KeyV)
			h.frame()
			h.tt.Type("v")
			h.frame()
			for i := 0; i < 100; i++ {
				h.tt.Key(0, ui.KeyH)
				h.frame()
				h.tt.Type("h")
				h.frame()
				if s := h.e.tableSelection; s != nil && s.cellRegion && s.focusRow == 1 && s.focusCol == 0 {
					if s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 || s.anchorRow != 1 || s.anchorCol != 3 {
						t.Fatalf("leftward lowercase-v selection has inconsistent row bounds: %+v", s)
					}
					// Completing the first body row horizontally and moving one
					// more cell left must include the table header row too.
					h.tt.Key(0, ui.KeyH)
					h.frame()
					h.tt.Type("h")
					h.frame()
					s = h.e.tableSelection
					if s == nil || !s.cellRegion || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 || s.anchorRow != 1 || s.anchorCol != 3 || s.focusRow != 0 || s.focusCol != 0 {
						t.Fatalf("h past first body cell did not extend the rectangle into the header: %+v", s)
					}
					if h.e.tableBridge != nil || h.e.vimController().Mode() != helix.ModeVisual || h.e.vimController().View().Linewise || h.e.Session.Selection().Inclusive || h.e.Session.Selection().Linewise {
						t.Fatalf("cell region mixed with another active selection: mode=%s line=%v inclusive=%v linewise=%v region=%+v bridge=%+v", h.e.vimController().Mode(), h.e.vimController().View().Linewise, h.e.Session.Selection().Inclusive, h.e.Session.Selection().Linewise, s, h.e.tableBridge)
					}
					h.shot("lowercase-v-leftmost-body-cell-" + name)
					// The opposite motion must shrink back to the body row.
					h.tt.Key(0, ui.KeyL)
					h.frame()
					h.tt.Type("l")
					h.frame()
					s = h.e.tableSelection
					if s == nil || s.firstIndex() != 1 || s.lastIndex() != 1 || s.focusRow != 1 || s.focusCol != 0 {
						t.Fatalf("l did not reverse the header-row extension: %+v", s)
					}
					h.tt.Key(0, ui.KeyK)
					h.frame()
					h.tt.Type("k")
					h.frame()
					if s := h.e.tableSelection; s == nil || s.firstIndex() != 0 || s.lastIndex() != 1 || s.focusRow != 0 {
						t.Fatalf("k did not expand back into the header: %+v", s)
					}
					h.tt.Key(0, ui.KeyJ)
					h.frame()
					h.tt.Type("j")
					h.frame()
					if s := h.e.tableSelection; s == nil || s.firstIndex() != 1 || s.lastIndex() != 1 || s.focusRow != 1 {
						t.Fatalf("j did not return to the body row: %+v", s)
					}
					// Cross left into the header, then leave the table. The document
					// selection keeps the complete two-row rectangle as a semantic part.
					h.tt.Key(0, ui.KeyH)
					h.frame()
					h.tt.Type("h")
					h.frame()
					h.tt.Key(0, ui.KeyH)
					h.frame()
					h.tt.Type("h")
					h.frame()
					if h.e.tableSelection != nil || h.e.tableDocumentRegion == nil || h.e.tableDocumentRegion.firstIndex() != 0 || h.e.tableDocumentRegion.lastIndex() != 1 {
						t.Fatalf("leaving the header/body rectangle lost its document region: active=%+v document=%+v", h.e.tableSelection, h.e.tableDocumentRegion)
					}
					return
				}
			}
			t.Fatal("lowercase-v horizontal motion did not reach the leftmost body cell")
		})
	}
}

func TestLowercaseVHorizontalWrapRightAndReverse(t *testing.T) {
	h := newHarness(t, "| A | B | C | D |\n| --- | --- | --- | --- |\n| a | b | c | d |\n| e | f | g | h |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][0].start)
	sendVim(h, "v")
	for i := 0; i < 40; i++ {
		sendVim(h, "l")
		if s := h.e.tableSelection; s != nil && s.cellRegion && s.focusRow == 1 && s.focusCol == 3 {
			break
		}
		if i == 39 {
			t.Fatalf("lowercase v/l did not reach the last cell in row 1: %+v", h.e.tableSelection)
		}
	}
	sendVim(h, "l")
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 2 || s.focusRow != 2 || s.focusCol != 3 {
		t.Fatalf("l at the right row edge did not extend into the next row: %+v", s)
	}
	sendVim(h, "h")
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 || s.focusRow != 1 || s.focusCol != 3 {
		t.Fatalf("h did not reverse the right row-wrap transition: %+v", s)
	}
}

// Pointer placement is important here: source offsets chosen directly in a
// unit test can hide a mismatch between rendered header geometry and parser
// row coordinates.
func TestPointerPlacedHeaderCaretVisualRowsIncludeHeader(t *testing.T) {
	src := "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| attachment | source | creator | license |\n| next | next | next | next |"
	for _, mode := range []string{"Vj", "CtrlVj"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarness(t, src)
			h.e.SetKeymap("vim")
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			cell := table.tab.rows[0][1]
			off := strings.Index(src, "Source") + 2
			caret, ok := h.e.caretRect(off)
			if !ok || off < cell.start || off > cell.end {
				t.Fatalf("could not resolve caret geometry over Source: rect=%+v ok=%v off=%d cell=[%d,%d)", caret, ok, off, cell.start, cell.end)
			}
			x := caret.X
			y := caret.Y + caret.H/2 - h.e.scroll.Y()
			h.tt.MoveTo(ui.Point{X: x, Y: y})
			h.tt.Press(ui.Point{X: x, Y: y}, 0)
			h.tt.Release(ui.Point{X: x, Y: y})
			_, row, col := cellAt(table, h.e.Caret())
			if row != 0 || col != 1 {
				t.Fatalf("pointer caret landed at row=%d col=%d offset=%d, want header cell (0,1)", row, col, h.e.Caret())
			}
			h.e.vimController().SetMode(helix.ModeNormal)
			if mode == "Vj" {
				sendVim(h, "Vj")
				s := h.e.tableSelection
				if s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
					t.Fatalf("pointer-placed header Vj omitted header row: %+v", s)
				}
			} else {
				h.e.modalKey(ui.KeyV, ui.Ctrl)
				sendVim(h, "j")
				s := h.e.tableSelection
				if s == nil || !s.cellRegion || s.anchorRow != 0 || s.focusRow != 1 || s.anchorCol != 1 || s.focusCol != 1 {
					t.Fatalf("pointer-placed header Ctrl+Vj omitted header cell: %+v", s)
				}
			}
		})
	}
}

func TestPointerDragFromHeaderIntoBodyIncludesHeaderRow(t *testing.T) {
	h := newHarness(t, "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| attachment | source | creator | license |\n| next | next | next | next |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	point := func(row, col int) (float32, float32) {
		return table.x + (table.geom.colX[col]+table.geom.colX[col+1])/2,
			table.y + (table.geom.rowY[row]+table.geom.rowY[row+1])/2 - h.e.scroll.Y()
	}
	x, y := point(0, 1)
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	tx, ty := point(1, 1)
	h.tt.MoveTo(ui.Point{X: tx, Y: ty})
	s := h.e.tableSelection
	if s == nil || !s.cellRegion || s.anchorRow != 0 || s.focusRow != 1 || s.anchorCol != 1 || s.focusCol != 1 {
		t.Fatalf("drag from header into body omitted header cell: %+v", s)
	}
	h.tt.Release(ui.Point{X: tx, Y: ty})
}

func TestWrappedTableBodyVimSelectionKeepsHeaderAnchor(t *testing.T) {
	src := "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| another file | [File:A](https://example.test) | Public-domain artist | Public domain |"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[0][1].start + 2)
	sendVim(h, "Vj")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
		t.Fatalf("wrapped body Vj from header omitted header row: %+v", s)
	}
	h.e.tableSelection = nil
	h.e.vimController().SetMode(helix.ModeNormal)
	h.caretAt(table.tab.rows[0][1].start + 2)
	h.e.modalKey(ui.KeyV, ui.Ctrl)
	sendVim(h, "j")
	if s := h.e.tableSelection; s == nil || s.anchorRow != 0 || s.focusRow != 1 {
		t.Fatalf("wrapped body Ctrl+Vj from header omitted header row: %+v", s)
	}
}

func TestVimTextVisualHeaderPromotesDownAndReturns(t *testing.T) {
	h := newHarness(t, "| A | Source | C |\n| --- | --- | --- |\n| 1 | two | 3 |\n| 4 | five | 6 |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[0][1].start + 2)
	sendVim(h, "v")
	sendVim(h, "j")
	s := h.e.tableSelection
	if s == nil || !s.cellRegion || s.anchorRow != 0 || s.focusRow != 1 || s.anchorCol != 1 || s.focusCol != 1 {
		t.Fatalf("visual text selection from header did not promote with row 0 anchor: %+v", s)
	}
	sendVim(h, "k")
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorRow != 0 || s.focusRow != 0 {
		t.Fatalf("returning to header lost the promoted anchor: %+v", s)
	}
}

func TestVimVisualBodyRowExtendsUpToHeader(t *testing.T) {
	h := newHarness(t, "| A | Source | C |\n| --- | --- | --- |\n| 1 | two | 3 |\n| 4 | five | 6 |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][1].start + 1)
	sendVim(h, "V")
	sendVim(h, "k")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 || s.anchorIndex() != 1 || s.activeIndex() != 0 {
		t.Fatalf("Vk from first body row did not include the header: %+v", s)
	}
}

func TestRealKeyboardVJFromPointerPlacedHeaderIncludesHeader(t *testing.T) {
	h := newHarness(t, "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| attachment | source | creator | license |\n| next | next | next | next |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	off := strings.Index(h.e.Source(), "Source") + 2
	caret, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("header caret has no geometry")
	}
	x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.key(ui.Shift, ui.KeyV)
	h.typ("V")
	h.key(0, ui.KeyJ)
	h.typ("j")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
		t.Fatalf("real Shift+V, j omitted the header row: %+v", s)
	}
}

func TestHeaderVimRowSelectionThemeShots(t *testing.T) {
	src := "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| next | [File:A](https://example.test) | Public-domain artist | Public domain |"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
			h.e.SetKeymap("vim")
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 1040, 520)
			h.frame()
			off := strings.Index(src, "Source") + 2
			caret, ok := h.e.caretRect(off)
			if !ok {
				t.Fatal("header caret geometry unavailable")
			}
			x, y := caret.X, caret.Y+caret.H/2-h.e.scroll.Y()
			h.tt.Press(ui.Point{X: x, Y: y}, 0)
			h.tt.Release(ui.Point{X: x, Y: y})
			_, pointerRow, pointerCol := cellAt(documentTestTable(t, h.e), h.e.Caret())
			t.Logf("after pointer: caret=%d cell=(%d,%d) mode=%s selection=%+v", h.e.Caret(), pointerRow, pointerCol, h.e.vimController().Mode(), h.e.tableSelection)
			h.key(ui.Shift, ui.KeyV)
			t.Logf("after Shift+V keydown: caret=%d mode=%s line=%v selection=%+v", h.e.Caret(), h.e.vimController().Mode(), h.e.vimController().View().Linewise, h.e.tableSelection)
			h.typ("V")
			t.Logf("after V text: caret=%d mode=%s line=%v selection=%+v", h.e.Caret(), h.e.vimController().Mode(), h.e.vimController().View().Linewise, h.e.tableSelection)
			h.key(0, ui.KeyJ)
			h.typ("j")
			s := h.e.tableSelection
			if s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 {
				t.Fatalf("Vj from header did not select rows 0-1: %+v", s)
			}
			h.shot("header-row-vj-" + name)
			h.key(0, ui.KeyK)
			h.typ("k")
			if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 0 {
				t.Fatalf("Vk did not shrink selection to header: %+v", s)
			}
			h.shot("header-row-vjk-" + name)
		})
	}
}

func TestTablePointerReleaseKeepsBoundaryEndpoint(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, right := range []bool{false, true} {
			t.Run(fmt.Sprintf("reverse=%v/right=%v", reverse, right), func(t *testing.T) {
				h := newHarness(t, documentTable)
				table := documentTestTable(t, h.e)
				row := 1
				from := h.e.leaves[0]
				x, y := from.x+2, from.y+from.h/2
				if reverse {
					from = h.e.leaves[len(h.e.leaves)-1]
					x, y = from.x+2, from.y+from.h/2
				}
				if !h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y}) {
					t.Fatal("press not handled")
				}
				x, y = table.x-4, table.y+(table.geom.rowY[row]+table.geom.rowY[row+1])/2
				if right {
					x = table.x + table.geom.w + 4
				}
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
				h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x, Y: y})
				anchor, caret := h.e.Session.Selection().Anchor, h.e.Caret()
				want := h.e.tableRowBoundary(table, row, right)
				if caret != want {
					t.Fatalf("drag did not hit row boundary: got %d want %d", caret, want)
				}
				h.shot(fmt.Sprintf("pointer-before-release-%v-%v", reverse, right))
				h.e.input(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: x, Y: y})
				h.frame()
				if h.e.Session.Selection().Anchor != anchor || h.e.Caret() != caret {
					t.Fatalf("release changed mouse endpoint: anchor/caret [%d,%d] -> [%d,%d]", anchor, caret, h.e.Session.Selection().Anchor, h.e.Caret())
				}
				h.shot(fmt.Sprintf("pointer-after-release-%v-%v", reverse, right))
			})
		}
	}
}

func TestPointerDragRecomputesTableStructure(t *testing.T) {
	h := newHarness(t, documentTable)
	table := documentTestTable(t, h.e)
	h.e.SetKeymap("vim")
	h.e.vimController().SetMode(helix.ModeVisual)
	h.e.selectTableAxis(table, tableRows, 2, 2, false)
	h.e.pointerDrag.from = [2]int{table.tab.rows[1][0].start, table.tab.rows[1][0].start}
	h.e.dragTo(table.x+table.geom.w+4, table.y+(table.geom.rowY[1]+table.geom.rowY[2])/2)
	if s := h.e.tableSelection; s == nil || s.firstIndex() != 1 || s.lastIndex() != 1 {
		t.Fatalf("drag retained a stale structural focus: %s", tableSelectionState(h.e))
	}
}

const bidirectionalTableSource = "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| `Attachments/landscape.webp` | [File:Webp (1).webp](https://commons.wikimedia.org/wiki/File:Webp_(1).webp) | Churchill Machine Tool Co. Ltd.; source: picryl.com | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) |\n| `Attachments/diagram.png` | [File:A landscape - PNG](https://example.test/a) | Public-domain painting reproduction; National Gallery of Ireland | Public domain artwork |\n| another file | [File:B](https://example.test/b) | Another creator | CC BY |"

func physicalVimStep(t *testing.T, h *harness, key ui.Key, text string) {
	t.Helper()
	h.tt.Key(0, key)
	h.frame()
	h.tt.Type(text)
	h.frame()
}

func clickTableCellAtPoint(t *testing.T, h *harness, row, col int, fx, fy float32) {
	t.Helper()
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	x := table.x + table.geom.colX[col] + (table.geom.colX[col+1]-table.geom.colX[col])*fx
	y := table.y + table.geom.rowY[row] + (table.geom.rowY[row+1]-table.geom.rowY[row])*fy - h.e.scroll.Y()
	if gotRow, gotCol, inside := tableCellIndexAt(table, x, y+h.e.scroll.Y()); !inside || gotRow != row || gotCol != col {
		t.Fatalf("test pointer maps to (%d,%d), inside=%v; want (%d,%d)", gotRow, gotCol, inside, row, col)
	}
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	_, gotRow, gotCol := cellAt(table, h.e.Caret())
	if gotRow != row || gotCol != col {
		t.Fatalf("pointer placed caret in (%d,%d), want (%d,%d), offset=%d", gotRow, gotCol, row, col, h.e.Caret())
	}
}

func assertCellRegionFocus(t *testing.T, h *harness, row, col int) {
	t.Helper()
	s := h.e.tableSelection
	if s == nil || !s.cellRegion {
		t.Fatalf("expected active cell region at (%d,%d), got %+v", row, col, s)
	}
	table := documentTestTable(t, h.e)
	region := tablemodel.Selection{
		LineStart: s.lineStart, Anchor: tablemodel.Cell{Row: s.anchorRow, Col: s.anchorCol},
		Focus: tablemodel.Cell{Row: s.focusRow, Col: s.focusCol}, CellRegion: true,
	}
	top, left, bottom, right := tableRegionBounds(region)
	if s.focusRow != row || s.focusCol != col || row < top || row > bottom || col < left || col > right {
		t.Fatalf("focus escaped its selection: want (%d,%d), selection=%+v bounds=[%d,%d]x[%d,%d]", row, col, s, top, bottom, left, right)
	}
	caret, ok := h.e.tableSelectionCaretRect()
	if !ok {
		t.Fatalf("focus (%d,%d) has no structural caret geometry", row, col)
	}
	wantX := tableContentX(table) + table.geom.colX[col]
	wantY := table.y + table.geom.rowY[row]
	dx, dy := caret.X-wantX, caret.Y-wantY
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > 1 || dy > 1 {
		t.Fatalf("caret geometry %+v disagrees with focus (%d,%d): want x=%f y=%f", caret, row, col, wantX, wantY)
	}
	if h.e.tableBridge != nil || h.e.vimController().View().Linewise || h.e.Session.Selection().Linewise || h.e.Session.Selection().Inclusive {
		t.Fatalf("cell region is mixed with text/bridge selection: selection=%+v bridge=%+v mode=%s line=%v linewise=%v inclusive=%v", s, h.e.tableBridge, h.e.vimController().Mode(), h.e.vimController().View().Linewise, h.e.Session.Selection().Linewise, h.e.Session.Selection().Inclusive)
	}
}

func TestLowercaseVLongTableHorizontalRowWrapAndBidirectionalFocus(t *testing.T) {
	h := &harness{t: t, e: New(bidirectionalTableSource, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
	h.e.SetKeymap("vim")
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { h.e.View().Style(style.Grow(1)) })
	}, 1040, 640)
	h.frame()
	h.e.Focus()
	h.frame()
	table := documentTestTable(t, h.e)
	// Click below the rendered license link in the tall first body row. This is
	// the screenshot's empty-cell-area path rather than a source-offset setup.
	clickTableCellAtPoint(t, h, 1, 3, 0.55, 0.78)
	physicalVimStep(t, h, ui.KeyV, "v")

	// Cross from the License cell through the other cells and reach row 1 col 0.
	for i := 0; i < 100; i++ {
		physicalVimStep(t, h, ui.KeyH, "h")
		if s := h.e.tableSelection; s != nil && s.cellRegion && s.focusRow == 1 && s.focusCol == 0 {
			break
		}
		if i == 99 {
			t.Fatalf("h did not reach first body cell: selection=%+v caret=%d", h.e.tableSelection, h.e.Caret())
		}
	}
	assertCellRegionFocus(t, h, 1, 0)
	bodyEdge := h.e.tableNavigationState()

	// One more h wraps to the header at the same column. The selected bounds
	// must include the entire header/body rectangle and the caret must follow it.
	physicalVimStep(t, h, ui.KeyH, "h")
	assertCellRegionFocus(t, h, 0, 0)
	if s := h.e.tableSelection; s.firstIndex() != 0 || s.lastIndex() != 1 || s.anchorRow != 1 || s.anchorCol != 3 {
		t.Fatalf("header wrap lost the fixed body anchor or expanded wrong bounds: %+v", s)
	}

	// An orthogonal move and its inverse must not discard the pending wrap
	// transition: h-wrap -> j -> k -> l returns to the exact pre-wrap snapshot.
	headerWrap := h.e.tableNavigationState()
	physicalVimStep(t, h, ui.KeyJ, "j")
	assertCellRegionFocus(t, h, 1, 0)
	physicalVimStep(t, h, ui.KeyK, "k")
	if got := h.e.tableNavigationState(); !sameTableNavigationState(got, headerWrap) {
		t.Fatalf("k failed to reverse j after h-wrap\nwant: %+v\n got: %+v", headerWrap, got)
	}
	physicalVimStep(t, h, ui.KeyL, "l")
	if got := h.e.tableNavigationState(); !sameTableNavigationState(got, bodyEdge) {
		t.Fatalf("l failed to reverse the preceding h transition\nwant: %+v\n got: %+v", bodyEdge, got)
	}
	assertCellRegionFocus(t, h, 1, 0)

	// Vertical movement from the body edge must expand/shrink the same rectangle,
	// not leave a stale header/body highlight behind a row-2 caret.
	physicalVimStep(t, h, ui.KeyK, "k")
	assertCellRegionFocus(t, h, 0, 0)
	physicalVimStep(t, h, ui.KeyJ, "j")
	assertCellRegionFocus(t, h, 1, 0)
	physicalVimStep(t, h, ui.KeyJ, "j")
	assertCellRegionFocus(t, h, 2, 0)
	if s := h.e.tableSelection; s.firstIndex() != 1 || s.lastIndex() != 2 {
		t.Fatalf("second body row focus has stale header bounds: %+v", s)
	}
	physicalVimStep(t, h, ui.KeyK, "k")
	assertCellRegionFocus(t, h, 1, 0)

	// Continue horizontally, then reverse and replay the exact inverse path.
	physicalVimStep(t, h, ui.KeyL, "l")
	assertCellRegionFocus(t, h, 1, 1)
	physicalVimStep(t, h, ui.KeyL, "l")
	assertCellRegionFocus(t, h, 1, 2)
	physicalVimStep(t, h, ui.KeyH, "h")
	assertCellRegionFocus(t, h, 1, 1)
	physicalVimStep(t, h, ui.KeyH, "h")
	assertCellRegionFocus(t, h, 1, 0)

	if table == nil {
		t.Fatal("table projection disappeared during navigation")
	}
}

func TestLowercaseVHorizontalWrapAcrossDifferentStartCellsAndDirections(t *testing.T) {
	for _, tc := range []struct {
		name      string
		row, col  int
		firstMove ui.Key
		text      string
		lastCol   int
	}{
		{name: "license-left-to-header", row: 1, col: 3, firstMove: ui.KeyH, text: "h", lastCol: 0},
		{name: "first-cell-right-to-next-row", row: 1, col: 0, firstMove: ui.KeyL, text: "l", lastCol: 3},
		{name: "middle-cell-left", row: 2, col: 2, firstMove: ui.KeyH, text: "h", lastCol: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, bidirectionalTableSource)
			h.e.SetKeymap("vim")
			table := documentTestTable(t, h.e)
			h.caretAt(table.tab.rows[tc.row][tc.col].start)
			h.e.modalText("v")
			for i := 0; i < 80; i++ {
				h.e.modalText(tc.text)
				s := h.e.tableSelection
				if s != nil && s.cellRegion && s.focusRow != tc.row {
					assertCellRegionFocus(t, h, s.focusRow, s.focusCol)
					return
				}
				if s != nil && s.cellRegion && s.focusCol == tc.lastCol {
					before := h.e.tableNavigationState()
					h.e.modalText(tc.text)
					s = h.e.tableSelection
					if s == nil || !s.cellRegion || s.focusRow == tc.row {
						t.Fatalf("horizontal boundary motion did not cross to adjacent row: %+v", s)
					}
					assertCellRegionFocus(t, h, s.focusRow, s.focusCol)
					opposite := "h"
					if tc.text == "h" {
						opposite = "l"
					}
					h.e.modalText(opposite)
					if !sameTableNavigationState(h.e.tableNavigationState(), before) {
						t.Fatalf("opposite horizontal motion did not restore the prior cell focus")
					}
					return
				}
			}
			t.Fatalf("did not reach horizontal wrap from (%d,%d): selection=%+v", tc.row, tc.col, h.e.tableSelection)
		})
	}
}

func TestLowercaseVHeaderRegionExitThenReverseIntoLaterRowTracksCaret(t *testing.T) {
	src := "Before paragraph.\n\n" + bidirectionalTableSource + "\n\nAfter paragraph."
	h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
	h.e.SetKeymap("vim")
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { h.e.View().Style(style.Grow(1)) })
	}, 1040, 680)
	h.frame()
	h.e.Focus()
	h.frame()
	documentTestTable(t, h.e)
	clickTableCellAtPoint(t, h, 1, 3, 0.55, 0.78)
	physicalVimStep(t, h, ui.KeyV, "v")
	for i := 0; i < 100; i++ {
		physicalVimStep(t, h, ui.KeyH, "h")
		if s := h.e.tableSelection; s != nil && s.cellRegion && s.focusRow == 1 && s.focusCol == 0 {
			break
		}
		if i == 99 {
			t.Fatalf("could not reach first body cell: %+v", h.e.tableSelection)
		}
	}
	physicalVimStep(t, h, ui.KeyH, "h") // Header row, first column.
	assertCellRegionFocus(t, h, 0, 0)
	if s := h.e.tableSelection; s.firstIndex() != 0 || s.lastIndex() != 1 {
		t.Fatalf("header/body region was not selected before leaving: %+v", s)
	}
	physicalVimStep(t, h, ui.KeyH, "h") // Leave table to preceding document text.
	if h.e.tableSelection != nil || h.e.tableDocumentRegion == nil || h.e.tableDocumentRegion.firstIndex() != 0 || h.e.tableDocumentRegion.lastIndex() != 1 {
		t.Fatalf("leaving table did not preserve rows 0-1: active=%+v document=%+v", h.e.tableSelection, h.e.tableDocumentRegion)
	}
	physicalVimStep(t, h, ui.KeyL, "l") // Exact inverse of the table exit.
	assertCellRegionFocus(t, h, 0, 0)
	physicalVimStep(t, h, ui.KeyJ, "j")
	assertCellRegionFocus(t, h, 1, 0)
	physicalVimStep(t, h, ui.KeyJ, "j")
	assertCellRegionFocus(t, h, 2, 0)
	if s := h.e.tableSelection; s.firstIndex() != 1 || s.lastIndex() != 2 {
		t.Fatalf("row-2 caret retained stale header/body bounds: %+v", s)
	}
}

func TestLowercaseVReenteredTableReprojectsSuspendedRegionToCaret(t *testing.T) {
	src := "Before paragraph.\n\n" + bidirectionalTableSource + "\n\nAfter paragraph."
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][3].start)
	h.e.modalText("v")
	for i := 0; i < 100; i++ {
		h.e.modalText("h")
		if s := h.e.tableSelection; s != nil && s.cellRegion && s.focusRow == 1 && s.focusCol == 0 {
			break
		}
		if i == 99 {
			t.Fatalf("could not reach first body cell: %+v", h.e.tableSelection)
		}
	}
	h.e.modalText("h") // Include the header row.
	h.e.modalText("h") // Exit to text before the table.
	if h.e.tableSelection != nil || h.e.tableDocumentRegion == nil {
		t.Fatalf("expected suspended table region after exit: active=%+v document=%+v", h.e.tableSelection, h.e.tableDocumentRegion)
	}
	anchorRow, anchorCol := h.e.tableDocumentRegion.anchorRow, h.e.tableDocumentRegion.anchorCol
	if h.e.Session.Selection().Anchor < table.lineStart || h.e.Session.Selection().Anchor > blockEnd(h.e.Source(), table) {
		t.Fatalf("table anchor was not preserved in mixed selection: anchor=%d table=[%d,%d)", h.e.Session.Selection().Anchor, table.lineStart, blockEnd(h.e.Source(), table))
	}
	var external, suspendedStructure bool
	for _, part := range h.e.selectionParts() {
		external = external || part.structure == nil && part.source.Start < table.lineStart
		suspendedStructure = suspendedStructure || part.structure != nil && part.structure.focusRow == 0 && part.structure.focusCol == 0
	}
	if !external || !suspendedStructure {
		t.Fatalf("suspended selection lost external text or table region: parts=%+v", h.e.selectionParts())
	}

	// Move through the outside paragraph and back into the table with physical
	// Visual j input. Once the caret re-enters, resume the suspended rectangle
	// from its original anchor and continue vertically by whole cells.
	for i := 0; i < 8; i++ {
		physicalVimStep(t, h, ui.KeyJ, "j")
		_, caretRow, caretCol := cellAt(table, h.e.Caret())
		if h.e.tableSelection == nil {
			if caretRow >= 0 {
				t.Fatalf("caret entered table cell (%d,%d) without resuming a cell region: document=%+v", caretRow, caretCol, h.e.tableDocumentRegion)
			}
			if h.e.tableDocumentRegion == nil {
				t.Fatalf("outside movement discarded suspended table region at step %d", i+1)
			}
			continue
		}
		if h.e.tableSelection.anchorRow != anchorRow || h.e.tableSelection.anchorCol != anchorCol {
			t.Fatalf("reentry changed the original table anchor: got (%d,%d), want (%d,%d)", h.e.tableSelection.anchorRow, h.e.tableSelection.anchorCol, anchorRow, anchorCol)
		}
		if h.e.tableDocumentRegion != nil {
			t.Fatalf("reentered table retained a second frozen region: %+v", h.e.tableDocumentRegion)
		}
		assertCellRegionFocus(t, h, h.e.tableSelection.focusRow, h.e.tableSelection.focusCol)
		if h.e.tableSelection.focusRow == 2 {
			if s := h.e.tableSelection; s.firstIndex() != min(anchorRow, 2) || s.lastIndex() != max(anchorRow, 2) {
				t.Fatalf("reentered region retained stale header/body bounds: %+v", s)
			}
			return
		}
	}
	t.Fatalf("Visual j did not reenter the table and reach row 2: caret=%d active=%+v document=%+v", h.e.Caret(), h.e.tableSelection, h.e.tableDocumentRegion)
}

func TestMixedSelectionReenteredCellRegionThemeShots(t *testing.T) {
	src := "Before paragraph.\n\n" + bidirectionalTableSource + "\n\nAfter paragraph."
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 18, MaxWidth: 820, PadX: 32})}
			h.e.SetKeymap("vim")
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 1040, 680)
			h.frame()
			h.e.Focus()
			h.frame()
			table := documentTestTable(t, h.e)
			clickTableCellAtPoint(t, h, 1, 3, 0.55, 0.78)
			physicalVimStep(t, h, ui.KeyV, "v")
			for i := 0; i < 100; i++ {
				physicalVimStep(t, h, ui.KeyH, "h")
				if s := h.e.tableSelection; s != nil && s.cellRegion && s.focusRow == 1 && s.focusCol == 0 {
					break
				}
				if i == 99 {
					t.Fatalf("could not reach first body cell: %+v", h.e.tableSelection)
				}
			}
			physicalVimStep(t, h, ui.KeyH, "h")
			physicalVimStep(t, h, ui.KeyH, "h") // Suspend the region outside the table.
			focus := table.tab.rows[2][0]
			h.e.setCaret(focus.start+2, true)
			assertCellRegionFocus(t, h, 2, 0)
			if s := h.e.tableSelection; s.firstIndex() != 1 || s.lastIndex() != 2 {
				t.Fatalf("painted region bounds disagree with reentered focus: %+v", s)
			}
			h.shot("reentered-table-region-" + name)
		})
	}
}

func TestSelectAllEndsSuspendedTableRegionSession(t *testing.T) {
	h := newHarness(t, "before\n\n"+bidirectionalTableSource+"\n\nafter")
	table := documentTestTable(t, h.e)
	h.e.setSessionAnchor(0)
	h.e.setSessionHead(table.tab.rows[2][0].start + 2)
	h.e.vimController().SetMode(helix.ModeVisual)
	h.e.tableDocumentRegion = testTableRegion(table, 1, 0, 2, 0, true)
	h.e.tableDocumentRegion.origin = tablemodel.SelectionOriginVisualText

	h.e.SelectAll()
	if h.e.tableDocumentRegion != nil || h.e.tableSelection != nil || h.e.tableBridge != nil || h.e.tableController.NavigationLen() != 0 {
		t.Fatalf("SelectAll retained an earlier table selection session: region=%+v active=%+v bridge=%+v navigation=%d", h.e.tableDocumentRegion, h.e.tableSelection, h.e.tableBridge, h.e.tableController.NavigationLen())
	}
	projected := h.e.tableStructureSelection(table)
	if projected == nil || projected.axis != tableWhole || projected.firstIndex() != 0 || projected.lastIndex() != len(table.tab.rows)-1 {
		t.Fatalf("SelectAll projected a stale partial region instead of the whole table: %+v", projected)
	}
}

func TestCopyTableCellRegionPreservesSourceHeaderInHTML(t *testing.T) {
	h := newHarness(t, "| Head | Other |\n| --- | --- |\n| **bold** | *italic* |\n| tail | <script>x</script> |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)

	h.e.selectTableCellRegion(table, 1, 0, 1, 1)
	if !h.e.Copy() {
		t.Fatal("copy data region failed")
	}
	got, err := h.clip.Read(transfer.HTML)
	if err != nil {
		t.Fatal(err)
	}
	html := string(got)
	if strings.Contains(html, "<th>") || !strings.Contains(html, "<td>") {
		t.Fatalf("data-only region HTML has wrong header semantics: %s", html)
	}
	if strings.Contains(html, "<thead>") || !strings.Contains(html, "<tbody>") {
		t.Fatalf("data-only region retained a synthetic table header: %s", html)
	}
	if !strings.Contains(html, "<strong>bold</strong>") || !strings.Contains(html, "<em>italic</em>") {
		t.Fatalf("inline formatting lost in HTML: %s", html)
	}
	if strings.Contains(html, "<script>") {
		t.Fatalf("raw HTML was emitted from cell content: %s", html)
	}
	markdown, err := h.clip.Read(transfer.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(markdown); !strings.HasPrefix(got, "| **bold** | *italic* |\n|") || strings.Contains(got, "Head") {
		t.Fatalf("Markdown did not serialize only the selected rectangle with its first row as header: %s", got)
	}

	h.e.selectTableCellRegion(table, 0, 0, 0, 0)
	if !h.e.Copy() {
		t.Fatal("copy source header region failed")
	}
	got, err = h.clip.Read(transfer.HTML)
	if err != nil {
		t.Fatal(err)
	}
	html = string(got)
	if !strings.Contains(html, "<th>Head</th>") {
		t.Fatalf("source header was not preserved as th: %s", html)
	}
}

func TestTableCellRegionSelectionThemeShots(t *testing.T) {
	src := "| Header A | Header B | Header C |\n| --- | --- | --- |\n| alpha | beta | gamma |\n| delta | epsilon | zeta |"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 16, MaxWidth: 560, PadX: 24})}
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 720, 400)
			h.frame()
			table := documentTestTable(t, h.e)
			if !h.e.selectTableCellRegion(table, 1, 1, 2, 2) {
				t.Fatal("could not activate cell region")
			}
			caret, ok := h.e.tableSelectionCaretRect()
			if !ok || caret.X < tableContentX(table)+table.geom.colX[2] || caret.X > tableContentX(table)+table.geom.colX[3] || caret.Y < table.y+table.geom.rowY[2] || caret.Y >= table.y+table.geom.rowY[3] {
				t.Fatalf("focus caret escaped focus cell: rect=%+v", caret)
			}
			h.shot("table-region-" + name)
		})
	}
}

func TestMixedDocumentCellRegionThemeShots(t *testing.T) {
	src := "before\n\n| Header A | Header B | Header C |\n| --- | --- | --- |\n| alpha | beta | gamma |\n| delta | epsilon | zeta |\n\nafter"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 16, MaxWidth: 620, PadX: 24})}
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 780, 420)
			h.frame()
			table := documentTestTable(t, h.e)
			h.e.setSessionAnchor(0)
			h.e.setSessionHead(table.tab.rows[1][0].start + 2)
			region := h.e.tableStructureSelection(table)
			if region == nil || !region.cellRegion {
				t.Fatalf("mixed range did not project to cells: %+v", region)
			}
			if a, z := h.e.textSelectionForUnit(&leaf{table: table, start: table.tab.rows[2][2].start, end: table.tab.rows[2][2].end}); a != z {
				t.Fatalf("table text selection leaked under cell mode: [%d,%d)", a, z)
			}
			if a, z := h.e.textSelectionForUnit(h.e.leaves[0]); a == z {
				t.Fatal("external text range disappeared")
			}
			h.shot("mixed-cell-region-" + name)
		})
	}
}

func TestTableMenuFocusUsesActiveRegionSemantics(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| a | b | c |\n| d | e | f |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	if !h.e.selectTableCellRegion(table, 1, 0, 2, 1) {
		t.Fatal("could not select initial region")
	}
	active := *h.e.tableSelection
	h.e.focusTableMenuCell(table, 1, 1)
	if *h.e.tableSelection != active {
		t.Fatalf("menu focus inside region changed active selection: got %+v want %+v", *h.e.tableSelection, active)
	}
	h.e.focusTableMenuCell(table, 2, 2)
	region, ok := h.e.tableSelectionCellRegion(h.e.tableSelection)
	if !ok || region.Anchor.Row != 2 || region.Anchor.Col != 2 || region.Focus.Row != 2 || region.Focus.Col != 2 {
		t.Fatalf("menu focus outside region did not focus its cell: region=%+v ok=%v", region, ok)
	}
}

func TestPointerTableDragUpgradesAndLocksCellRegion(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	cellPoint := func(row, col int) (float32, float32) {
		return table.x + (table.geom.colX[col]+table.geom.colX[col+1])/2,
			table.y + (table.geom.rowY[row]+table.geom.rowY[row+1])/2
	}
	x, y := cellPoint(1, 0)
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x + 1, Y: y})
	if h.e.tableSelection != nil {
		t.Fatal("same-cell drag unexpectedly became a structural selection")
	}
	x, y = cellPoint(2, 2)
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x, Y: y})
	s := h.e.tableSelection
	if s == nil || !s.cellRegion || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != 2 || s.focusCol != 2 {
		t.Fatalf("cross-cell drag did not create the anchored rectangle: %+v", s)
	}
	x, y = cellPoint(1, 0)
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x, Y: y})
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != 1 || s.focusCol != 0 {
		t.Fatalf("returning to anchor lost region mode: %+v", s)
	}
	h.e.input(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: x, Y: y})
	if h.e.pointerDrag.table != nil {
		t.Fatal("pointer-up retained transient table drag state")
	}
}

func TestTableVisualRegionVimMotionAndWholeRow(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[1][1].start)
	h.e.vimController().SetMode(helix.ModeNormal)
	h.e.modalKey(ui.KeyV, ui.Ctrl)
	if s := h.e.tableSelection; s == nil || s.axis != tableCells || s.anchorRow != 1 || s.anchorCol != 1 {
		t.Fatalf("Ctrl+V did not begin at current cell: %+v", s)
	}
	sendVim(h, "lj")
	if s := h.e.tableSelection; s == nil || s.focusRow != 2 || s.focusCol != 2 {
		t.Fatalf("h/j/l motion did not expand cell rectangle: %+v", s)
	}
	h.e.vimController().SetMode(helix.ModeNormal)
	h.e.tableSelection = nil
	h.e.setSessionHead(table.tab.rows[1][1].start)
	sendVim(h, "V")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 {
		t.Fatalf("V did not select full row: %+v", s)
	}
}

func TestTableVisualWholeRowExtendsAndShrinks(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n| 7 | 8 | 9 |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[1][1].start)
	sendVim(h, "Vj")
	s := h.e.tableSelection
	if s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 2 {
		t.Fatalf("Vj did not extend a full-row region: %+v", s)
	}
	sendVim(h, "k")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 {
		t.Fatalf("Vk did not shrink to the anchored row: %+v", s)
	}
}

func TestTableCellRegionVimMotionFourDirections(t *testing.T) {
	for _, tc := range []struct {
		key      string
		row, col int
	}{
		{key: "h", row: 1, col: 0}, {key: "l", row: 1, col: 2},
		{key: "k", row: 0, col: 1}, {key: "j", row: 2, col: 1},
	} {
		t.Run(tc.key, func(t *testing.T) {
			h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n| 7 | 8 | 9 |")
			h.e.SetKeymap("vim")
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			h.e.setSessionHead(table.tab.rows[1][1].start)
			h.e.modalKey(ui.KeyV, ui.Ctrl)
			sendVim(h, tc.key)
			s := h.e.tableSelection
			if s == nil || s.anchorRow != 1 || s.anchorCol != 1 || s.focusRow != tc.row || s.focusCol != tc.col {
				t.Fatalf("motion %s changed wrong region: %+v", tc.key, s)
			}
		})
	}
}

func TestTableCellRegionVimMotionKeepsAnchorAcrossSteps(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n| 7 | 8 | 9 |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[1][1].start)
	h.e.modalKey(ui.KeyV, ui.Ctrl)
	for _, step := range []struct {
		key      string
		row, col int
	}{{"h", 1, 0}, {"k", 0, 0}, {"l", 0, 1}, {"j", 1, 1}} {
		sendVim(h, step.key)
		s := h.e.tableSelection
		if s == nil {
			t.Fatalf("after %s region disappeared", step.key)
		}
		if s.anchorRow != 1 || s.anchorCol != 1 || s.focusRow != step.row || s.focusCol != step.col {
			t.Fatalf("after %s anchor/focus=(%d,%d)/(%d,%d), want (1,1)/(%d,%d)", step.key, s.anchorRow, s.anchorCol, s.focusRow, s.focusCol, step.row, step.col)
		}
	}
}

func TestCellRegionKeepsFocusMotionAcrossFullRowShape(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n| 7 | 8 | 9 |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[1][0].start)
	h.e.modalKey(ui.KeyV, ui.Ctrl)
	steps := []struct {
		key      string
		row, col int
		axis     tableAxis
	}{{"l", 1, 1, tableCells}, {"l", 1, 2, tableRows}, {"j", 2, 2, tableRows}, {"k", 1, 2, tableRows}, {"h", 1, 1, tableCells}, {"k", 0, 1, tableCells}}
	for _, step := range steps {
		sendVim(h, step.key)
		s := h.e.tableSelection
		if s == nil || !s.cellRegion || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != step.row || s.focusCol != step.col || s.axis != step.axis {
			t.Fatalf("after %s got %+v, want focus=(%d,%d) axis=%d with fixed anchor (1,0)", step.key, s, step.row, step.col, step.axis)
		}
	}
}

func TestVimVisualTextSelectionPromotesAcrossCellsAndStaysStructural(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| alpha | beta |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[1][0].start)
	sendVim(h, "v")
	sendVim(h, "l")
	if s := h.e.tableSelection; s != nil && s.cellRegion {
		t.Fatalf("same-cell text motion prematurely promoted: %+v", s)
	}
	anchor := h.e.Session.Selection().Anchor
	for n := 0; n < 30 && (h.e.tableSelection == nil || !h.e.tableSelection.cellRegion); n++ {
		sendVim(h, "l")
	}
	s := h.e.tableSelection
	if s == nil || !s.cellRegion || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != 1 || s.focusCol != 1 {
		t.Fatalf("cross-cell v motion did not promote to rectangle: %+v", s)
	}
	if h.e.Session.Selection().Anchor != anchor {
		t.Fatalf("promotion changed the text anchor offset: %d -> %d", anchor, h.e.Session.Selection().Anchor)
	}
	sendVim(h, "h")
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorCol != 0 || s.focusCol != 0 {
		t.Fatalf("moving back to the origin downgraded Visual selection: %+v", s)
	}
}

func TestCellRegionMotionPastTableEdgesReturnsToDocumentSelection(t *testing.T) {
	for _, tc := range []struct {
		name     string
		row, col int
		key      string
	}{{"left", 1, 0, "h"}, {"right", 1, 1, "l"}, {"up", 0, 0, "k"}, {"down", 1, 0, "j"}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "before\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\nafter")
			h.e.SetKeymap("vim")
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			h.e.setSessionHead(table.tab.rows[tc.row][tc.col].start)
			h.e.modalKey(ui.KeyV, ui.Ctrl)
			sendVim(h, tc.key)
			if s := h.e.tableSelection; s != nil && s.cellRegion {
				t.Fatalf("motion past %s table edge froze structural region: %+v", tc.name, s)
			}
			if h.e.Session.Selection().Anchor == h.e.Caret() {
				t.Fatal("leaving table collapsed the document selection")
			}
		})
	}
}

func TestPointerTableRegionLeavesTableForDocumentSelection(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| 1 | 2 |\n\nparagraph\n\n| C | D |\n| --- | --- |\n| 3 | 4 |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	startX := table.x + (table.geom.colX[0]+table.geom.colX[1])/2
	startY := table.y + (table.geom.rowY[1]+table.geom.rowY[2])/2
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: startX, Y: startY})
	other := h.e.leaves[len(h.e.leaves)-1]
	x, y := other.x+other.w/2, other.y+other.h/2
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x, Y: y})
	if h.e.tableSelection != nil {
		t.Fatalf("drag leaving table retained structural selection: %+v", h.e.tableSelection)
	}
	if h.e.Session.Selection().Anchor == h.e.Caret() {
		t.Fatal("drag leaving table did not continue document text selection")
	}
}

func TestCellRegionLeavingTableKeepsMixedTextAndCellParts(t *testing.T) {
	h := newHarness(t, "before\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\nafter")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[0][0].start)
	h.e.modalKey(ui.KeyV, ui.Ctrl)
	sendVim(h, "j")
	if h.e.tableSelection == nil || !h.e.tableSelection.cellRegion {
		t.Fatalf("Ctrl+V + j did not select the two-row region: %+v", h.e.tableSelection)
	}
	// Move below the final body row. The active focus leaves the table, while
	// the table intersection remains a structural part of the document range.
	sendVim(h, "j")
	if h.e.tableSelection != nil || h.e.tableBridge != nil {
		t.Fatalf("leaving the table retained active cell state: region=%+v bridge=%+v", h.e.tableSelection, h.e.tableBridge)
	}
	a, z := h.e.textSelectionRange()
	if a == z {
		t.Fatal("leaving the table did not continue document text selection")
	}
	if projected := h.e.tableStructureSelection(table); projected == nil || !projected.cellRegion {
		t.Fatalf("leaving the table lost its structural segment: text=[%d,%d) table=%+v selected=%q", a, z, projected, h.e.SelectedText())
	}
	if parts := h.e.selectionParts(); len(parts) < 2 {
		t.Fatalf("expected table and outside text parts after leaving: %+v", parts)
	}
	h.shot("mixed-selection-vim-region-left-table")
}

func TestPointerDragIntoTableSplitsTextAndCellSelection(t *testing.T) {
	h := newHarness(t, "before\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\nafter")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	var before *leaf
	for _, l := range h.e.leaves {
		if l.kind != kTable && l.lineStart == 0 {
			before = l
			break
		}
	}
	if before == nil {
		t.Fatal("before-table text leaf not found")
	}
	x := before.x + before.w - 2
	y := before.y + before.h/2
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	cell := table.tab.rows[1][0]
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: table.x + (table.geom.colX[0]+table.geom.colX[1])/2, Y: table.y + (table.geom.rowY[1]+table.geom.rowY[2])/2})
	if a, z := h.e.selection(); a == z || z <= cell.start {
		t.Fatalf("drag did not retain a document text range through the table: [%d,%d)", a, z)
	}
	textA, textZ := h.e.textSelectionForUnit(&leaf{table: table, start: cell.start, end: cell.end})
	if textA != textZ || h.e.tableStructureSelection(table) == nil {
		t.Fatalf("table intersection did not take structural ownership: projected=%+v text=[%d,%d) selected=%q", h.e.tableStructureSelection(table), textA, textZ, h.e.SelectedText())
	}
}

func TestPointerCellDragLeavingTableKeepsMixedParts(t *testing.T) {
	h := newHarness(t, "| A | B | C | D |\n| --- | --- | --- | --- |\n| a | b | c | d |\n| e | f | g | h |\n| i | j | k | l |\n\nafter")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[2][3]
	x := table.x + (table.geom.colX[3]+table.geom.colX[4])/2
	y := table.y + (table.geom.rowY[2]+table.geom.rowY[3])/2
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	x, y = table.x+(table.geom.colX[0]+table.geom.colX[1])/2, table.y+(table.geom.rowY[1]+table.geom.rowY[2])/2
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: x, Y: y})
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorRow != 2 || s.anchorCol != 3 || s.focusRow != 1 || s.focusCol != 0 {
		t.Fatalf("cross-cell drag did not start cell region: %+v", s)
	}
	want := *h.e.tableSelection
	var after *leaf
	for _, l := range h.e.leaves {
		if l.lineStart > table.lineStart && l.kind != kTable {
			after = l
		}
	}
	if after == nil {
		t.Fatal("after-table leaf not found")
	}
	h.e.input(ui.InputEvent{Kind: inputPointerMove, Button: 0, X: after.x + after.w/2, Y: after.y + after.h/2})
	if h.e.tableSelection != nil {
		t.Fatalf("pointer leaving the table kept cell state: %+v", h.e.tableSelection)
	}
	if a, z := h.e.selection(); a == z {
		t.Fatal("pointer leaving table collapsed the document text range")
	}
	if projected := h.e.tableStructureSelection(table); projected == nil || !projected.cellRegion || projected.anchorRow != want.anchorRow || projected.anchorCol != want.anchorCol || projected.focusRow != want.focusRow || projected.focusCol != want.focusCol {
		t.Fatalf("pointer range lost its table region: %+v", projected)
	}
	if a, z := h.e.textSelectionForUnit(&leaf{table: table, start: cell.start, end: cell.end}); a != z {
		t.Fatal("ordinary text highlighting remained active in the table")
	}
	outerText := false
	for _, part := range h.e.selectionParts() {
		outerText = outerText || part.structure == nil
	}
	if !outerText {
		t.Fatalf("pointer range lost its outside text segment: %+v", h.e.selectionParts())
	}
	h.shot("mixed-selection-pointer-region-left-table")
}

func TestVVisualCrossCellThenLeaveTableKeepsCellProjection(t *testing.T) {
	h := newHarness(t, "before\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\nafter")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionHead(table.tab.rows[0][0].start)
	h.e.vimController().SetMode(helix.ModeNormal)
	sendVim(h, "v")
	for i := 0; i < 40 && (h.e.tableSelection == nil || !h.e.tableSelection.cellRegion); i++ {
		h.e.modalText("l")
	}
	if s := h.e.tableSelection; s == nil || !s.cellRegion {
		t.Fatalf("v motion did not upgrade text selection across cells: %+v", s)
	}
	// Move below the last row. The explicit region ends, but range projection
	// can reconstruct a second table selection from the document endpoints.
	h.e.modalText("j")
	h.e.modalText("j")
	if h.e.tableSelection != nil {
		t.Fatalf("leaving table kept explicit cell state: %+v", h.e.tableSelection)
	}
	if a, z := h.e.selection(); a == z {
		t.Fatal("leaving table collapsed text selection")
	}
	if projected := h.e.tableStructureSelection(table); projected == nil || !projected.cellRegion {
		t.Fatalf("v path lost table cell segment after leaving: %+v selected=%q", projected, h.e.SelectedText())
	}
}

func TestWholeTableDocumentRangeProjectsOnlyWholeTableShape(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| 1 | 2 |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.Select(table.lineStart, blockEnd(h.e.Source(), table))
	projected := h.e.tableStructureSelection(table)
	if projected == nil || projected.axis != tableWhole {
		t.Fatalf("whole-table document range did not project whole-table shape: %+v", projected)
	}
	for _, row := range table.tab.rows {
		for _, cell := range row {
			if a, z := h.e.textSelectionForUnit(&leaf{table: table, start: cell.start, end: cell.end}); a != z {
				t.Fatalf("whole-table shape did not cover overlapping text selection: cell=[%d,%d) text=[%d,%d)", cell.start, cell.end, a, z)
			}
		}
	}
}

func TestPartialDocumentTextSelectionDoesNotProjectCellShapeOverBodyText(t *testing.T) {
	const src = "| Header A | Header B |\n| --- | --- |\n| alpha | beta |\n| gamma | delta |"
	h := newHarness(t, src)
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	body := table.tab.rows[1][0]
	// This range fully covers the header row and continues into a body cell,
	// matching the screenshot's outlined row plus highlighted cell contents.
	h.e.Select(table.lineStart, body.start+len("alpha"))
	if h.e.tableSelection != nil {
		t.Fatalf("document text selection unexpectedly became persistent cell state: %+v", h.e.tableSelection)
	}
	if projected := h.e.tableStructureSelection(table); projected != nil {
		t.Fatalf("partial document selection projected a header row over text: %+v", projected)
	}
	var bodyUnit *leaf
	for _, u := range h.e.units() {
		if u.table == table && u.start <= body.start && u.end >= body.end {
			bodyUnit = u
			break
		}
	}
	if bodyUnit == nil {
		t.Fatal("could not find rendered body-cell unit")
	}
	a, z := h.e.textSelectionForUnit(bodyUnit)
	if a == z || !strings.Contains(h.e.Source()[a:z], "alpha") {
		t.Fatalf("body text selection was lost: [%d,%d) %q", a, z, h.e.Source()[a:z])
	}
}

func TestPartialDocumentTextRangeEndingAtTableEndDoesNotProjectCells(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| alpha | beta |\n| gamma | delta |\n\nafter")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	start := table.tab.rows[1][0].start + 2
	h.e.Select(start, blockEnd(h.e.Source(), table))
	if a, z := h.e.selection(); a == z {
		t.Fatal("document text range collapsed")
	}
	if projected := h.e.tableStructureSelection(table); projected != nil {
		t.Fatalf("text range ending at table edge was projected into cells: %+v", projected)
	}
	if a, z := h.e.textSelectionForUnit(&leaf{table: table, start: table.tab.rows[1][0].start, end: table.tab.rows[1][0].end}); a == z {
		t.Fatal("partial text selection through table was hidden")
	}
}

func TestCellRegionAndDormantTextRangeRemainVisuallyExclusive(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| alpha | beta | gamma |\n| delta | epsilon | zeta |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	start := table.tab.rows[1][0].start
	h.e.setSessionHead(start)
	h.e.vimController().SetMode(helix.ModeNormal)
	sendVim(h, "v")
	for i := 0; i < 40 && h.e.tableSelection == nil; i++ {
		h.e.modalText("l")
	}
	if s := h.e.tableSelection; s == nil || !s.cellRegion {
		t.Fatalf("v + l did not promote to a cell region: %+v", s)
	}
	if a, z := h.e.textSelectionRange(); a != z {
		t.Fatalf("ordinary text range remained active under a cell region: [%d,%d)", a, z)
	}
	if a, z := h.e.selection(); a == z {
		t.Fatal("cell region did not expose its structural source range")
	}
	if got := h.e.SelectedText(); got == "alpha" {
		t.Fatalf("cell region still reported dormant text selection: %q", got)
	}
}

func TestMixedCutClearsOnlySelectedCellsAndUndoRestoresDocument(t *testing.T) {
	const src = "outside\n\n| A | B | C |\n| --- | --- | --- |\n| a | b | c |\n| d | e | f |\n\nafter"
	h := newHarness(t, src)
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	// A document range from before the table into row two projects a 2x2
	// cell rectangle while retaining the leading paragraph as a text segment.
	h.e.setSessionAnchor(0)
	h.e.setSessionHead(table.tab.rows[1][1].end)
	h.e.tableSelection = nil
	if s := h.e.tableStructureSelection(table); s == nil || !s.cellRegion || s.anchorRow != 0 || s.anchorCol != 0 || s.focusRow != 1 || s.focusCol != 1 {
		t.Fatalf("mixed range did not project its expected rectangle: %+v", s)
	}
	if !h.e.Cut() {
		t.Fatal("mixed selection cut did not copy")
	}
	markdown, err := h.clip.Read(transfer.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	md := string(markdown)
	if !strings.Contains(md, "outside") || !strings.Contains(md, "| A | B |") || !strings.Contains(md, "| a | b |") || strings.Contains(md, "| C |") || strings.Contains(md, "| c |") {
		t.Fatalf("mixed clipboard did not preserve outside text and only the selected matrix: %q", md)
	}
	html, err := h.clip.Read(transfer.HTML)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "<table>") || !strings.Contains(string(html), "outside") {
		t.Fatalf("mixed HTML clipboard lost text or table semantics: %s", html)
	}
	if strings.Contains(h.e.Source(), "outside") || strings.Contains(h.e.Source(), "| a | b |") || !strings.Contains(h.e.Source(), "|  |  | c |") || !strings.Contains(h.e.Source(), "| d | e | f |") {
		t.Fatalf("cut did not delete external text and only the selected rectangle: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("one undo did not restore the complete mixed cut: %q", h.e.Source())
	}
}

func TestMixedStructuralCutKeepsTableShapeAndUndo(t *testing.T) {
	const src = "outside\n\n| A | B | C |\n| --- | --- | --- |\n| a | b | c |\n| d | e | f |\n\nafter"
	for _, tc := range []struct {
		name   string
		region func(*leaf) *tableSelection
		check  func(*testing.T, *Editor)
	}{
		{
			name:   "row",
			region: func(t *leaf) *tableSelection { return testTableRegion(t, 1, 0, 1, 2, true) },
			check: func(t *testing.T, e *Editor) {
				if !strings.Contains(e.Source(), "| d | e | f |") || strings.Contains(e.Source(), "| a | b | c |") {
					t.Fatalf("row cut has wrong contents: %q", e.Source())
				}
			},
		},
		{
			name:   "column",
			region: func(t *leaf) *tableSelection { return testTableRegion(t, 0, 1, 2, 1, true) },
			check: func(t *testing.T, e *Editor) {
				table := documentTestTable(t, e)
				if table.tab.cols() != 2 || e.Source()[table.tab.rows[0][1].start:table.tab.rows[0][1].end] != "C" {
					t.Fatalf("column cut did not preserve remaining columns: %q", e.Source())
				}
			},
		},
		{
			name:   "whole table",
			region: func(t *leaf) *tableSelection { return testTableRegion(t, 0, 0, 2, 2, true) },
			check: func(t *testing.T, e *Editor) {
				if strings.Contains(e.Source(), "| A |") || strings.Contains(e.Source(), "| a |") {
					t.Fatalf("whole table was not removed: %q", e.Source())
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, src)
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			h.e.setSessionSelection(0, len(h.e.Source()))
			region := tc.region(table)
			h.e.tableDocumentRegion = region
			if !h.e.Cut() {
				t.Fatal("mixed structural cut did not copy")
			}
			tc.check(t, h.e)
			if strings.Contains(h.e.Source(), "outside") || strings.Contains(h.e.Source(), "after") {
				t.Fatalf("outside text was not deleted: %q", h.e.Source())
			}
			if !h.e.Undo() || h.e.Source() != src {
				t.Fatalf("one undo failed to restore source: %q", h.e.Source())
			}
			if tc.name == "row" || tc.name == "column" || tc.name == "whole table" {
				if got := h.e.tableStructureSelection(documentTestTable(t, h.e)); got == nil || got.axis != region.axis || got.anchorRow != region.anchorRow || got.anchorCol != region.anchorCol || got.focusRow != region.focusRow || got.focusCol != region.focusCol {
					t.Fatalf("undo did not restore the table region: got=%+v want=%+v", got, region)
				}
				if !h.e.Redo() || h.e.tableDocumentRegion != nil {
					t.Fatalf("redo did not restore the collapsed post-cut region state: %+v", h.e.tableDocumentRegion)
				}
			}
		})
	}
}

func TestTableCellRegionMatrixAndClear(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| :--- | :---: | ---: |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |")
	h.e.layoutIfNeeded()
	var table *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			table = l
			break
		}
	}
	if table == nil {
		t.Fatal("table did not parse")
	}
	r := tablemodel.Selection{LineStart: table.lineStart, Anchor: tablemodel.Cell{Row: 1, Col: 0}, Focus: tablemodel.Cell{Row: 2, Col: 1}, CellRegion: true}
	m := h.e.tableCellMatrix(table, r)
	if m == nil || len(m.Cells) != 2 || len(m.Cells[0]) != 2 || m.Cells[0][0] != "1" || m.Cells[1][1] != "5" {
		t.Fatalf("matrix=%+v", m)
	}
	if m.Alignments[0] != tablemodel.Alignment(table.tab.align[0]) || m.Alignments[1] != tablemodel.Alignment(table.tab.align[1]) {
		t.Fatalf("alignment lost: %v", m.Alignments)
	}
	if !h.e.clearTableCellRegion(table, r) {
		t.Fatal("clear did not apply")
	}
	if len(table.tab.rows) != 3 || table.tab.cols() != 3 {
		t.Fatalf("dimensions changed: rows=%d cols=%d", len(table.tab.rows), table.tab.cols())
	}
	if got := h.e.Source(); got != "| A | B | C |\n| :--- | :---: | ---: |\n|  |  | 3 |\n|  |  | 6 |" {
		t.Fatalf("clear source=%q", got)
	}
}

func TestReplaceTableCellRegionExpandsAndClearsSelectionRemainder(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | ---: |\n| 1 | 2 |\n| 3 | 4 |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	region := tablemodel.Selection{LineStart: table.lineStart, Anchor: tablemodel.Cell{Row: 1, Col: 0}, Focus: tablemodel.Cell{Row: 1, Col: 1}, CellRegion: true}
	matrix := &tableCellMatrix{Cells: [][]string{{"x", "y", "z"}, {"q", "r", "s"}}, Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentRight, tablemodel.AlignmentCenter}}
	if !h.e.replaceTableCellRegion(table, region, matrix) {
		t.Fatal("replace did not apply")
	}
	h.e.layoutIfNeeded()
	updated := documentTestTable(t, h.e)
	if len(updated.tab.rows) != 3 || updated.tab.cols() != 3 {
		t.Fatalf("table dimensions=%dx%d, want 3x3", len(updated.tab.rows), updated.tab.cols())
	}
	if got := h.e.Source(); got != "| A | B |  |\n| :--- | ---: | :---: |\n| x | y | z |\n| q | r | s |" {
		t.Fatalf("replace source=%q", got)
	}
}

func TestTableCellRegionCaretStaysInsideFocusCell(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	if !h.e.selectTableCellRegion(table, 0, 0, 1, 2) {
		t.Fatal("could not select region")
	}
	caret, ok := h.e.tableSelectionCaretRect()
	if !ok {
		t.Fatal("region caret geometry unavailable")
	}
	wantX := tableContentX(table) + table.geom.colX[2]
	if caret.X != wantX || caret.X >= tableContentX(table)+table.geom.w {
		t.Fatalf("caret x=%v want focus cell start %v within table ending %v", caret.X, wantX, tableContentX(table)+table.geom.w)
	}
}

func TestSelectTableCellRegionClearsTextSelectionFlags(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | --- |\n| 1 | 2 |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.setSessionSelection(table.tab.rows[1][0].start, table.tab.rows[1][1].end)
	h.e.setSessionInclusive(true)
	h.e.setSessionLinewise(true)
	h.e.vimController().SetLinewise(true)
	if !h.e.selectTableCellRegion(table, 1, 0, 1, 1) {
		t.Fatal("select region failed")
	}
	if h.e.Session.Selection().Inclusive || h.e.Session.Selection().Linewise || h.e.vimController().View().Linewise {
		t.Fatalf("text selection flags remained active: inclusive=%v linewise=%v modal.line=%v", h.e.Session.Selection().Inclusive, h.e.Session.Selection().Linewise, h.e.vimController().View().Linewise)
	}
	if a, z := h.e.textSelectionRange(); a != z {
		t.Fatalf("text selection stayed active under cell region: [%d,%d)", a, z)
	}
	if s := h.e.tableSelection; s == nil || !s.cellRegion {
		t.Fatalf("cell region did not become active: %+v", s)
	}
}

func TestTableCellRegionPasteReplacesSelectionAndUndoRestores(t *testing.T) {
	const src = "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |"
	h := newHarness(t, src)
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.selectTableCellRegion(table, 1, 0, 2, 1)
	h.e.modal.registerTable = tablemodel.NewRegister(tableCells, [][]string{{"x"}}, tableAlignmentsFromParser([]syntax.IncrementalAlign{syntax.IncrementalAlignCenter}), nil, false, true, false)
	if !h.e.pasteTableRegister(false) {
		t.Fatal("paste into active region failed")
	}
	want := "| A | B | C |\n| :---: | --- | --- |\n| x |  | 3 |\n|  |  | 6 |"
	if h.e.Source() != want {
		t.Fatalf("region replacement=%q want %q", h.e.Source(), want)
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("Undo did not restore source: %q", h.e.Source())
	}
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != 2 || s.focusCol != 1 {
		t.Fatalf("Undo did not restore canonical region state: %+v", s)
	}
	if !h.e.Redo() || h.e.Source() != want {
		t.Fatalf("Redo did not restore replacement: %q", h.e.Source())
	}
	if h.e.tableSelection != nil {
		t.Fatalf("Redo retained a stale active region: %+v", h.e.tableSelection)
	}
}

func TestTableCellRegionPutBeforeAndAfterCurrentCell(t *testing.T) {
	for _, before := range []bool{true, false} {
		t.Run(map[bool]string{true: "P", false: "p"}[before], func(t *testing.T) {
			h := newHarness(t, "| A | B |\n| --- | --- |\n| 1 | 2 |")
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			h.e.setSessionHead(table.tab.rows[1][0].start)
			h.e.modal.registerTable = tablemodel.NewRegister(tableCells, [][]string{{"x", "y"}}, tableAlignmentsFromParser([]syntax.IncrementalAlign{syntax.IncrementalAlignLeft, syntax.IncrementalAlignRight}), nil, false, true, false)
			if !h.e.pasteTableRegister(before) {
				t.Fatal("region register put failed")
			}
			want := "| A | B |  |\n| --- | :--- | ---: |\n| 1 | x | y |"
			if before {
				want = "| A | B |\n| :--- | ---: |\n| x | y |"
			}
			if h.e.Source() != want {
				t.Fatalf("put source=%q want %q", h.e.Source(), want)
			}
		})
	}
}

func TestFullHeightCellRegionKeepsColumnInsertRegisterSemantics(t *testing.T) {
	const src = "| A | B |\n| --- | ---: |\n| 1 | 2 |\n| 3 | 4 |"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.selectTableCellRegion(table, 0, 1, 2, 1)
	if !h.e.applyTableSelection(operatorDelete) {
		t.Fatal("delete full-height column region failed")
	}
	reg := h.e.modal.registerTable
	if reg == nil || reg.Axis() != tableColumns || !reg.Region() {
		t.Fatalf("full-height selection did not become structural column register: %+v", reg)
	}
	deleted := h.e.Source()
	if !h.e.putRegister(false, 1) {
		t.Fatal("column register put failed")
	}
	putSource := h.e.Source()
	requireTableValues(t, h, [][]string{{"A", "B"}, {"1", "2"}, {"3", "4"}})
	if !h.e.Undo() || h.e.Source() != deleted {
		t.Fatalf("Undo did not restore deleted-column state: %q", h.e.Source())
	}
	if !h.e.Redo() || h.e.Source() != putSource {
		t.Fatalf("Redo did not restore structural column put: %q", h.e.Source())
	}
}

func TestFullBodyRowCellRegionKeepsStructuralPutSemantics(t *testing.T) {
	for _, before := range []bool{false, true} {
		t.Run(map[bool]string{true: "P", false: "p"}[before], func(t *testing.T) {
			const src = "| A | B |\n| --- | --- |\n| 1 | one |\n| 2 | two |\n| 3 | three |"
			h := newHarness(t, src)
			h.e.SetKeymap("vim")
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			if !h.e.selectTableCellRegion(table, 2, 0, 2, table.tab.cols()-1) {
				t.Fatal("could not select full body row")
			}
			if h.e.tableSelection.axis != tableRows {
				t.Fatalf("full row shape axis=%d, want rows", h.e.tableSelection.axis)
			}
			if !h.e.applyTableSelection(operatorDelete) {
				t.Fatal("delete selected row failed")
			}
			reg := h.e.modal.registerTable
			if reg == nil || reg.Axis() != tableRows || !reg.Region() {
				t.Fatalf("full row register=%+v, want rectangular row register", reg)
			}
			deleted := h.e.Source()
			if !h.e.putRegister(before, 1) {
				t.Fatal("structural row put failed")
			}
			if got := h.e.Source(); strings.Contains(got, "|  |  |") {
				t.Fatalf("row register was pasted as blank cell matrix: %q", got)
			}
			want := [][]string{{"A", "B"}, {"1", "one"}, {"2", "two"}, {"3", "three"}}
			if !before {
				want = [][]string{{"A", "B"}, {"1", "one"}, {"3", "three"}, {"2", "two"}}
			}
			requireTableValues(t, h, want)
			putSource := h.e.Source()
			if !h.e.Undo() || h.e.Source() != deleted {
				t.Fatalf("Undo did not restore deleted-row state: %q", h.e.Source())
			}
			if !h.e.Redo() || h.e.Source() != putSource {
				t.Fatalf("Redo did not restore row put: %q", h.e.Source())
			}
		})
	}
}

func TestTableCellRegionPasteExpandsRowsPreservesCellsAndAlignment(t *testing.T) {
	const src = "| A | B |\n| --- | --- |\n| 1 | keep-1 |\n| 2 | keep-2 |"
	h := newHarness(t, src)
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	h.e.selectTableCellRegion(table, 2, 0, 2, 0)
	h.e.modal.registerTable = tablemodel.NewRegister(
		tableCells, [][]string{{"x", "y"}, {"z", "w"}},
		tableAlignmentsFromParser([]syntax.IncrementalAlign{syntax.IncrementalAlignCenter, syntax.IncrementalAlignRight}),
		nil, false, true, false,
	)
	if !h.e.pasteTableRegister(false) {
		t.Fatal("paste from last body row failed")
	}
	want := "| A | B |\n| :---: | ---: |\n| 1 | keep-1 |\n| x | y |\n| z | w |"
	if h.e.Source() != want {
		t.Fatalf("expanded paste=%q want %q", h.e.Source(), want)
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("Undo did not restore original table: %q", h.e.Source())
	}
	if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorRow != 2 || s.anchorCol != 0 || s.focusRow != 2 || s.focusCol != 0 {
		t.Fatalf("Undo did not restore the paste target region: %+v", s)
	}
	if !h.e.Redo() || h.e.Source() != want {
		t.Fatalf("Redo did not restore expanded table: %q", h.e.Source())
	}
	if h.e.tableSelection != nil {
		t.Fatalf("Redo retained a stale active region: %+v", h.e.tableSelection)
	}
}

// These cases go through Tester so the pointer is transformed by the real UI
// scroll and element coordinate path before the editor receives it.
func TestPointerTableCellDragFromInlineContentUsesRealHarnessDispatch(t *testing.T) {
	cases := []struct {
		name, content, wantLink string
	}{
		{name: "plain text", content: "plain"},
		{name: "wiki link", content: "[[Target]]", wantLink: "wiki:Target"},
		{name: "inline code", content: "`code`"},
		{name: "markdown link", content: "[link](https://example.test)", wantLink: "https://example.test"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "Before.\n\n| A | B | C |\n| --- | --- | --- |\n| " + tc.content + " | target | third |"
			h := newHarness(t, src)
			h.e.layoutIfNeeded()
			table := documentTestTable(t, h.e)
			cell := table.tab.rows[1][0]
			startX, startY, ok := pointerOnCellContent(h.e, table, cell, tc.wantLink)
			if !ok {
				t.Fatalf("could not find display point for cell content %q (linkAt=%q)", tc.content, tc.wantLink)
			}
			row, col, inside := tableCellIndexAt(table, startX, startY)
			if !inside || row != 1 || col != 0 {
				t.Fatalf("source point (%v,%v) hit (%d,%d,%v), want row 1 col 0", startX, startY, row, col, inside)
			}
			if tc.wantLink != "" && h.e.linkAt(h.e.hitTest(startX, startY)) != tc.wantLink {
				t.Fatalf("source point did not hit link: got %q want %q", h.e.linkAt(h.e.hitTest(startX, startY)), tc.wantLink)
			}

			// Tester takes viewport coordinates; the table is below the lead-in
			// paragraph, so map its document point back to the viewport.
			screenX, screenY := startX, startY-h.e.scroll.Y()
			h.tt.Press(ui.Point{X: screenX, Y: screenY}, 0)
			captureAfterDown := snapshotPointerTableDrag(h.e)
			t.Logf("down: %s", captureAfterDown)
			if h.e.pointerDrag.table == nil || h.e.pointerDrag.table.crossed || h.e.tableSelection != nil {
				t.Fatalf("pointer down failed to capture a cell drag: %s", captureAfterDown)
			}

			// A move inside the same cell must remain an ordinary text drag.
			h.tt.MoveTo(ui.Point{X: screenX + 1, Y: screenY})
			t.Logf("same-cell move: %s", snapshotPointerTableDrag(h.e))
			if h.e.pointerDrag.table == nil || h.e.pointerDrag.table.crossed || h.e.tableSelection != nil {
				t.Fatalf("same-cell move changed structural state: %s", snapshotPointerTableDrag(h.e))
			}

			target := table.tab.rows[1][2]
			targetX := table.x + (table.geom.colX[2]+table.geom.colX[3])/2
			targetY := table.y + (table.geom.rowY[1]+table.geom.rowY[2])/2
			h.tt.MoveTo(ui.Point{X: targetX, Y: targetY - h.e.scroll.Y()})
			t.Logf("cross-cell move: %s", snapshotPointerTableDrag(h.e))
			if s := h.e.tableSelection; s == nil || !s.cellRegion || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != 1 || s.focusCol != 2 {
				t.Fatalf("cross-cell move failed to select the rectangle: state=%s selection=%+v target=%+v", snapshotPointerTableDrag(h.e), s, target)
			}
			if h.e.pointerDrag.table == nil || !h.e.pointerDrag.table.crossed {
				t.Fatalf("crossed capture did not stay latched: %s", snapshotPointerTableDrag(h.e))
			}

			h.tt.Release(ui.Point{X: targetX, Y: targetY - h.e.scroll.Y()})
			t.Logf("release: %s", snapshotPointerTableDrag(h.e))
			if h.e.pointerDrag.table != nil {
				t.Fatalf("pointer release retained transient capture: %s", snapshotPointerTableDrag(h.e))
			}
			if s := h.e.tableSelection; s == nil || !s.cellRegion || s.focusCol != 2 {
				t.Fatalf("pointer release discarded the cell region: %+v", s)
			}
		})
	}
}

func TestPointerTableSourceActionPressDoesNotStartCellDrag(t *testing.T) {
	h := newHarness(t, "Before.\n\n| A | B |\n| --- | --- |\n| one | two |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	cellX := table.x + (table.geom.colX[0]+table.geom.colX[1])/2
	cellY := table.y + (table.geom.rowY[1]+table.geom.rowY[2])/2 - h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: cellX, Y: cellY})
	h.frame() // reveal the table's source action
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the table's source action is missing; texts=%v", h.tt.Texts())
	}
	x, y := action.X+action.W/2, action.Y+action.H/2
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	t.Logf("source-action down: %s", snapshotPointerTableDrag(h.e))
	if h.e.pointerDrag.table != nil || h.e.pointerDrag.active {
		t.Fatalf("source action press entered cell drag: %s", snapshotPointerTableDrag(h.e))
	}
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	t.Logf("source-action release: %s", snapshotPointerTableDrag(h.e))
	var source *leaf
	for _, candidate := range h.e.leaves {
		if candidate.lineStart == table.lineStart {
			source = candidate
			break
		}
	}
	if source == nil || source.kind != kRaw {
		t.Fatalf("source action did not show table source: leaf=%+v", source)
	}
}

func pointerOnCellContent(e *Editor, table, cell *leaf, wantLink string) (float32, float32, bool) {
	// Brute force display pixels instead of guessing source character widths;
	// this correctly handles hidden Markdown delimiters and shortened aliases.
	for y := cell.y + 2; y < cell.y+cell.h-1; y++ {
		for x := cell.x + 2; x < cell.x+cell.w-2; x++ {
			row, col, inside := tableCellIndexAt(table, x, y)
			if !inside || row != 1 || col != 0 {
				continue
			}
			off := e.hitTest(x, y)
			if off < cell.start || off > cell.end {
				continue
			}
			if wantLink != "" && e.linkAt(off) != wantLink {
				continue
			}
			return x, y, true
		}
	}
	return 0, 0, false
}

func snapshotPointerTableDrag(e *Editor) string {
	capture := "nil"
	if d := e.pointerDrag.table; d != nil {
		capture = fmt.Sprintf("line=%d anchor=(%d,%d) crossed=%v", d.lineStart, d.anchorRow, d.anchorCol, d.crossed)
	}
	selection := "nil"
	if s := e.tableSelection; s != nil {
		selection = fmt.Sprintf("cellRegion=%v axis=%d anchor=(%d,%d) focus=(%d,%d)", s.cellRegion, s.axis, s.anchorRow, s.anchorCol, s.focusRow, s.focusCol)
	}
	return fmt.Sprintf("capture={%s} dragging=%v selection={%s} bridge=%+v text=[%d,%d)", capture, e.pointerDrag.active, selection, e.tableBridge, e.Session.Selection().Anchor, e.Caret())
}

func TestTableCellRegionBoundsNormalizeReverseAnchor(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| :--- | :---: | ---: |\n| a | b | c |\n| d | e | f |\n| g | h | i |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	region := tablemodel.Selection{LineStart: table.lineStart, Anchor: tablemodel.Cell{Row: 2, Col: 2}, Focus: tablemodel.Cell{Row: 1, Col: 1}, CellRegion: true}
	top, left, bottom, right := tableRegionBounds(region)
	if [4]int{top, left, bottom, right} != [4]int{1, 1, 2, 2} {
		t.Fatalf("reverse bounds=%v, want [1 1 2 2]", [4]int{top, left, bottom, right})
	}
	matrix := h.e.tableCellMatrix(table, region)
	if matrix == nil {
		t.Fatal("reverse region did not produce a matrix")
	}
	want := [][]string{{"b", "c"}, {"e", "f"}}
	if !reflect.DeepEqual(matrix.Cells, want) {
		t.Fatalf("reverse region cells=%v, want %v", matrix.Cells, want)
	}
	wantAlign := []tablemodel.Alignment{tablemodel.Alignment(table.tab.align[1]), tablemodel.Alignment(table.tab.align[2])}
	if !reflect.DeepEqual(matrix.Alignments, wantAlign) {
		t.Fatalf("reverse region alignment=%v, want %v", matrix.Alignments, wantAlign)
	}
}

func TestTableCellRegionMatrixPreservesEmptyCellsAndRejectsOtherTable(t *testing.T) {
	h := newHarness(t, "| A | B |\n| --- | ---: |\n|  | x |\n| y |  |\n\n| C |\n| --- |\n| z |")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	region := tablemodel.Selection{LineStart: table.lineStart, Anchor: tablemodel.Cell{Row: 1, Col: 0}, Focus: tablemodel.Cell{Row: 2, Col: 1}, CellRegion: true}
	matrix := h.e.tableCellMatrix(table, region)
	want := [][]string{{"", "x"}, {"y", ""}}
	if matrix == nil || !reflect.DeepEqual(matrix.Cells, want) {
		t.Fatalf("empty-cell matrix=%+v, want cells %v", matrix, want)
	}
	region.LineStart++
	if got := h.e.tableCellMatrix(table, region); got != nil {
		t.Fatalf("region for a different table unexpectedly resolved: %+v", got)
	}
}

func TestEveryColumnHandleKeepsPointerCaptureAcrossPressedFrames(t *testing.T) {
	const target = "| A | B | C |\n| :--- | :---: | ---: |\n| one | two | three |"
	for _, precedingTable := range []bool{false, true} {
		for col := 0; col < 3; col++ {
			t.Run(fmt.Sprintf("preceding-table=%v/column=%d", precedingTable, col+1), func(t *testing.T) {
				src := target + "\n\nafter"
				if precedingTable {
					src = "| Before |\n| --- |\n| keep |\n\n" + src
				}
				h := newHarness(t, src)
				var table *leaf
				for _, l := range h.e.leaves {
					if l.kind == kTable {
						table = l
					}
				}
				x := table.x + (table.geom.colX[col]+table.geom.colX[col+1])/2
				y := table.y - 11
				h.tt.MoveTo(ui.Point{X: x, Y: y})
				h.frame()
				h.tt.Press(ui.Point{X: x, Y: y}, 0)
				for frame := 0; frame < 4; frame++ {
					h.frame()
					if d := h.e.tableHandleDrag; d == nil || d.axis != tableColumns || d.index != col {
						t.Fatalf("column handle lost capture during pressed frame %d: %+v", frame, d)
					}
				}
				dropX, want := table.x-30, 0
				if col == 0 {
					dropX, want = table.x+table.geom.w+30, 2
				}
				h.tt.MoveTo(ui.Point{X: dropX, Y: y})
				h.frame()
				if d := h.e.tableHandleDrag; d == nil || !d.moving || h.e.Source() != src {
					t.Fatal("pressed column flashed away instead of starting a drag")
				}
				h.tt.Release(ui.Point{X: dropX, Y: y})
				h.frame()
				table = h.e.tableSelectionLeaf()
				if table == nil || h.e.tableSelection.firstIndex() != want || h.e.tableSelection.lastIndex() != want || h.e.Source()[table.tab.rows[0][want].start:table.tab.rows[0][want].end] != string(rune('A'+col)) {
					t.Fatalf("column did not move after sustained press: %s", tableSelectionState(h.e))
				}
			})
		}
	}
}

func TestTableReorderPreservesContentAlignmentAndHistory(t *testing.T) {
	const tableSource = "| H1 | H2 | H3 |\n| :--- | :---: | ---: |\n| a\\|b | **乙** | 3 |\n| long text | `code` | 42 |\n| [[双链]] | $x^2$ | 注释 |"
	for _, axis := range []tableAxis{tableRows, tableColumns} {
		h := newHarness(t, "before\n\n"+tableSource+"\n\nafter")
		e := h.e
		table := documentTestTable(t, e)
		e.SetKeymap("vim")
		e.vimController().SetMode(helix.ModeVisual)
		first, gap := 1, 4
		if axis == tableColumns {
			first, gap = 0, 3
			e.vimController().SetMode(helix.ModeBlockVisual)
		}
		e.selectTableAxis(table, axis, first, first, false)
		e.tableSelection.activeRow = 1
		before := snapshotSelection(e, table)
		original := e.Source()
		if !e.reorderTable(table.lineStart, axis, first, first, gap) {
			t.Fatal("native table reorder was rejected")
		}
		h.frame()
		table = documentTestTable(t, e)
		moved := e.Source()
		if !strings.HasPrefix(moved, "before\n\n") || !strings.HasSuffix(moved, "\n\nafter") {
			t.Fatal("reorder changed text outside the table")
		}
		if axis == tableRows {
			if got := e.Source()[table.tab.rows[3][0].start:table.tab.rows[3][0].end]; got != "a\\|b" || e.tableSelection.firstIndex() != 3 || e.tableSelection.lastIndex() != 3 {
				t.Fatalf("row drag extended selection or damaged escaped content: %s", tableSelectionState(e))
			}
		} else {
			if got := e.Source()[table.tab.rows[0][0].start:table.tab.rows[0][0].end]; got != "H2" || table.tab.align[0] != syntax.IncrementalAlignCenter || table.tab.align[1] != syntax.IncrementalAlignRight || table.tab.align[2] != syntax.IncrementalAlignLeft || e.tableSelection.firstIndex() != 2 || e.tableSelection.lastIndex() != 2 {
				t.Fatalf("columns did not carry their alignment/content: %q %v", moved, table.tab.align)
			}
		}
		after := snapshotSelection(e, table)
		if !e.Undo() || e.Source() != original {
			t.Fatal("table move was not one undo step")
		}
		h.frame()
		if got := snapshotSelection(e, documentTestTable(t, e)); got != before {
			t.Fatalf("undo did not restore the original structural focus:\ngot=%+v\nwant=%+v", got, before)
		}
		if !e.Redo() || e.Source() != moved {
			t.Fatal("table move redo failed")
		}
		h.frame()
		if got := snapshotSelection(e, documentTestTable(t, e)); got != after {
			t.Fatalf("redo lost moved structural focus:\ngot=%+v\nwant=%+v", got, after)
		}
	}
}

func TestTableHandleDragMovesInsteadOfExtendingAndCanCancel(t *testing.T) {
	const src = "| H | V |\n| --- | --- |\n| one | A |\n| two | B |\n| three | C |\n\nafter"
	h := newHarness(t, src)
	table := documentTestTable(t, h.e)
	r, ok := h.tt.Find("选择第 2 行")
	if !ok {
		t.Fatal("row handle missing")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	probeX, probeY := int(table.x+table.geom.colW[0]/2), int(table.y)
	beforeTop := h.tt.Image().RGBAAt(probeX, probeY)
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.frame()
	if d := h.e.tableHandleDrag; d == nil || d.axis != tableRows || d.first != 1 || d.last != 1 {
		t.Fatal("press did not create an independent row handle gesture")
	}
	if h.tt.Image().RGBAAt(probeX, probeY) != beforeTop {
		t.Fatal("pressing a row handle activated an unrelated column hover marker")
	}
	h.shot("table-row-handle-pressed")
	dropY := table.y + table.h + 100
	h.tt.MoveTo(ui.Point{X: x, Y: dropY})
	h.frame()
	if d := h.e.tableHandleDrag; d == nil || !d.moving || d.gap != 4 || d.position > table.y+table.h || h.e.tableSelection.firstIndex() != 1 || h.e.tableSelection.lastIndex() != 1 || h.e.Source() != src {
		t.Fatalf("drag extended/edited instead of previewing a clamped move: %+v %s", d, tableSelectionState(h.e))
	}
	h.shot("table-row-reorder-preview")
	h.tt.Release(ui.Point{X: x, Y: dropY})
	h.frame()
	table = documentTestTable(t, h.e)
	if h.e.tableHandleDrag != nil || h.e.tableSelection.firstIndex() != 3 || h.e.tableSelection.lastIndex() != 3 || h.e.Source()[table.tab.rows[3][0].start:table.tab.rows[3][0].end] != "one" {
		t.Fatalf("release did not move the selected row: %s", tableSelectionState(h.e))
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatal("pointer move did not undo in one step")
	}
	h.frame()
	for _, cancel := range []string{"escape", "pointercancel"} {
		r, _ = h.tt.Find("选择第 2 行")
		x, y = r.X+r.W/2, r.Y+r.H/2
		h.tt.Press(ui.Point{X: x, Y: y}, 0)
		h.frame()
		h.tt.MoveTo(ui.Point{X: x, Y: dropY})
		h.frame()
		if cancel == "escape" {
			h.key(0, ui.KeyEscape)
			h.tt.Release(ui.Point{X: x, Y: dropY})
		} else {
			h.tt.CancelPress()
		}
		h.frame()
		if h.e.tableHandleDrag != nil || h.e.Source() != src || h.e.Session.CanUndo() {
			t.Fatalf("%s committed a canceled reorder", cancel)
		}
	}
}

func TestKeyboardStructureSelectionDoesNotShowMouseHandles(t *testing.T) {
	const src = "| A | B |\n| --- | --- |\n| one | two |\n| three | four |\n\nafter"
	h := newHarness(t, src)
	table := documentTestTable(t, h.e)
	h.tt.MoveTo(ui.Point{X: 950, Y: 550})
	h.frame()
	bg := h.tt.Image().RGBAAt(int(table.x-9), int(table.y+table.h/2))
	h.e.SetKeymap("vim")
	h.e.vimController().SetMode(helix.ModeVisual)
	h.e.selectTableAxis(table, tableRows, 0, 2, false)
	h.frame()
	for row := 0; row < len(table.tab.rows); row++ {
		y := int(table.y + (table.geom.rowY[row]+table.geom.rowY[row+1])/2)
		if got := h.tt.Image().RGBAAt(int(table.x-9), y); got != bg {
			t.Fatalf("keyboard-selected row %d rendered a mouse handle without hover", row)
		}
	}
	h.shot("table-visual-rows-no-hover-handles")
}

func TestColumnHandleDragPreviewsAndMovesItsAlignment(t *testing.T) {
	const src = "| Left | Center | Right |\n| :--- | :---: | ---: |\n| a | b | c |\n\nafter"
	h := newHarness(t, src)
	table := documentTestTable(t, h.e)
	r, ok := h.tt.Find("选择第 1 列")
	if !ok {
		t.Fatal("column handle missing")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.frame()
	h.tt.MoveTo(ui.Point{X: table.x + table.geom.w + 100, Y: y})
	h.frame()
	if d := h.e.tableHandleDrag; d == nil || d.axis != tableColumns || d.gap != 3 || d.position > table.x+table.geom.w || h.e.tableSelection.firstIndex() != 0 || h.e.tableSelection.lastIndex() != 0 || h.e.Source() != src {
		t.Fatalf("column drag resized the range or left its rail: %+v", d)
	}
	h.shot("table-column-reorder-preview")
	h.tt.Release(ui.Point{X: table.x + table.geom.w + 100, Y: y})
	h.frame()
	table = documentTestTable(t, h.e)
	if table.tab.align[2] != syntax.IncrementalAlignLeft || h.e.Source()[table.tab.rows[0][2].start:table.tab.rows[0][2].end] != "Left" || h.e.tableSelection.firstIndex() != 2 || h.e.tableSelection.lastIndex() != 2 {
		t.Fatal("pointer column reorder did not move its values/alignment together")
	}
}

func TestTableReorderGroupsAndContainersKeepValidHeader(t *testing.T) {
	for _, prefix := range []string{"", "> ", "- "} {
		cont := blankMarkers(prefix)
		src := prefix + "| H | V |\n" + cont + "| :--- | ---: |\n" + cont + "| one | A |\n" + cont + "| two | B |\n" + cont + "| three | C |\n"
		h := newHarness(t, src)
		table := documentTestTable(t, h.e)
		h.e.selectTableAxis(table, tableRows, 1, 2, false)
		beforeUndo := h.e.Session.CanUndo()
		for _, gap := range []int{1, 2, 3} {
			if h.e.reorderTable(table.lineStart, tableRows, 1, 2, gap) || h.e.Source() != src || h.e.Session.CanUndo() != beforeUndo {
				t.Fatalf("drop inside the selected group must be a no-op: prefix=%q gap=%d", prefix, gap)
			}
		}
		if !h.e.reorderTable(table.lineStart, tableRows, 1, 2, 0) {
			t.Fatal("group move to the header position failed")
		}
		h.frame()
		table = documentTestTable(t, h.e)
		if len(table.tab.rows) != 4 || table.tab.cols() != 2 || h.e.Source()[table.tab.rows[0][0].start:table.tab.rows[0][0].end] != "one" || h.e.Source()[table.tab.rows[1][0].start:table.tab.rows[1][0].end] != "two" || !strings.HasPrefix(h.e.Source(), prefix+"|") {
			t.Fatalf("moving a group broke its GFM header or container: %q", h.e.Source())
		}
		if !h.e.Undo() || h.e.Source() != src {
			t.Fatalf("group/container move did not restore exact original bytes: prefix=%q", prefix)
		}
	}
}

func TestTableBoundaryTextDragStaysSeparateFromHandleReorder(t *testing.T) {
	const src = "before\n\n| A | B |\n| --- | --- |\n| one | two |\n| three | four |\n\nafter"
	h := newHarness(t, src)
	table := documentTestTable(t, h.e)
	x := table.x - 1
	y := table.y + (table.geom.rowY[1]+table.geom.rowY[2])/2
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.frame()
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.frame()
	if h.e.tableHandleDrag != nil || !h.e.pointerDrag.active {
		t.Fatal("the border caret strip was intercepted by the separate handle gesture")
	}
	x = table.x + table.geom.w + 1
	y = table.y + (table.geom.rowY[2]+table.geom.rowY[3])/2
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.frame()
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	if h.e.Source() != src || h.e.tableHandleDrag != nil || h.e.pointerDrag.active {
		t.Fatal("a native structure-selection drag reordered the table")
	}
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 2 {
		t.Fatalf("border drag did not extend native structural rows: %s", tableSelectionState(h.e))
	}
	x = table.x + table.geom.w + 1
	y = table.y + (table.geom.rowY[1]+table.geom.rowY[2])/2
	h.tt.Press(ui.Point{X: x, Y: y}, 0)
	h.frame()
	if !h.e.pointerDrag.active || h.e.tableHandleDrag != nil || h.e.Source() != src {
		t.Fatal("right boundary caret was intercepted by the add-column capsule")
	}
	h.tt.Release(ui.Point{X: x, Y: y})
	h.frame()
	if h.e.Source() != src {
		t.Fatal("clicking the right boundary inserted a column")
	}
}

func TestTableOuterCornersAreRounded(t *testing.T) {
	const src = "| Header | Second |\n| --- | --- |\n| Cell | Value |"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 16})}
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() {
					h.e.View().Style(style.Grow(1))
				})
			}, 1000, 700)
			h.frame()

			var table *leaf
			for _, l := range h.e.leaves {
				if l.tab != nil {
					table = l
					break
				}
			}
			if table == nil || table.geom == nil {
				t.Fatal("table geometry was not laid out")
			}
			h.shot("table-rounded-" + name)

			img := h.tt.Image()
			bg := img.RGBAAt(5, 5)
			corner := img.RGBAAt(int(table.x), int(table.y))
			if corner != bg {
				t.Fatalf("outer corner pixel = %v, want page background %v", corner, bg)
			}
			outline := img.RGBAAt(int(table.x)+7, int(table.y))
			if outline == bg {
				t.Fatal("rounded top outline is missing")
			}
		})
	}
}

func wideTableSource() string {
	var header, align, body []string
	for i := 0; i < 12; i++ {
		header = append(header, fmt.Sprintf("C%02d", i))
		align = append(align, "---")
		body = append(body, fmt.Sprintf("v%02d", i))
	}
	return "| " + strings.Join(header, " | ") + " |\n| " + strings.Join(align, " | ") + " |\n| " + strings.Join(body, " | ") + " |\n\nend"
}

func wideTableHarness(t *testing.T) *harness {
	t.Helper()
	src := wideTableSource()
	e := New(src, Options{FontSize: 16, MaxWidth: 480, PadX: 20})
	h := &harness{t: t, e: e}
	h.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { e.View().Style(style.Grow(1)) })
	}, 620, 520)
	h.frame()
	h.frame()
	h.focus()
	e.Select(len(src), len(src))
	h.frame()
	return h
}

func saveTableScrollShot(t *testing.T, h *harness, name string) {
	t.Helper()
	dir := os.Getenv("MDEDIT_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(filepath.Clean(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	h.shot(name)
}

func TestTableScrollViewportKeepsGridTextAndColumnControlsAligned(t *testing.T) {
	h := wideTableHarness(t)
	e := h.e
	table := documentTestTable(t, e)
	if table.geom.w <= tableViewportWidth(table) {
		t.Fatalf("fixture table does not overflow: grid=%v viewport=%v", table.geom.w, tableViewportWidth(table))
	}

	// Use the public tester path so this also exercises editor input routing.
	h.tt.Scroll(ui.Point{X: table.x + tableViewportWidth(table)/2, Y: table.y + table.geom.rowY[0] + 8}, 170, 0)
	h.frame()
	if table.horizontal.Offset <= 0 {
		t.Fatal("horizontal scroll over the table did not move its viewport")
	}
	saveTableScrollShot(t, h, "table-horizontal-scroll")

	// Cells are laid out in content coordinates minus the table offset. The
	// grid uses the matching content origin, while both are clipped at the
	// stable table viewport edge.
	cell := table.tab.rows[0][4]
	padX := e.lk.size * cellPadX
	wantCellX := table.x + table.geom.colX[4] + padX - table.horizontal.Offset
	if cell.x != wantCellX {
		t.Fatalf("scrolled cell x=%v, want %v", cell.x, wantCellX)
	}
	contentX := tableContentX(table)
	if contentX != table.x-table.horizontal.Offset {
		t.Fatalf("grid content origin=%v, want %v", contentX, table.x-table.horizontal.Offset)
	}
	if row, col, ok := tableCellIndexAt(table, table.x+table.geom.colX[4]+table.geom.colW[4]/2-table.horizontal.Offset, table.y+table.geom.rowY[0]+2); !ok || row != 0 || col != 4 {
		t.Fatalf("hover mapping after scroll = (%d,%d,%t), want (0,4,true)", row, col, ok)
	}

	// The same page pixel just outside the table viewport remains untouched
	// after the content moves beneath it; leaked grid/text would change it.
	clipX := int(table.x + tableViewportWidth(table) + 3)
	probeY := int(table.y + table.geom.rowY[1])
	got := h.tt.Image().RGBAAt(clipX, probeY)
	if x := int(table.x + tableViewportWidth(table) + 30); x < 620 && got != h.tt.Image().RGBAAt(x, probeY) {
		t.Fatalf("drawing escaped the table viewport at x=%d: %v", clipX, got)
	}

	// Hovering a visible header cell places both its handle and its column menu
	// from the scrolled content geometry.
	col := 4
	centerX := table.x + table.geom.colX[col] + table.geom.colW[col]/2 - table.horizontal.Offset
	centerY := table.y + (table.geom.rowY[0]+table.geom.rowY[1])/2
	h.tt.MoveTo(ui.Point{X: centerX, Y: centerY})
	h.frame()
	if _, ok := h.tt.Find("选择第 5 列"); !ok {
		t.Fatal("hovering visible header did not expose its column handle")
	}
	menuRect, ok := h.tt.Find(i18n.EditorTableCellAlignment(1, 5))
	if !ok || menuRect.X < table.x || menuRect.X+menuRect.W > table.x+tableViewportWidth(table)+1 {
		t.Fatalf("visible cell alignment control is missing or outside viewport: %+v", menuRect)
	}
	if err := h.tt.Click(i18n.EditorTableCellAlignment(1, 5)); err != nil {
		t.Fatal(err)
	}
	if err := h.tt.ChooseMenuItem("居中（此列）"); err != nil {
		t.Fatal(err)
	}
	h.frame()
	table = documentTestTable(t, e)
	if table.horizontal.Offset <= 0 {
		t.Fatal("column alignment reset the table's horizontal viewport")
	}
	if got := table.tab.align[4]; got != syntax.IncrementalAlignCenter {
		t.Fatalf("scrolled cell menu aligned column %d as %v, want center", 4, got)
	}
}

func TestScrolledMiddleColumnHandleKeepsCaptureAndReorders(t *testing.T) {
	h := wideTableHarness(t)
	e := h.e
	table := documentTestTable(t, e)
	e.setBlockHorizontal(table, 170)
	h.frame()
	col := 5
	x := table.x + (table.geom.colX[col]+table.geom.colX[col+1])/2 - table.horizontal.Offset
	y := table.y + table.geom.rowY[0] + 6
	h.tt.MoveTo(ui.Point{X: x, Y: y})
	h.frame()
	handle, ok := h.tt.Find("选择第 6 列")
	if !ok || handle.X < table.x || handle.X+handle.W > table.x+tableViewportWidth(table)+1 {
		t.Fatalf("middle column handle not reachable after scroll: %+v", handle)
	}
	saveTableScrollShot(t, h, "table-scrolled-middle-handle-hover")
	h.tt.Press(ui.Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2}, 0)
	h.frame()
	if d := e.tableHandleDrag; d == nil || d.axis != tableColumns || d.index != col {
		t.Fatalf("pressing middle handle did not capture column %d: %+v", col, d)
	}
	// Drop before original column 2. The handle overlay set changes while
	// dragging, so this catches regressions in stable tableHandleKey identity.
	dropX := table.x + table.geom.colX[2] + 8 - table.horizontal.Offset
	h.tt.MoveTo(ui.Point{X: dropX, Y: y})
	h.frame()
	if d := e.tableHandleDrag; d == nil || !d.moving || d.gap != 2 {
		t.Fatalf("captured handle did not track the insertion gap after scroll: %+v", d)
	}
	saveTableScrollShot(t, h, "table-scrolled-middle-handle-drag")
	h.tt.Release(ui.Point{X: dropX, Y: y})
	h.frame()
	if e.tableHandleDrag != nil {
		t.Fatal("release did not end the middle-column handle drag")
	}
	table = documentTestTable(t, e)
	cell := table.tab.rows[0][2]
	if got := strings.TrimSpace(e.Source()[cell.start:cell.end]); got != "C05" {
		t.Fatalf("column reorder did not move the dragged middle column before column 2: row=%v", table.tab.rows[0])
	}
	if table.horizontal.Offset <= 0 {
		t.Fatal("column reorder reset the table's horizontal viewport")
	}
}

const vimVirtualTable = "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n| gamma | 3 |"

func tableCellValues(t *testing.T, h *harness) (tables int, rows [][]string) {
	t.Helper()
	h.e.layoutIfNeeded()
	for _, node := range h.e.leaves {
		if node.kind != kTable {
			continue
		}
		tables++
		values := make([][]string, len(node.tab.rows))
		for r, row := range node.tab.rows {
			values[r] = make([]string, len(row))
			for c, cell := range row {
				values[r][c] = h.e.Source()[cell.start:cell.end]
			}
		}
		rows = append(rows, values...)
	}
	return tables, rows
}

func requireTableValues(t *testing.T, h *harness, want [][]string) {
	t.Helper()
	tables, got := tableCellValues(t, h)
	if tables != 1 {
		t.Fatalf("got %d tables, want one; source=%q", tables, h.e.Source())
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("table cells = %#v, want %#v; source=%q", got, want, h.e.Source())
	}
}

func TestVimVirtualTableRowPutBeforeAfterAndUndoRedo(t *testing.T) {
	for _, tc := range []struct {
		name string
		put  string
		want [][]string
	}{
		{
			name: "put after",
			put:  "p",
			want: [][]string{{"name", "value"}, {"gamma", "3"}, {"alpha", "1"}, {"beta", "2"}},
		},
		{
			name: "put before",
			put:  "P",
			want: [][]string{{"name", "value"}, {"alpha", "1"}, {"beta", "2"}, {"gamma", "3"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, vimVirtualTable)
			h.e.SetKeymap("vim")
			table := documentTestTable(t, h.e)
			h.caretAt(table.tab.rows[1][0].start)
			sendVim(h, "Vj")
			sendVim(h, "d")
			sendVim(h, tc.put)
			requireTableValues(t, h, tc.want)
			after := h.e.Source()
			if !h.e.Undo() {
				t.Fatal("Undo failed after structural row put")
			}
			if h.e.Source() != "| name | value |\n| --- | ---: |\n| gamma | 3 |" {
				t.Fatalf("first Undo did not restore the post-delete table: %q", h.e.Source())
			}
			if !h.e.Undo() || h.e.Source() != vimVirtualTable {
				t.Fatalf("second Undo did not restore original rows: %q", h.e.Source())
			}
			if !h.e.Redo() || h.e.Source() == vimVirtualTable {
				t.Fatalf("first Redo did not restore the delete state: %q", h.e.Source())
			}
			if !h.e.Redo() || h.e.Source() != after {
				t.Fatalf("Redo did not restore structural put: source=%q want=%q", h.e.Source(), after)
			}
			requireTableValues(t, h, tc.want)
		})
	}
}

func TestVimVirtualTableYankThenPutBeforeAfter(t *testing.T) {
	for _, tc := range []struct {
		name string
		put  string
		want [][]string
	}{
		{
			name: "put after",
			put:  "p",
			want: [][]string{{"name", "value"}, {"alpha", "1"}, {"beta", "2"}, {"gamma", "3"}, {"alpha", "1"}},
		},
		{
			name: "put before",
			put:  "P",
			want: [][]string{{"name", "value"}, {"alpha", "1"}, {"beta", "2"}, {"alpha", "1"}, {"gamma", "3"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, vimVirtualTable)
			h.e.SetKeymap("vim")
			table := documentTestTable(t, h.e)
			h.caretAt(table.tab.rows[1][0].start)
			sendVim(h, "Vy")
			sendVim(h, "2j")
			sendVim(h, tc.put)
			requireTableValues(t, h, tc.want)
		})
	}
}

func TestVimVirtualTablePutAfterDeletingOnlyBodyRow(t *testing.T) {
	const src = "| name | value |\n| --- | ---: |\n| only | row |"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][0].start)
	sendVim(h, "Vdp")
	want := [][]string{{"name", "value"}, {"only", "row"}}
	requireTableValues(t, h, want)
	after := h.e.Source()
	if !h.e.Undo() || h.e.Source() != "| name | value |\n| --- | ---: |\n" {
		t.Fatalf("first Undo did not restore the post-delete table: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("second Undo did not restore original only-body-row source: %q", h.e.Source())
	}
	if !h.e.Redo() || h.e.Source() != "| name | value |\n| --- | ---: |\n" {
		t.Fatalf("first Redo did not restore the deletion: %q", h.e.Source())
	}
	if !h.e.Redo() || h.e.Source() != after {
		t.Fatalf("Redo failed to restore the put row: %q", h.e.Source())
	}
	requireTableValues(t, h, want)
}

func TestVimVirtualTableCellPutExpandsRightAndUndoRedo(t *testing.T) {
	h := newHarness(t, vimVirtualTable)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][1].start)
	if !h.e.modalKey(ui.KeyV, ui.Ctrl) {
		t.Fatal("Ctrl+v did not enter table cell region")
	}
	h.frame()
	sendVim(h, "d")
	sendVim(h, "p")
	want := [][]string{{"name", "value", ""}, {"alpha", "", "1"}, {"beta", "2", ""}, {"gamma", "3", ""}}
	requireTableValues(t, h, want)
	after := h.e.Source()
	afterPut := h.e.Source()
	if !h.e.Undo() {
		t.Fatalf("Undo failed to restore deleted column state: %q", h.e.Source())
	}
	afterDelete := h.e.Source()
	if !h.e.Undo() || h.e.Source() != vimVirtualTable {
		t.Fatalf("second Undo did not restore original columns: %q", h.e.Source())
	}
	if !h.e.Redo() || h.e.Source() != afterDelete {
		t.Fatalf("first Redo did not restore deleted column: %q", h.e.Source())
	}
	if !h.e.Redo() || h.e.Source() != afterPut || afterPut != after {
		t.Fatalf("Redo failed to restore column put: %q", h.e.Source())
	}
	requireTableValues(t, h, want)
}

func TestVimVirtualTableWholeTableDeleteThenPut(t *testing.T) {
	const src = "before\n\n| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n\nafter"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[0][0].start)
	sendVim(h, "V2j") // Select the header and every body row.
	sendVim(h, "d")
	if _, tables := tableCellValues(t, h); len(tables) != 0 {
		t.Fatalf("whole-table delete left table cells behind: %#v source=%q", tables, h.e.Source())
	}
	sendVim(h, "p")
	h.e.layoutIfNeeded()
	if !strings.Contains(h.e.Source(), "before") || !strings.Contains(h.e.Source(), "after") {
		t.Fatalf("whole-table put damaged adjacent paragraphs: %q", h.e.Source())
	}
	want := [][]string{{"name", "value"}, {"alpha", "1"}, {"beta", "2"}}
	requireTableValues(t, h, want)
	after := h.e.Source()
	if !h.e.Undo() {
		t.Fatal("Undo failed after whole-table put")
	}
	if tables, _ := tableCellValues(t, h); tables != 0 {
		t.Fatalf("Undo of whole-table put restored a table too early: source=%q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src {
		t.Fatalf("second Undo did not restore original whole table: %q", h.e.Source())
	}
	if !h.e.Redo() {
		t.Fatal("first Redo failed for whole-table deletion")
	}
	if tables, _ := tableCellValues(t, h); tables != 0 {
		t.Fatalf("first Redo did not remove the whole table: source=%q", h.e.Source())
	}
	if !h.e.Redo() || h.e.Source() != after {
		t.Fatalf("Redo failed to restore whole table: %q", h.e.Source())
	}
	requireTableValues(t, h, want)
}
