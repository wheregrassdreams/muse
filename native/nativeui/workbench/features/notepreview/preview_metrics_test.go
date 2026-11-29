package notepreview

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/platform/filesystem/imagefiles"
)

// fixtureDocs are the shapes the preview has to keep inside its paper: a
// table wider than a card, a tall image, a display formula, a Mermaid
// diagram and a note that mixes them.
func fixtureDocs(t *testing.T) map[string]*markdownui.Doc {
	t.Helper()
	return map[string]*markdownui.Doc{
		"wide": markdownui.Parse(`# Wide table

| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
| Image fit | markdown | Display box | Renderer | On load | Keeps aspect ratio |
`),
		"math":    markdownui.Parse("# Formula\n\n$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n"),
		"mermaid": markdownui.Parse("# Diagram\n\n```mermaid\nflowchart TD\n  A[Start] --> B{Is it wide?}\n  B -->|yes| C[Scale to the card]\n  B -->|no| D[Keep the type]\n  C --> E[Draw]\n  D --> E\n```\n"),
		"mixed": markdownui.Parse(`# Mixed note

A paragraph that introduces the table and wraps a little.

| A | B | C |
| --- | --- | --- |
| one | two | three |
| four | five | six |

$$E = mc^2$$

` + "```mermaid\nflowchart LR\n  A[Parse] --> B[Measure]\n  B --> C[Draw]\n```" + `

A closing paragraph.
`),
	}
}

// inkOverflow renders the preview in a box exactly width wide, in a wider
// window, and reports the rightmost ink the preview painted past its box.
func inkOverflow(t *testing.T, doc *markdownui.Doc, width float32) (float32, bool) {
	t.Helper()
	const window = 900
	var img *image.RGBA
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(width).Children(func() {
			Render(c, Model{Doc: doc, Width: width})
		})
	}, window, 1600)
	tester.Frame()
	img = tester.Image()
	bg := img.RGBAAt(window-1, 1599)
	right := float32(-1)
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := int(width) + 1; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			if absInt(int(c.R)-int(bg.R))+absInt(int(c.G)-int(bg.G))+absInt(int(c.B)-int(bg.B)) > 18 {
				if float32(x) > right {
					right = float32(x)
				}
			}
		}
	}
	return right, right >= 0
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestPreviewBlocksDoNotCrossTheContentWidth(t *testing.T) {
	docs := fixtureDocs(t)
	for name, doc := range docs {
		for _, width := range []float32{140, 200, 290, 420} {
			if right, over := inkOverflow(t, doc, width); over {
				t.Fatalf("%s at %.0f: ink at x=%.0f, past the content box", name, width, right)
			}
		}
	}
}

// tallImage writes a portrait fixture whose color the test can find in the
// frame, so the image's displayed box can be measured exactly.
func tallImage(t *testing.T, dir string, w, h int) string {
	t.Helper()
	path := filepath.Join(dir, "tall.png")
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 0, B: 255, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

// magentaBox returns the bounding box of the fixture image's color.
func magentaBox(t *testing.T, img *image.RGBA) (x0, y0, x1, y1 int, found bool) {
	t.Helper()
	x0, y0, x1, y1 = img.Bounds().Dx(), img.Bounds().Dy(), -1, -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 220 && c.G < 60 && c.B > 220 {
				x0, y0 = min(x0, x), min(y0, y)
				x1, y1 = max(x1, x), max(y1, y)
				found = true
			}
		}
	}
	return
}

func renderImagePreview(t *testing.T, doc *markdownui.Doc, dir string, width, height float32) *image.RGBA {
	t.Helper()
	var tester *ui.Tester
	tester = ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(width).Height(height).Clip().Children(func() {
			Render(c, Model{
				Doc: doc, Width: width, Height: height,
				Options: markdownui.Options{BaseDir: dir, AssetRoot: dir, LocalFiles: imagefiles.New()},
			})
		})
	}, int(width)+20, int(height)+20)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if !tester.HasText("找不到") || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	// The frame that first has a bitmap still laid out the previous one;
	// let the image's box and the row that holds it settle.
	tester.Frame()
	tester.Frame()
	return tester.Image()
}

