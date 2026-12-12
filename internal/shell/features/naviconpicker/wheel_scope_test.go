package naviconpicker

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// TestWheelOverTheIconPickerStaysInThePicker: the picker floats over the
// page, and the wheel belongs to it. Its grid scrolls while it can, and at
// its end the notch is swallowed instead of scrolling the page behind the
// panel; the panel's own padding is the picker's too.
func TestWheelOverTheIconPickerStaysInThePicker(t *testing.T) {
	options := make([]Option, 60)
	for i := range options {
		options[i] = Option{ID: fmt.Sprintf("icon-%02d", i), Label: fmt.Sprintf("Icon %02d", i)}
	}
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var scroll ui.ScrollState
	var indicator scrollbar.Indicator
	var page ui.ScrollState
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(&page).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(150))
				ui.Column().Style(s.Width(336)).Children(func() {
					Render(ViewModel{Results: options, Scroll: &scroll, ScrollIndicator: &indicator}, nil)
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1400))
			})
		})
	}, 420, 500)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY <= 0 {
		t.Fatal("the fixture page must scroll behind the picker")
	}

	// The grid: the wheel moves it, and the page stays.
	cell, ok := tt.Find("Icon 24")
	if !ok {
		t.Fatalf("no grid row: %q", tt.Texts())
	}
	x, y := cell.X+cell.W/2, cell.Y+cell.H/2
	tt.Move(x, y)
	tt.Frame()
	tt.Scroll(x, y, 0, 120)
	tt.Frame()
	if scroll.Y <= 0 {
		t.Fatalf("the wheel over the grid did not scroll the picker: %+v", scroll)
	}
	if page.Y != 0 {
		t.Fatalf("the wheel over the grid moved the page to %v", page.Y)
	}

	// Past the grid's end: the picker keeps the rest.
	for i := 0; i < 12; i++ {
		tt.Scroll(x, y, 0, 240)
	}
	tt.Frame()
	tt.Scroll(x, y, 0, 240)
	tt.Frame()
	if page.Y != 0 {
		t.Fatalf("the wheel at the grid's end moved the page to %v", page.Y)
	}

	// The panel's padding, clear of the grid: the picker's, not the page's.
	title, ok := tt.Find(i18n.IconPickerTitle())
	if !ok {
		t.Fatalf("no panel title: %q", tt.Texts())
	}
	px, py := title.X-6, title.Y-6
	tt.Move(px, py)
	tt.Frame()
	tt.Scroll(px, py, 0, 240)
	tt.Frame()
	if page.Y != 0 {
		t.Fatalf("the wheel on the panel's padding moved the page to %v", page.Y)
	}
}
