package nativeui

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/markdown"
	noteeditor "muse/nativeui/workbench/features/editor/surface"
	settingsui "muse/nativeui/workbench/features/settings"
	"muse/nativeui/workbench/features/tabs"
	markdownui "muse/nativeui/workbench/framework/markdown"
	"muse/theme"
	"muse/workspace"
)

// The palette the pixel tests expect, spelled from theme.Paper and the mat's
// own fill. A miniature's page is paper; everything around it is the mat.
var (
	tabTestMat       = color.RGBA{11, 11, 12, 255}
	tabTestPaper     = color.RGBA{251, 251, 251, 255}
	tabTestDarkPaper = color.RGBA{32, 32, 32, 255}
)

// tabPreviewNote is long enough to fill the card several times and to have
// distinct words at the end of every line, so a wrong wrap shows up as a
// different right edge.
func tabPreviewNote() string {
	var b strings.Builder
	b.WriteString("# Alpha heading\n\n")
	for i := 0; i < 12; i++ {
		b.WriteString("the quick brown fox jumps over the lazy dog while the field keeps running ")
		b.WriteString("toward a distant fence where nobody waits and the wind carries every word\n\n")
	}
	b.WriteString("A closing paragraph that gives the crop something to end on.\n")
	return b.String()
}

// tabTestOptions are the page's own type: the editor's body size and leading,
// the 700 DIP reading column, and no renderer padding (the miniature draws the
// page's margin itself).
func tabTestOptions() markdownui.Options {
	return markdownui.Options{
		BodyFontSize: 16, Font: "sans-serif", BodyLineHeight: 1.62,
		Padding: 0.01, ContentWidth: tabPreviewPageColumn,
	}
}

func tabTestPage(src string) tabPreviewPage {
	return tabPreviewPage{ready: true, doc: markdown.Parse(src), options: tabTestOptions()}
}

type tabTestLine struct{ top, bottom, minX, maxX int }

// tabTestInkLines finds the rows that carry ink in a region and groups them
// into lines. Paper is the only non-ink colour in the page.
func tabTestInkLines(img *image.RGBA, x0, x1, y0, y1 int, paper color.RGBA) []tabTestLine {
	var lines []tabTestLine
	open := false
	for y := y0; y <= y1; y++ {
		minX, maxX := x1+1, x0-1
		for x := x0; x <= x1; x++ {
			if img.RGBAAt(x, y) != paper {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
		if maxX >= minX {
			if open {
				lines[len(lines)-1].bottom = y
				lines[len(lines)-1].minX = min(lines[len(lines)-1].minX, minX)
				lines[len(lines)-1].maxX = max(lines[len(lines)-1].maxX, maxX)
			} else {
				lines = append(lines, tabTestLine{top: y, bottom: y, minX: minX, maxX: maxX})
				open = true
			}
		} else {
			open = false
		}
	}
	return lines
}

// TestTabPreviewLineBreaksMatchThePage is the point of the change: the
// miniature is the page scaled, not a narrower column re-laid out. Render the
// note at the page's 700 DIP column and in the card, and every line must end at
// the same word — measured by the rightmost ink, mapped back through the
// scale.
func TestTabPreviewLineBreaksMatchThePage(t *testing.T) {
	src := tabPreviewNote()
	page := tabTestPage(src)

	const naturalW, naturalH = 720, 1400
	natural := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(theme.Paper(false)).Children(func() {
			ui.Column(c).Fill().Padding(0, tabPreviewPagePadX).Children(func() {
				markdownui.View(c, markdown.Parse(src), tabTestOptions()).Scrollbars(false)
			})
		})
	}, naturalW, naturalH)
	natural.Frame()
	natLines := tabTestInkLines(natural.Image(), 0, naturalW-1, 0, naturalH-1, tabTestPaper)
	if len(natLines) < 10 {
		t.Fatalf("the page drew %d lines, want a full column: %+v", len(natLines), natLines)
	}

	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	card := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { renderTabPreviewCard(c, page, 0, false, 1, at) })
	}, 400, 320)
	card.Frame()
	innerX := int(at.X) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerY := int(at.Y) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerW := int(tabPreviewWidth) - 2*int(tabPreviewMatHairline+tabPreviewMatInset)
	innerH := int(tabPreviewHeight) - 2*int(tabPreviewMatHairline+tabPreviewMatInset)
	// The page's rounded top and bottom edges antialias across their whole
	// span, so start one row inside them.
	miniLines := tabTestInkLines(card.Image(), innerX+5, innerX+innerW-5, innerY+2, innerY+innerH-3, tabTestPaper)
	k := tabPreviewScale(float32(innerW))
	if k <= tabPreviewScaleFloor {
		t.Fatalf("k = %.4f, want above the floor at the default card size", k)
	}

	// A last line cut by the clip is not comparable: drop it when it runs into
	// the inner rect's bottom.
	if n := len(miniLines); n > 0 && miniLines[n-1].bottom >= innerY+innerH-3 {
		miniLines = miniLines[:n-1]
	}
	if len(miniLines) < 10 {
		t.Fatalf("the miniature drew %d whole lines, want a full card: %+v", len(miniLines), miniLines)
	}
	for i, line := range miniLines {
		if i >= len(natLines) {
			t.Fatalf("the miniature has line %d, the page only %d", i, len(natLines))
		}
		want := float32(natLines[i].maxX)
		got := float32(line.maxX-innerX) / k
		// One miniature pixel is 2.7 page DIPs, so 3 DIPs is under two
		// pixels of rasterisation; a different last word moves this by tens.
		if math.Abs(float64(got-want)) > 3 {
			t.Fatalf("line %d ends at %.1f page DIPs in the miniature, %.1f in the page (k=%.4f): the wrap differs", i, got, want, k)
		}
	}
}

// tabTestNaturalLines draws the note at the page's own width on paper and
// returns its painted lines, the frame the card's crop is measured against.
func tabTestNaturalLines(t *testing.T, src string) []tabTestLine {
	t.Helper()
	const w, h = 720, 1400
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(theme.Paper(false)).Children(func() {
			ui.Column(c).Fill().Padding(0, tabPreviewPagePadX).Children(func() {
				markdownui.View(c, markdown.Parse(src), tabTestOptions()).Scrollbars(false)
			})
		})
	}, w, h)
	tt.Frame()
	return tabTestInkLines(tt.Image(), 0, w-1, 0, h-1, tabTestPaper)
}

// tabTestCard draws one card at a fixed place on paper, the harness the mat
// and geometry tests sample.
func tabTestCard(t *testing.T, page tabPreviewPage, scroll float32, dark bool, at ui.Rect) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Background(theme.Paper(dark)).Children(func() {
			renderTabPreviewCard(c, page, scroll, dark, 1, at)
		})
	}, int(at.X+at.W+60), int(at.Y+at.H+60), ui.TesterOptions{Dark: dark})
	tt.Frame()
	return tt
}

