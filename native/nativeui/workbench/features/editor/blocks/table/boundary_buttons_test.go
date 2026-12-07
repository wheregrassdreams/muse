package tableui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	table "github.com/wheregrassdreams/muse-editor/markdown/table"
)

// boundaryFrame is the preview frame's own table: four columns, three rows,
// at window (140,140) through (540,260) inside previewViewport.
func boundaryFrame() Table {
	return previewFrame(nil).Tables[0]
}

func TestBoundaryButtonCentersStandOnTheCrossings(t *testing.T) {
	item := boundaryFrame()
	// A column pair stands where the column's two boundaries cross the
	// table's top edge, y=140 in window space.
	points := boundaryButtonCenters(item, table.Columns, 1, previewViewport, 0)
	if len(points) != 2 {
		t.Fatalf("column pair = %d, want both marks: %+v", len(points), points)
	}
	if points[0].X != 240 || points[0].Y != 140 || points[1].X != 340 || points[1].Y != 140 {
		t.Fatalf("column marks at %+v, want (240,140) and (340,140)", points)
	}

	// A row pair stands where the row's two boundaries cross the table's
	// left edge, x=140.
	points = boundaryButtonCenters(item, table.Rows, 1, previewViewport, 0)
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
	points := boundaryButtonCenters(item, table.Columns, 2, cut, 0)
	if len(points) != 1 || points[0].X != 340 {
		t.Fatalf("clipped column pair = %+v, want the leading one at x=340", points)
	}

	// A table scrolled sideways has lost its left edge, so a row pair has
	// no crossing to stand on at all.
	scrolled := item
	scrolled.HorizontalOffset = 40
	if points := boundaryButtonCenters(scrolled, table.Rows, 1, previewViewport, 0); points != nil {
		t.Fatalf("scrolled row pair = %+v, want none", points)
	}
}

func TestBoundaryButtonsInsertAtTheBoundary(t *testing.T) {
	// A mark on a column boundary inserts before that column.
	if got := boundaryInsertAction(3, table.Columns, 1); got.Kind != InsertColumnBefore || got.First != 1 {
		t.Fatalf("column boundary 1 = %+v, want InsertColumnBefore first=1", got)
	}
	if got := boundaryInsertAction(3, table.Columns, 2); got.Kind != InsertColumnBefore || got.First != 2 {
		t.Fatalf("column boundary 2 = %+v, want InsertColumnBefore first=2", got)
	}
	// A mark on a row boundary inserts before the row it sits on — every
	// row equal, the header included: boundary zero inserts before the
	// header, which shifts the header down.
	if got := boundaryInsertAction(3, table.Rows, 2); got.Kind != InsertRowBefore || got.First != 2 {
		t.Fatalf("row boundary 2 = %+v, want InsertRowBefore row=2", got)
	}
	if got := boundaryInsertAction(3, table.Rows, 1); got.Kind != InsertRowBefore || got.First != 1 {
		t.Fatalf("row boundary 1 = %+v, want InsertRowBefore row=1", got)
	}
	if got := boundaryInsertAction(3, table.Rows, 0); got.Kind != InsertRowBefore || got.First != 0 {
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
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			component.SelectionHandles(c, previewViewport, ui.Point{X: 190, Y: 60}, frame, 16, theme.Accent, false)
		})
	}, 1000, 600)
	tt.SetScale(1)
	tt.Move(240, 140)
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
	tt2 := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			quiet.SelectionHandles(c, previewViewport, ui.Point{X: 190, Y: 160}, frame, 16, theme.Accent, false)
		})
	}, 1000, 600)
	tt2.SetScale(1)
	tt2.Move(240, 260)
	tt2.Frame()
	if got := accentCountY(tt2.Image(), 240, 137, 143); got != 0 {
		t.Fatalf("no column hover still shows %d DIP of mark, want none", got)
	}
}
