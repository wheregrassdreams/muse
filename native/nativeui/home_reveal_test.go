package nativeui

import (
	"image"
	"image/draw"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	shellui "muse/nativeui/workbench/framework/shell"
	"muse/theme"
)

// homeCardRect is the clicked card's sheet: the largest element whose
// accessible name is the note's title. The tab strip shows the same title and
// comes first in the tree, so Find alone would click the pill, not the card.
func homeCardRect(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	var card ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Name != label || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if info.Bounds.W*info.Bounds.H > card.W*card.H {
			card = info.Bounds
		}
	}
	if card.W <= 0 {
		t.Fatalf("no %q card; texts=%q", label, tt.Texts())
	}
	return card
}

// openCard clicks a home card by the name the card shows and returns the
// tester to the first frame the transition owns.
func openCard(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	card := homeCardRect(t, tt, label)
	tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
	tt.Frame()
}

// paletteDistance is how far a pixel is from a colour: the paper and the
// canvas are 22 levels apart in light appearance, so a tolerance of 8 keeps
// ink and a fading overview out while catching a page that has not arrived.
func paletteDistance(img *image.RGBA, x, y int, color ui.Color) int {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		return 1 << 20
	}
	c := img.RGBAAt(x, y)
	d := func(a, b uint8) int {
		v := int(a) - int(b)
		if v < 0 {
			v = -v
		}
		return v
	}
	return max(d(c.R, color.R), max(d(c.G, color.G), d(c.B, color.B)))
}

