package editor

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"github.com/wheregrassdreams/tarn/markdown/images"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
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
	h.tt.MoveTo(ui.Point{X: hit.box.X + hit.box.W/2, Y: hit.box.Y + hit.box.H/2 - h.e.scroll.Y()})
	h.frame()
}

// pictureWindowBox is where the picture's box sits in the window: the document
// coordinates the paint pass records, moved by the element's origin and the
// scroll.
func pictureWindowBox(h *harness, hit imageHit) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + hit.box.X,
		Y: h.e.elemRect.Y - h.e.scroll.Y() + hit.box.Y,
		W: hit.box.W,
		H: hit.box.H,
	}
}

func rgbaAt(img *image.RGBA, x, y int) style.Color {
	c := img.RGBAAt(x, y)
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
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
	want := style.RGBA(0, 0, 0, actionbutton.MediaFillOpacity).Over(style.RGB(picture.R, picture.G, picture.B))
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
		wantInk := style.RGBA(255, 255, 255, actionbutton.MediaInkOpacity).Over(want)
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
func markInk(img *image.RGBA, rect ui.Rect, asset *ui.SVG, fill style.Color) (extreme style.Color, inked, coverage int) {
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
			ink := style.RGBA(255, 255, 255, actionbutton.MediaInkOpacity).Over(fill)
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
func contrastPair(a, b style.Color) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relLuminance(c style.Color) float64 {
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
	if third != style.RGB(picture.R, picture.G, picture.B) {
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
	h.tt.ClickAt(ui.Point{X: click.X, Y: click.Y})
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
	h.tt.ClickAt(ui.Point{X: preview.X + preview.W/2, Y: preview.Y + preview.H/2})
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
	h.tt.ClickAt(ui.Point{X: source.X + source.W/2, Y: source.Y + source.H/2})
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

// TestTwoPlacementsOfAPictureShareOneBitmap: the same picture shown twice on a
// page is one decoded asset and one renderer bitmap, so opening the page uploads
// one texture, not one per placement. A layout rebuild after a load or a GC must
// reuse that bitmap too.
func TestTwoPlacementsOfAPictureShareOneBitmap(t *testing.T) {
	dir, name := writePicture(t, 160, 80, pictureInk)
	src := "![first](" + name + ")\n\n![second](" + name + ")\n"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)

	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) >= 2 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil &&
			h.e.imageHits[1].obj != nil && h.e.imageHits[1].obj.bmp != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the two pictures did not paint: hits=%d", len(h.e.imageHits))
		}
		time.Sleep(2 * time.Millisecond)
	}
	first, second := h.e.imageHits[0].obj, h.e.imageHits[1].obj
	if first.asset == nil || first.asset != second.asset {
		t.Fatal("the two placements decoded two assets")
	}
	if first.bmp != second.bmp {
		t.Fatal("the two placements built two renderer bitmaps")
	}
	bitmap := first.bmp

	// A view rebuilt after the picture landed, and a collected adapter, must
	// still draw the texture that is already on screen.
	runtime.GC()
	h.frame()
	again := h.e.imageHits[0].obj
	if again == nil || again.bmp != bitmap {
		t.Fatal("a rebuilt view built a second bitmap for the same picture")
	}
}

// The image resize handle is one L: two arms of the same length, joined by a
// rounded elbow, a little inside the image's lower-right corner. Two rectangles
// butted together leave a notch at the joint, which the pixels here refuse.
func TestTheImageResizeGripIsOneRoundedL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flat.png")
	page := color.RGBA{R: 120, G: 120, B: 120, A: 255}
	flat := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			flat.Set(x, y, page)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, flat); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, "![flat](flat.png)")
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	// The bitmap arrives asynchronously, and the image's box follows its
	// decoded size: the mark is only in the place this test measures once the
	// picture is in.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil || h.e.imageHits[0].obj.bmp == nil {
		t.Fatal("the fixture's image did not render")
	}
	h.tt.MoveTo(ui.Point{X: h.e.imageHits[0].box.X + h.e.imageHits[0].box.W/2, Y: h.e.imageHits[0].box.Y + h.e.imageHits[0].box.H/2})
	h.frame()
	if len(h.e.imageHits) == 0 {
		t.Fatal("the hovered image is not drawn")
	}

	// The mark's centreline: ten DIP in from the corner of the grip's box, its
	// own half thickness in from the mark's outer edge.
	const (
		arm   = 10
		inset = 6
		bend  = 4
	)
	grip := media.GripRect(h.e.imageHits[0].box, h.e.lk.size)
	x := float64(h.e.elemRect.X + grip.X + grip.W - inset - 1)
	y := float64(h.e.elemRect.Y + grip.Y - h.e.scroll.Y() + grip.H - inset - 1)
	img := h.tt.Image()
	inked := func(px, py int) bool {
		c := img.RGBAAt(px, py)
		return absInt(int(c.R)-int(page.R))+absInt(int(c.G)-int(page.G))+absInt(int(c.B)-int(page.B)) > 12
	}
	nearInk := func(px, py float64) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if inked(int(math.Round(px))+dx, int(math.Round(py))+dy) {
					return true
				}
			}
		}
		return false
	}

	// The bracket is continuous: every point of the path the mark is drawn as
	// has ink, the elbow's included.
	samples := make([][2]float64, 0, 64)
	for sy := y - arm; sy <= y-bend; sy += .5 {
		samples = append(samples, [2]float64{x, sy})
	}
	for i := 0; i <= 12; i++ {
		a := float64(i) * math.Pi / 24
		samples = append(samples, [2]float64{x - bend + bend*math.Cos(a), y - bend + bend*math.Sin(a)})
	}
	for sx := x - bend; sx >= x-arm; sx -= .5 {
		samples = append(samples, [2]float64{sx, y})
	}
	for _, s := range samples {
		if !nearInk(s[0], s[1]) {
			t.Fatalf("the mark has no ink at %.1f,%.1f: the bracket is not continuous", s[0], s[1])
		}
	}

	// The two arm midpoints and the elbow are inked; the corner's inside, where
	// a gap or a notch would show, is not.
	if !inked(int(x), int(y-arm/2)) {
		t.Fatalf("the vertical arm has no ink at %d,%d", int(x), int(y-arm/2))
	}
	if !inked(int(x-arm/2), int(y)) {
		t.Fatalf("the horizontal arm has no ink at %d,%d", int(x-arm/2), int(y))
	}
	if !nearInk(x-bend+bend*0.707, y-bend+bend*0.707) {
		t.Fatal("the elbow is not inked")
	}
	if inked(int(x-bend), int(y-bend)) {
		t.Fatalf("the inside of the corner is inked at %d,%d: the elbow is not rounded", int(x-bend), int(y-bend))
	}
	// The outermost corner is empty for the same reason: a rounded corner never
	// reaches the box two square arms would meet in.
	if inked(int(x), int(y)) {
		t.Fatalf("the mark's corner is inked at %d,%d: it is square, not rounded", int(x), int(y))
	}

	// The arms are the same length within one DIP, so the mark reads as one
	// bracket and not as two ticks.
	top, left := math.MaxInt, math.MaxInt
	for py := int(y) - 2*arm; py <= int(y); py++ {
		for px := int(x) - 2; px <= int(x); px++ {
			if inked(px, py) {
				top = min(top, py)
			}
		}
	}
	for px := int(x) - 2*arm; px <= int(x); px++ {
		for py := int(y) - 2; py <= int(y); py++ {
			if inked(px, py) {
				left = min(left, px)
			}
		}
	}
	up, across := float64(y)-float64(top), float64(x)-float64(left)
	if math.Abs(up-across) > 1 {
		t.Fatalf("the arms are %.1f and %.1f DIP long, want one length", up, across)
	}
	if up < arm || across < arm {
		t.Fatalf("the arms are %.1f and %.1f DIP long, want about %d", up, across, arm)
	}
}

