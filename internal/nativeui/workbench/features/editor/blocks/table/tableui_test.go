package tableui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/floattoolbar"
)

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
func (*testHost) Focus()                                              {}
func (*testHost) MenuInput(int, ui.Rect, ui.Rect, ui.InputEvent) bool { return false }

// InsertMark is the pair standing, if the test raised one.
func (h *testHost) InsertMark(int) (tablemodel.Axis, int, bool) {
	if !h.mark {
		return 0, 0, false
	}
	return h.markAxis, h.markIndex, true
}

// ClearInsertMark spends the pair.
func (h *testHost) ClearInsertMark() { h.mark = false }

// HandleGrowth reports a handle that has never opened: the pixel tests assert
// what a handle paints, not how long it takes to get there.
func (*testHost) HandleGrowth(string, time.Time) float32 { return 0 }

// HandlePhase reports every phase as already reached, at the shape its target
// names.
func (*testHost) HandlePhase(_ string, target HandleTarget, _ time.Time) (time.Time, float32) {
	return time.Time{}, target.growth()
}

// ToolbarPhase reports the toolbar already where it is going, fully veiled
// when shown: the pixel tests assert what a bar paints, not how it travels.
func (*testHost) ToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, _ time.Time, _ bool) (ui.Rect, float32, bool) {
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
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
			component.OverflowFade(c, page, host.Frame(), true)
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
	fitted := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		component.OverflowFade(c, page, host.Frame(), true)
	}, 400, 300)
	fitted.Frame()
	img = fitted.Image()
	if got := img.RGBAAt(299, 160); got.R < 200 {
		t.Fatalf("a table that fits faded: %v", got)
	}
}