// TestTabPreviewMatFramesThePage pins the mat's numbers: 8 DIP of near-black
// board, a 1 DIP hairline on the outer edge, the page's paper inside, and a
// crop that ends on content rather than on a band of paper. It also proves the
// inner rect starts on the note's own first line — no eyebrow, no title row.
func TestTabPreviewMatFramesThePage(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	innerX := int(at.X) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerY := int(at.Y) + int(tabPreviewMatHairline+tabPreviewMatInset)
	innerW := int(tabPreviewWidth) - 2*int(tabPreviewMatHairline+tabPreviewMatInset)
	innerH := int(tabPreviewHeight) - 2*int(tabPreviewMatHairline+tabPreviewMatInset)
	page := tabTestPage(tabPreviewNote())

	dark := tabTestCard(t, page, 0, true, at)
	img := dark.Image()
	mid := int(at.Y + at.H/2)
	if got := img.RGBAAt(int(at.X), mid); got == tabTestMat || got == tabTestDarkPaper {
		t.Fatalf("dark hairline at the left edge = %v, want its own tone between the mat and the page", got)
	} else if got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the left edge = %v, want it clearly lighter than the mat %v", got, tabTestMat)
	}
	for x := int(at.X) + 1; x < innerX; x++ {
		if got := img.RGBAAt(x, mid); got != tabTestMat {
			t.Fatalf("mat pixel x=%d = %v, want %v", x, got, tabTestMat)
		}
	}
	if got := img.RGBAAt(innerX+2, mid); got != tabTestDarkPaper {
		t.Fatalf("page pixel x=%d = %v, want dark paper %v", innerX+2, got, tabTestDarkPaper)
	}
	// The frame wraps the right side too, mirrored.
	rightHairline := int(at.X+at.W) - 1
	if got := img.RGBAAt(rightHairline, mid); got == tabTestMat || got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the right edge = %v, want its own tone", got)
	}
	for x := rightHairline - 1; x >= rightHairline-int(tabPreviewMatInset); x-- {
		if got := img.RGBAAt(x, mid); got != tabTestMat {
			t.Fatalf("mat pixel x=%d = %v, want %v", x, got, tabTestMat)
		}
	}
	// Top: the hairline, 8 DIP of board, then the page — sampled at the
	// centre, away from the rounded corner.
	centreX := int(at.X + at.W/2)
	top := int(at.Y)
	if got := img.RGBAAt(centreX, top); got == tabTestMat || got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the top = %v, want its own tone", got)
	}
	for y := top + 1; y < innerY; y++ {
		if got := img.RGBAAt(centreX, y); got != tabTestMat {
			t.Fatalf("top mat pixel y=%d = %v, want %v", y, got, tabTestMat)
		}
	}
	if got := img.RGBAAt(centreX, innerY+2); got != tabTestDarkPaper {
		t.Fatalf("page pixel y=%d = %v, want dark paper %v", innerY+2, got, tabTestDarkPaper)
	}

	// No eyebrow: the note's own H1 is the first thing the inner rect draws,
	// within a few DIP of its top. A chrome band would leave a blank strip.
	if r, ok := dark.Find("Alpha heading"); !ok {
		t.Fatalf("the note's H1 is missing from the card: %v", dark.Texts())
	} else if dy := r.Y - float32(innerY); dy > 2 {
		t.Fatalf("the note's H1 starts %.1f DIP below the inner rect, want the page's first line", dy)
	}
	firstInk := -1
	for y := innerY + 2; y < innerY+10 && firstInk < 0; y++ {
		for x := innerX + 5; x < innerX+innerW-5; x++ {
			if c := img.RGBAAt(x, y); diff(c, tabTestDarkPaper) > 60 {
				firstInk = y
				break
			}
		}
	}
	if firstInk < 0 {
		t.Fatal("the first rows of the inner rect are blank: a band was reintroduced")
	}
	if dy := firstInk - innerY; dy > 6 {
		t.Fatalf("first ink is %d DIP below the inner rect, want the page's own first line", dy)
	}

	// Bottom: the mat and hairline are there, and the page is cut while it
	// still has content — no designed band of bare paper above the border.
	if got := img.RGBAAt(centreX, int(at.Y+at.H)-1); got == tabTestMat || got.R < tabTestMat.R+10 {
		t.Fatalf("dark hairline at the bottom = %v, want its own tone", got)
	}
	if got := img.RGBAAt(centreX, int(at.Y+at.H)-5); got != tabTestMat {
		t.Fatalf("bottom mat pixel = %v, want %v", got, tabTestMat)
	}
	// The crop is a cut, not a pad: scroll the page so the clip lands inside
	// a line, and the last rows above the border must still carry ink.
	natLines := tabTestNaturalLines(t, tabPreviewNote())
	k := tabPreviewScale(float32(innerW))
	var cut float32
	for _, line := range natLines {
		if at := float32(line.top+4) - float32(innerH)/k; at > 0 {
			cut = at // the deepest line: its top sits at the card's bottom edge
		}
	}
	if cut <= 0 {
		t.Fatal("the note has no line far enough down to test the crop")
	}
	cutCard := tabTestCard(t, page, cut, true, at)
	cimg := cutCard.Image()
	lastInk := false
	for y := innerY + innerH - 2; y <= innerY+innerH-1; y++ {
		for x := innerX + 5; x < innerX+innerW-5; x++ {
			if c := cimg.RGBAAt(x, y); diff(c, tabTestDarkPaper) > 60 {
				lastInk = true
				break
			}
		}
	}
	if !lastInk {
		t.Fatalf("the last rows above the bottom mat are bare paper at scroll %.0f: the crop ends on a gap", cut)
	}

	// The light appearance keeps the same near-black mat and the page's own
	// light paper: the mat is a mount, not a paper card.
	light := tabTestCard(t, page, 0, false, at)
	limg := light.Image()
	if got := limg.RGBAAt(int(at.X), mid); got != (color.RGBA{10, 10, 11, 255}) {
		t.Fatalf("light hairline = %v, want black 12%% over the mat", got)
	}
	if got := limg.RGBAAt(innerX+2, mid); got != tabTestPaper {
		t.Fatalf("light page pixel = %v, want paper %v", got, tabTestPaper)
	}
	if got := limg.RGBAAt(int(at.X)+4, mid); got != tabTestMat {
		t.Fatalf("light mat pixel = %v, want %v in both appearances", got, tabTestMat)
	}
}

// diff is a pixel's distance from a reference tone, so edge antialiasing does
// not count as content.
func diff(c, ref color.RGBA) int {
	return tabTestAbsInt(int(c.R) - int(ref.R))
}

func tabTestAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestTabPreviewCardSizeIsPinned keeps the eye-tuned box honest: the card's
// width and height are the ones the miniature's scale and crop follow, so a
// later change has to be deliberate. The floor must not bind at this size.
func TestTabPreviewCardSizeIsPinned(t *testing.T) {
	if tabPreviewWidth != 285 || tabPreviewHeight != 230 {
		t.Fatalf("card = %v x %v, want the pinned 285 x 230", tabPreviewWidth, tabPreviewHeight)
	}
	innerW := tabPreviewWidth - 2*(tabPreviewMatHairline+tabPreviewMatInset)
	innerH := tabPreviewHeight - 2*(tabPreviewMatHairline+tabPreviewMatInset)
	if innerW != 267 || innerH != 212 {
		t.Fatalf("inner rect = %v x %v, want 267 x 212", innerW, innerH)
	}
	k := tabPreviewScale(innerW)
	if math.Abs(float64(k)-267.0/720.0) > 1e-4 {
		t.Fatalf("k = %.5f, want 267/720", k)
	}
	if k <= tabPreviewScaleFloor {
		t.Fatalf("k = %.4f at the default size, want above the %.2f floor", k, tabPreviewScaleFloor)
	}
	if visible := innerH / k; math.Abs(float64(visible)-571.5) > 1 {
		t.Fatalf("visible page height = %.1f DIP, want about 571.5", visible)
	}
	// The floor only binds when the window squeezes the card below 286 DIP.
	if got := tabPreviewCardWidth(286); got != 270 {
		t.Fatalf("a 286 DIP window gives a %.0f DIP card, want 270", got)
	}
	if got := tabPreviewScale(tabPreviewCardWidth(286) - 2*(tabPreviewMatHairline+tabPreviewMatInset)); got != tabPreviewScaleFloor {
		t.Fatalf("at a 286 DIP window k = %.3f, want the floor", got)
	}
	if got := tabPreviewScale(tabPreviewCardWidth(340) - 2*(tabPreviewMatHairline+tabPreviewMatInset)); got <= tabPreviewScaleFloor {
		t.Fatalf("at a 340 DIP window k = %.3f, want it off the floor", got)
	}
}

// TestTabPreviewCardStaysOnScreen pins the x clamp: a pill at either end of
// the strip must carry the whole card inside the window.
func TestTabPreviewCardStaysOnScreen(t *testing.T) {
	for _, windowW := range []float32{640, 400, 300, 286} {
		w := tabPreviewCardWidth(windowW)
		for _, x := range []float32{0, 3, windowW / 2, windowW - 1} {
			got := tabPreviewCardX(x, w, windowW)
			if got < tabPreviewWindowMargin {
				t.Fatalf("window %v pill x %v: card x %.1f, past the left margin", windowW, x, got)
			}
			if got+w > windowW-tabPreviewWindowMargin+0.01 {
				t.Fatalf("window %v pill x %v: card %.1f..%.1f, past the right margin", windowW, x, got, got+w)
			}
		}
	}
}

// tabPreviewSpringAt runs a card from rest at start toward to and returns its
// rect after t, drawn at a steady frame rate with a final partial frame: the
// same scenario a window runs, without the strip around it.
func tabPreviewSpringAt(from, to ui.Rect, start time.Time, frame, t time.Duration) ui.Rect {
	st := tabPreviewState{at: from, target: to, stepped: start}
	for elapsed := time.Duration(0); elapsed < t; elapsed += frame {
		st.slideTabPreview(start.Add(elapsed + min(frame, t-elapsed)))
	}
	return st.at
}

// TestTabPreviewSpringStartsImmediately pins 跟手: the card moves on the frame
// the target changes and has covered about a fifth of a 200 DIP trip by 20 ms.
// The 150 ms symmetric ease this replaced was at 0.9 % there — nothing moved
// for the first 20 ms, which is exactly what the pointer reads as lag.
func TestTabPreviewSpringStartsImmediately(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	const trip = 200

	// One frame in, the card has left the old pill.
	one := tabPreviewState{at: from, target: to, stepped: start}
	one.slideTabPreview(start.Add(time.Second / 60))
	if moved := one.at.X - from.X; moved <= 0.5 {
		t.Fatalf("one frame after the target changed the card moved %.3f DIP, want it to follow the pointer at once", moved)
	}

	// 20 ms in, a band rather than an exact value: the shape is the point, and
	// 15 % is already more than the old ease reached at 35 ms.
	twenty := tabPreviewState{at: from, target: to, stepped: start}
	twenty.slideTabPreview(start.Add(20 * time.Millisecond))
	if frac := (twenty.at.X - from.X) / trip; frac < 0.15 || frac > 0.45 {
		t.Fatalf("at 20 ms the card covered %.1f%% of a 200 DIP trip, want the spring's 15..45%% band (the old ease was at 0.9%%)", frac*100)
	}
	if twenty.at.X < from.X || twenty.at.Y != from.Y || twenty.at.W != from.W || twenty.at.H != from.H {
		t.Fatalf("the card moved off the trip's axis: %+v -> %+v", from, twenty.at)
	}

	// And it keeps advancing: the first frame is not one jump to the target.
	later := twenty
	later.slideTabPreview(start.Add(40 * time.Millisecond))
	if later.at.X <= twenty.at.X {
		t.Fatalf("the card stopped after its first frame: %.2f then %.2f", twenty.at.X, later.at.X)
	}
	if later.at.X >= to.X {
		t.Fatalf("the card covered the whole trip in 40 ms: %.2f", later.at.X)
	}
}

// TestTabPreviewSpringCarriesVelocityThroughARetarget: the card is one body
// with momentum. A retarget writes the target and nothing else, so the speed
// it had survives the change of destination; a leg-based tween restarts at
// rest instead, and the card visibly stops dead at every new pill.
func TestTabPreviewSpringCarriesVelocityThroughARetarget(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	third := ui.Rect{X: -50, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)

	mid := tabPreviewState{at: from, target: to, stepped: start}
	now := start
	for i := 0; i < 4; i++ {
		now = now.Add(time.Second / 60)
		mid.slideTabPreview(now)
	}
	before := mid.vel.X
	if before < 500 {
		t.Fatalf("the card was moving at %.1f DIP/s when the target changed; the test proves nothing", before)
	}
	where := mid.at

	mid.target = third
	mid.slideTabPreview(now) // no time passed: only the destination changed
	if mid.at != where {
		t.Fatalf("the retarget jumped the card from %+v to %+v", where, mid.at)
	}
	if got := mid.vel.X; math.Abs(float64(got-before)) > 0.10*math.Abs(float64(before)) {
		t.Fatalf("a retarget changed the velocity %.1f -> %.1f DIP/s, want it carried", before, got)
	}

	// The momentum is visible: for a few ms the card is still travelling
	// toward the pill it left, and only then does the new target win.
	now = now.Add(4 * time.Millisecond)
	mid.slideTabPreview(now)
	if mid.at.X <= where.X {
		t.Fatalf("the card stopped dead at the retarget: %.3f -> %.3f", where.X, mid.at.X)
	}

	// It lands on the new target exactly, a little later.
	for i := 0; i < 40; i++ {
		now = now.Add(time.Second / 60)
		mid.slideTabPreview(now)
	}
	if mid.at != third {
		t.Fatalf("after the retarget the card is %+v, want %+v", mid.at, third)
	}
}

