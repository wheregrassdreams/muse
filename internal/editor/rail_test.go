package editor

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/text/layout"
	"github.com/wheregrassdreams/tarn/internal/editor/navigationrail"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTheRailJumpFlashRenders writes the landing wash at 2× in both
// appearances: on arrival, at the end of the hold, half faded, and gone. It is
// inert without TARN_RAILPANEL_RENDER_DIR.

func TestTheRailJumpFlashRenders(t *testing.T) {
	dir := os.Getenv("TARN_RAILPANEL_RENDER_DIR")
	if dir == "" {
		t.Skip("TARN_RAILPANEL_RENDER_DIR is unset; visual shots are opt-in")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		h := newHarness(t, compactRailDoc(10))
		if dark {
			h.tt.SetDark(true)
		}
		h.tt.SetScale(2)
		h.frame()
		leaf := h.e.railLeaves[3]
		h.e.railFlash = railFlash{offset: leaf.start, at: time.Now()}
		h.frame()
		writeFlashShot(t, dir, name+"-flash-arrival", h.tt.Image())
		h.tt.Advance(railFlashHold)
		h.frame()
		writeFlashShot(t, dir, name+"-flash-hold", h.tt.Image())
		h.tt.Advance(railFlashFade / 2)
		h.frame()
		writeFlashShot(t, dir, name+"-flash-half", h.tt.Image())
		h.tt.Advance(railFlashFade)
		h.frame()
		writeFlashShot(t, dir, name+"-flash-gone", h.tt.Image())
		_ = ui.Rect{}
	}
}

func writeFlashShot(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: no image", name)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

var _ = time.Millisecond

// TestTheJumpFlashHoldsThenFadesToNothing: the landing wash arrives at a quiet
// twelve percent of the accent, holds, and decays monotonically to zero.
func TestTheJumpFlashHoldsThenFadesToNothing(t *testing.T) {
	start := railFlashAlpha(0)
	if start <= 0 || start > 0.14 {
		t.Fatalf("the flash starts at %.3f, want a quiet positive ink", start)
	}
	prev := start
	for d := time.Duration(0); d <= 1500*time.Millisecond; d += 10 * time.Millisecond {
		alpha := railFlashAlpha(d)
		if alpha > prev+1e-6 {
			t.Fatalf("the flash rose at %v: %.4f after %.4f", d, alpha, prev)
		}
		prev = alpha
	}
	if got := railFlashAlpha(railFlashHold); got != start {
		t.Fatalf("held ink = %.3f at the end of the hold, want %.3f", got, start)
	}
	if got := railFlashAlpha(railFlashHold + 10*time.Millisecond); got >= start {
		t.Fatalf("the fade did not start after the hold: %.3f", got)
	}
	if got := railFlashAlpha(railFlashHold + railFlashFade); got != 0 {
		t.Fatalf("the flash is %.3f at the end of its fade, want 0", got)
	}
	if got := railFlashAlpha(2 * time.Second); got != 0 {
		t.Fatalf("the flash is %.3f long after its fade, want 0", got)
	}
}

// copyFrame keeps a frame's pixels: the tester reuses its surface.
func copyFrame(img *image.RGBA) *image.RGBA {
	if img == nil {
		return nil
	}
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

// diffRows lists the rows whose pixels differ between two frames.
func diffRows(a, b *image.RGBA) []int {
	var rows []int
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			i := a.PixOffset(x, y)
			if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
				rows = append(rows, y)
				break
			}
		}
	}
	return rows
}

// headingBand is a heading's line box in window rows, as the frame draws it.
func headingBand(e *Editor, off int) (top, bottom int) {
	l := e.leafAt(off)
	if l == nil {
		return 0, 0
	}
	y := l.y - e.scroll.Y() + e.elemRect.Y
	return int(y) - 2, int(y+l.h) + 2
}

