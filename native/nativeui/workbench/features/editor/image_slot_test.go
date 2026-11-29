package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"muse/theme"
)

// writePicture writes a flat-colour PNG of the given size and returns its
// folder and file name.
func writePicture(t *testing.T, w, h int, c color.RGBA) (dir, name string) {
	t.Helper()
	dir = t.TempDir()
	name = "picture.png"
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
	if err := os.WriteFile(filepath.Join(dir, name), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, name
}

// pictureBlockHarness opens a document whose only picture is w×h and waits for
// it to be painted.
func pictureBlockHarness(t *testing.T, w, height int) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, w, height, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	src := "before\n\n![](" + name + ")\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![]")
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// screenBox moves a document-coordinate box into the window, as a reader sees
// it.
func screenBox(h *harness, r ui.Rect) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + r.X,
		Y: h.e.elemRect.Y - h.e.scroll.Y + r.Y,
		W: r.W,
		H: r.H,
	}
}

func TestPictureSlotTakesTheColumnAndCentresThePicture(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80)
	leaf := h.e.leafAt(imageAt)
	_, slot, picture, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	if math.Abs(float64(slot.W-h.e.colW)) > .01 || math.Abs(float64(slot.X-h.e.colX)) > .01 {
		t.Fatalf("slot = %+v, want the text column %v..%v", slot, h.e.colX, h.e.colX+h.e.colW)
	}
	hit := h.e.imageHits[0]
	if math.Abs(float64(slot.H-hit.box.H)) > .01 {
		t.Fatalf("slot height = %.1f, want the picture's %.1f", slot.H, hit.box.H)
	}
	if math.Abs(float64(picture.W-hit.box.W)) > .01 {
		t.Fatalf("picture width = %.1f, want the painted %.1f", picture.W, hit.box.W)
	}
	wantX := slot.X + (slot.W-picture.W)/2
	if math.Abs(float64(picture.X-wantX)) > .01 {
		t.Fatalf("picture x = %.1f, want centred at %.1f (slot %+v, picture %+v)", picture.X, wantX, slot, picture)
	}
	if picture.X < slot.X {
		t.Fatalf("picture x = %.1f starts left of its slot %.1f", picture.X, slot.X)
	}

	// The slot's surface shows beside the narrow picture, and the picture is
	// actually painted where the geometry says it is.
	slotScreen := screenBox(h, slot)
	got := rgbaAt(h.tt.Image(), int(slotScreen.X)+6, int(slotScreen.Y+slotScreen.H/2))
	if got != theme.Slot(false) {
		t.Fatalf("slot surface = %+v, want %+v", got, theme.Slot(false))
	}
	pictureScreen := screenBox(h, picture)
	if pictureScreen.X <= slotScreen.X+6 {
		t.Fatalf("picture is painted flush at the slot edge: picture %+v slot %+v", pictureScreen, slotScreen)
	}
	if ink := rgbaAt(h.tt.Image(), int(pictureScreen.X)+2, int(pictureScreen.Y+pictureScreen.H/2)); ink != ui.RGB(90, 120, 150) {
		t.Fatalf("picture ink = %+v at its centred box %+v", ink, pictureScreen)
	}
}

func TestPictureSlotIsDrawnForAMissingPicture(t *testing.T) {
	h := newHarness(t, "before\n\n![gone](gone.png)\n\nafter")
	opts := h.e.Options()
	opts.BaseDir = t.TempDir()
	h.e.SetOptions(opts)
	h.frame()
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the missing picture has no box")
	}
	leaf := h.e.leafAt(strings.Index(h.e.Source(), "!["))
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("a missing picture has no slot")
	}
	hit := h.e.imageHits[0]
	if math.Abs(float64(slot.H-hit.box.H)) > .01 {
		t.Fatalf("missing picture slot height = %.1f, want %.1f", slot.H, hit.box.H)
	}
	screen := screenBox(h, slot)
	// The placeholder's text sits in the middle; the slot shows above it now
	// that the placeholder does not paint a second panel over the slot.
	got := rgbaAt(h.tt.Image(), int(screen.X+screen.W/2), int(screen.Y)+2)
	if got != theme.Slot(false) {
		t.Fatalf("missing picture slot = %+v, want %+v", got, theme.Slot(false))
	}
}

func TestWidePictureFillsTheSlotWidth(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 2000, 500)
	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the wide picture has no slot")
	}
	if math.Abs(float64(picture.W-slot.W)) > .01 {
		t.Fatalf("wide picture = %.1f, slot = %.1f: the picture should fill the column", picture.W, slot.W)
	}
	if math.Abs(float64(picture.X-slot.X)) > .01 {
		t.Fatalf("wide picture x = %.1f, want the slot's left edge %.1f", picture.X, slot.X)
	}
	wantH := slot.W * 500 / 2000
	if math.Abs(float64(picture.H-wantH)) > .5 || math.Abs(float64(slot.H-picture.H)) > .01 {
		t.Fatalf("wide picture height = %.1f slot height = %.1f, want the picture's height at the slot width %.1f",
			picture.H, slot.H, wantH)
	}
}
