package tableui

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	"github.com/wheregrassdreams/tarn/internal/editor/dragghost"
	"github.com/wheregrassdreams/tarn/internal/editor/floattoolbar"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTheAddRowPlusIsTheRegisteredMark: the add-row control used to paint two
// hand-drawn rects; it now draws the family's registered plus-mark at 12 DIP,
// so its strokes are Lucide's grid and weight rather than a local drawing.
func TestTheAddRowPlusIsTheRegisteredMark(t *testing.T) {
	frame := previewFrame(nil)
	component := New(&testHost{frame: frame})
	x, y := addRowPlus()
	pointer := contentPoint(x, y)
	tt := quietTester(t, func() {
		component.EdgesView(previewViewport, pointer, frame, false)
	})
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	img := tt.Image()

	const glyph = 12
	asset := icons.PlusMark().Image(glyph, glyph, color.Black)
	background, _ := tableControlColors(false)
	ink := theme.SidebarIconQuiet(false)

	// The 12 DIP mark is centred on the 14 DIP plate, one pixel in either
	// direction for its fractional position. Each asset pixel composites the
	// ink at its own coverage, so a partial stroke pixel is not compared with
	// a full one.
	left, top := int(x)-glyph/2, int(y)-glyph/2
	best, bestCoverage := 0, 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			matched, coverage := 0, 0
			for gy := 0; gy < glyph; gy++ {
				for gx := 0; gx < glyph; gx++ {
					a := asset.RGBAAt(gx, gy).A
					if a == 0 {
						continue
					}
					coverage++
					want := ink.Alpha(float32(a) / 255).Over(background)
					c := quietPixel(img, float32(left+gx+dx), float32(top+gy+dy))
					if abs8(c.R, want.R) <= 12 && abs8(c.G, want.G) <= 12 && abs8(c.B, want.B) <= 12 {
						matched++
					}
				}
			}
			if matched > best {
				best, bestCoverage = matched, coverage
			}
		}
	}
	if bestCoverage == 0 {
		t.Fatal("the plus-mark asset has no coverage at 12 DIP")
	}
	if best*10 < bestCoverage*8 {
		t.Fatalf("%d of %d registered plus pixels are painted, want at least 80%%", best, bestCoverage)
	}
}

func abs8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// toolbarSelection is a column selection on the preview frame's own table,
// whose columns sit at window 140..540 and rows at 140..260.
func toolbarSelection(axis tablemodel.Axis, first, last int) tablemodel.Selection {
	return tablemodel.Selection{
		LineStart: 3, Axis: axis, First: first, Last: last,
		Anchor: tablemodel.Cell{Row: 0, Col: first}, Focus: tablemodel.Cell{Row: 2, Col: last},
	}
}

func TestAxisToolbarAnchorIsTheSelectedSpan(t *testing.T) {
	item := boundaryFrame()

	// A column selection stands at the table's top edge, as wide as the two
	// columns it holds, in the table's own canvas space.
	anchor, buttons, ok := axisToolbarAnchor(item, toolbarSelection(tablemodel.Columns, 1, 2))
	if !ok {
		t.Fatalf("column selection has no anchor")
	}
	if anchor.X != 140 || anchor.Y != 40 || anchor.W != 200 || anchor.H != 120 {
		t.Fatalf("column anchor = %+v, want the columns' span at the top edge", anchor)
	}
	if buttons != 5 {
		t.Fatalf("column bar = %d buttons, want the trio, clear and delete", buttons)
	}

	// A row selection stands at the table's left edge, as tall as its rows.
	anchor, buttons, ok = axisToolbarAnchor(item, toolbarSelection(tablemodel.Rows, 1, 2))
	if !ok {
		t.Fatalf("row selection has no anchor")
	}
	if anchor.X != 40 || anchor.Y != 80 || anchor.H != 80 {
		t.Fatalf("row anchor = %+v, want the rows' band at the left edge", anchor)
	}
	if buttons != 2 {
		t.Fatalf("row bar = %d buttons, want clear and delete", buttons)
	}

	// A wide table scrolled sideways has lost its left edge, so a row
	// selection has nowhere to stand.
	scrolled := item
	scrolled.HorizontalOffset = 40
	if _, _, ok = axisToolbarAnchor(scrolled, toolbarSelection(tablemodel.Rows, 1, 2)); ok {
		t.Fatalf("scrolled row selection still has an anchor")
	}

	// A whole-table selection is neither row nor column, and the toolbar is
	// not its affordance.
	if _, _, ok = axisToolbarAnchor(item, toolbarSelection(tablemodel.Whole, 0, 2)); ok {
		t.Fatalf("whole-table selection still has an anchor")
	}
}

func TestAxisToolbarDeleteGuardKeepsTheTableWhole(t *testing.T) {
	item := boundaryFrame()

	// A column selection covering every column loses its delete: a table
	// with no cells is not the button's to make.
	_, buttons, _ := axisToolbarAnchor(item, toolbarSelection(tablemodel.Columns, 0, 3))
	if buttons != 4 {
		t.Fatalf("whole-width column bar = %d buttons, want the delete dropped", buttons)
	}

	// A header-only row selection keeps its delete: it is the transfer
	// that promotes the first data row.
	_, buttons, _ = axisToolbarAnchor(item, toolbarSelection(tablemodel.Rows, 0, 0))
	if buttons != 2 {
		t.Fatalf("header-only row bar = %d buttons, want clear and the transfer delete", buttons)
	}

	// A body-row selection keeps it.
	_, buttons, _ = axisToolbarAnchor(item, toolbarSelection(tablemodel.Rows, 1, 2))
	if buttons != 2 {
		t.Fatalf("body row bar = %d buttons, want clear and delete", buttons)
	}
}

// TestAxisToolbarButtonsDispatch runs the selection's buttons against a
// recording host and reads the typed actions back.
func TestAxisToolbarButtonsDispatch(t *testing.T) {
	host := &testHost{}
	component := New(host)
	item := boundaryFrame()

	// A column selection: alignment runs across every column it holds.
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Columns, 1, 2)) {
		if b.ID == "align-center" {
			b.Run()
		}
	}
	if len(host.actions) != 2 {
		t.Fatalf("align-center ran %d actions, want one per selected column: %+v", len(host.actions), host.actions)
	}
	for i, want := range []int{1, 2} {
		a := host.actions[i]
		if a.Kind != AlignColumn || a.Alignment != tablemodel.AlignmentCenter || a.Focus.Col != want {
			t.Fatalf("align action %d = %+v, want AlignColumn centre on column %d", i, a, want)
		}
	}

	// Clear sends the selection itself: the canonical cell endpoints are what
	// the region's clear reads.
	host.actions = nil
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Columns, 1, 2)) {
		if b.ID == "clear" {
			b.Run()
		}
	}
	if len(host.actions) != 1 || host.actions[0].Kind != ClearRegion || host.actions[0].Selection == nil ||
		host.actions[0].Selection.First != 1 || host.actions[0].Selection.Last != 2 {
		t.Fatalf("clear = %+v, want ClearRegion with the selection", host.actions)
	}

	// Delete on a column selection.
	host.actions = nil
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Columns, 1, 2)) {
		if b.ID == "delete" {
			b.Run()
		}
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteColumns ||
		host.actions[0].First != 1 || host.actions[0].Last != 2 {
		t.Fatalf("delete = %+v, want DeleteColumns over 1..2", host.actions)
	}

	// Delete on a column selection that starts at the first column keeps
	// column zero: columns are all equal, unlike rows, where row zero is
	// the header the Markdown line cannot spare.
	host.actions = nil
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Columns, 0, 0)) {
		if b.ID == "delete" {
			b.Run()
		}
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteColumns ||
		host.actions[0].First != 0 || host.actions[0].Last != 0 {
		t.Fatalf("first-column delete = %+v, want DeleteColumns over 0..0", host.actions)
	}

	// The same holds for a multi-column selection whose first column is
	// column zero.
	host.actions = nil
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Columns, 0, 1)) {
		if b.ID == "delete" {
			b.Run()
		}
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteColumns ||
		host.actions[0].First != 0 || host.actions[0].Last != 1 {
		t.Fatalf("leading column delete = %+v, want DeleteColumns over 0..1", host.actions)
	}

	// Delete on a row selection that reaches the header clamps to the body:
	// row zero is the Markdown header.
	host.actions = nil
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Rows, 0, 2)) {
		if b.ID == "delete" {
			b.Run()
		}
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteRows ||
		host.actions[0].First != 1 || host.actions[0].Last != 2 {
		t.Fatalf("row delete = %+v, want DeleteRows clamped to the body", host.actions)
	}

	// A header-only selection deletes the header itself: the transfer that
	// promotes the first data row.
	host.actions = nil
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Rows, 0, 0)) {
		if b.ID == "delete" {
			b.Run()
		}
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteRows ||
		host.actions[0].First != 0 || host.actions[0].Last != 0 {
		t.Fatalf("header-only delete = %+v, want the row-zero transfer", host.actions)
	}
}

