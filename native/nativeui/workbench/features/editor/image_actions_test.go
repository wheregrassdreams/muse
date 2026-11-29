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
	"muse/locales"
	"muse/nativeui/workbench/framework/components/actionbutton"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/theme"
)

// flatPicture writes a 160×80 flat-colour PNG into a fresh folder and returns
// the folder, so a test can name the pixels it means: the picture shows this
// colour wherever the translucent button does not cover it.
func flatPicture(t *testing.T, c color.RGBA) string {
	t.Helper()
	dir := t.TempDir()
	bitmap := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			bitmap.Set(x, y, c)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, bitmap); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "flat.png"), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// pictureHarness opens src with the picture's folder as the base directory and
// returns the harness and the decoded picture's hit box.
func pictureHarness(t *testing.T, src, dir string) (*harness, imageHit) {
	t.Helper()
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, h.e.imageHits[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// hoverPicture puts the pointer in the middle of the picture and lets the frame
// that reads it build the action row.
func hoverPicture(h *harness, hit imageHit) {
	h.tt.Move(hit.box.X+hit.box.W/2, hit.box.Y+hit.box.H/2-h.e.scroll.Y)
	h.frame()
}

// pictureWindowBox is where the picture's box sits in the window: the document
// coordinates the paint pass records, moved by the element's origin and the
// scroll.
func pictureWindowBox(h *harness, hit imageHit) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + hit.box.X,
		Y: h.e.elemRect.Y - h.e.scroll.Y + hit.box.Y,
		W: hit.box.W,
		H: hit.box.H,
	}
}

func rgbaAt(img *image.RGBA, x, y int) ui.Color {
	c := img.RGBAAt(x, y)
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

func TestImageActionsSitInOneRightAlignedRow(t *testing.T) {
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, color.RGBA{R: 90, G: 120, B: 150, A: 255}))
	hoverPicture(h, hit)

	preview, ok := h.tt.Find(locales.ImagePreviewTitle())
	if !ok {
		t.Fatalf("the preview action is missing; labels=%v", h.tt.Texts())
	}
	source, ok := h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatalf("the source action is missing; labels=%v", h.tt.Texts())
	}
	box := pictureWindowBox(h, hit)
	// Two 30 DIP squares, 8 DIPs in from the picture's top-right corner and 6
	// DIPs apart, right to left in the order the row is given.
	wantPreview := ui.Rect{X: box.X + box.W - 8 - 30, Y: box.Y + 8, W: 30, H: 30}
	wantSource := ui.Rect{X: wantPreview.X - 30 - 6, Y: wantPreview.Y, W: 30, H: 30}
	if !rectNear(preview, wantPreview) {
		t.Fatalf("preview action = %+v, want %+v (picture %+v)", preview, wantPreview, box)
	}
	if !rectNear(source, wantSource) {
		t.Fatalf("source action = %+v, want %+v (picture %+v)", source, wantSource, box)
	}
}

// rectNear compares boxes the tester reports, which carry the zoom's float
// multiplication: 30 DIP can come back as 29.999996.
func rectNear(a, b ui.Rect) bool {
	const epsilon = .01
	near := func(x, y float32) bool { return math.Abs(float64(x-y)) < epsilon }
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.W, b.W) && near(a.H, b.H)
}