// TestTheJumpFlashMovesToTheLatestHeading: the wash is one mark — a second
// jump moves it, and the heading it left is clean again.
func TestTheJumpFlashMovesToTheLatestHeading(t *testing.T) {
	h := newHarness(t, compactRailDoc(4))
	h.frame()
	base := copyFrame(h.tt.Image())
	leaves := h.e.railLeaves
	if len(leaves) < 3 {
		t.Fatalf("need three headings, got %d", len(leaves))
	}
	now := time.Now()
	h.e.railFlash = railFlash{offset: leaves[1].start, at: now}
	h.frame()
	first := diffRows(base, h.tt.Image())
	if len(first) == 0 {
		t.Fatal("the first jump left no wash")
	}
	top, bottom := headingBand(h.e, leaves[1].start)
	for _, y := range first {
		if y < top || y > bottom {
			t.Fatalf("row %d is outside the first heading's band %d..%d", y, top, bottom)
		}
	}
	h.e.railFlash = railFlash{offset: leaves[2].start, at: now}
	h.frame()
	second := diffRows(base, h.tt.Image())
	if len(second) == 0 {
		t.Fatal("the second jump left no wash")
	}
	top2, bottom2 := headingBand(h.e, leaves[2].start)
	for _, y := range second {
		if y < top2 || y > bottom2 {
			t.Fatalf("row %d is outside the second heading's band %d..%d", y, top2, bottom2)
		}
	}
	for _, y := range second {
		if y >= top && y <= bottom {
			t.Fatalf("row %d still carries the first heading's wash: two washes", y)
		}
	}
}

// TestTheJumpFlashFadesOnThePage: the same wash is weaker after the hold and
// gone by the end of the fade.
func TestTheJumpFlashFadesOnThePage(t *testing.T) {
	h := newHarness(t, compactRailDoc(3))
	h.frame()
	base := copyFrame(h.tt.Image())
	leaf := h.e.railLeaves[1]
	h.e.railFlash = railFlash{offset: leaf.start, at: time.Now()}
	h.frame()
	full := copyFrame(h.tt.Image())
	h.tt.Advance(railFlashHold + railFlashFade/2)
	h.frame()
	half := copyFrame(h.tt.Image())
	h.tt.Advance(railFlashFade)
	h.frame()
	gone := copyFrame(h.tt.Image())
	if d := diffRows(full, half); len(d) == 0 {
		t.Fatal("the wash did not change between arrival and half-fade")
	}
	if d := diffRows(base, gone); len(d) != 0 {
		t.Fatalf("the wash is still on the page %d rows after its fade", len(d))
	}
	if d := diffRows(base, half); len(d) == 0 {
		t.Fatal("the half-faded wash vanished early")
	}
}

// TestAJumpSurvivesTheClicksOwnCaretPlacement: the page beneath a rail click
// may report the press in the same frame the jump starts; its caret offset is
// older than the jump and must not cancel it. The heading still lands centred.
func TestAJumpSurvivesTheClicksOwnCaretPlacement(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	leaf := h.e.railLeaves[4]
	h.e.NavigateToOffset(leaf.start, layout.PageJumpCenter)
	if !h.e.pageJump {
		t.Fatal("the jump did not start")
	}
	// The same pointer event's fall-through placement, in the same frame.
	h.e.setCaret(leaf.start+40, false)
	if !h.e.pageJump {
		t.Fatal("a caret placement from the jump's own event cancelled it")
	}
	for i := 0; i < 40; i++ {
		h.tt.Advance(20 * time.Millisecond)
		h.frame()
	}
	got := leaf.y - h.e.scroll.Y() - h.e.viewH/2
	if got < -24 || got > 24 {
		t.Fatalf("the jump settled with the heading %.1f DIP from the centre, want it centred", got)
	}
}

// The heading rail is page chrome. DrawPageChrome draws it after View has
// closed the page's clip box, so it must reopen that box for the rail:
// otherwise the rail falls back to the window layer and paints over the
// page's floating header, outside the card. These tests go through the real
// View + DrawPageChrome path (not the rail component's own scene) to keep
// that wiring.

var (
	railScopeCanvas = color.RGBA{210, 214, 220, 255}
	railScopePaper  = color.RGBA{247, 244, 238, 255}
	railScopeHeader = color.RGBA{40, 190, 80, 255}
)

const railScopeFiller = "A paragraph of body text that gives the page enough height to scroll.\n\n"