// TestHomeCardExpandsIntoTheNotePage is the transition's contract: the click
// moves the state at once, the paper starts as the clicked card, is strictly
// between the card and the page halfway through, and the frame after the
// landing is the plain note page with the note on it.
func TestHomeCardExpandsIntoTheNotePage(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	tt.SetWindowActive(true)
	openOverview(t, tt)
	card := homeCardRect(t, tt, "Card Alpha")
	alphaPath := filepath.Join(a.root, "Alpha.md")

	tt.Frame()
	before := cloneImage(tt.Image())
	tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
	tt.Frame()

	// The state is the target's from the click: only the animation is late.
	if a.homeVisible {
		t.Fatal("the overview is still the shown view after a card click")
	}
	if a.documentPath() != alphaPath {
		t.Fatalf("shown document = %q, want %q", a.documentPath(), alphaPath)
	}
	if a.reveal.flight.Start.IsZero() || !a.revealNow.Live {
		t.Fatal("the card did not start the expanding transition")
	}
	if !a.revealNow.Bare {
		t.Fatal("the canvas should paint no paper while the sheet is flying")
	}
	anchor := a.revealNow.Sheet
	target := a.revealNow.target.Rect
	if !sameRect(anchor, card) {
		t.Fatalf("binding sheet = %+v, want the clicked card %+v", anchor, card)
	}
	// The click frame still shows the overview it clicked: the receding copy
	// is the same build, so the sheet's first frame is not a flash.
	if diff := differentPixels(before, tt.Image(), a.revealNow.homePane); diff > 0 {
		t.Fatalf("the overview changed on the click frame: %d pixels differ", diff)
	}
	if a.revealNow.SheetAlpha != 0 {
		t.Fatalf("the sheet starts at alpha %v, want the card itself", a.revealNow.SheetAlpha)
	}
	if !sameRect(a.revealNow.Content, anchor) {
		t.Fatalf("the note starts at %+v, want the clicked card %+v", a.revealNow.Content, anchor)
	}
	if target.W <= anchor.W || target.H <= anchor.H {
		t.Fatalf("page %+v is not larger than the card %+v", target, anchor)
	}
	if a.revealNoteDraws == 0 {
		t.Fatal("the flight never drew the note's content")
	}

	// Early in the flight: the paper and the note are both between the card
	// and the page, the ink is up, and the note layer is the real workspace.
	// One frame after the click, while the sheet's own fade is still running.
	tt.Advance(20 * time.Millisecond)
	mid := a.revealNow
	if !mid.Live || !mid.Bare {
		t.Fatalf("mid-flight frame is live=%v bare=%v", mid.Live, mid.Bare)
	}
	if mid.Sheet == anchor || mid.Sheet == target {
		t.Fatalf("mid sheet = %+v, want a size between the card and the page", mid.Sheet)
	}
	if mid.Sheet.X >= anchor.X || mid.Sheet.Y >= anchor.Y {
		t.Fatalf("mid sheet %+v, want it moving toward the page from %+v", mid.Sheet, anchor)
	}
	if mid.Sheet.W <= anchor.W || mid.Sheet.H <= anchor.H || mid.Sheet.W >= target.W || mid.Sheet.H >= target.H {
		t.Fatalf("mid sheet %+v is not between the card %+v and the page %+v", mid.Sheet, anchor, target)
	}
	if mid.Content.W <= anchor.W || mid.Content.H <= anchor.H || mid.Content.W >= mid.Sheet.W || mid.Content.H >= mid.Sheet.H {
		t.Fatalf("mid note page %+v is not mapped inside the paper %+v", mid.Content, mid.Sheet)
	}
	if mid.ContentAlpha >= 1 || mid.ContentAlpha <= 0.5 {
		t.Fatalf("mid note ink alpha = %v, want it up but still arriving", mid.ContentAlpha)
	}
	if mid.HomeAlpha >= 0.5 {
		t.Fatalf("mid overview alpha = %v, want it receding", mid.HomeAlpha)
	}
	if wantsH := target.H / target.W; mid.Sheet.H/mid.Sheet.W < wantsH-0.35 {
		// The page is wider than the card; the sheet must be on its way to the
		// page's proportions, not a card merely moved.
		t.Fatalf("mid sheet aspect = %.2f, page %.2f", mid.Sheet.H/mid.Sheet.W, wantsH)
	}
	// The paper covers the content; the page's far corner the sheet has not
	// reached yet is still the window behind the receding overview.
	img := tt.Image()
	if d := paletteDistance(img, int(mid.Sheet.X+mid.Sheet.W/2), int(mid.Sheet.Y+mid.Sheet.H/2), theme.Paper(false)); d > 10 {
		t.Fatalf("the flying sheet is not paper at its centre: distance %d", d)
	}
	probeX, probeY := int(target.X+target.W-24), int(target.Y+target.H-24)
	if d := paletteDistance(img, probeX, probeY, theme.Paper(false)); d < 12 {
		t.Fatalf("the page's far corner is already paper (%d from it) before the sheet arrived", d)
	}

	// Past the landing: no overlay, the normal note page, and the note's ink
	// on the paper where the sheet landed.
	tt.Advance(300 * time.Millisecond)
	if a.revealNow.Live || !a.reveal.flight.Start.IsZero() {
		t.Fatalf("the transition survived its landing: now=%+v flight=%+v", a.revealNow.Frame, a.reveal.flight)
	}
	if frame := a.workbenchFrame(nil); frame.CanvasFlight {
		t.Fatal("the shell still paints a bare canvas after the transition")
	}
	img = tt.Image()
	if d := paletteDistance(img, probeX, probeY, theme.Paper(false)); d > 10 {
		t.Fatalf("the page's far corner is not paper after the transition: distance %d", d)
	}
	if a.documentPath() != alphaPath {
		t.Fatalf("shown document = %q after the transition, want %q", a.documentPath(), alphaPath)
	}
	if !tt.HasText("Card Alpha") {
		t.Fatalf("the note's content is not on the page; texts=%q", tt.Texts())
	}
}

// TestPressingAHomeCardHoldsTheFlight: the note opens on the release, as it
// always did, and holding the card neither starts the flight nor changes the
// card's paper. The first flight frame is the overview the press began on.
func TestPressingAHomeCardHoldsTheFlight(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	tt.SetWindowActive(true)
	openOverview(t, tt)
	card := homeCardRect(t, tt, "Card Alpha")
	x, y := card.X+card.W/2, card.Y+card.H/2

	tt.Move(x, y)
	tt.Frame()
	before := cloneImage(tt.Image())
	tt.Press(x, y)
	tt.Frame()
	if !a.homeVisible || !a.reveal.flight.Start.IsZero() || a.revealNow.Live {
		t.Fatalf("the press opened the note: home=%v live=%v", a.homeVisible, a.revealNow.Live)
	}
	if diff := differentPixels(before, tt.Image(), card); diff > 0 {
		t.Fatalf("the card changed under the press: %d pixels", diff)
	}
	tt.Advance(100 * time.Millisecond)
	if !a.homeVisible || !a.reveal.flight.Start.IsZero() {
		t.Fatal("holding the card started the flight before the release")
	}
	tt.Release(x, y)
	tt.Frame()
	if a.homeVisible || !a.revealNow.Live {
		t.Fatalf("the release did not start the flight: home=%v live=%v", a.homeVisible, a.revealNow.Live)
	}
	if diff := differentPixels(before, tt.Image(), a.revealNow.homePane); diff > 0 {
		t.Fatalf("the flight's first frame differs from the overview by %d pixels", diff)
	}
}

