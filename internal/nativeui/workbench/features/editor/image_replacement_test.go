package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
)

// heldReads blocks a source read until its queue is released, so a decode
// cannot land while a test is inspecting the frame before it.
type heldReads struct {
	entered chan struct{}
	release chan struct{}
}

func (h heldReads) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (h heldReads) ReadFile(path string) ([]byte, error) {
	select {
	case h.entered <- struct{}{}:
	default:
	}
	<-h.release
	return os.ReadFile(path)
}
func (h heldReads) EvalSymlinks(path string) (string, error) { return filepath.EvalSymlinks(path) }

// holdDecodeQueue occupies every decode worker with a read that never
// returns, so a replacement decode stays pending and the frame under test is
// deterministic. The caller must release it (the returned function is
// idempotent). images' decode queue runs two workers; two blocked reads fill
// it, which is the same count the loader schedules with. If that limit changes,
// this helper has to change with it.
func holdDecodeQueue(t *testing.T) (release func()) {
	t.Helper()
	dir := t.TempDir()
	reads := heldReads{entered: make(chan struct{}, 2), release: make(chan struct{})}
	for i := 0; i < 2; i++ {
		path := filepath.Join(dir, fmt.Sprintf("held-%d.png", i))
		if err := os.WriteFile(path, []byte("held"), 0o600); err != nil {
			t.Fatal(err)
		}
		images.Load(path, images.LoadOptions{Source: images.SourceOptions{LocalFiles: reads}}, nil, nil)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-reads.entered:
		case <-time.After(5 * time.Second):
			close(reads.release)
			t.Fatal("the decode queue did not take the held reads")
		}
	}
	var once sync.Once
	return func() { once.Do(func() { close(reads.release) }) }
}

// rewritePicture writes a solid picture over path, so the loader sees new
// bytes and a newer modification time.
func rewritePicture(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	bitmap := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bitmap.Set(x, y, c)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, bitmap); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

// waitPicture frames until the first picture has pixels.
func waitPicture(t *testing.T, h *harness) imageHit {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h.e.imageHits[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// pictureColor reads the pixel at a fraction of a picture's box.
func pictureColor(h *harness, hit imageHit, fx, fy float32) ui.Color {
	img := h.tt.Image()
	x := int(h.e.elemRect.X + hit.box.X + fx*hit.box.W)
	y := int(h.e.elemRect.Y + hit.box.Y + fy*hit.box.H)
	return rgbaAt(img, x, y)
}

// TestPendingReplacementKeepsTheLastPicture: after a decode-width change the
// page's block may hold a pending asset. Its box must keep the last pixels,
// stretched to the box, instead of falling back to the grey skeleton. The
// scale change is the production trigger: the loader's settle window keeps the
// old pixels for a moment, then one decode at the new density starts, and the
// picture that was on screen has to stay there until it lands.
func TestPendingReplacementKeepsTheLastPicture(t *testing.T) {
	dir, name := writePicture(t, 1600, 1200, pictureInk)
	src := "before\n\n![](" + name + ")\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)

	hit := waitPicture(t, h)
	old := hit.obj.bmp
	path := hit.obj.imagePath
	if path == "" {
		t.Fatal("the picture has no resolved path")
	}
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B), 2) {
		t.Fatalf("the loaded picture paints %v, want its ink %v", got, pictureInk)
	}

	release := holdDecodeQueue(t)
	defer release()
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	if !imagebitmap.SetDeviceScale(1) {
		t.Fatal("the display scale did not change")
	}

	// The frame that changes the scale asks for a new decode width; the
	// loader's settle window serves the pixels it already has.
	h.frame()
	if imagebitmap.Fallback(path) == nil {
		t.Fatal("the picture's pixels were not remembered for its path")
	}

	// Past the settle window the loader starts one decode at the new width.
	// Asking the page to place the picture again (the settle callback's
	// invalidation does this) builds the block around that pending asset.
	time.Sleep(250 * time.Millisecond)
	h.e.assetGen.Add(1)
	h.frame()

	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil {
		t.Fatal("the picture is no longer painted")
	}
	hit = h.e.imageHits[0]
	if hit.obj.bmp != nil {
		t.Fatalf("the replacement bitmap arrived before the pending frame: bmp=%v", hit.obj.bmp)
	}
	got := pictureColor(h, hit, .5, .5)
	if !nearColor(got, ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B), 2) {
		t.Fatalf("a pending replacement painted %v at the box centre; want the last picture's ink %v, not the skeleton", got, pictureInk)
	}
	if nearColor(got, ui.RGB(233, 233, 233), 4) {
		t.Fatal("the pending replacement painted the skeleton grey")
	}

	// The new bitmap lands: the block's own box keeps it, and the centre is
	// still the picture.
	release()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil &&
			h.e.imageHits[0].obj.bmp != nil && h.e.imageHits[0].obj.bmp != old {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the replacement bitmap never arrived")
		}
		time.Sleep(2 * time.Millisecond)
	}
	hit = h.e.imageHits[0]
	if w, _ := hit.obj.bmp.Size(); w == 0 || w >= 1600 {
		t.Fatalf("the replacement bitmap is %d wide; want the 1x page's 832-pixel decode", w)
	}
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, ui.RGB(pictureInk.R, pictureInk.G, pictureInk.B), 2) {
		t.Fatalf("after the replacement painted %v, want its ink %v", got, pictureInk)
	}
}