// TestTabPreviewSpringSettles: no overshoot worth seeing, no ringing, a landing
// inside 250 ms, and a final frame that is exactly the target — the spring is
// damped to arrive, not to bounce. It covers a move and a resize, since both
// wire into the same spring.
func TestTabPreviewSpringSettles(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	targets := map[string]ui.Rect{
		"move":   {X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight},
		"resize": {X: 290, Y: 60, W: tabPreviewWidth - 40, H: tabPreviewHeight - 30},
	}
	for name, target := range targets {
		st := tabPreviewState{at: from, target: target, stepped: start}
		maxX, maxY := from.X, from.Y
		var settledAt, landedAt time.Duration
		lastX, lastY := from.X, from.Y
		for i := 1; i <= 90; i++ {
			now := start.Add(time.Duration(i) * time.Second / 60)
			st.slideTabPreview(now)
			maxX, maxY = max(maxX, st.at.X), max(maxY, st.at.Y)
			if st.at.X < lastX-1e-4 || st.at.Y < lastY-1e-4 {
				t.Fatalf("%s: the card rebounded at %v: %.3f,%.3f then %.3f,%.3f", name, now.Sub(start), lastX, lastY, st.at.X, st.at.Y)
			}
			lastX, lastY = st.at.X, st.at.Y
			if settledAt == 0 && math.Abs(float64(st.at.X-target.X)) < 0.25 && math.Abs(float64(st.at.Y-target.Y)) < 0.25 {
				settledAt = now.Sub(start)
			}
			if landedAt == 0 && st.at == target {
				landedAt = now.Sub(start)
			}
		}
		// 2 % of the distance, on each axis that travelled.
		if over := maxX - target.X; float64(over) > 0.02*math.Abs(float64(target.X-from.X)) {
			t.Fatalf("%s: the card overshot its x by %.2f DIP, want at most 2%% of the distance", name, over)
		}
		if over := maxY - target.Y; float64(over) > 0.02*math.Abs(float64(target.Y-from.Y)) {
			t.Fatalf("%s: the card overshot its y by %.2f DIP, want at most 2%% of the distance", name, over)
		}
		if settledAt == 0 || settledAt > 250*time.Millisecond {
			t.Fatalf("%s: the card was still more than 0.25 DIP out after %v, want it settled within 250 ms", name, settledAt)
		}
		if landedAt == 0 {
			t.Fatalf("%s: the card never landed exactly on the target: %+v, want %+v", name, st.at, target)
		}
		// A resting card stays put: no epsilon, no jitter.
		for i := 0; i < 5; i++ {
			st.slideTabPreview(start.Add(2*time.Second + time.Duration(i)*time.Second/60))
			if st.at != target {
				t.Fatalf("%s: a resting card drifted to %+v, want %+v", name, st.at, target)
			}
		}
	}
}

// TestTabPreviewSpringIsFrameRateIndependent: the spring integrates the time
// that really passed, not the frames, so 60 and 120 Hz show the same card at
// the same moment and both settle on it.
func TestTabPreviewSpringIsFrameRateIndependent(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)

	for _, at := range []time.Duration{20, 35, 50, 80, 100, 150, 200, 240} {
		at *= time.Millisecond
		h60 := tabPreviewSpringAt(from, to, start, time.Second/60, at)
		h120 := tabPreviewSpringAt(from, to, start, time.Second/120, at)
		if d := math.Abs(float64(h60.X - h120.X)); d > 1.5 {
			t.Fatalf("at %v the 60 Hz card is at %.2f and the 120 Hz one at %.2f (%.2f DIP apart)", at, h60.X, h120.X, d)
		}
	}
	for _, frame := range []time.Duration{time.Second / 60, time.Second / 120} {
		if got := tabPreviewSpringAt(from, to, start, frame, 600*time.Millisecond); got != to {
			t.Fatalf("at %v frames the card settled at %+v, want %+v", frame, got, to)
		}
	}
}

