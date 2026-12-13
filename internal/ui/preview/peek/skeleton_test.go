package peek

import (
	"image"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
)

// heldFiles holds every read until released, so a test paints the frame a
// card draws while its picture is still decoding.
type heldFiles struct {
	gate    chan struct{}
	started chan struct{}
	once    sync.Once
}

func (h *heldFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (h *heldFiles) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
func (h *heldFiles) ReadFile(path string) ([]byte, error) {
	h.once.Do(func() { close(h.started) })
	<-h.gate
	return os.ReadFile(path)
}

// nearColor reports whether a frame pixel is c within tolerance.
func nearColor(p, c color.RGBA, tolerance int) bool {
	return absInt(int(p.R)-int(c.R)) <= tolerance &&
		absInt(int(p.G)-int(c.G)) <= tolerance &&
		absInt(int(p.B)-int(c.B)) <= tolerance
}

// colorBox is the bounding box and count of the frame pixels near c inside
// box.
func colorBox(img *image.RGBA, box ui.Rect, c color.RGBA, tolerance int) (ui.Rect, int) {
	minX, minY := img.Bounds().Dx(), img.Bounds().Dy()
	maxX, maxY := -1, -1
	n := 0
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if !nearColor(img.RGBAAt(x, y), c, tolerance) {
				continue
			}
			n++
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	if maxX < 0 {
		return ui.Rect{}, 0
	}
	return ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)}, n
}

// TestFirstFrameReservesTheMediaBoxWithASkeleton: before a card's picture has
// pixels, its block is a rounded placeholder as tall as the media box — not
// the old short fallback band — and the picture lands in the same rect.
func TestFirstFrameReservesTheMediaBoxWithASkeleton(t *testing.T) {
	dir := t.TempDir()
	fixtureImage(t, dir, "photo.png", 1200, 800, magenta)
	doc := markdownui.Parse("# Photo\n\n![photo](photo.png)\n")
	files := &heldFiles{gate: make(chan struct{}), started: make(chan struct{}, 1)}
	opts := markdownui.Options{BaseDir: dir, AssetRoot: dir, LocalFiles: files}

	var geom Geometry
	var layout Layout
	model := ViewModel{
		Title: "Photo", Body: doc, Markdown: opts, Width: 300, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(300)).Children(func() { Render(model) })
	}, 340, 340)
	tester.Frame()
	first := tester.Image()
	if tester.HasText("找不到") {
		t.Fatalf("a loading picture still draws the missing-image band: %q", tester.Texts())
	}
	if len(layout.Blocks) < 2 {
		t.Fatalf("the picture block was not measured: %v", layout.Blocks)
	}
	box := layout.Blocks[1]
	wantH := model.imageCap()
	if abs(box.H-wantH) > 1.5 {
		t.Fatalf("the loading block is %.1f DIP tall, want the %.1f DIP media box", box.H, wantH)
	}
	// The placeholder fills that box uniformly; the old fallback was a
	// one-line band with words in it.
	skel := first.RGBAAt(int(box.X+box.W/2), int(box.Y+box.H/2))
	inner := ui.Rect{X: box.X + 2, Y: box.Y + 2, W: box.W - 4, H: box.H - 4}
	if _, n := colorBox(first, inner, skel, 3); n < int(inner.W*inner.H)*95/100 {
		t.Fatalf("placeholder covers %d of %d pixels of the media box", n, int(inner.W*inner.H))
	}
	paper := first.RGBAAt(int(box.X+box.W/2), int(box.Y+box.H+8))
	if nearColor(skel, paper, 3) {
		t.Fatalf("placeholder %v is the paper %v: it is invisible", skel, paper)
	}
	if !nearColor(skel, paper, 48) {
		t.Fatalf("placeholder %v is not a low-contrast step from the paper %v", skel, paper)
	}
	if corner := first.RGBAAt(int(box.X)+1, int(box.Y)+1); nearColor(corner, skel, 3) {
		t.Fatal("the placeholder's corner is filled; the bar is not rounded")
	}

	close(files.gate)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := colorBox(tester.Image(), box, magenta, 3); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	for i := 0; i < 2; i++ {
		tester.Frame()
	}
	loaded := tester.Image()
	// No layout shift: the media box the estimate reserved did not move.
	if again := layout.Blocks[1]; abs(again.X-box.X) > 0.5 || abs(again.Y-box.Y) > 0.5 ||
		abs(again.W-box.W) > 0.5 || abs(again.H-box.H) > 0.5 {
		t.Fatalf("media box moved from %+v to %+v when the picture landed", box, again)
	}
	picture, n := colorBox(loaded, box, magenta, 3)
	if n < int(picture.W*picture.H)*95/100 {
		t.Fatalf("the picture covers %d of %v", n, picture)
	}
	if picture.H < box.H-1 || picture.H > box.H+1 {
		t.Fatalf("the picture is %.1f tall in a %.1f media box", picture.H, box.H)
	}
	if _, stale := colorBox(loaded, box, skel, 3); stale > 0 {
		t.Fatalf("%d placeholder pixels survived the picture", stale)
	}
}

