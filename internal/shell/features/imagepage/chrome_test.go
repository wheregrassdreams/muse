package imagepage

// The media page wears the page chrome a note page wears: the note's metadata
// component on the page column and line, the same page top, and the same page
// shell. These tests pin the shared frame and the subtraction that makes the
// page a document rather than a viewer: it has no zoom, fit or fullscreen
// control; a click on the picture opens the overlay.

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// testBitmap is a picture a page can lay out: any opaque bitmap has a size,
// and the page chrome never looks at its pixels.
func testBitmap(w, h int) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{0x80, 0x80, 0x80, 0xff}}, image.Point{}, draw.Src)
	return ui.NewBitmap(img)
}

// imageFrame is the page under the test's own header band, at a fixed 1000
// DIP page. actions runs the frame's dispatcher so a test can inspect intent.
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
	if vm.DocumentType == "" {
		vm.DocumentType = "Media"
	}
	if vm.Bitmap == nil {
		vm.Bitmap = testBitmap(400, 300)
	}
	f.tester = ui.NewTester(func() {
		Render(vm, Options{
			Header: func() {
				// An in-flow header spends its band; a floating one paints over
				// the page and spends nothing here.
				if !floats {
					ui.Box().Style(s.Height(44), s.NoShrink(true))
				}
			},
			HeaderHeight: 44,
			HeaderFloats: floats,
			PageTopInset: 40,
			Metadata: func() {
				propertypanel.RenderMetadataLine(propertypanel.ViewModel{
					DocumentType: vm.DocumentType, BacklinkCount: vm.BacklinkCount,
				}, func(action propertypanel.Action) {
					if action.Kind == propertypanel.OpenBacklinks {
						f.actions = append(f.actions, Action{Kind: OpenPreview})
					}
				})
			},
			OnBacklinks:   func() { f.actions = append(f.actions, Action{Kind: OpenPreview}) },
			OnOpenPreview: func() { f.actions = append(f.actions, Action{Kind: OpenPreview, Path: vm.Path}) },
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
// the media page is compared with.
func noteLineFrame(t *testing.T, model propertypanel.ViewModel) *ui.Tester {
	t.Helper()
	tester := ui.NewTester(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Paper(c.Theme().Dark))).Children(func() {
			ui.Box().Style(s.Height(40), s.NoShrink(true))
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(0, theme.PageGutter), s.Justify(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MaxWidth(theme.PageColumn)).Children(func() {
					propertypanel.RenderMetadataLine(model, func(propertypanel.Action) {})
				})
			})
		})
	}, 1000, 700)
	tester.SetScale(2)
	tester.Frame()
	tester.Frame()
	return tester
}