// gatedFiles holds every read until the test opens the gate, so the page can
// be painted in the state a slow disk or a busy decode queue leaves it in.
type gatedFiles struct {
	gate chan struct{}
}

func (g gatedFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (g gatedFiles) ReadFile(path string) ([]byte, error) {
	<-g.gate
	return os.ReadFile(path)
}
func (g gatedFiles) EvalSymlinks(path string) (string, error) { return filepath.EvalSymlinks(path) }

// TestAPendingPictureShowsASkeletonInItsBox: while a picture loads, its block
// keeps room for it and draws the quiet skeleton the previews draw, with the
// loading label, instead of an empty line. The box itself settles from the
// source's header as soon as it arrives (see
// TestLayoutStabilityPictureBoxIgnoresBitmap); this test holds that header back
// too, so it only pins the loading state's paint.
func TestAPendingPictureShowsASkeletonInItsBox(t *testing.T) {
	dir, name := writePicture(t, 300, 200, pictureInk)
	src := "before\n\n![](" + name + ")\n\nafter"
	h := newHarness(t, src)
	gate := make(chan struct{})
	opts := h.e.Options()
	opts.BaseDir, opts.ImageLocalFiles = dir, gatedFiles{gate: gate}
	h.e.SetOptions(opts)
	h.frame()

	if len(h.e.imageHits) == 0 {
		t.Fatal("the loading picture has no box")
	}
	hit := h.e.imageHits[0]
	if hit.obj == nil || hit.obj.asset == nil || hit.obj.asset.Loaded() || hit.obj.bmp != nil {
		t.Fatalf("the picture is not in its loading state: asset=%v bitmap=%v", hit.obj != nil && hit.obj.asset != nil, hit.obj != nil && hit.obj.bmp != nil)
	}
	if hit.box.W <= 0 || hit.box.H <= 0 {
		t.Fatalf("the loading picture reserved no layout: %+v", hit.box)
	}

	// Four points inside the rounded box, clear of the centred label: they
	// are one skeleton fill, and it is not the slot's own paper.
	img := h.tt.Image()
	at := func(dx, dy float32) (uint32, uint32, uint32) {
		x, y := int(h.e.elemRect.X+hit.box.X+dx), int(h.e.elemRect.Y+hit.box.Y+dy)
		r, g, b, _ := img.RGBAAt(x, y).RGBA()
		return r, g, b
	}
	r0, g0, b0 := at(hit.box.W-20, 4)
	for _, p := range [][2]float32{{20, 4}, {20, hit.box.H - 4}, {hit.box.W - 20, hit.box.H - 4}} {
		r, g, b := at(p[0], p[1])
		if r != r0 || g != g0 || b != b0 {
			t.Fatalf("the loading box is not one skeleton fill: (%d,%d,%d) vs (%d,%d,%d)", r, g, b, r0, g0, b0)
		}
	}
	// The picture replaces the skeleton when it lands.
	close(gate)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture never arrived")
		}
		time.Sleep(2 * time.Millisecond)
	}
	after := h.e.imageHits[0].obj
	if after == nil || after.bmp == nil {
		t.Fatal("the picture did not replace its loading state")
	}
	if after.w <= 0 || after.h <= 0 {
		t.Fatalf("the landed picture has no box: %.1fx%.1f", after.w, after.h)
	}
	// The picture itself, not the skeleton, is on screen now.
	if _, ok := inkBounds(h.tt.Image(), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); !ok {
		t.Fatal("the loaded picture is not painted")
	}
}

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
func pictureColor(h *harness, hit imageHit, fx, fy float32) style.Color {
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
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, style.RGB(pictureInk.R, pictureInk.G, pictureInk.B), 2) {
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
	if !nearColor(got, style.RGB(pictureInk.R, pictureInk.G, pictureInk.B), 2) {
		t.Fatalf("a pending replacement painted %v at the box centre; want the last picture's ink %v, not the skeleton", got, pictureInk)
	}
	if nearColor(got, style.RGB(233, 233, 233), 4) {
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
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, style.RGB(pictureInk.R, pictureInk.G, pictureInk.B), 2) {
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
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, style.RGB(oldInk.R, oldInk.G, oldInk.B), 2) {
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
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, style.RGB(oldInk.R, oldInk.G, oldInk.B), 2) {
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
	if got := pictureColor(h, hit, .5, .5); !nearColor(got, style.RGB(newInk.R, newInk.G, newInk.B), 2) {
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

// TestPictureKeepsItsDecodedAssetAcrossColumnResize: a page decodes a picture
// for its maximum column, not for the column this frame happens to have. The
// box still follows the column, but narrowing the pane must not replace the
// decoded asset: keyed to the live column, every 32 DIP of width crossed a
// 64-device-pixel decode bucket and swapped the picture for an undecoded one,
// painting its skeleton for the length of a decode while the box never moved.
func TestPictureKeepsItsDecodedAssetAcrossColumnResize(t *testing.T) {
	dir, name := writePicture(t, 1600, 1200, pictureInk)
	src := "before\n\n![](" + name + ")\n\nafter the picture, a paragraph long enough to read as the next block"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir = dir
	h.e.SetOptions(opts)
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
	asset := h.e.imageHits[0].obj.asset
	if asset == nil {
		t.Fatal("the picture has no asset")
	}

	// Every width inside the page column derives a different column, and the
	// first five cross a decode bucket at the old per-column policy.
	check := func(width int) {
		t.Helper()
		if len(h.e.imageHits) == 0 || h.e.imageHits[0].obj == nil {
			t.Fatalf("width %d: the picture is not painted", width)
		}
		obj := h.e.imageHits[0].obj
		if obj.asset != asset {
			t.Fatalf("width %d: the picture decoded a new asset instead of reusing the page's", width)
		}
		if obj.bmp == nil {
			t.Fatalf("width %d: the picture fell back to its loading skeleton", width)
		}
		if obj.w <= 0 || obj.h <= 0 {
			t.Fatalf("width %d: the picture's box is %.1fx%.1f", width, obj.w, obj.h)
		}
		if ratio := obj.w / obj.h; math.Abs(float64(ratio-1600.0/1200.0)) > 0.02 {
			t.Fatalf("width %d: the picture's box is %.1fx%.1f, not the source's 4:3", width, obj.w, obj.h)
		}
	}
	for _, width := range []int{1000, 560, 600, 640, 680, 520} {
		h.tt.Resize(float32(width), 700)
		h.frame()
		check(width)
		h.frame()
		check(width)
	}
}

// pictureInk is the flat colour of the fixture's picture: it is how a test
// finds where the picture actually landed in the window.
var pictureInk = color.RGBA{R: 90, G: 120, B: 150, A: 255}

// inkBounds is the bounding box of the window pixels matching colour c. The
// picture and the slot are flat fills, so their ink box is the box they were
// painted in.
func inkBounds(img *image.RGBA, c style.Color) (ui.Rect, bool) {
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if rgbaAt(img, x, y) != c {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}
	if maxX < 0 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)}, true
}

func pictureInkBounds(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	box, ok := inkBounds(h.tt.Image(), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B))
	if !ok {
		t.Fatal("the picture is not painted at all")
	}
	return box
}