// textBands returns the runs of rows inside box that a majority of which is
// ink, with each band's real width, so a bar's own rect is measurable.
func textBands(img *image.RGBA, box ui.Rect, bg color.RGBA) []ui.Rect {
	var bands []ui.Rect
	inBand := false
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		minX, maxX, row := img.Bounds().Dx(), -1, 0
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if nearColor(img.RGBAAt(x, y), bg, 6) {
				continue
			}
			row++
			minX, maxX = min(minX, x), max(maxX, x)
		}
		filled := row > int(box.W)/2
		switch {
		case filled && !inBand:
			bands = append(bands, ui.Rect{X: float32(minX), Y: float32(y), W: float32(maxX - minX + 1), H: 1})
			inBand = true
		case filled:
			band := &bands[len(bands)-1]
			band.X = min(band.X, float32(minX))
			band.W = max(band.X+band.W, float32(maxX+1)) - band.X
			band.H++
		default:
			inBand = false
		}
	}
	return bands
}

// TestPreparingDrawsTheTextSkeleton: a preview whose note is being read shows
// three rounded bars at the body's line pitch instead of status words, and
// the parsed body replaces them afterwards.
func TestPreparingDrawsTheTextSkeleton(t *testing.T) {
	const width, height = 300.0, 240.0
	body := markdownui.Parse("# Note\n\nA short paragraph of the note that is being read.\n")
	var model ViewModel
	model = ViewModel{
		Title: "Note", Preparing: true, Width: width, Height: height,
		Density: CardDensity, Images: CardImages,
		CardPadding: 3, ContentPaddingX: 18, ContentPaddingY: 18,
	}
	var geom Geometry
	var layout Layout
	model.Geometry = &geom
	model.Measure = func(l Layout) { layout = l }
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(width)).Children(func() { Render(model) })
	}, 340, 300)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	img := tester.Image()
	bg := img.RGBAAt(1, 1)
	textBox := ui.Rect{X: layout.Content.X + 18, Y: layout.Content.Y, W: layout.Content.W - 36, H: layout.Content.H}
	bands := textBands(img, textBox, bg)
	if len(bands) != 3 {
		t.Fatalf("preparing card drew %d bars, want 3: %v", len(bands), bands)
	}
	line := max(model.BodySize()*0.72, 4)
	for i, band := range bands {
		if abs(band.H-line) > 1.5 {
			t.Fatalf("bar %d is %.1f DIP tall, want the %.1f DIP line", i, band.H, line)
		}
	}
	first, last := bands[0], bands[2]
	if first.W <= last.W {
		t.Fatalf("bar widths %.0f and %.0f: the skeleton does not shorten into the paragraph", first.W, last.W)
	}
	// Rounded: the bar's own corner is the background, its inside is not.
	skel := img.RGBAAt(int(first.X+first.W/2), int(first.Y+first.H/2))
	corner := img.RGBAAt(int(first.X), int(first.Y))
	if nearColor(corner, skel, 3) {
		t.Fatal("the text bar's corner is filled; the bar is not rounded")
	}

	// The parsed note replaces the bars in the same column: each bar's rect
	// is no longer a filled block.
	model.Preparing = false
	model.Body = body
	tester.Frame()
	parsed := tester.Image()
	for i, band := range bands {
		if _, n := colorBox(parsed, band, skel, 3); n > int(band.W*band.H)*3/4 {
			t.Fatalf("bar %d survived the parsed note (%d filled pixels in %v)", i, n, band)
		}
	}
	if !tester.HasText("A short paragraph of the note that is being read.") {
		t.Fatalf("the note's text was not drawn: %q", tester.Texts())
	}
}

