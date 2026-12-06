package imagedocument

// The image page wears the page chrome a note page wears: the note's metadata
// component at the page column's left, and the chrome's icon controls at the
// chrome grid's right. These tests pin the numbers the two pages share, so the
// second one cannot quietly grow a line of its own again.

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	propertypanel "muse/nativeui/workbench/features/properties"
	"muse/nativeui/workbench/framework/components/icons"
	"muse/nativeui/workbench/framework/components/viewport"
	"muse/theme"
)

// testBitmap is a picture a viewer can lay out: any opaque bitmap has a size,
// and the page chrome never looks at its pixels.
func testBitmap(w, h int) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{0x80, 0x80, 0x80, 0xff}}, image.Point{}, draw.Src)
	return ui.NewBitmap(img)
}

// imageFrame is the viewer under the test's own header band, at a fixed 1000
// DIP page. kept runs the viewer's frame so a test can inspect the last one.
type imageFrame struct {
	t       *testing.T
	tester  *ui.Tester
	actions []Action
	width   float32
}

func newImageFrame(t *testing.T, vm ViewModel, floats bool) *imageFrame {
	t.Helper()
	f := &imageFrame{t: t, width: 1000}
	if vm.Path == "" {
		vm.Path = "Attachments/landscape.webp"
	}
	if vm.Bitmap == nil {
		vm.Bitmap = testBitmap(400, 300)
	}
	if vm.Zoom == 0 {
		vm.Zoom = 1
	}
	f.tester = ui.NewTester(func(c *ui.Context) {
		Render(c, vm, Options{
			Header: func() {
				// An in-flow header spends its band; a floating one paints over
				// the page and spends nothing here.
				if !floats {
					ui.Box(c).Height(44).Shrink(0)
				}
			},
			HeaderHeight: 44,
			HeaderFloats: floats,
			PageTopInset: 40,
			OnBacklinks:  func() { f.actions = append(f.actions, Action{Kind: OpenPreview}) },
		}, func(action Action) { f.actions = append(f.actions, action) })
	}, int(f.width), 700)
	for range 3 {
		f.tester.Frame()
	}
	return f
}

func (f *imageFrame) find(text string) ui.Rect {
	f.t.Helper()
	box, ok := f.tester.Find(text)
	if !ok {
		f.t.Fatalf("%q is missing; texts=%v", text, f.tester.Texts())
	}
	return box
}

// noteLineFrame is the note page's own geometry around the metadata component:
// the page top, then the editor's centred column and gutter. It is the oracle
// the image page is compared with.
func noteLineFrame(t *testing.T, model propertypanel.ViewModel) *ui.Tester {
	t.Helper()
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(c.Theme().Background).Children(func() {
			ui.Box(c).Height(40).Shrink(0)
			ui.Row(c).FillWidth().Shrink(0).Padding(0, theme.PageGutter).Justify(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MaxWidth(theme.PageColumn).Children(func() {
					propertypanel.RenderMetadataLine(c, model, func(propertypanel.Action) {})
				})
			})
		})
	}, 1000, 700)
	tester.SetScale(2)
	tester.Frame()
	tester.Frame()
	return tester
}

// TestImageMetadataLineIsTheNotesLine is the component check: the image page's
// backlink count lands in the same box, at the same type size and in the same
// ink, as a note page's. The crop comparison is what pins ink and type: a
// second line drawn by hand would have to reproduce these pixels exactly.
func TestImageMetadataLineIsTheNotesLine(t *testing.T) {
	for _, dark := range []bool{false, true} {
		imageTester := newImageFrame(t, ViewModel{BacklinkCount: 2}, false).tester
		imageTester.SetDark(dark)
		imageTester.SetScale(2)
		imageTester.Frame()
		imageTester.Frame()

		noteTester := noteLineFrame(t, propertypanel.ViewModel{BacklinkCount: 2})
		noteTester.SetDark(dark)
		noteTester.Frame()
		noteTester.Frame()

		text := locales.PropertyBacklinkCount(2)
		imageBox, ok := imageTester.Find(text)
		if !ok {
			t.Fatalf("dark=%v: the image page shows no %q; texts=%v", dark, text, imageTester.Texts())
		}
		noteBox, ok := noteTester.Find(text)
		if !ok {
			t.Fatalf("dark=%v: the note page shows no %q", dark, text)
		}
		if math.Abs(float64(imageBox.X-noteBox.X)) > 0.01 || math.Abs(float64(imageBox.Y-noteBox.Y)) > 0.01 ||
			math.Abs(float64(imageBox.W-noteBox.W)) > 0.01 || math.Abs(float64(imageBox.H-noteBox.H)) > 0.01 {
			t.Fatalf("dark=%v: the count sits at %+v on the image page and %+v on the note page", dark, imageBox, noteBox)
		}
		if got, want := cropRGBA(imageTester, imageBox), cropRGBA(noteTester, noteBox); !bytes.Equal(got, want) {
			t.Fatalf("dark=%v: the two metadata lines are not the same pixels", dark)
		}
	}
}