func TestTallImageIsScaledIntoThePreview(t *testing.T) {
	dir := t.TempDir()
	tallImage(t, dir, 400, 1200)
	doc := markdownui.Parse("# Tall image\n\n![tall](tall.png)\n")
	const width, height = float32(300), float32(120)
	img := renderImagePreview(t, doc, dir, width, height)
	x0, y0, x1, y1, found := magentaBox(t, img)
	if !found {
		t.Fatalf("the tall image was not drawn at all")
	}
	w, h := float32(x1-x0+1), float32(y1-y0+1)
	t.Logf("magenta box: x %d..%d y %d..%d => %.0fx%.0f", x0, x1, y0, y1, w, h)
	if h > height {
		t.Fatalf("image is %.0f DIPs tall in a %.0f DIP preview", h, height)
	}
	if w > width {
		t.Fatalf("image is %.0f DIPs wide in a %.0f DIP preview", w, width)
	}
	if aspect := w / h; aspect < 400.0/1200*0.94 || aspect > 400.0/1200*1.06 {
		t.Fatalf("image aspect %.3f, want %.3f: the image was cropped", aspect, 400.0/1200)
	}
}

func TestImageThatCannotFitIsOmitted(t *testing.T) {
	dir := t.TempDir()
	tallImage(t, dir, 400, 1200)
	// The title alone leaves less room than the smallest useful media box,
	// so the image block is skipped deliberately rather than painted and
	// cropped.
	doc := markdownui.Parse("# Tall image\n\n![tall](tall.png)\n")
	img := renderImagePreview(t, doc, dir, 300, 34)
	if _, _, _, _, found := magentaBox(t, img); found {
		t.Fatal("an image that cannot fit was drawn (and would be cropped)")
	}
}

// renderPreviewHeight renders the preview unbounded inside a handle and
// returns how tall it actually is.
func renderPreviewHeight(t *testing.T, doc *markdownui.Doc, width float32) float32 {
	t.Helper()
	var handle ui.Handle
	var got float32
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Width(width).Bind(&handle).Children(func() {
			Render(c, Model{Doc: doc, Width: width})
		})
		got = handle.Bounds(c).H
	}, int(width)+40, 1800)
	tester.Frame()
	tester.Frame()
	return got
}

func TestEstimateHeightAgreesWithRenderedPreview(t *testing.T) {
	docs := fixtureDocs(t)
	for name, doc := range docs {
		tolerance := 0.02
		if name == "wide" {
			// A table wraps per cell, and the model sees rune advances
			// rather than the face's own; a row's line is the unit of error.
			tolerance = 0.22
		}
		for _, width := range []float32{140, 200, 290, 420} {
			metrics := markdownui.PreviewMetricsFor(width, 0, 0)
			est := EstimateHeight(doc, "", "", metrics, 0)
			actual := renderPreviewHeight(t, doc, width)
			if actual <= 0 {
				t.Fatalf("%s at %.0f: the preview measured zero height", name, width)
			}
			diff := est - actual
			if diff < 0 {
				diff = -diff
			}
			if diff > actual*float32(tolerance) {
				t.Fatalf("%s at %.0f: estimated %.1f, rendered %.1f, %.0f%% off (tolerance %.0f%%)",
					name, width, est, actual, diff/actual*100, tolerance*100)
			}
		}
	}
}

// TestSmallImageKeepsItsOwnHeight: the band is a room, not a stretch. A small
// picture is drawn at its source size instead of floating in the band's air;
// the card's estimate still reserves the band, which shows as blank paper at
// the foot rather than a moved block.
func TestSmallImageKeepsItsOwnHeight(t *testing.T) {
	dir := t.TempDir()
	tallImage(t, dir, 20, 20)
	doc := markdownui.Parse("# Small image\n\n![small](tall.png)\n")
	img := renderImagePreview(t, doc, dir, 300, 400)
	x0, y0, x1, y1, found := magentaBox(t, img)
	if !found {
		t.Fatal("the small image was not drawn")
	}
	if w, h := x1-x0+1, y1-y0+1; w > 24 || h > 24 {
		t.Fatalf("a 20x20 image drew %dx%d, filling the band instead of its own size", w, h)
	}
}
