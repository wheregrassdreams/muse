package media

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"sync"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
)

// dataURLPNG builds an embedded PNG whose pixels vary per call, so this test's
// source never collides with another load in the package-level image loader.
func dataURLPNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	tint := uint8(time.Now().UnixNano())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x) + tint, G: uint8(y) + tint, B: tint, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// imageWidth returns the decoded pixel width of a still asset.
func imageWidth(t *testing.T, asset *images.Asset) int {
	t.Helper()
	if asset == nil {
		t.Fatal("nil asset")
	}
	asset.Advance(time.Now())
	frame := asset.CurrentFrame()
	if frame == nil {
		t.Fatal("asset has no decoded frame")
	}
	return frame.Bounds().Dx()
}

// TestDataImageAssetsDoesNotRetainSettleReusedPixels is the data-URL half of
// the lazy-width adoption fix: a width change inside the loader's settle window
// is answered with the previous width's pixels, and the registry must not
// memorize them as the new width's decode. Otherwise the relayout triggered by
// the settled decode's onSize keeps painting the old-width bitmap. The settled
// asset must be what a later relayout receives.
//
// The loader uses its production settle window (140 ms) here because the
// registry calls the package-level loader; the width change is requested
// directly after the first decode's completion callback.
func TestDataImageAssetsDoesNotRetainSettleReusedPixels(t *testing.T) {
	src := dataURLPNG(t, 400, 200)
	registry := &DataImageAssets{}
	signal := func(ch chan struct{}) func() {
		return func() {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}

	firstDone := make(chan struct{}, 1)
	oldWidth := registry.Load(src, images.LoadOptions{TargetWidth: 256}, nil, signal(firstDone))
	if !oldWidth.Loaded() {
		select {
		case <-firstDone:
		case <-time.After(5 * time.Second):
			t.Fatal("the first data URL decode timed out")
		}
	}
	if got := imageWidth(t, oldWidth); got != images.DisplayWidthBucket(256) {
		t.Fatalf("first decode is %d px wide, want %d", got, images.DisplayWidthBucket(256))
	}

	var mu sync.Mutex
	var events []string
	sizeDone := make(chan struct{}, 1)
	loadDone := make(chan struct{}, 1)
	reused := registry.Load(src, images.LoadOptions{TargetWidth: 512},
		func() {
			mu.Lock()
			events = append(events, "size")
			mu.Unlock()
			signal(sizeDone)()
		},
		func() {
			mu.Lock()
			events = append(events, "load")
			mu.Unlock()
			signal(loadDone)()
		})
	if reused != oldWidth {
		t.Fatal("the width change inside the settle window did not reuse the old-width asset")
	}
	wait := func(ch chan struct{}, what string) {
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s never fired", what)
		}
	}
	wait(sizeDone, "the settled decode's size callback")
	wait(loadDone, "the settled decode's load callback")
	mu.Lock()
	gotEvents := append([]string(nil), events...)
	mu.Unlock()
	if len(gotEvents) != 2 || gotEvents[0] != "size" || gotEvents[1] != "load" {
		t.Fatalf("settled callbacks ran %v, want [size load]", gotEvents)
	}

	// The relayout that follows the settled decode asks for the new width
	// again. It must not receive the reused old-width asset.
	later := registry.Load(src, images.LoadOptions{TargetWidth: 512}, nil, nil)
	if later == oldWidth {
		t.Fatal("the registry served the reused old-width asset for the settled width")
	}
	if got := imageWidth(t, later); got != 400 {
		t.Fatalf("later relayout got a %d px wide decode, want the settled 400 px (source limited)", got)
	}
	if again := registry.Load(src, images.LoadOptions{TargetWidth: 512}, nil, nil); again != later {
		t.Fatal("the settled asset was not retained for the new width")
	}
	if got := imageWidth(t, oldWidth); got != images.DisplayWidthBucket(256) {
		t.Fatalf("the reused asset changed width to %d", got)
	}
}