// TestAxisToolbarMarksTheSharedAlignment: the alignment trio is a segmented
// control. The chip that matches every selected column lifts, columns that
// disagree light nothing until a press makes them one, and a column with no
// marker reads as left — the same default the table's context menu checks.
func TestAxisToolbarMarksTheSharedAlignment(t *testing.T) {
	host := &testHost{}
	component := New(host)
	item := boundaryFrame()
	item.Alignments = []tablemodel.Alignment{
		tablemodel.AlignmentNone, tablemodel.AlignmentCenter,
		tablemodel.AlignmentCenter, tablemodel.AlignmentRight,
	}

	activeOf := func(sel tablemodel.Selection) (string, bool) {
		var id string
		found := false
		for _, b := range axisToolbarButtons(component, item, sel) {
			if !b.Active {
				continue
			}
			if found {
				t.Fatalf("selection %+v lit more than one chip", sel)
			}
			id, found = b.ID, true
		}
		return id, found
	}

	if id, ok := activeOf(toolbarSelection(tablemodel.Columns, 0, 0)); !ok || id != "align-left" {
		t.Fatalf("an unmarked column lit %q (ok=%v), want the left default", id, ok)
	}
	if id, ok := activeOf(toolbarSelection(tablemodel.Columns, 1, 2)); !ok || id != "align-center" {
		t.Fatalf("center columns lit %q (ok=%v), want align-center", id, ok)
	}
	if id, ok := activeOf(toolbarSelection(tablemodel.Columns, 1, 3)); ok {
		t.Fatalf("disagreeing columns lit %q, want nothing", id)
	}
}

// loneColumnFrame is boundaryFrame's table reduced to a single column: its
// only column selection is column zero.
func loneColumnFrame() Table {
	item := boundaryFrame()
	item.Columns = []float32{0, 400}
	item.CellCounts = []int{1, 1, 1}
	return item
}

// TestAxisToolbarLoneColumnIsDeletable pins the exception to the whole-width
// guard: a one-column table cannot lose its column and stay a table, so the
// lone column's delete takes the table instead of being hidden.
func TestAxisToolbarLoneColumnIsDeletable(t *testing.T) {
	item := loneColumnFrame()
	_, buttons, ok := axisToolbarAnchor(item, toolbarSelection(tablemodel.Columns, 0, 0))
	if !ok || buttons != 5 {
		t.Fatalf("lone-column bar = %d buttons (ok=%v), want the trio, clear and delete", buttons, ok)
	}
	if axisDeleteGuarded(item, toolbarSelection(tablemodel.Columns, 0, 0)) {
		t.Fatal("lone column's delete is guarded, want the table-taking delete")
	}

	host := &testHost{}
	component := New(host)
	found := false
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Columns, 0, 0)) {
		if b.ID != "delete" {
			continue
		}
		found = true
		b.Run()
	}
	if !found {
		t.Fatal("lone-column bar has no delete button")
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteTable || host.actions[0].LineStart != item.LineStart {
		t.Fatalf("lone-column delete = %+v, want DeleteTable on the table", host.actions)
	}

	// A table with more than one column still refuses to clear itself, even
	// when every column is selected.
	multi := boundaryFrame()
	if !axisDeleteGuarded(multi, toolbarSelection(tablemodel.Columns, 0, 3)) {
		t.Fatal("whole-width multi-column selection lost its guard")
	}
	if axisDeleteGuarded(multi, toolbarSelection(tablemodel.Columns, 0, 2)) {
		t.Fatal("a partial multi-column selection was guarded")
	}
}

// TestAxisToolbarHeaderOnlyTableDeleteRemovesTheTable mirrors the lone-column
// rule on the row axis: a table with only its header row has no data row the
// delete could promote, so the row delete is the table delete.
func TestAxisToolbarHeaderOnlyTableDeleteRemovesTheTable(t *testing.T) {
	item := boundaryFrame()
	item.Rows = []float32{0, 120}
	item.CellCounts = []int{4}

	_, buttons, ok := axisToolbarAnchor(item, toolbarSelection(tablemodel.Rows, 0, 0))
	if !ok || buttons != 2 {
		t.Fatalf("header-only row bar = %d buttons (ok=%v), want clear and delete", buttons, ok)
	}

	host := &testHost{}
	component := New(host)
	found := false
	for _, b := range axisToolbarButtons(component, item, toolbarSelection(tablemodel.Rows, 0, 0)) {
		if b.ID != "delete" {
			continue
		}
		found = true
		b.Run()
	}
	if !found {
		t.Fatal("header-only row bar has no delete button")
	}
	if len(host.actions) != 1 || host.actions[0].Kind != DeleteTable || host.actions[0].LineStart != item.LineStart {
		t.Fatalf("header-only row delete = %+v, want DeleteTable on the table", host.actions)
	}
}

// boundaryFrame is the preview frame's own table: four columns, three rows,
// at window (140,140) through (540,260) inside previewViewport.
func boundaryFrame() Table {
	return previewFrame(nil).Tables[0]
}

func TestBoundaryButtonCentersStandOnTheCrossings(t *testing.T) {
	item := boundaryFrame()
	// A column pair stands where the column's two boundaries cross the
	// table's top edge, y=140 in window space.
	points := boundaryButtonCenters(item, tablemodel.Columns, 1, previewViewport, 0)
	if len(points) != 2 {
		t.Fatalf("column pair = %d, want both marks: %+v", len(points), points)
	}
	if points[0].X != 240 || points[0].Y != 140 || points[1].X != 340 || points[1].Y != 140 {
		t.Fatalf("column marks at %+v, want (240,140) and (340,140)", points)
	}

	// A row pair stands where the row's two boundaries cross the table's
	// left edge, x=140.
	points = boundaryButtonCenters(item, tablemodel.Rows, 1, previewViewport, 0)
	if len(points) != 2 {
		t.Fatalf("row pair = %d, want both marks: %+v", len(points), points)
	}
	if points[0].X != 140 || points[0].Y != 180 || points[1].X != 140 || points[1].Y != 220 {
		t.Fatalf("row marks at %+v, want (140,180) and (140,220)", points)
	}
}

func TestBoundaryButtonCentersDropWhatTheViewportCantSee(t *testing.T) {
	item := boundaryFrame()
	// A column clipped to a narrow visible span keeps only its leading
	// mark.
	cut := previewViewport
	cut.W = 250
	points := boundaryButtonCenters(item, tablemodel.Columns, 2, cut, 0)
	if len(points) != 1 || points[0].X != 340 {
		t.Fatalf("clipped column pair = %+v, want the leading one at x=340", points)
	}

	// A table scrolled sideways has lost its left edge, so a row pair has
	// no crossing to stand on at all.
	scrolled := item
	scrolled.HorizontalOffset = 40
	if points := boundaryButtonCenters(scrolled, tablemodel.Rows, 1, previewViewport, 0); points != nil {
		t.Fatalf("scrolled row pair = %+v, want none", points)
	}
}

func TestBoundaryButtonsInsertAtTheBoundary(t *testing.T) {
	// A mark on a column boundary inserts before that column.
	if got := boundaryInsertAction(3, tablemodel.Columns, 1); got.Kind != InsertColumnBefore || got.First != 1 {
		t.Fatalf("column boundary 1 = %+v, want InsertColumnBefore first=1", got)
	}
	if got := boundaryInsertAction(3, tablemodel.Columns, 2); got.Kind != InsertColumnBefore || got.First != 2 {
		t.Fatalf("column boundary 2 = %+v, want InsertColumnBefore first=2", got)
	}
	// A mark on a row boundary inserts before the row it sits on — every
	// row equal, the header included: boundary zero inserts before the
	// header, which shifts the header down.
	if got := boundaryInsertAction(3, tablemodel.Rows, 2); got.Kind != InsertRowBefore || got.First != 2 {
		t.Fatalf("row boundary 2 = %+v, want InsertRowBefore row=2", got)
	}
	if got := boundaryInsertAction(3, tablemodel.Rows, 1); got.Kind != InsertRowBefore || got.First != 1 {
		t.Fatalf("row boundary 1 = %+v, want InsertRowBefore row=1", got)
	}
	if got := boundaryInsertAction(3, tablemodel.Rows, 0); got.Kind != InsertRowBefore || got.First != 0 {
		t.Fatalf("row boundary 0 = %+v, want InsertRowBefore row=0", got)
	}
}

