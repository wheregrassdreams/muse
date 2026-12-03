package nativeui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The transition is easier to judge in pixels than in assertions. Set
// HOME_REVEAL_CAPTURE to a directory to write the frames that matter: the
// click (the overview still whole), the flight at 45 ms (the sheet and the
// note's page flying with the overview receding), at 105 ms (the page almost
// arrived), and the landing (the plain note page):
//
//	HOME_REVEAL_CAPTURE=../../docs/images/home-card-transition \
//	  go test ./nativeui -run TestCaptureHomeCardTransition
func TestCaptureHomeCardTransition(t *testing.T) {
	out := os.Getenv("HOME_REVEAL_CAPTURE")
	if out == "" {
		t.Skip("set HOME_REVEAL_CAPTURE to a directory to write the flight's frames")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		a, tt, _ := homeCanvasFixture(t)
		if dark {
			tt.SetDark(true)
			tt.Frame()
		}
		tt.SetWindowActive(true)
		openOverview(t, tt)
		card := homeCardRect(t, tt, "Card Alpha")
		tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
		tt.Frame()
		writeRevealShot(t, out, "flight-0ms", dark, tt.Image())

		tt.Advance(45 * time.Millisecond)
		if !a.revealNow.Live {
			t.Fatal("no flight to capture at its midpoint")
		}
		writeRevealShot(t, out, "flight-45ms", dark, tt.Image())

		tt.Advance(60 * time.Millisecond)
		if !a.revealNow.Live || !a.revealNow.Bare {
			t.Fatal("no flight to capture as it reaches the page")
		}
		writeRevealShot(t, out, "flight-105ms", dark, tt.Image())

		tt.Advance(400 * time.Millisecond)
		writeRevealShot(t, out, "flight-landed", dark, tt.Image())
	}
}

func writeRevealShot(t *testing.T, dir, name string, dark bool, img *image.RGBA) {
	t.Helper()
	if dark {
		name += "-dark"
	}
	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}
