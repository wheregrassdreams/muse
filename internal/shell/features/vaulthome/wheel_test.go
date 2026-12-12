package vaulthome

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
)

// TestWheelOverCardScrolls checks that a wheel over a note card scrolls the
// overview: the card is a button and its preview holds links and images,
// either of which could take the wheel before the scroll does.
func TestWheelOverCardScrolls(t *testing.T) {
	cards := make([]Card, 0, 24)
	for i := 0; i < 24; i++ {
		src := "# Note\n\nA paragraph long enough to give the card a body.\n\n- one\n- two\n"
		cards = append(cards, Card{
			Path:  string(rune('a'+i)) + ".md",
			Title: "Note",
			Doc:   markdownui.Parse(src),
		})
	}
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var scroll ui.ScrollState
	var grid GridState
	model := ViewModel{
		Title: "Notes", Mode: Grid, Cards: cards,
		Scroll: &scroll, Grid: &grid,
	}
	tester := ui.NewTester(func() { Render(model, nil) }, 800, 700)
	tester.Frame()
	tester.Wheel(500, 400, 0, 120)
	for i := 0; i < 10; i++ {
		tester.Advance(40 * time.Millisecond)
		tester.Frame()
	}
	if scroll.Y <= 0 {
		t.Fatalf("wheel over a card did not scroll: y=%v max=%v", scroll.Y, scroll.MaxY)
	}
	// Up over the header, which floats above the cards: the wheel must reach
	// the scroll there too, or the page cannot be scrolled back up.
	scroll.Y = 300
	tester.Frame()
	for i := 0; i < 10; i++ {
		tester.Advance(40 * time.Millisecond)
		tester.Frame()
	}
	before := scroll.Y
	tester.Wheel(400, 30, 0, -120)
	for i := 0; i < 10; i++ {
		tester.Advance(40 * time.Millisecond)
		tester.Frame()
	}
	if scroll.Y >= before {
		t.Fatalf("wheel over the header did not scroll up: %v to %v", before, scroll.Y)
	}
}
