package shell

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// TestTabCloseShots renders the strip at 2x before a tab closes, on the frame
// right after it, and once the strip has settled, in both appearances: the six
// frames the close motion is judged by. It is inert without TARN_TAB_SHOT_DIR,
// which keeps it out of every ordinary test run.
//
// The frames are the strip and the top of the card under it, so the joined
// style's bridge shows: in the frame after the close the leaving pill must not
// be painted as a chosen tab (a second sheet of paper glued to the page), and
// after the strip settles only the model's pills may show.
//
// A Style Lab build renders whichever tab style the lab saved; a normal build
// renders the shipped solid pill. The strip is drawn where the app draws it —
// above the card, so a joined pill bridges to the page.
func TestTabCloseShots(t *testing.T) {
	dir := os.Getenv("TARN_TAB_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_TAB_SHOT_DIR is unset; the close frames are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		width  = 1200
		height = 360
		scale  = 2
	)
	// The strip band and the first rows of the card: the close is judged by the
	// pill and by what the page under it does.
	band := image.Rect(0, 0, width*scale, 70*scale)
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		a, _ := windowTestApp(t, map[string]string{
			"Alpha.md": "# Alpha\n\nalpha-only-body\n",
			"Beta.md":  "# Beta\n\nbeta-only-body\n",
			"Gamma.md": "# Gamma\n\ngamma-only-body\n",
		})
		// The strip above the card, as the app ships it: the joined style needs
		// the page's own top edge to bridge to.
		a.panelState.tabsInside, a.panelState.flat = false, false
		tt := ui.NewTesterWith(a.View, width, height, ui.TesterOptions{Dark: dark})
		tt.SetScale(scale)
		tt.Frame()
		tt.Frame()

		shot := func(moment string) *image.RGBA {
			t.Helper()
			img := tt.Image()
			if img == nil {
				t.Fatalf("%s: the tester drew no image", moment)
			}
			r := band.Intersect(img.Bounds())
			out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
			f, err := os.Create(filepath.Join(dir, "tabs-close-"+appearance+"-"+moment+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, out); err != nil {
				t.Fatal(err)
			}
			return out
		}
		// countPills names each pill by its close label, which the editor never
		// draws: the note body repeats the tab's title, not that label. The
		// closed tab is counted too, so a ghost left in the strip shows up as
		// one pill more than the model holds.
		opened := []string{"Alpha", "Beta", "Gamma"}
		countPills := func() int {
			n := 0
			for _, title := range opened {
				if _, ok := tt.Find(i18n.CommonClose() + " " + title); ok {
					n++
				}
			}
			return n
		}

		shot("0-before")
		if n := len(a.workspace.state.Tabs); n != 3 {
			t.Fatalf("%s: %d tabs before the close, want 3", appearance, n)
		}
		// Close the chosen tab, which is the one that can leave a filled pill
		// standing where it was.
		a.closeTab(a.workspace.state.Tabs[len(a.workspace.state.Tabs)-1].ID)
		tt.Frame()
		shot("1-right-after")
		// The model already lost the tab; the strip is still running the exit.
		if n := len(a.workspace.state.Tabs); n != 2 {
			t.Fatalf("%s: the model holds %d tabs after the close, want 2", appearance, n)
		}

		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		settled := shot("2-settled")
		if got := countPills(); got != len(a.workspace.state.Tabs) {
			t.Fatalf("%s: the strip paints %d pills for %d tabs", appearance, got, len(a.workspace.state.Tabs))
		}
		tt.Frame()
		again := tt.Image()
		r := band.Intersect(again.Bounds())
		second := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(second, second.Bounds(), again, r.Min, draw.Src)
		if !bytes.Equal(settled.Pix, second.Pix) {
			t.Fatalf("%s: a second frame changed the settled strip", appearance)
		}
	}
}
