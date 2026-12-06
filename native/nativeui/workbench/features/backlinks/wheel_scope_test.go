package backlinks

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/ui/scrollbar"
	"muse/vault/links"
)

// TestWheelOverTheBacklinksSheetStaysInTheSheet: the sheet owns the wheel.
// Its list scrolls, and neither the card nor the dim around it moves the
// page behind.
func TestWheelOverTheBacklinksSheetStaysInTheSheet(t *testing.T) {
	model := Model{Ready: true}
	for i := 0; i < 12; i++ {
		model.Incoming = append(model.Incoming, links.BacklinkSource{
			Source: fmt.Sprintf("notes/source-%02d.md", i), Start: i * 20, Count: 1,
		})
	}
	var scroll ui.ScrollState
	var indicator scrollbar.Indicator
	var page ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(&page).Children(func() {
			ui.Box(c).FillWidth().Height(3000).Shrink(0)
		})
		Render(c, model, &scroll, &indicator, func(Action) {})
	}, 1200, 900)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY <= 0 {
		t.Fatal("the fixture page must scroll behind the sheet")
	}
	for _, at := range [][2]float32{{600, 450}, {10, 10}} {
		tt.Move(at[0], at[1])
		tt.Frame()
		for i := 0; i < 6; i++ {
			tt.Scroll(at[0], at[1], 0, 240)
		}
		tt.Frame()
		if page.Y != 0 {
			t.Fatalf("a wheel at %v moved the page to %v", at, page.Y)
		}
	}
}