// TestTabPreviewSpringSurvivesA100msHitch: a hitched frame is cut into 4 ms
// steps, so the card neither overshoots wildly nor rings, and once the hitch is
// over it is where a smooth run is at that same wall-clock moment.
func TestTabPreviewSpringSurvivesA100msHitch(t *testing.T) {
	from := ui.Rect{X: 10, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	to := ui.Rect{X: 210, Y: 10, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	frame := time.Second / 60

	st := tabPreviewState{at: from, target: to, stepped: start}
	now := start
	maxX := from.X
	var times []time.Duration
	var xs []float32
	for i := 1; i <= 40; i++ {
		dt := frame
		if i == 5 {
			dt = 100 * time.Millisecond
		}
		now = now.Add(dt)
		st.slideTabPreview(now)
		maxX = max(maxX, st.at.X)
		times = append(times, now.Sub(start))
		xs = append(xs, st.at.X)
	}
	if over := maxX - to.X; over > 0.02*(to.X-from.X) {
		t.Fatalf("the hitched card overshot by %.2f DIP, want at most 2%% of the trip", over)
	}
	if st.at != to {
		t.Fatalf("the hitched card settled at %+v, want %+v", st.at, to)
	}
	for i := 5; i < len(times); i++ {
		want := tabPreviewSpringAt(from, to, start, frame, times[i])
		if d := math.Abs(float64(xs[i] - want.X)); d > 1.5 {
			t.Fatalf("after the hitch the card is %.2f DIP off the smooth trajectory at %v (%.2f vs %.2f)", d, times[i], xs[i], want.X)
		}
	}
}

// TestTabPreviewEntranceScalesAndFades: the card arrives as a 96 % scale and a
// fade over 120 ms, on a clock of its own, so the position spring never has to
// carry the appearance as well. The exit keeps its plain fade.
func TestTabPreviewEntranceScalesAndFades(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	start := time.Unix(1_700_000_000, 0)
	st := tabPreviewState{shown: true, opened: start, at: at, target: at, stepped: start}

	if got := st.tabPreviewScale(start); got != tabPreviewInScale {
		t.Fatalf("the card opens at scale %.3f, want %.3f", got, tabPreviewInScale)
	}
	if got := st.tabPreviewAlpha(start); got != 0 {
		t.Fatalf("the card opens at alpha %.2f, want it invisible", got)
	}
	// The first drawn frame ramps rather than popping into place.
	first := start.Add(tabPreviewFrame)
	if s, a := st.tabPreviewScale(first), st.tabPreviewAlpha(first); s <= tabPreviewInScale || s >= 1 || a <= 0 || a >= 1 {
		t.Fatalf("the first frame is at scale %.3f and alpha %.3f, want both part way up", s, a)
	}
	// Both are full inside the entrance window and stay there.
	for _, d := range []time.Duration{150 * time.Millisecond, 400 * time.Millisecond} {
		if s, a := st.tabPreviewScale(start.Add(d)), st.tabPreviewAlpha(start.Add(d)); s != 1 || a != 1 {
			t.Fatalf("at %v the card is at scale %.3f alpha %.3f, want both 1", d, s, a)
		}
	}
	// The scale only grows: an entrance that dipped would read as a twitch.
	prev := float32(0)
	for d := time.Duration(0); d <= 150*time.Millisecond; d += 5 * time.Millisecond {
		got := st.tabPreviewScale(start.Add(d))
		if got < prev {
			t.Fatalf("the entrance shrank at %v: %.3f then %.3f", d, prev, got)
		}
		prev = got
	}
	// A closing card is at full scale: the exit is the existing fade only.
	st.closing = start.Add(300 * time.Millisecond)
	st.opened = start.Add(100 * time.Millisecond)
	if got := st.tabPreviewScale(start.Add(150 * time.Millisecond)); got != 1 {
		t.Fatalf("a closing card is scaled %.3f, want the fade only", got)
	}

	// The shrink is about the centre, and a full-scale card is untouched.
	shrunk := tabPreviewEntranceRect(at, tabPreviewInScale)
	if math.Abs(float64(shrunk.W-at.W*tabPreviewInScale)) > 0.01 || math.Abs(float64(shrunk.H-at.H*tabPreviewInScale)) > 0.01 {
		t.Fatalf("the entrance box is %v x %v, want %.2f x %.2f", shrunk.W, shrunk.H, at.W*tabPreviewInScale, at.H*tabPreviewInScale)
	}
	if math.Abs(float64(at.X+at.W/2-(shrunk.X+shrunk.W/2))) > 0.01 || math.Abs(float64(at.Y+at.H/2-(shrunk.Y+shrunk.H/2))) > 0.01 {
		t.Fatalf("the entrance box %+v is not centred on %+v", shrunk, at)
	}
	if got := tabPreviewEntranceRect(at, 1); got != at {
		t.Fatalf("at full scale the box is %+v, want %+v untouched", got, at)
	}
}

// TestTabPreviewIsInert: the card neither scrolls the page under it nor lets
// a press through, while input outside it still works. The miniature itself
// has no scroll state to move.
func TestTabPreviewIsInert(t *testing.T) {
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	page := tabTestPage(tabPreviewNote())
	var scroll ui.ScrollState
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() {
			ui.Scroll(c).TrackScroll(&scroll).Fill().Children(func() {
				ui.Box(c).Height(2000).Background(theme.Paper(false))
			})
			ui.Box(c).Absolute().Left(at.X).Top(at.Y).Width(at.W).Height(at.H).
				OnClick(func() { clicks++ })
			ui.Box(c).Absolute().Left(450).Top(300).Width(100).Height(40).
				OnClick(func() { clicks++ })
			renderTabPreviewCard(c, page, 0, false, 1, at)
		})
	}, 600, 400)
	tt.Frame()
	before := tt.Image()

	tt.Scroll(at.X+at.W/2, at.Y+at.H/2, 0, 120)
	tt.Frame()
	if scroll.Y != 0 {
		t.Fatalf("a wheel over the card scrolled the page under it to %.1f", scroll.Y)
	}
	tt.ClickAt(at.X+at.W/2, at.Y+at.H/2)
	if clicks != 0 {
		t.Fatalf("a click over the card reached %d things under it", clicks)
	}
	after := tt.Image()
	for y := int(at.Y); y < int(at.Y+at.H); y++ {
		for x := int(at.X); x < int(at.X+at.W); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				t.Fatalf("the miniature moved after a wheel over it at (%d,%d)", x, y)
			}
		}
	}

	// Input elsewhere still works: the card is a local shield, not a modal one.
	tt.ClickAt(470, 320)
	if clicks != 1 {
		t.Fatalf("a click beside the card reached %d targets, want 1", clicks)
	}
	tt.Scroll(100, 380, 0, 120)
	tt.Frame()
	if scroll.Y <= 0 {
		t.Fatal("a wheel beside the card did not scroll the page")
	}
}

func tabByPath(t *testing.T, a *App, name string) workspace.TabID {
	t.Helper()
	for _, tab := range a.workspaceState.Tabs {
		for _, pane := range tab.Panes() {
			if strings.HasSuffix(filepath.ToSlash(pane.Document.Path), "/"+name) || filepath.Base(pane.Document.Path) == name {
				return tab.ID
			}
		}
	}
	t.Fatalf("no tab holds %q", name)
	return ""
}

// tabPreviewWindow renders just the strip, as the workbench does, with room
// under it for the card.
func tabPreviewWindow(a *App, w, h int) *ui.Tester {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			ui.Row(c).Height(44).Shrink(0).Children(func() { a.renderTabsBar(c) })
		})
	}, w, h)
	tt.Frame()
	return tt
}

// hoverTab rests the pointer on one tab's pill, found by id rather than by
// its label: the vault index can name a note by its heading or its file name,
// and either is the same pill. It returns the pill's rect.
func hoverTab(t *testing.T, a *App, tt *ui.Tester, tabID workspace.TabID) ui.Rect {
	t.Helper()
	for x := float32(8); x < 632; x += 4 {
		tt.Move(x, 22)
		if a.tabHover.Valid && a.tabHover.TabID == string(tabID) {
			tt.Frame()
			return a.tabHover.Rect
		}
	}
	t.Fatalf("the pill for tab %q is not on the strip: %v", tabID, tt.Texts())
	return ui.Rect{}
}