func pictureSlotInkBounds(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	box, ok := inkBounds(h.tt.Image(), theme.Slot(false))
	if !ok {
		t.Fatal("the picture's slot is not painted at all")
	}
	return box
}

// scrolledPictureHarness builds a document whose picture sits below enough text
// to scroll it, inside a padded window so the editor's origin is not (0,0), and
// leaves Vim standing in the picture block.
func scrolledPictureHarness(t *testing.T, fillers, w, height int) (h *harness, imageAt, afterAt int) {
	t.Helper()
	dir, name := writePicture(t, w, height, pictureInk)
	var b strings.Builder
	for i := 0; i < fillers; i++ {
		fmt.Fprintf(&b, "filler paragraph %d with a few words in it\n\n", i)
	}
	b.WriteString("## Attachment gallery\n\n")
	imageAt = b.Len()
	b.WriteString("![](" + name + ")\n\n")
	afterAt = b.Len()
	b.WriteString("after the picture, a paragraph long enough to read as the next block\n\nlast line")
	src := b.String()

	h = &harness{t: t}
	h.e = New(src, editorTestOptions(Options{FontSize: 16, Placeholder: "开始写作…"}))
	// 48 px of window padding each side: the editor's origin is where the
	// gutter and the page padding put it, as in the live window.
	h.tt = ui.NewTester(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 48)).Children(func() {
			h.e.View().Style(style.Grow(1))
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	h.e.Focus()
	h.tt.Frame()
	h.e.SetOptions(func() Options {
		opts := h.e.Options()
		opts.BaseDir, opts.VimBlockWalk = dir, VimWalkLines
		return opts
	}())
	h.e.SetKeymap("vim")
	h.caretAt(0)
	for i := 0; i < 20 && h.e.Caret() < imageAt; i++ {
		sendVim(h, "j")
	}
	if state, active := h.e.vimImageRowState(); !active || state.LineStart != imageAt {
		t.Fatalf("Vim is not inside the picture: state=%+v active=%v caret=%d picture=%d", state, active, h.e.Caret(), imageAt)
	}
	// Let any reveal the walk started finish, so a scroll the test asks for is
	// the scroll the next frame paints with.
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	return h, imageAt, afterAt
}

// scrollDocumentTo scrolls the document and checks the frame kept the offset:
// a reveal still in flight would otherwise paint a different one.
func scrollDocumentTo(t *testing.T, h *harness, y float32) {
	t.Helper()
	h.e.scroll.ScrollTo(h.e.scroll.X(), y)
	h.frame()
	h.frame()
	if got := h.e.scroll.Y(); abs(got-y) > .5 {
		t.Fatalf("the document did not stay scrolled to %.0f: %.1f", y, got)
	}
}

func TestPictureIsPaintedInsideItsSlotWhenScrolled(t *testing.T) {
	h, imageAt, afterAt := scrolledPictureHarness(t, 5, 300, 300)
	if h.e.elemRect.X < 40 {
		t.Fatalf("the window did not shift the editor as the fixture needs: %+v", h.e.elemRect)
	}
	scrollDocumentTo(t, h, 160)

	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	slotInk := pictureSlotInkBounds(t, h)
	ink := pictureInkBounds(t, h)
	t.Logf("slot %+v picture %+v painted slot %+v painted picture %+v elem %+v scroll %.0f",
		slot, picture, slotInk, ink, h.e.elemRect, h.e.scroll.Y())

	if ink.X < slotInk.X-1 || ink.X+ink.W > slotInk.X+slotInk.W+1 {
		t.Fatalf("the picture is painted outside its slot across: slot %+v, picture %+v", slotInk, ink)
	}
	if ink.Y < slotInk.Y-1 || ink.Y+ink.H > slotInk.Y+slotInk.H+1 {
		t.Fatalf("the picture is painted outside its slot down the page: slot %+v, picture %+v", slotInk, ink)
	}
	// The slot's middle is the picture's middle: a picture shifted by the
	// window's origin is still inside a column-wide slot, but not centred.
	if got, want := ink.X+ink.W/2, slotInk.X+slotInk.W/2; abs(got-want) > 2 {
		t.Fatalf("the picture is centred at %.1f, its slot at %.1f", got, want)
	}

	// The next block starts below the picture's slot, so a picture that leaves
	// its slot also overlaps what follows.
	next := h.e.leafAt(afterAt)
	if next == nil {
		t.Fatal("the block below the picture is missing")
	}
	nextTop := h.e.elemRect.Y + next.y
	if ink.Y+ink.H > nextTop+1 {
		t.Fatalf("the picture reaches into the next block: picture bottom %.0f, next block top %.0f", ink.Y+ink.H, nextTop)
	}
}

func TestPictureAndSlotScrollTogether(t *testing.T) {
	h, _, _ := scrolledPictureHarness(t, 5, 300, 300)
	scrollDocumentTo(t, h, 160)
	slotBefore := pictureSlotInkBounds(t, h)
	pictureBefore := pictureInkBounds(t, h)

	const delta = 100
	scrollDocumentTo(t, h, 160+delta)
	slotAfter := pictureSlotInkBounds(t, h)
	pictureAfter := pictureInkBounds(t, h)
	t.Logf("scroll %.0f -> %.0f: slot %+v -> %+v, picture %+v -> %+v",
		h.e.scroll.Y()-delta, h.e.scroll.Y(), slotBefore, slotAfter, pictureBefore, pictureAfter)

	moved := func(before, after ui.Rect) float32 { return after.Y - before.Y }
	if got := moved(slotBefore, slotAfter); abs(got+delta) > 1 {
		t.Fatalf("the slot moved %.1f for a %d px scroll", got, delta)
	}
	if got := moved(pictureBefore, pictureAfter); abs(got+delta) > 1 {
		t.Fatalf("the picture moved %.1f for a %d px scroll: it is pinned to the window, not the page", got, delta)
	}
	if ink := pictureInkBounds(t, h); ink.X < slotAfter.X-1 || ink.X+ink.W > slotAfter.X+slotAfter.W+1 {
		t.Fatalf("after scrolling, the picture left its slot across: slot %+v, picture %+v", slotAfter, ink)
	}
}

// TestTheEnteredShortPictureShowsItsMarkdown pins what an entered picture too
// short to hold both a line and a picture does: the line is the block's only
// text, so it wins, and the picture is cut down to what is left rather than
// taking the line back.
func TestTheEnteredShortPictureShowsItsMarkdown(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 27, VimWalkLines)
	_, slot, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	if fitted.H >= 2*lineHeight {
		t.Fatalf("the fixture needs a picture under two lines tall: %.1f, line %.1f", fitted.H, lineHeight)
	}
	moveVimToImage(t, h, imageAt)
	h.tt.Advance(400 * time.Millisecond)
	h.frame()

	leaf := h.e.leafAt(imageAt)
	first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]
	if !strings.HasPrefix(first, "![](") {
		t.Fatalf("the entered short picture shows %q, want its Markdown line", leaf.view.disp.text)
	}
	if _, after, _, ok := h.e.pictureGeometry(leaf); !ok || after != slot {
		t.Fatalf("the entered short picture changed its slot: %+v -> %+v", slot, after)
	}
	// Whatever is left of the picture is below the line, not on it.
	if ink, ok := inkBounds(h.tt.Image(), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); ok && ink.Y < slot.Y+lineHeight-1 {
		t.Fatalf("the entered picture is painted over its Markdown line: %+v (line ends %.1f)", ink, slot.Y+lineHeight)
	}
}