var railScopeSource = "# One\n\n" + railScopeFiller +
	railScopeFiller + railScopeFiller + railScopeFiller +
	"## Two\n\n" + railScopeFiller + railScopeFiller + railScopeFiller + railScopeFiller +
	"## Three\n\n" + railScopeFiller + railScopeFiller + railScopeFiller + railScopeFiller

// railScopeScene renders the production editor in a window frame with the
// given page-chrome band. The band is left zero to draw no header.
func railScopeScene(t *testing.T, headerH float32) (*Editor, *ui.Tester, func(x, y float32) color.RGBA) {
	t.Helper()
	value := New(railScopeSource, Options{FontSize: 16, MaxWidth: 600, PadX: 20, MainRadius: 11})
	tt := ui.NewTester(func() {
		zlayers.Begin()
		defer zlayers.End()
		// TODO(mygo 1.0): .Background(s.RGB(railScopeCanvas.R, railScopeCanvas.G, railScopeCanvas.B)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(railScopeCanvas.R, railScopeCanvas.G, railScopeCanvas.B))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40)).Children(func() {
				renderEditorFrame(value)
			})
		})
		viewport := value.ViewportBounds()
		page := ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}
		// The page card, as the shell paints it under the pane's content.
		// TODO(mygo 1.0): .Left(page.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(page.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(page.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(page.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(s.RGB(railScopePaper.R, railScopePaper.G, railScopePaper.B)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Position(s.Absolute), s.Left(page.X), s.Top(page.Y), s.Width(page.W), s.Height(page.H), s.Radius(11), s.Overflow(s.Clip), s.Background(s.RGB(railScopePaper.R, railScopePaper.G, railScopePaper.B)))
		if headerH > 0 {
			// The floating header, built in MainHeader after the rail, in
			// the same page box Render reopened for the rail.
			zlayers.OpenMain(page, value.opts.MainRadius)
			defer zlayers.CloseMain()
			zlayers.Build(zlayers.MainHeader, func() {
				snap := value.rail.Snapshot()
				if len(snap.Ys) == 0 {
					return
				}
				y := snap.Rect.Y + snap.Ys[0]
				// TODO(mygo 1.0): .Left(page.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(y - headerH/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(page.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(s.RGB(railScopeHeader.R, railScopeHeader.G, railScopeHeader.B)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(page.X), s.Top(y-headerH/2), s.Width(page.W), s.Height(headerH), s.Background(s.RGB(railScopeHeader.R, railScopeHeader.G, railScopeHeader.B)))
			})
		}
	}, 700, 500)
	tt.SetScale(2)
	// Two warm-up frames settle the viewport, the heading projection and the
	// ticks' initial springs.
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	at := func(x, y float32) color.RGBA {
		return tt.Image().RGBAAt(int(x*2), int(y*2))
	}
	return value, tt, at
}

// TestEditorRenderKeepsTheRailUnderThePageHeader is the wiring test for the
// page rung: a header band crossing the first tooth is built after Render, and
// it must paint over the tooth. When Render left the rail in the window layer
// the tooth's ink darkened the header instead.
func TestEditorRenderKeepsTheRailUnderThePageHeader(t *testing.T) {
	value, _, at := railScopeScene(t, 12)
	snap := value.rail.Snapshot()
	if len(snap.Ys) < 3 {
		t.Fatalf("the rail projected %d headings, want at least 3", len(snap.Ys))
	}
	x := snap.Rect.X + snap.Rect.W - 4
	underHeader := snap.Rect.Y + snap.Ys[0]
	clearHeader := snap.Rect.Y + snap.Ys[2]

	if got := at(x, underHeader); got != railScopeHeader {
		t.Fatalf("the production rail paints over the page header: tooth is %v, want the header %v", got, railScopeHeader)
	}
	if got := at(snap.Rect.X+4, underHeader); got != railScopeHeader {
		t.Fatalf("the header band is %v, want %v", got, railScopeHeader)
	}
	if got := at(x, clearHeader); got == railScopeHeader || got == railScopePaper {
		t.Fatalf("the tooth clear of the header is %v; the rail is not visible on the page", got)
	}
}

