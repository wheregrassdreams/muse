package preview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// tableLayer is a two-row, two-column table-shaped layer: each cell has one
// run, and the first cell of the first row wraps onto a second line.
func tableLayer() *TextLayer {
	return &TextLayer{
		Separator: "\t",
		Runs: []Run{
			{Rect: ui.Rect{X: 0, Y: 0, W: 60, H: 20}, Text: "A long", Row: 1, Cell: 1},
			{Rect: ui.Rect{X: 0, Y: 20, W: 40, H: 20}, Text: "cell", Row: 1, Cell: 1},
			{Rect: ui.Rect{X: 70, Y: 0, W: 30, H: 20}, Text: "B", Row: 1, Cell: 2},
			{Rect: ui.Rect{X: 0, Y: 40, W: 30, H: 20}, Text: "C", Row: 2, Cell: 1},
			{Rect: ui.Rect{X: 70, Y: 40, W: 30, H: 20}, Text: "D", Row: 2, Cell: 2},
		},
	}
}

func TestTableShapedLayerCopiesCellsByTabAndRowsByNewline(t *testing.T) {
	layer := tableLayer()
	all := Selection{Active: true, Anchor: Caret{Run: 0}, Focus: Caret{Run: 4, Offset: 1}}
	if got, want := layer.SelectedText(all), "A longcell\tB\nC\tD"; got != want {
		t.Fatalf("whole table selected %q, want %q", got, want)
	}
}

func TestTableShapedLayerJoinsWrappedLinesWithoutSeparator(t *testing.T) {
	layer := tableLayer()
	// The two visual lines of one cell are one cell's text on copy.
	sel := Selection{Active: true, Anchor: Caret{Run: 0, Offset: 0}, Focus: Caret{Run: 1, Offset: 4}}
	if got, want := layer.SelectedText(sel), "A longcell"; got != want {
		t.Fatalf("wrapped cell selected %q, want %q", got, want)
	}
}

func TestTableShapedLayerKeepsEmptyCellsAndRows(t *testing.T) {
	layer := &TextLayer{
		Separator: "\t",
		Runs: []Run{
			{Rect: ui.Rect{W: 20, H: 20}, Text: "A", Row: 1, Cell: 1},
			{Rect: ui.Rect{X: 20, W: 20, H: 20}, Row: 1, Cell: 2},
			{Rect: ui.Rect{X: 40, W: 20, H: 20}, Text: "C", Row: 1, Cell: 3},
			{Rect: ui.Rect{X: 0, Y: 20, W: 20, H: 20}, Text: "D", Row: 2, Cell: 1},
		},
	}
	all := Selection{Active: true, Anchor: Caret{Run: 0}, Focus: Caret{Run: 3, Offset: 1}}
	if got, want := layer.SelectedText(all), "A\t\tC\nD"; got != want {
		t.Fatalf("empty cell selected %q, want %q", got, want)
	}
}

func TestFlatLayerStillJoinsEveryRunWithSeparator(t *testing.T) {
	layer := &TextLayer{Runs: []Run{
		{Rect: ui.Rect{W: 20, H: 20}, Text: "Alpha"},
		{Rect: ui.Rect{X: 20, W: 20, H: 20}, Text: "Beta"},
	}}
	sel := Selection{Active: true, Anchor: Caret{Run: 0}, Focus: Caret{Run: 1, Offset: 4}}
	if got, want := layer.SelectedText(sel), "Alpha\nBeta"; got != want {
		t.Fatalf("flat layer selected %q, want %q", got, want)
	}
}
