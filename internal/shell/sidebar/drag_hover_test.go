package sidebar

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// dragModel names the tree's folder apart from the type rows, so a label finds
// one row: a note in Journal, a folder for it to land in, and a chosen note
// beside them.
func dragModel() ViewModel {
	model := testModel()
	model.Drop = &DropState{}
	model.Tree = []TreeRow{
		{Path: "Library", Title: "Library", Directory: true, Expanded: true},
		{Path: "Library/Roadmap.md", Title: "Roadmap", Depth: 1, Selected: true},
		{Path: "Journal", Title: "Journal", Directory: true},
		{Path: "Journal/Day one.md", Title: "Day one", Depth: 1},
	}
	return model
}

// dragOver presses at from, moves in steps to to and stays pressed there: a
// press that moved is a drag, and the steps let the strip judge each place.
func dragOver(tester *ui.Tester, fromX, fromY, toX, toY float32) {
	tester.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{X: fromX + (toX-fromX)*f, Y: fromY + (toY-fromY)*f})
	}
}

// TestADragPaintsNoHoverButItsDropTargetStillDoes: a drag is a move, not a
// hover. A row it crosses, and the row it came from, keep their resting fill
// while the drag is in flight; the folder that would take the note paints the
// drop, and the hover comes back once the hand lets go.
func TestADragPaintsNoHoverButItsDropTargetStillDoes(t *testing.T) {
	tester, _ := render(t, dragModel(), false)
	find := func(label string) ui.Rect {
		t.Helper()
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("row %q missing; texts=%v", label, tester.Texts())
		}
		return rect
	}
	// A row's own fill paints its whole width, past the label and its icon.
	// The copy a drag carries hangs above the pointer when the press took the
	// row by its foot, so its lower band is the row's own paint.
	fill := func(rect ui.Rect) color.RGBA {
		return tester.Image().RGBAAt(300, int(rect.Y+rect.H-4))
	}
	collection, folder, source := find("All notes"), find("Library"), find("Day one")
	rest := fill(collection)

	// The pointer over a row is a hover, and shows its own fill.
	tester.MoveTo(ui.Point{X: collection.X + 40, Y: collection.Y + 14})
	tester.Frame()
	hovered := fill(collection)
	if hovered == rest {
		t.Fatalf("a hovered row paints its resting fill %v", rest)
	}
	tester.MoveTo(ui.Point{X: 310, Y: 620})
	tester.Frame()
	if got := fill(collection); got != rest {
		t.Fatalf("the row rests at %v, want %v", got, rest)
	}

	dragOver(tester, source.X+40, source.Y+source.H-2, collection.X+40, collection.Y+14)
	tester.Frame()
	tester.Frame()
	if got := fill(collection); got != rest {
		t.Fatalf("the row a drag crosses paints %v, want its resting %v", got, rest)
	}
	if got := fill(source); got != rest {
		t.Fatalf("the row a drag carries paints %v, want its resting %v", got, rest)
	}

	// The folder the note would land in paints the drop: since the dashed
	// overlay took the border's place, its low fill sits over the wash, so
	// the target reads as neither its resting row nor a hover.
	tester.MoveTo(ui.Point{X: folder.X + 40, Y: folder.Y + 14})
	tester.Frame()
	tester.Frame()
	if got := fill(folder); got == rest {
		t.Fatalf("the drop target paints its resting fill %v", rest)
	}
	if got := fill(source); got != rest {
		t.Fatalf("the row a drag carries paints %v, want its resting %v", got, rest)
	}

	tester.Release(ui.Point{X: folder.X + 40, Y: folder.Y + 14})
	tester.Frame()
	tester.MoveTo(ui.Point{X: collection.X + 40, Y: collection.Y + 14})
	tester.Frame()
	if got := fill(collection); got != hovered {
		t.Fatalf("the row hovers again at %v, want %v", got, hovered)
	}
}
