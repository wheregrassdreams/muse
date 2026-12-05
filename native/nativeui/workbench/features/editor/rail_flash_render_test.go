package editor

// TestTheRailJumpFlashRenders writes the landing wash at 2× in both
// appearances: on arrival, at the end of the hold, half faded, and gone. It is
// inert without MUSE_RAILPANEL_RENDER_DIR.

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTheRailJumpFlashRenders(t *testing.T) {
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
		h := newHarness(t, compactRailDoc(10))
		if dark {
			h.tt.SetDark(true)
		}
		h.tt.SetScale(2)
		h.frame()
		leaf := h.e.railLeaves[3]
		h.e.railFlash = railFlash{offset: leaf.start, at: h.tt.Now()}
		h.frame()
		writeFlashShot(t, dir, name+"-flash-arrival", h.tt.Image())
		h.tt.Advance(railFlashHold)
		h.frame()
		writeFlashShot(t, dir, name+"-flash-hold", h.tt.Image())
		h.tt.Advance(railFlashFade / 2)
		h.frame()
		writeFlashShot(t, dir, name+"-flash-half", h.tt.Image())
		h.tt.Advance(railFlashFade)
		h.frame()
		writeFlashShot(t, dir, name+"-flash-gone", h.tt.Image())
		_ = ui.Rect{}
	}
}

func writeFlashShot(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: no image", name)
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

var _ = time.Millisecond