// TestASelectedPictureIsDrawnAtFullSize pins that selection alone never enters
// the Vim shrink: the block's slot wears the selection, the picture keeps its
// box.
func TestASelectedPictureIsDrawnAtFullSize(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	before := h.e.imageHits[0].box
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + before.X + before.W/2, Y: h.e.elemRect.Y + before.Y + before.H/2})
	h.frame()
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	if !h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("clicking the picture did not select its block")
	}
	after := h.e.imageHits[0].box
	if abs(after.W-before.W) > .5 || abs(after.H-before.H) > .5 {
		t.Fatalf("a selected picture was shrunk: %+v, fitted %+v", after, before)
	}
}

// TestEnteringAndLeavingAPictureAlwaysKeepsSomethingToSee walks in and out
// repeatedly, and through a window resize that reflows the slot: every entry
// shows the block's Markdown line, and every leave puts the whole picture back.
func TestEnteringAndLeavingAPictureAlwaysKeepsSomethingToSee(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 27, VimWalkLines)
	_, _, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	for i := 0; i < 3; i++ {
		moveVimToImage(t, h, imageAt)
		h.tt.Advance(400 * time.Millisecond)
		h.frame()
		leaf := h.e.leafAt(imageAt)
		if first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]; !strings.HasPrefix(first, "![](") {
			t.Fatalf("entry %d shows %q, want the Markdown line", i, leaf.view.disp.text)
		}
		if ink, ok := inkBounds(h.tt.Image(), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); ok && ink.Y < leaf.y+lineHeight-1 {
			t.Fatalf("entry %d painted the picture over its line: %+v", i, ink)
		}
		sendVim(h, "k")
		h.tt.Advance(400 * time.Millisecond)
		h.frame()
		ink, ok := inkBounds(h.tt.Image(), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B))
		if !ok {
			t.Fatalf("entry %d left the picture unreadable after leaving", i)
		}
		if abs(ink.H-fitted.H) > 1 {
			t.Fatalf("entry %d left the picture %.1f tall, want the fitted %.1f", i, ink.H, fitted.H)
		}
	}

	// A resize reflows the slot while Vim stands in it: the Markdown line
	// follows the new box, and what is painted of the picture is inside it.
	h2, imageAt2 := pictureBlockHarness(t, 2000, 800, VimWalkLines)
	moveVimToImage(t, h2, imageAt2)
	h2.tt.Advance(400 * time.Millisecond)
	h2.frame()
	h2.tt.Resize(760, 620)
	h2.frame()
	h2.frame()
	leaf := h2.e.leafAt(imageAt2)
	if first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]; !strings.HasPrefix(first, "![](") {
		t.Fatalf("the resize took the Markdown line away: %q", leaf.view.disp.text)
	}
	_, slot, resized, ok := h2.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the resized picture block has no slot")
	}
	if ink, ok := inkBounds(h2.tt.Image(), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B)); ok {
		screenSlot := h2.e.painterBox(slot)
		if ink.X < screenSlot.X-1 || ink.X+ink.W > screenSlot.X+screenSlot.W+1 ||
			ink.Y < screenSlot.Y-1 || ink.Y+ink.H > screenSlot.Y+screenSlot.H+1 {
			t.Fatalf("after the resize the picture %+v left its slot %+v", ink, screenSlot)
		}
		if ink.H > resized.H+1 {
			t.Fatalf("after the resize the picture is %.1f tall, taller than the fitted %.1f", ink.H, resized.H)
		}
	}
}

// grabbedPictureHeights samples the painted picture over the frames after the
// cursor leaves its block: the restore is the entry run backwards, so the
// picture passes through intermediate heights instead of snapping back.
func restoreHeights(t *testing.T, h *harness, entered, fitted ui.Rect) []float32 {
	t.Helper()
	const step = 30 * time.Millisecond
	var heights []float32
	for i := 0; i < 6; i++ {
		h.tt.Advance(step)
		h.frame()
		heights = append(heights, pictureInkBounds(t, h).H)
	}
	t.Logf("entered %.1f fitted %.1f restore %v", entered.H, fitted.H, heights)
	if entered.H >= fitted.H-1 {
		t.Fatalf("the picture was not shrunk while entered: %.1f of %.1f", entered.H, fitted.H)
	}
	if heights[0] <= entered.H+1 || heights[0] >= fitted.H-1 {
		t.Fatalf("the first restore frame painted %.1f: it jumped from %.1f to %.1f",
			heights[0], entered.H, fitted.H)
	}
	for i := 1; i < len(heights); i++ {
		if heights[i] < heights[i-1]-1 {
			t.Fatalf("the restore went backwards: %v", heights)
		}
	}
	if last := heights[len(heights)-1]; abs(last-fitted.H) > 1 {
		t.Fatalf("the restore ended at %.1f, want the fitted %.1f (%v)", last, fitted.H, heights)
	}
	if h.e.vimImageExit.active {
		t.Fatal("the restore stayed active after it finished")
	}
	return heights
}