// TestTabPreviewDwellQuickPassAndGrace pins the three timing rules: a full
// dwell opens the card, a pass shorter than the dwell opens nothing and never
// ghosts one later, and a card that did open still fades through the grace.
func TestTabPreviewDwellQuickPassAndGrace(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "---\ntitle: Alpha title\n---\n\n# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "---\ntitle: Beta title\n---\n\n# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, tabByPath(t, a, "alpha-note.md"))
	betaPill := hoverTab(t, a, tt, tabByPath(t, a, "beta-note.md"))
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	bx, by := betaPill.X+betaPill.W/2, betaPill.Y+betaPill.H/2

	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if a.tabPreview.shown {
		t.Fatal("the card opened before the 450 ms dwell")
	}
	tt.Advance(280 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the card did not open after the dwell")
	}
	if a.tabPreview.tabID == "" || a.tabPreview.path != "alpha-note.md" {
		t.Fatalf("the card shows tab %q path %q, want Alpha", a.tabPreview.tabID, a.tabPreview.path)
	}

	// Leaving keeps it for the grace, then fades it over the fade time.
	tt.Move(620, 380)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if !a.tabPreview.shown || a.tabPreview.tabPreviewAlpha(tt.Now()) != 1 {
		t.Fatalf("150 ms after leaving: shown=%v alpha=%.2f, want the card still at rest",
			a.tabPreview.shown, a.tabPreview.tabPreviewAlpha(tt.Now()))
	}
	tt.Advance(100 * time.Millisecond)
	if got := a.tabPreview.tabPreviewAlpha(tt.Now()); got <= 0 || got >= 1 {
		t.Fatalf("250 ms after leaving the card's alpha is %.2f, want it fading", got)
	}
	tt.Advance(120 * time.Millisecond)
	if a.tabPreview.shown || a.tabPreview.tabID != "" {
		t.Fatalf("after the fade the state still has shown=%v tab=%q", a.tabPreview.shown, a.tabPreview.tabID)
	}

	// A quick pass: 120 ms on Alpha, 160 ms on Beta, then away. Nothing may
	// open, now or after the moment a stale leave fade would have shown it.
	tt.Move(ax, ay)
	tt.Advance(120 * time.Millisecond)
	tt.Move(bx, by)
	tt.Advance(160 * time.Millisecond)
	tt.Move(620, 380)
	tt.Frame()
	for i := 0; i < 20; i++ {
		tt.Advance(20 * time.Millisecond)
		if a.tabPreview.shown || a.tabPreview.tabID != "" {
			t.Fatalf("a quick pass flashed a card %v after leaving", tt.Now())
		}
	}
}

// TestTabPreviewOneCardTravels: crossing pills keeps the same state and moves
// the frame from the old target to the new one, ending exactly on it.
func TestTabPreviewOneCardTravels(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "---\ntitle: Alpha title\n---\n\n# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "---\ntitle: Beta title\n---\n\n# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, tabByPath(t, a, "alpha-note.md"))
	betaPill := hoverTab(t, a, tt, tabByPath(t, a, "beta-note.md"))
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	bx, by := betaPill.X+betaPill.W/2, betaPill.Y+betaPill.H/2
	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(480 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the card did not open")
	}
	from := a.tabPreview.at
	tt.Move(bx, by)
	tt.Frame()
	if !a.tabPreview.shown || a.tabPreview.tabID == "" {
		t.Fatal("crossing to the next pill dropped the card")
	}
	if a.tabPreview.target.X <= from.X {
		t.Fatalf("the second pill's target %.1f is not right of the first %.1f", a.tabPreview.target.X, from.X)
	}
	target := a.tabPreview.target
	last := a.tabPreview.at.X
	for i := 0; i < 8; i++ {
		tt.Advance(20 * time.Millisecond)
		x := a.tabPreview.at.X
		if x < last-0.01 || x > target.X+0.01 {
			t.Fatalf("the card's x went %.1f -> %.1f toward %.1f", last, x, target.X)
		}
		last = x
	}
	tt.Advance(120 * time.Millisecond)
	if a.tabPreview.at != target {
		t.Fatalf("the card settled at %+v, want exactly %+v", a.tabPreview.at, target)
	}
	if a.tabPreview.path != "beta-note.md" {
		t.Fatalf("the travelling card shows %q, want the Beta note", a.tabPreview.path)
	}
}

func textCount(texts []string, want string) int {
	n := 0
	for _, text := range texts {
		if text == want {
			n++
		}
	}
	return n
}

// TestTabPreviewCardAndTooltipAreAlternatives: the card and the tooltip are
// the two channels for the same hover, and the setting chooses exactly one.
func TestTabPreviewCardAndTooltipAreAlternatives(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 400)
	alphaTab := tabByPath(t, a, "alpha-note.md")
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tooltip := a.tabHover.Title
	if name := strings.TrimSuffix(filepath.Base(a.tabHover.Path), filepath.Ext(a.tabHover.Path)); name != "" && name != tooltip {
		tooltip += " · " + name
	}
	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the card is enabled by default and did not open")
	}
	resting := textCount(tt.Texts(), tooltip)
	if got := resting; tooltip == a.tabHover.Title && got < 2 {
		t.Fatalf("the resting pill's name appears %d times, want its label and its text: %v", got, tt.Texts())
	}

	// Turning the card off while it is open closes it on the next frame.
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.TabPreviewCardChanged, Enabled: false})
	tt.Frame()
	if a.tabPreview.shown || a.tabPreview.tabID != "" {
		t.Fatalf("the card survived its setting being turned off: shown=%v tab=%q", a.tabPreview.shown, a.tabPreview.tabID)
	}
	// With the card off, the tooltip is the hover affordance, and no card
	// ever opens.
	tt.Move(620, 380)
	tt.Frame()
	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	if a.tabPreview.shown {
		t.Fatal("the card opened while the setting was off")
	}
	if got := textCount(tt.Texts(), tooltip); got != resting+1 {
		t.Fatalf("the tooltip %q appears %d times with the card off, want %d: %v", tooltip, got, resting+1, tt.Texts())
	}

	// Turning it back on brings the card back and takes the tooltip away.
	a.settingsPanel.Dispatch(settingsui.Action{Kind: settingsui.TabPreviewCardChanged, Enabled: true})
	tt.Frame() // a live window would be invalidated by the setting
	tt.Advance(500 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the card did not return after its setting was turned back on")
	}
	if got := textCount(tt.Texts(), tooltip); got != resting {
		t.Fatalf("the tooltip %q appears %d times with the card back, want no tooltip (%d): %v", tooltip, got, resting, tt.Texts())
	}
}

func tabPaneCommands(t *testing.T, a *App, tabID workspace.TabID, fn func(noteeditor.Commands)) {
	t.Helper()
	tab, ok := a.tabByID(tabID)
	if !ok {
		t.Fatalf("tab %q is missing", tabID)
	}
	handle := a.workspaceHost.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		t.Fatalf("tab %q has no live pane", tabID)
	}
	if err := noteeditor.WithCommands(a.windows, handle, func(commands noteeditor.Commands) error {
		fn(commands)
		return nil
	}); err != nil {
		t.Fatalf("tab %q pane: %v", tabID, err)
	}
}

