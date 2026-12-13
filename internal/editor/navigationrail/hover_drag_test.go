package navigationrail

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
)

// TestADragAcrossTheHeadingRailOpensNoSurface: the rail reads the pointer's
// own box, so it asks the drag first. A drag crossing a heading is not a rest:
// the panel stays shut, the tooth reports no hover, and the retired card's
// preview callback is never consulted. The hover comes back after release.
func TestADragAcrossTheHeadingRailOpensNoSurface(t *testing.T) {
	frame := Frame{
		Visible: true, Revision: 7, Active: 1,
		Items: []Item{{Offset: 10, Level: 1}, {Offset: 20, Level: 2}, {Offset: 30, Level: 3}},
	}
	bounds := ui.Rect{X: 20, Y: 30, W: 320, H: 240}
	handle := NewHandle()
	previews := 0
	panel := Panel{Titles: func() []string { return []string{"Roadmap", "Plan", "Detail"} }}
	theme := ui.LightTheme()
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
			// A tiny source in the corner: a drag in flight with no copy over
			// the rail's pixels.
			dnd.Carries(ui.Box().Style(s.Position(s.Absolute), s.Left(2), s.Top(2), s.Width(8), s.Height(8)),
				dnd.Item{Kind: dnd.Note, ID: "a.md", Label: "a"}, "test")
			handle.Draw(bounds, frame, panel, func(int) Preview {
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

	if _, ok := tt.Find("Roadmap"); ok {
		t.Fatal("the panel shows with no pointer on the rail")
	}

	// A rest opens the panel; leaving closes it again.
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if got := handle.Snapshot().Hover; got != 1 {
		t.Fatalf("hovered heading = %d, want 1", got)
	}
	tt.Advance(PanelDwell + 40*time.Millisecond)
	tt.Frame()
	if !handle.Snapshot().PanelOn {
		t.Fatal("the panel did not open on a rest")
	}
	tt.MoveTo(ui.Point{X: 50, Y: 300})
	tt.Frame()
	tt.Frame()
	tt.Advance(PanelGrace + 60*time.Millisecond)
	tt.Frame()
	if handle.Snapshot().PanelOn {
		t.Fatal("the panel stayed open after the pointer left")
	}
	before := previews

	// A value dragged onto the strip is a move, not a rest.
	tt.Press(ui.Point{X: 6, Y: 6}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tt.MoveTo(ui.Point{X: 6 + (x-6)*f, Y: 6 + (y-6)*f})
	}
	tt.Frame()
	tt.Advance(PanelDwell + 80*time.Millisecond)
	tt.Frame()
	if got := handle.Snapshot().Hover; got != -1 {
		t.Fatalf("a heading hovered under a drag: %d", got)
	}
	if handle.Snapshot().PanelOn {
		t.Fatal("the panel opened while a drag crossed the rail")
	}
	if previews != before {
		t.Fatalf("a drag asked for %d previews", previews-before)
	}

	tt.Release(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if got := handle.Snapshot().Hover; got != 1 {
		t.Fatalf("hovered heading after the drag = %d, want 1", got)
	}
	if previews != before {
		t.Fatalf("the retired card's preview was asked for %d times", previews-before)
	}
}