func TestLeavingAPictureGrowsItBack(t *testing.T) {
	clickAbove := func(h *harness) {
		line, ok := h.e.caretRect(0)
		if !ok {
			h.t.Fatal("the line above the picture has no geometry")
		}
		h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + h.e.colX + 10, Y: h.e.elemRect.Y + line.Y + line.H/2})
		h.frame()
	}
	cases := []struct {
		name  string
		walk  VimBlockWalk
		leave func(h *harness)
	}{
		{"lines walk upwards", VimWalkLines, func(h *harness) { sendVim(h, "k") }},
		{"one stop downwards", VimWalkOneStop, func(h *harness) { sendVim(h, "j") }},
		{"click above the block", VimWalkLines, clickAbove},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureBlockHarness(t, 300, 300, tc.walk)
			moveVimIntoPicture(t, h, imageAt, tc.walk)
			h.tt.Advance(400 * time.Millisecond)
			h.frame()
			entered := pictureInkBounds(t, h)
			_, _, fitted, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
			if !ok {
				t.Fatal("the picture block has no slot")
			}
			tc.leave(h)
			if !h.e.vimImageExit.active {
				t.Fatalf("leaving the picture did not start the restore (caret %d)", h.e.Caret())
			}
			restoreHeights(t, h, entered, fitted)
		})
	}
}

// TestAnImageBlockNeverShowsItsSourceForACaret pins every way a text caret can
// land inside a picture block's Markdown range: the block keeps its picture,
// and only its source action shows the source.
func TestAnImageBlockNeverShowsItsSourceForACaret(t *testing.T) {
	paths := []struct {
		name string
		run  func(h *harness, imageAt int)
	}{
		{"caret at its first line", func(h *harness, imageAt int) { h.caretAt(imageAt) }},
		{"caret inside its alt text", func(h *harness, imageAt int) { h.caretAt(imageAt + 3) }},
		{"home and end on its line", func(h *harness, imageAt int) {
			h.caretAt(imageAt + 3)
			h.frame()
			h.key(0, ui.KeyEnd)
			h.key(0, ui.KeyHome)
		}},
		{"click above it", func(h *harness, imageAt int) {
			line, ok := h.e.caretRect(0)
			if !ok {
				h.t.Fatal("the line above the picture has no geometry")
			}
			h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + h.e.colX + 10, Y: h.e.elemRect.Y + line.Y + line.H/2})
		}},
		{"drag ending on it", func(h *harness, imageAt int) {
			line, ok := h.e.caretRect(0)
			if !ok {
				h.t.Fatal("the line above the picture has no geometry")
			}
			hit := h.e.imageHits[0]
			h.tt.Press(ui.Point{X: h.e.elemRect.X + h.e.colX + 10, Y: h.e.elemRect.Y + line.Y + line.H/2}, 0)
			h.tt.MoveTo(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y + hit.box.Y + hit.box.H/2})
			h.tt.Release(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y + hit.box.Y + hit.box.H/2})
		}},
		{"vim standing on its line", func(h *harness, imageAt int) {
			h.caretAt(imageAt + 3)
			h.frame()
			sendVim(h, "j")
		}},
		{"selection over its source", func(h *harness, imageAt int) {
			h.e.setSessionSelection(imageAt, imageAt+len("![](picture.png)"))
		}},
	}
	for _, p := range paths {
		t.Run(p.name, func(t *testing.T) {
			h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
			p.run(h, imageAt)
			h.frame()
			h.frame()
			leaf := h.e.leafAt(imageAt)
			if leaf == nil || leaf.view == nil {
				t.Fatal("the picture block has no view")
			}
			if got := leaf.view.disp.text; strings.Contains(got, "![") {
				t.Fatalf("the picture's Markdown showed for a caret inside it: %q (caret %d)", got, h.e.Caret())
			}
			if _, slot, _, ok := h.e.pictureGeometry(leaf); !ok || slot.W <= 0 {
				t.Fatalf("the picture block lost its slot: %+v", leaf.view)
			}
			// And the picture itself is painted: a selection over the hidden
			// source must not lay a band over the picture.
			hit := h.e.imageHits[0]
			box := h.e.painterBox(hit.box)
			ink := rgbaAt(h.tt.Image(), int(box.X+box.W/2), int(box.Y+box.H/2))
			if ink != style.RGB(pictureInk.R, pictureInk.G, pictureInk.B) {
				t.Fatalf("the picture is tinted at its middle: %+v (painted %+v)", ink, box)
			}
		})
	}
}

// TestTheSelectedSlotOutlineIsTheSlotRect samples the middle of all four edges
// of a selected picture's slot: the outline is the slot's own rounded
// rectangle, not a bar and not the picture's box.
func TestTheSelectedSlotOutlineIsTheSlotRect(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 200, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y + hit.box.Y + hit.box.H/2})
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if !h.e.blockSelected(leaf) {
		t.Fatal("clicking the picture did not select its block")
	}
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the selected picture has no slot")
	}
	s := h.e.painterBox(slot)
	img := h.tt.Image()

	// What the border is drawn over: the tinted slot surface on the sides,
	// the picture across the top and bottom (the picture is full-height and
	// narrower than the column).
	tinted := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(false))
	overSlot := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), tinted)
	overPicture := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), style.RGB(pictureInk.R, pictureInk.G, pictureInk.B))
	page := rgbaAt(img, int(h.e.elemRect.X)+4, int(s.Y+s.H/2))

	edges := []struct {
		name   string
		x0, y0 int // the edge's middle
		dx, dy int // the outside direction
		ink    style.Color
	}{
		{"left", int(s.X), int(s.Y + s.H/2), -1, 0, overSlot},
		{"right", int(s.X+s.W) - 1, int(s.Y + s.H/2), 1, 0, overSlot},
		{"top", int(s.X + s.W/2), int(s.Y), 0, -1, overPicture},
		{"bottom", int(s.X + s.W/2), int(s.Y+s.H) - 1, 0, 1, overPicture},
	}
	for _, e := range edges {
		found := false
		for off := -2; off <= 2; off++ {
			x, y := e.x0+off*e.dx, e.y0+off*e.dy
			if nearColor(rgbaAt(img, x, y), e.ink, 14) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("the slot's %s edge is not outlined: %+v, want near %+v (slot %+v)", e.name, rgbaAt(img, e.x0, e.y0), e.ink, s)
		}
		// Beyond the outline is the page, and inside it is not another outline.
		outside := rgbaAt(img, e.x0+4*e.dx, e.y0+4*e.dy)
		if nearColor(outside, overSlot, 14) || nearColor(outside, overPicture, 14) {
			t.Fatalf("the slot's %s outline is thick: %+v at 4 px out", e.name, outside)
		}
		if e.name == "left" || e.name == "right" {
			if outside != page {
				t.Fatalf("the page outside the slot's %s edge = %+v, want %+v", e.name, outside, page)
			}
		}
		inside := rgbaAt(img, e.x0-4*e.dx, e.y0-4*e.dy)
		if nearColor(inside, overSlot, 14) || nearColor(inside, overPicture, 14) {
			t.Fatalf("the slot's %s outline is doubled: %+v at 4 px in", e.name, inside)
		}
	}
}