// TestHoveredBoundaryMarkGrowsIntoItsButton renders the handles pass with
// the pointer resting in a header cell and finds the two ticks standing at
// the crossings; under the pointer one has grown into the full-accent
// button.
func TestHoveredBoundaryMarkGrowsIntoItsButton(t *testing.T) {
	theme := ui.LightTheme()
	frame := previewFrame(nil)
	component := New(&testHost{frame: frame})
	// The pointer rests in row 0, column 1, and on the leading mark:
	// canvas (190,60) is the cell, window (240,140) is its left crossing.
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
			component.SelectionHandles(previewViewport, ui.Point{X: 190, Y: 60}, frame, 16, theme.Accent, false)
		})
	}, 1000, 600)
	tt.SetScale(1)
	tt.MoveTo(ui.Point{X: 240, Y: 140})
	tt.Frame()

	// The grown button is the accent at full strength, twenty-four DIP
	// round — minus the white mark it carries at its centre, which takes
	// the middle of the column the count reads.
	if got := accentCountY(tt.Image(), 240, 126, 154); got < 12 {
		t.Fatalf("hovered mark shows %d DIP of accent, want the grown button's circle", got)
	}
	// The trailing dot rests at half strength, three DIP round: present,
	// but not the accent.
	img := tt.Image()
	rest := 0
	for y := 137; y <= 143; y++ {
		if !sameRGBA(img.RGBAAt(340, y), theme.Background) {
			rest++
		}
	}
	if rest < 2 {
		t.Fatalf("trailing dot shows %d DIP of mark, want the resting point's 3", rest)
	}

	// No hover, no marks: below the header row the top edge is bare.
	quiet := New(&testHost{frame: frame})
	tt2 := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
			quiet.SelectionHandles(previewViewport, ui.Point{X: 190, Y: 160}, frame, 16, theme.Accent, false)
		})
	}, 1000, 600)
	tt2.SetScale(1)
	tt2.MoveTo(ui.Point{X: 240, Y: 260})
	tt2.Frame()
	if got := accentCountY(tt2.Image(), 240, 137, 143); got != 0 {
		t.Fatalf("no column hover still shows %d DIP of mark, want none", got)
	}
}

func TestClipboardHTMLPreservesWhetherSelectedFirstRowWasSourceHeader(t *testing.T) {
	register := tablemodel.NewRegister(tablemodel.Cells, [][]string{{"value"}}, nil, nil, false, true, false)
	body := ClipboardHTML(*register)
	if !strings.Contains(body, "<tbody>") || !strings.Contains(body, "<td>value</td>") {
		t.Fatalf("body-row selection HTML = %q", body)
	}
	register = tablemodel.NewRegister(tablemodel.Cells, [][]string{{"heading"}}, nil, nil, false, true, true)
	header := ClipboardHTML(*register)
	if !strings.Contains(header, "<thead>") || !strings.Contains(header, "<th>heading</th>") {
		t.Fatalf("source-header selection HTML = %q", header)
	}
}

func editRange(start, end int) editormodel.TextRange {
	return editormodel.TextRange{Start: start, End: end}
}

func TestPlanAddColumnRightKeepsRaggedLineShape(t *testing.T) {
	view := tablemodel.DocumentView{
		Source: "A | B\n--- | ---\na | b | x\n",
		Lines: []tablemodel.LineView{
			{Range: editRange(0, 5), Pipes: []int{2}},
			{Range: editRange(6, 15), Pipes: []int{10}},
			{Range: editRange(16, 25), Pipes: []int{18, 20}},
		},
	}
	edits, ok := PlanAddColumnRight(view)
	if !ok || len(edits) != 3 {
		t.Fatalf("plan = %+v, %v", edits, ok)
	}
	if edits[0].Text != " |   |" || edits[1].Text != " | --- |" {
		t.Fatalf("header/delimiter text = %q, %q", edits[0].Text, edits[1].Text)
	}
	if edits[2].Text != " |   |" {
		t.Fatalf("trailing-content line text = %q, want %q", edits[2].Text, " |   |")
	}
	for _, edit := range edits {
		if edit.Range.Start != edit.Range.End {
			t.Fatalf("add-column edit is not an insertion: %+v", edit)
		}
	}
}

// TestHandleExitForDecidesFromTheRestingState is the rule in one table: the
// transition is chosen from where the pointer came to rest, not from the
// animation that happened to be running. A handle only shrinks into a bar the
// resting position still shows; otherwise it vanishes in one step.
func TestHandleExitForDecidesFromTheRestingState(t *testing.T) {
	cases := []struct {
		name       string
		restingHit bool
		expanded   bool
		want       handleExit
	}{
		{"leaves towards its bar", true, true, handleShrink},
		{"rests on its bar", true, false, handleStay},
		{"leaves towards no bar", false, true, handleVanish},
		{"never opened, no bar", false, false, handleNothing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := handleExitFor(tc.restingHit, tc.expanded); got != tc.want {
				t.Fatalf("handleExitFor(%v, %v) = %d, want %d", tc.restingHit, tc.expanded, got, tc.want)
			}
		})
	}
}

// TestHandleClockReversesFromTheGrowthItReached: turning back mid-transition
// starts from where the mark is, so re-entering a shrinking handle grows it
// from its current size rather than snapping it shut and reopening.
func TestHandleClockReversesFromTheGrowthItReached(t *testing.T) {
	const key = "row"
	host := &clockHost{key: key}
	tt := ui.NewTester(func() { host.HandleWake(key) }, 100, 100)
	tt.Frame()

	host.HandlePhase(key, HandleExpanded, time.Time{})
	tt.Advance(motion.Fast.Duration / 2)
	grown := host.HandleGrowth(key, time.Time{})
	if grown <= 0 || grown >= 1 {
		t.Fatalf("growth halfway open = %v, want between 0 and 1", grown)
	}

	move := host.HandlePhase(key, HandleRest, time.Time{})
	if got := move.Peek(); got != grown {
		t.Fatalf("growth the instant after reversing = %v, want the %v it had", got, grown)
	}
	tt.Advance(motion.Reveal.Duration / 2)
	turned := host.HandleGrowth(key, time.Time{})
	if turned <= 0 || turned >= grown {
		t.Fatalf("growth halfway back = %v, want between 0 and %v", turned, grown)
	}
	if again := host.HandlePhase(key, HandleExpanded, time.Time{}); again.Peek() != turned {
		t.Fatalf("re-entering mid-shrink starts from %v, want the %v on screen", again.Peek(), turned)
	}
}

// clockHost keeps the handle values the editor would, so a frame strip can
// watch the animation the editor runs, with the tester's clock in place of the
// window's.
type clockHost struct {
	frame   Frame
	handles map[string]*ui.Animated
	key     string
	// grow and target are the row handle's state in the last built frame.
	grow   float32
	target HandleTarget
}

func (h *clockHost) Frame() Frame                                        { return h.frame }
func (h *clockHost) Dispatch(Action) (Result, error)                     { return Result{}, nil }
func (h *clockHost) EdgeAction(Action) (Result, error)                   { return Result{}, nil }
func (*clockHost) Focus()                                                {}
func (*clockHost) MenuScroll(int, ui.Rect, ui.Rect, ui.ScrollEvent) bool { return false }
func (*clockHost) MenuHover(int, ui.Rect, ui.Rect, float32, float32)     {}

func (h *clockHost) HandleWake(key string) {
	if h.handles == nil {
		h.handles = make(map[string]*ui.Animated)
	}
	from := float32(0)
	if old := h.handles[key]; old != nil {
		from = old.Peek()
	}
	h.handles[key] = ui.NewAnimated(from, motion.Fast)
}

func (h *clockHost) HandleGrowth(key string, _ time.Time) float32 {
	if anim := h.handles[key]; anim != nil {
		return anim.Peek()
	}
	return 0
}

func (h *clockHost) HandlePhase(key string, target HandleTarget, _ time.Time) HandleMotion {
	if key == h.key {
		h.target = target
	}
	if target == HandleHidden {
		delete(h.handles, key)
		return FixedMotion(0)
	}
	anim := h.handles[key]
	if anim == nil {
		return FixedMotion(target.Growth())
	}
	if anim.Target() != target.Growth() {
		anim.Animate(target.Growth(), target.Animation())
	}
	return AnimatedMotion(anim)
}

