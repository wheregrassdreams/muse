package previewcard

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/platform/filesystem/imagefiles"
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
	return markdownui.Options{BaseDir: dir, AssetRoot: dir, LocalFiles: imagefiles.New()}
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
// out twice more so the boxes it measured are the ones it painted.
func settle(t *testing.T, tester *ui.Tester) *image.RGBA {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if !tester.HasText("找不到") || time.Now().After(deadline) {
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
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Gap(20).AlignItems(ui.Start).Children(func() {
			Render(c, ViewModel{
				Title: "Big", Body: big, Markdown: imageOptions(dir), Width: cardW, Height: 300,
				MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
			})
			Render(c, ViewModel{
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
	contentW := cardW - 2*Inset(GridSurface) - 2*DefaultContentPadding
	// A `# ` title means the note starts with its H1; the cards have no
	// eyebrow, so the content box starts at the card's inset.
	contentX := Inset(GridSurface) + DefaultContentPadding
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
			tester := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(width).Children(func() { Render(c, model) })
			}, int(width)+40, 600)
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
			tester := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(240).Children(func() { Render(c, model) })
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
	state := &ui.ScrollState{}
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: state},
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
	tester := ui.NewTester(func(c *ui.Context) {
		model.Scroll.Offset = *offset
		ui.Column(c).Width(240).Children(func() { Render(c, model) })
	}, 320, 500)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	return tester, layout
}

// TestScrollbarSitsInTheCardGutter: the bar is against the viewport's edge,
// in the small card padding's gutter, not inset by the reading padding and
// not over the text.
func TestScrollbarSitsInTheCardGutter(t *testing.T) {
	offset := float32(0)
	tester, layout := renderScrollCard(t, nil, &offset)
	tester.Move(layout.Viewport.X+layout.Viewport.W/2, layout.Viewport.Y+layout.Viewport.H/2)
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
		t.Fatal("no scrollbar was painted while the pointer was over the card")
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
// so it is as wide as the scroll area, not the padded text column.
func TestScrollEdgeSpansTheViewport(t *testing.T) {
	offset := float32(0)
	_, layout := renderScrollCard(t, nil, &offset)
	if !layout.Scrolls {
		t.Fatal("the fixture note must overflow its card")
	}
	if layout.FadeBottom.W <= 0 {
		t.Fatal("a clipped card draws no fade at its foot")
	}
	if abs(layout.FadeBottom.X-layout.Viewport.X) > 0.5 || abs(layout.FadeBottom.W-layout.Viewport.W) > 0.5 {
		t.Fatalf("fade %+v, viewport %+v: the fade must span the viewport", layout.FadeBottom, layout.Viewport)
	}
	if want := layout.Card.W - 2*Inset(GridSurface); abs(layout.Viewport.W-want) > 0.5 {
		t.Fatalf("viewport is %.1f wide, want the card less its %.0f DIP padding (%.1f)",
			layout.Viewport.W, Inset(GridSurface), want)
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
				model.CardPadding, model.ContentPadding = DefaultCardPadding, DefaultContentPadding
			}
			tester := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(240).Children(func() { Render(c, model) })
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
			model := ViewModel{
				Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
				MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
				Scroll: Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: &ui.ScrollState{},
					To: &ScrollTarget{Block: block, Align: tc.align}},
				Geometry: &geom, Measure: func(l Layout) { layout = l },
				Dispatch: func(a Action) { actions = append(actions, a) },
			}
			tester := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(240).Children(func() { Render(c, model) })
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
	tester.Move(layout.Viewport.X+layout.Viewport.W/2, layout.Viewport.Y+layout.Viewport.H/2)
	tester.Frame()
	tester.Scroll(layout.Viewport.X+layout.Viewport.W/2, layout.Viewport.Y+layout.Viewport.H/2, 0, 40)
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
		Marks:    []Mark{{Block: 1, Start: 0, End: len([]rune(marked)), Kind: MarkSource, Tone: ui.RGBA(255, 0, 0, 0.25)}},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(240).Children(func() { Render(c, model) })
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
	cardScroll, pageScroll := &ui.ScrollState{}, &ui.ScrollState{}
	model := ViewModel{
		Title: "Long note", Body: scrollDoc(), Width: 240, Height: 300,
		MaxHeight: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Scroll:   Scroll{Enabled: true, Scrollbar: true, EdgeFade: 22, State: cardScroll},
		Geometry: &geom, Measure: func(l Layout) { layout = l },
	}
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
	x := layout.Viewport.X + layout.Viewport.W/2
	y := layout.Viewport.Y + layout.Viewport.H/2
	tester.Move(x, y)
	tester.Frame()

	// The card can move: it takes the wheel and the page stays put.
	tester.Scroll(x, y, 0, 40)
	tester.Frame()
	if cardScroll.Y <= 0 {
		t.Fatalf("the wheel did not scroll the card: %+v", cardScroll)
	}
	if pageScroll.Y != 0 {
		t.Fatalf("the wheel chained to the page at %.1f", pageScroll.Y)
	}

	// At the card's end the wheel is swallowed, not passed on.
	tester.Scroll(x, y, 0, 5000)
	tester.Frame()
	if cardScroll.MaxY <= 0 || cardScroll.Y != cardScroll.MaxY {
		t.Fatalf("the card did not reach its end: %+v", cardScroll)
	}
	tester.Scroll(x, y, 0, 120)
	tester.Frame()
	if pageScroll.Y != 0 || cardScroll.Y != cardScroll.MaxY {
		t.Fatalf("a wheel at the card's end moved the page: page %.1f card %.1f/%.1f",
			pageScroll.Y, cardScroll.Y, cardScroll.MaxY)
	}

	// And at the card's top, scrolling up is swallowed too.
	tester.Scroll(x, y, 0, -5000)
	tester.Frame()
	tester.Scroll(x, y, 0, -120)
	tester.Frame()
	if pageScroll.Y != 0 || cardScroll.Y != 0 {
		t.Fatalf("a wheel at the card's top moved the page: page %.1f card %.1f",
			pageScroll.Y, cardScroll.Y)
	}
}

// TestExpandAffordanceSitsInTheTopRightGutter: the arrow shows on hover, in
// the small padding at the card's top right, and reports the intent.
func TestExpandAffordanceSitsInTheTopRightGutter(t *testing.T) {
	var geom Geometry
	var layout Layout
	expanded := 0
	model := ViewModel{
		Title: "Note", Body: markdownui.Parse("# Note\n\nA short paragraph.\n"),
		Width: 240, Height: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Geometry: &geom, Measure: func(l Layout) { layout = l },
		OnExpand: func() { expanded++ }, ExpandLabel: "Expand",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(240).Children(func() { Render(c, model) })
	}, 320, 400)
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if _, ok := tester.Find("Expand"); ok {
		t.Fatal("the expand affordance showed while the card was not hovered")
	}
	tester.Move(layout.Card.X+layout.Card.W/2, layout.Card.Y+layout.Card.H/2)
	tester.Frame()
	icon, ok := tester.Find("Expand")
	if !ok {
		t.Fatalf("the expand affordance did not show on hover: %q", tester.Texts())
	}
	cardRight := layout.Card.X + layout.Card.W
	pad, _ := model.pads()
	rightInset := cardRight - (icon.X + icon.W)
	topInset := icon.Y - layout.Card.Y
	if icon.X <= layout.Card.X || icon.X+icon.W > cardRight || icon.Y < layout.Card.Y || icon.Y+icon.H > layout.Card.Y+layout.Card.H {
		t.Fatalf("expand icon %+v is outside the card %+v", icon, layout.Card)
	}
	if rightInset < pad || rightInset > pad+2 {
		t.Fatalf("expand icon sits %.1f DIPs from the card's right edge, want the %.0f DIP gutter",
			rightInset, pad)
	}
	if topInset < pad || topInset > pad+2 {
		t.Fatalf("expand icon sits %.1f DIPs from the card's top edge, want the %.0f DIP gutter",
			topInset, pad)
	}
	if icon.X <= layout.Card.X+layout.Card.W/2 || icon.Y >= layout.Card.Y+layout.Card.H/2 {
		t.Fatalf("expand icon %+v is not at the card's top right", icon)
	}
	if err := tester.Click("Expand"); err != nil {
		t.Fatal(err)
	}
	if expanded != 1 {
		t.Fatalf("clicking the expand affordance reported %d expansions, want 1", expanded)
	}
}

// TestCardChromeCapsOnlyTheChrome: a preview that continues the document's
// body size still holds its own chrome to the card's ceiling, and a cap only
// ever lowers a size — a small document keeps the proportions its scale
// gives it instead of being inflated to the cap.
func TestCardChromeCapsOnlyTheChrome(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fontSize float32
		titleMax float32
		metaMax  float32
		// wantBody, wantTitle and wantMeta are DIPs.
		wantBody, wantTitle, wantMeta float32
	}{
		// The hover popover at the editor's body: the note stays readable
		// at the page's size, the title and eyebrow stay a card's.
		{"popover", 16, 26, 15, 16, 26, 15},
		// A small document is not pushed up to the cap: 22 is below 26.
		{"small", 10, 26, 15, 10, 22, 9.5},
		// No caps is today's uncapped miniature, which the grid wants.
		{"uncapped", 16, 0, 0, 16, 35.2, 15.2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := ViewModel{
				Width: 300, FontSize: tc.fontSize,
				TitleMax: tc.titleMax, MetaMax: tc.metaMax,
			}
			for _, size := range []struct {
				name      string
				got, want float32
			}{
				{"body", model.BodySize(), tc.wantBody},
				{"title", model.TitleSize(), tc.wantTitle},
				{"meta", model.MetaSize(), tc.wantMeta},
			} {
				if abs(size.got-size.want) > 0.01 {
					t.Fatalf("%s %.2f DIP, want %.2f DIP", size.name, size.got, size.want)
				}
			}
			if tc.titleMax > 0 && model.TitleSize() > tc.titleMax+0.01 {
				t.Fatalf("title %.2f DIP is over its %.0f DIP cap", model.TitleSize(), tc.titleMax)
			}
		})
	}
}

// TestGridCardKeepsItsWidthDerivedMiniature: the grid sets no caps, so its
// title and eyebrow stay exactly the size its column width gives them.
func TestGridCardKeepsItsWidthDerivedMiniature(t *testing.T) {
	// A 300 DIP card has a 252 DIP content box, which clamps the scale at
	// its 1.05 ceiling: body 10.5, title 23.1, eyebrow 9.975.
	model := ViewModel{
		Width: 300, Density: CardDensity, Images: CardImages, Surface: GridSurface,
	}
	for _, size := range []struct {
		name      string
		got, want float32
	}{
		{"body", model.BodySize(), 10.5},
		{"title", model.TitleSize(), 23.1},
		{"meta", model.MetaSize(), 9.975},
	} {
		if abs(size.got-size.want) > 0.01 {
			t.Fatalf("%s %.3f DIP, want %.3f DIP", size.name, size.got, size.want)
		}
	}
}
