package linkpreview

import (
	"testing"
	"time"

	overlayui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overlay"
)

// TestASweptLinkNeverShowsItsPreview: a pointer that crosses a link faster than
// the dwell must not flash the preview. The leave grace exists for a preview
// that was already shown, not for one that never made it past the dwell.
func TestASweptLinkNeverShowsItsPreview(t *testing.T) {
	start := time.Unix(1000, 0)
	const grace = 220 * time.Millisecond
	h := handle{state: &state{}}
	h.state.Hover("Notes/Target", overlayui.Anchor{Note: "Source.md", From: 10, To: 20}, start, grace)
	h.state.Hover("", overlayui.Anchor{}, start.Add(5*time.Millisecond), grace)

	for _, d := range []time.Duration{0, 10 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond} {
		active, drawn, _ := h.Tick(start.Add(d))
		if drawn {
			t.Fatalf("a swept link drew its preview %s after the sweep", d)
		}
		if active {
			t.Fatalf("a swept link stayed active %s after the sweep", d)
		}
	}
	if active, drawn, _ := h.Tick(start.Add(time.Second)); active || drawn {
		t.Fatalf("a swept link came back after the grace: active=%v drawn=%v", active, drawn)
	}
}

// TestADweltPreviewKeepsItsGrace: once the preview was shown, the pointer has
// the grace to cross from the link to the card.
func TestADweltPreviewKeepsItsGrace(t *testing.T) {
	start := time.Unix(2000, 0)
	const grace = 220 * time.Millisecond
	h := handle{state: &state{}}
	h.state.Hover("Notes/Target", overlayui.Anchor{Note: "Source.md", From: 10, To: 20}, start, grace)

	if _, drawn, _ := h.Tick(start.Add(DwellDelay + 10*time.Millisecond)); !drawn {
		t.Fatal("a dwelt link did not draw its preview")
	}
	h.state.Hover("", overlayui.Anchor{}, start.Add(DwellDelay+20*time.Millisecond), grace)
	if _, drawn, _ := h.Tick(start.Add(DwellDelay + 100*time.Millisecond)); !drawn {
		t.Fatal("a shown preview vanished before its grace ended")
	}
	if _, drawn, _ := h.Tick(start.Add(DwellDelay + grace + 50*time.Millisecond)); drawn {
		t.Fatal("a shown preview outlived its grace")
	}
}
