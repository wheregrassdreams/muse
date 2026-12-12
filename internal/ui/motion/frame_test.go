package motion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Frame is the workbench's only path to a continuous animation frame. In v1
// it is an adapter over ui.OnFrame: the tester builds the retained view once,
// and a moving view keeps the window asking for frames through the loop.

func TestFrameDoesNotAskWhileStill(t *testing.T) {
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		Frame(false)
	}, 100, 100)
	if builds != 1 {
		t.Fatalf("a retained view built %d times, want 1", builds)
	}
	if tt.FrameRequested() {
		t.Fatal("a still view asked for another frame")
	}
	tt.Advance(100 * time.Millisecond)
	if tt.FrameRequested() {
		t.Fatal("a still view asked for a frame after time passed")
	}
}

func TestFrameKeepsAskingWhileMoving(t *testing.T) {
	tt := ui.NewTester(func() {
		Frame(true)
	}, 100, 100)
	if !tt.FrameRequested() {
		t.Fatal("a moving view did not ask for a frame")
	}
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("a moving view stopped asking after one frame")
	}
	// The loop keeps the window asking as time passes; it does not rebuild
	// the retained view on its own.
	tt.Advance(50 * time.Millisecond)
	if !tt.FrameRequested() {
		t.Fatal("a moving view stopped asking after time passed")
	}
}

func TestFrameStopsAskingWhenTheMotionDoes(t *testing.T) {
	stop := func() {}
	tt := ui.NewTester(func() {
		Frame(true)
		ui.Button("Stop").OnClick(func() {
			Frame(false)
			stop()
		})
	}, 100, 100)
	if !tt.FrameRequested() {
		t.Fatal("a moving view did not ask for a frame")
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if tt.FrameRequested() {
		t.Fatal("a view that stopped moving asked for another frame")
	}
}

func TestFrameOutsideAWindowDoesNothing(t *testing.T) {
	// v1's ui.Current panics outside a window; Frame keeps its old nil-context
	// contract and is a no-op there.
	Frame(true)
	Frame(false)
}