// ToolbarPrepare and ToolbarPhase are nothing here: the clock tests below are
// about the handles.
func (*clockHost) ToolbarPrepare() {}
func (*clockHost) ToolbarPhase(string, ui.Rect, bool, floattoolbar.Model, bool) (ui.Rect, float32, bool) {
	return ui.Rect{}, 0, false
}

// ToolbarBar is nothing here either.
func (*clockHost) ToolbarBar() floattoolbar.Model { return floattoolbar.Model{} }

// InsertMark stands no pair here, and ClearInsertMark spends none: the
// clock tests are about the handles.
func (*clockHost) InsertMark(int) (tablemodel.Axis, int, bool) { return 0, 0, false }
func (*clockHost) ClearInsertMark()                            {}

// handleFrameStrip is the area a row handle lives in, in window DIPs: the
// plate (135,148)-(145,172) with page around it to read the change. The
// boundary dots now stand on the same edge, at the row's top and bottom
// boundaries (y≈140 and y≈180), so the strip keeps to the band between them
// and measures only the handle's own mark.
var handleFrameStrip = image.Rect(116, 145, 164, 175)

// TestLeavingToTheBarShrinksAndLeavingToNoBarVanishes is the two frame strips
// side by side in assertions: the same handle, the same first frame expanded,
// then two resting positions. Towards its bar the mark keeps shrinking and
// stays visible; towards no bar it is already gone on the leaving frame, with
// no shrink sample in between.
func TestLeavingToTheBarShrinksAndLeavingToNoBarVanishes(t *testing.T) {
	withBar := sampleHandleLeave(t, "keeps-bar", 220, 160, previewPoint(220, 160))
	if got := withBar[0]; got < 22 {
		t.Fatalf("the expanded frame shows %d DIP of mark, want the plate", got)
	}
	for i, span := range withBar[1:] {
		if span == 0 {
			t.Fatalf("frame %d towards the bar has no mark at all: %v", i+1, withBar)
		}
		if i > 0 && span > withBar[i] {
			t.Fatalf("the mark grew on its way back to the bar: %v", withBar)
		}
	}
	if last := withBar[len(withBar)-1]; last < 16 || last > 21 {
		t.Fatalf("the mark settled at %d DIP, want the bar's 18-19: %v", last, withBar)
	}

	// The two ways out of the block read the same at this point: a scroll
	// region's pointer and a window's leave both arrive as a pointer outside
	// the bar's trigger area with the handle not under it.
	for _, tc := range []struct {
		name string
		x, y float32
		at   ui.Point
	}{
		{"no-bar", 700, 380, previewPoint(700, 380)},
		{"window", -20, -20, ui.Point{X: -1, Y: -1}},
	} {
		spans := sampleHandleLeave(t, tc.name, tc.x, tc.y, tc.at)
		if got := spans[0]; got < 22 {
			t.Fatalf("%s: the expanded frame before vanishing shows %d DIP of mark, want the plate", tc.name, got)
		}
		for i, span := range spans[1:] {
			if span != 0 {
				t.Fatalf("%s: frame %d towards no bar still shows %d DIP of mark: %v", tc.name, i+1, span, spans)
			}
		}
	}
}

// sampleHandleLeave expands a row handle, leaves it towards (x, y), and
// captures one frame every 40 ms. The strip is written under
// TABLE_HANDLE_SHOTS when it is set.
func sampleHandleLeave(t *testing.T, name string, x, y float32, at ui.Point) []int {
	t.Helper()
	theme := ui.LightTheme()
	host := &clockHost{frame: previewFrame(nil)}
	host.key = handlePhaseKey(host.frame.ScopeID, 3, tablemodel.Rows, 0)
	component := New(host)
	pointer := previewPoint(140, 160)
	// The pointer is part of the chrome's frame, so a move rebuilds the pass:
	// the resting state each handle reads is the pointer's cell, not the one
	// it had when the view was first made.
	rev := ui.NewSignal(uint64(0))
	refresh := func() { rev.Set(rev.Peek() + 1) }
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			rev.Get()
			// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give it a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
				component.SelectionHandles(previewViewport, pointer, host.frame, 16, theme.Accent, false)
			})
		})
	}, 900, 400)
	tt.SetScale(2)

	// Take the handle to its plate first.
	tt.MoveTo(ui.Point{X: 140, Y: 160})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	host.grow = host.HandleGrowth(host.key, time.Time{})
	if host.grow != 1 {
		t.Fatalf("the handle did not reach its plate: grow = %v", host.grow)
	}

	frames := []*image.RGBA{cropFrame(tt.Image(), scaledRect(handleFrameStrip, 2))}
	spans := []int{blueSpan(tt.Image(), 140, 146, 174)}
	log := fmt.Sprintf("%-9s target=%s grow=%.2f mark=%d DIP", "expanded", targetName(host.target), host.grow, spans[0])

	// Leave: the frame that chooses the transition, then five samples.
	tt.MoveTo(ui.Point{X: x, Y: y})
	pointer = at
	refresh()
	tt.Frame()
	record := func(label string) {
		img := tt.Image()
		host.grow = host.HandleGrowth(host.key, time.Time{})
		frames = append(frames, cropFrame(img, scaledRect(handleFrameStrip, 2)))
		span := blueSpan(img, 140, 146, 174)
		spans = append(spans, span)
		log += "\n" + fmt.Sprintf("%-9s target=%s grow=%.2f mark=%d DIP", label, targetName(host.target), host.grow, span)
	}
	record("leaves")
	for i := 1; i <= 5; i++ {
		tt.Advance(40 * time.Millisecond)
		record(fmt.Sprintf("+%dms", 40*i))
	}
	t.Logf("\n%s", log)

	if dir := os.Getenv("TABLE_HANDLE_SHOTS"); dir != "" {
		writeStrip(t, filepath.Join(dir, name+"-strip.png"), frames)
		for i, f := range frames {
			writePNG(t, filepath.Join(dir, fmt.Sprintf("%s-%02d.png", name, i)), f)
		}
	}
	return spans
}

// previewPoint turns a window point into the editor-canvas point the chrome
// reads, with no scroll.
func previewPoint(x, y float32) ui.Point {
	return ui.Point{X: x - previewViewport.X, Y: y - previewViewport.Y}
}

// scaledRect scales a 1x window rectangle into the tester's device pixels.
func scaledRect(r image.Rectangle, scale int) image.Rectangle {
	return image.Rect(r.Min.X*scale, r.Min.Y*scale, r.Max.X*scale, r.Max.Y*scale)
}

// cropFrame copies one window area out of a rendered frame.
func cropFrame(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}

// blueSpan is the vertical run of accent ink at x: the handle's height as it
// shrinks from the 24 DIP plate to the 18 DIP bar, and zero once it is gone.
// It reads the half-strength bar as well as the full plate.
func blueSpan(img *image.RGBA, x, y0, y1 int) int {
	first, last := -1, -1
	for y := y0; y <= y1; y++ {
		c := img.RGBAAt(x*2, y*2)
		if int(c.B)-int(c.R) > 40 && c.B > 200 {
			if first < 0 {
				first = y
			}
			last = y
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

func targetName(target HandleTarget) string {
	switch target {
	case HandleExpanded:
		return "expanded"
	case HandleRest:
		return "rest"
	default:
		return "hidden"
	}
}

// writeStrip lays the sampled frames out left to right with a gap, so one
// look shows the whole transition.
func writeStrip(t *testing.T, path string, frames []*image.RGBA) {
	t.Helper()
	const gap = 8
	w, h := gap, 0
	for _, f := range frames {
		w += f.Bounds().Dx() + gap
		h = max(h, f.Bounds().Dy())
	}
	strip := image.NewRGBA(image.Rect(0, 0, w, h+2*gap))
	draw.Draw(strip, strip.Bounds(), &image.Uniform{C: color.RGBA{R: 232, G: 232, B: 232, A: 255}}, image.Point{}, draw.Src)
	x := gap
	for _, f := range frames {
		draw.Draw(strip, image.Rect(x, gap, x+f.Bounds().Dx(), gap+f.Bounds().Dy()), f, image.Point{}, draw.Src)
		x += f.Bounds().Dx() + gap
	}
	writePNG(t, path, strip)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// quietTester draws a table's chrome and an invisible drag source in a corner,
// so a value can be dragged across the chrome without a copy covering the
// pixels under test.
func quietTester(t *testing.T, draw func()) *ui.Tester {
	t.Helper()
	theme := ui.LightTheme()
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
			dnd.Carries(ui.Box().Style(s.Position(s.Absolute), s.Left(2), s.Top(2), s.Width(8), s.Height(8)),
				dnd.Item{Kind: dnd.Note, ID: "a.md", Label: "a"}, "test")
			draw()
		})
	}, 1000, 600)
	tt.SetScale(1)
	tt.Frame()
	return tt
}

