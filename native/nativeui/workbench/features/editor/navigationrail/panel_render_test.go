package navigationrail

// TestThePanelRenders writes the surface's states at 2× in both appearances:
// the rail at rest, the card while the dwell runs, mid-open, open with the
// active row in the middle, a scrolled list, and the action row under the
// pointer. It is inert without MUSE_RAILPANEL_RENDER_DIR.

import (
	"os"
	"testing"
	"time"

	appearance "muse/theme"
)

const (
	panelShotW = 620
	panelShotH = 460
)

func TestThePanelRenders(t *testing.T) {
	dir := os.Getenv("MUSE_RAILPANEL_RENDER_DIR")
	if dir == "" {
		t.Skip("MUSE_RAILPANEL_RENDER_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		renderPanelAppearance(t, dir, name, dark)
	}
}

func renderPanelAppearance(t *testing.T, dir, name string, dark bool) {
	t.Helper()
	h := newPanelHarnessThemed(t, 20, 10, panelShotW, panelShotH, dark, renderScale)
	paper := appearance.Paper(dark)

	// At rest: the comb, no card, no panel.
	h.hoverOff()
	h.tt.Move(4, 4)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-rest", h.tt.Image())

	// The dwell: the card reads the tooth while the list waits.
	h.hoverTooth(10)
	h.tt.Advance(100 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-dwell", h.tt.Image())

	// Mid-open: the surface is travelling out of the trail. The house spring is
	// fast at first, so the shot is taken on the first frame that is visibly
	// between the rail and the full panel.
	opening := false
	for i := 0; i < 40 && !opening; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.tt.Frame()
		if s := h.snap(); s.PanelOn && s.PanelOpen > 0.3 && s.PanelOpen < 0.8 {
			writeRailShot(t, dir, name+"-panel-opening", h.tt.Image())
			t.Logf("%s: mid-open at %.2f of the way", name, s.PanelOpen)
			opening = true
		}
	}
	if !opening {
		t.Fatalf("%s: no frame caught the surface between closed and open", name)
	}

	// Open, with the active row in the list's middle.
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	open := h.snap()
	if open.PanelOpen < 0.99 {
		t.Fatalf("%s: the panel is %.2f open", name, open.PanelOpen)
	}
	if got, want := open.PanelRect.X+open.PanelRect.W, h.strip.X+h.strip.W; got != want {
		t.Fatalf("%s: panel right edge %v, want the rail column's %v", name, got, want)
	}
	// The surface covers the teeth while it is open.
	for i := range h.ys {
		y := h.strip.Y + h.ys[i]
		if y < open.PanelRect.Y || y > open.PanelRect.Y+open.PanelRect.H {
			continue
		}
		if ink := pixelAt(h.tt.Image(), sampleX(h.strip), int(y*renderScale)); differs(ink, paper) {
			t.Fatalf("%s: tooth %d shows through the open panel at %v", name, i+1, ink)
		}
	}
	writeRailShot(t, dir, name+"-panel-open", h.tt.Image())

	// A scrolled list: wheel down over the panel's body, past the rows the
	// panel opened on.
	h.tt.Move(open.PanelRect.X+80, open.PanelRect.Y+open.PanelRect.H/2)
	h.tt.Frame()
	h.tt.Wheel(open.PanelRect.X+80, open.PanelRect.Y+open.PanelRect.H/2, 0, 240)
	h.tt.Advance(32 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-scrolled", h.tt.Image())

	// The action row under the pointer.
	actionY := open.PanelRect.Y + open.PanelRect.H - PanelRowHeight/2
	h.tt.Move(open.PanelRect.X+80, actionY)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-action", h.tt.Image())

	// The same row while the outline is already in the sidebar: it says so and
	// stops offering.
	h.sidebarOpen = true
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-action-shown", h.tt.Image())
}

// hoverOff parks the pointer away from the rail.
func (h *panelHarness) hoverOff() {
	h.tt.Move(4, 4)
	h.tt.Frame()
}
