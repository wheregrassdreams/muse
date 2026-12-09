package markdown

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/platform"
)

// heldFiles holds every read until released, so a test paints the frame a
// preview draws while its picture is still on its way.
type heldFiles struct {
	gate chan struct{}
}

func (h heldFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (h heldFiles) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
func (h heldFiles) ReadFile(path string) ([]byte, error) {
	<-h.gate
	return os.ReadFile(path)
}

// pngFixture writes a solid picture at the given size, so a test can find
// its color in the frame exactly.
func pngFixture(t *testing.T, path string, w, h int, fill color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// dominantColorExcept is the most common opaque color that is not near skip.
func dominantColorExcept(img *image.RGBA, skip color.RGBA) color.RGBA {
	counts := map[color.RGBA]int{}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y += 2 {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x += 2 {
			c := img.RGBAAt(x, y)
			c.A = 255
			if near(c, skip, 3) {
				continue
			}
			counts[c]++
		}
	}
	best, bestN := color.RGBA{}, 0
	for c, n := range counts {
		if n > bestN {
			best, bestN = c, n
		}
	}
	return best
}

// uniformBox is the bounding box of the pixels that match one color, and how
// many pixels match it.
func uniformBox(img *image.RGBA, want color.RGBA) (box ui.Rect, n int) {
	minX, minY := img.Bounds().Dx(), img.Bounds().Dy()
	maxX, maxY := -1, -1
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			c := img.RGBAAt(x, y)
			if !near(c, want, 2) {
				continue
			}
			n++
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	if maxX < 0 {
		return ui.Rect{}, 0
	}
	return ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)}, n
}

func near(a, b color.RGBA, tolerance int) bool {
	return absInt(int(a.R)-int(b.R)) <= tolerance &&
		absInt(int(a.G)-int(b.G)) <= tolerance &&
		absInt(int(a.B)-int(b.B)) <= tolerance
}

// skeletonOptions is a card's picture policy: fit the content width inside
// the media band, decoded for the display width.
func skeletonOptions(dir string, files images.LocalFiles) Options {
	return Options{
		BaseDir: dir, AssetRoot: dir, LocalFiles: files,
		Padding: 0.01, ContentWidth: 300,
		Preview:          &PreviewMetrics{ContentWidth: 300, Height: 400},
		ImageFit:         ImageFitContent,
		ImageRadius:      6,
		ImageTargetWidth: 600,
	}
}

// TestPreviewImageSkeletonHoldsTheMediaBox: while no bitmap exists the block
// is a rounded placeholder as tall as the media box, not the old fallback
// band, and the picture replaces it inside the same rect.
func TestPreviewImageSkeletonHoldsTheMediaBox(t *testing.T) {
	dir := t.TempDir()
	magenta := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, magenta)
	doc := Parse("![photo](photo.png)\n")
	gate := make(chan struct{})
	var frame *image.RGBA

	tester := ui.NewTester(func(c *ui.Context) {
		View(c, doc, skeletonOptions(dir, heldFiles{gate: gate}))
	}, 400, 400)
	tester.Frame()
	frame = tester.Image()
	if tester.HasText(MissingImageMessage("photo.png")) {
		t.Fatal("a loading picture still draws the missing-image band")
	}
	bg := frame.RGBAAt(0, 0)
	skeleton := dominantColorExcept(frame, bg)
	box, n := uniformBox(frame, skeleton)
	if n < int(box.W*box.H)*9/10 {
		t.Fatalf("the placeholder covers %d pixels of %v, not a filled bar", n, box)
	}
	// It is the media box: the content width by the preview's image band.
	if want := float32(300) * 0.78; abs32(box.H-want) > 1.5 {
		t.Fatalf("placeholder is %.1f DIP tall, want the %.1f DIP media band", box.H, want)
	}
	// Rounded, low contrast, and not the picture.
	corner := frame.RGBAAt(int(box.X), int(box.Y))
	if near(corner, skeleton, 2) {
		t.Fatalf("placeholder corner %v is filled; the bar is not rounded", corner)
	}
	if !near(skeleton, bg, 40) {
		t.Fatalf("placeholder %v is not a low-contrast step from the paper %v", skeleton, bg)
	}

	close(gate)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), magenta); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	frame = tester.Image()
	picture, n := uniformBox(frame, magenta)
	if n < int(picture.W*picture.H)*9/10 {
		t.Fatalf("the picture covers %d of %v", n, picture)
	}
	if picture.W < 299 || picture.W > 301 || picture.H < 199 || picture.H > 201 {
		t.Fatalf("picture drew %v, want 300x200 fitted in the band", picture)
	}
	// The block's rect did not move: the picture is centred in the same band.
	if abs32(picture.Y-box.Y-(box.H-picture.H)/2) > 1 {
		t.Fatalf("picture y=%.1f in a %.1f band starting at %.1f: it moved when it landed", picture.Y, box.H, box.Y)
	}
	if _, stale := uniformBox(frame, skeleton); stale > 0 {
		t.Fatalf("%d placeholder pixels survived the picture", stale)
	}
}