// cropRGBA returns a text box's pixels, padded so the antialiased edge is in
// the comparison, at the tester's device scale.
func cropRGBA(tester *ui.Tester, box ui.Rect) []byte {
	const pad, scale = 2, 2
	rect := image.Rect(
		int((box.X-pad)*scale), int((box.Y-pad)*scale),
		int((box.X+box.W+pad)*scale), int((box.Y+box.H+pad)*scale),
	)
	img := tester.Image()
	rect = rect.Intersect(img.Bounds())
	out := make([]byte, 0, rect.Dx()*rect.Dy()*4)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		start := img.PixOffset(rect.Min.X, y)
		out = append(out, img.Pix[start:start+rect.Dx()*4]...)
	}
	return out
}

// TestImagePageStartsWhereANoteStarts: the page's first line is PageTopInset
// under the chrome whether the header draws in flow or floats. A page that
// reserved the header band twice put its metadata line 44 DIP below a note's.
func TestImagePageStartsWhereANoteStarts(t *testing.T) {
	want := float32(44.34473) // 40 + (24 - 15.310547)/2, the note row's text top
	for _, floats := range []bool{false, true} {
		f := newImageFrame(t, ViewModel{BacklinkCount: 2}, floats)
		got := f.find(locales.PropertyBacklinkCount(2)).Y
		if math.Abs(float64(got-want)) > 0.01 {
			t.Fatalf("floats=%v: the metadata line starts at %.2f, want %.2f (a note's)", floats, got, want)
		}
	}
}

// TestImageBacklinkCountOpensTheBacklinks: the line's hit area is the note's
// 30 DIP control on a 24 DIP row, and a press on the count reaches the app.
func TestImageBacklinkCountOpensTheBacklinks(t *testing.T) {
	f := newImageFrame(t, ViewModel{BacklinkCount: 2}, false)
	f.actions = nil
	if err := f.tester.Click(locales.PropertyViewBacklinks()); err != nil {
		t.Fatal(err)
	}
	if len(f.actions) != 1 || f.actions[0].Kind != OpenPreview {
		t.Fatalf("backlink press = %+v, want the page's open-backlinks action", f.actions)
	}
}

// TestImageControlsAreOneChromeRow pins the controls' geometry: four 28 DIP
// squares, the 2 DIP gap, the 38 DIP tabular readout, the chrome grid's right
// edge, and one centre line with the metadata text.
func TestImageControlsAreOneChromeRow(t *testing.T) {
	f := newImageFrame(t, ViewModel{BacklinkCount: 2}, false)
	labels := []string{locales.ImageZoomOut(), locales.ImageZoomIn(), locales.ImageFitWindow(), locales.ImagePreviewTitle()}
	boxes := make([]ui.Rect, len(labels))
	for i, label := range labels {
		boxes[i] = f.find(label)
		if boxes[i].W != controlSize || boxes[i].H != controlSize {
			t.Fatalf("%q is %.1f×%.1f, want %v×%v", label, boxes[i].W, boxes[i].H, controlSize, controlSize)
		}
		if boxes[i].Y != boxes[0].Y {
			t.Fatalf("%q starts at y=%.1f, want the row's %.1f", label, boxes[i].Y, boxes[0].Y)
		}
	}
	if want := f.width - theme.ChromeInset; boxes[3].X+boxes[3].W != want {
		t.Fatalf("the last control ends at %.1f, want the chrome grid's %.1f", boxes[3].X+boxes[3].W, want)
	}
	readout := f.find("100%")
	if readout.W != zoomReadoutWidth {
		t.Fatalf("the readout slot is %.1f, want %v", readout.W, zoomReadoutWidth)
	}
	gaps := []struct {
		name string
		a, b ui.Rect
	}{
		{"zoom out → readout", boxes[0], readout},
		{"readout → zoom in", readout, boxes[1]},
		{"zoom in → fit", boxes[1], boxes[2]},
		{"fit → fullscreen", boxes[2], boxes[3]},
	}
	for _, gap := range gaps {
		if got := gap.b.X - (gap.a.X + gap.a.W); got != controlGap {
			t.Fatalf("the %s gap is %.1f, want %v", gap.name, got, controlGap)
		}
	}
	line := f.find(locales.PropertyBacklinkCount(2))
	lineCentre := line.Y + line.H/2
	if controlCentre := boxes[0].Y + boxes[0].H/2; math.Abs(float64(controlCentre-lineCentre)) > 0.01 {
		t.Fatalf("controls centre at %.2f, the metadata line at %.2f", controlCentre, lineCentre)
	}
	// The hit area is larger than the 24 DIP row: a 28 DIP square is centred on
	// it, two DIP past each edge, and stays that size for the pointer.
	if controlTop != (propertypanel.MetadataRowHeight-controlSize)/2 {
		t.Fatalf("controlTop = %v, want a 28 DIP square centred on the 24 DIP row", controlTop)
	}
}