// TestTheSelectedSlotKeepsItsLineInsideTheRoundedEdge pins that the block's
// selection paint stops at the slot's rounded edge. The selection is the
// block's own line box — taller than the picture, with square corners — and
// the rounded slot is painted over it, so the line used to show as a band
// under the picture and in the slot's corner cut-outs.
func TestTheSelectedSlotKeepsItsLineInsideTheRoundedEdge(t *testing.T) {
	// A picture wider than the column is scaled to it, so its line box spans
	// the slot and reaches its corners.
	h, imageAt := pictureBlockHarness(t, 2000, 800, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y + hit.box.Y + hit.box.H/2})
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if !h.e.blockSelected(leaf) {
		t.Fatal("clicking the picture did not select its block")
	}
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the selected picture has no slot")
	}
	s := h.e.painterBox(slot)
	img := h.tt.Image()
	page := rgbaAt(img, int(h.e.elemRect.X)+4, int(s.Y+s.H/2))

	for _, corner := range []struct {
		name string
		x, y int
	}{
		{"top-left", int(s.X), int(s.Y) + 1},
		{"top-right", int(s.X+s.W) - 1, int(s.Y) + 1},
		{"bottom-left", int(s.X), int(s.Y+s.H) - 2},
		{"bottom-right", int(s.X+s.W) - 1, int(s.Y+s.H) - 2},
	} {
		if got := rgbaAt(img, corner.x, corner.y); got != page {
			t.Fatalf("the slot's %s corner cut-out = %+v, want the page %+v (slot %+v)",
				corner.name, got, page, s)
		}
	}
	// The line is taller than the slot, so none of it may show below it.
	for _, x := range []int{int(s.X) + 2, int(s.X + s.W/2), int(s.X+s.W) - 2} {
		if got := rgbaAt(img, x, int(s.Y+s.H)+1); got != page {
			t.Fatalf("the picture's line shows below the slot at x=%d: %+v, want the page %+v", x, got, page)
		}
	}

	// A narrow picture leaves the slot's tint beside it: clipping the line
	// must not take the selected fill away.
	h2, imageAt2 := pictureBlockHarness(t, 160, 80, VimWalkLines)
	hit2 := h2.e.imageHits[0]
	h2.tt.ClickAt(ui.Point{X: h2.e.elemRect.X + hit2.box.X + hit2.box.W/2, Y: h2.e.elemRect.Y + hit2.box.Y + hit2.box.H/2})
	h2.frame()
	_, slot2, _, ok := h2.e.pictureGeometry(h2.e.leafAt(imageAt2))
	if !ok {
		t.Fatal("the selected narrow picture has no slot")
	}
	s2 := h2.e.painterBox(slot2)
	wantFill := over(h2.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(h2.e.lk.dark))
	if got := rgbaAt(h2.tt.Image(), int(s2.X)+8, int(s2.Y+s2.H/2)); !nearColor(got, wantFill, 2) {
		t.Fatalf("the selected slot's tint beside the picture = %+v, want %+v", got, wantFill)
	}
}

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

// pictureBlockHarness opens a document whose only picture is w×h, waits for it
// to be painted, and returns the picture's source offset.
func pictureBlockHarness(t *testing.T, w, height int, walk VimBlockWalk) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, w, height, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	src := "before\n\n![](" + name + ")\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.BaseDir, opts.VimBlockWalk = dir, walk
	h.e.SetOptions(opts)
	h.e.SetKeymap("vim")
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

// moveVimIntoPicture puts the Vim cursor on the picture block in either walk.
func moveVimIntoPicture(t *testing.T, h *harness, imageAt int, walk VimBlockWalk) {
	t.Helper()
	h.caretAt(0)
	for i := 0; i < 8 && h.e.Caret() < imageAt; i++ {
		sendVim(h, "j")
	}
	if got := lineStartAt(h.e.Source(), h.e.Caret()); got != imageAt {
		t.Fatalf("Vim did not reach the picture line: caret line %d, picture %d", got, imageAt)
	}
	if walk == VimWalkLines {
		if state, active := h.e.vimImageRowState(); !active || state.Row != 0 {
			t.Fatalf("virtual-line walk entering row = %+v active=%v", state, active)
		}
		return
	}
	if !h.e.vimOneStop.active || h.e.vimOneStop.lineStart != imageAt {
		t.Fatalf("single-stop walk did not stand on the picture: %+v", h.e.vimOneStop)
	}
}

// screenBox moves a document-coordinate box into the window, as a reader sees
// it. The painter's origin is the element's, which the scroll container has
// already moved: the scroll offset is in elemRect, not added here again.
func screenBox(h *harness, r ui.Rect) ui.Rect {
	return ui.Rect{
		X: h.e.elemRect.X + r.X,
		Y: h.e.elemRect.Y + r.Y,
		W: r.W,
		H: r.H,
	}
}

func over(fg, bg style.Color) style.Color {
	a := float32(fg.A) / 255
	channel := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + .5)
	}
	return style.RGB(channel(fg.R, bg.R), channel(fg.G, bg.G), channel(fg.B, bg.B))
}