// TestLoadingPlaceholderShowsTheSkeleton: a card whose host says the note is
// loading reserves its reading room with bars, not with status words.
func TestLoadingPlaceholderShowsTheSkeleton(t *testing.T) {
	const width, height = 300.0, 240.0
	model := ViewModel{
		Title: "Note", Width: width, Height: height,
		Density: CardDensity, Images: CardImages,
		CardPadding: 3, ContentPaddingX: 18, ContentPaddingY: 18,
		State: Placeholder{Loading: "Loading the note…"},
	}
	var geom Geometry
	var layout Layout
	model.Geometry = &geom
	model.Measure = func(l Layout) { layout = l }
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(width)).Children(func() { Render(model) })
	}, 340, 300)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if tester.HasText("Loading the note…") {
		t.Fatal("the loading placeholder still draws its status words")
	}
	img := tester.Image()
	textBox := ui.Rect{X: layout.Content.X + 18, Y: layout.Content.Y, W: layout.Content.W - 36, H: layout.Content.H}
	if bands := textBands(img, textBox, img.RGBAAt(1, 1)); len(bands) != 3 {
		t.Fatalf("loading card drew %d bars, want 3", len(bands))
	}
}

// TestScrollingCardLaysOutItsFirstFrame: a scrollable card's note list
// measures its rows in slices, so a content box that only knows the rows
// measured so far clips a picture to its top strip on the first frame. The
// card gives the content its viewport as a floor, so the first frame already
// holds the whole media box and the skeleton in it.
func TestScrollingCardLaysOutItsFirstFrame(t *testing.T) {
	dir := t.TempDir()
	fixtureImage(t, dir, "photo.png", 1200, 800, magenta)
	doc := markdownui.Parse("# Photo\n\nFirst paragraph with enough words to fill a line of the card.\n\nSecond paragraph so the picture sits below the first window the list measures.\n\n![photo](photo.png)\n")
	files := &heldFiles{gate: make(chan struct{}), started: make(chan struct{}, 1)}
	opts := markdownui.Options{BaseDir: dir, AssetRoot: dir, LocalFiles: files}
	var geom Geometry
	var layout Layout
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := ui.NewScrollState()
	model := ViewModel{
		Title: "Photo", Body: doc, Markdown: opts, Width: 300, Height: 300, MaxHeight: 300,
		Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: state},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(300)).Children(func() { Render(model) })
	}, 340, 340)
	tester.Frame()
	img := tester.Image()
	if tester.HasText("找不到") {
		t.Fatalf("a loading picture drew the missing-image band: %q", tester.Texts())
	}
	if len(layout.Blocks) == 0 {
		t.Fatal("the card measured no blocks")
	}
	box := layout.Blocks[len(layout.Blocks)-1]
	wantH := model.imageCap()
	if abs(box.H-wantH) > 1.5 {
		t.Fatalf("the picture's block is %.1f DIP tall on the first frame, want the %.1f DIP media box", box.H, wantH)
	}
	// The whole box is placeholder, not its top strip.
	skel := img.RGBAAt(int(box.X+box.W/2), int(box.Y+box.H/2))
	inner := ui.Rect{X: box.X + 2, Y: box.Y + 2, W: box.W - 4, H: box.H - 4}
	if _, n := colorBox(img, inner, skel, 3); n < int(inner.W*inner.H)*95/100 {
		t.Fatalf("the placeholder covers %d of %d pixels of the media box on the first frame", n, int(inner.W*inner.H))
	}
	// The content box already fills the viewport the card will show.
	if want := model.viewportMax() - 2*18; layout.Content.H < want-1 {
		t.Fatalf("the note's content is %.1f DIP tall on the first frame, want at least the %.1f DIP viewport", layout.Content.H, want)
	}
	close(files.gate)
}
