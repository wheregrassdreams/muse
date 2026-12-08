package markdown

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/platform"
)

func TestImageAssetAdaptsFeatureFrameToBitmap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "adapter.png")
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 24, 12))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded := make(chan struct{}, 1)
	files := platform.NewLocalImageFiles()
	asset := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, func() { loaded <- struct{}{} })
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("image asset did not finish loading")
	}
	if !asset.Loaded() {
		t.Fatal("asset is not loaded")
	}
	if got, ok := asset.IntrinsicSize(); !ok || got != image.Pt(24, 12) {
		t.Fatalf("intrinsic size=(%v,%v), want (24,12)", got, ok)
	}
	if _, changed := asset.Advance(time.Now()); !changed {
		t.Fatal("static image did not publish its first frame")
	}
	bitmap := asset.Bitmap()
	if bitmap == nil {
		t.Fatal("renderer adapter did not create a bitmap")
	}
	if w, h := bitmap.Size(); w != 24 || h != 12 {
		t.Fatalf("bitmap size=(%d,%d), want (24,12)", w, h)
	}
	if got := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, nil); got != asset {
		t.Fatal("same feature Asset did not reuse its live UI adapter")
	}
}

// TestACollectedAdapterReusesTheSharedBitmap: a preview surface re-requests
// its adapter every frame and holds it nowhere between frames. When the
// adapter is collected, the next request must still find the bitmap the
// renderer already uploaded, not build and upload the picture again.
func TestACollectedAdapterReusesTheSharedBitmap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "collected.png")
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	files := platform.NewLocalImageFiles()
	loaded := make(chan struct{}, 1)
	adapter := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, func() { loaded <- struct{}{} })
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("image asset did not finish loading")
	}
	adapter.Advance(time.Now())
	bitmap := adapter.Bitmap()
	if bitmap == nil {
		t.Fatal("the first adapter has no bitmap")
	}

	adapter = nil
	runtime.GC()
	runtime.GC()

	again := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, nil)
	again.Advance(time.Now())
	if got := again.Bitmap(); got != bitmap {
		t.Fatal("a collected adapter built a second bitmap for the same picture")
	}
}

// TestDisplayAssetDecodesOnlyOneGIFrame: a card or hover card draws one frame,
// so its loader request must not retain the animation. The same picture loaded
// for a player keeps both frames.
func TestDisplayAssetDecodesOnlyOneGIFrame(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "animation.gif")
	palette := color.Palette{color.RGBA{A: 255}, color.RGBA{R: 255, A: 255}}
	animation := &gif.GIF{}
	for i := 0; i < 2; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 40, 30), palette)
		for x := range frame.Pix {
			frame.Pix[x] = uint8(i)
		}
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 10)
	}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	files := platform.NewLocalImageFiles()

	stillLoaded := make(chan struct{}, 1)
	still := LoadImageAssetForDisplay(path, "", 80, files, nil, nil, func() { stillLoaded <- struct{}{} })
	select {
	case <-stillLoaded:
	case <-time.After(5 * time.Second):
		t.Fatal("still display asset did not finish loading")
	}
	if got := still.frameCount(); got != 1 {
		t.Fatalf("still display frame count = %d, want 1", got)
	}

	animatedLoaded := make(chan struct{}, 1)
	animated := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, func() { animatedLoaded <- struct{}{} })
	select {
	case <-animatedLoaded:
	case <-time.After(5 * time.Second):
		t.Fatal("animated asset did not finish loading")
	}
	if got := animated.frameCount(); got != 2 {
		t.Fatalf("animated frame count = %d, want 2", got)
	}
}
