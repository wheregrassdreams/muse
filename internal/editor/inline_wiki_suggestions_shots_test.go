package editor

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWikiAcceptShots renders the accepted caret at two device pixels per DIP
// in the dark appearance, once for an accept mid-document and once for an
// accept in the first body line. The page around them is the note page's: a
// metadata row above the body and the tab strip's inset, because the reported
// defect was read as "the caret is above the metadata line" — the two scenes
// make "top of page" and "on the link's line" distinguishable by eye. It is
// inert without TARN_SHOT_DIR.
func TestWikiAcceptShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, img *image.RGBA) {
		t.Helper()
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		for y := 0; y < out.Bounds().Dy(); y++ {
			for x := 0; x < out.Bounds().Dx(); x++ {
				c := color.RGBA{0x4a, 0x4a, 0x4a, 0xff}
				if ((x/16)+(y/16))%2 == 0 {
					c = color.RGBA{0x3e, 0x3e, 0x3e, 0xff}
				}
				out.SetRGBA(x, y, c)
			}
		}
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}
	render := func(name, needle, query string) {
		h := newHarness(t, wikiCaretNote)
		opts := h.e.Options()
		opts.HideFrontmatter = true
		opts.TopInset, opts.HeaderHeight = 16, 30
		opts.Header = func(c *ui.Context) {
			ui.Text(c, "Note · 1 backlink").FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.42))
		}
		h.e.SetOptions(opts)
		h.e.opts.WikiLinkSuggestions = func(string) []string { return []string{"Journal/2026-11-12", "Projects/Atlas"} }
		h.frame()
		h.tt.SetScale(2)
		h.tt.SetDark(true)
		openWikiToken(h, needle, query)
		h.key(0, ui.KeyEnter)
		h.frame()
		h.frame()
		save(name, h.tt.Image())
	}
	render("wiki-accept-mid-document", "Second paragraph here.", "Jour")
	render("wiki-accept-first-body-line", "# Home", "Jour")
}