// TestHomeCardTransitionKeepsStateImmediate: history and the tab exist at the
// click, not after the animation. A transition that gated them would lose the
// tab, the focus or the restored caret whenever the window closed mid-flight.
func TestHomeCardTransitionKeepsStateImmediate(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	openOverview(t, tt)
	openCard(t, tt, "Card Alpha")
	tt.Frame()
	if a.homeVisible {
		t.Fatal("the overview is still shown on the click's own frame")
	}
	tab, ok := a.tabByID(a.workspaceState.ActiveTab)
	if !ok || len(tab.Panes()) == 0 {
		t.Fatalf("no active tab after the click: %+v", a.workspaceState.Tabs)
	}
	if got := tab.Panes()[0].Document.Path; got != filepath.Join(a.root, "Alpha.md") {
		t.Fatalf("active tab holds %q, want the clicked note", got)
	}
	if a.activeHistory() == nil {
		t.Fatal("history was not recorded for the opened note")
	}
}

// TestDoublePressOnACardOpensOneTab: the second press of a double click lands
// on the card the first one is already opening. It is one tab and one sheet,
// never a second open behind the transition.
func TestDoublePressOnACardOpensOneTab(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	openOverview(t, tt)
	card := homeCardRect(t, tt, "Card Alpha")
	x, y := card.X+card.W/2, card.Y+card.H/2
	before := len(a.workspaceState.Tabs)
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if got := len(a.workspaceState.Tabs); got != before {
		t.Fatalf("a double click made %d tabs, want the %d it started with", got, before)
	}
	alpha := 0
	for _, tab := range a.workspaceState.Tabs {
		for _, pane := range tab.Panes() {
			if sameDocumentPath(pane.Document.Path, filepath.Join(a.root, "Alpha.md")) {
				alpha++
			}
		}
	}
	if alpha != 1 {
		t.Fatalf("the clicked note is open in %d panes, want 1", alpha)
	}
	if !a.revealNow.Live {
		t.Fatal("the double click left no sheet to land")
	}
}

// TestHomeCardTransitionFallsBackToInstant: with a desktop asking for less
// motion the note opens with no sheet, no overlay and no bare canvas.
func TestHomeCardTransitionFallsBackToInstant(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	openOverview(t, tt)
	openCard(t, tt, "Card Alpha")
	tt.Frame()
	if !a.reveal.flight.Start.IsZero() || a.revealNow.Live {
		t.Fatalf("reduced motion still started a transition: %+v", a.reveal.flight)
	}
	if a.homeVisible {
		t.Fatal("the note did not open")
	}
	if got, want := a.documentPath(), filepath.Join(a.root, "Alpha.md"); got != want {
		t.Fatalf("shown document = %q, want %q", got, want)
	}
	if frame := a.workbenchFrame(nil); frame.CanvasFlight {
		t.Fatal("reduced motion left the canvas bare")
	}
	tt.Advance(320 * time.Millisecond)
	if a.revealNow.Live {
		t.Fatal("a transition appeared after the reduced-motion fallback")
	}
}

