package noteeditor

// The media body wears the page chrome a note page wears: the app's metadata
// component on the page column and line, the same page top, and the same page
// shell. These tests pin the shared frame and the subtraction that makes the
// page a document rather than a viewer: it has no zoom, fit or fullscreen
// control; a click on the picture opens the overlay. The metadata line itself
// belongs to the app, so these tests mount a stand-in with the same 24 DIP
// row; the shell's integration tests and TestMediaPageShots compare against
// the real component.

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// testMetadataRowHeight is the properties feature's 24 DIP row. The app hands
// the value in through PageOptions; this package does not import the feature.
const testMetadataRowHeight float32 = 24

// testBitmap is a picture a page can lay out: any opaque bitmap has a size,
// and the page chrome never looks at its pixels.
func testBitmap(w, h int) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{0x80, 0x80, 0x80, 0xff}}, image.Point{}, draw.Src)
	return ui.NewBitmap(img)
}

// mediaFrame is the page under the test's own chrome, at a fixed 1000 DIP
// page. Callbacks record the page's intents so a test can inspect them.
type mediaFrame struct {
	t            *testing.T
	tester       *ui.Tester
	width        float32
	backlinks    int
	backlinkHits int
	previews     []string
	copies       []string
}

func newMediaFrame(t *testing.T, view MediaView, floats bool) *mediaFrame {
	t.Helper()
	f := &mediaFrame{t: t, width: 1000, backlinks: 2}
	if view.Path == "" {
		view.Path = "Attachments/landscape.webp"
	}
	if view.Bitmap == nil {
		view.Bitmap = testBitmap(400, 300)
	}
	f.tester = ui.NewTester(func() {
		ui.Dynamic(func() {
			// The page's paper follows the window theme.
			ui.Current().Theme()
			renderMedia(view, PageOptions{
				TopInset:       func() float32 { return 40 },
				HeaderHeight:   func() float32 { return 44 },
				HeaderFloats:   func() bool { return floats },
				MetadataHeight: func() float32 { return testMetadataRowHeight },
				Metadata:       f.metadata,
			}, MediaCallbacks{
				OnOpenPreview: func(path string) { f.previews = append(f.previews, path) },
				OnCopy:        func(path string) { f.copies = append(f.copies, path) },
			})
		})
	}, f.width, 700)
	for range 3 {
		f.tester.Frame()
	}
	return f
}

// metadata is the app's stand-in for the shared metadata line. It keeps the
// note line's row height and left edge so the page's placement can be read
// from it, and a press on the count reaches the app's backlinks action.
func (f *mediaFrame) metadata() {
	ui.Row().Style(s.Height(testMetadataRowHeight), s.NoShrink(true), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(i18n.PropertyBacklinkCount(f.backlinks)).OnClick(func() { f.backlinkHits++ })
	})
}

func (f *mediaFrame) find(text string) ui.Rect {
	f.t.Helper()
	box, ok := f.tester.Find(text)
	if !ok {
		f.t.Fatalf("%q is missing; texts=%v", text, f.tester.Texts())
	}
	return box
}

// TestMediaMetadataLineSitsOnThePagesColumnAndLine: the app's metadata row is
// mounted at the note page's first line: PageTop (the page inset) plus the
// row's own centring, starting on the centred page column.
func TestMediaMetadataLineSitsOnThePagesColumnAndLine(t *testing.T) {
	for _, dark := range []bool{false, true} {
		f := newMediaFrame(t, MediaView{}, false)
		f.tester.SetDark(dark)
		f.tester.SetScale(2)
		f.tester.Frame()
		f.tester.Frame()

		box := f.find(i18n.PropertyBacklinkCount(2))
		// 40 + (24 - 15.310547)/2, the note row's text top.
		wantY := float32(44.34473)
		if math.Abs(float64(box.Y-wantY)) > 0.01 {
			t.Fatalf("dark=%v: the metadata line starts at y=%.2f, want %.2f (a note's)", dark, box.Y, wantY)
		}
		wantX := (f.width - theme.PageColumn) / 2
		if math.Abs(float64(box.X-wantX)) > 0.01 {
			t.Fatalf("dark=%v: the metadata line starts at x=%.2f, want the page column's %.2f", dark, box.X, wantX)
		}
		if box.W <= 0 || box.H <= 0 {
			t.Fatalf("dark=%v: the metadata line has no box: %+v", dark, box)
		}
	}
}

