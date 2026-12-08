package editor

import (
	"bytes"
	"fmt"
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
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/blockactions"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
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

	preview, ok := h.tt.Find(i18n.ImagePreviewTitle())
	if !ok {
		t.Fatalf("the preview action is missing; labels=%v", h.tt.Texts())
	}
	source, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the source action is missing; labels=%v", h.tt.Texts())
	}
	box := pictureWindowBox(h, hit)
	// Two 24 DIP squares, 8 DIPs in from the picture's top-right corner and 4
	// DIPs apart, right to left in the order the row is given.
	size := actionbutton.DefaultSize
	wantPreview := ui.Rect{X: box.X + box.W - 8 - size, Y: box.Y + 8, W: size, H: size}
	wantSource := ui.Rect{X: wantPreview.X - size - blockactions.Gap, Y: wantPreview.Y, W: size, H: size}
	if !rectNear(preview, wantPreview) {
		t.Fatalf("preview action = %+v, want %+v (picture %+v)", preview, wantPreview, box)
	}
	if !rectNear(source, wantSource) {
		t.Fatalf("source action = %+v, want %+v (picture %+v)", source, wantSource, box)
	}
}

// rectNear compares boxes the tester reports, which carry the zoom's float
// multiplication: 24 DIP can come back as 23.999996.
func rectNear(a, b ui.Rect) bool {
	const epsilon = .01
	near := func(x, y float32) bool { return math.Abs(float64(x-y)) < epsilon }
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.W, b.W) && near(a.H, b.H)
}

func TestImageActionButtonsPaintTheSharedToken(t *testing.T) {
	picture := color.RGBA{R: 90, G: 120, B: 150, A: 255}
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, picture))
	hoverPicture(h, hit)
	preview, ok := h.tt.Find(i18n.ImagePreviewTitle())
	if !ok {
		t.Fatal("the preview action is missing")
	}
	source, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatal("the source action is missing")
	}
	img := h.tt.Image()

	// The row sits on the picture, so its plate is the over-media plate: the
	// fixed black 62 % fill and white 92 % ink, not the paper blend a row on
	// the page would paint.
	want := ui.RGBA(0, 0, 0, actionbutton.MediaFillOpacity).Over(ui.RGB(picture.R, picture.G, picture.B))
	for _, tc := range []struct {
		name string
		rect ui.Rect
	}{{"preview", preview}, {"source", source}} {
		got := rgbaAt(img, int(tc.rect.X)+4, int(tc.rect.Y+tc.rect.H/2))
		if got != want {
			t.Fatalf("%s fill = %+v, want the media plate %+v over the picture", tc.name, got, want)
		}
		// Two DIPs in and two down, the rank's radius-6 squircle is still the
		// picture; a square would have filled that corner.
		corner := rgbaAt(img, int(math.Round(float64(tc.rect.X)))+1, int(math.Round(float64(tc.rect.Y)))+1)
		if corner.R >= 185 {
			t.Fatalf("%s corner = %+v, want the picture or its edge: the button is not the rank's round shape", tc.name, corner)
		}
	}

	// Each button carries its own lucide asset, not a text glyph: the icon's
	// own coverage is where the ink is.
	for _, tc := range []struct {
		name string
		icon *ui.SVG
		rect ui.Rect
	}{
		{"preview", icons.Fullscreen(), preview},
		{"source", icons.SourceMark(), source},
	} {
		extreme, inked, coverage := markInk(img, tc.rect, tc.icon, want)
		wantInk := ui.RGBA(255, 255, 255, actionbutton.MediaInkOpacity).Over(want)
		if abs8(extreme.R, wantInk.R) > 12 || abs8(extreme.G, wantInk.G) > 12 || abs8(extreme.B, wantInk.B) > 12 {
			t.Fatalf("%s: fullest glyph pixel = %+v, want the media ink %+v", tc.name, extreme, wantInk)
		}
		if inked < coverage/2 {
			t.Fatalf("%s: %d inked pixels, want at least half the asset's %d", tc.name, inked, coverage)
		}
	}
}