// quietPointer presses the source and walks onto x, y, leaving the value in
// flight as a hand crossing the chrome does.
func quietPointer(tt *ui.Tester, x, y float32) {
	tt.PressButton(ui.Point{X: 6, Y: 6}, 0, 1)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{X: 6 + (x-6)*f, Y: 6 + (y-6)*f})
	}
	tt.Frame()
}

// away is content-local and off every chrome box, for frames with no pointer.
func away() ui.Point { return ui.Point{X: -1000, Y: -1000} }

// contentPoint is a window point in the editor-local space the chrome reads.
func contentPoint(x, y float32) ui.Point {
	return ui.Point{X: x - previewViewport.X, Y: y - previewViewport.Y}
}

// quietPixel reads one window pixel.
func quietPixel(img *image.RGBA, x, y float32) s.Color {
	c := img.RGBAAt(int(x), int(y))
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// addRowPlus is the plus at the add-row plate's centre: the plate's own fill
// is the page's in the light theme, so the glyph is what a hover adds.
func addRowPlus() (float32, float32) {
	return previewViewport.X + 40 + 200, previewViewport.Y + 40 + 120 - 6 + 10 + 7
}

// rowHandle is the first row handle's plate centre, from previewFrame's first
// row: rows 0 and 40, text 16.
func rowHandle() (cx, cy float32) {
	return previewViewport.X + 40, previewViewport.Y + 40 + 20
}

// TestADragPaintsNoAddRowPlate: the plate follows the pointer's proximity, and
// a drag's pointer is not a hover. It keeps the page's ink while a value is
// dragged over it, and takes the hover back once the hand lets go.
func TestADragPaintsNoAddRowPlate(t *testing.T) {
	frame := previewFrame(nil)
	component := New(&testHost{frame: frame})
	x, y := addRowPlus()
	pointer := away()
	tt := quietTester(t, func() {
		component.EdgesView(previewViewport, pointer, frame, false)
	})
	rest := quietPixel(tt.Image(), x, y)

	pointer = contentPoint(x, y)
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	hover := quietPixel(tt.Image(), x, y)
	if hover == rest {
		t.Fatalf("a hovered add-row plate paints its resting ink %v", rest)
	}

	tt.MoveTo(ui.Point{X: 700, Y: 500})
	tt.Frame()
	quietPointer(tt, x, y)
	if got := quietPixel(tt.Image(), x, y); got != rest {
		t.Fatalf("the plate a drag crosses paints %v, want its resting %v", got, rest)
	}

	tt.ReleaseButton(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if got := quietPixel(tt.Image(), x, y); got != hover {
		t.Fatalf("the plate hovers again at %v, want %v", got, hover)
	}
}

// TestADragPaintsNoRowHandle: the handle's accent line and plate know the
// pointer's cell, not the drag. A value dragged over the handle paints
// neither; a hover off the handle but in its row still paints the line, and
// takes it back after the drag.
func TestADragPaintsNoRowHandle(t *testing.T) {
	frame := previewFrame(nil)
	component := New(&testHost{frame: frame})
	cx, cy := rowHandle()
	line := previewViewport.X + 40 + 0.5
	pointer := away()
	tt := quietTester(t, func() {
		component.SelectionHandles(previewViewport, pointer, frame, 16, ui.LightTheme().Accent, false)
	})
	rest := quietPixel(tt.Image(), line, cy)

	pointer = contentPoint(cx, cy)
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	hover := quietPixel(tt.Image(), line, cy)
	if hover == rest {
		t.Fatalf("a hovered row handle paints its resting ink %v", rest)
	}

	tt.MoveTo(ui.Point{X: 700, Y: 500})
	tt.Frame()
	quietPointer(tt, cx, cy)
	// The strip belongs to the pointer's row and may stay; the plate is the
	// handle's answer to proximity, and a drag is not proximity: its outer
	// band, which only the plate covers, goes back to the page.
	plateOnlyX, plateOnlyY := cx-4, cy-10
	if got := quietPixel(tt.Image(), plateOnlyX, plateOnlyY); got != rest {
		t.Fatalf("the handle a drag crosses paints %v, want its resting %v", got, rest)
	}

	// The pointer's cell, not its box, is what a proximity hover reads: the
	// line paints from a cell further along row 0 too, and rests under a drag.
	// The strip belongs to the pointer's row, so a pointer working inside the
	// row paints it; the plate still needs the pointer close to the strip.
	inRowX, inRowY := previewViewport.X+50, previewViewport.Y+50
	pointer = contentPoint(inRowX, inRowY)
	tt.ReleaseButton(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: inRowX, Y: inRowY})
	tt.Frame()
	if got := quietPixel(tt.Image(), line, cy); got == rest {
		t.Fatalf("a pointer in the handle's row left its strip at rest %v", rest)
	}
	quietPointer(tt, inRowX, inRowY)
	if got := quietPixel(tt.Image(), line, cy); got != rest {
		t.Fatalf("the line a drag crosses paints %v, want its resting %v", got, rest)
	}

	tt.ReleaseButton(ui.Point{X: inRowX, Y: inRowY}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Frame()
	if got := quietPixel(tt.Image(), line, cy); got != hover {
		t.Fatalf("the handle hovers again at %v, want %v", got, hover)
	}
}

// TestADragPaintsNoCellKebab: the kebab's dots follow the pointer's cell the
// same way. They rest under a drag and come back on hover after.
func TestADragPaintsNoCellKebab(t *testing.T) {
	frame := previewFrame(nil)
	component := New(&testHost{frame: frame})
	x, y := previewViewport.X+40+100-6, previewViewport.Y+40+20
	pointer := away()
	tt := quietTester(t, func() {
		component.CellMenus(previewViewport, pointer, frame, false)
	})
	rest := quietPixel(tt.Image(), x, y)

	pointer = contentPoint(x, y)
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	hover := quietPixel(tt.Image(), x, y)
	if hover == rest {
		t.Fatalf("a hovered cell kebab paints its resting ink %v", rest)
	}

	tt.MoveTo(ui.Point{X: 700, Y: 500})
	tt.Frame()
	quietPointer(tt, x, y)
	if got := quietPixel(tt.Image(), x, y); got != rest {
		t.Fatalf("the kebab a drag crosses paints %v, want its resting %v", got, rest)
	}

	tt.ReleaseButton(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if got := quietPixel(tt.Image(), x, y); got != hover {
		t.Fatalf("the kebab hovers again at %v, want %v", got, hover)
	}
}

// TestAHandleInHandStillPaints: a handle being dragged is not a proximity
// state, so the drag preview paints even while another value is in flight.
func TestAHandleInHandStillPaints(t *testing.T) {
	frame := previewFrame(&DragPreview{
		LineStart: 3, Axis: tablemodel.Rows, First: 0, Last: 0, Index: 0,
		Gap: 3, Position: 100, Moving: true,
	})
	component := New(&testHost{frame: frame})
	tt := quietTester(t, func() {
		component.SelectionHandles(previewViewport, contentPoint(300, 200), frame, 16, ui.LightTheme().Accent, false)
	})
	quietPointer(tt, 300, 200)
	if got := accentCountY(tt.Image(), 300, 250, 270); got != 2 {
		t.Fatalf("the held handle's bar = %d DIP thick under a drag, want 2", got)
	}
}

type operationTestSource struct{}

func (operationTestSource) TableView(int) (tablemodel.DocumentView, bool) {
	return tablemodel.DocumentView{}, false
}
func (operationTestSource) DocumentSource() string               { return "" }
func (operationTestSource) TextSelection() editormodel.Selection { return editormodel.Selection{} }
func (operationTestSource) Apply(editormodel.Transaction) error  { return nil }

func TestDispatchDocumentActionOwnsTableOperationRouting(t *testing.T) {
	controller := &tablemodel.Controller{}
	before := tablemodel.Snapshot{Mode: "Normal", Selection: &tablemodel.Selection{LineStart: 4}}
	after := tablemodel.Snapshot{Mode: "Insert", Selection: &tablemodel.Selection{LineStart: 4, Focus: tablemodel.Cell{Row: 1}}}
	if _, handled, err := DispatchDocumentAction(controller, operationTestSource{}, Action{
		Kind: RecordNavigation, BeforeState: before, AfterState: after, RowDelta: 1,
	}); err != nil || !handled {
		t.Fatalf("record navigation handled=%v err=%v", handled, err)
	}
	result, handled, err := DispatchDocumentAction(controller, operationTestSource{}, Action{
		Kind: ReplayNavigation, BeforeState: after, RowDelta: -1,
	})
	if err != nil || !handled || !result.Found || result.Snapshot.Mode != "Normal" {
		t.Fatalf("replay = %+v handled=%v err=%v", result, handled, err)
	}
	if _, handled, err := DispatchDocumentAction(controller, operationTestSource{}, Action{Kind: BeginHandleDrag}); err != nil || handled {
		t.Fatalf("UI-owned action handled=%v err=%v", handled, err)
	}
}

func TestRegisterForSelectionCopiesRowsAndSourceHeader(t *testing.T) {
	source := "| Name | Value |\n| :--- | ---: |\n| one | two |\n| three | four |"
	cell := func(value string) editormodel.TextRange {
		start := strings.Index(source, value)
		return editormodel.TextRange{Start: start, End: start + len(value)}
	}
	view := tablemodel.DocumentView{
		LineStart: 0,
		End:       len(source),
		Source:    source,
		Rows: [][]editormodel.TextRange{
			{cell("Name"), cell("Value")},
			{cell("one"), cell("two")},
			{cell("three"), cell("four")},
		},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentRight},
	}
	register := RegisterForSelection(view, tablemodel.Selection{
		LineStart: 0, Axis: tablemodel.Rows, First: 2, Last: 2,
	})
	if register == nil {
		t.Fatal("expected a row register")
	}
	if got, want := register.Markdown(), "| Name | Value |\n| :--- | ---: |\n| three | four |"; got != want {
		t.Fatalf("row register = %q, want %q", got, want)
	}
}

func TestRegisterForSelectionCopiesCellRegionShape(t *testing.T) {
	source := "| a | b |\n| --- | --- |\n| c | d |"
	cell := func(value string) editormodel.TextRange {
		start := strings.Index(source, value)
		return editormodel.TextRange{Start: start, End: start + len(value)}
	}
	view := tablemodel.DocumentView{
		LineStart:  0,
		End:        len(source),
		Source:     source,
		Rows:       [][]editormodel.TextRange{{cell("a"), cell("b")}, {cell("c"), cell("d")}},
		Alignments: []tablemodel.Alignment{tablemodel.AlignmentCenter, tablemodel.AlignmentRight},
	}
	register := RegisterForSelection(view, tablemodel.Selection{
		LineStart: 0, Axis: tablemodel.Cells, CellRegion: true,
		Anchor: tablemodel.Cell{Row: 0, Col: 1}, Focus: tablemodel.Cell{Row: 1, Col: 1},
	})
	if register == nil || !register.Region() {
		t.Fatalf("cell-region register = %#v", register)
	}
	if got, want := register.Markdown(), "| b |\n| ---: |\n| d |"; got != want {
		t.Fatalf("cell-region register = %q, want %q", got, want)
	}
}

func TestPlanSelectionOperationPromotesOnlyCompleteAxes(t *testing.T) {
	grid := tablemodel.Grid{LineStart: 12, Rows: 3, Cols: 2}
	selection := tablemodel.Selection{
		LineStart: 12, Axis: tablemodel.Cells, CellRegion: true,
		Anchor: tablemodel.Cell{Row: 0, Col: 0}, Focus: tablemodel.Cell{Row: 1, Col: 1},
	}
	plan := PlanSelectionOperation(selection, grid, "d")
	if plan.ClearCellArea || plan.Selection.Axis != tablemodel.Rows || plan.Selection.First != 0 || plan.Selection.Last != 1 {
		t.Fatalf("full-row selection plan = %+v", plan)
	}
	selection.Anchor = tablemodel.Cell{Row: 0, Col: 0}
	selection.Focus = tablemodel.Cell{Row: 2, Col: 0}
	plan = PlanSelectionOperation(selection, grid, "c")
	if plan.ClearCellArea || plan.Selection.Axis != tablemodel.Columns || plan.Selection.First != 0 || plan.Selection.Last != 0 {
		t.Fatalf("full-column selection plan = %+v", plan)
	}
	selection.Focus = tablemodel.Cell{Row: 1, Col: 0}
	plan = PlanSelectionOperation(selection, grid, "d")
	if !plan.ClearCellArea || plan.Selection.Axis != tablemodel.Cells {
		t.Fatalf("partial-cell selection plan = %+v", plan)
	}
	plan = PlanSelectionOperation(selection, grid, "y")
	if plan.ClearCellArea || plan.Selection.Axis != tablemodel.Cells {
		t.Fatalf("yank plan changed cell selection: %+v", plan)
	}
}

// previewFrame is one table at a fixed origin: four cells across, three rows
// down, inside a viewport with room for every handle.
func previewFrame(drag *DragPreview) Frame {
	return Frame{
		ScopeID: 1,
		Tables: []Table{{
			LineStart:  3,
			Bounds:     Rect{X: 40, Y: 40, W: 400, H: 120},
			Viewport:   Rect{W: 400, H: 120},
			Columns:    []float32{0, 100, 200, 300, 400},
			Rows:       []float32{0, 40, 80, 120},
			CellCounts: []int{4, 4, 4},
		}},
		Drag: drag,
	}
}

// previewViewport is where the table's editor canvas starts, in window DIPs.
var previewViewport = ui.Rect{X: 100, Y: 100, W: 600, H: 400}

// renderPreview draws one table frame at scale 1 and returns its image. The
// move callback runs the pointer before the measured frame, so a handle can
// hover exactly as it does in the editor.
func renderPreview(t *testing.T, frame Frame, move func(*ui.Tester)) *image.RGBA {
	t.Helper()
	theme := ui.LightTheme()
	component := New(&testHost{frame: frame})
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
			component.SelectionHandles(previewViewport, ui.Point{X: 90, Y: 60}, frame, 16, theme.Accent, false)
		})
	}, 1000, 600)
	tt.SetScale(1)
	if move != nil {
		move(tt)
		tt.Frame()
	}
	return tt.Image()
}