func TestPictureSlotTakesTheColumnAndCentresThePicture(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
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
	if ink := rgbaAt(h.tt.Image(), int(pictureScreen.X)+2, int(pictureScreen.Y+pictureScreen.H/2)); ink != style.RGB(90, 120, 150) {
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
	h, imageAt := pictureBlockHarness(t, 2000, 500, VimWalkLines)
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

func TestVimInsideAPictureDoesNotReflowTheDocument(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	leaf := h.e.leafAt(imageAt)
	afterAt := strings.Index(h.e.Source(), "after")
	beforeAfterY := h.e.leafAt(afterAt).y
	_, before, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	moveVimToImage(t, h, imageAt)
	_, during, _, _ := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if during != before {
		t.Fatalf("entering the picture moved its slot: before %+v during %+v", before, during)
	}
	if got := h.e.leafAt(afterAt).y; got != beforeAfterY {
		t.Fatalf("entering the picture moved the block below it: %v -> %v", beforeAfterY, got)
	}
	sendVim(h, "k") // leave upwards
	_, after, _, _ := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if after != before {
		t.Fatalf("leaving the picture moved its slot: before %+v after %+v", before, after)
	}
	if got := h.e.leafAt(afterAt).y; got != beforeAfterY {
		t.Fatalf("leaving the picture moved the block below it: %v -> %v", beforeAfterY, got)
	}
}

func TestClickingAPictureSelectsTheBlockWithoutOpeningItsSource(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y - h.e.scroll.Y() + hit.box.Y + hit.box.H/2})
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if !h.e.blockSelected(leaf) {
		t.Fatal("clicking the picture did not select its block")
	}
	a, z := h.e.selection()
	if a >= z || a > imageAt || z < imageAt {
		t.Fatalf("block selection range [%d,%d) does not cover the picture at %d", a, z, imageAt)
	}
	if strings.Contains(leaf.view.disp.text, "![](") {
		t.Fatalf("clicking the picture opened its Markdown source: %q", leaf.view.disp.text)
	}
	if got := h.e.Source(); !strings.Contains(got, "![](picture.png)") {
		t.Fatalf("clicking the picture changed the source: %q", got)
	}

	// A click elsewhere dismisses the block selection.
	line, ok := h.e.caretRect(0)
	if !ok {
		t.Fatal("the text above the picture has no line")
	}
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + h.e.colX + 10, Y: h.e.elemRect.Y - h.e.scroll.Y() + line.Y + line.H/2})
	h.frame()
	if h.e.blockSelected(h.e.leafAt(imageAt)) {
		t.Fatal("a click elsewhere left the picture block selected")
	}

	// The source action enters the block for its Markdown: the line appears
	// on the slot's first line and the picture shrinks below it, so the slot
	// is still the picture's (see picture_source_test.go).
	before := h.e.leafAt(imageAt)
	_, slot, _, ok := h.e.pictureGeometry(before)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	hit = h.e.imageHits[0]
	hoverPicture(h, hit)
	source, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the source action is missing; labels=%v", h.tt.Texts())
	}
	h.tt.ClickAt(ui.Point{X: source.X + source.W/2, Y: source.Y + source.H/2})
	h.frame()
	h.tt.Advance(400 * time.Millisecond)
	h.frame()
	leaf = h.e.leafAt(imageAt)
	first := strings.SplitN(leaf.view.disp.text, "\n", 2)[0]
	if first != "![](picture.png)" {
		t.Fatalf("the source action put %q on the freed line, want the picture's Markdown", first)
	}
	if _, after, _, ok := h.e.pictureGeometry(leaf); !ok || after != slot {
		t.Fatalf("the entered block lost the picture's slot: %+v -> %+v", slot, after)
	}
	if len(h.e.imageHits) == 0 {
		t.Fatal("the entered block no longer draws its picture")
	}
}

func TestSelectedPictureWearsTheSlotOutline(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 80, VimWalkLines)
	hit := h.e.imageHits[0]
	h.tt.ClickAt(ui.Point{X: h.e.elemRect.X + hit.box.X + hit.box.W/2, Y: h.e.elemRect.Y - h.e.scroll.Y() + hit.box.Y + hit.box.H/2})
	h.frame()
	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the selected picture has no slot")
	}
	slotScreen := screenBox(h, slot)
	pictureScreen := screenBox(h, picture)
	img := h.tt.Image()

	fillX, fillY := int(slotScreen.X)+8, int(slotScreen.Y+slotScreen.H/2)
	if float32(fillX) >= pictureScreen.X {
		t.Fatalf("test point %.0f is not left of the picture %.0f", float32(fillX), pictureScreen.X)
	}
	gotFill := rgbaAt(img, fillX, fillY)
	wantFill := over(h.e.lk.accent.Alpha(imageSlotSelectionFill), theme.Slot(false))
	if !nearColor(gotFill, wantFill, 2) {
		t.Fatalf("selected fill = %+v, want %+v", gotFill, wantFill)
	}

	wantBorder := over(h.e.lk.accent.Alpha(imageSlotSelectionBorder), theme.Slot(false))
	found := false
	for x := int(math.Round(float64(slotScreen.X))) - 1; x <= int(math.Round(float64(slotScreen.X)))+2; x++ {
		got := rgbaAt(img, x, fillY)
		if nearColor(got, wantBorder, 10) && float32(x) < pictureScreen.X {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no accent border on the slot's left outline outside the picture (slot %+v picture %+v border %+v)",
			slotScreen, pictureScreen, wantBorder)
	}
}

func nearColor(a, b style.Color, tolerance int) bool {
	near := func(x, y uint8) bool {
		d := int(x) - int(y)
		return d >= -tolerance && d <= tolerance
	}
	return near(a.R, b.R) && near(a.G, b.G) && near(a.B, b.B)
}

func TestVimHostLinesStopsAndPictureShrink(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	original := h.e.imageHits[0].box
	host, ok := h.e.VimHostAt(imageAt)
	if !ok {
		t.Fatal("the picture block has no VimHost")
	}
	_, slot, _, _ := h.e.pictureGeometry(h.e.leafAt(imageAt))
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	wantLines := int(math.Ceil(float64(slot.H / lineHeight)))
	if got := host.Lines(); got != wantLines || got <= 1 {
		t.Fatalf("tall picture Lines() = %d, want ceil(%.1f/%.1f) = %d", got, slot.H, lineHeight, wantLines)
	}
	if got := h.e.Options().VimBlockWalk.Stops(host); got != wantLines {
		t.Fatalf("virtual-line walk stops = %d, want %d", got, wantLines)
	}
	opts := h.e.Options()
	opts.VimBlockWalk = VimWalkOneStop
	h.e.SetOptions(opts)
	host, _ = h.e.VimHostAt(imageAt)
	if got := h.e.Options().VimBlockWalk.Stops(host); got != 1 {
		t.Fatalf("single-stop walk stops = %d, want 1", got)
	}

	// The entering scale is non-linear: at half the time it is already past
	// half the way to the shrunk size.
	opts.VimBlockWalk = VimWalkLines
	h.e.SetOptions(opts)
	moveVimToImage(t, h, imageAt)
	host, _ = h.e.VimHostAt(imageAt)
	imageHost := host.(*imageVimHost)
	target := imageHost.scaleAt(1)
	linearHalf := 1 + (target-1)*.5
	if got := imageHost.scaleAt(.5); got >= linearHalf {
		t.Fatalf("half-time scale = %.4f, want past the linear %.4f (target %.4f)", got, linearHalf, target)
	}
	if imageHost.scaleAt(.25) <= imageHost.scaleAt(.5) || imageHost.scaleAt(.5) <= imageHost.scaleAt(.75) {
		t.Fatal("the entering scale does not decrease monotonically")
	}

	// Once entered, the painted picture is smaller and keeps its aspect ratio.
	time.Sleep(vimImageEnterDuration + 20*time.Millisecond)
	h.frame()
	shrunk := h.e.imageHits[0].box
	if !(shrunk.W < original.W && shrunk.H < original.H) {
		t.Fatalf("entered picture = %+v, want smaller than %+v", shrunk, original)
	}
	wantW := original.W * shrunk.H / original.H
	if math.Abs(float64(shrunk.W-wantW)) > 1 {
		t.Fatalf("entered picture aspect changed: %.2fx%.2f, want width %.2f", shrunk.W, shrunk.H, wantW)
	}
}

func TestShortPictureIsOneVirtualLine(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 160, 20, VimWalkLines)
	host, ok := h.e.VimHostAt(imageAt)
	if !ok {
		t.Fatal("the short picture has no VimHost")
	}
	if got := host.Lines(); got != 1 {
		t.Fatalf("short picture Lines() = %d, want 1", got)
	}
}

