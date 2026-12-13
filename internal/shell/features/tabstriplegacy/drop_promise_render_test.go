package tabstriplegacy

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestRenderDropPromiseFrames is a manual check: it renders the strip at 2x
// with the gap at a few places, writes the frames under /tmp/tab-order/, and
// logs the order each place promises. It is opt-in so a normal test run paints
// nothing on disk.
//
//	TAB_ORDER_SHOTS=1 go test ./internal/shell/features/tabs -run RenderDropPromise
func TestRenderDropPromiseFrames(t *testing.T) {
	if os.Getenv("TAB_ORDER_SHOTS") == "" {
		t.Skip("set TAB_ORDER_SHOTS=1 to write the frames")
	}
	dropGapProbe = "tab-drop-gap"
	t.Cleanup(func() { dropGapProbe = "" })
	const dir = "/tmp/tab-order"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	tabs := []Tab{
		{ID: "a", Title: "Alpha", Active: true},
		{ID: "b", Title: "Beta"},
		{ID: "c", Title: "Gamma"},
		{ID: "d", Title: "Delta"},
		{ID: "e", Title: "Epsilon"},
	}
	widths := measureStripWidths(t, tabs)
	rest := restPlaces(widths)

	drag := &DragState{}
	model := ViewModel{Mode: Card, Style: Floating, ShowHome: true, Drag: drag, Tabs: tabs}
	tester := ui.NewTesterWith(func() {
		ui.Column().Style(s.Padding(0)).Children(func() {
			Render(model, func(Action) {})
		})
	}, 800, 120, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()

	const dragged = 2 // Gamma
	origin, ok := stripOrigin(tester, tabs, widths)
	if !ok {
		t.Fatal("the strip has no resting pill to measure its content from")
	}
	gamma := rects(tester, "Gamma")["Gamma"]
	y := gamma.Y + gamma.H/2
	pressX := gamma.X + gamma.W/2

	// One target per place: the pill's own slot, after Delta, past the last
	// pill, and the far left.
	targets := []struct {
		name  string
		place int
		x     float32
	}{
		{"own-slot", 2, pressX},
		{"after-delta", 3, origin + rest[4] + 8},
		{"past-the-end", 4, origin + rest[4] + widths[4] + 12},
		{"far-left", 0, origin + 2},
	}
	for _, target := range targets {
		drag = &DragState{}
		model.Drag = drag
		tester.Frame()
		tester.Press(ui.Point{X: pressX, Y: y}, 0)
		if target.x >= pressX {
			tester.MoveTo(ui.Point{X: pressX + 8, Y: y})
		} else {
			tester.MoveTo(ui.Point{X: pressX - 8, Y: y})
		}
		tester.MoveTo(ui.Point{X: target.x, Y: y})
		tester.MoveTo(ui.Point{X: target.x + 1, Y: y})
		// Let the pills finish sliding: the frame must show the promise, not
		// the motion on its way there. The pointer does not move.
		tester.Advance(300 * time.Millisecond)
		tester.Frame()

		place, visible := gapPlace(t, tester, tabs, widths, dragged, origin)
		if !visible {
			t.Fatalf("%s: the gap is not visible at %.1f", target.name, target.x)
		}
		if place != target.place {
			t.Fatalf("%s: the gap shows place %d, want %d", target.name, place, target.place)
		}
		path := filepath.Join(dir, filename(place, target.name))
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, tester.Image()); err != nil {
			file.Close()
			t.Fatal(err)
		}
		file.Close()
		want := tabIDs(moveTabTo(tabs, tabs[dragged].ID, place))
		t.Logf("%s: gap at place %d -> order %v -> %s", target.name, place, want, path)

		tester.Release(ui.Point{X: target.x, Y: y})
		tester.Frame()
	}
}

func filename(place int, name string) string {
	return string(rune('0'+place)) + "-" + name + ".png"
}
