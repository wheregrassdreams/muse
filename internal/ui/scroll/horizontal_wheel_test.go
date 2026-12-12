package scroll

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stripState is a 100-wide strip scrolled to startX, its content 300 wide:
// MaxX is 200.
func stripState(t *testing.T, startX float32) *ui.ScrollState {
	t.Helper()
	s := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.Box().TrackScroll(s).
			Style(style.Width(100), style.Height(100), style.Overflow(style.ScrollX)).Children(func() {
			ui.Box().Style(style.Width(300), style.Height(100), style.NoShrink(true))
		})
	}, 200, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	if startX != 0 {
		s.ScrollTo(startX, 0)
		tt.Frame()
	}
	if s.MaxX() != 200 {
		t.Fatalf("MaxX = %v, want 200", s.MaxX())
	}
	return s
}

// TestHorizontalWheelTarget is the one rule a code fence and the tab strip
// share: an event that asks to go sideways, DY standing in for a mouse notch,
// clamped to the strip's range. Whether an end is taken or passed on is not
// here — the callers differ, so the target only says where it would land.
func TestHorizontalWheelTarget(t *testing.T) {
	tests := []struct {
		name  string
		ev    ui.ScrollEvent
		state *ui.ScrollState
		wantX float32
		want  bool
	}{
		{"no state", ui.ScrollEvent{DX: 10}, nil, 0, false},
		{"lines fit", ui.ScrollEvent{DX: 10}, ui.NewScrollState(), 0, false},
		{"empty wheel", ui.ScrollEvent{}, ui.NewScrollState(), 0, false},
		// A trackpad's vertical gesture is the page's.
		{"precise vertical", ui.ScrollEvent{DY: 40, Precise: true}, nil, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "precise vertical" {
				tc.state = stripState(t, 0)
			}
			before := float32(0)
			if tc.state != nil {
				before = tc.state.X()
			}
			x, ok := HorizontalWheelTarget(tc.ev, tc.state)
			if ok != tc.want {
				t.Fatalf("ok = %v, want %v", ok, tc.want)
			}
			if x != tc.wantX {
				t.Fatalf("x = %v, want %v", x, tc.wantX)
			}
			if tc.state != nil && tc.state.X() != before {
				t.Fatalf("state.X moved to %v, want it left at %v", tc.state.X(), before)
			}
		})
	}

	// The moves that do land, from a known offset.
	moves := []struct {
		name      string
		startX    float32
		ev        ui.ScrollEvent
		wantX     float32
		wantMoved bool
	}{
		// A mouse notch carries only DY.
		{"dy for a notch", 10, ui.ScrollEvent{DY: 30}, 40, true},
		// A trackpad's sideways gesture keeps its own DX, DY or no DY.
		{"precise horizontal", 10, ui.ScrollEvent{DX: 25, DY: 40, Precise: true}, 35, true},
		{"plain horizontal", 20, ui.ScrollEvent{DX: 15}, 35, true},
		{"clamped at the end", 190, ui.ScrollEvent{DX: 50}, 200, true},
		{"clamped at the start", 10, ui.ScrollEvent{DX: -30}, 0, true},
		{"backwards", 20, ui.ScrollEvent{DX: -15}, 5, true},
		// At an end the target still names the place; the fence passes the
		// notch on, the strip keeps it.
		{"already at the end", 200, ui.ScrollEvent{DX: 20}, 200, true},
	}
	for _, tc := range moves {
		t.Run(tc.name, func(t *testing.T) {
			state := stripState(t, tc.startX)
			x, ok := HorizontalWheelTarget(tc.ev, state)
			if ok != tc.wantMoved {
				t.Fatalf("ok = %v, want %v", ok, tc.wantMoved)
			}
			if x != tc.wantX {
				t.Fatalf("x = %v, want %v", x, tc.wantX)
			}
			if state.X() != tc.startX {
				t.Fatalf("state.X moved to %v, want it left at %v", state.X(), tc.startX)
			}
		})
	}
}