// TestPreviewImageDrawsOnlySkeletonOrPicture: a frame never shows a partially
// drawn picture. Before the bitmap the media box is uniformly placeholder;
// after it, uniformly picture (its own rect).
func TestPreviewImageDrawsOnlySkeletonOrPicture(t *testing.T) {
	dir := t.TempDir()
	magenta := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, magenta)
	doc := Parse("![photo](photo.png)\n")
	gate := make(chan struct{})
	tester := ui.NewTester(func(c *ui.Context) {
		View(c, doc, skeletonOptions(dir, heldFiles{gate: gate}))
	}, 400, 400)
	tester.Frame()
	first := tester.Image()
	// Every pixel of the media box is placeholder, or every pixel of the
	// picture's own rect is picture; nothing between.
	skel := dominantColorExcept(first, first.RGBAAt(0, 0))
	_, skeletonPixels := uniformBox(first, skel)
	if skeletonPixels < int(300*0.78)*300*9/10 {
		t.Fatalf("first frame shows %d placeholder pixels, not the whole media box", skeletonPixels)
	}
	close(gate)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), magenta); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	_, picturePixels := uniformBox(tester.Image(), magenta)
	if got, want := picturePixels, int(300*200*9/10); got < want {
		t.Fatalf("loaded frame shows %d picture pixels, want a filled %d-pixel picture", got, want)
	}
}

// TestNaturalImageKeepsTheDocumentFallback: the editor's and a plain
// preview's rule is not a fitted box, so a loading picture keeps the
// document's own fallback instead of gaining a card skeleton.
func TestNaturalImageKeepsTheDocumentFallback(t *testing.T) {
	dir := t.TempDir()
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, color.RGBA{R: 255, G: 0, B: 255, A: 255})
	doc := Parse("![photo](photo.png)\n")
	gate := make(chan struct{})
	opts := Options{BaseDir: dir, AssetRoot: dir, LocalFiles: heldFiles{gate: gate}}
	tester := ui.NewTester(func(c *ui.Context) {
		View(c, doc, opts)
	}, 400, 400)
	tester.Frame()
	if !tester.HasText(MissingImageMessage("photo.png")) {
		t.Fatalf("a natural-size preview lost its document fallback: %q", tester.Texts())
	}
	close(gate)
}

// TestImageRebuildReusesTheDecodedBitmap: a preview rebuild asks the loader
// again every frame; after the first decode that is a cache hit, never a
// second decode.
func TestImageRebuildReusesTheDecodedBitmap(t *testing.T) {
	dir := t.TempDir()
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, color.RGBA{R: 20, G: 200, B: 120, A: 255})
	doc := Parse("![photo](photo.png)\n")
	tester := ui.NewTester(func(c *ui.Context) {
		View(c, doc, skeletonOptions(dir, platform.NewLocalImageFiles()))
	}, 400, 400)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), color.RGBA{R: 20, G: 200, B: 120, A: 255}); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	hits, misses := images.CacheHitStats()
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	afterHits, afterMisses := images.CacheHitStats()
	if afterMisses != misses {
		t.Fatalf("a rebuild decoded again: misses %d -> %d", misses, afterMisses)
	}
	if afterHits <= hits {
		t.Fatalf("a rebuild did not reuse the decoded asset: hits %d -> %d", hits, afterHits)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
