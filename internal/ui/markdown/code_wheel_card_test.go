package markdown_test

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
)

// TestFenceInAHoverCardLeavesTheWheelToTheCard: the hover card's viewport
// consumes the wheel for the note as a whole, so the fence inside it must not
// install a wheel handler of its own: the card scrolls and the fence's own
// offset stays where the reader left it.
func TestFenceInAHoverCardLeavesTheWheelToTheCard(t *testing.T) {
	// A fence long enough to scroll, then prose to give the card somewhere to
	// go: the pointer goes on the fence itself.
	fenceLine := strings.Repeat("M", 400)
	doc := markdownui.Parse("```\n" + fenceLine + "\n```\n\n" + strings.Repeat("Prose under the fence.\n\n", 40))

	metrics := markdownui.PreviewMetrics{ContentWidth: 220, Height: 200, Scale: 1}
	card := ui.NewScrollState()
	states := map[int]*ui.ScrollState{}
	var block ui.Element
	opts := markdownui.Options{
		BodyFontSize: 10, Padding: 10, ContentWidth: 220,
		Preview: &metrics, CodeNoWrap: true,
		BlockHandles: []*ui.Element{&block},
		CodeScroll: func(start int) *ui.ScrollState {
			state := states[start]
			if state == nil {
				state = ui.NewScrollState()
				states[start] = state
			}
			return state
		},
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(240)).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(card).Children(func() {
				markdownui.View(doc, opts)
			})
		})
	}, 320, 400)
	for range 4 {
		tester.Frame()
	}

	if len(states) != 1 {
		t.Fatalf("the card kept %d fence scroll states, want one per fence", len(states))
	}
	var fence *ui.ScrollState
	for _, state := range states {
		fence = state
	}
	// The fence must be able to run sideways and the card to run down, or the
	// test would pass on a still picture.
	if fence.MaxX() <= 0 {
		t.Fatalf("the fence's line did not run past the card: max=%v", fence.MaxX())
	}
	if card.MaxY() <= 0 {
		t.Fatalf("the card had nowhere to scroll: max=%v", card.MaxY())
	}
	r := block.Bounds()
	at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}

	tester.Wheel(at, 0, 60, false, 0)
	tester.Advance(time.Second)
	if fence.X() != 0 {
		t.Fatalf("the fence took the card's notch: at %v", fence.X())
	}
	if card.Y() <= 0 {
		t.Fatal("the notch over the fence did not scroll the card")
	}
}
