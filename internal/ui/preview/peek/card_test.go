package peek

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
)

// fixtureImage writes a solid picture whose color a test can find in the
// frame, so a displayed box can be measured exactly.
func fixtureImage(t *testing.T, dir, name string, w, h int, fill color.RGBA) string {
	t.Helper()
	path := filepath.Join(dir, name)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fill)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

// imageOptions points the renderer at the fixture directory.
func imageOptions(dir string) markdownui.Options {
	return markdownui.Options{BaseDir: dir, AssetRoot: dir, LocalFiles: platform.NewLocalImageFiles()}
}

// magenta is the wide picture's color, cyan the small one's.
var (
	magenta = color.RGBA{R: 255, G: 0, B: 255, A: 255}
	cyan    = color.RGBA{R: 0, G: 200, B: 255, A: 255}
)

func boxOf(t *testing.T, img *image.RGBA, pred func(color.RGBA) bool) (x0, y0, x1, y1 int, found bool) {
	t.Helper()
	x0, y0, x1, y1 = img.Bounds().Dx(), img.Bounds().Dy(), -1, -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if pred(img.RGBAAt(x, y)) {
				x0, y0 = min(x0, x), min(y0, y)
				x1, y1 = max(x1, x), max(y1, y)
				found = true
			}
		}
	}
	return
}

// settle frames until every picture that can load has, then lays the frame
// out twice more so the boxes it measured are the ones it painted. A picture
// draws a skeleton while it decodes, so the decode queue's idleness — not a
// placeholder's text — is what says the wait is over.
func settle(t *testing.T, tester *ui.Tester) *image.RGBA {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var idle, missing int
	for {
		tester.Frame()
		pending, active := markdownui.ImageDecodeQueueStats()
		if pending == 0 && active == 0 {
			if tester.HasText("找不到") {
				// A missing source resolves before its first frame.
				if missing++; missing >= 2 {
					break
				}
			} else if idle++; idle >= 2 {
				break
			}
		} else {
			idle, missing = 0, 0
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	tester.Frame()
	return tester.Image()
}

// TestCardImagePolicyIsOneRule: in one grid, a 400 DIP picture and an 80 DIP
// picture follow the same rule — min(source width, content width) — centred
// on the content axis. The small one keeps its own size; the big one fits
// the card.
func TestCardImagePolicyIsOneRule(t *testing.T) {
	dir := t.TempDir()
	fixtureImage(t, dir, "wide.png", 400, 80, magenta)
	fixtureImage(t, dir, "small.png", 80, 60, cyan)
	big := markdownui.Parse("# Big\n\n![wide](wide.png)\n")
	small := markdownui.Parse("# Small\n\n![small](small.png)\n")
	const cardW = 200.0
	tester := ui.NewTester(func() {
		ui.Row().Style(s.Gap(20), s.Align(s.Start)).Children(func() {
			Render(ViewModel{
				Title: "Big", Body: big, Markdown: imageOptions(dir), Width: cardW, Height: 300,
				MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
			})
			Render(ViewModel{
				Title: "Small", Body: small, Markdown: imageOptions(dir), Width: cardW, Height: 300,
				MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
			})
		})
	}, 480, 380)
	img := settle(t, tester)

	isMagenta := func(c color.RGBA) bool { return c.R > 220 && c.G < 60 && c.B > 220 }
	isCyan := func(c color.RGBA) bool { return c.R < 60 && c.G > 160 && c.B > 220 }
	bx0, _, bx1, _, bigOK := boxOf(t, img, isMagenta)
	sx0, _, sx1, _, smallOK := boxOf(t, img, isCyan)
	if !bigOK || !smallOK {
		t.Fatalf("both fixture pictures must be drawn (big=%v small=%v)", bigOK, smallOK)
	}
	contentW := cardW - 2*Inset(GridSurface) - 2*ContentPaddingFor(cardW)
	// A `# ` title means the note starts with its H1; the cards have no
	// eyebrow, so the content box starts at the card's inset.
	contentX := Inset(GridSurface) + ContentPaddingFor(cardW)
	bigW, smallW := float32(bx1-bx0+1), float32(sx1-sx0+1)
	if bigW < contentW-1 || bigW > contentW+1 {
		t.Fatalf("a 400 DIP picture drew %.0f wide in a %.0f content box", bigW, contentW)
	}
	if smallW < 79 || smallW > 81 {
		t.Fatalf("an 80 DIP picture drew %.0f wide; it must keep its own size", smallW)
	}
	// Both are centred on the same axis: the content box's middle.
	bigCentre := float32(bx0) + bigW/2
	smallCentre := float32(sx0) + smallW/2
	wantBig := contentX + contentW/2
	wantSmall := cardW + 20 + contentX + contentW/2
	if abs(bigCentre-wantBig) > 1 || abs(smallCentre-wantSmall) > 1 {
		t.Fatalf("picture centres %.1f and %.1f, content centres %.1f and %.1f",
			bigCentre, smallCentre, wantBig, wantSmall)
	}
}

// inkRows returns the top of each run of ink rows in box, so a test can
// measure the line pitch of drawn text.
func inkRows(img *image.RGBA, box ui.Rect) []int {
	bg := img.RGBAAt(int(box.X+box.W-4), int(box.Y+2))
	var tops []int
	inInk := false
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		row := false
		for x := int(box.X); x < int(box.X+box.W); x++ {
			c := img.RGBAAt(x, y)
			if absInt(int(c.R)-int(bg.R))+absInt(int(c.G)-int(bg.G))+absInt(int(c.B)-int(bg.B)) > 24 {
				row = true
				break
			}
		}
		if row && !inInk {
			tops = append(tops, y)
		}
		inInk = row
	}
	return tops
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestCardDensitySetsTheLinePitch: the card's body leading is the density's
// multiple of the body size, and a card that does not ask for one keeps the
// renderer's 1.7.
func TestCardDensitySetsTheLinePitch(t *testing.T) {
	text := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen"
	doc := markdownui.Parse("# Note\n\n" + text + "\n")
	const width = 300.0
	for _, tc := range []struct {
		name    string
		density Density
		want    float32
	}{
		{"card", CardDensity, CardDensity.LineHeight},
		{"default", Density{}, DefaultDensity.LineHeight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var geom Geometry
			var layout Layout
			model := ViewModel{
				Title: "Note", Body: doc, Width: width, Density: tc.density,
				Images: CardImages, Surface: GridSurface, Geometry: &geom,
				Measure: func(l Layout) { layout = l },
			}
			tester := ui.NewTester(func() {
				ui.Column().Style(s.Width(width)).Children(func() { Render(model) })
			}, float32(width)+40, 600)
			for i := 0; i < 3; i++ {
				tester.Frame()
			}
			// The H1 is part of the body list; the paragraph's own lines
			// are its last two bands.
			tops := inkRows(tester.Image(), layout.Body)
			if len(tops) < 3 {
				t.Fatalf("the paragraph did not wrap into two visible lines: %v", tops)
			}
			body := 10 * float32(1.05) // width 252 clamps the type scale at 1.05
			pitch := float32(tops[len(tops)-1] - tops[len(tops)-2])
			want := body * tc.want
			if pitch < want-1.5 || pitch > want+1.5 {
				t.Fatalf("line pitch %.1f, want %.1f (density %.2f of %.1f DIP)", pitch, want, tc.want, body)
			}
		})
	}
}

// TestEstimateHeightMatchesTheDrawnCard: the estimate the masonry trusts is
// what the card draws, with a picture and without one.
func TestEstimateHeightMatchesTheDrawnCard(t *testing.T) {
	dir := t.TempDir()
	fixtureImage(t, dir, "photo.png", 400, 300, magenta)
	cases := []struct {
		name string
		doc  *markdownui.Doc
		opts markdownui.Options
	}{
		{"text", markdownui.Parse("# Note\n\nA short paragraph with a few words in it.\n"), markdownui.Options{}},
		{"image", markdownui.Parse("# Note\n\nBefore the picture.\n\n![photo](photo.png)\n"), imageOptions(dir)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := ViewModel{
				Title: "Note", Body: tc.doc, Markdown: tc.opts,
				Width: 240, MaxHeight: 320,
				Density: CardDensity, Images: CardImages, Surface: GridSurface,
			}
			want := EstimateHeight(model)
			var geom Geometry
			var layout Layout
			model.Geometry = &geom
			model.Measure = func(l Layout) { layout = l }
			tester := ui.NewTester(func() {
				ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
			}, 320, 700)
			settle(t, tester)
			if abs(layout.Card.H-want) > 2 {
				t.Fatalf("%s: estimate %.1f, card is %.1f tall", tc.name, want, layout.Card.H)
			}
		})
	}
}

