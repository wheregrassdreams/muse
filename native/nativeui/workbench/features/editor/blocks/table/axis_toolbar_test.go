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
