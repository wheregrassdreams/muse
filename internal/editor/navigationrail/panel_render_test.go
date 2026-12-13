package navigationrail

// TestThePanelRenders writes the surface at 2× in both appearances: the rail
// at rest, the first frame of the open (the seed box, not nothing), the full
// list with the wash on the active row, a hovered row beside it, the wash
// travelling down two rows and back up one, a scrolled list, and the action
// row offering and saying it is there. It is inert without
// TARN_RAILPANEL_RENDER_DIR.

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	panelShotW = 620
	panelShotH = 460
)

func TestThePanelRenders(t *testing.T) {
	dir := os.Getenv("TARN_RAILPANEL_RENDER_DIR")
	if dir == "" {
		t.Skip("TARN_RAILPANEL_RENDER_DIR is unset; visual shots are opt-in")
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

	// At rest: the comb, no panel.
	h.hoverOff()
	h.tt.MoveTo(ui.Point{X: 4, Y: 4})
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-rest", h.tt.Image())

	// The dwell: a rest that has not opened anything yet.
	h.hoverTooth(10)
	h.tt.Advance(100 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-dwell", h.tt.Image())

	// The first frame the surface exists: the seed box, already visible. Step
	// to it so no frame of growth has run yet.
	for i := 0; i < 20 && !h.snap().PanelOn; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.tt.Frame()
	}
	if s := h.snap(); !s.PanelOn || s.PanelOpen > 0.10 {
		t.Fatalf("%s: the opening frame is on=%v ease=%.2f, want the seed", name, s.PanelOn, s.PanelOpen)
	}
	writeRailShot(t, dir, name+"-panel-first", h.tt.Image())
	t.Logf("%s: first frame box %.0f×%.0f at ink %.2f", name, h.snap().PanelBox.W, h.snap().PanelBox.H, h.snap().PanelVeil)

	// Mid-open: the surface travelling out of the trail.
	for i := 0; i < 40; i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.tt.Frame()
		if s := h.snap(); s.PanelOn && s.PanelOpen > 0.3 && s.PanelOpen < 0.8 {
			writeRailShot(t, dir, name+"-panel-opening", h.tt.Image())
			break
		}
	}
	h.tt.Advance(600 * time.Millisecond)
	h.tt.Frame()
	open := h.snap()
	if open.PanelOpen < 0.99 || open.PanelVeil < 1 {
		t.Fatalf("%s: the settled panel is %.2f open at ink %.2f", name, open.PanelOpen, open.PanelVeil)
	}
	if got, want := open.PanelRect.X+open.PanelRect.W, h.strip.X+h.strip.W; got != want {
		t.Fatalf("%s: panel right edge %v, want the rail column's %v", name, got, want)
	}
	for i := range h.ys {
		y := h.strip.Y + h.ys[i]
		if y < open.PanelRect.Y || y > open.PanelRect.Y+open.PanelRect.H {
			continue
		}
		if ink := pixelAt(h.tt.Image(), int((h.strip.X+h.strip.W-4)*renderScale), int(y*renderScale)); lumaDelta(ink, paper) > 8 {
			t.Fatalf("%s: tooth %d shows through the open panel at %v", name, i+1, ink)
		}
	}
	writeRailShot(t, dir, name+"-panel-open", h.tt.Image())

	// The pointer's wash beside the selection: rest on row 14, two rows below
	// the active one.
	h.tt.MoveTo(ui.Point{X: open.PanelRect.X + 80, Y: h.rowY(14)})
	h.tt.Frame()
	h.tt.Frame()
	if s := h.snap(); s.PanelHoverRow != 14 {
		t.Fatalf("%s: the pointer's row = %d, want 14", name, s.PanelHoverRow)
	}
	writeRailShot(t, dir, name+"-panel-hover", h.tt.Image())

	// The wash travelling: down two rows, then up one. The pointer is parked in
	// the panel's inset so no row is hovered under the strip.
	h.tt.MoveTo(ui.Point{X: open.PanelRect.X + 3, Y: open.PanelRect.Y + 3})
	h.tt.Frame()
	h.frame.Active = 12
	for i := 0; i < 5; i++ {
		h.tt.Advance(30 * time.Millisecond)
		h.tt.Frame()
		writeRailShot(t, dir, name+"-panel-wash-down-"+string(rune('1'+i)), h.tt.Image())
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-wash-down-settled", h.tt.Image())
	h.frame.Active = 11
	for i := 0; i < 5; i++ {
		h.tt.Advance(30 * time.Millisecond)
		h.tt.Frame()
		writeRailShot(t, dir, name+"-panel-wash-up-"+string(rune('1'+i)), h.tt.Image())
	}
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-wash-up-settled", h.tt.Image())
	settled := h.snap()
	if got, want := settled.Wash, h.washTarget(11); got != want {
		t.Fatalf("%s: the wash settled at %+v, want %+v", name, got, want)
	}

	// A scrolled list: wheel down past the rows the panel opened on.
	h.tt.MoveTo(ui.Point{X: open.PanelRect.X + 80, Y: open.PanelRect.Y + open.PanelRect.H/2})
	h.tt.Frame()
	h.tt.Scroll(ui.Point{X: open.PanelRect.X + 80, Y: open.PanelRect.Y + open.PanelRect.H/2}, 0, 240)
	h.tt.Advance(32 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-scrolled", h.tt.Image())

	// The action row under the pointer, then the same row while the outline is
	// already in the sidebar.
	actionY := open.PanelRect.Y + open.PanelRect.H - PanelPad - PanelRowHeight/2
	h.tt.MoveTo(ui.Point{X: open.PanelRect.X + 80, Y: actionY})
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-action", h.tt.Image())
	h.sidebarOpen = true
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-action-shown", h.tt.Image())

	// Closing: the ink dims while the box goes back into the rail.
	h.sidebarOpen = false
	h.tt.MoveTo(ui.Point{X: 4, Y: 4})
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Advance(PanelGrace + 40*time.Millisecond)
	h.tt.Frame()
	if s := h.snap(); s.PanelOn {
		t.Fatalf("%s: the panel did not begin to close", name)
	}
	writeRailShot(t, dir, name+"-panel-closing-1", h.tt.Image())
	h.tt.Advance(70 * time.Millisecond)
	h.tt.Frame()
	writeRailShot(t, dir, name+"-panel-closing-2", h.tt.Image())
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame()
	if s := h.snap(); s.PanelVeil != 0 || s.PanelBox != (ui.Rect{}) {
		t.Fatalf("%s: the closed surface left ink %.2f or a box %+v", name, s.PanelVeil, s.PanelBox)
	}
}

// hoverOff parks the pointer away from the rail.
func (h *panelHarness) hoverOff() {
	h.tt.MoveTo(ui.Point{X: 4, Y: 4})
	h.tt.Frame()
}

func writeRailShot(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: the tester drew no image", name)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
