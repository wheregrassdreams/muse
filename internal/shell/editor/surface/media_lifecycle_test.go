package noteeditor

// The media body's lifecycle: a picture opens, loads, reports its status and
// can be reopened at a moved path. These are the image document's tests moved
// from the deleted imagepage package, expressed against the body's state
// instead of a controller: the app's pane host now owns the handle, the
// selection and the history, and its own tests cover them.

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"github.com/wheregrassdreams/tarn/platform"
)

func TestMediaContentOpensALocalImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 140, B: 210, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, nil); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	content, hasImage := NewMediaContent(path, nil, platform.NewLocalImageFiles(), PageOptions{}, MediaCallbacks{})
	if !hasImage || content.IsClosed() || !content.state.HasImage() {
		t.Fatalf("hasImage=%v closed=%v image=%v", hasImage, content.IsClosed(), content.state.HasImage())
	}
	if content.Path() != path || content.State().Path() != path {
		t.Fatalf("content path = %q, want %q", content.Path(), path)
	}
	waitMediaLoaded(t, content)
	if bmp := content.state.Bitmap(); bmp == nil {
		t.Fatal("the loaded picture has no bitmap")
	}
	if content.state.TooLarge() {
		t.Fatal("a small image was refused as too large")
	}
}

// TestMediaContentRelocateReopensThePicture: a rename or a folder move changes
// where the file lives, so the body reopens it at the new path. An empty or
// unchanged path is not a move and leaves the open picture alone.
func TestMediaContentRelocateReopensThePicture(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.png")
	second := filepath.Join(dir, "second.png")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, greyPNG(t, 8, 8), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	content, hasImage := NewMediaContent(first, nil, platform.NewLocalImageFiles(), PageOptions{}, MediaCallbacks{})
	if !hasImage {
		t.Fatal("the first picture did not open")
	}
	content.Relocate("")
	if content.Path() != first {
		t.Fatalf("an empty relocate changed the path to %q", content.Path())
	}
	content.Relocate(first)
	if content.Path() != first {
		t.Fatalf("relocating to the same path changed it to %q", content.Path())
	}
	content.Relocate(second)
	if content.Path() != second || !content.state.HasImage() {
		t.Fatalf("relocate to the new path left %q (image=%v)", content.Path(), content.state.HasImage())
	}
	waitMediaLoaded(t, content)
	content.Close()
	content.Relocate(first)
	if content.Path() != "" {
		t.Fatalf("a closed body reopened at %q", content.Path())
	}
}

// TestMediaContentKeepsAnUndecodableImageOpen pins the failure state a .heic
// shows: it is classified as an image, so the document opens and reports the
// decode failure the view paints instead of refusing or blanking the pane.
func TestMediaContentKeepsAnUndecodableImageOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.heic")
	if err := os.WriteFile(path, []byte("not a heic"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := make(chan struct{}, 1)
	content, _ := NewMediaContent(path, nil, platform.NewLocalImageFiles(), PageOptions{}, MediaCallbacks{
		OnImageLoad: func() {
			select {
			case loaded <- struct{}{}:
			default:
			}
		},
	})
	if content.IsClosed() {
		t.Fatal("the undecodable image closed its body")
	}
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("an undecodable image never reported its failure")
	}
	if content.state.HasImage() {
		t.Fatal("the failed image still reports a picture")
	}
	view := content.state.View()
	if view.Loading || view.Bitmap != nil || view.Path != path {
		t.Fatalf("failed view = %+v, want the undecodable state for %q", view, path)
	}
}

// TestMediaContentOpensAnImageAboveTheDocumentPixelLimit: a 16.8 MP source
// used to be refused by the synchronous document decoder. The page now loads
// it asynchronously at the column's device width, so it opens and keeps only
// the display plane instead of the source plane.
func TestMediaContentOpensAnImageAboveTheDocumentPixelLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panorama.png")
	if err := os.WriteFile(path, greyPNG(t, 4200, 4000), 0o600); err != nil {
		t.Fatal(err)
	}
	content, hasImage := NewMediaContent(path, nil, platform.NewLocalImageFiles(), PageOptions{}, MediaCallbacks{})
	if !hasImage {
		t.Fatal("the 16.8 MP image did not open")
	}
	waitMediaLoaded(t, content)
	if content.state.TooLarge() || !content.state.HasImage() {
		t.Fatalf("16.8 MP image failed: tooLarge=%v hasImage=%v", content.state.TooLarge(), content.state.HasImage())
	}
	bmp := content.state.Bitmap()
	if bmp == nil {
		t.Fatal("16.8 MP image decoded to no bitmap")
	}
	limit := images.DisplayWidthBucket(imagebitmap.TargetWidth(theme.PageColumn))
	if w, _ := ui.ImageSize(bmp); w <= 0 || int(w) > limit {
		t.Fatalf("decoded width = %.0f, want at most the page column's %d device pixels", w, limit)
	}
}

