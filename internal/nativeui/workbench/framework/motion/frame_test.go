package motion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Frame is the workbench's only path to a continuous animation frame. These
// tests use the toolkit's headless tester, whose settle loop builds a frame
// again for as long as the view asks for one.

func TestFrameDoesNotAskWhileStill(t *testing.T) {
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		Frame(c, false)
	}, 100, 100)
	if builds != 1 {
		t.Fatalf("a still view built %d frames, want 1", builds)
	}
	if tt.FramePending() {
		t.Fatal("a still view asked for another frame")
	}
	tt.Advance(100 * time.Millisecond)
	if builds != 1 {
		t.Fatalf("a still view built %d frames after time passed, want 1", builds)
	}
}

func TestFrameAsksEveryFrameWhileMoving(t *testing.T) {
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		Frame(c, true)
	}, 100, 100)
	// The settle loop caps at 20 frames, so a view that asks every frame
	// reaches the cap rather than stopping after its first.
	if builds < 2 {
		t.Fatalf("a moving view built %d frames, want more than one", builds)
	}
	if !tt.FramePending() {
		t.Fatal("a moving view stopped asking for frames")
	}
	// While it keeps moving, every refresh carries one build: 50 ms at the
	// tester's 60 Hz refresh is three frames.
	before := builds
	tt.Advance(50 * time.Millisecond)
	if got := builds - before; got < 2 {
		t.Fatalf("a moving view built %d frames in 50 ms, want a frame per refresh", got)
	}
	if !tt.FramePending() {
		t.Fatal("a moving view stopped asking for frames after time passed")
	}
}

func TestFrameStopsAskingWhenTheMotionDoes(t *testing.T) {
	moving := true
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		Frame(c, moving)
	}, 100, 100)
	if !tt.FramePending() {
		t.Fatal("a moving view did not ask for a frame")
	}
	moving = false
	before := builds
	tt.Advance(100 * time.Millisecond)
	// The frame already asked for is still built; after it nothing asks.
	if got := builds - before; got != 1 {
		t.Fatalf("a view that stopped moving built %d more frames, want 1", got)
	}
	if tt.FramePending() {
		t.Fatal("a view that stopped moving asked for another frame")
	}
}

func TestFrameNilContext(t *testing.T) {
	Frame(nil, true)
	Frame(nil, false)
}