// TestEditorRenderClipsTheRailPanelToThePageCard: opening the rail's panel
// makes its shadow paint just outside the panel box. The page card clips it,
// so nothing lands in the window beside the page. Before the rail was built in
// the page box, that shadow escaped the card.
func TestEditorRenderClipsTheRailPanelToThePageCard(t *testing.T) {
	value, tt, at := railScopeScene(t, 0)
	snap := value.rail.Snapshot()
	if len(snap.Ys) < 2 {
		t.Fatalf("the rail projected %d headings, want at least 2", len(snap.Ys))
	}
	// Rest on the middle tooth until the list opens, as the reader does.
	tt.MoveTo(ui.Point{X: snap.Rect.X + snap.Rect.W - 4, Y: snap.Rect.Y + snap.Ys[1]})
	tt.Advance(navigationrail.PanelDwell + 40*time.Millisecond)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	opened := value.rail.Snapshot()
	if !opened.PanelOn || opened.PanelBox.W <= 0 {
		t.Fatalf("the panel did not open: on=%v box=%+v", opened.PanelOn, opened.PanelBox)
	}
	viewport := value.ViewportBounds()
	page := ui.Rect{X: viewport.X, Y: viewport.Y, W: viewport.W, H: viewport.H}
	// Just outside the card's right edge, at the panel's own height: only the
	// shadow could reach this point.
	x := page.X + page.W + 3
	y := opened.PanelBox.Y + opened.PanelBox.H/2
	if got := at(x, y); got != railScopeCanvas {
		t.Fatalf("the rail panel's shadow escapes the page card at (%.0f,%.0f): %v, want the window %v",
			x, y, got, railScopeCanvas)
	}
	// The panel itself is inside the card, so it still paints.
	if got := at(opened.PanelBox.X+8, opened.PanelBox.Y+8); got == railScopeCanvas {
		t.Fatalf("the panel did not paint inside the page: %v", got)
	}
}

// scrollTo sets the document's scroll position and lets the editor settle on
// it without moving the caret. Heading positions are document coordinates, so
// a test can name the section a viewport is looking at.
func (h *harness) scrollTo(y float32) {
	h.e.scroll.ScrollTo(h.e.scroll.X(), y)
	h.e.wantReveal = false
	h.frame()
	h.frame()
	if h.e.scroll.Y() != y {
		h.t.Fatalf("scroll settled at %v, want %v", h.e.scroll.Y(), y)
	}
}

// caretWithoutReveal places the caret without scrolling it into view, which
// is what a click inside the viewport does.
func (h *harness) caretWithoutReveal(off int) {
	h.e.dropPhantom()
	h.e.setSessionSelection(off, off)
	h.e.wantReveal = false
	h.frame()
}

func railActive(h *harness) int {
	return h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400}).Active
}

// centreHeading is the independent expectation for the scroll fallback: the
// last heading whose top is at or above the viewport's centre.
func centreHeading(h *harness) int {
	centre := h.e.scroll.Y() + h.e.viewH/2
	active := 0
	for i, leaf := range h.e.railLeaves {
		if leaf.y <= centre {
			active = i
		}
	}
	return active
}

// TestRailActiveFollowsTheVisibleCaret pins the reported case: the caret sits
// inside the H2's section while the H1 above it is still in the same view. The
// viewport's centre says H1; the caret says H2, and the caret wins.
func TestRailActiveFollowsTheVisibleCaret(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	first, second := h.e.railLeaves[0], h.e.railLeaves[1]
	h.scrollTo(first.y + 100)
	if second.y >= h.e.scroll.Y()+h.e.viewH {
		t.Fatalf("the test needs both headings in view: h2.y=%v viewport=%v..%v", second.y, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
	}
	centre := h.e.scroll.Y() + h.e.viewH/2
	if centre >= second.y {
		t.Fatalf("the viewport centre %v must still be inside the H1's section (before %v)", centre, second.y)
	}
	h.caretWithoutReveal(second.start + 1)
	if got := railActive(h); got != 1 {
		t.Fatalf("caret inside the H2's section: active = %d, want the H2 (1)", got)
	}
}

// TestRailActiveFallsBackWhenTheCaretLeavesTheViewport: scrolling without
// touching the caret must walk the rail by section, and must not snap back to
// the section the (now offscreen) caret still sits in.
func TestRailActiveFallsBackWhenTheCaretLeavesTheViewport(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[1].start + 1)
	h.scrollTo(2000)
	if caret := h.e.Caret(); caret < 0 || h.e.railLeaves[1].y >= h.e.scroll.Y() {
		t.Fatalf("the caret must be above the viewport for this case: caret=%d leafY=%v scroll=%v", caret, h.e.railLeaves[1].y, h.e.scroll.Y())
	}
	// The viewport centre is inside heading 3's section (y 1872..2484).
	if got := railActive(h); got != 3 {
		t.Fatalf("caret offscreen: active = %d, want the viewport-centre heading (3)", got)
	}
	h.scrollTo(2200)
	if want, got := centreHeading(h), railActive(h); got != want {
		t.Fatalf("scrolling alone jumped the rail to %d, want the centre heading (%d)", got, want)
	}
}