// TestTabPreviewShowsTheLiveBuffer: the card is the tab's page, not the file:
// an unsaved keystroke shows on the next frame, and the disk copy never moves.
func TestTabPreviewShowsTheLiveBuffer(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nOLD-TEXT on disk\n",
		"beta-note.md":  "# Beta heading\n\nbeta body\n",
	})
	alphaTab, _, ok := a.tabForPath(filepath.Join(root, "alpha-note.md"))
	if !ok {
		t.Fatal("the Alpha tab is missing")
	}
	tt := tabPreviewWindow(a, 640, 500)
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the card did not open")
	}
	if tt.HasText("LIVE-MARKER") {
		t.Fatal("the card already shows text that is not in the note")
	}
	tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
		if err := commands.ReplaceSystem("# Alpha heading\n\nLIVE-MARKER typed but unsaved\n"); err != nil {
			t.Fatal(err)
		}
	})
	tt.Advance(20 * time.Millisecond)
	if !tt.HasText("LIVE-MARKER") {
		t.Fatalf("the open card did not pick up the unsaved edit: %v", tt.Texts())
	}
	disk, err := os.ReadFile(filepath.Join(root, "alpha-note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(disk), "LIVE-MARKER") {
		t.Fatal("the fixture wrote the edit to disk; the test no longer proves the live buffer is read")
	}
}

// tabScrollNote is long enough that its two ends cannot share one card.
func tabScrollNote(name string) string {
	var b strings.Builder
	b.WriteString("# " + name + " heading\n\n")
	b.WriteString(name + "-START at the top.\n\n")
	for i := 0; i < 80; i++ {
		b.WriteString("filler words keep the page scrolling so the two markers are far apart\n\n")
	}
	b.WriteString(name + "-END at the bottom.\n")
	return b.String()
}

// TestTabPreviewMirrorsTheTabsOwnScroll: the card starts where the tab's pane
// is scrolled, and two background tabs keep their own places.
func TestTabPreviewMirrorsTheTabsOwnScroll(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": tabScrollNote("ALPHA"),
		"beta-note.md":  tabScrollNote("BETA"),
	})
	app := ui.NewTester(a.View, 1200, 800)
	app.Frame()
	app.Frame()
	alphaTab, _, ok := a.tabForPath(filepath.Join(root, "alpha-note.md"))
	if !ok {
		t.Fatal("the Alpha tab is missing")
	}
	betaTab, _, ok := a.tabForPath(filepath.Join(root, "beta-note.md"))
	if !ok {
		t.Fatal("the Beta tab is missing")
	}

	// The natural page, for where the end marker sits and where the card must
	// paint it once the pane is scrolled.
	alphaSrc := tabScrollNote("ALPHA")
	alphaNatural := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(theme.Paper(false)).Children(func() {
			ui.Column(c).Fill().Padding(0, tabPreviewPagePadX).Children(func() {
				markdownui.View(c, markdown.Parse(alphaSrc), tabTestOptions()).Scrollbars(false)
			})
		})
	}, 720, 4200)
	alphaNatural.Frame()
	end, ok := alphaNatural.Find("ALPHA-END at the bottom.")
	if !ok {
		t.Fatalf("the Alpha end marker is not in the natural page: %v", alphaNatural.Texts())
	}

	// Give each tab a place of its own: Alpha scrolls to its end, Beta stays
	// at its top.
	a.activateTab(alphaTab)
	app.Frame()
	app.Frame()
	var alphaScroll float32
	tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
		nav := commands.NavigationCommands()
		if nav == nil || !nav.RestorePosition(0, end.Y-100) {
			t.Fatal("the Alpha pane is not laid out")
		}
		alphaScroll = nav.ScrollY()
	})
	if alphaScroll < 500 {
		t.Fatalf("Alpha's scroll is only %.0f DIP", alphaScroll)
	}
	a.activateTab(betaTab)
	app.Frame()
	app.Frame()
	var betaScroll float32
	tabPaneCommands(t, a, betaTab, func(commands noteeditor.Commands) {
		betaScroll = commands.NavigationCommands().ScrollY()
	})

	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the Alpha card did not open")
	}
	if got := a.tabPreview.scroll; math.Abs(float64(got-alphaScroll)) > 1 {
		t.Fatalf("the card crops from %.1f, Alpha's pane is at %.1f", got, alphaScroll)
	}
	if !tt.HasText("ALPHA-END at the bottom.") {
		t.Fatalf("the Alpha card does not show the scrolled-to line: %v", tt.Texts())
	}
	innerTop := a.tabPreview.at.Y + tabPreviewMatHairline + tabPreviewMatInset
	k := tabPreviewScale(tabPreviewWidth - 2*(tabPreviewMatHairline+tabPreviewMatInset))
	// The visible crop starts at the scroll: the end marker is painted near
	// the top of the card, not a page-height below it.
	if r, ok := tt.Find("ALPHA-END at the bottom."); ok {
		want := innerTop + (end.Y-a.tabPreview.scroll)*k
		if math.Abs(float64(r.Y-want)) > 2 {
			t.Fatalf("the marker is painted at %.1f, want %.1f (its page y %.1f, scroll %.1f, k %.4f)", r.Y, want, end.Y, a.tabPreview.scroll, k)
		}
		if r.Y-innerTop > 80 {
			t.Fatalf("the scrolled-to line is %.0f DIP into the card, want it near the top", r.Y-innerTop)
		}
	} else {
		t.Fatal("the marker's painted rect is missing")
	}
	if r, ok := tt.Find("ALPHA-END at the bottom."); ok {
		want := innerTop + (end.Y-a.tabPreview.scroll)*k
		if math.Abs(float64(r.Y-want)) > 2 {
			t.Fatalf("the marker is painted at %.1f, want %.1f (its page y %.1f, scroll %.1f, k %.4f)", r.Y, want, end.Y, a.tabPreview.scroll, k)
		}
	} else {
		t.Fatal("the marker's painted rect is missing")
	}

	// Beta keeps its own, much smaller offset: the card must not borrow
	// Alpha's place.
	betaPill := hoverTab(t, a, tt, betaTab)
	bx, by := betaPill.X+betaPill.W/2, betaPill.Y+betaPill.H/2
	tt.Move(bx, by)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if got := a.tabPreview.scroll; math.Abs(float64(got-betaScroll)) > 1 {
		t.Fatalf("the Beta card crops from %.1f, Beta's pane is at %.1f", got, betaScroll)
	}
	if a.tabPreview.path != "beta-note.md" {
		t.Fatalf("the card shows %q, want beta-note.md", a.tabPreview.path)
	}
}