// TestMediaContentReportsATooLargeImage: a source above the display-width
// transient budget is a distinct state, not a missing file. The document stays
// open, the load finishes, and TooLarge is what the page paints.
func TestMediaContentReportsATooLargeImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.jpg")
	if err := os.WriteFile(path, jpegHeader(t, 12000, 9000), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := make(chan struct{}, 1)
	content, _ := NewMediaContent(path, nil, platform.NewLocalImageFiles(), PageOptions{}, MediaCallbacks{
		OnImageLoad: func() {
			select {
			case loaded <- struct{}{}:
			default:
			}
		},
	})
	select {
	case <-loaded:
	case <-time.After(15 * time.Second):
		t.Fatal("the too-large image never finished loading")
	}
	if !content.state.TooLarge() || content.state.HasImage() {
		t.Fatalf("too-large state: tooLarge=%v hasImage=%v", content.state.TooLarge(), content.state.HasImage())
	}
	view := content.state.View()
	if view.Loading || view.TooLarge != true || view.Bitmap != nil {
		t.Fatalf("too-large view = %+v, want the too-large state", view)
	}
}

// TestTheLoadCallbackLeavesLoading is the regression the image tab had: a body
// that never reports its finished decode stays on the loading label forever.
// The callback is the body's only request for a frame, so it must fire and the
// state must no longer be loading when it does.
func TestTheLoadCallbackLeavesLoading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "picture.png")
	if err := os.WriteFile(path, greyPNG(t, 48, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := make(chan struct{}, 1)
	content, hasImage := NewMediaContent(path, nil, platform.NewLocalImageFiles(), PageOptions{}, MediaCallbacks{
		OnImageLoad: func() {
			select {
			case loaded <- struct{}{}:
			default:
			}
		},
	})
	if !hasImage {
		t.Fatal("the picture did not open")
	}
	// The app's invalidate is a signal the page reads, so the frame after the
	// load callback remakes the body; the test bumps it the way the shell's
	// OnMain does.
	rev := ui.NewSignal(uint64(0))
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			rev.Get()
			content.Render()
		})
	}, 1000, 700)
	tester.Frame()
	select {
	case <-loaded:
	case <-time.After(15 * time.Second):
		t.Fatal("the body never reported its finished decode, so the page would stay on Loading")
	}
	// The callback must arrive after the pixels land, not before: a page that
	// repaints on a not-yet-loaded asset would show Loading one more frame.
	if !content.state.Loaded() {
		t.Fatal("the load callback fired before the picture was loaded")
	}
	view := content.state.View()
	if view.Loading || view.Bitmap == nil || view.TooLarge {
		t.Fatalf("the page has no picture after the load callback: loading=%v bitmap=%v tooLarge=%v",
			view.Loading, view.Bitmap != nil, view.TooLarge)
	}
	rev.Update(func(v uint64) uint64 { return v + 1 })
	tester.Frame()
	tester.Frame()
	if !tester.HasText(i18n.ImageOpenPreview()) {
		t.Fatalf("the page has no picture after the load callback: %s", tester.Texts())
	}
	if tester.HasText(i18n.ImageLoading()) {
		t.Fatal("the page still paints the loading label after the load callback")
	}
}

// TestMediaPagePaintsTheDecodeStates pins the three labels a failed decode can
// show, in the order the page resolves them.
func TestMediaPagePaintsTheDecodeStates(t *testing.T) {
	for _, tc := range []struct {
		name string
		view MediaView
		want string
	}{
		{"loading", MediaView{Path: "a.png", Loading: true}, i18n.ImageLoading()},
		{"too large", MediaView{Path: "a.png", TooLarge: true}, i18n.ImageTooLarge()},
		{"undecodable", MediaView{Path: "a.png"}, i18n.ImageDecodeFailed()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rendered := MediaView{Path: tc.view.Path, Bitmap: tc.view.Bitmap, Loading: tc.view.Loading, TooLarge: tc.view.TooLarge}
			tester := ui.NewTester(func() {
				ui.Dynamic(func() { renderMedia(rendered, PageOptions{}, MediaCallbacks{}) })
			}, 1000, 700)
			tester.Frame()
			tester.Frame()
			if !tester.HasText(tc.want) {
				t.Fatalf("the page shows %q, want %q", tester.Texts(), tc.want)
			}
		})
	}
}

func waitMediaLoaded(t *testing.T, content *MediaContent) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !content.state.Loaded() {
		if time.Now().After(deadline) {
			t.Fatal("the image document never finished loading")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// greyPNG is a large, highly compressible still: its dimensions are what the
// display-width policy reads, and Gray keeps the test's own pixel buffer small.
func greyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// jpegHeader is a JPEG with a valid SOF and no scan data: DecodeConfig reads
// the dimensions, and the decode budget refuses it before the pixel decoder.
func jpegHeader(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xd8})
	sof := make([]byte, 2+2+1+2+2+1+9)
	sof[0], sof[1] = 0xff, 0xc0
	binary.BigEndian.PutUint16(sof[2:], uint16(len(sof)-2))
	sof[4] = 8
	binary.BigEndian.PutUint16(sof[5:], uint16(h))
	binary.BigEndian.PutUint16(sof[7:], uint16(w))
	sof[9] = 3
	sof[10], sof[11], sof[12] = 1, 0x22, 0
	sof[13], sof[14], sof[15] = 2, 0x11, 1
	sof[16], sof[17], sof[18] = 3, 0x11, 1
	buf.Write(sof)
	buf.Write([]byte{0xff, 0xda, 0, 12, 3, 1, 0, 2, 0x11, 3, 0x11, 0, 63, 0})
	buf.Write([]byte{0xff, 0xd9})
	return buf.Bytes()
}
