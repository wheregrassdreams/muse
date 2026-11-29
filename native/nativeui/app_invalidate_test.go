package nativeui

import (
	"testing"

	"github.com/egoist/mygo"
)

// TestStateChangeSchedulesOneFrame pins invalidation: a state change outside
// a frame asks the live window for one frame, and nothing does before the
// shell has made a window. A dead window reference made every invalidate a
// no-op, so a finished load, a watcher refresh or a theme change only showed
// on the next input frame.
func TestStateChangeSchedulesOneFrame(t *testing.T) {
	a := New()
	var asked []*mygo.Window
	old := windowInvalidate
	windowInvalidate = func(w *mygo.Window) { asked = append(asked, w) }
	t.Cleanup(func() { windowInvalidate = old })

	a.invalidate()
	if len(asked) != 0 {
		t.Fatalf("invalidate asked for %d frames before a window existed", len(asked))
	}
	w := &mygo.Window{}
	a.attachWindow(w)
	a.invalidate()
	if len(asked) != 1 || asked[0] != w {
		t.Fatalf("a state change asked for %d frames (%v), want exactly one on the window", len(asked), asked)
	}
	a.invalidate()
	if len(asked) != 2 {
		t.Fatalf("a second state change asked for %d frames in total, want 2", len(asked))
	}
}