// scrollDoc is long enough to overflow a small card.
func scrollDoc() *markdownui.Doc {
	source := "# Long note\n\n"
	for i := 0; i < 14; i++ {
		source += "A paragraph of the long note, with enough words to wrap a line and give the viewport somewhere to scroll.\n\n"
	}
	return markdownui.Parse(source)
}

// renderScrollCard draws the long note in a scrollable card and reports its
// measured layout.
func renderScrollCard(t *testing.T, actions *[]Action, offset *float32) (*ui.Tester, Layout) {
	t.Helper()
	var geom Geometry
	var layout Layout
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := ui.NewScrollState()
	var indicator scrollbar.Indicator
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: state, Indicator: &indicator},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
		Dispatch: func(a Action) {
			if actions != nil {
				*actions = append(*actions, a)
			}
			if a.Kind == Scrolled && offset != nil {
				*offset = a.Offset
			}
		},
	}
	tester := ui.NewTester(func() {
		model.Scroll.Offset = *offset
		ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
	}, 320, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	return tester, layout
}

// TestScrollbarSitsInTheCardGutter: the bar is against the viewport's edge,
// in the small card padding's gutter, not inset by the reading padding and
// not over the text. It shows from the wheel, not from the pointer being
// over the card.
func TestScrollbarSitsInTheCardGutter(t *testing.T) {
	offset := float32(0)
	tester, layout := renderScrollCard(t, nil, &offset)
	tester.Scroll(ui.Point{X: layout.Viewport.X + layout.Viewport.W/2, Y: layout.Viewport.Y + layout.Viewport.H/2}, 0, 120)
	tester.Frame()
	img := tester.Image()
	paper := img.RGBAAt(int(layout.Viewport.X+2), int(layout.Viewport.Y+layout.Viewport.H/2))
	x0, y0, x1, y1 := int(layout.Viewport.X+layout.Viewport.W), 0, -1, 0
	// The bar paints in the card's gutter, past the viewport's edge; the
	// card's own hairline sits one DIP further out and is not the bar.
	scanRight := int(layout.Card.X+layout.Card.W) - 1
	for y := int(layout.Viewport.Y + layout.Viewport.H/4); y < int(layout.Viewport.Y+3*layout.Viewport.H/4); y++ {
		for x := scanRight - 16; x < scanRight; x++ {
			c := img.RGBAAt(x, y)
			if absInt(int(c.R)-int(paper.R))+absInt(int(c.G)-int(paper.G))+absInt(int(c.B)-int(paper.B)) > 12 {
				x0, x1 = min(x0, x), max(x1, x)
				y0, y1 = min(y0, y), max(y1, y)
			}
		}
	}
	if x1 < 0 {
		t.Fatal("no scrollbar was painted while the wheel moved the card")
	}
	bar := ui.Rect{X: float32(x0), Y: float32(y0), W: float32(x1 - x0 + 1), H: float32(y1 - y0 + 1)}
	textRight := layout.Content.X + layout.Content.W - DefaultContentPadding
	if bar.X < textRight {
		t.Fatalf("scrollbar %+v starts over the text box (right edge %.1f)", bar, textRight)
	}
	// The bar's own 3 DIP inset is the Obsidian-like gap: it lands just
	// inside the card's edge, not the reading padding.
	if inset := layout.Card.X + layout.Card.W - (bar.X + bar.W); inset < 2 || inset > 4 {
		t.Fatalf("scrollbar %+v sits %.1f DIPs inside the card's edge, want about 3",
			bar, inset)
	}
}

// TestScrollEdgeSpansTheViewport: the fade belongs to the content viewport,
// so it is as wide as the scroll area, not the padded text column — less the
// scrollbar's band, which it must never wash out.
func TestScrollEdgeSpansTheViewport(t *testing.T) {
	offset := float32(0)
	_, layout := renderScrollCard(t, nil, &offset)
	if !layout.Scrolls {
		t.Fatal("the fixture note must overflow its card")
	}
	if layout.FadeBottom.W <= 0 {
		t.Fatal("a clipped card draws no fade at its foot")
	}
	if abs(layout.FadeBottom.X-layout.Viewport.X) > 0.5 ||
		abs(layout.FadeBottom.W-(layout.Viewport.W-fadeBarBand)) > 0.5 {
		t.Fatalf("fade %+v, viewport %+v: the fade must span the viewport less the bar band",
			layout.FadeBottom, layout.Viewport)
	}
	if want := layout.Card.W - 2*Inset(GridSurface); abs(layout.Viewport.W-want) > 0.5 {
		t.Fatalf("viewport is %.1f wide, want the card less its %.0f DIP padding (%.1f)",
			layout.Viewport.W, Inset(GridSurface), want)
	}
}

