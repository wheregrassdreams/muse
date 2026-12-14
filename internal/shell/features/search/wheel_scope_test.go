package search

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestWheelOverTheSearchPaneStaysInThePane: the sheet owns the wheel. Its
// results scroll, and neither the dim nor the end of the list moves the
// page behind it.
func TestWheelOverTheSearchPaneStaysInThePane(t *testing.T) {
	state := newWorkspaceState()
	state.show()
	recent := make([]RecentItem, 12)
	for i := range recent {
		recent[i] = RecentItem{
			Path:      fmt.Sprintf("notes/recent-%02d.md", i),
			Title:     fmt.Sprintf("Recent note %02d", i),
			PathLabel: fmt.Sprintf("notes/recent-%02d.md", i),
		}
	}
	view := WorkspaceView{Recent: recent}
	page := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(page).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(3000), s.NoShrink(true))
		})
		render(&state, view, func(WorkspaceAction) {})
	}, 1200, 900)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY() <= 0 {
		t.Fatal("the fixture page must scroll behind the search sheet")
	}
	// The pane is centred; its middle is over the results.
	for _, at := range [][2]float32{{600, 450}, {10, 10}} {
		tt.MoveTo(ui.Point{X: at[0], Y: at[1]})
		tt.Frame()
		for i := 0; i < 10; i++ {
			tt.Scroll(ui.Point{X: at[0], Y: at[1]}, 0, 240)
		}
		tt.Frame()
		if page.Y() != 0 {
			t.Fatalf("a wheel at %v moved the page to %v", at, page.Y())
		}
	}
}