// TestTabPressSpringsBackAndClears: a press that ends must let the pill go.
// The strip writes Pressed only while the pointer holds it, so the app must
// read its Valid flag instead of a stale id — before that fix the squeeze
// stayed at 0.97 for ever and the painted fill never widened again.
func TestTabPressSpringsBackAndClears(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"alpha-note.md": "# Alpha heading\n\nalpha body\n",
		"beta-note.md":  "# Beta heading\n\nbeta body\n",
	})
	tt := tabPreviewWindow(a, 640, 300)
	betaTab := tabByPath(t, a, "beta-note.md")
	pill := hoverTab(t, a, tt, betaTab)
	bx, by := pill.X+pill.W/2, pill.Y+pill.H/2
	mid := int(pill.Y + pill.H/2)
	resting := tt.Image().RGBAAt(int(pill.X)+1, mid)

	tt.Press(bx, by)
	tt.Frame()
	if a.tabPress.ID == "" {
		t.Fatal("the press did not reach the strip")
	}
	tt.Advance(120 * time.Millisecond)
	if got := a.tabPress.ScaleX; got < 0.965 || got > 0.975 {
		t.Fatalf("120 ms into the hold the pill is squeezed to %.4f, want 0.97", got)
	}
	if got := tt.Image().RGBAAt(int(pill.X)+1, mid); got == resting {
		t.Fatal("the held pill's fill did not narrow on screen")
	}

	tt.Release(bx, by)
	var scales []float32
	cleared := false
	for i := 0; i < 24; i++ {
		tt.Advance(16 * time.Millisecond)
		if a.tabPress.ID == "" {
			cleared = true
			break
		}
		scales = append(scales, a.tabPress.ScaleX)
	}
	if !cleared {
		t.Fatalf("the released press never cleared: still %+v", a.tabPress)
	}
	overshoot := false
	for _, scale := range scales {
		if scale > 1 {
			overshoot = true
		}
		if scale > 1.02 || scale < 0.965 {
			t.Fatalf("the spring went to %.4f, outside the intended 0.97..1.01", scale)
		}
	}
	if !overshoot {
		t.Fatalf("the release never sprung past rest: %v", scales)
	}
	if last := scales[len(scales)-1]; last < 0.999 || last > 1.01 {
		t.Fatalf("the last squeeze before clearing is %.4f, want it settled at 1", last)
	}
	if got := tt.Image().RGBAAt(int(pill.X)+1, mid); got != resting {
		t.Fatalf("the pill's fill did not return to its resting width: %v, want %v", got, resting)
	}

	// A press canceled while the pointer moves on must not survive as a
	// stale id either: the next pill is not the held one.
	alphaPill := hoverTab(t, a, tt, tabByPath(t, a, "alpha-note.md"))
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.Press(ax, ay)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if a.tabPress.ID == "" {
		t.Fatal("the second press did not start")
	}
	tt.CancelPress()
	tt.Frame()
	if a.tabPressed.TabID != "" || a.tabPressed.Valid {
		t.Fatalf("the canceled press survived in the strip's state: %+v", a.tabPressed)
	}
	tt.Advance(400 * time.Millisecond)
	if a.tabPress != (tabs.Press{}) {
		t.Fatalf("the canceled press still squeezes the strip: %+v", a.tabPress)
	}
}

// TestTabPreviewPageCache: a hovered card re-parses when the pane's text
// changes and not once between keystrokes. It also reports the cost of the
// parse and of the frames, the numbers the design's budget is set from.
func TestTabPreviewPageCache(t *testing.T) {
	a, root := windowTestApp(t, map[string]string{
		"alpha-note.md": tabScrollNote("ALPHA"),
		"beta-note.md":  tabScrollNote("BETA"),
	})
	alphaTab, _, ok := a.tabForPath(filepath.Join(root, "alpha-note.md"))
	if !ok {
		t.Fatal("the Alpha tab is missing")
	}
	tt := tabPreviewWindow(a, 640, 400)
	alphaPill := hoverTab(t, a, tt, alphaTab)
	ax, ay := alphaPill.X+alphaPill.W/2, alphaPill.Y+alphaPill.H/2
	tt.Move(ax, ay)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	if !a.tabPreview.shown {
		t.Fatal("the card did not open")
	}
	doc := a.tabPreview.page.doc
	for i := 0; i < 5; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	if a.tabPreview.page.doc != doc {
		t.Fatal("the card re-parsed the note while only being hovered")
	}
	tabPaneCommands(t, a, alphaTab, func(commands noteeditor.Commands) {
		edited := strings.Replace(tabScrollNote("ALPHA"), "ALPHA-START at the top.\n\n",
			"EDITED after the hover.\n\nALPHA-START at the top.\n\n", 1)
		if err := commands.ReplaceSystem(edited); err != nil {
			t.Fatal(err)
		}
	})
	tt.Advance(16 * time.Millisecond)
	if a.tabPreview.page.doc == doc {
		t.Fatal("an edit while the card is open did not invalidate the parsed page")
	}
	if !tt.HasText("EDITED after the hover.") {
		t.Fatalf("the edit is not on the card: %v", tt.Texts())
	}

	// Cost, measured on this machine's headless toolkit: a cold parse of the
	// page, the first card frame, and the steady per-frame layout.
	src := tabScrollNote("ALPHA")
	parse := time.Now()
	page := a.tabPreviewPageOf("alpha-note.md", "sans-serif", src, true)
	parseCost := time.Since(parse)
	if !page.ready {
		t.Fatal("the cost fixture did not parse")
	}
	at := ui.Rect{X: 20, Y: 20, W: tabPreviewWidth, H: tabPreviewHeight}
	card := tabTestCard(t, page, 0, false, at)
	first := time.Now()
	card.Frame()
	firstCost := time.Since(first)
	var total time.Duration
	const frames = 30
	for i := 0; i < frames; i++ {
		start := time.Now()
		card.Frame()
		total += time.Since(start)
	}
	steady := total / frames
	edit := time.Now()
	_ = a.tabPreviewPageOf("alpha-note.md", "sans-serif", src+"\nEDITED.\n", true)
	editCost := time.Since(edit)
	// A deep scroll lays out every row above the crop; the cost grows with
	// the scroll, which is why the number is reported beside the shallow one.
	deep := tabTestCard(t, page, 2400, false, at)
	var deepTotal time.Duration
	for i := 0; i < frames; i++ {
		start := time.Now()
		deep.Frame()
		deepTotal += time.Since(start)
	}
	t.Logf("tab preview cost: parse %v, first frame %v, steady shallow frame %v, steady at 2400 DIP scroll %v, parse after one edit %v (headless ui.Tester, %d-line note)",
		parseCost, firstCost, steady, deepTotal/frames, editCost, strings.Count(src, "\n")+1)
}