// TestEdgeFadeLeavesTheScrollbarAlone: the fade dims the note where it is
// clipped at the viewport's foot, but the scrollbar painted over that band
// keeps its colour. The thumb's end must not fade into the paper.
func TestEdgeFadeLeavesTheScrollbarAlone(t *testing.T) {
	var geom Geometry
	var layout Layout
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := ui.NewScrollState()
	var indicator scrollbar.Indicator
	offset := float32(0)
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: state, Indicator: &indicator},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		model.Scroll.Offset = offset
		ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
	}, 320, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	tester.MoveTo(ui.Point{X: layout.Card.X + layout.Card.W/2, Y: layout.Card.Y + layout.Card.H/2})
	tester.Frame()
	// Near the end, so the thumb's foot crosses the bottom fade band.
	offset = max(state.MaxY()-2, 0)
	tester.Frame()
	tester.Frame()

	img := tester.Image()
	paper := img.RGBAAt(int(layout.Viewport.X+2), int(layout.Viewport.Y+2))
	differs := func(a color.RGBA) bool {
		return absInt(int(a.R)-int(paper.R))+absInt(int(a.G)-int(paper.G))+absInt(int(a.B)-int(paper.B)) > 12
	}
	// The bar is the only ink in the card's right gutter.
	barX0, barY0, barX1, barY1 := int(layout.Card.X+layout.Card.W), -1, -1, -1
	for y := int(layout.Viewport.Y) + 2; y < int(layout.Viewport.Y+layout.Viewport.H)-1; y++ {
		for x := int(layout.Card.X+layout.Card.W) - 16; x < int(layout.Card.X+layout.Card.W); x++ {
			if differs(img.RGBAAt(x, y)) {
				barX0, barY0, barX1, barY1 = min(barX0, x), min(barY0, y), max(barX1, x), max(barY1, y)
			}
		}
	}
	if barX1 < 0 || barY1-barY0 < 30 {
		t.Fatalf("no scrollbar thumb was painted near the viewport's foot: %+v", layout.Viewport)
	}
	foot := int(layout.Viewport.Y + layout.Viewport.H)
	if barY1 < foot-22 {
		t.Fatalf("the thumb ends at %d, above the %d DIP fade band (foot %d)", barY1, 22, foot)
	}
	barX := (barX0 + barX1) / 2
	inBand := img.RGBAAt(barX, foot-6)
	above := img.RGBAAt(barX, foot-36)
	t.Logf("thumb at the fade band %v, above it %v", inBand, above)
	if absInt(int(inBand.R)-int(above.R)) > 2 ||
		absInt(int(inBand.G)-int(above.G)) > 2 ||
		absInt(int(inBand.B)-int(above.B)) > 2 {
		t.Fatalf("the thumb fades at its foot: %v in the fade band, %v above it", inBand, above)
	}

	// The fade still dims the note: ink in its band is closer to the paper
	// than the same text just above it.
	darkest := func(y0, y1 int) int {
		best := 255
		for y := y0; y < y1; y++ {
			for x := int(layout.Viewport.X) + 2; x < int(layout.Viewport.X+layout.Viewport.W)-fadeBarBand-2; x++ {
				c := img.RGBAAt(x, y)
				if l := (int(c.R) + int(c.G) + int(c.B)) / 3; l < best {
					best = l
				}
			}
		}
		return best
	}
	band := darkest(foot-10, foot-1)
	clear := darkest(foot-60, foot-30)
	if band <= clear+10 {
		t.Fatalf("ink under the fade is as dark as ink above it: %d vs %d", band, clear)
	}

	// The card is opaque and the fade's tint is the paper it is drawn on, so
	// the band is the card's own colour: an opaque surface gains nothing from
	// the mask the translucent ones need.
	faded := img.RGBAAt(int(layout.Viewport.X)+2, foot-2)
	t.Logf("card band %v, card paper %v", faded, paper)
	if absInt(int(faded.R)-int(paper.R)) > 3 ||
		absInt(int(faded.G)-int(paper.G)) > 3 ||
		absInt(int(faded.B)-int(paper.B)) > 3 {
		t.Fatalf("the fade band is %v, not the paper %v: the tint does not equal the surface", faded, paper)
	}
}

// TestCardPaddingIsBothLayers: a card that does not scroll keeps the card
// padding and the reading padding, and a bare card keeps only what it sets.
func TestCardPaddingIsBothLayers(t *testing.T) {
	doc := markdownui.Parse("# Note\n\nA short paragraph.\n")
	for _, tc := range []struct {
		name    string
		surface Surface
		want    float32
	}{
		{"paper", GridSurface, Inset(GridSurface) + DefaultContentPadding},
		{"bare", Surface{}, DefaultCardPadding + DefaultContentPadding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var geom Geometry
			var layout Layout
			model := ViewModel{
				Title: "Note", Body: doc, Width: 240, Height: 300, Surface: tc.surface,
				Density: CardDensity, Images: CardImages, Geometry: &geom,
				Measure: func(l Layout) { layout = l },
			}
			if tc.name == "bare" {
				model.CardPadding, model.ContentPaddingX, model.ContentPaddingY = DefaultCardPadding, DefaultContentPadding, DefaultContentPadding
			}
			tester := ui.NewTester(func() {
				ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
			}, 320, 500)
			for i := 0; i < 3; i++ {
				tester.Frame()
			}
			left := layout.Content.X + DefaultContentPadding - layout.Card.X
			right := layout.Card.X + layout.Card.W - (layout.Content.X + layout.Content.W - DefaultContentPadding)
			if abs(left-tc.want) > 0.5 || abs(right-tc.want) > 0.5 {
				t.Fatalf("%s card insets %.1f/%.1f, want %.1f each side", tc.name, left, right, tc.want)
			}
		})
	}
}

// TestToBlockLandsAtTheRequestedAlignment: a host asks for a block, and the
// card brings it to the viewport's top, middle or bottom.
func TestToBlockLandsAtTheRequestedAlignment(t *testing.T) {
	const block = 8
	for _, tc := range []struct {
		name  string
		align Align
		check func(block, viewport ui.Rect) float32
	}{
		{"top", AlignTop, func(b, v ui.Rect) float32 { return b.Y - v.Y }},
		{"center", AlignCenter, func(b, v ui.Rect) float32 {
			return (b.Y + b.H/2) - (v.Y + v.H/2)
		}},
		{"bottom", AlignBottom, func(b, v ui.Rect) float32 { return (b.Y + b.H) - (v.Y + v.H) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var geom Geometry
			var layout Layout
			var actions []Action
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			model := ViewModel{
				Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
				MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
				Scroll: Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: ui.NewScrollState(),
					To: &ScrollTarget{Block: block, Align: tc.align}},
				Geometry: &geom, Measure: func(l Layout) { layout = l },
				Dispatch: func(a Action) { actions = append(actions, a) },
			}
			tester := ui.NewTester(func() {
				ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
			}, 320, 500)
			for i := 0; i < 4; i++ {
				tester.Frame()
			}
			if len(layout.Blocks) <= block {
				t.Fatalf("blocks not measured: %d", len(layout.Blocks))
			}
			if d := tc.check(layout.Blocks[block], layout.Viewport); d < -2 || d > 2 {
				t.Fatalf("block %d is %.1f DIPs from the %s alignment, want 0", block, d, tc.name)
			}
			sawScrolled := false
			for _, a := range actions {
				if a.Kind == Scrolled && a.Offset > 0 {
					sawScrolled = true
				}
			}
			if !sawScrolled {
				t.Fatalf("no Scrolled action reported the target: %+v", actions)
			}
		})
	}
}

