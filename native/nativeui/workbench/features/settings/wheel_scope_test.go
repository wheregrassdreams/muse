package settings

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWheelOverTheSettingsDialogStaysInTheDialog: the dialog is a surface of
// its own. Its page scrolls, the dim around it is the dialog's too, and the
// wheel never reaches the page behind.
func TestWheelOverTheSettingsDialogStaysInTheDialog(t *testing.T) {
	const w, h = 900, 520
	controller := newController()
	controller.OpenAt(EditorPage)
	var page ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(&page).Children(func() {
			ui.Box(c).FillWidth().Height(2400).Shrink(0)
		})
		controller.renderDialog(c, ViewModel{}, nil)
	}, w, h)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY <= 0 {
		t.Fatal("the fixture page must scroll behind the dialog")
	}

	// The page's own content: the wheel scrolls the dialog and the page stays.
	x, y := float32(w/2), float32(h/2)
	tt.Move(x, y)
	tt.Frame()
	for i := 0; i < 4; i++ {
		tt.Scroll(x, y, 0, 240)
	}
	tt.Frame()
	if controller.state.scroll.Y <= 0 {
		t.Fatalf("the wheel over the dialog did not scroll it: %+v", controller.state.scroll)
	}
	if page.Y != 0 {
		t.Fatalf("the wheel over the dialog moved the page to %v", page.Y)
	}

	// Its dim, clear of the panel: the dialog's, not the page's.
	tt.Move(4, 4)
	tt.Frame()
	tt.Scroll(4, 4, 0, 240)
	tt.Frame()
	if page.Y != 0 {
		t.Fatalf("the wheel on the dialog's dim moved the page to %v", page.Y)
	}
}
