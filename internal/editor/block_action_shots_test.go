package editor

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// TestBlockActionShots renders each block's action at two device pixels per
// DIP in both appearances: the table, the picture, the code fence, the Mermaid
// fence at rest and in source mode, and math. It is inert without TARN_SHOT_DIR.
func TestBlockActionShots(t *testing.T) {
	dir := os.Getenv("TARN_SHOT_DIR")
	if dir == "" {
		t.Skip("TARN_SHOT_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(t *testing.T, name string, img *image.RGBA) {
		t.Helper()
		out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		// A checker behind the page makes a transparent area a fact.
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
	render := func(t *testing.T, name, src string, hover func(h *harness)) {
		t.Helper()
		for _, dark := range []bool{false, true} {
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			h := newHarness(t, src)
			opts := h.e.Options()
			opts.OnDiagramPreview = func(string, diagrams.Result) {}
			h.e.SetOptions(opts)
			h.tt.SetScale(2)
			h.tt.SetDark(dark)
			h.caretAt(0)
			h.frame()
			h.frame()
			if hover != nil {
				hover(h)
				h.frame()
				h.frame()
			}
			save(t, name+"-"+appearance, h.tt.Image())
		}
	}

	render(t, "block-table", "Before the grid.\n\n| 甲 | 乙 | 丙 |\n| --- | --- | --- |\n| one | two | three |\n| four | five | six |\n\nAfter the grid.\n", func(h *harness) {
		var tbl *leaf
		for _, l := range h.e.leaves {
			if l.kind == kTable {
				tbl = l
			}
		}
		h.tt.Move(tbl.x+60, tbl.y+40-h.e.scroll.Y)
	})
	render(t, "block-code", "Before the fence.\n\n```go\nfunc add(a, b int) int {\n\treturn a + b\n}\n```\n\nAfter the fence.\n", nil)
	render(t, "block-mermaid-rest", "Before the diagram.\n\n```mermaid\ngraph LR\n  A[Start] --> B[Parse]\n  B --> C[Draw]\n```\n\nAfter the diagram.\n", nil)
	render(t, "block-mermaid-source", "Before the diagram.\n\n```mermaid\ngraph LR\n  A[Start] --> B[Parse]\n```\n\nAfter the diagram.\n", func(h *harness) {
		label := "mermaid · " + i18n.EditorSourceAction()
		if r, ok := h.tt.Find(label); ok {
			h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			h.frame()
			h.frame()
		}
	})
	render(t, "block-math", "Before the formula.\n\n$$\n\\frac{a}{b} + \\sum_{i=1}^{n} i^2\n$$\n\nAfter the formula.\n", func(h *harness) {
		l := mathLeaf(h)
		h.tt.Move(l.x+60, l.y+l.h/2-h.e.scroll.Y)
	})

	// The picture needs a decoded bitmap; a flat white photo is the worst
	// backdrop for the media plate, so it is the one the frame shows.
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		h, hit := pictureHarness(t, "![white](flat.png)", flatPicture(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}))
		h.tt.SetScale(2)
		h.tt.SetDark(dark)
		h.frame()
		hoverPicture(h, hit)
		h.frame()
		save(t, "block-image-"+appearance, h.tt.Image())
	}

}