// TestScrollReportsOneMove: a pointer move produces one Scrolled and one
// Visible action, not one per frame.
func TestScrollReportsOneMove(t *testing.T) {
	var actions []Action
	offset := float32(0)
	tester, layout := renderScrollCard(t, &actions, &offset)
	actions = nil
	tester.MoveTo(ui.Point{X: layout.Viewport.X + layout.Viewport.W/2, Y: layout.Viewport.Y + layout.Viewport.H/2})
	tester.Frame()
	tester.Scroll(ui.Point{X: layout.Viewport.X + layout.Viewport.W/2, Y: layout.Viewport.Y + layout.Viewport.H/2}, 0, 40)
	tester.Frame()
	scrolled, visible := 0, 0
	for _, a := range actions {
		switch a.Kind {
		case Scrolled:
			scrolled++
			if a.Max <= 0 || a.Progress < 0 || a.Progress > 1 {
				t.Fatalf("Scrolled %+v has no usable range", a)
			}
		case Visible:
			visible++
			if len(a.Blocks) == 0 {
				t.Fatalf("Visible %+v names no block", a)
			}
		}
	}
	if scrolled != 1 || visible != 1 {
		t.Fatalf("one move reported %d Scrolled and %d Visible: %+v", scrolled, visible, actions)
	}
	moved := offset
	if moved <= 0 {
		t.Fatalf("the reported offset did not move: %.1f", moved)
	}
	tester.Frame()
	if len(actions) != 2 {
		t.Fatalf("a settled frame reported again: %+v", actions[2:])
	}
}

// TestSourceMarkPaintsThePassage: a mark tints the passage's own rect and
// nothing else.
func TestSourceMarkPaintsThePassage(t *testing.T) {
	doc := markdownui.Parse("Plain opening line.\n\nMarked passage here.\n")
	marked := "Marked passage here."
	var geom Geometry
	var layout Layout
	model := ViewModel{
		Body: doc, Width: 240, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Marks:    []Mark{{Block: 1, Start: 0, End: len([]rune(marked)), Kind: MarkSource, Tone: s.RGBA(255, 0, 0, 0.25)}},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(240)).Children(func() { Render(model) })
	}, 320, 400)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	first, ok := tester.Find("Plain opening line.")
	if !ok {
		t.Fatalf("the unmarked paragraph is missing: %q", tester.Texts())
	}
	img := tester.Image()
	x0, y0, x1, y1 := img.Bounds().Dx(), img.Bounds().Dy(), -1, -1
	for y := int(layout.Body.Y); y < int(layout.Body.Y+layout.Body.H); y++ {
		for x := int(layout.Body.X); x < int(layout.Body.X+layout.Body.W); x++ {
			c := img.RGBAAt(x, y)
			if int(c.R) > int(c.G)+18 && int(c.R) > int(c.B)+18 && c.R > 180 {
				x0, x1 = min(x0, x), max(x1, x)
				y0, y1 = min(y0, y), max(y1, y)
			}
		}
	}
	if x1 < 0 {
		t.Fatal("the source mark painted nothing")
	}
	if float32(y0) <= first.Y+first.H {
		t.Fatalf("the mark starts at y=%d, above the passage (first paragraph ends at %.1f)", y0, first.Y+first.H)
	}
	if float32(x0) < first.X-2 || float32(x1) > layout.Body.X+layout.Body.W+2 {
		t.Fatalf("the mark spans x %d..%d, outside the passage's column", x0, x1)
	}
	if y1-y0 > 40 {
		t.Fatalf("the mark is %d rows tall, more than the passage's line", y1-y0+1)
	}
}

// TestWheelStaysInsideTheCard: a wheel over a scrolling card moves the card
// and leaves the page behind it where it was, both while the card can still
// scroll and once it has reached an end.
func TestWheelStaysInsideTheCard(t *testing.T) {
	var geom Geometry
	var layout Layout
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	cardScroll, mainScroll := ui.NewScrollState(), ui.NewScrollState()
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: cardScroll},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(mainScroll).Children(func() {
			ui.Column().Style(s.Gap(0)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(150))
				ui.Box().Style(s.Width(240)).Children(func() { Render(model) })
				ui.Box().Style(s.Width(s.Fill), s.Height(900))
			})
		})
	}, 400, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if mainScroll.MaxY() <= 0 {
		t.Fatal("the fixture page must scroll behind the card")
	}
	x := layout.Viewport.X + layout.Viewport.W/2
	y := layout.Viewport.Y + layout.Viewport.H/2
	tester.MoveTo(ui.Point{X: x, Y: y})
	tester.Frame()

	// The card can move: it takes the wheel and the page stays put.
	tester.Scroll(ui.Point{X: x, Y: y}, 0, 40)
	tester.Frame()
	if cardScroll.Y() <= 0 {
		t.Fatalf("the wheel did not scroll the card: %+v", cardScroll)
	}
	if mainScroll.Y() != 0 {
		t.Fatalf("the wheel chained to the page at %.1f", mainScroll.Y())
	}

	// At the card's end the wheel is swallowed, not passed on.
	tester.Scroll(ui.Point{X: x, Y: y}, 0, 5000)
	tester.Frame()
	if cardScroll.MaxY() <= 0 || cardScroll.Y() != cardScroll.MaxY() {
		t.Fatalf("the card did not reach its end: %+v", cardScroll)
	}
	tester.Scroll(ui.Point{X: x, Y: y}, 0, 120)
	tester.Frame()
	if mainScroll.Y() != 0 || cardScroll.Y() != cardScroll.MaxY() {
		t.Fatalf("a wheel at the card's end moved the page: page %.1f card %.1f/%.1f",
			mainScroll.Y(), cardScroll.Y(), cardScroll.MaxY())
	}

	// And at the card's top, scrolling up is swallowed too.
	tester.Scroll(ui.Point{X: x, Y: y}, 0, -5000)
	tester.Frame()
	tester.Scroll(ui.Point{X: x, Y: y}, 0, -120)
	tester.Frame()
	if mainScroll.Y() != 0 || cardScroll.Y() != 0 {
		t.Fatalf("a wheel at the card's top moved the page: page %.1f card %.1f",
			mainScroll.Y(), cardScroll.Y())
	}
}

