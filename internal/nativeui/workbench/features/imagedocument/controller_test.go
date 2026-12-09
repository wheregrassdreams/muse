package imagedocument

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"

	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	hosting "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/hosting"
	"github.com/wheregrassdreams/tarn/platform"
)

type fakeHost struct {
	manager    *hosting.Manager
	content    hosting.Content
	placements []hosting.Placement
	openErr    error
}

func newFakeHost() *fakeHost { return &fakeHost{manager: hosting.NewManager(nil)} }

func (h *fakeHost) Open(content hosting.Content, placement hosting.Placement) (hosting.Handle, error) {
	h.placements = append(h.placements, placement)
	if h.openErr != nil {
		return hosting.Handle{}, h.openErr
	}
	h.content = content
	return h.manager.Open(content, placement)
}
func (h *fakeHost) Close(handle hosting.Handle) error   { return h.manager.Close(handle) }
func (h *fakeHost) Contains(handle hosting.Handle) bool { return h.manager.Contains(handle) }

func TestControllerOpensLocalImageThroughTypedPorts(t *testing.T) {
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

	host := newFakeHost()
	placement := hosting.Placement{Host: "main", Pane: "editor-1", Layer: hosting.PaneContent}
	selected, recorded := "", ""
	controller := NewController(Ports{
		Host:            host,
		Placement:       func() hosting.Placement { return placement },
		Files:           func() images.LocalFiles { return platform.NewLocalImageFiles() },
		OnSelectedPath:  func(path string) { selected = path },
		OnRecordHistory: func(path string) { recorded = path },
	})
	if err := controller.Open(path, true); err != nil {
		t.Fatal(err)
	}
	content, ok := host.content.(*Content)
	if !ok || content.IsClosed() || !content.state.HasImage() {
		t.Fatalf("hosted content = %T; closed=%v image=%v", host.content, !ok || content.IsClosed(), ok && content.state.HasImage())
	}
	if got := host.placements[len(host.placements)-1]; got != placement {
		t.Fatalf("placement = %+v, want %+v", got, placement)
	}
	if controller.Path() != path || selected != path || recorded != path {
		t.Fatalf("open path=%q selected=%q recorded=%q", controller.Path(), selected, recorded)
	}
}

func TestControllerOpenReplacesImageAndRecordsSelection(t *testing.T) {
	host := newFakeHost()
	placement := hosting.Placement{Host: "main", Pane: "right", Layer: hosting.PaneContent}
	selected, recorded, changed := "", "", 0
	decodeErrors := []string{}
	controller := NewController(Ports{
		Host:            host,
		Placement:       func() hosting.Placement { return placement },
		OnSelectedPath:  func(path string) { selected = path },
		OnRecordHistory: func(path string) { recorded = path },
		OnDecodeError:   func(path string) { decodeErrors = append(decodeErrors, path) },
		OnChanged:       func() { changed++ },
	})

	if err := controller.Open("first.png", true); err != nil {
		t.Fatal(err)
	}
	first := controller.Handle()
	if first.IsZero() || controller.Path() != "first.png" || selected != "first.png" || recorded != "first.png" {
		t.Fatalf("first open state: handle=%v path=%q selected=%q recorded=%q", first, controller.Path(), selected, recorded)
	}
	if got := host.placements[0]; got != placement {
		t.Fatalf("placement = %+v, want %+v", got, placement)
	}

	if err := controller.Open("second.png", false); err != nil {
		t.Fatal(err)
	}
	if host.Contains(first) || controller.Path() != "second.png" || selected != "second.png" {
		t.Fatalf("replacement state: oldOpen=%v path=%q selected=%q", host.Contains(first), controller.Path(), selected)
	}
	if recorded != "first.png" {
		t.Fatalf("record callback ran for record=false: %q", recorded)
	}
	if len(decodeErrors) != 2 || decodeErrors[0] != "first.png" || decodeErrors[1] != "second.png" {
		t.Fatalf("decode errors = %v", decodeErrors)
	}
	if changed < 2 {
		t.Fatalf("changed callback count = %d, want at least 2", changed)
	}

	second := controller.Handle()
	if err := host.Close(second); err != nil {
		t.Fatal(err)
	}
	if controller.IsOpen() || controller.Path() != "" || !controller.Handle().IsZero() {
		t.Fatalf("external close left controller open: path=%q", controller.Path())
	}
}

func TestControllerCloseIsIdempotent(t *testing.T) {
	host := newFakeHost()
	controller := NewController(Ports{Host: host, Placement: func() hosting.Placement {
		return hosting.Placement{Host: "main", Pane: "left", Layer: hosting.PaneContent}
	}})
	if err := controller.Open("image.png", false); err != nil {
		t.Fatal(err)
	}
	controller.Close()
	controller.Close()
	if controller.IsOpen() || controller.Path() != "" {
		t.Fatalf("close did not clear controller: path=%q", controller.Path())
	}
}

