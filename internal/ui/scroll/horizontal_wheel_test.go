package scroll

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// wheelAt is a wheel event over a strip scrolled to state.
func wheelAt(dx, dy float32, precise bool) ui.InputEvent {
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	return ui.InputEvent{Kind: ui.InputScroll, DX: dx, DY: dy, Precise: precise}
}

// TestHorizontalWheelTarget is the one rule a code fence and the tab strip
// share: an event that asks to go sideways, DY standing in for a mouse notch,
// clamped to the strip's range. Whether an end is taken or passed on is not
// here — the callers differ, so the target only says where it would land.
func TestHorizontalWheelTarget(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	tests := []struct {
		name  string
		ev    ui.InputEvent
		state *ui.ScrollState
		wantX float32
		want  bool
	}{
		{"no state", wheelAt(10, 0, false), nil, 0, false},
		{"lines fit", wheelAt(10, 0, false), &ui.ScrollState{MaxX: 0}, 0, false},
		{"not a wheel", ui.InputEvent{Kind: ui.InputKeyDown, DX: 10}, &ui.ScrollState{MaxX: 100}, 0, false},
		{"empty wheel", wheelAt(0, 0, false), &ui.ScrollState{MaxX: 100}, 0, false},
		// A trackpad's vertical gesture is the page's.
		{"precise vertical", wheelAt(0, 40, true), &ui.ScrollState{MaxX: 100}, 0, false},
		// A mouse notch carries only DY.
		{"dy for a notch", wheelAt(0, 30, false), &ui.ScrollState{X: 10, MaxX: 100}, 40, true},
		// A trackpad's sideways gesture keeps its own DX, DY or no DY.
		{"precise horizontal", wheelAt(25, 40, true), &ui.ScrollState{X: 10, MaxX: 100}, 35, true},
		{"plain horizontal", wheelAt(15, 0, false), &ui.ScrollState{X: 20, MaxX: 100}, 35, true},
		{"clamped at the end", wheelAt(50, 0, false), &ui.ScrollState{X: 90, MaxX: 100}, 100, true},
		{"clamped at the start", wheelAt(-30, 0, false), &ui.ScrollState{X: 10, MaxX: 100}, 0, true},
		{"backwards", wheelAt(-15, 0, false), &ui.ScrollState{X: 20, MaxX: 100}, 5, true},
		// At an end the target still names the place; the fence passes the
		// notch on, the strip keeps it.
		{"already at the end", wheelAt(20, 0, false), &ui.ScrollState{X: 100, MaxX: 100}, 100, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := float32(0)
			if tc.state != nil {
				before = tc.state.X
			}
			x, ok := HorizontalWheelTarget(tc.ev, tc.state)
			if ok != tc.want {
				t.Fatalf("ok = %v, want %v", ok, tc.want)
			}
			if x != tc.wantX {
				t.Fatalf("x = %v, want %v", x, tc.wantX)
			}
			if tc.state != nil && tc.state.X != before {
				t.Fatalf("state.X moved to %v, want it left at %v", tc.state.X, before)
			}
		})
	}
}