// TestExpandAffordanceSitsOnTheCardsPad: the control shows on hover, in the
// card's own top-right pad rather than in its hairline gutter, and its field
// is a grid-sized hit box whose right edge clears the scrollbar's lane.
func TestExpandAffordanceSitsOnTheCardsPad(t *testing.T) {
	var geom Geometry
	var layout Layout
	expanded := 0
	model := ViewModel{
		Title: "Note", Body: markdownui.Parse("# Note\n\nA short paragraph.\n"),
		// The hover popover's own shape: a bare card inside the popover's
		// paper, with 24 DIP of side reading pad and 18 above and below.
		Width: 420, Height: 460, CardPadding: 3,
		ContentPaddingX: 24, ContentPaddingY: 18,
		Density: CardDensity, Images: CardImages,
		Scroll:   Scroll{Enabled: true, Scrollbar: true},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
		OnExpand: func() { expanded++ }, ExpandLabel: "Expand",
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Padding(30)).Children(func() { Render(model) })
	}, 500, 540)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if _, ok := tester.Find("Expand"); ok {
		t.Fatal("the expand affordance showed while the card was not hovered")
	}
	tester.MoveTo(ui.Point{X: layout.Card.X + layout.Card.W/2, Y: layout.Card.Y + layout.Card.H/2})
	tester.Frame()
	// The layout reports committed rects, so the glyph's box is one frame
	// behind the frame that first drew it.
	tester.Frame()
	field, ok := tester.Find("Expand")
	if !ok {
		t.Fatalf("the expand affordance did not show on hover: %q", tester.Texts())
	}
	// The field is the sidebar's small-control square on the 4 DIP grid, and
	// the glyph sits centred inside it.
	if expandButton%4 != 0 {
		t.Fatalf("expand field is %d DIP, not on the 4 DIP grid", expandButton)
	}
	if field.W != expandButton || field.H != expandButton {
		t.Fatalf("expand field %+.1fx%.1f, want %dx%d", field.W, field.H, expandButton, expandButton)
	}
	if expandRadius != 12 {
		t.Fatalf("expand radius %d, want the sidebar actions' 12", expandRadius)
	}
	if layout.Expand.W != expandIcon || layout.Expand.H != expandIcon {
		t.Fatalf("expand glyph %+.1fx%.1f, want %dx%d", layout.Expand.W, layout.Expand.H, expandIcon, expandIcon)
	}
	left, right := layout.Expand.X-field.X, field.X+field.W-(layout.Expand.X+layout.Expand.W)
	top, bottom := layout.Expand.Y-field.Y, field.Y+field.H-(layout.Expand.Y+layout.Expand.H)
	if abs(left-right) > 0.5 || abs(top-bottom) > 0.5 {
		t.Fatalf("expand glyph %+v is not centred in its field %+v: %.1f/%.1f, %.1f/%.1f",
			layout.Expand, field, left, right, top, bottom)
	}
	card, padX, padY := model.pads()
	rightInset := layout.Card.X + layout.Card.W - (field.X + field.W)
	topInset := field.Y - layout.Card.Y
	if field.X <= layout.Card.X || field.X+field.W > layout.Card.X+layout.Card.W ||
		field.Y < layout.Card.Y || field.Y+field.H > layout.Card.Y+layout.Card.H {
		t.Fatalf("expand field %+v is outside the card %+v", field, layout.Card)
	}
	if rightInset < padX || rightInset < card {
		t.Fatalf("expand field sits %.1f DIPs from the card's right edge, want at least its %.1f DIP pad",
			rightInset, padX)
	}
	if abs(rightInset-padX) > 0.5 {
		t.Fatalf("expand field sits %.1f DIPs from the card's right edge, want the card's %.1f DIP pad",
			rightInset, padX)
	}
	if topInset < padY || abs(topInset-padY) > 0.5 {
		t.Fatalf("expand field sits %.1f DIPs from the card's top edge, want the card's %.1f DIP pad",
			topInset, padY)
	}
	// The field's right edge has to clear the scrollbar's whole lane: the
	// lane is the outermost 12 DIP of the card, so the inset must be larger.
	if rightInset <= scrollbarLane {
		t.Fatalf("expand field sits %.1f DIPs from the card's right edge, inside the scrollbar lane (%d)",
			rightInset, scrollbarLane)
	}
	if field.X+field.W >= layout.Card.X+layout.Card.W-scrollbarLane {
		t.Fatalf("expand field ends at %.1f, at or past the scrollbar lane's left edge %.1f",
			field.X+field.W, layout.Card.X+layout.Card.W-scrollbarLane)
	}
	if field.X <= layout.Card.X+layout.Card.W/2 || field.Y >= layout.Card.Y+layout.Card.H/2 {
		t.Fatalf("expand field %+v is not at the card's top right", field)
	}
	if err := tester.Click("Expand"); err != nil {
		t.Fatal(err)
	}
	if expanded != 1 {
		t.Fatalf("clicking the expand affordance reported %d expansions, want 1", expanded)
	}
}

// TestExpandInkLiftsFromTheSidebarActionInk: the glyph rests at the sidebar's
// action ink (white 60% dark) and lifts to 85% under the pointer.
func TestExpandInkLiftsFromTheSidebarActionInk(t *testing.T) {
	for _, dark := range []bool{false, true} {
		rest := expandInk(dark, 0)
		lit := expandInk(dark, 1)
		wantRest := theme.SidebarActionIcon(dark)
		if rest != wantRest {
			t.Fatalf("dark=%t resting ink = %#v, want the sidebar action ink %#v", dark, rest, wantRest)
		}
		if rest.A >= lit.A {
			t.Fatalf("dark=%t resting ink alpha %d did not lift under the pointer (%d)", dark, rest.A, lit.A)
		}
		if want := 217; abs(float32(lit.A)-float32(want)) > 1 {
			t.Fatalf("dark=%t hovered ink alpha %d, want about 85%% (%d)", dark, lit.A, want)
		}
	}
	// The dark appearance is the one the 60% resting value names.
	if got := expandInk(true, 0).A; abs(float32(got)-0.60*255) > 1 {
		t.Fatalf("dark resting ink alpha %d, want 60%%", got)
	}
}