// TestMediaPageStartsWhereANoteStarts: the page's first line is PageTopInset
// under the chrome whether the header draws in flow or floats.
func TestMediaPageStartsWhereANoteStarts(t *testing.T) {
	want := float32(44.34473) // 40 + (24 - 15.310547)/2, the note row's text top
	for _, floats := range []bool{false, true} {
		f := newMediaFrame(t, MediaView{}, floats)
		got := f.find(i18n.PropertyBacklinkCount(2)).Y
		if math.Abs(float64(got-want)) > 0.01 {
			t.Fatalf("floats=%v: the metadata line starts at %.2f, want %.2f (a note's)", floats, got, want)
		}
	}
}

// TestMediaBacklinkCountReachesTheApp: the metadata row's control keeps its
// hit area on the page, and a press on it reaches the app's callback.
func TestMediaBacklinkCountReachesTheApp(t *testing.T) {
	f := newMediaFrame(t, MediaView{}, false)
	f.backlinkHits = 0
	if err := f.tester.Click(i18n.PropertyBacklinkCount(2)); err != nil {
		t.Fatal(err)
	}
	if f.backlinkHits != 1 {
		t.Fatalf("backlink press reached the app %d times, want 1", f.backlinkHits)
	}
}

// TestMediaPageHasNoViewControls is the product split: zoom, fit and
// fullscreen belong to the overlay, so the page has no control labelled with
// them.
func TestMediaPageHasNoViewControls(t *testing.T) {
	f := newMediaFrame(t, MediaView{}, false)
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
	f := newMediaFrame(t, MediaView{}, false)
	box := f.find(i18n.ImageOpenPreview())
	if err := f.tester.Click(i18n.ImageOpenPreview()); err != nil {
		t.Fatal(err)
	}
	if len(f.previews) != 1 || f.previews[0] != "Attachments/landscape.webp" {
		t.Fatalf("picture press = %v, want the document's preview", f.previews)
	}
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("the picture has no clickable box: %+v", box)
	}
}

// TestCopyingThePictureCopiesAnEmbed: the picture's context menu is the copy
// the page offers; it hands the path to the app.
func TestCopyingThePictureCopiesAnEmbed(t *testing.T) {
	f := newMediaFrame(t, MediaView{}, false)
	if err := f.tester.RightClick(i18n.ImageOpenPreview()); err != nil {
		t.Fatal(err)
	}
	f.tester.Frame()
	if menu := f.tester.Menu(); len(menu) == 0 {
		t.Fatalf("the picture has no context menu; texts=%v", f.tester.Texts())
	}
	if err := f.tester.ChooseMenuItem(i18n.CommonCopyAction()); err != nil {
		t.Fatal(err)
	}
	f.tester.Frame()
	if len(f.copies) != 1 || f.copies[0] != "Attachments/landscape.webp" {
		t.Fatalf("copy action = %v, want the document path", f.copies)
	}
}

// TestPictureSitsOnThePageColumn: the fitted picture is centred inside the
// note page's column (1000 − 2×40 gutter, 696 column → x 152..848), not a
// canvas painted to the pane's edges.
func TestPictureSitsOnThePageColumn(t *testing.T) {
	f := newMediaFrame(t, MediaView{}, false)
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

// TestPicturePageIsPaper: the page is cut from the card paper, not the
// window's background; the shared shell owns that fill.
func TestPicturePageIsPaper(t *testing.T) {
	for _, dark := range []bool{false, true} {
		f := newMediaFrame(t, MediaView{}, false)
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