// TestImageMetadataLineIsTheNotesLine is the component check: the media page's
// line lands in the same box, at the same type size and in the same ink, as a
// note page's. The crop comparison is what pins ink and type.
func TestImageMetadataLineIsTheNotesLine(t *testing.T) {
	for _, dark := range []bool{false, true} {
		imageTester := newImageFrame(t, ViewModel{BacklinkCount: 2}, false).tester
		imageTester.SetDark(dark)
		imageTester.SetScale(2)
		imageTester.Frame()
		imageTester.Frame()

		noteTester := noteLineFrame(t, propertypanel.ViewModel{DocumentType: "Media", BacklinkCount: 2})
		noteTester.SetDark(dark)
		noteTester.Frame()
		noteTester.Frame()

		text := i18n.PropertyBacklinkCount(2)
		imageBox, ok := imageTester.Find(text)
		if !ok {
			t.Fatalf("dark=%v: the media page shows no %q; texts=%v", dark, text, imageTester.Texts())
		}
		noteBox, ok := noteTester.Find(text)
		if !ok {
			t.Fatalf("dark=%v: the note page shows no %q", dark, text)
		}
		if math.Abs(float64(imageBox.X-noteBox.X)) > 0.01 || math.Abs(float64(imageBox.Y-noteBox.Y)) > 0.01 ||
			math.Abs(float64(imageBox.W-noteBox.W)) > 0.01 || math.Abs(float64(imageBox.H-noteBox.H)) > 0.01 {
			t.Fatalf("dark=%v: the count sits at %+v on the media page and %+v on the note page", dark, imageBox, noteBox)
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
// under the chrome whether the header draws in flow or floats.
func TestImagePageStartsWhereANoteStarts(t *testing.T) {
	want := float32(44.34473) // 40 + (24 - 15.310547)/2, the note row's text top
	for _, floats := range []bool{false, true} {
		f := newImageFrame(t, ViewModel{BacklinkCount: 2}, floats)
		got := f.find(i18n.PropertyBacklinkCount(2)).Y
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
	if err := f.tester.Click(i18n.PropertyViewBacklinks()); err != nil {
		t.Fatal(err)
	}
	if len(f.actions) != 1 || f.actions[0].Kind != OpenPreview {
		t.Fatalf("backlink press = %+v, want the page's open-backlinks action", f.actions)
	}
}

// TestPicturePageHasNoViewControls is the product split: zoom, fit and
// fullscreen belong to the overlay, so the page has no control labelled with
// them.
func TestPicturePageHasNoViewControls(t *testing.T) {
	f := newImageFrame(t, ViewModel{BacklinkCount: 2}, false)
	for _, label := range []string{
		i18n.ImageZoomOut(), i18n.ImageZoomIn(),
		i18n.ImageFitWindow(), i18n.ImagePreviewTitle(),
	} {
		if f.tester.HasText(label) {
			t.Errorf("the page still shows the %q control", label)
		}
	}
	for _, fragment := range []string{"100%", "125%"} {
		if f.tester.HasText(fragment) {
			t.Errorf("the page still shows a zoom readout (%q)", fragment)
		}
	}
}

// TestClickingThePictureOpensTheOverlay: the page's one view action is the
// overlay. The rectangle is the picture itself, not a control row.
func TestClickingThePictureOpensTheOverlay(t *testing.T) {
	f := newImageFrame(t, ViewModel{}, false)
	f.actions = nil
	box := f.find(i18n.ImageOpenPreview())
	if err := f.tester.Click(i18n.ImageOpenPreview()); err != nil {
		t.Fatal(err)
	}
	if len(f.actions) != 1 || f.actions[0].Kind != OpenPreview || f.actions[0].Path == "" {
		t.Fatalf("picture press = %+v, want OpenPreview for the document", f.actions)
	}
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("the picture has no clickable box: %+v", box)
	}
}

// TestPictureSitsOnThePageColumn: the fitted picture is centred inside the
// note page's column (1000 − 2×40 gutter, 696 column → x 152..848), not a
// canvas painted to the pane's edges.
func TestPictureSitsOnThePageColumn(t *testing.T) {
	f := newImageFrame(t, ViewModel{}, false)
	box := f.find(i18n.ImageOpenPreview())
	left := (f.width-theme.PageColumn)/2 - theme.PageGutter
	right := left + theme.PageColumn + 2*theme.PageGutter
	if box.X < left || box.X+box.W > right+0.01 {
		t.Fatalf("the picture spans x %.1f..%.1f, outside the page column %.1f..%.1f",
			box.X, box.X+box.W, left, right)
	}
	if math.Abs(float64((box.X+box.W/2)-f.width/2)) > 1 {
		t.Fatalf("the picture centre is %.1f, want the page centre %.1f", box.X+box.W/2, f.width/2)
	}
}

// TestPicturePageIsPaper: the page is cut from the card paper, not the window's
// background; the shared shell owns that fill.
func TestPicturePageIsPaper(t *testing.T) {
	for _, dark := range []bool{false, true} {
		f := newImageFrame(t, ViewModel{}, false)
		f.tester.SetDark(dark)
		f.tester.Frame()
		f.tester.Frame()
		// A point in the page's top inset, above the metadata line's ink.
		pixel := f.tester.Image().RGBAAt(8*2, 20*2)
		got := s.RGBA(pixel.R, pixel.G, pixel.B, float32(pixel.A)/255)
		if got != theme.Paper(dark) {
			t.Fatalf("dark=%v: page ground = %+v, want Paper %+v", dark, got, theme.Paper(dark))
		}
	}
}