// TestGridCardKeepsItsWidthDerivedMiniature: the grid names no ramp, so the
// card derives one from its column width once, and its type stays exactly the
// miniature it has always drawn. These are the pixels the grid must keep.
func TestGridCardKeepsItsWidthDerivedMiniature(t *testing.T) {
	cases := []struct {
		width                        float32
		body, title, meta, footerDIP float32
	}{
		// A 300 DIP card spends the full 18 DIP reading padding: a 256 DIP
		// content box, which clamps the scale at its 1.05 ceiling, so body
		// 10.5, title 23.1, eyebrow 9.975.
		{300, 10.5, 23.1, 9.975, 9.975},
		// 185 DIP spends 12.95: a 151.1 DIP content box, scale 151.1/180.
		{185, 8.3944, 18.4678, 7.9747, 7.9747},
		// 200 DIP spends 14: a 164 DIP content box, scale 164/180.
		{200, 9.1111, 20.0444, 8.6556, 8.6556},
		// 160 DIP spends 11.2: a 129.6 DIP content box, scale 129.6/180.
		{160, 7.2, 15.84, 6.84, 6.84},
	}
	for _, tc := range cases {
		model := ViewModel{
			Width: tc.width, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		}
		for _, size := range []struct {
			name      string
			got, want float32
		}{
			{"body", model.BodySize(), tc.body},
			{"title", model.TitleSize(), tc.title},
			{"meta", model.MetaSize(), tc.meta},
			{"footer", model.FooterSize(), tc.footerDIP},
		} {
			if abs(size.got-size.want) > 0.001 {
				t.Fatalf("width %.0f: %s %.4f DIP, want %.4f DIP", tc.width, size.name, size.got, size.want)
			}
		}
	}
}

// TestCardDrawsTheRampItIsGiven: a host that names a ramp gets exactly those
// four sizes, and a ramp that names only the body keeps the card's own chrome
// proportions instead of a factor multiplied into everything.
func TestCardDrawsTheRampItIsGiven(t *testing.T) {
	model := ViewModel{
		Width: 300, TypeRamp: TypeRamp{Body: 14.4, Title: 20.16, Meta: 10.368, Footer: 10.368},
	}
	for _, size := range []struct {
		name      string
		got, want float32
	}{
		{"body", model.BodySize(), 14.4},
		{"title", model.TitleSize(), 20.16},
		{"meta", model.MetaSize(), 10.368},
		{"footer", model.FooterSize(), 10.368},
	} {
		if abs(size.got-size.want) > 0.0005 {
			t.Fatalf("%s %.4f DIP, want %.4f DIP", size.name, size.got, size.want)
		}
	}
	bodyOnly := ViewModel{Width: 300, TypeRamp: TypeRamp{Body: 14.4}}
	wantTitle := min(float32(14.4)*1.4, 24)
	wantMeta := float32(14.4) * 0.72
	if abs(bodyOnly.TitleSize()-wantTitle) > 0.0005 || abs(bodyOnly.MetaSize()-wantMeta) > 0.0005 ||
		abs(bodyOnly.FooterSize()-wantMeta) > 0.0005 {
		t.Fatalf("body-only ramp drew title %.4f meta %.4f footer %.4f, want %.4f/%.4f/%.4f",
			bodyOnly.TitleSize(), bodyOnly.MetaSize(), bodyOnly.FooterSize(), wantTitle, wantMeta, wantMeta)
	}
}

// TestEstimateHeightReadsTheRamp: the estimate and the drawn card take the
// chrome from one source, so the height the masonry trusts is the chrome the
// host named.
func TestEstimateHeightReadsTheRamp(t *testing.T) {
	model := ViewModel{
		SectionLabel: "folder", Title: "Note", Footer: "foot",
		Width: 300, Surface: Surface{}, CardPadding: 3, ContentPaddingX: 18, ContentPaddingY: 18,
		TypeRamp: TypeRamp{Body: 14.4, Title: 20.16, Meta: 10.368, Footer: 10.368},
	}
	// A bare card's outer padding, then each chrome part at the ramp's size.
	const outerPads = 2 * (3 + 18)
	chrome := float32(10.368)*1.2 + eyebrowGap + 20.16*1.3 + titleGap + footerGap + 10.368*1.2
	if got := EstimateHeight(model); abs(got-(outerPads+chrome)) > 0.01 {
		t.Fatalf("estimate %.2f with the ramp's chrome, want %.2f", got, outerPads+chrome)
	}
	model.TypeRamp = TypeRamp{Body: 14.4, Title: 24, Meta: 10.368, Footer: 10.368}
	if got := EstimateHeight(model); got <= outerPads+chrome {
		t.Fatalf("a taller title did not raise the estimate: %.2f", got)
	}
}

// TestRampSetsTheDrawnLinePitch: the drawn paragraph's pitch is the ramp's
// body times the card's leading, so a golden number pins the whole ladder.
func TestRampSetsTheDrawnLinePitch(t *testing.T) {
	text := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen"
	doc := markdownui.Parse("# Note\n\n" + text + "\n")
	const width = 300.0
	const body = 14.4
	var geom Geometry
	var layout Layout
	model := ViewModel{
		Title: "Note", Body: doc, Width: width, Density: CardDensity,
		Images: CardImages, Surface: GridSurface,
		TypeRamp: TypeRamp{Body: body, Title: 20.16, Meta: 10.368, Footer: 10.368},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(width)).Children(func() { Render(model) })
	}, float32(width)+40, 600)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	tops := inkRows(tester.Image(), layout.Body)
	if len(tops) < 3 {
		t.Fatalf("the paragraph did not wrap into two visible lines: %v", tops)
	}
	pitch := float32(tops[len(tops)-1] - tops[len(tops)-2])
	want := body * CardDensity.LineHeight
	if pitch < want-1.5 || pitch > want+1.5 {
		t.Fatalf("line pitch %.1f, want %.1f (%.2f of %.1f DIP)", pitch, want, CardDensity.LineHeight, body)
	}
}

// TestCardHeadingsFollowTheCardsOwnRatio: a note's own headings inside a card
// with a page-sized body take the card's ratios, not the page's 2.5x masthead,
// and the drawn heading is the size the estimate reserved.
func TestCardHeadingsFollowTheCardsOwnRatio(t *testing.T) {
	doc := markdownui.Parse("## A section\n\nBody text.\n")
	var geom Geometry
	var layout Layout
	model := ViewModel{
		Body: doc, Width: 420,
		TypeRamp: TypeRamp{Body: 14.4, Title: 20.16, Meta: 10.368, Footer: 10.368},
		Density:  CardDensity, Images: CardImages, Surface: Surface{},
		CardPadding: 3, ContentPaddingX: 18, ContentPaddingY: 18,
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	if got := model.HeadingSize(2); abs(got-20.88) > 0.001 {
		t.Fatalf("card H2 %.2f DIP, want 20.88 (1.45 x 14.4)", got)
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(420)).Children(func() { Render(model) })
	}, 480, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	heading, ok := tester.Find("## A section")
	if !ok {
		heading, ok = tester.Find("A section")
	}
	if !ok {
		t.Fatalf("the card's heading was not drawn: %q", tester.Texts())
	}
	// The heading's line box is its size times the heading leading (1.25).
	if want := float32(20.88 * 1.25); abs(heading.H-want) > 1.5 {
		t.Fatalf("drawn H2 is %.1f DIP tall, want about %.1f", heading.H, want)
	}
	_ = layout
}