// markInk reads a mark's painted ink: the pixel furthest from the plate, how
// many pixels the mark inked, and how many the asset's own alpha covers. The
// furthest pixel is the full-coverage stroke, so comparing it with the token's
// ink proves the colour; the coverage count proves a glyph of the asset's size
// was drawn.
func markInk(img *image.RGBA, rect ui.Rect, asset *ui.SVG, fill ui.Color) (extreme ui.Color, inked, coverage int) {
	const glyph = actionbutton.IconSize
	icon := asset.Image(int(glyph), int(glyph), color.Black)
	for y := 0; y < int(glyph); y++ {
		for x := 0; x < int(glyph); x++ {
			if icon.RGBAAt(x, y).A >= 64 {
				coverage++
			}
		}
	}
	best := -1
	for dy := -1; dy <= int(rect.H)-int(glyph)+1; dy++ {
		for dx := -1; dx <= int(rect.W)-int(glyph)+1; dx++ {
			got := rgbaAt(img, int(rect.X)+dx, int(rect.Y)+dy)
			if d := abs8(got.R, fill.R) + abs8(got.G, fill.G) + abs8(got.B, fill.B); d > best {
				best, extreme = d, got
			}
		}
	}
	// Count the mark's own pixels: the ones far enough from the plate that a
	// rounded corner's antialiasing cannot account for them.
	for dy := -1; dy < int(rect.H)+1; dy++ {
		for dx := -1; dx < int(rect.W)+1; dx++ {
			got := rgbaAt(img, int(rect.X)+dx, int(rect.Y)+dy)
			if abs8(got.R, fill.R)+abs8(got.G, fill.G)+abs8(got.B, fill.B) > 90 {
				inked++
			}
		}
	}
	return extreme, inked, coverage
}

// TestImageActionPlateClearsTheInkFloorOverAWhitePicture is the audit's
// measured case: the old clear-glass chip over a bright photo left the glyph at
// fill 104 / ink 187 = 2.90:1 in dark. The over-media plate's fixed pair is
// sampled from the real render over a white picture and must clear 4.5:1 in
// both appearances — the white photographer's sky is the worst backdrop.
func TestImageActionPlateClearsTheInkFloorOverAWhitePicture(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) {
			h, hit := pictureHarness(t, "![white](flat.png)", flatPicture(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}))
			h.tt.SetDark(dark)
			h.frame()
			hoverPicture(h, hit)
			action, ok := h.tt.Find(i18n.ImagePreviewTitle())
			if !ok {
				t.Fatalf("the image action is missing; labels=%v", h.tt.Texts())
			}
			img := h.tt.Image()
			fill := rgbaAt(img, int(action.X)+4, int(action.Y+action.H/2))
			// The plate is black 62 % over the white picture: 97. The audited
			// pair was fill 104 / ink 187 (2.90:1) on the old glass.
			if fill.R < 94 || fill.R > 100 || fill.G != fill.R || fill.B != fill.R {
				t.Fatalf("plate fill over white = %+v, want the fixed black 62%% (97)", fill)
			}
			ink := ui.RGBA(255, 255, 255, actionbutton.MediaInkOpacity).Over(fill)
			ratio := contrastPair(ink, fill)
			if ratio < 4.5 {
				t.Fatalf("glyph contrast = %.2f:1 (fill %d, ink %d), want at least 4.5:1", ratio, fill.R, ink.R)
			}
			// The measured pair: 97 / 242 is 5.56:1.
			if ink.R < 238 || ink.R > 246 {
				t.Fatalf("composited ink = %d, want the plate's white 92%% over 97 (242)", ink.R)
			}
		})
	}
}

// contrastPair is the WCAG relative-luminance ratio of two opaque colours.
func contrastPair(a, b ui.Color) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relLuminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func TestImageHasNoAlignActionAndNoClickTurnsItLeft(t *testing.T) {
	picture := color.RGBA{R: 90, G: 120, B: 150, A: 255}
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, picture))
	hoverPicture(h, hit)

	if _, ok := h.tt.Find(i18n.ImagePreviewTitle()); !ok {
		t.Fatal("the preview action is missing")
	}
	source, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatal("the source action is missing")
	}
	// The row is exactly two actions: the slot a third would take, one gap and
	// one button left of the source, is still the picture.
	third := rgbaAt(h.tt.Image(), int(source.X-actionbutton.DefaultSize-blockactions.Gap+12), int(source.Y)+12)
	if third != ui.RGB(picture.R, picture.G, picture.B) {
		t.Fatalf("a third action is drawn left of the source action: %+v, want the picture", third)
	}

	// Where the old align chip was: a click there must leave the picture
	// centred. The position is the old geometry's, not a new button's.
	box := pictureWindowBox(h, hit)
	button := max(h.e.lk.size*1.4, 22)
	oldAlign := ui.Rect{X: box.X + box.W - button*2 - 4, Y: box.Y + 4, W: button, H: button}
	// The source action now owns the old chip's upper left; click the corner
	// of the old box that no control of the family reaches, so the check is
	// about the align gesture and not about a legitimate neighbour.
	click := ui.Point{X: oldAlign.X + oldAlign.W - 2, Y: oldAlign.Y + oldAlign.H - 2}
	before, ok := standaloneImageX(hit.leaf)
	if !ok {
		t.Fatal("the picture has no layout rectangle")
	}
	h.tt.ClickAt(click.X, click.Y)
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

	preview, ok := h.tt.Find(i18n.ImagePreviewTitle())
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

	source, ok := h.tt.Find(i18n.EditorSourceAction())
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

func abs8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
