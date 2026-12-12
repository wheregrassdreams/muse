package workspace

import (
	"image"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestResultRowShowsItsThumbnailWhenItHasOne draws the three row states the
// pane has to tell apart: a picture that is ready, one still loading, and a
// Markdown note that never has one. The ready row is the picture edge to edge
// in the 40 DIP slot; the other two keep the tile and the type glyph.
func TestResultRowShowsItsThumbnailWhenItHasOne(t *testing.T) {
	const dark = true
	pic := image.NewRGBA(image.Rect(0, 0, 80, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			pic.SetRGBA(x, y, color.RGBA{R: 220, G: 30, B: 30, A: 255})
		}
	}
	bitmap := ui.NewBitmap(pic)
	st := newState()
	st.show()
	st.setQuery("needle")
	view := View{Availability: Ready, Results: []Result{
		{Path: "Assets/photo.png", Title: "Photo", PathLabel: "Assets/photo.png", Thumbnail: bitmap},
		{Path: "Assets/loading.png", Title: "Loading", PathLabel: "Assets/loading.png"},
		{Path: "Projects/Atlas/Overview.md", Title: "Overview", PathLabel: "Projects/Atlas/Overview.md"},
	}}
	var th ui.Theme
	tester := ui.NewTesterWith(func() {
		c := ui.Current()
		th = *c.Theme()
		render(&st, view, func(Action) {})
	}, 1200, 900, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
	tester.Frame()
	img := tester.Image()

	// The slot's centre is the picture's centre: cover-cropped to the square
	// and drawn at the slot's full 40 DIP.
	photo, ok := tester.Find("Photo")
	if !ok {
		t.Fatalf("the image row is missing; texts=%q", tester.Texts())
	}
	centre := pixel(img, int(photo.X-surface.rowPad-surface.slotSize/2), int(photo.Y+photo.H/2))
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	if want := (s.Color{R: 220, G: 30, B: 30, A: 255}); !nearColor(centre, want, 4) {
		t.Fatalf("the image row's slot centre = %+v, want the picture %+v", centre, want)
	}

	// A loading picture keeps the tile and the Image glyph: the slot is not
	// empty (the glyph draws ink) and it is not the red photograph.
	loading, ok := tester.Find("Loading")
	if !ok {
		t.Fatalf("the loading row is missing; texts=%q", tester.Texts())
	}
	left := int(loading.X-surface.rowPad-surface.slotSize) + 4
	tile := pixel(img, left, int(loading.Y+4))
	if want := over(theme.RowSelected(dark), theme.Paper(dark)); !nearColor(tile, want, 4) {
		t.Fatalf("the loading slot's tile = %+v, want %+v", tile, want)
	}
	if nearColor(pixel(img, int(loading.X-surface.rowPad-surface.slotSize/2), int(loading.Y+loading.H/2)), s.RGB(220, 30, 30), 30) {
		t.Fatal("the loading row drew a picture")
	}

	// A Markdown row keeps its Note glyph on the tile; its slot is never a
	// picture even if the view carried one by mistake.
	note, ok := tester.Find("Overview")
	if !ok {
		t.Fatalf("the Markdown row is missing; texts=%q", tester.Texts())
	}
	noteCentre := pixel(img, int(note.X-surface.rowPad-surface.slotSize/2), int(note.Y+note.H/2))
	if nearColor(noteCentre, s.RGB(220, 30, 30), 30) {
		t.Fatal("the Markdown row drew a thumbnail")
	}
	if nearColor(noteCentre, over(theme.RowSelected(dark), theme.Paper(dark)), 3) {
		t.Fatal("the Markdown row's slot is empty: the Note glyph is missing")
	}
	if th.Dark != dark {
		t.Fatalf("theme dark = %v", th.Dark)
	}
}