// gripClusters groups the dark pixels inside r, so the test counts dots rather
// than guessing where the painter put them. The plate is light enough to stay
// out of the count.
func gripClusters(img *image.RGBA, r image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	seen := map[image.Point]bool{}
	dark := func(p image.Point) bool {
		if !p.In(r) {
			return false
		}
		c := img.RGBAAt(p.X, p.Y)
		return c.R < 200 && c.G < 200 && c.B < 200
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			start := image.Point{X: x, Y: y}
			if seen[start] || !dark(start) {
				continue
			}
			box := image.Rect(x, y, x+1, y+1)
			queue := []image.Point{start}
			seen[start] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				box = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for _, next := range []image.Point{{p.X - 1, p.Y}, {p.X + 1, p.Y}, {p.X, p.Y - 1}, {p.X, p.Y + 1}} {
					if !seen[next] && dark(next) {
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

// lightClusters groups the bright pixels inside r: the handle's plate is the
// accent colour now, so its dots are the light marks on it. The dots are
// white but only 2 DIP across and round, so antialiasing leaves no pixel at
// full ink: over the accent plate (37,99,235) the lightest dot pixel measures
// about (193,210,249). The cutoff sits under that and far over the plate, so
// each dot still counts as one 2×2 mark — a >200 cutoff can never match and
// counted zero dots.
func lightClusters(img *image.RGBA, r image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	seen := map[image.Point]bool{}
	light := func(p image.Point) bool {
		if !p.In(r) {
			return false
		}
		c := img.RGBAAt(p.X, p.Y)
		return c.R > 190 && c.G > 190 && c.B > 190
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			start := image.Point{X: x, Y: y}
			if seen[start] || !light(start) {
				continue
			}
			box := image.Rect(x, y, x+1, y+1)
			queue := []image.Point{start}
			seen[start] = true
			for len(queue) > 0 {
				p := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				box = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1))
				for _, next := range []image.Point{{p.X - 1, p.Y}, {p.X + 1, p.Y}, {p.X, p.Y - 1}, {p.X, p.Y + 1}} {
					if !seen[next] && light(next) {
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

func TestHoveredRowHandleDrawsTheSixDotGrip(t *testing.T) {
	// The first row handle's plate is cx-5..cx+5, cy-12..cy+12, and the
	// handle now sits on the table's own edge: cx is 140 and cy is 160, so the
	// plate is 135,148..145,172.
	plate := image.Rect(135, 148, 145, 172)
	img := renderPreview(t, previewFrame(nil), func(tt *ui.Tester) {
		tt.MoveTo(ui.Point{X: 140, Y: 160})
	})
	cs := lightClusters(img, plate.Inset(2))
	if len(cs) != 6 {
		t.Fatalf("hovered row handle = %d dots, want the six-dot grip: %+v", len(cs), cs)
	}
	columns, rows := map[int]bool{}, map[int]bool{}
	for _, box := range cs {
		if box.Dx() != 2 || box.Dy() != 2 {
			t.Fatalf("dot = %dx%d DIP, want 2x2: %+v", box.Dx(), box.Dy(), box)
		}
		columns[int(math.Round(float64(box.Min.X+box.Max.X)/2))] = true
		rows[int(math.Round(float64(box.Min.Y+box.Max.Y)/2))] = true
	}
	if len(columns) != 2 || len(rows) != 3 {
		t.Fatalf("grip grid = %d columns × %d rows, want 2 × 3: %+v", len(columns), len(rows), cs)
	}
}

func TestHandleDragGapDrawsTheTwoDIPInsertionBar(t *testing.T) {
	accent := ui.LightTheme().Accent
	// The row gap band keeps its old 4 DIP bounds, so the 2 DIP bar centres
	// on row edge y=260: rows 259 and 260.
	img := renderPreview(t, previewFrame(&DragPreview{
		LineStart: 3, Axis: tablemodel.Rows, First: 0, Last: 0, Index: 0,
		Gap: 3, Position: 100, Moving: true,
	}), nil)
	if got := accentCountY(img, 300, 250, 270); got != 2 {
		t.Fatalf("row gap bar = %d DIP thick, want 2", got)
	}
	if got := img.RGBAAt(300, 259); !sameRGBA(got, accent) {
		t.Fatalf("row gap bar colour = %+v, want the theme accent %+v", got, accent)
	}
	if got := horizontalSpan(img, 259, 130, 550); got < 400 || got > 402 {
		t.Fatalf("row gap bar spans %d DIP, want the table's 400 DIP viewport", got)
	}

	// The column gap keeps its old 4 DIP band too, so the bar centres on
	// column edge x=340: columns 339 and 340.
	img = renderPreview(t, previewFrame(&DragPreview{
		LineStart: 3, Axis: tablemodel.Columns, First: 0, Last: 0, Index: 0,
		Gap: 2, Position: 100, Moving: true,
	}), nil)
	if got := accentCountX(img, 200, 330, 350); got != 2 {
		t.Fatalf("column gap bar = %d DIP thick, want 2", got)
	}
	if got := img.RGBAAt(339, 200); !sameRGBA(got, accent) {
		t.Fatalf("column gap bar colour = %+v, want the theme accent %+v", got, accent)
	}
	if got := verticalSpan(img, 339, 130, 270); got < 120 || got > 122 {
		t.Fatalf("column gap bar spans %d DIP, want the table's 120 DIP height", got)
	}
}

// bandGhostOrigin places one band's ghost exactly as the component does: the
// document pointer through ToWin, the press's grab negated, and the framework's
// placement. It is a test seam for the rule, not a second implementation.
func bandGhostOrigin(viewport ui.Rect, pointer Point, item Table, drag DragPreview, scrollY float32) (gx, gy float32) {
	grabX, grabY := handleGhostOffsetX, handleGhostOffsetY
	if dx, dy, ok := dragGrabOffset(item, drag); ok {
		grabX, grabY = dx, dy
	}
	p := dragghost.ToWin(dragghost.DocPoint{X: viewport.X + pointer.X, Y: viewport.Y + pointer.Y}, scrollY)
	box := dragghost.Carried{Box: ui.Rect{W: drag.DragW, H: drag.DragH}}.
		Place(p, dragghost.Point{X: -grabX, Y: -grabY}, viewport, dragghost.PolicyFor(dragghost.TableBand))
	return box.X, box.Y
}

// accentCountY counts the accent pixels across y at x, which is the bar's
// thickness when a horizontal bar crosses the line.
func accentCountY(img *image.RGBA, x, y0, y1 int) int {
	n := 0
	for y := y0; y <= y1; y++ {
		if isAccent(img.RGBAAt(x, y)) {
			n++
		}
	}
	return n
}

// accentCountX counts the accent pixels across x at y, for a vertical bar.
func accentCountX(img *image.RGBA, y, x0, x1 int) int {
	n := 0
	for x := x0; x <= x1; x++ {
		if isAccent(img.RGBAAt(x, y)) {
			n++
		}
	}
	return n
}

// horizontalSpan measures an accent run along x at y.
func horizontalSpan(img *image.RGBA, y, x0, x1 int) int {
	first, last := -1, -1
	for x := x0; x <= x1; x++ {
		if isAccent(img.RGBAAt(x, y)) {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

// verticalSpan measures an accent run along y at x.
func verticalSpan(img *image.RGBA, x, y0, y1 int) int {
	first, last := -1, -1
	for y := y0; y <= y1; y++ {
		if isAccent(img.RGBAAt(x, y)) {
			if first < 0 {
				first = y
			}
			last = y
		}
	}
	if first < 0 {
		return 0
	}
	return last - first + 1
}

// isAccent tells the blue insertion bar from the table's grey controls. A
// half-transparent accent painted over the page is too pale for it; the bar
// itself is the full accent.
func isAccent(c color.RGBA) bool {
	return c.R < 100 && c.B > 180
}

// sameRGBA compares an image pixel with a theme colour.
func sameRGBA(pixel color.RGBA, c s.Color) bool {
	return pixel.R == c.R && pixel.G == c.G && pixel.B == c.B && pixel.A == c.A
}

// TestDraggedGhostOriginFollowsThePointerAtEveryBandSize pins the band
// ghost's rule: it is the table's structure under the hand, so its origin is
// the pointer's window position plus the grab offset, at any scroll and any
// band size, and it may overflow the viewport and the page. An earlier version
// kept the old inset clamp whenever the band fit the viewport, which pinned a
// tall column to viewport.H-ghostH-8 — up to 339 DIP from the pointer — and
// read as the ghost coming off the hand. The table's block ghost already lets
// a table overflow, and a band follows the same rule; the fits-clamp assertion
// is therefore revoked, not relaxed. The origin itself is now decided by
// dragghost.Carried.Place, the same placement a block's ghost uses.
func TestDraggedGhostOriginFollowsThePointerAtEveryBandSize(t *testing.T) {
	item := boundaryFrame()
	// The editor's page height, in window space: 700 DIP, as in the report.
	viewport := ui.Rect{X: 100, Y: 0, W: 600, H: 700}

	// A whole column of a 13-row table: 445.12 DIP tall, so it fits the
	// viewport but not under a pointer at 586 or 386 — exactly the shape the
	// fits-clamp used to pin at 246.88.
	tall := DragPreview{
		LineStart: 3, Axis: tablemodel.Columns, First: 0, Last: 0,
		DragW: 273.33, DragH: 445.12, StartX: 140, StartY: 40, Moving: true,
	}
	for _, tc := range []struct {
		name              string
		scrollY, pointerY float32
	}{
		{"tall band, scroll 0", 0, 586},
		{"tall band, scroll 200", 200, 386},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The pointer arrives in document space: the window point plus
			// the scroll, less the page's own top.
			pointer := Point{X: 300, Y: tc.pointerY + tc.scrollY - viewport.Y}
			gx, gy := bandGhostOrigin(viewport, pointer, item, tall, tc.scrollY)
			// grabY is 0: the press was at the band's top edge.
			if math.Abs(float64(gy-tc.pointerY)) > 0.5 {
				t.Fatalf("tall column ghost gy = %v, want the pointer's window y %v (scroll %v); the old clamp said %v",
					gy, tc.pointerY, tc.scrollY, viewport.Y+viewport.H-tall.DragH-8)
			}
			if gx != 300 {
				t.Fatalf("tall column ghost gx = %v, want 300", gx)
			}
			if gy+tall.DragH <= viewport.Y+viewport.H {
				t.Fatalf("tall column ghost bottom = %v, want it allowed past the viewport bottom %v",
					gy+tall.DragH, viewport.Y+viewport.H)
			}
		})
	}

	// A small band near the page's bottom edge follows too: the old clamp
	// pulled it up to 589.28 so its bottom stayed in the viewport.
	small := DragPreview{
		LineStart: 3, Axis: tablemodel.Columns, First: 0, Last: 0,
		DragW: 100, DragH: 102.72, StartX: 140, StartY: 40, Moving: true,
	}
	gx, gy := bandGhostOrigin(viewport, Point{X: 300, Y: 600}, item, small, 0)
	if math.Abs(float64(gy-600)) > 0.5 || gx != 300 {
		t.Fatalf("small column ghost origin = (%v,%v), want (300,600): the pointer's own place", gx, gy)
	}

	// The row mirror: a band wider than the viewport keeps following the
	// pointer instead of sitting at the viewport's left edge.
	row := DragPreview{
		LineStart: 3, Axis: tablemodel.Rows, First: 0, Last: 0,
		DragW: 900, DragH: 40, StartX: 40, StartY: 80, Moving: true,
	}
	gx, gy = bandGhostOrigin(viewport, Point{X: 700, Y: 250}, item, row, 0)
	if gx != 800 {
		t.Fatalf("wide row ghost gx = %v, want the pointer's own x 800 (grab 0)", gx)
	}
	if math.Abs(float64(gy-210)) > 0.5 {
		t.Fatalf("wide row ghost gy = %v, want the pointer's 250 less its grab y 40", gy)
	}
	if gx+row.DragW <= viewport.X+viewport.W {
		t.Fatalf("wide row ghost right = %v, want it allowed past the viewport right %v",
			gx+row.DragW, viewport.X+viewport.W)
	}
}

type testHost struct {
	frame   Frame
	actions []Action
	// mark is the strip-click pair standing, as the boundary buttons read
	// it: axis and boundary hover, or nothing.
	mark      bool
	markAxis  tablemodel.Axis
	markIndex int
}

func (h *testHost) Frame() Frame { return h.frame }
func (h *testHost) Dispatch(action Action) (Result, error) {
	h.actions = append(h.actions, action)
	return Result{Changed: true}, nil
}
func (h *testHost) EdgeAction(action Action) (Result, error) {
	h.actions = append(h.actions, action)
	return Result{Changed: true}, nil
}
func (*testHost) Focus()                                                {}
func (*testHost) MenuScroll(int, ui.Rect, ui.Rect, ui.ScrollEvent) bool { return false }
func (*testHost) MenuHover(int, ui.Rect, ui.Rect, float32, float32)     {}

// InsertMark is the pair standing, if the test raised one.
func (h *testHost) InsertMark(int) (tablemodel.Axis, int, bool) {
	if !h.mark {
		return 0, 0, false
	}
	return h.markAxis, h.markIndex, true
}

// ClearInsertMark spends the pair.
func (h *testHost) ClearInsertMark() { h.mark = false }

// HandleWake makes no value: this host draws every handle where it is.
func (*testHost) HandleWake(string) {}

// HandleGrowth reports a handle that has never opened: the pixel tests assert
// what a handle paints, not how long it takes to get there.
func (*testHost) HandleGrowth(string, time.Time) float32 { return 0 }

// HandlePhase reports every phase as already reached, at the shape its target
// names.
func (*testHost) HandlePhase(_ string, target HandleTarget, _ time.Time) HandleMotion {
	return FixedMotion(target.Growth())
}

// ToolbarPrepare makes no values, and ToolbarPhase reports the toolbar already
// where it is going, fully veiled when shown: the pixel tests assert what a bar
// paints, not how it travels.
func (*testHost) ToolbarPrepare() {}
func (*testHost) ToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, _ bool) (ui.Rect, float32, bool) {
	if shown {
		return target, 1, false
	}
	return ui.Rect{}, 0, false
}

// ToolbarBar is the bar the toolbar was last shown with.
func (*testHost) ToolbarBar() floattoolbar.Model { return floattoolbar.Model{} }

func TestComponentExposesFrameAndDispatchesTypedActions(t *testing.T) {
	host := &testHost{frame: Frame{Tables: []Table{{LineStart: 17}}}}
	component := New(host)
	if got := component.Frame(); len(got.Tables) != 1 || got.Tables[0].LineStart != 17 {
		t.Fatalf("frame = %+v", got)
	}
	action := Action{Kind: SelectCell, LineStart: 17, Focus: tablemodel.Cell{Row: 2, Col: 1}}
	result, err := component.Dispatch(action)
	if err != nil || !result.Changed || len(host.actions) != 1 ||
		host.actions[0].Kind != action.Kind || host.actions[0].LineStart != action.LineStart || host.actions[0].Focus != action.Focus {
		t.Fatalf("dispatch = %+v, %v; actions = %+v", result, err, host.actions)
	}
}

func TestCellAtPointUsesViewportAndHorizontalOffset(t *testing.T) {
	frame := Table{
		Bounds:           Rect{X: 20, Y: 30, W: 90, H: 40},
		Viewport:         Rect{W: 60, H: 40},
		Columns:          []float32{0, 30, 60, 90},
		Rows:             []float32{0, 20, 40},
		CellCounts:       []int{3, 3},
		HorizontalOffset: 30,
	}
	cell, ok := CellAtPoint(frame, frame.Bounds.X+5, frame.Bounds.Y+5)
	if !ok || cell != (tablemodel.Cell{Row: 0, Col: 1}) {
		t.Fatalf("scrolled cell = %+v, %v", cell, ok)
	}
	if _, ok := CellAtPoint(frame, frame.Bounds.X+61, frame.Bounds.Y+5); ok {
		t.Fatal("point outside the table viewport hit a cell")
	}
}

func TestRowAndColumnAtPointClampTrailingEdges(t *testing.T) {
	rows := []float32{0, 10, 25}
	cols := []float32{0, 20, 50}
	if got := RowAtPoint(rows, 25); got != 1 {
		t.Fatalf("trailing row = %d, want 1", got)
	}
	if got := ColumnAtPoint(cols, 50); got != 1 {
		t.Fatalf("trailing column = %d, want 1", got)
	}
}

// TestOverflowFadeMarksTheCutSide is the wide table's half of the shared
// overflow rule: the paper thins on the side more columns continue, and the
// other side stays clear. The bar band is not involved: a table scrolls
// sideways inside the page.
func TestOverflowFadeMarksTheCutSide(t *testing.T) {
	page := ui.Rect{X: 0, Y: 0, W: 400, H: 300}
	table := Table{
		Bounds:           Rect{X: 100, Y: 100, W: 500, H: 120},
		Viewport:         Rect{X: 100, Y: 100, W: 200, H: 120},
		Columns:          []float32{0, 120, 260, 500},
		Rows:             []float32{0, 40, 80, 120},
		CellCounts:       []int{3, 3, 3},
		HorizontalOffset: 0,
	}
	shot := func(offset float32) *ui.Tester {
		host := &testHost{frame: Frame{Tables: []Table{table}}}
		host.frame.Tables[0].HorizontalOffset = offset
		component := New(host)
		tester := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(255, 255, 255)))
			component.OverflowFade(page, host.Frame(), true)
		}, 400, 300)
		tester.Frame()
		return tester
	}
	// The page paper, dark, in the cut band; white elsewhere. The band is
	// content: it stops one DIP inside the viewport, where the table paints
	// its own edge, so the edge itself never takes the fade.
	left, right := int(table.Bounds.X)+2, int(table.Bounds.X+table.Viewport.W)-2
	img := shot(0).Image()
	if got := img.RGBAAt(right, 160); got.R > 90 {
		t.Fatalf("the table's right edge did not fade: %v", got)
	}
	if got := img.RGBAAt(left, 160); got.R < 200 {
		t.Fatalf("the table faded on its settled left edge: %v", got)
	}
	img = shot(300).Image()
	if got := img.RGBAAt(left, 160); got.R > 90 {
		t.Fatalf("the table's left edge did not fade once scrolled: %v", got)
	}
	if got := img.RGBAAt(right, 160); got.R < 200 {
		t.Fatalf("the table faded on its settled right edge: %v", got)
	}
	// Content that fits takes no fade at all.
	short := table
	short.Columns = []float32{0, 80, 180}
	host := &testHost{frame: Frame{Tables: []Table{short}}}
	component := New(host)
	fitted := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(255, 255, 255)))
		component.OverflowFade(page, host.Frame(), true)
	}, 400, 300)
	fitted.Frame()
	img = fitted.Image()
	if got := img.RGBAAt(299, 160); got.R < 200 {
		t.Fatalf("a table that fits faded: %v", got)
	}
}