// TestReadingPaddingFollowsTheCardWidth: a small card spends less of its width
// on margins than a page-sized one, and the estimate and the drawn card take
// the padding from the same place.
func TestReadingPaddingFollowsTheCardWidth(t *testing.T) {
	doc := markdownui.Parse("# Note\n\none two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen\n")
	cases := []struct {
		width float32
		want  float32
	}{
		// 0.07 x 185 = 12.95, between the 10 DIP floor and the 18 DIP page.
		{185, 12.95},
		{300, 18},
		{420, 18},
	}
	for _, tc := range cases {
		var geom Geometry
		var layout Layout
		model := ViewModel{
			Title: "Note", Body: doc, Width: tc.width,
			Density: CardDensity, Images: CardImages, Surface: GridSurface,
			Geometry: &geom, Measure: func(l Layout) { layout = l },
		}
		tester := ui.NewTester(func() {
			// TODO(mygo 1.0): .Width(tc.width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(tc.width)).Children(func() { Render(model) })
		}, float32(tc.width)+80, 700)
		for i := 0; i < 3; i++ {
			tester.Frame()
		}
		// The note's first line starts at the reading padding inside the
		// viewport's inset.
		first, ok := tester.Find("Note")
		if !ok {
			t.Fatalf("width %.0f: the note's heading was not drawn: %q", tc.width, tester.Texts())
		}
		pad := first.X - layout.Card.X - Inset(GridSurface)
		if abs(pad-tc.want) > 0.51 {
			t.Fatalf("width %.0f: %.2f DIP reading padding, want %.2f", tc.width, pad, tc.want)
		}
		if column, want := layout.Content.W-2*pad, tc.width-2*(Inset(GridSurface)+tc.want); abs(column-want) > 0.51 {
			t.Fatalf("width %.0f: text column %.2f, want %.2f", tc.width, column, want)
		}
		if got, want := layout.Card.H, EstimateHeight(model); abs(got-want) > 2 {
			t.Fatalf("width %.0f: estimate %.1f, card is %.1f tall", tc.width, want, got)
		}
	}
	// A 185 DIP card's text column is wider than the fixed 18 DIP padding
	// gave it: 151.1 DIP against 141.
	if got := float32(185) - 2*(Inset(GridSurface)+ContentPaddingFor(185)); got <= 141 {
		t.Fatalf("a 185 DIP card's text column is %.2f, not wider than the old 141", got)
	}
}

// TestCardDisplayMathStaysInItsBand: a display formula in a card is typeset
// from the card's ramp and sits in a band a little taller than a line, not in
// the page's 3.4x box.
func TestCardDisplayMathStaysInItsBand(t *testing.T) {
	doc := markdownui.Parse("$$\nF_1 = 2 \\cdot (P \\cdot R)/(P+R)\n$$\n")
	var geom Geometry
	var layout Layout
	model := ViewModel{
		Body: doc, Width: 418,
		TypeRamp: TypeRamp{Body: 14.4, Title: 20.16, Meta: 10.368, Footer: 10.368},
		Density:  CardDensity, Images: CardImages, Surface: Surface{},
		CardPadding: 3, ContentPaddingX: ContentPaddingFor(418), ContentPaddingY: ContentPaddingFor(418),
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(418)).Children(func() { Render(model) })
	}, 480, 400)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if got := model.MathSize(); abs(got-14.4*1.4) > 0.001 {
		t.Fatalf("display maths typeset at %.2f DIP, want %.2f (1.4 x body)", got, 14.4*1.4)
	}
	if len(layout.Blocks) == 0 {
		t.Fatal("the formula block was not measured")
	}
	pitch := model.BodySize() * CardDensity.LineHeight
	if h := layout.Blocks[0].H; h < 1.2*pitch || h > 1.5*pitch {
		t.Fatalf("display block %.2f DIP tall, want 1.2-1.5 x the %.2f DIP line pitch", h, pitch)
	}
}

// TestReadingPaddingSplitsAcrossTheAxes: a card can spend more on the sides
// than above and below. The 418 DIP popover card keeps its 3 DIP window
// padding and its 18 DIP vertical rhythm while its text column is 364 DIP.
func TestReadingPaddingSplitsAcrossTheAxes(t *testing.T) {
	const width = 418
	doc := markdownui.Parse("A paragraph long enough to wrap across a few lines of the card, so the text column's sides are exercised as well as its height.\n")
	var geom Geometry
	var layout Layout
	model := ViewModel{
		Title: "Note", Body: doc, Width: width, Surface: Surface{},
		CardPadding:     DefaultCardPadding,
		ContentPaddingX: 24,
		ContentPaddingY: 18,
		Density:         CardDensity, Images: CardImages,
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(width)).Children(func() { Render(model) })
	}, float32(width)+40, 700)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if got := model.contentWidth(); abs(got-364) > 0.01 {
		t.Fatalf("content width %.2f, want 418 - 2*(3+24) = 364", got)
	}
	// The column's own padding is split; the window padding is untouched.
	if got := layout.Content.X - layout.Card.X; abs(got-DefaultCardPadding) > 0.5 {
		t.Fatalf("content column starts %.1f DIPs inside the card, want the %d DIP window padding", got, DefaultCardPadding)
	}
	if got := layout.Content.W; abs(got-(width-2*DefaultCardPadding)) > 0.5 {
		t.Fatalf("content column %.1f wide, want %.1f", got, float32(width-2*DefaultCardPadding))
	}
	title, ok := tester.Find("Note")
	if !ok {
		t.Fatalf("card title not drawn: %q", tester.Texts())
	}
	if got := title.X - (layout.Content.X + 24); abs(got) > 0.5 {
		t.Fatalf("title starts %.1f DIPs from the X reading padding, want 24", got)
	}
	// The body and the title share the same reading column.
	if got := layout.Body.X - layout.Content.X; abs(got-24) > 0.5 {
		t.Fatalf("body starts %.1f DIPs inside the content column, want 24", got)
	}
	right := layout.Content.X + layout.Content.W
	if got := right - (layout.Body.X + layout.Body.W); abs(got-24) > 0.5 {
		t.Fatalf("body ends %.1f DIPs before the content column's right edge, want 24", got)
	}
	// The estimate reads the vertical padding only: the drawn card and the
	// estimate still agree after the sides grew.
	if got, want := layout.Card.H, EstimateHeight(model); abs(got-want) > 2 {
		t.Fatalf("estimate %.1f, drawn card %.1f", want, got)
	}
}

