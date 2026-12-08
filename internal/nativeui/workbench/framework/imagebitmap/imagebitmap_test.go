package imagebitmap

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
)

type localFiles struct{}

func (localFiles) Stat(path string) (fs.FileInfo, error)    { return os.Stat(path) }
func (localFiles) ReadFile(path string) ([]byte, error)     { return os.ReadFile(path) }
func (localFiles) EvalSymlinks(path string) (string, error) { return filepath.EvalSymlinks(path) }

// pngFixture writes a solid picture and returns its path.
func pngFixture(t *testing.T, name string, w, h int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// loadAsset decodes path for a display width and waits for the decode.
func loadAsset(t *testing.T, path string, width int) *images.Asset {
	t.Helper()
	loaded := make(chan struct{}, 1)
	asset := images.Load(path, images.LoadOptions{
		Source: images.SourceOptions{LocalFiles: localFiles{}}, TargetWidth: width,
	}, nil, func() { loaded <- struct{}{} })
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("the fixture image did not load")
	}
	return asset
}

func TestBitmapIsStableForOneAsset(t *testing.T) {
	asset := loadAsset(t, pngFixture(t, "one.png", 120, 80), 240)
	first, version, _ := Advance(asset, nil, 0, time.Now())
	if first == nil || version == 0 {
		t.Fatalf("first frame bitmap=%v version=%d", first, version)
	}
	again, versionAgain := Bitmap(asset, first, version)
	if again != first || versionAgain != version {
		t.Fatalf("a second request built a new bitmap: %v -> %v", first, again)
	}
	// A rebuild that passes the bitmap it already holds must not replace it.
	adopted, _ := Bitmap(asset, again, version)
	if adopted != first {
		t.Fatalf("the cache replaced the caller's bitmap: %v -> %v", first, adopted)
	}
}

func TestWidthsDoNotShareABitmap(t *testing.T) {
	path := pngFixture(t, "widths.png", 200, 100)
	small := loadAsset(t, path, 64)
	// The loader's lazy-resize window serves the decoded width it has while a
	// display is still resizing; this test is about what happens once a width
	// has settled, so the second request waits the window out. (The window is
	// unexported, so this is a little longer than its 140 ms default.)
	time.Sleep(250 * time.Millisecond)
	large := loadAsset(t, path, 256)
	if small == large {
		t.Fatal("two display widths decoded to one asset")
	}
	smallBitmap, _, _ := Advance(small, nil, 0, time.Now())
	largeBitmap, _, _ := Advance(large, nil, 0, time.Now())
	if smallBitmap == nil || largeBitmap == nil {
		t.Fatal("a width did not publish a bitmap")
	}
	if smallBitmap == largeBitmap {
		t.Fatal("two display widths shared one bitmap")
	}
	if w, _ := smallBitmap.Size(); w != 64 {
		t.Fatalf("the narrow bitmap is %d wide, want the 64-pixel decode", w)
	}
	if w, _ := largeBitmap.Size(); w != 200 {
		t.Fatalf("the wide bitmap is %d wide, want the source's 200", w)
	}
}

func TestBitmapAdoptsTheBitmapThatOutlivedAnEviction(t *testing.T) {
	asset := loadAsset(t, pngFixture(t, "adopt.png", 160, 120), 320)
	Advance(asset, nil, 0, time.Now())
	// The view kept the bitmap the cache made, and the cache lost its entry
	// under memory pressure.
	kept := ui.NewBitmap(asset.CurrentFrame())
	forget(asset)
	got, _ := Bitmap(asset, kept, asset.FrameVersion())
	if got != kept {
		t.Fatalf("the cache built a second bitmap instead of adopting the view's")
	}
}

func TestStillShowsOneFrameWithoutAdvancingAnAnimation(t *testing.T) {
	// A still surface asks for the same picture every repaint; it must not
	// move the clock, or a card would animate a GIF it is only a photograph of.
	asset := loadAsset(t, pngFixture(t, "still.png", 80, 40), 160)
	first, version := Still(asset, nil, 0)
	if first == nil || version == 0 {
		t.Fatalf("still frame bitmap=%v version=%d", first, version)
	}
	again, versionAgain := Still(asset, first, version)
	if again != first || versionAgain != version {
		t.Fatalf("a still surface changed its frame: %v -> %v", first, again)
	}
}

// TestTargetWidthIsTheOneDisplayDensity pins the policy's two halves: the
// window's density converts DIPs to device pixels, and the canonical ladder
// (images.DisplayWidthBucket) names the decode width those pixels round up to.
func TestTargetWidthIsTheOneDisplayDensity(t *testing.T) {
	cases := []struct {
		dip  float32
		want int
	}{
		{0, 0},
		{100, 224}, // 200 device pixels -> the 224 bucket
		{700, 1440},
		{720, 1440},
	}
	for _, tc := range cases {
		if got := TargetWidth(tc.dip); got != tc.want {
			t.Errorf("TargetWidth(%v) = %d, want %d", tc.dip, got, tc.want)
		}
	}
}
