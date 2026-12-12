package vaulthome

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/platform"
)

// The overview's proportions are easier to judge in pixels than in a test
// assertion. Set PREVIEW_METRICS_CAPTURE to a directory to write the same
// fixtures the metrics tests use at three card widths in both appearances,
// plus the collection overview itself:
//
//	PREVIEW_METRICS_CAPTURE=../../../../docs/images/preview-metrics/after \
//	  go test ./internal/shell/features/vaulthome/ -run TestCapturePreviewMetrics
func TestCapturePreviewMetrics(t *testing.T) {
	out := os.Getenv("PREVIEW_METRICS_CAPTURE")
	if out == "" {
		t.Skip("set PREVIEW_METRICS_CAPTURE to a directory to write captures")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeCaptureImage(t, dir)
	cards := captureCards(t, dir)

	for _, card := range cards {
		for _, width := range []float32{240, 330, 460} {
			for _, dark := range []bool{false, true} {
				name := captureName(card.Path, int(width), dark)
				height := cardHeight(card, width)
				tester := ui.NewTester(func() {
					ui.Column().Style(s.Padding(40)).Children(func() {
						noteCard(card, dark, width, height, nil, false, true, nil)
					})
				}, int(width)+80, int(height)+80)
				if dark {
					tester.SetDark(true)
				}
				settleCapture(t, tester)
				writeCapture(t, filepath.Join(out, name), tester.Image())
			}
		}
	}

	for _, dark := range []bool{false, true} {
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		var scroll ui.ScrollState
		var grid GridState
		model := ViewModel{Title: "All notes", CountLabel: "5 notes", Mode: Grid, Cards: cards, Scroll: &scroll, Grid: &grid}
		tester := ui.NewTester(func() { Render(model, nil) }, 1200, 900)
		if dark {
			tester.SetDark(true)
		}
		for i := 0; i < 3; i++ {
			tester.Advance(300 * time.Millisecond)
			tester.Frame()
		}
		settleCapture(t, tester)
		name := "overview-light.png"
		if dark {
			name = "overview-dark.png"
		}
		writeCapture(t, filepath.Join(out, name), tester.Image())
	}
}

func captureName(path string, width int, dark bool) string {
	appearance := "light"
	if dark {
		appearance = "dark"
	}
	return fmt.Sprintf("%s-%d-%s.png", path, width, appearance)
}

func writeCapture(t *testing.T, path string, img *image.RGBA) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// settleCapture gives an image that finished loading a frame to lay out at
// its final box, rather than the placeholder's.
func settleCapture(t *testing.T, tester *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if !tester.HasText("找不到") || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	tester.Frame()
}

func writeCaptureImage(t *testing.T, dir string) {
	t.Helper()
	const w, h = 400, 1200
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// A visible gradient, so scaling and cropping are obvious.
			img.Set(x, y, color.RGBA{R: uint8(40 + x*180/w), G: uint8(40 + y*150/h), B: 220, A: 255})
		}
	}
	f, err := os.Create(filepath.Join(dir, "tall.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func captureCards(t *testing.T, dir string) []Card {
	t.Helper()
	files := platform.NewLocalImageFiles()
	makeCard := func(name, src string) Card {
		return Card{
			Path: name + ".md", Title: name, Meta: "Notes",
			Doc: markdownui.Parse(src),
			Preview: markdownui.Options{
				BaseDir: dir, AssetRoot: dir, LocalFiles: files,
			},
		}
	}
	return []Card{
		makeCard("wide", `# Wide table

| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
| Image fit | markdown | Display box | Renderer | On load | Keeps aspect ratio |
`),
		makeCard("tall", "# Tall image\n\n![A tall image](tall.png)\n"),
		makeCard("math", "# Formula\n\n$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n"),
		makeCard("mermaid", "# Diagram\n\n```mermaid\nflowchart TD\n  A[Start] --> B{Is it wide?}\n  B -->|yes| C[Scale to the card]\n  B -->|no| D[Keep the type]\n  C --> E[Draw]\n  D --> E\n```\n"),
		makeCard("mixed", `# Mixed note

A paragraph that introduces the table and wraps a little.

| A | B | C |
| --- | --- | --- |
| one | two | three |
| four | five | six |

$$E = mc^2$$

`+"```mermaid\nflowchart LR\n  A[Parse] --> B[Measure]\n  B --> C[Draw]\n```"+`

A closing paragraph.
`),
	}
}