func TestControllerReportsHostErrors(t *testing.T) {
	host := newFakeHost()
	host.openErr = errors.New("host failed")
	var noticed error
	controller := NewController(Ports{
		Host: host,
		Placement: func() hosting.Placement {
			return hosting.Placement{Host: "main", Pane: "left", Layer: hosting.PaneContent}
		},
		OnNotice: func(err error) { noticed = err },
	})
	if err := controller.Open("image.png", true); !errors.Is(err, host.openErr) {
		t.Fatalf("Open error = %v, want %v", err, host.openErr)
	}
	if !errors.Is(noticed, host.openErr) || controller.IsOpen() {
		t.Fatalf("notice=%v open=%v", noticed, controller.IsOpen())
	}
}

func TestControllerIgnoresEmptyPath(t *testing.T) {
	host := newFakeHost()
	controller := NewController(Ports{Host: host, Placement: func() hosting.Placement {
		return hosting.Placement{Host: "main", Pane: "left", Layer: hosting.PaneContent}
	}})
	if err := controller.Open("image.png", false); err != nil {
		t.Fatal(err)
	}
	current := controller.Handle()
	if err := controller.Open("", true); err != nil {
		t.Fatal(err)
	}
	if controller.Handle() != current {
		t.Fatal("empty path replaced current image")
	}
}

// TestControllerKeepsAnUndecodableImageOpen pins the failure state a .heic
// shows: it is classified as an image, so the document opens and reports the
// decode error the view paints instead of refusing or blanking the pane. The
// read and decode are asynchronous now, so the assertion waits for the load
// to finish and for the controller to report it.
func TestControllerKeepsAnUndecodableImageOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.heic")
	if err := os.WriteFile(path, []byte("not a heic"), 0o644); err != nil {
		t.Fatal(err)
	}
	host := newFakeHost()
	decodeErrors := make(chan string, 1)
	controller := NewController(Ports{
		Host: host,
		Placement: func() hosting.Placement {
			return hosting.Placement{Host: "main", Pane: "editor-1", Layer: hosting.PaneContent}
		},
		Files:         func() images.LocalFiles { return platform.NewLocalImageFiles() },
		OnDecodeError: func(path string) { decodeErrors <- path },
	})
	if err := controller.Open(path, true); err != nil {
		t.Fatal(err)
	}
	content, ok := host.content.(*Content)
	if !ok || content.IsClosed() {
		t.Fatalf("hosted content = %T; closed=%v", host.content, ok && content.IsClosed())
	}
	select {
	case got := <-decodeErrors:
		if got != path {
			t.Fatalf("decode error path = %q, want %q", got, path)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an undecodable image never reported its failure")
	}
	if content.state.HasImage() {
		t.Fatal("the failed image still reports a picture")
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

func waitImageLoaded(t *testing.T, content *Content) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !content.state.Loaded() {
		if time.Now().After(deadline) {
			t.Fatal("the image document never finished loading")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestControllerOpensAnImageAboveTheDocumentPixelLimit: a 16.8 MP source used
// to be refused by the synchronous document decoder. The page now loads it
// asynchronously at the column's device width, so it opens and keeps only the
// display plane instead of the source plane.
func TestControllerOpensAnImageAboveTheDocumentPixelLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panorama.png")
	if err := os.WriteFile(path, greyPNG(t, 4200, 4000), 0o600); err != nil {
		t.Fatal(err)
	}
	host := newFakeHost()
	controller := NewController(Ports{
		Host: host,
		Placement: func() hosting.Placement {
			return hosting.Placement{Host: "main", Pane: "editor-1", Layer: hosting.PaneContent}
		},
		Files: func() images.LocalFiles { return platform.NewLocalImageFiles() },
	})
	if err := controller.Open(path, true); err != nil {
		t.Fatal(err)
	}
	content, ok := host.content.(*Content)
	if !ok {
		t.Fatalf("hosted content = %T", host.content)
	}
	waitImageLoaded(t, content)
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

// TestControllerReportsATooLargeImage: a source above the display-width
// transient budget is a distinct state, not a missing file. The document
// stays open, the load finishes, and TooLarge is what the page paints.
func TestControllerReportsATooLargeImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.jpg")
	if err := os.WriteFile(path, jpegHeader(t, 12000, 9000), 0o600); err != nil {
		t.Fatal(err)
	}
	host := newFakeHost()
	decodeErrors := make(chan string, 1)
	controller := NewController(Ports{
		Host: host,
		Placement: func() hosting.Placement {
			return hosting.Placement{Host: "main", Pane: "editor-1", Layer: hosting.PaneContent}
		},
		Files:         func() images.LocalFiles { return platform.NewLocalImageFiles() },
		OnDecodeError: func(path string) { decodeErrors <- path },
	})
	if err := controller.Open(path, true); err != nil {
		t.Fatal(err)
	}
	content, ok := host.content.(*Content)
	if !ok {
		t.Fatalf("hosted content = %T", host.content)
	}
	waitImageLoaded(t, content)
	if !content.state.TooLarge() || content.state.HasImage() {
		t.Fatalf("too-large state: tooLarge=%v hasImage=%v", content.state.TooLarge(), content.state.HasImage())
	}
	select {
	case got := <-decodeErrors:
		t.Fatalf("a too-large image was reported as a decode error: %q", got)
	default:
	}
}