func TestImageActionButtonsPaintTheSharedToken(t *testing.T) {
	picture := color.RGBA{R: 90, G: 120, B: 150, A: 255}
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, picture))
	hoverPicture(h, hit)
	preview, ok := h.tt.Find(locales.ImagePreviewTitle())
	if !ok {
		t.Fatal("the preview action is missing")
	}
	source, ok := h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatal("the source action is missing")
	}
	img := h.tt.Image()

	// The row sits on the picture, so its fill is clear glass, not the paper
	// blend a row on the page would paint.
	paper := theme.Paper(false)
	blend := func(fg, bg uint8) uint8 {
		return uint8(float32(fg)*actionbutton.FillOpacity + float32(bg)*(1-actionbutton.FillOpacity) + .5)
	}
	plain := ui.RGB(blend(paper.R, picture.R), blend(paper.G, picture.G), blend(paper.B, picture.B))
	want := frostedFill(t, ui.RGB(picture.R, picture.G, picture.B), false, actionbutton.FrostClear)
	for _, tc := range []struct {
		name string
		rect ui.Rect
	}{{"preview", preview}, {"source", source}} {
		got := rgbaAt(img, int(tc.rect.X)+5, int(tc.rect.Y+tc.rect.H/2))
		if got == plain {
			t.Fatalf("%s fill = %+v, the plain paper blend: the row is not frosted", tc.name, got)
		}
		if got != want {
			t.Fatalf("%s fill = %+v, want the token's clear glass %+v", tc.name, got, want)
		}
		// Two DIPs in and two down, the token's radius-10 squircle is still
		// the picture; the old 5-radius chip had filled that corner.
		corner := rgbaAt(img, int(math.Round(float64(tc.rect.X)))+2, int(math.Round(float64(tc.rect.Y)))+2)
		if corner.R >= 185 {
			t.Fatalf("%s corner = %+v, want the picture or its edge: the button is not the token's round shape", tc.name, corner)
		}
	}

	// Each button carries its own lucide asset, not a text glyph: the icon's
	// own coverage is where the ink is.
	for _, tc := range []struct {
		name string
		id   string
		rect ui.Rect
	}{
		{"preview", "zoom-in", preview},
		{"source", "code-xml", source},
	} {
		matched, solid := iconInkMatch(img, tc.rect, tc.id)
		if solid == 0 {
			t.Fatalf("%s: the catalog icon %q has no coverage", tc.name, tc.id)
		}
		if matched*10 < solid*9 {
			t.Fatalf("%s: %d of %d solid icon pixels are inked, want at least 90%%", tc.name, matched, solid)
		}
	}
}

// iconInkMatch counts the solid pixels of icon id, drawn at the 16 DIP size the
// token uses, whose place inside rect is inked darker than the fill. A one-pixel
// shift either way is allowed, as the picture's fractional position can move the
// button's own origin.
func iconInkMatch(img *image.RGBA, rect ui.Rect, id string) (matched, solid int) {
	asset := icons.Fine(id).Image(16, 16, color.Black)
	left := int(math.Round(float64(rect.X))) + (30-16)/2
	top := int(math.Round(float64(rect.Y))) + (30-16)/2
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			m, s := 0, 0
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					if asset.RGBAAt(x, y).A < 200 {
						continue
					}
					s++
					if rgbaAt(img, left+x+dx, top+y+dy).R < 170 {
						m++
					}
				}
			}
			if m > matched {
				matched, solid = m, s
			}
		}
	}
	return matched, solid
}

func TestImageHasNoAlignActionAndNoClickTurnsItLeft(t *testing.T) {
	picture := color.RGBA{R: 90, G: 120, B: 150, A: 255}
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, picture))
	hoverPicture(h, hit)

	if _, ok := h.tt.Find(locales.ImagePreviewTitle()); !ok {
		t.Fatal("the preview action is missing")
	}
	source, ok := h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatal("the source action is missing")
	}
	// The row is exactly two actions: the slot a third would take, one gap and
	// one button left of the source, is still the picture.
	third := rgbaAt(h.tt.Image(), int(source.X)-30-6+15, int(source.Y)+15)
	if third != ui.RGB(picture.R, picture.G, picture.B) {
		t.Fatalf("a third action is drawn left of the source action: %+v, want the picture", third)
	}

	// Where the old align chip was: a click there must leave the picture
	// centred. The position is the old geometry's, not a new button's.
	box := pictureWindowBox(h, hit)
	button := max(h.e.lk.size*1.4, 22)
	oldAlign := ui.Rect{X: box.X + box.W - button*2 - 4, Y: box.Y + 4, W: button, H: button}
	before, ok := standaloneImageX(hit.leaf)
	if !ok {
		t.Fatal("the picture has no layout rectangle")
	}
	h.tt.ClickAt(oldAlign.X+oldAlign.W/2, oldAlign.Y+oldAlign.H/2)
	h.frame()
	h.frame()
	hit = h.e.imageHits[0]
	if !h.e.imageAlignCenter(hit.obj.imageSource.From) {
		t.Fatalf("a click where the align chip was left-aligned the picture: alignments=%v", h.e.imageAlignments)
	}
	if !hit.obj.alignCenter {
		t.Fatalf("the picture stopped being centred: source=%d alignments=%v", hit.obj.imageSource.From, h.e.imageAlignments)
	}
	after, ok := standaloneImageX(hit.leaf)
	if !ok || after != before {
		t.Fatalf("the picture moved: before %.1f after %.1f (ok=%v)", before, after, ok)
	}
}

