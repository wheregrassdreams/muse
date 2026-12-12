package markdown_test

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/peek"
)

// TestFenceInAHoverCardLeavesTheWheelToTheCard: the hover card's viewport
// consumes the wheel for the note as a whole, and the engine offers the notch
// to a handler nearer the pointer before it gets there. The fence is nearer,
// so it must not install one: the card scrolls and the fence's own offset
// stays where the reader left it.
func TestFenceInAHoverCardLeavesTheWheelToTheCard(t *testing.T) {
	// A fence long enough to scroll, then prose to give the card somewhere to
	// go: the pointer goes on the fence itself.
	fenceLine := strings.Repeat("M", 400)
	doc := markdownui.Parse("```\n" + fenceLine + "\n```\n\n" + strings.Repeat("Prose under the fence.\n\n", 40))

	var geom peek.Geometry
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	card := &ui.ScrollState{}
	model := peek.ViewModel{
		Body: doc, Width: 240, Height: 200, MaxHeight: 200,
		Density: peek.CardDensity, Images: peek.CardImages,
		Surface: peek.GridSurface, Geometry: &geom, CodeNoWrap: true,
		Scroll: peek.Scroll{Enabled: true, State: card},
	}
	var atX, atY float32
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(240)).Children(func() { peek.Render(model) })
		if r := geom.Blocks[0].Bounds(); r.W > 0 {
			atX, atY = r.X+r.W/2, r.Y+r.H/2
		}
	}, 320, 400)
	for range 4 {
		tester.Frame()
	}

	if len(geom.CodeScrolls) != 1 {
		t.Fatalf("the card kept %d fence scroll states, want one per fence", len(geom.CodeScrolls))
	}
	var fence *ui.ScrollState
	for _, state := range geom.CodeScrolls {
		fence = state
	}
	// The fence must be able to run sideways and the card to run down, or the
	// test would pass on a still picture.
	if fence.MaxX <= 0 {
		t.Fatalf("the fence's line did not run past the card: max=%v", fence.MaxX)
	}
	if card.MaxY <= 0 {
		t.Fatalf("the card had nowhere to scroll: max=%v", card.MaxY)
	}

	tester.Wheel(atX, atY, 0, 60)
	if fence.X != 0 {
		t.Fatalf("the fence took the card's notch: at %v", fence.X)
	}
	if card.Y <= 0 {
		t.Fatal("the notch over the fence did not scroll the card")
	}
}
