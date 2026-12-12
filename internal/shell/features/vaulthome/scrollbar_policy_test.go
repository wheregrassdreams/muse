package vaulthome

import (
	"image"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// TestHomeBarOnlyWhileScrolling pins the overview page to the app's one
// scroll-only bar: hovering paints none, the wheel paints one, and the
// indicator's window takes it away again.
func TestHomeBarOnlyWhileScrolling(t *testing.T) {
	const w, h = 900, 700
	var cards []Card
	for i := 0; i < 48; i++ {
		n := strconv.Itoa(i)
		cards = append(cards, Card{Path: "note-" + n + ".md", Title: "Note " + n})
	}
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var scroll ui.ScrollState
	var indicator scrollbar.Indicator
	model := ViewModel{
		Title: "All notes", CountLabel: "48 notes", Mode: List,
		Width: 800, Cards: cards, Revision: 1,
		Scroll: &scroll, ScrollIndicator: &indicator,
	}
	tt := ui.NewTester(func() {
		Render(model, nil)
	}, w, h)

	// The page keeps 24 DIP on the right and insets the bar 8: the thumb is
	// between W-14 and W-8, clear of the list rows.
	strip := image.Rect(w-20, 120, w-6, 500)
	scrollcheck.Probe(t, tt, ui.Point{X: w / 2, Y: 320}, strip, func() bool {
		return scroll.Y > 0
	})
}
