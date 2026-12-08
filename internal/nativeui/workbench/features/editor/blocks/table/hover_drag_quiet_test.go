package tableui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dnd"
)

// quietTester draws a table's chrome and an invisible drag source in a corner,
// so a value can be dragged across the chrome without a copy covering the
// pixels under test.
func quietTester(t *testing.T, draw func(*ui.Context)) *ui.Tester {
	t.Helper()
	theme := ui.LightTheme()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			dnd.Carries(ui.Box(c).Absolute().Left(2).Top(2).Width(8).Height(8),
				dnd.Item{Kind: dnd.Note, ID: "a.md", Label: "a"}, "test")
			draw(c)
		})
	}, 1000, 600)
	tt.SetScale(1)
	tt.Frame()
	return tt
}

// quietPointer presses the source and walks onto x, y, leaving the value in
// flight as a hand crossing the chrome does.
func quietPointer(tt *ui.Tester, x, y float32) {
	tt.Press(6, 6)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.Move(6+(x-6)*f, 6+(y-6)*f)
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
func quietPixel(img *image.RGBA, x, y float32) ui.Color {
	c := img.RGBAAt(int(x), int(y))
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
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
	tt := quietTester(t, func(c *ui.Context) {
		component.EdgesView(c, previewViewport, pointer, frame, false)
	})
	rest := quietPixel(tt.Image(), x, y)

	pointer = contentPoint(x, y)
	tt.Move(x, y)
	tt.Frame()
	hover := quietPixel(tt.Image(), x, y)
	if hover == rest {
		t.Fatalf("a hovered add-row plate paints its resting ink %v", rest)
	}

	tt.Move(700, 500)
	tt.Frame()
	quietPointer(tt, x, y)
	if got := quietPixel(tt.Image(), x, y); got != rest {
		t.Fatalf("the plate a drag crosses paints %v, want its resting %v", got, rest)
	}

	tt.Release(x, y)
	tt.Frame()
	tt.Move(x, y)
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
	tt := quietTester(t, func(c *ui.Context) {
		component.SelectionHandles(c, previewViewport, pointer, frame, 16, ui.LightTheme().Accent, false)
	})
	rest := quietPixel(tt.Image(), line, cy)

	pointer = contentPoint(cx, cy)
	tt.Move(cx, cy)
	tt.Frame()
	hover := quietPixel(tt.Image(), line, cy)
	if hover == rest {
		t.Fatalf("a hovered row handle paints its resting ink %v", rest)
	}

	tt.Move(700, 500)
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
	tt.Release(cx, cy)
	tt.Frame()
	tt.Move(inRowX, inRowY)
	tt.Frame()
	if got := quietPixel(tt.Image(), line, cy); got == rest {
		t.Fatalf("a pointer in the handle's row left its strip at rest %v", rest)
	}
	quietPointer(tt, inRowX, inRowY)
	if got := quietPixel(tt.Image(), line, cy); got != rest {
		t.Fatalf("the line a drag crosses paints %v, want its resting %v", got, rest)
	}

	tt.Release(inRowX, inRowY)
	tt.Frame()
	tt.Move(cx, cy)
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
	tt := quietTester(t, func(c *ui.Context) {
		component.CellMenus(c, previewViewport, pointer, frame, false)
	})
	rest := quietPixel(tt.Image(), x, y)

	pointer = contentPoint(x, y)
	tt.Move(x, y)
	tt.Frame()
	hover := quietPixel(tt.Image(), x, y)
	if hover == rest {
		t.Fatalf("a hovered cell kebab paints its resting ink %v", rest)
	}

	tt.Move(700, 500)
	tt.Frame()
	quietPointer(tt, x, y)
	if got := quietPixel(tt.Image(), x, y); got != rest {
		t.Fatalf("the kebab a drag crosses paints %v, want its resting %v", got, rest)
	}

	tt.Release(x, y)
	tt.Frame()
	tt.Move(x, y)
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
	tt := quietTester(t, func(c *ui.Context) {
		component.SelectionHandles(c, previewViewport, contentPoint(300, 200), frame, 16, ui.LightTheme().Accent, false)
	})
	quietPointer(tt, 300, 200)
	if got := accentCountY(tt.Image(), 300, 250, 270); got != 2 {
		t.Fatalf("the held handle's bar = %d DIP thick under a drag, want 2", got)
	}
}