// TestRailActiveReturnsToTheCaretWhenItComesBack: scrolling back until the
// caret is on screen hands the rail back to the caret's section.
func TestRailActiveReturnsToTheCaretWhenItComesBack(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[1].start + 1)
	h.scrollTo(2000)
	if got := railActive(h); got != 3 {
		t.Fatalf("caret offscreen: active = %d, want 3", got)
	}
	// 600..1300 holds the caret's line (~640) and its section's start.
	h.scrollTo(600)
	if y := h.e.railLeaves[1].y; y < h.e.scroll.Y() || y >= h.e.scroll.Y()+h.e.viewH {
		t.Fatalf("the caret's line %v must be back in view %v..%v", y, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
	}
	if got := railActive(h); got != 1 {
		t.Fatalf("caret back on screen: active = %d, want the caret's heading (1)", got)
	}
}

// TestRailActiveUsesTheViewportWithoutACaret: no keyboard focus means no
// caret to trust, even though the session still holds a selection; the
// viewport's centre decides.
func TestRailActiveUsesTheViewportWithoutACaret(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[1].start + 1)
	h.scrollTo(2000)
	h.e.focused = false
	if got := railActive(h); got != 3 {
		t.Fatalf("unfocused editor: active = %d, want the viewport-centre heading (3)", got)
	}
}

// TestRailActiveFollowsTheCaretAtTheTopOfTheDocument is the case the top-edge
// shortcut used to swallow: the page is read from its first line, the caret is
// a heading or two down, and the rail answered "first heading" for the whole of
// that region because the scroll position was near zero.
func TestRailActiveFollowsTheCaretAtTheTopOfTheDocument(t *testing.T) {
	h := newHarness(t, compactRailDoc(24))
	h.frame()
	h.scrollTo(0)
	if len(h.e.railLeaves) < 2 {
		t.Fatalf("the document has %d headings, want at least 2", len(h.e.railLeaves))
	}
	second := h.e.railLeaves[1]
	if second.y >= h.e.scroll.Y()+h.e.viewH {
		t.Fatalf("the second heading is already off screen: %v..%v", h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
	}
	h.caretWithoutReveal(second.start + 1)
	if got := railActive(h); got != 1 {
		t.Fatalf("caret in the second heading at the top of the document: active = %d, want 1", got)
	}
	// Scrolling the caret away leaves the scroll position in charge again.
	h.scrollTo(h.e.docH - h.e.viewH)
	if got := railActive(h); got != len(h.e.railLeaves)-1 {
		t.Fatalf("after scrolling away from the caret: active = %d, want the last heading", got)
	}
}

// TestRailActiveHoldsTheJumpDestination pins the reported bounce: clicking a
// row far down the list used to make the wash travel back to the heading at the
// top (the scroll position still belonged to it) before coming down again.
func TestRailActiveHoldsTheJumpDestination(t *testing.T) {
	h := newHarness(t, compactRailDoc(24))
	h.frame()
	target := 18
	if target >= len(h.e.railLeaves) {
		t.Fatalf("the document has %d headings, want at least %d", len(h.e.railLeaves), target+1)
	}
	h.e.railJump(target)
	// The first frame after the request: the page has not moved yet, and the
	// caret is not where it was asked to be.
	if got := railActive(h); got != target {
		t.Fatalf("the frame after the jump reports %d, want the destination %d", got, target)
	}
	h.frame()
	if got := railActive(h); got != target {
		t.Fatalf("a frame later the rail reports %d, want %d", got, target)
	}
	// Once the page has landed, the pin gives way to the normal rule.
	for i := 0; i < 40 && (h.e.pageJump || h.e.scroll.Scrolling()); i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
	}
	if h.e.railPinned {
		t.Fatal("the pin outlived the jump")
	}
	if got := railActive(h); got != target {
		t.Fatalf("after landing the rail reports %d, want %d", got, target)
	}
}

