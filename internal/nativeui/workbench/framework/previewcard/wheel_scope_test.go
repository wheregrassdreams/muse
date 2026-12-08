package previewcard

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
)

// floatingFixture builds a page with a card over it, its own scroll state
// and its measured layout.
func floatingFixture(t *testing.T, model ViewModel, cardScroll, pageScroll *ui.ScrollState) (*ui.Tester, *Layout) {
	t.Helper()
	var geom Geometry
	var layout Layout
	model.Geometry = &geom
	model.Measure = func(l Layout) { layout = l }
	model.Scroll.Floating = true
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(pageScroll).Children(func() {
			ui.Column(c).Gap(0).Children(func() {
				ui.Box(c).FillWidth().Height(150)
				ui.Box(c).Width(240).Children(func() { Render(c, model) })
				ui.Box(c).FillWidth().Height(900)
			})
		})
	}, 400, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if pageScroll.MaxY <= 0 {
		t.Fatal("the fixture page must scroll behind the card")
	}
	return tester, &layout
}

// TestFloatingCardOwnsTheWheelAtItsEdge: a card over a page takes the wheel
// in its padding as well as its viewport. The page keeps its offset.
func TestFloatingCardOwnsTheWheelAtItsEdge(t *testing.T) {
	cardScroll, pageScroll := &ui.ScrollState{}, &ui.ScrollState{}
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll: Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: cardScroll},
	}
	tester, layout := floatingFixture(t, model, cardScroll, pageScroll)

	// The card's own padding, outside the viewport it scrolls.
	x := layout.Card.X + 2
	y := layout.Card.Y + 2
	tester.Move(x, y)
	tester.Frame()
	tester.Scroll(x, y, 0, 40)
	tester.Frame()
	if cardScroll.Y <= 0 {
		t.Fatalf("the wheel on the card's pad did not scroll it: %+v", cardScroll)
	}
	if pageScroll.Y != 0 {
		t.Fatalf("the wheel on the card's pad moved the page to %v", pageScroll.Y)
	}

	// The viewport itself, to the card's end, then no further.
	x = layout.Viewport.X + layout.Viewport.W/2
	y = layout.Viewport.Y + layout.Viewport.H/2
	tester.Move(x, y)
	tester.Frame()
	tester.Scroll(x, y, 0, 8000)
	tester.Frame()
	if cardScroll.Y != cardScroll.MaxY || cardScroll.MaxY <= 0 {
		t.Fatalf("the card reached %v of %v", cardScroll.Y, cardScroll.MaxY)
	}
	tester.Scroll(x, y, 0, 120)
	tester.Frame()
	if pageScroll.Y != 0 || cardScroll.Y != cardScroll.MaxY {
		t.Fatalf("a wheel at the card's end moved the page: page %v, card %v/%v",
			pageScroll.Y, cardScroll.Y, cardScroll.MaxY)
	}
}

// TestFloatingCardWithNothingToScrollChangesNothing: a card whose note fits,
// and one that does not scroll at all, swallow the wheel. The page under them
// does not move.
func TestFloatingCardWithNothingToScrollChangesNothing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		doc     *markdownui.Doc
		enabled bool
	}{
		// A note that fits: the card scrolls, but has nowhere to go.
		{"short", markdownui.Parse("# Note\n\nOne short line.\n"), true},
		// A card drawn inert, as the grid's picture of a note is.
		{"inert", scrollDoc(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cardScroll, pageScroll := &ui.ScrollState{}, &ui.ScrollState{}
			model := ViewModel{
				Title: "Note", Body: tc.doc, Width: 240, Height: 300,
				MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
				Scroll: Scroll{Enabled: tc.enabled, State: cardScroll},
			}
			tester, layout := floatingFixture(t, model, cardScroll, pageScroll)
			x := layout.Viewport.X + layout.Viewport.W/2
			y := layout.Viewport.Y + layout.Viewport.H/2
			tester.Move(x, y)
			tester.Frame()
			tester.Scroll(x, y, 0, 300)
			tester.Frame()
			if pageScroll.Y != 0 {
				t.Fatalf("a wheel over a card with nothing to scroll moved the page to %v", pageScroll.Y)
			}
		})
	}
}

// TestFloatingCardShot writes the 2× frame of a card floating over an
// already scrolled page when TARN_SHOTS says where: the record of the bug,
// not an assertion. The card is an overlay, as a popover's is, so the page
// scrolls under it instead of carrying it.
func TestFloatingCardShot(t *testing.T) {
	dir := os.Getenv("TARN_SHOTS")
	if dir == "" {
		t.Skip("set TARN_SHOTS to write the frame")
	}
	var geom Geometry
	var layout Layout
	cardScroll, pageScroll := &ui.ScrollState{}, &ui.ScrollState{}
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 260, Height: 320,
		MaxHeight: 320, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: cardScroll, Floating: true},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(pageScroll).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Padding(24).Children(func() {
				ui.Text(c, "The page under the card").FontSize(22).TextColor(ui.Hex("#333333"))
				for i := 0; i < 18; i++ {
					ui.Text(c, "A line of the page that scrolls behind the card, long enough to wrap once and give the column a body.").
						FontSize(14).TextColor(ui.Hex("#555555")).Wrap()
				}
			})
		})
		ui.Overlay(c, func() {
			ui.Box(c).Absolute().Left(70).Top(90).Width(260).Children(func() {
				Render(c, model)
			})
		})
	}, 460, 520)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	tester.Scroll(230, 480, 0, 260)
	tester.Frame()
	tester.SetScale(2)
	x := layout.Viewport.X + layout.Viewport.W/2
	y := layout.Viewport.Y + layout.Viewport.H/2
	tester.Move(x, y)
	tester.Frame()
	pageBefore := pageScroll.Y
	tester.Scroll(x, y, 0, 120)
	tester.Frame()
	if pageScroll.Y == 0 || pageScroll.Y != pageBefore || cardScroll.Y == 0 {
		t.Fatalf("the record needs a scrolled page the card leaves alone: page %v then %v, card %v",
			pageBefore, pageScroll.Y, cardScroll.Y)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "card-over-scrolled-page.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tester.Image()); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
