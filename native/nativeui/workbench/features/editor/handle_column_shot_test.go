package editor

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestHandleColumnShots renders the one column at two device pixels per DIP:
// the document at rest, one hover per block type, a composite that puts all
// five handles on the column's guide line, and a close-up of a heading whose
// fold and handle are both showing. It is inert without HANDLE_COLUMN_SHOTS.
func TestHandleColumnShots(t *testing.T) {
	dir := os.Getenv("HANDLE_COLUMN_SHOTS")
	if dir == "" {
		t.Skip("HANDLE_COLUMN_SHOTS is unset; the handle-column shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const scale = 2
	src, at := handleColumnDoc()
	h := newDropHarness(t, src, Options{FontSize: 16})
	h.tt.SetScale(scale)
	h.tt.Frame()
	h.tt.Frame()

	column := h.e.gutterColumn()
	if column.X < 0 {
		t.Fatalf("fixture has no handle column: %+v", column)
	}
	base := cloneRGBA(h.tt.Image())
	var headingFrame *image.RGBA
	var foldRect, handleRect ui.Rect
	handles := map[string]ui.Rect{}
	for _, name := range []string{"heading", "paragraph", "list", "table", "code"} {
		off := at[name]
		pointer := off
		if name == "code" {
			// A fence's own opening line has no caret geometry; hover its
			// first code line, the block's face.
			pointer = at["codeText"]
		}
		x, y := h.point(pointer)
		h.tt.Move(x, y)
		h.tt.Frame()
		h.tt.Frame()
		l := h.e.blockLeafAt(off)
		if l == nil {
			t.Fatalf("%s: no block at %d", name, off)
		}
		r, ok := h.e.blockGripRect(l)
		if !ok {
			t.Fatalf("%s: no handle", name)
		}
		if r.X != column.X {
			t.Fatalf("%s: handle x = %v, want the column at %v", name, r.X, column.X)
		}
		handles[name] = r
		img := h.tt.Image()
		box := windowRect(h, r)
		copyPixels(base, img, pixels(box, scale))
		if name == "heading" {
			headingFrame = cloneRGBA(img)
			handleRect = box
			fx, fy, fw, _, ok := foldBox(h)
			if !ok {
				t.Fatal("heading: no fold control")
			}
			foldRect = ui.Rect{X: fx, Y: fy, W: fw, H: fw}
			copyPixels(base, img, pixels(foldRect, scale))
		}
		if err := savePNG(filepath.Join(dir, "hover-"+name+"-2x.png"), img); err != nil {
			t.Fatal(err)
		}
		// The hovered block's handle ink must sit inside its own box, and all
		// blocks must read the same x.
		if got := (r.X + r.W/2); math.Abs(float64(got-(column.X+blockGripW/2))) > 0.001 {
			t.Fatalf("%s: handle centre x = %v, want the column centre", name, got)
		}
	}
	if headingFrame == nil {
		t.Fatal("no heading frame")
	}
	// Both controls show together on the heading: the fold inside, the handle
	// outside, one fixed gap between their boxes and no touching.
	if handleRect.X+handleRect.W >= foldRect.X {
		t.Fatalf("handle %+v touches fold %+v", handleRect, foldRect)
	}
	// A guide at the handle column's centre makes the one line visible.
	guideX := int(math.Round(float64((h.e.elemRect.X + column.X + blockGripW/2) * scale)))
	for y := base.Bounds().Min.Y; y < base.Bounds().Max.Y; y++ {
		for dx := 0; dx < 2; dx++ {
			if x := guideX + dx; x >= base.Bounds().Min.X && x < base.Bounds().Max.X {
				base.SetRGBA(x, y, color.RGBA{R: 0x2e, G: 0xcc, B: 0x71, A: 0xff})
			}
		}
	}
	if err := savePNG(filepath.Join(dir, "handles-one-line-2x.png"), base); err != nil {
		t.Fatal(err)
	}
	// The same pixels narrowed to the handle's slot alone: all five handles,
	// with the guide through their centre. The close-up below shows the fold
	// beside the handle; keeping this crop to the handle excludes the table's
	// own row handles, which are block-specific chrome inside the table.
	strip := ui.Rect{
		X: column.X - 2, Y: 0,
		W: blockGripW + 4, H: float32(base.Bounds().Dy()) / scale,
	}
	if err := savePNG(filepath.Join(dir, "handles-column-strip-2x.png"), crop(base, pixels(strip, scale))); err != nil {
		t.Fatal(err)
	}
	// Close up on the heading's two slots: the fold and the handle, with the
	// gap between them, at two device pixels per DIP.
	zoom := ui.Rect{
		X: min(foldRect.X, handleRect.X) - 14,
		Y: min(foldRect.Y, handleRect.Y) - 14,
		W: foldRect.X + foldRect.W - min(foldRect.X, handleRect.X) + 28,
		H: max(foldRect.Y+foldRect.H, handleRect.Y+handleRect.H) - min(foldRect.Y, handleRect.Y) + 28,
	}
	if err := savePNG(filepath.Join(dir, "fold-handle-close-2x.png"), crop(headingFrame, pixels(zoom, scale))); err != nil {
		t.Fatal(err)
	}
	t.Logf("column x=%.1f width=%.1f gap=%.1f; handle slot x=%.1f..%.1f; fold slot x=%.1f..%.1f (DIP)",
		column.X, column.W, column.Gap,
		handles["heading"].X, handles["heading"].X+handles["heading"].W,
		foldRect.X, foldRect.X+foldRect.W)
}

// windowRect puts a document rect in the window, the scroll applied.
func windowRect(h *dropHarness, r ui.Rect) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + r.X,
		Y: h.e.elemRect.Y + r.Y - h.e.scroll.Y,
		W: r.W, H: r.H,
	}
}

// foldBox is the heading's fold box in window DIPs.
func foldBox(h *dropHarness) (x, y, size float32, centre ui.Point, ok bool) {
	l := h.e.blockLeafAt(0)
	if l == nil {
		return 0, 0, 0, ui.Point{}, false
	}
	fx, fy, fw, ok := h.e.foldChevronRect(l)
	if !ok {
		return 0, 0, 0, ui.Point{}, false
	}
	return h.e.elemRect.X + fx, h.e.elemRect.Y + fy - h.e.scroll.Y, fw, ui.Point{}, true
}

// pixels turns a window-DIP box into device pixels at scale.
func pixels(r ui.Rect, scale int) image.Rectangle {
	return image.Rect(
		int(math.Round(float64(r.X*float32(scale)))),
		int(math.Round(float64(r.Y*float32(scale)))),
		int(math.Round(float64((r.X+r.W)*float32(scale)))),
		int(math.Round(float64((r.Y+r.H)*float32(scale)))),
	)
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

func copyPixels(dst, src *image.RGBA, r image.Rectangle) {
	r = r.Intersect(dst.Bounds()).Intersect(src.Bounds())
	if r.Empty() {
		return
	}
	draw.Draw(dst, r, src, r.Min, draw.Src)
}

func crop(src *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Intersect(src.Bounds())
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), src, r.Min, draw.Src)
	return out
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
