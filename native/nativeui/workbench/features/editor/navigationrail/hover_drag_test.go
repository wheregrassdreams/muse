package navigationrail

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"muse/locales"
	"muse/nativeui/workbench/framework/dnd"
)

// TestADragAcrossTheHeadingRailOpensNoCard: the rail reads the pointer's own
// box, so it asks the drag first. A drag crossing a heading leaves the card
// shut and asks for no preview; the hover comes back after the hand lets go.
func TestADragAcrossTheHeadingRailOpensNoCard(t *testing.T) {
	frame := Frame{
		Visible: true, Revision: 7, Active: 1,
		Items: []Item{{Offset: 10, Level: 1}, {Offset: 20, Level: 2}, {Offset: 30, Level: 3}},
	}
	bounds := ui.Rect{X: 20, Y: 30, W: 320, H: 240}
	handle := NewHandle()
	previews := 0
	theme := ui.LightTheme()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Themed(c, theme).Fill().Background(theme.Background).Children(func() {
			// A tiny source in the corner: a drag in flight with no copy over
			// the card's pixels.
			dnd.Carries(ui.Box(c).Absolute().Left(2).Top(2).Width(8).Height(8),
				dnd.Item{Kind: dnd.Note, ID: "a.md", Label: "a"}, "test")
			handle.Draw(c, bounds, frame, Panel{}, func(int) Preview {
				previews++
				return Preview{Title: "Roadmap", Level: 2}
			}, nil)
		})
	}, 400, 320)
	tt.SetScale(1)
	tt.Frame()

	var pitch float32
	ys := Positions(nil, len(frame.Items), bounds.H-2*Inset, &pitch)
	x, y := bounds.X+bounds.W-Inset-Width/2, bounds.Y+Inset+ys[1]
	label := locales.EditorHeadingLevelLabel(2, "Roadmap")

	if _, ok := tt.Find(label); ok {
		t.Fatal("the card shows with no pointer on the rail")
	}

	tt.Move(x, y)
	tt.Frame()
	if got := handle.Snapshot().Hover; got != 1 {
		t.Fatalf("hovered heading = %d, want 1", got)
	}
	if _, ok := tt.Find(label); !ok {
		t.Fatalf("the card is missing on hover; texts=%v", tt.Texts())
	}

	tt.Move(50, 300)
	tt.Frame()
	if _, ok := tt.Find(label); ok {
		t.Fatal("the card stayed after the pointer left the rail")
	}
	before := previews

	// A value dragged onto the strip is a move, not a hover.
	tt.Press(6, 6)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.Move(6+(x-6)*f, 6+(y-6)*f)
	}
	tt.Frame()
	if got := handle.Snapshot().Hover; got != -1 {
		t.Fatalf("a heading hovered under a drag: %d", got)
	}
	if _, ok := tt.Find(label); ok {
		t.Fatalf("the card showed while a drag crossed the rail; texts=%v", tt.Texts())
	}
	if previews != before {
		t.Fatalf("a drag asked for %d previews", previews-before)
	}

	tt.Release(x, y)
	tt.Frame()
	tt.Move(x, y)
	tt.Frame()
	if got := handle.Snapshot().Hover; got != 1 {
		t.Fatalf("hovered heading after the drag = %d, want 1", got)
	}
	if _, ok := tt.Find(label); !ok {
		t.Fatalf("the card did not come back after the drag; texts=%v", tt.Texts())
	}
}