// TestNavigationDuringTheFlightRetiresIt: choosing another tab mid-flight
// drops the sheet on the next frame, with no stuck overlay and no frame of the
// old page over the new one.
func TestNavigationDuringTheFlightRetiresIt(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	openOverview(t, tt)
	openCard(t, tt, "Card Alpha")
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	if !a.revealNow.Live {
		t.Fatal("the flight ended before the interruption could be tested")
	}
	pill, ok := tt.Find("Card Beta")
	if !ok || pill.Y > 60 {
		t.Fatalf("no tab pill for the second note; rect=%+v texts=%q", pill, tt.Texts())
	}
	tt.ClickAt(pill.X+10, pill.Y+pill.H/2)
	tt.Frame()
	if a.revealNow.Live || !a.reveal.flight.Start.IsZero() {
		t.Fatalf("the sheet survived a tab change: %+v", a.revealNow.Frame)
	}
	if got, want := a.documentPath(), filepath.Join(a.root, "Beta.md"); got != want {
		t.Fatalf("shown document = %q, want %q", got, want)
	}
	if a.homeVisible {
		t.Fatal("a tab click left the overview up")
	}
	tt.Advance(320 * time.Millisecond)
	if a.revealNow.Live || !a.reveal.flight.Start.IsZero() {
		t.Fatal("the retried transition came back after it was retired")
	}
	img := tt.Image()
	px, py := int(a.paneRect.X+a.paneRect.W-40), int(a.paneRect.Y+a.paneRect.H-40)
	if d := paletteDistance(img, px, py, theme.Paper(false)); d > 12 {
		t.Fatalf("the new note's page is not paper after the interruption: distance %d", d)
	}
}

// TestHomeDuringTheFlightRetiresIt: choosing Home mid-flight returns to the
// overview at once, with the sheet gone rather than fading over the home.
func TestHomeDuringTheFlightRetiresIt(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	openOverview(t, tt)
	openCard(t, tt, "Card Alpha")
	tt.Advance(60 * time.Millisecond)
	if !a.revealNow.Live {
		t.Fatal("the flight ended before Home could interrupt it")
	}
	var home ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Name == "Home" && info.Bounds.Y < 60 && info.Bounds.W > 0 {
			home = info.Bounds
			break
		}
	}
	if home.W <= 0 {
		t.Fatalf("no Home pill in the strip; texts=%q", tt.Texts())
	}
	tt.ClickAt(home.X+home.W/2, home.Y+home.H/2)
	tt.Frame()
	if a.revealNow.Live || !a.reveal.flight.Start.IsZero() {
		t.Fatalf("the sheet survived Home: %+v", a.revealNow.Frame)
	}
	if !a.homeVisible {
		t.Fatal("Home did not return to the overview")
	}
	if _, ok := tt.Find("Card Alpha"); !ok {
		t.Fatalf("the overview did not come back; texts=%q", tt.Texts())
	}
}

// TestResizingDuringTheFlightRetargetsThePage: the sheet is aimed at the page
// the window has now, not the one it had when the card was clicked.
func TestResizingDuringTheFlightRetargetsThePage(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	openOverview(t, tt)
	openCard(t, tt, "Card Alpha")
	tt.Frame()
	before := a.revealNow.target.Rect
	tt.Advance(48 * time.Millisecond)

	tt.SetSize(1000, 700)
	tt.Advance(32 * time.Millisecond)
	if !a.revealNow.Live {
		t.Fatal("the flight did not survive the resize")
	}
	after := a.revealNow.target.Rect
	if delta := before.W - after.W; math.Abs(float64(delta-200)) > 4 {
		t.Fatalf("sheet lost %.1f of width on a 200 DIP narrower window, want 200", delta)
	}
	if want := a.panelW + 8; math.Abs(float64(after.X-want)) > 2 {
		// Card mode's page starts one inset in from the sidebar's edge.
		t.Fatalf("retargeted page x = %.1f, want the visible pane's %.1f", after.X, want)
	}
	tt.Advance(400 * time.Millisecond)
	if a.revealNow.Live || !a.reveal.flight.Start.IsZero() {
		t.Fatalf("the flight did not finish after the resize: %+v", a.revealNow.Frame)
	}
	if got, want := a.documentPath(), filepath.Join(a.root, "Alpha.md"); got != want {
		t.Fatalf("shown document = %q, want %q", got, want)
	}
}