func TestVimWalkLinesVisitsEveryVirtualLine(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	state, active := h.e.vimImageRowState()
	if !active || state.Row != 0 {
		t.Fatalf("entering the picture left row %+v active=%v", state, active)
	}
	_, rows, ok := h.e.vimImageGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the picture has no virtual geometry")
	}
	for i := 1; i < rows; i++ {
		sendVim(h, "j")
		state, active = h.e.vimImageRowState()
		if !active || state.Row != i {
			t.Fatalf("j stopped at %+v active=%v, want row %d of %d", state, active, i, rows)
		}
	}
	if h.e.vimSlideActive(time.Now()) {
		t.Fatal("the virtual-line walk should not slide inside the block")
	}
}

func TestVimWalkOneStopAndExitSlide(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkOneStop)
	moveVimIntoPicture(t, h, imageAt, VimWalkOneStop)
	// Put the frame clock ahead of wall time, so the slide's timeline is the
	// tester's and every sample below lands at a known progress.
	h.tt.Advance(time.Second)
	h.frame()
	if state, active := h.e.vimImageRowState(); active {
		t.Fatalf("single-stop walk entered virtual rows: %+v", state)
	}
	if !h.e.vimOneStop.active || h.e.vimOneStop.lineStart != imageAt {
		t.Fatalf("single-stop walk did not stand on the picture: %+v", h.e.vimOneStop)
	}
	start, ok := h.e.caretRect(h.e.Caret())
	if !ok {
		t.Fatal("the single stop has no caret")
	}
	sendVim(h, "j")
	destination := h.e.Caret()
	if destination == imageAt {
		t.Fatal("j did not leave the single stop")
	}
	static, ok := h.e.caretRectStatic(destination)
	if !ok {
		t.Fatal("the destination has no caret geometry")
	}
	if !h.e.vimSlideActive(time.Now()) {
		t.Fatal("leaving the single stop did not start a slide")
	}
	immediate, _ := h.e.caretRect(destination)
	lo, hi := min(start.Y, static.Y), max(start.Y, static.Y)
	if immediate.Y <= lo || immediate.Y >= hi {
		t.Fatalf("immediate slide y = %.1f, want between %.1f and %.1f", immediate.Y, lo, hi)
	}
	// Drive the slide with the tester's clock, not wall time: on a loaded
	// machine the 170 ms slide can otherwise finish before the mid sample.
	h.tt.Advance(vimBlockExitDuration / 2)
	h.frame()
	mid, _ := h.e.caretRect(destination)
	lo, hi = min(immediate.Y, static.Y), max(immediate.Y, static.Y)
	if mid.Y <= lo || mid.Y >= hi {
		t.Fatalf("mid-slide y = %.1f, want strictly between %.1f and %.1f", mid.Y, lo, hi)
	}
	h.tt.Advance(vimBlockExitDuration / 2)
	h.frame()
	if end, _ := h.e.caretRect(destination); math.Abs(float64(end.Y-static.Y)) > .01 {
		t.Fatalf("slide ended at y %.1f, want %.1f", end.Y, static.Y)
	}

	// The virtual-line strategy leaves immediately.
	h2, imageAt2 := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	moveVimToImage(t, h2, imageAt2)
	sendVim(h2, "k")
	if h2.e.vimSlideActive(time.Now()) {
		t.Fatal("the virtual-line walk slid out of the block")
	}
}

func TestSwitchingTheBlockWalkTakesEffectOnTheOpenBlock(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	if _, active := h.e.vimImageRowState(); !active {
		t.Fatal("the lines walk did not enter the picture")
	}
	opts := h.e.Options()
	opts.VimBlockWalk = VimWalkOneStop
	h.e.SetOptions(opts)
	if _, active := h.e.vimImageRowState(); active {
		t.Fatal("switching to one stop kept the virtual row")
	}
	host, _ := h.e.VimHostAt(imageAt)
	if got := h.e.Options().VimBlockWalk.Stops(host); got != 1 {
		t.Fatalf("after switching, stops = %d, want 1", got)
	}
	if !h.e.vimOneStop.active {
		t.Fatal("switching to one stop did not stand on the open picture")
	}
	opts.VimBlockWalk = VimWalkLines
	h.e.SetOptions(opts)
	if h.e.vimOneStop.active {
		t.Fatal("switching back to lines kept the single stop")
	}
	host, _ = h.e.VimHostAt(imageAt)
	if host.Lines() <= 1 {
		t.Fatalf("switching back lost the virtual lines: %d", host.Lines())
	}
}

// shiftedPictureHarness puts the editor inside a padded window, so the
// document's origin is not (0,0).
func shiftedPictureHarness(t *testing.T) (*harness, int) {
	t.Helper()
	dir, name := writePicture(t, 160, 80, color.RGBA{R: 90, G: 120, B: 150, A: 255})
	src := "before\n\n![](" + name + ")\n\nafter"
	h := &harness{t: t}
	h.e = New(src, editorTestOptions(Options{FontSize: 16, Placeholder: "开始写作…"}))
	h.tt = ui.NewTester(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(32, 48)).Children(func() {
			h.e.View().Style(style.Grow(1))
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	h.e.Focus()
	h.tt.Frame()
	h.e.SetOptions(func() Options {
		opts := h.e.Options()
		opts.BaseDir = dir
		return opts
	}())
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.frame()
		if len(h.e.imageHits) > 0 && h.e.imageHits[0].obj != nil && h.e.imageHits[0].obj.bmp != nil {
			return h, strings.Index(src, "![]")
		}
		if time.Now().After(deadline) {
			t.Fatal("the shifted picture did not render")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestPictureSlotPaintsAtTheEditorOrigin(t *testing.T) {
	h, imageAt := shiftedPictureHarness(t)
	if h.e.elemRect.X < 40 || h.e.elemRect.Y < 20 {
		t.Fatalf("the test window did not shift the editor: %+v", h.e.elemRect)
	}
	_, slot, picture, ok := h.e.pictureGeometry(h.e.leafAt(imageAt))
	if !ok {
		t.Fatal("the shifted picture has no slot")
	}
	slotScreen := screenBox(h, slot)
	pictureScreen := screenBox(h, picture)
	img := h.tt.Image()
	mid := int(slotScreen.Y + slotScreen.H/2)
	// The far side of the slot is page before the origin fix: the slot was
	// painted at the document's column x, not inside the shifted editor.
	if got := rgbaAt(img, int(slotScreen.X+slotScreen.W)-6, mid); got != theme.Slot(false) {
		t.Fatalf("slot right edge = %+v, want %+v (slot %+v, editor %+v)", got, theme.Slot(false), slotScreen, h.e.elemRect)
	}
	// And the picture was painted to the left: this slot strip would be ink.
	if got := rgbaAt(img, int(pictureScreen.X)-5, mid); got != theme.Slot(false) {
		t.Fatalf("slot strip left of the picture = %+v, want %+v (picture %+v)", got, theme.Slot(false), pictureScreen)
	}
}
