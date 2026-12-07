package tableui

import (
	"testing"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
)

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
