package markdown

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/platform"
)

// animatedGIFFixture writes a flat-colour animated GIF so a test can see the
// picture and know that its clock keeps asking for frames.
func animatedGIFFixture(t *testing.T, path string, w, h int) {
	t.Helper()
	ink := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	animation := gif.GIF{}
	for range 3 {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{ink})
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 4)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// previewFrame draws a one-picture note with a preview's fitted-image policy
// and pumps frames until the picture's pixels show. The returned count is how
// many times the view was built, which is what a scheduled animation frame
// makes go up.
func previewFrame(t *testing.T, animate bool) (*ui.Tester, *int) {
	t.Helper()
	dir := t.TempDir()
	animatedGIFFixture(t, filepath.Join(dir, "animation.gif"), 40, 30)
	doc := Parse("![animation](animation.gif)\n")
	options := Options{
		BaseDir: dir, AssetRoot: dir, LocalFiles: platform.NewLocalImageFiles(),
		Padding: 0.01, ContentWidth: 200,
		ImageFit: ImageFitContent, ImageMaxWidth: 120, ImageMaxHeight: 90,
		ImageTargetWidth: 400, AnimateImages: animate,
	}
	frames := 0
	tester := ui.NewTester(func(c *ui.Context) {
		frames++
		View(c, doc, options)
	}, 240, 200)
	ink := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	deadline := time.Now().Add(5 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), ink); n > 0 {
			return tester, &frames
		}
		if time.Now().After(deadline) {
			t.Fatal("the animated picture did not paint")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestPreviewDoesNotAnimateItsPictures: a card is a still picture of a note.
// Animating a GIF there would repaint the whole card at the animation's rate
// for frames below the card's crop, which is what made every surface showing a
// note with an animation feel heavy.
func TestPreviewDoesNotAnimateItsPictures(t *testing.T) {
	tester, frames := previewFrame(t, false)
	before := *frames
	tester.Advance(200 * time.Millisecond)
	if *frames != before {
		t.Fatalf("a preview with a static image drew %d more frames", *frames-before)
	}
}

// TestAnExplicitlyAnimatedViewKeepsTheClock: opting in still animates, so the
// choice is the view's, not a lost feature.
func TestAnExplicitlyAnimatedViewKeepsTheClock(t *testing.T) {
	tester, frames := previewFrame(t, true)
	before := *frames
	tester.Advance(200 * time.Millisecond)
	if *frames == before {
		t.Fatal("an explicitly animated view did not schedule the next frame")
	}
}