func TestImageActionsRunThePreviewAndSource(t *testing.T) {
	const src = "before\n\n![sample](sample%20file.png)\n"
	dir := t.TempDir()
	var previewed string
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	opts.OnImagePreview = func(path string) { previewed = path }
	h.e.SetOptions(opts)
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the missing picture has no hit box")
	}
	hoverPicture(h, h.e.imageHits[0])

	preview, ok := h.tt.Find(locales.ImagePreviewTitle())
	if !ok {
		t.Fatal("the preview action is missing")
	}
	h.tt.ClickAt(preview.X+preview.W/2, preview.Y+preview.H/2)
	h.frame()
	if want := filepath.Join(dir, "sample file.png"); previewed != want {
		t.Fatalf("the preview action opened %q, want %q", previewed, want)
	}
	if h.e.Source() != src {
		t.Fatalf("previewing changed the source: %q", h.e.Source())
	}
	if !h.e.Focused() {
		t.Fatal("the preview action left the keyboard on the button")
	}

	source, ok := h.tt.Find(locales.EditorSourceAction())
	if !ok {
		t.Fatal("the source action is missing")
	}
	h.tt.ClickAt(source.X+source.W/2, source.Y+source.H/2)
	h.frame()
	h.frame()
	// The source action enters the block for its Markdown: the caret goes to
	// the line and types there (see picture_source_test.go).
	if n := h.e.leafAt(h.e.Caret()); n == nil || !h.e.pictureBlock(n) {
		t.Fatalf("the source action put the caret at %d, outside the picture block", h.e.Caret())
	}
	if !h.e.Focused() {
		t.Fatal("the source action left the keyboard on the button; the editor must keep it")
	}
	var revealed bool
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) && l.view != nil && strings.Contains(l.view.disp.text, "![sample](sample%20file.png)") {
			revealed = true
		}
	}
	if !revealed {
		t.Fatal("the source action did not reveal the picture's Markdown")
	}
	if h.e.Source() != src {
		t.Fatalf("revealing the source changed it: %q", h.e.Source())
	}
}

func TestInsertedAndOpenedImageIsCentred(t *testing.T) {
	dir := flatPicture(t, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	for _, tc := range []struct {
		name string
		open func(*harness)
	}{
		{"opened", func(h *harness) { h.e.SetSource("![flat](flat.png)") }},
		{"inserted", func(h *harness) { h.e.InsertImage("flat.png") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "")
			opts := h.e.Options()
			opts.BaseDir = dir
			h.e.SetOptions(opts)
			tc.open(h)
			deadline := time.Now().Add(5 * time.Second)
			for {
				h.frame()
				if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%s picture did not render; source=%q", tc.name, h.e.Source())
				}
				time.Sleep(2 * time.Millisecond)
			}
			hit := h.e.imageHits[0]
			if !hit.obj.block {
				t.Fatalf("%s picture is not a block: source=%q", tc.name, h.e.Source())
			}
			if !hit.obj.alignCenter || !h.e.imageAlignCenter(hit.obj.imageSource.From) {
				t.Fatalf("%s picture is not centred; alignments=%v", tc.name, h.e.imageAlignments)
			}
			wantX := h.e.colX + (h.e.colW-hit.box.W)/2
			if math.Abs(float64(hit.box.X-wantX)) > 1 {
				t.Fatalf("%s picture x = %.1f, want centred at %.1f (column %.1f, picture %.1f)", tc.name, hit.box.X, wantX, h.e.colW, hit.box.W)
			}
		})
	}
}
