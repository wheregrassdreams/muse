package tabstriplegacy

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// liftedTester draws the strip on the canvas, as card mode does, so the bar's
// own colour is the canvas and a pill lifted off it can be told apart.
func liftedTester(model ViewModel, dark bool) *ui.Tester {
	return ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Canvas(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Canvas(c.Theme().Dark))).Children(func() {
			Render(model, func(Action) {})
		})
	}, 700, 120, ui.TesterOptions{Dark: dark})
}

// liftedSamples drags the named pill into the empty end of the bar and reads
// the fill at its middle and just inside its four edges, as the window paints
// them.
func liftedSamples(t *testing.T, title string, dark bool) (interior color.RGBA, edges [4]color.RGBA) {
	t.Helper()
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: &DragState{},
		Tabs: []Tab{
			{ID: "a", Title: "Alpha", Active: true},
			{ID: "b", Title: "Beta"},
			{ID: "c", Title: "Gamma"},
		},
	}
	tester := liftedTester(model, dark)
	tester.Frame()
	pill, ok := tester.Find(title)
	if !ok {
		t.Fatalf("%s is missing; texts=%v", title, tester.Texts())
	}
	// Take the pill by its middle and carry it past the plus, where nothing
	// but the bar lies under it.
	dragTo(tester, pill.X+pill.W/2, pill.Y+pill.H/2, 620, pill.Y+pill.H/2)
	settle(tester)
	img := tester.Image()
	// The copy keeps the grab's offset, so it stands with its middle under the
	// pointer and its top at the row it came from.
	x := float32(620) - pill.W/2
	y := pill.Y
	at := func(px, py float32) color.RGBA { return img.RGBAAt(int(px), int(py)) }
	interior = at(x+pill.W/2, y+5)
	// Half a DIP in from each edge lands on the hairline the lift draws,
	// whatever the fractional place the copy stands at.
	edges = [4]color.RGBA{
		at(x+0.5, y+pill.H/2),
		at(x+pill.W-0.5, y+pill.H/2),
		at(x+pill.W/2, y+0.5),
		at(x+pill.W/2, y+pill.H-0.5),
	}
	return interior, edges
}

// TestALiftedInactivePillKeepsItsSurface: a flat inactive pill is transparent
// at rest, but once the hand lifts it, it must read as an object: its interior
// and all four edges differ from the bar behind it. An active pill dragged the
// same way must look the same, so the lift is a state of the drag and not of
// the tab.
func TestALiftedInactivePillKeepsItsSurface(t *testing.T) {
	for _, dark := range []bool{false, true} {
		bar := rgba(theme.Canvas(dark))
		inactive, inactiveEdges := liftedSamples(t, "Beta", dark)
		if near(inactive, bar) {
			t.Fatalf("dark=%v: the lifted inactive pill's middle is the bar's colour %v", dark, bar)
		}
		for i, got := range inactiveEdges {
			if near(got, bar) {
				t.Fatalf("dark=%v: edge %d of the lifted inactive pill is the bar's colour %v", dark, i, bar)
			}
		}
		active, activeEdges := liftedSamples(t, "Alpha", dark)
		if !near(inactive, active) {
			t.Fatalf("dark=%v: the lifted inactive pill fills %v, the lifted active one %v", dark, inactive, active)
		}
		for i := range inactiveEdges {
			// The two pills are different widths, so the hairline lands on
			// slightly different fractions of a pixel; the shade, not the
			// pixel, is what "the same shape" asks for.
			if !nearWithin(inactiveEdges[i], activeEdges[i], 4) {
				t.Fatalf("dark=%v: edge %d differs between a lifted inactive %v and active %v pill",
					dark, i, inactiveEdges[i], activeEdges[i])
			}
		}
	}
}

// nearWithin is near with the tolerance a fractional pixel needs: the same
// hairline can land a few levels apart depending on where it falls.
func nearWithin(got, want color.RGBA, tol int) bool {
	return abs(int(got.R)-int(want.R)) <= tol && abs(int(got.G)-int(want.G)) <= tol && abs(int(got.B)-int(want.B)) <= tol
}
