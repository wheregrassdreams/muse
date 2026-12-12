package wheelscope

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// surface is a 200×300 box at (100, 100) whose body is the 180×200 at
// (104, 104).
func surface() (ui.Rect, ui.Rect) {
	return ui.Rect{X: 100, Y: 100, W: 200, H: 300}, ui.Rect{X: 104, Y: 104, W: 180, H: 200}
}

func wheel(dy float32) ui.ScrollEvent {
	return ui.ScrollEvent{X: 90, Y: 100, DY: dy}
}

// scrollState is a state bound to a container 100 high with 200 of content,
// so that ScrollTo lands once the next frame applies it.
func scrollState(t *testing.T) (*ui.ScrollState, *ui.Tester) {
	t.Helper()
	s := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(s).Style(style.Width(100), style.Height(100)).Children(func() {
			ui.Box().Style(style.Height(200), style.NoShrink(true))
		})
	}, 200, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	if s.MaxY() != 100 {
		t.Fatalf("MaxY = %v, want 100", s.MaxY())
	}
	return s, tt
}

// TestTakeKeepsTheWheelInTheSurface: over the body and in the surface's
// padding alike, the wheel moves the surface's offset and is taken; at either
// end it is taken and nothing moves. The page under it never sees it.
func TestTakeKeepsTheWheelInTheSurface(t *testing.T) {
	over, inner := surface()
	for _, tc := range []struct {
		name string
		ev   ui.ScrollEvent
		took bool
		want float32
	}{
		{"body down", wheel(40), true, 40},
		{"body up", ui.ScrollEvent{X: 90, Y: 10, DY: -40}, true, 0},
		{"past the end", wheel(400), true, 100},
		{"past the start", ui.ScrollEvent{X: 90, Y: 10, DY: -400}, true, 0},
		// The surface's own padding, outside the body's box.
		{"padding", ui.ScrollEvent{X: 2, Y: 2, DY: 40}, true, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, tt := scrollState(t)
			if took := Take(tc.ev, over, inner, state); took != tc.took {
				t.Fatalf("Take took %v, want %v", took, tc.took)
			}
			tt.Frame()
			if state.Y() != tc.want {
				t.Fatalf("offset %v, want %v", state.Y(), tc.want)
			}
		})
	}
}

// TestTakeWithoutAnOffset: a surface that keeps no offset lets its body's
// container take the wheel, and swallows what is not the body.
func TestTakeWithoutAnOffset(t *testing.T) {
	over, inner := surface()
	if Take(wheel(40), over, inner, nil) {
		t.Fatal("Take took a wheel over the body with no offset to move")
	}
	if !Take(ui.ScrollEvent{X: 2, Y: 2, DY: 40}, over, inner, nil) {
		t.Fatal("Take left a wheel on the padding to what lies under it")
	}
}

// TestTakeLeavesOtherInput: a horizontal pan and a sideways wheel over the
// body are not the surface's, so a code fence's own scroll still works.
func TestTakeLeavesOtherInput(t *testing.T) {
	over, inner := surface()
	state, tt := scrollState(t)
	for _, ev := range []ui.ScrollEvent{
		{X: 90, Y: 100, DX: 30},
		{X: 90, Y: 100, DY: 30, Mods: ui.Shift},
	} {
		if Take(ev, over, inner, state) {
			t.Fatalf("Take took %+v", ev)
		}
	}
	tt.Frame()
	if state.Y() != 0 {
		t.Fatalf("the offset moved to %v", state.Y())
	}
	// Sideways away from the body: the surface keeps it from the page.
	if !Take(ui.ScrollEvent{X: 2, Y: 2, DY: 30, Mods: ui.Shift}, over, inner, state) {
		t.Fatal("Take left a sideways wheel on the padding to the page")
	}
}