// TestHomeCardExpandsInFlatMode: the flush editor has no card to expand into,
// so its whole paper is the page. The sheet still grows out of the clicked
// card, stops below the strip, and lands under a band that has become paper.
func TestHomeCardExpandsInFlatMode(t *testing.T) {
	for _, tabsInside := range []bool{true, false} {
		t.Run(map[bool]string{true: "tabs-inside", false: "tabs-outside"}[tabsInside], func(t *testing.T) {
			a, tt, _ := homeCanvasFixture(t)
			a.flat, a.tabsInside = true, tabsInside
			tt.Frame()
			tt.Frame()
			openOverview(t, tt)
			card := homeCardRect(t, tt, "Card Alpha")
			tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
			tt.Frame()
			if !a.revealNow.Live || !a.revealNow.Bare {
				t.Fatalf("no flight in the flat canvas: live=%v bare=%v", a.revealNow.Live, a.revealNow.Bare)
			}
			target := a.revealNow.target.Rect
			if math.Abs(float64(target.X-a.panelW)) > 1 {
				t.Fatalf("flat page starts at x=%.1f, want the pane's %.1f", target.X, a.panelW)
			}
			bandTop := float32(44)
			if !tabsInside {
				// The document's header row is chrome on the page; the sheet
				// starts under it, below the chrome strip too.
				bandTop = 88
			}
			if math.Abs(float64(target.Y-bandTop)) > 1 {
				t.Fatalf("flat page starts at y=%.1f, want below the chrome's %.0f", target.Y, bandTop)
			}
			if math.Abs(float64(target.W-(1200-a.panelW))) > 1 {
				t.Fatalf("flat page width = %.1f, want the whole pane %.1f", target.W, 1200-a.panelW)
			}
			if a.revealNow.target.Radius != [4]float32{} {
				t.Fatalf("flat page radii = %v, want the flush sheet", a.revealNow.target.Radius)
			}
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if a.revealNow.Live {
				t.Fatal("the flat flight did not finish")
			}
			img := tt.Image()
			px, py := int(a.paneRect.X+a.paneRect.W-40), int(a.paneRect.Y+a.paneRect.H-40)
			if d := paletteDistance(img, px, py, theme.Paper(false)); d > 12 {
				t.Fatalf("the flat page is not paper after the flight: distance %d", d)
			}
		})
	}
}

// TestRevealTargetNeedsAPage: with no page geometry the transition is never
// attempted, which is the instant switch.
func TestRevealTargetNeedsAPage(t *testing.T) {
	for _, content := range []ui.Rect{
		{}, {W: 400}, {H: 400}, {W: 2, H: 2}, {W: -10, H: 400},
	} {
		if _, ok := revealTarget(content, false, false); ok {
			t.Fatalf("a %+v content rect produced a landing page", content)
		}
	}
	content := ui.Rect{W: 900, H: 700}
	paper, radius := shellui.CanvasPaper(content, false, false)
	if radius != 10 {
		t.Fatalf("card page radius = %v, want 10", radius)
	}
	if paper != (ui.Rect{X: 8, Y: 8, W: 884, H: 684}) {
		t.Fatalf("card page = %+v, want the 8 DIP card inset", paper)
	}
	target, ok := revealTarget(content, false, false)
	if !ok {
		t.Fatal("a valid card canvas produced no landing page")
	}
	if want := (ui.Rect{X: 8, Y: 8 + 1 + 44, W: 884, H: 684 - 45}); target.Rect != want {
		t.Fatalf("card sheet = %+v, want the page below the strip %+v", target.Rect, want)
	}
	if target.Radius != [4]float32{0, 0, 10, 10} {
		t.Fatalf("card sheet radii = %v, want square under the strip and rounded at the page", target.Radius)
	}
	if want := (ui.Rect{X: 9, Y: 53, W: 882, H: 638}); target.Page != want {
		t.Fatalf("card note page = %+v, want the canvas rect %+v", target.Page, want)
	}
	cardOut, ok := revealTarget(content, false, true)
	if !ok {
		t.Fatal("a card canvas with a chrome strip produced no landing page")
	}
	if want := (ui.Rect{X: 9, Y: 45, W: 882, H: 646}); cardOut.Page != want {
		t.Fatalf("card note page beside a chrome strip = %+v, want %+v", cardOut.Page, want)
	}

	flatIn, ok := revealTarget(content, true, false)
	if !ok {
		t.Fatal("a flat canvas produced no landing page")
	}
	if want := (ui.Rect{X: 0, Y: 44, W: 900, H: 656}); flatIn.Rect != want {
		t.Fatalf("flat sheet with the strip on the page = %+v, want %+v", flatIn.Rect, want)
	}
	if flatIn.Radius != [4]float32{} {
		t.Fatalf("flat sheet radii = %v, want square", flatIn.Radius)
	}
	if flatIn.Page != flatIn.Rect {
		t.Fatalf("flat note page = %+v, want the whole sheet %+v", flatIn.Page, flatIn.Rect)
	}
	flatOut, ok := revealTarget(content, true, true)
	if !ok {
		t.Fatal("a flat canvas with a chrome strip produced no landing page")
	}
	if want := (ui.Rect{X: 0, Y: 88, W: 900, H: 612}); flatOut.Rect != want {
		t.Fatalf("flat sheet under the chrome strip and the header = %+v, want %+v", flatOut.Rect, want)
	}
}