// TestPictureReplacementFadesOverTheOldPixels: a replacement dissolves over
// the pixels it replaces, Craft's transition, so the box never blinks. The
// test gives the two decodes different colors so each part of the ramp is
// distinguishable.
func TestPictureReplacementFadesOverTheOldPixels(t *testing.T) {
	oldInk := color.RGBA{R: 40, G: 80, B: 160, A: 255}
	newInk := color.RGBA{R: 200, G: 60, B: 40, A: 255}
	dir, name := writePicture(t, 1600, 1200, oldInk)
	path := filepath.Join(dir, name)
	src := "before\n\n![](" + name + ")\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)

	hit := waitPicture(t, h)
	old := hit.obj.bmp
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, ui.RGB(oldInk.R, oldInk.G, oldInk.B), 2) {
		t.Fatalf("the first picture paints %v, want its ink %v", got, oldInk)
	}

	// New pixels at the same path: the next decode is a different picture.
	rewritePicture(t, path, 1600, 1200, newInk)
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	if !imagebitmap.SetDeviceScale(1) {
		t.Fatal("the display scale did not change")
	}
	h.frame() // the settle window keeps the old pixels
	time.Sleep(250 * time.Millisecond)
	h.e.assetGen.Add(1)
	h.frame()

	// Wait for the new bitmap. The frame it first paints on draws it at the
	// start of the ramp: the old picture alone, not the skeleton.
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil {
			hit = h.e.imageHits[0]
			if hit.obj.bmp != nil && hit.obj.bmp != old {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the replacement picture never arrived")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, ui.RGB(oldInk.R, oldInk.G, oldInk.B), 2) {
		t.Fatalf("the first frame of the fade paints %v, want the old ink %v", got, oldInk)
	}

	// Halfway through the ramp the pixel is neither picture: both show.
	h.tt.Advance(imageFadeDuration / 2)
	h.frame()
	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil {
		t.Fatal("the picture is no longer painted mid-fade")
	}
	hit = h.e.imageHits[0]
	mid := pictureColor(h, hit, .5, .5)
	if colorDistance(rgba(mid), oldInk) < 15 || colorDistance(rgba(mid), newInk) < 15 {
		t.Fatalf("mid-fade the box paints %v, which is still one of %v / %v", mid, oldInk, newInk)
	}

	// After the ramp the new picture wins.
	h.tt.Advance(imageFadeDuration)
	h.frame()
	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil {
		t.Fatal("the picture is no longer painted after the fade")
	}
	hit = h.e.imageHits[0]
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, ui.RGB(newInk.R, newInk.G, newInk.B), 2) {
		t.Fatalf("after the fade the box paints %v, want the new ink %v", got, newInk)
	}
}

// TestEditorDecodeWidthFollowsTheDisplayScale: the page's decode target is
// its maximum column times the window's real scale, so a 1x display stops
// asking for 4x the pixels and a 3x one stops being soft.
func TestEditorDecodeWidthFollowsTheDisplayScale(t *testing.T) {
	h := newHarness(t, "a note")
	opts := h.e.Options()
	opts.MaxWidth = 820
	h.e.SetOptions(opts)
	host := editorMediaHost{editor: h.e}
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)

	// The answers are the canonical ladder buckets above the page's device
	// pixels (820 x scale), not the raw product: 1640 -> 1792, 820 -> 864,
	// 2460 -> 2560.
	imagebitmap.SetDeviceScale(2)
	if got := host.DecodeWidth(); got != 1792 {
		t.Fatalf("at 2x the page asks for %d pixels, want the 1792 bucket", got)
	}
	imagebitmap.SetDeviceScale(1)
	if got := host.DecodeWidth(); got != 864 {
		t.Fatalf("at 1x the page asks for %d pixels, want the 864 bucket", got)
	}
	imagebitmap.SetDeviceScale(3)
	if got := host.DecodeWidth(); got != 2560 {
		t.Fatalf("at 3x the page asks for %d pixels, want the 2560 bucket", got)
	}
}
