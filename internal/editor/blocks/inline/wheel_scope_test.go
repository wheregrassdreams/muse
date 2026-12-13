package inlineui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestWheelOverThePickerStaysInThePicker: the panel is a floating surface.
// A wheel over its rows scrolls them; a wheel it cannot take, and a wheel
// over its padding, leaves the page behind at its offset.
func TestWheelOverThePickerStaysInThePicker(t *testing.T) {
	var popup Popup
	items := suggestions(14)
	popup.Replace("note", 0, 4, items)
	frame := popup.Frame()
	viewport := ui.Rect{W: 900, H: 320}
	bounds := Bounds(viewport, triggerAnchor(100, 100), 0, frame.RowCount())
	popup.SetBounds(bounds)
	frame = popup.Frame()
	frame.opened = time.Now().Add(-time.Hour)

	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	page := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(page).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(2000), s.NoShrink(true))
			Render(frame, func(Action) {})
		})
	}, viewport.W, viewport.H)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY() <= 0 {
		t.Fatal("the fixture page must scroll behind the picker")
	}

	x := bounds.X + bounds.W/2
	y := bounds.Y + picker.padding + 2*picker.rowH
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 120)
	tt.Frame()
	if page.Y() != 0 {
		t.Fatalf("the wheel over the picker moved the page to %v", page.Y())
	}

	// To the list's end, then past it: the panel swallows the rest.
	for i := 0; i < 8; i++ {
		tt.Scroll(ui.Point{X: x, Y: y}, 0, 240)
	}
	tt.Frame()
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 240)
	tt.Frame()
	if page.Y() != 0 {
		t.Fatalf("the wheel at the picker's end moved the page to %v", page.Y())
	}

	// The padding, clear of a row: the panel's, not the page's.
	px := bounds.X + picker.border
	py := bounds.Y + bounds.H - picker.hintH/2
	tt.MoveTo(ui.Point{X: px, Y: py})
	tt.Frame()
	tt.Scroll(ui.Point{X: px, Y: py}, 0, 240)
	tt.Frame()
	if page.Y() != 0 {
		t.Fatalf("the wheel on the picker's padding moved the page to %v", page.Y())
	}
}
