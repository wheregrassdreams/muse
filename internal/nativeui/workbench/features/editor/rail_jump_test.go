package editor

import (
	"testing"
	"time"

	"github.com/wheregrassdreams/muse-editor/text/layout"
)

// TestAJumpSurvivesTheClicksOwnCaretPlacement: the page beneath a rail click
// may report the press in the same frame the jump starts; its caret offset is
// older than the jump and must not cancel it. The heading still lands centred.
func TestAJumpSurvivesTheClicksOwnCaretPlacement(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	leaf := h.e.railLeaves[4]
	h.e.NavigateToOffset(leaf.start, layout.PageJumpCenter)
	if !h.e.pageJump {
		t.Fatal("the jump did not start")
	}
	// The same pointer event's fall-through placement, in the same frame.
	h.e.setCaret(leaf.start+40, false)
	if !h.e.pageJump {
		t.Fatal("a caret placement from the jump's own event cancelled it")
	}
	for i := 0; i < 40; i++ {
		h.tt.Advance(20 * time.Millisecond)
		h.frame()
	}
	got := leaf.y - h.e.scroll.Y - h.e.viewH/2
	if got < -24 || got > 24 {
		t.Fatalf("the jump settled with the heading %.1f DIP from the centre, want it centred", got)
	}
}