// TestRailActiveKeepsTheDocumentEdges: the two edge cases stay ahead of the
// caret rule — the very top is the first heading, the very bottom the last.
func TestRailActiveKeepsTheDocumentEdges(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[3].start + 1)
	h.scrollTo(0)
	if got := railActive(h); got != 0 {
		t.Fatalf("document top: active = %d, want the first heading (0)", got)
	}
	h.caretWithoutReveal(h.e.railLeaves[0].start + 1)
	h.scrollTo(h.e.docH - h.e.viewH)
	if got := railActive(h); got != len(h.e.railLeaves)-1 {
		t.Fatalf("document bottom: active = %d, want the last heading (%d)", got, len(h.e.railLeaves)-1)
	}
}

// compactRailDoc is a document whose sections are a few lines each, so several
// headings share one viewport — the case the rail used to get wrong.
func compactRailDoc(sections int) string {
	var b strings.Builder
	for i := 0; i < sections; i++ {
		fmt.Fprintf(&b, "## Heading %d\n\nFirst line of section %d.\n\nSecond line of section %d.\n\n", i, i, i)
	}
	return b.String()
}

// TestRailActiveFollowsTheCaretAcrossThreeVisibleHeadings: with a heading
// above the viewport's centre, one on it, and one below, the caret decides in
// all three cases — including when its heading is the last of the visible ones
// and the centre still names another.
func TestRailActiveFollowsTheCaretAcrossThreeVisibleHeadings(t *testing.T) {
	h := newHarness(t, compactRailDoc(10))
	h.frame()
	leaves := h.e.railLeaves
	maxOff := h.e.docH - h.e.viewH
	centre := -1
	for i := 2; i < len(leaves)-2; i++ {
		scroll := leaves[i].y - h.e.viewH/2
		if scroll <= railEdge+80 || scroll >= maxOff-railEdge-80 {
			continue
		}
		if leaves[i-1].y < scroll || leaves[i+1].y >= scroll+h.e.viewH {
			continue
		}
		centre = i
		break
	}
	if centre < 0 {
		t.Fatal("no viewport holds three headings away from the document's edges")
	}
	h.scrollTo(leaves[centre].y - h.e.viewH/2)
	t.Logf("viewport %.1f..%.1f: headings %d at %.1f, %d at %.1f, %d at %.1f",
		h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH,
		centre-1, leaves[centre-1].y, centre, leaves[centre].y, centre+1, leaves[centre+1].y)
	// Without a caret the centre names the middle heading: that is the
	// fallback the three caret cases must beat.
	h.e.focused = false
	if got := railActive(h); got != centre {
		t.Fatalf("the viewport-centre heading is %d, want %d", got, centre)
	}
	h.e.focused = true
	for _, i := range []int{centre - 1, centre, centre + 1} {
		y := leaves[i].y
		if y < h.e.scroll.Y() || y >= h.e.scroll.Y()+h.e.viewH {
			t.Fatalf("heading %d at %.1f is not inside the viewport %.1f..%.1f",
				i, y, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
		}
		h.caretWithoutReveal(leaves[i].start + 1)
		if got := railActive(h); got != i {
			t.Fatalf("caret in heading %d (viewport %.1f..%.1f, centre heading %d): active = %d, want %d",
				i, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH, centre, got, i)
		}
	}
}

func railDoc(heads int) string {
	var b strings.Builder
	for i := 0; i < heads; i++ {
		level := i%6 + 1
		fmt.Fprintf(&b, "%s Heading %d\n\n", strings.Repeat("#", level), i)
		for k := 0; k < 12; k++ {
			fmt.Fprintf(&b, "Paragraph %d.%d: the quick brown fox jumps over the lazy dog.\n\n", i, k)
		}
	}
	return b.String()
}

func TestHeadingRailSnapshotOwnsOnlyDetachedNavigationData(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	frame := h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400})
	if !frame.Visible || len(frame.Items) != 6 {
		t.Fatalf("rail snapshot visible=%v items=%d, want visible with six headings", frame.Visible, len(frame.Items))
	}
	for i, item := range frame.Items {
		if item.Offset != h.e.railLeaves[i].start || item.Level != h.e.railLeaves[i].level {
			t.Fatalf("item %d = %+v, want source heading offset/level", i, item)
		}
	}
	if frame.Active != 0 {
		t.Fatalf("active heading at document top = %d, want 0", frame.Active)
	}
	frame.Items[0].Offset = -1
	if h.e.railItems[0].Offset < 0 {
		t.Fatal("navigation snapshot aliases the editor's cached heading list")
	}
	if narrow := h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 52, Height: 400}); narrow.Visible {
		t.Fatal("rail snapshot visible in a viewport too narrow for the component")
	}

	h.e.ScrollToOffset(frame.Items[4].Offset)
	for i := 0; i < 3; i++ {
		h.frame()
	}
	if got := h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400}).Active; got != 4 {
		t.Fatalf("active heading after scrolling = %d, want 4", got)
	}
}