// TestReadingPaddingDoesNotMoveTheScrollbar: the bar sits in the window
// padding, so a lopsided reading padding (40 across, 10 down) never moves it.
func TestReadingPaddingDoesNotMoveTheScrollbar(t *testing.T) {
	var geom Geometry
	var layout Layout
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := ui.NewScrollState()
	var indicator scrollbar.Indicator
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 300, Height: 320,
		MaxHeight: 320, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		CardPadding:     DefaultCardPadding,
		ContentPaddingX: 40,
		ContentPaddingY: 10,
		Scroll:          Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: state, Indicator: &indicator},
		Geometry:        &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(300)).Children(func() { Render(model) })
	}, 380, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	tester.Scroll(ui.Point{X: layout.Viewport.X + layout.Viewport.W/2, Y: layout.Viewport.Y + layout.Viewport.H/2}, 0, 120)
	tester.Frame()
	img := tester.Image()
	paper := img.RGBAAt(int(layout.Viewport.X+2), int(layout.Viewport.Y+layout.Viewport.H/2))
	scanRight := int(layout.Card.X+layout.Card.W) - 1
	x0, x1 := scanRight, -1
	for y := int(layout.Viewport.Y + layout.Viewport.H/4); y < int(layout.Viewport.Y+3*layout.Viewport.H/4); y++ {
		for x := scanRight - 16; x < scanRight; x++ {
			c := img.RGBAAt(x, y)
			if absInt(int(c.R)-int(paper.R))+absInt(int(c.G)-int(paper.G))+absInt(int(c.B)-int(paper.B)) > 12 {
				x0, x1 = min(x0, x), max(x1, x)
			}
		}
	}
	if x1 < 0 {
		t.Fatal("no scrollbar was painted while the wheel moved the card")
	}
	barRight := float32(x1 + 1)
	if inset := layout.Card.X + layout.Card.W - barRight; inset < 2 || inset > 4 {
		t.Fatalf("scrollbar ends %.1f DIPs inside the card's edge, want the 3 DIP card padding", inset)
	}
	if textRight := layout.Content.X + layout.Content.W - 40; barRight-6 < textRight {
		t.Fatalf("scrollbar ends at %.1f, over the text column ending at %.1f", barRight, textRight)
	}
}

// TestGridCardKeepsItsPixelsAfterThePaddingSplit: the grid names no reading
// padding, so both axes still take ContentPaddingFor(300)=18 and the card
// draws the pixels the old single-number padding gave it.
func TestGridCardKeepsItsPixelsAfterThePaddingSplit(t *testing.T) {
	doc := markdownui.Parse("# A small note\n\nA paragraph of the grid card, long enough to wrap onto a second line in the miniature.\n")
	render := func(explicit bool) (*image.RGBA, Layout) {
		var geom Geometry
		var layout Layout
		model := ViewModel{
			Title: "A small note", Body: doc, Width: 300, Height: 320,
			MaxHeight: 320, Density: CardDensity, Images: CardImages, Surface: GridSurface,
			Geometry: &geom, Measure: func(l Layout) { layout = l },
		}
		if explicit {
			model.CardPadding = DefaultCardPadding
			model.ContentPaddingX, model.ContentPaddingY = DefaultContentPadding, DefaultContentPadding
		}
		tester := ui.NewTester(func() {
			ui.Column().Style(s.Width(300)).Children(func() { Render(model) })
		}, 340, 460)
		for i := 0; i < 3; i++ {
			tester.Frame()
		}
		return tester.Image(), layout
	}
	defaults, dl := render(false)
	explicit, el := render(true)
	if !bytes.Equal(defaults.Pix, explicit.Pix) {
		t.Fatal("a 300 DIP grid card no longer draws the pixels its explicit 18 DIP padding gives it")
	}
	if dl.Content != el.Content || dl.Body != el.Body || dl.Card != el.Card {
		t.Fatalf("grid card geometry changed: default %+v/%+v, explicit %+v/%+v",
			dl.Content, dl.Body, el.Content, el.Body)
	}
	// The width-derived reading padding still spends 18 at 300 (and 12.95 at
	// 185), so the text column is 256 DIP.
	if got := dl.Content.W - 2*DefaultContentPadding; abs(got-256) > 0.01 {
		t.Fatalf("300 DIP card's text column is %.2f, want 256", got)
	}
	if got := ContentPaddingFor(185); abs(got-12.95) > 0.001 {
		t.Fatalf("185 DIP card's reading padding is %.2f, want 12.95", got)
	}
}

// TestCardPinnedDecodeWidthKeepsOneKey: a card family pins one decode width so
// a reflow of its live Width cannot change the pixel request. The pinned width
// is the family's widest content box (ContentWidthAt), and it is never narrower
// than the box each card draws: the 186-DIP card that the overview's six-column
// band draws and the 209-DIP one its four-column band draws both ask for 192
// device pixels at 1x and 384 at 2x, where deriving from the live width asks
// for two different buckets.
func TestCardPinnedDecodeWidthKeepsOneKey(t *testing.T) {
	defer imagebitmap.SetDeviceScale(imagebitmap.DefaultDeviceScale)
	for _, scale := range []float32{1, 2} {
		imagebitmap.SetDeviceScale(scale)
		pinned := imagebitmap.TargetWidth(ContentWidthAt(212, GridSurface))
		want := map[float32]int{186: 160, 209: 192}
		if scale == 2 {
			want = map[float32]int{186: 320, 209: 384}
		}
		if wantPin := map[float32]int{1: 192, 2: 384}[scale]; pinned != wantPin {
			t.Fatalf("the family width at %vx is %d, want %d", scale, pinned, wantPin)
		}
		for width := 186.0; width <= 209; width += 23 {
			card := ViewModel{Width: float32(width), Surface: GridSurface, Images: CardImages}
			if got := card.imageTargetWidth(); got != want[float32(width)] {
				t.Fatalf("unpinned %.0f DIP card at %vx decodes %d, want the live box's %d",
					width, scale, got, want[float32(width)])
			}
			card.DecodeWidth = pinned
			if got := card.imageTargetWidth(); got != pinned {
				t.Fatalf("pinned %.0f DIP card at %vx decodes %d, want the family's %d",
					width, scale, got, pinned)
			}
			if drawn := int(math.Ceil(float64(card.contentWidth()) * float64(scale))); pinned < drawn {
				t.Fatalf("%.0f DIP card at %vx draws %d px but decodes %d: drawing would upscale",
					width, scale, drawn, pinned)
			}
		}
	}
}