// TestFlightCarriesTheNoteInk: while the sheet is in the air, the pixels
// inside it are the note's own page, not blank paper. The headless tester on a
// host without text shaping paints no glyphs at all, so the test first proves
// the environment can draw ink on a normal page and skips where it cannot.
func TestFlightCarriesTheNoteInk(t *testing.T) {
	a, tt, _ := homeCanvasFixture(t)
	tt.SetWindowActive(true)

	// A normal note page: is this environment drawing ink at all?
	openOverview(t, tt)
	pill, ok := tt.Find("Card Beta")
	if !ok || pill.Y > 60 {
		t.Fatalf("no tab pill to open a note normally; rect=%+v texts=%q", pill, tt.Texts())
	}
	tt.ClickAt(pill.X+10, pill.Y+pill.H/2)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	page := a.paneRect
	if ink := pageInk(tt.Image(), page, 24); ink == 0 {
		t.Skip("this headless host cannot shape text, so no page has ink to compare")
	}

	openOverview(t, tt)
	openCard(t, tt, "Card Alpha")
	tt.Advance(45 * time.Millisecond)
	if !a.revealNow.Live || a.revealNow.Landing {
		t.Fatalf("no flying frame to sample: live=%v landing=%v", a.revealNow.Live, a.revealNow.Landing)
	}
	content := a.revealNow.Content
	if ink := pageInk(tt.Image(), content, 2); ink == 0 {
		t.Fatalf("the flying page at %+v is blank paper; want the note's ink on it", content)
	}
}

// pageInk counts the pixels inside rect that are not the paper, inset by
// margin to leave its own edge out.
func pageInk(img *image.RGBA, rect ui.Rect, margin float32) int {
	paper := theme.Paper(false)
	left, top := int(rect.X+margin), int(rect.Y+margin)
	right, bottom := int(rect.X+rect.W-margin), int(rect.Y+rect.H-margin)
	ink := 0
	for y := max(top, 0); y < min(bottom, img.Bounds().Dy()); y++ {
		for x := max(left, 0); x < min(right, img.Bounds().Dx()); x++ {
			if paletteDistance(img, x, y, paper) > 12 {
				ink++
			}
		}
	}
	return ink
}

// cloneImage copies the tester's frame, whose buffer the next frame reuses.
func cloneImage(src *image.RGBA) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	return out
}

// differentPixels counts the pixels that changed inside rect.
func differentPixels(before, after *image.RGBA, rect ui.Rect) int {
	changed := 0
	left, top := int(rect.X), int(rect.Y)
	right, bottom := left+int(rect.W), top+int(rect.H)
	right = min(right, before.Bounds().Dx(), after.Bounds().Dx())
	bottom = min(bottom, before.Bounds().Dy(), after.Bounds().Dy())
	for y := max(top, 0); y < bottom; y++ {
		for x := max(left, 0); x < right; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	return changed
}

// sameRect reports whether two rects are the same within a DIP, the slack a
// committed layout and the tween's arithmetic can leave.
func sameRect(a, b ui.Rect) bool {
	const slack = 1
	return math.Abs(float64(a.X-b.X)) <= slack && math.Abs(float64(a.Y-b.Y)) <= slack &&
		math.Abs(float64(a.W-b.W)) <= slack && math.Abs(float64(a.H-b.H)) <= slack
}