// TestImageZoomControlsSpendTheirInkAtTheLimits: the zoom controls are
// disabled exactly at the transform's own limits, and a press on a disabled
// control dispatches nothing.
func TestImageZoomControlsSpendTheirInkAtTheLimits(t *testing.T) {
	f := newImageFrame(t, ViewModel{Zoom: viewport.MaxZoom}, false)
	f.actions = nil
	// Disabled still takes the pointer (the toolkit's Disabled, not
	// AccessDisabled): the press lands and does nothing, which is the point.
	_ = f.tester.Click(locales.ImageZoomIn())
	if len(f.actions) != 0 {
		t.Fatalf("the disabled zoom-in dispatched %+v", f.actions)
	}
	if err := f.tester.Click(locales.ImageZoomOut()); err != nil {
		t.Fatalf("the enabled zoom-out is unpressable: %v", err)
	}
	if len(f.actions) != 1 || f.actions[0].Kind != ZoomBy || f.actions[0].Scale != 1/zoomStep {
		t.Fatalf("zoom-out action = %+v", f.actions)
	}

	f = newImageFrame(t, ViewModel{Zoom: viewport.MinZoom}, false)
	f.actions = nil
	_ = f.tester.Click(locales.ImageZoomOut())
	if len(f.actions) != 0 {
		t.Fatalf("the disabled zoom-out dispatched %+v", f.actions)
	}
	if err := f.tester.Click(locales.ImageZoomIn()); err != nil {
		t.Fatalf("the enabled zoom-in is unpressable: %v", err)
	}
	if len(f.actions) != 1 || f.actions[0].Kind != ZoomBy || f.actions[0].Scale != zoomStep {
		t.Fatalf("zoom-in action = %+v", f.actions)
	}
}

// TestImageControlInkFollowsTheQuietLadder: quiet at rest, a step brighter
// under the pointer, a faded quiet when the action is spent. No border, no
// resting fill.
func TestImageControlInkFollowsTheQuietLadder(t *testing.T) {
	for _, dark := range []bool{false, true} {
		if got := controlInk(dark, false, true); got != theme.SidebarIconQuiet(dark) {
			t.Fatalf("dark=%v: resting ink = %+v, want the quiet glyph %+v", dark, got, theme.SidebarIconQuiet(dark))
		}
		if got := controlInk(dark, true, true); got != theme.SidebarIcon(dark) {
			t.Fatalf("dark=%v: hover ink = %+v, want the primary glyph %+v", dark, got, theme.SidebarIcon(dark))
		}
		if got, want := controlInk(dark, false, false), theme.SidebarIconQuiet(dark).Alpha(controlDisabledFade); got != want {
			t.Fatalf("dark=%v: disabled ink = %+v, want %+v", dark, got, want)
		}
	}
}

// TestImageControlHoverIsAFillNotABorder: the pointer gets a fill inside the
// 7 DIP corner and nothing outside it; the control has no resting fill.
func TestImageControlHoverIsAFillNotABorder(t *testing.T) {
	f := newImageFrame(t, ViewModel{BacklinkCount: 2}, false)
	box := f.find(locales.ImageZoomIn())
	background := f.tester.Image().RGBAAt(int(box.X)+2, int(box.Y)+14)
	f.tester.Move(box.X+box.W/2, box.Y+box.H/2)
	f.tester.Frame()
	img := f.tester.Image()
	hovered := img.RGBAAt(int(box.X)+6, int(box.Y)+6)
	if hovered == background {
		t.Fatalf("the hovered control drew no fill: %+v at its centre", hovered)
	}
	if corner := img.RGBAAt(int(box.X)+1, int(box.Y)+1); corner != background {
		t.Fatalf("the control's corner filled %+v, want the page %+v: the fill must stay inside the radius", corner, background)
	}
}

// TestImageControlsUseTheRegisteredMarks: the glyphs are the icon set's 16 DIP
// marks, not font characters. The accessor also proves each id resolves.
func TestImageControlsUseTheRegisteredMarks(t *testing.T) {
	for name, icon := range map[string]*ui.SVG{
		"minus":      icons.Minus(),
		"plus-mark":  icons.PlusMark(),
		"maximize-2": icons.FitWindow(),
		"fullscreen": icons.Fullscreen(),
	} {
		if icon == nil {
			t.Fatalf("%s does not resolve", name)
		}
	}
	if controlGlyph != 16 || controlRadius != 7 {
		t.Fatalf("glyph %.1f DIP / radius %.1f DIP, want 16 / 7", controlGlyph, controlRadius)
	}
}