func TestHeadingRailPreviewProjectsOnlyRequestedSection(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	preview := h.e.HeadingRailPreview(4)
	if preview.Title != "Heading 4" || preview.Level != 5 || !strings.Contains(preview.Excerpt, "Paragraph 4.0") {
		t.Fatalf("heading preview = %+v", preview)
	}
	if invalid := h.e.HeadingRailPreview(-1); invalid != (navigationrail.Preview{}) {
		t.Fatalf("invalid preview = %+v, want empty value", invalid)
	}
}

func TestJumpToHeadingNavigatesToCurrentSnapshotOffset(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	frame := h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400})
	target := frame.Items[4].Offset
	if !h.e.JumpToHeading(frame.Revision, target) {
		t.Fatal("jump rejected a heading offset from the current snapshot")
	}
	if h.e.JumpToHeading(frame.Revision+1, target) {
		t.Fatal("jump accepted a stale navigation snapshot revision")
	}
	for i := 0; i < 3; i++ {
		h.frame()
	}
	if h.e.Caret() != target {
		t.Fatalf("caret after jump = %d, want heading at %d", h.e.Caret(), target)
	}
	if h.e.scroll.Y() <= 0 {
		t.Fatal("jump did not scroll the heading into view")
	}
	if h.e.JumpToHeading(frame.Revision, target+1) {
		t.Fatal("jump accepted an offset that is not a heading")
	}
}

func TestHeadingRailSnapshotHiddenWithoutScrollableContent(t *testing.T) {
	h := newHarness(t, "# One\n\ntext\n\n## Two\n\ntext")
	h.frame()
	frame := h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400})
	if frame.Visible {
		t.Fatal("rail snapshot visible when the document does not scroll")
	}
}

// TestHeadingRailPanelListsTheRailsOwnHeadings: the panel's list is the rail's
// own projection, in the same order, so a highlighted row and an active tooth
// can only ever name the same heading.
func TestHeadingRailPanelListsTheRailsOwnHeadings(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	frame := h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400})
	titles := h.e.railPanelTitles()
	if len(titles) != len(frame.Items) {
		t.Fatalf("panel titles = %d, rail items = %d", len(titles), len(frame.Items))
	}
	for i, title := range titles {
		if want := fmt.Sprintf("Heading %d", i); title != want {
			t.Fatalf("title %d = %q, want %q", i, title, want)
		}
	}
	if !strings.Contains(titles[frame.Active], fmt.Sprintf("Heading %d", frame.Active)) {
		t.Fatalf("the active row %q does not name the active heading %d", titles[frame.Active], frame.Active)
	}
	if again := h.e.railPanelTitles(); &again[0] != &titles[0] {
		t.Fatal("the panel's list is rebuilt on every frame instead of once per revision")
	}
}
