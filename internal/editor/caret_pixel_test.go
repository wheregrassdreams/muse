package editor

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// caretPixelFixture is a real editor surface mounted once at 1200x800. No
// revision bumps the view, so frames exercise the retained path the shell
// uses: focus, scroll, click and typing must update the painted surface
// without rebuilding the view.
type caretPixelFixture struct {
	t  *testing.T
	e  *Editor
	tt *ui.Tester
}

func newCaretPixelFixture(t *testing.T, src string, configure func(*Editor)) *caretPixelFixture {
	t.Helper()
	e := New(src, Options{FontSize: 15, MaxWidth: 820, PadX: 48})
	if configure != nil {
		configure(e)
	}
	f := &caretPixelFixture{t: t, e: e}
	f.tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			e.View().Style(style.Grow(1))
		})
	}, 1200, 800)
	f.tt.Frame()
	f.tt.Frame()
	return f
}

func (f *caretPixelFixture) frame() {
	f.t.Helper()
	f.tt.Frame()
}

// caretFixtureSource is a long note with prose, a table and an image, so the
// retained editor has to scroll and lays out heterogeneous blocks around the
// caret.
func caretFixtureSource() string {
	var b strings.Builder
	b.WriteString("# Caret fixture\n\n")
	for i := 0; i < 54; i++ {
		fmt.Fprintf(&b, "## Section %02d\n\n", i)
		fmt.Fprintf(&b, "Paragraph %02d carries enough ordinary prose to wrap across the reading column and give the page real vertical rhythm for scrolling.\n\n", i)
		switch i {
		case 9:
			b.WriteString("| Column A | Column B | Column C |\n| --- | --- | --- |\n| alpha | beta | gamma |\n| delta | epsilon | zeta |\n\n")
		case 21:
			b.WriteString("![image](missing-fixture-image.png)\n\n")
		case 35:
			b.WriteString("```go\nfunc fixture() string { return \"a deliberately long source line for the horizontal block\" }\n```\n\n")
		}
	}
	return b.String()
}

func (f *caretPixelFixture) viewport() ui.Rect {
	if view := f.e.scrollHandle.Bounds(); view.W > 0 && view.H > 0 {
		return view
	}
	return f.e.elemRect
}

// visibleTextOffset returns a source offset on a prose leaf roughly at the
// given window Y, for clicks and scroll-positioned carets.
func (f *caretPixelFixture) visibleTextOffset(windowY float32) int {
	f.t.Helper()
	wantY := f.e.scroll.Y() + windowY
	var best *leaf
	bestDist := float32(1 << 30)
	for _, l := range f.e.visibleLeaves {
		if l.kind == kCode || l.kind == kTable || l.kind == kRule || l.kind == kBlank || l.kind == kPhantom || l.kind == kRaw {
			continue
		}
		d := l.y + l.h/2 - wantY
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			best, bestDist = l, d
		}
	}
	if best == nil || best.end <= best.start {
		f.t.Fatalf("no prose leaf near window y %v", windowY)
	}
	off := best.start + min(4, best.end-best.start-1)
	if off >= len(f.e.Source()) {
		off = len(f.e.Source()) - 1
	}
	return off
}

// expectedCaretRect returns the tight window box the caret paints for the
// current caret offset and mode, including the bar caret's 1.75 DIP stroke
// and the vim normal block caret.
func (f *caretPixelFixture) expectedCaretRect(off int) (ui.Rect, bool) {
	r, ok := f.e.caretRect(off)
	if !ok {
		return ui.Rect{}, false
	}
	if f.e.blockCaret() && f.e.compositionText() == "" {
		r = f.e.blockCaretRect(r)
	} else {
		// paintCaret draws the bar from r.X-.75 to r.X+1.
		r = ui.Rect{X: r.X - .75, Y: r.Y, W: 1.75, H: r.H}
	}
	r.X += f.e.elemRect.X
	r.Y += f.e.elemRect.Y
	return r, true
}

func expandRect(r ui.Rect, d float32) ui.Rect {
	return ui.Rect{X: r.X - d, Y: r.Y - d, W: r.W + 2*d, H: r.H + 2*d}
}

func intersectRect(a, b ui.Rect) ui.Rect {
	x1, y1 := max(a.X, b.X), max(a.Y, b.Y)
	x2, y2 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if x2 <= x1 || y2 <= y1 {
		return ui.Rect{}
	}
	return ui.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

func caretColoredPixel(p color.RGBA, caret style.Color) bool {
	// The caret paints its own accent at full opacity while solid; the core
	// pixels match exactly and antialiased edge pixels stay close. Allow a
	// small tolerance so the check measures ink, not a single rasterization.
	d := func(a, b uint8) int {
		v := int(a) - int(b)
		if v < 0 {
			return -v
		}
		return v
	}
	return d(p.R, caret.R) <= 6 && d(p.G, caret.G) <= 6 && d(p.B, caret.B) <= 6 && p.A > 0
}

func countCaretPixels(img *image.RGBA, region ui.Rect, caret style.Color) int {
	if region.W <= 0 || region.H <= 0 {
		return 0
	}
	b := img.Bounds()
	x0, y0 := max(int(math.Floor(float64(region.X))), b.Min.X), max(int(math.Floor(float64(region.Y))), b.Min.Y)
	x1, y1 := min(int(math.Ceil(float64(region.X+region.W))), b.Max.X), min(int(math.Ceil(float64(region.Y+region.H))), b.Max.Y)
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if caretColoredPixel(img.RGBAAt(x, y), caret) {
				count++
			}
		}
	}
	return count
}

// assertCaretPixels checks the frame at 1:1: caret-colored pixels appear
// inside the expected window rect (when want is true), and nowhere else in
// the editor viewport. It returns the count inside the expected rect.
func (f *caretPixelFixture) assertCaretPixels(off int, want bool, label string) int {
	f.t.Helper()
	expected, ok := f.expectedCaretRect(off)
	if !ok {
		f.t.Fatalf("%s: no caret geometry at offset %d", label, off)
	}
	view := f.viewport()
	scan := expandRect(expected, 2)
	if view.W > 0 && view.H > 0 {
		scan = intersectRect(scan, expandRect(view, 2))
	}
	img := f.tt.Image()
	inside := countCaretPixels(img, scan, f.e.lk.caret)
	f.t.Logf("%s: caret pixels inside expected window rect %+v = %d", label, expected, inside)
	if want && inside == 0 {
		f.t.Fatalf("%s: no caret-colored pixels inside expected window rect %+v (caret offset %d, viewport %+v)", label, expected, off, view)
	}
	if !want && inside != 0 {
		f.t.Fatalf("%s: found %d caret-colored pixels inside %+v, want none (caret offset %d, viewport %+v)", label, inside, expected, off, view)
	}
	if view.W > 0 && view.H > 0 {
		all := countCaretPixels(img, view, f.e.lk.caret)
		if outside := all - countCaretPixels(img, scan, f.e.lk.caret); outside != 0 {
			f.t.Fatalf("%s: found %d caret-colored pixels outside expected rect %+v in viewport %+v (inside=%d all=%d, caret offset %d)", label, outside, expected, view, inside, all, off)
		}
	}
	return inside
}

func (f *caretPixelFixture) clickAtOffset(off int) {
	f.t.Helper()
	x, y, ok := f.e.WindowPoint(off)
	if !ok {
		f.t.Fatalf("no window point for offset %d", off)
	}
	f.tt.ClickAt(ui.Point{X: x + 1, Y: y})
	f.frame()
}

func (f *caretPixelFixture) focus() {
	f.t.Helper()
	f.e.Focus()
	if !f.e.Focused() {
		f.t.Fatal("Focused() stayed false after Focus()")
	}
	f.frame()
}

// placeCaret positions the caret directly (as a host command may) and marks
// the surface for the next retained frame.
func (f *caretPixelFixture) placeCaret(off int) {
	f.t.Helper()
	f.e.setCaret(off, false)
	f.e.invalidate()
	f.frame()
}

// TestPixelCaretDefaultFocusClickBlurScrollTyping covers the default
// keymap: focus without rebuilding the view, click placement, blur clearing
// the caret, wheel and precise scrolling, hit-testing after scroll, and
// typing.
func TestPixelCaretDefaultFocusClickBlurScrollTyping(t *testing.T) {
	f := newCaretPixelFixture(t, caretFixtureSource(), nil)
	const off = 3 // inside the first heading, visible at rest

	// No focus yet: no caret pixels.
	f.assertCaretPixels(off, false, "unfocused")

	// Focus without rebuilding the view: Focused() is live and the caret
	// appears on the very next painted frame.
	f.focus()
	if !f.e.Focused() {
		t.Fatal("Focused() did not report the live focus")
	}
	f.placeCaret(off)
	if got := f.e.Caret(); got != off {
		t.Fatalf("caret = %d, want %d", got, off)
	}
	if n := f.assertCaretPixels(off, true, "focused default"); n == 0 {
		t.Fatal("no caret pixels after focus")
	}

	// Blur without rebuilding the view: the caret disappears.
	f.tt.SetFocused(false)
	f.frame()
	if f.e.Focused() || f.e.focused {
		f.t.Fatal("editor kept focus after window blur")
	}
	f.assertCaretPixels(off, false, "blurred")

	// Regain focus and click visible text; the caret moves to the clicked
	// offset and paints there, with no caret left at the old spot.
	f.tt.SetFocused(true)
	f.frame()
	f.focus()
	clickOff := f.visibleTextOffset(300)
	f.clickAtOffset(clickOff + 4)
	got := f.e.Caret()
	if got == 0 {
		t.Fatal("click did not place the caret")
	}
	f.assertCaretPixels(got, true, "after click")

	// A wheel notch scrolls the document and the caret stays painted at its
	// new window position.
	view := f.viewport()
	beforeY := f.e.scroll.Y()
	f.tt.Wheel(ui.Point{X: view.X + view.W/2, Y: view.Y + view.H/2}, 0, 70, false, 0)
	f.tt.Frame()
	f.tt.Frame()
	if f.e.scroll.Y() <= beforeY {
		t.Fatalf("wheel did not scroll: %v -> %v", beforeY, f.e.scroll.Y())
	}
	scrollOff := f.e.Caret()
	if _, ok := f.expectedCaretRect(scrollOff); !ok {
		t.Fatal("caret lost geometry after wheel")
	}
	f.assertCaretPixels(scrollOff, true, "after wheel")

	// A precise scroll likewise moves the painting with the live offset.
	beforeY = f.e.scroll.Y()
	f.tt.Scroll(ui.Point{X: view.X + view.W/2, Y: view.Y + view.H/2}, 0, 80)
	f.tt.Frame()
	f.tt.Frame()
	if f.e.scroll.Y() <= beforeY {
		t.Fatalf("precise scroll did not scroll: %v -> %v", beforeY, f.e.scroll.Y())
	}
	f.assertCaretPixels(f.e.Caret(), true, "after precise scroll")

	// Hit-test after scroll: clicking at WindowPoint(off) puts the caret at
	// that source offset.
	frame := f.e.visibleLeaves
	var target int = -1
	for _, l := range frame {
		y := l.y
		if y < f.e.scroll.Y()+120 || y+l.h > f.e.scroll.Y()+f.e.viewH-120 {
			continue
		}
		if l.kind == kCode || l.kind == kTable {
			continue
		}
		target = l.start
		if target < len(f.e.Source()) {
			break
		}
	}
	if target < 0 {
		t.Fatal("no visible leaf for hit-test after scroll")
	}
	x, y, ok := f.e.WindowPoint(target)
	if !ok {
		t.Fatalf("no window point after scroll for %d", target)
	}
	f.tt.ClickAt(ui.Point{X: x, Y: y})
	f.tt.Frame()
	if got := f.e.Caret(); got != target {
		t.Fatalf("hit-test after scroll at WindowPoint(%d)=(%v,%v) gave caret %d, want %d", target, x, y, got, target)
	}
	f.assertCaretPixels(target, true, "after hit-test click")

	// Typing moves the caret and the painted caret follows it.
	insertOff := f.e.Caret()
	f.tt.Type("Q")
	f.tt.Frame()
	if f.e.Caret() != insertOff+1 {
		t.Fatalf("typing caret = %d, want %d", f.e.Caret(), insertOff+1)
	}
	f.assertCaretPixels(f.e.Caret(), true, "after typing")
}

// smoothCaretFixture mounts with smooth cursor enabled in Vim normal mode.
func smoothCaretFixture(t *testing.T) *caretPixelFixture {
	return newCaretPixelFixture(t, caretFixtureSource(), func(e *Editor) {
		opts := e.Options()
		opts.SmoothCursor = true
		e.SetOptions(opts)
		e.SetKeymap("vim")
	})
}

// TestPixelSmoothCaretNormalModeRestScrollClickTyping covers the smooth
// cursor's retained overlay in Vim normal mode: at rest, wheel, precise
// scroll, a jump larger than the viewport, click placement, and insert-mode
// typing.
func TestPixelSmoothCaretNormalModeRestScrollClickTyping(t *testing.T) {
	f := smoothCaretFixture(t)
	if f.e.ModeLabel() != "vim Normal" {
		t.Fatalf("fixture mode = %q, want vim Normal", f.e.ModeLabel())
	}
	if !f.e.caretOverlay.Valid() {
		t.Fatal("smooth cursor overlay was not built")
	}

	// Rest: focus without rebuilding, caret pixels are painted by the
	// overlay itself.
	f.focus()
	restOff := f.visibleTextOffset(250)
	f.placeCaret(restOff)
	f.assertCaretPixels(restOff, true, "smooth rest")

	// Wheel notch scroll: caret stays painted at the live document origin.
	view := f.viewport()
	beforeY := f.e.scroll.Y()
	f.tt.Wheel(ui.Point{X: view.X + view.W/2, Y: view.Y + view.H/2}, 0, 70, false, 0)
	f.tt.Frame()
	f.tt.Frame()
	if f.e.scroll.Y() <= beforeY {
		t.Fatalf("smooth wheel did not scroll: %v -> %v", beforeY, f.e.scroll.Y())
	}
	f.assertCaretPixels(f.e.Caret(), true, "smooth after wheel")

	// Precise scroll.
	beforeY = f.e.scroll.Y()
	f.tt.Scroll(ui.Point{X: view.X + view.W/2, Y: view.Y + view.H/2}, 0, 80)
	f.tt.Frame()
	f.tt.Frame()
	if f.e.scroll.Y() <= beforeY {
		t.Fatalf("smooth precise scroll did not scroll: %v -> %v", beforeY, f.e.scroll.Y())
	}
	f.assertCaretPixels(f.e.Caret(), true, "smooth after precise scroll")

	// A jump larger than the viewport brings an offscreen caret into view;
	// the stable-viewport overlay must not be culled by the jump.
	f.e.scroll.ScrollTo(f.e.scroll.X(), 0)
	f.tt.Frame()
	f.tt.Frame()
	var deepLeaf *leaf
	for _, l := range f.e.visibleLeaves {
		if l.kind == kCode || l.kind == kTable {
			continue
		}
		if l.y > view.H+300 && l.y < f.e.docH-view.H && (deepLeaf == nil || l.y < deepLeaf.y) {
			deepLeaf = l
		}
	}
	if deepLeaf == nil {
		t.Fatal("no deep leaf for the large scroll jump")
	}
	deepOff := deepLeaf.start + 2
	f.placeCaret(deepOff)
	if r, ok := f.expectedCaretRect(deepOff); ok && r.Y+r.H > view.Y && r.Y < view.Y+view.H {
		t.Fatalf("deep caret at %+v should be offscreen before the jump", r)
	}
	jumpTarget := deepLeaf.y - 120
	if jumpTarget <= view.H {
		t.Fatalf("jump target %v is not larger than the viewport %v", jumpTarget, view.H)
	}
	f.tt.Wheel(ui.Point{X: view.X + view.W/2, Y: view.Y + view.H/2}, 0, jumpTarget, false, 0)
	f.tt.Frame()
	f.tt.Frame()
	if f.e.scroll.Y() <= view.H {
		t.Fatalf("large jump did not scroll more than a viewport: %v", f.e.scroll.Y())
	}
	f.assertCaretPixels(deepOff, true, "smooth after large jump")

	// Click text in normal mode (direct placement, no movement animation).
	f.e.scroll.ScrollTo(f.e.scroll.X(), 0)
	f.tt.Frame()
	f.tt.Frame()
	clickOff := f.visibleTextOffset(280)
	f.clickAtOffset(clickOff + 3)
	f.assertCaretPixels(f.e.Caret(), true, "smooth after click")

	// Insert mode typing: the overlay is disabled in insert mode and the
	// document path paints the bar caret as text is committed.
	f.tt.Type("i")
	f.tt.Frame()
	if !strings.Contains(strings.ToLower(f.e.ModeLabel()), "insert") {
		t.Fatalf("mode after i = %q, want insert", f.e.ModeLabel())
	}
	at := f.e.Caret()
	f.tt.Type("Z")
	f.tt.Frame()
	if f.e.Caret() != at+1 {
		t.Fatalf("insert typing caret = %d, want %d", f.e.Caret(), at+1)
	}
	f.assertCaretPixels(f.e.Caret(), true, "smooth insert typing")
}

// TestPixelComposeCaretInsideHorizontalScrolledCodeBlock checks that the IME
// composition caret of a horizontally scrolled code block aligns with the
// block's caretRect on x.
func TestPixelComposeCaretInsideHorizontalScrolledCodeBlock(t *testing.T) {
	const line = "package main\nfunc main() { println(\"a deliberately long source line for horizontal scrolling that keeps going well past the column edge\") }\n"
	src := "intro\n\n```go\n" + line + "```\n\nafter\n"
	f := newCaretPixelFixture(t, src, nil)
	f.focus()
	code := blockOfKindHarness(f.e, kCode)
	if code == nil {
		t.Fatal("no code block in fixture")
	}
	at := strings.Index(src, "deliberately") + len("delib")
	f.e.setCaret(at, false)
	if !f.e.setBlockHorizontal(code, 55) {
		t.Fatal("could not scroll code block horizontally")
	}
	f.frame()
	f.e.imeClient.SetMarkedText(nil, "zhong", ui.TextInputRange{Start: 0, End: 0})
	f.frame()
	if f.e.compositionText() == "" {
		t.Fatal("composition was not marked")
	}
	compose, ok := f.e.composeCaretRect()
	if !ok {
		t.Fatal("composeCaretRect returned no geometry")
	}
	caret, ok := f.e.caretRect(f.e.Caret())
	if !ok {
		t.Fatal("caretRect returned no geometry")
	}
	if d := math.Abs(float64(compose.X - caret.X)); d > 0.5 {
		t.Fatalf("composition caret x = %v, caretRect x = %v (delta %v), block offset %v, unit tx %v", compose.X, caret.X, d, code.horizontal.Offset, blockScrollOffset(code))
	}
	// The composition caret's pixels are painted where composeCaretRect says,
	// after subtracting the block's horizontal scroll, and nowhere else in
	// the editor viewport.
	expected := ui.Rect{
		X: f.e.elemRect.X + compose.X - .75,
		Y: f.e.elemRect.Y + compose.Y,
		W: 1.75, H: compose.H,
	}
	scan := expandRect(expected, 2)
	view := f.viewport()
	img := f.tt.Image()
	inside := countCaretPixels(img, scan, f.e.lk.caret)
	t.Logf("ime composition: caret pixels inside expected window rect %+v = %d (block offset %v)", expected, inside, code.horizontal.Offset)
	if inside == 0 {
		t.Fatalf("no caret-colored pixels inside composition caret rect %+v (block offset %v)", expected, code.horizontal.Offset)
	}
	if outside := countCaretPixels(img, view, f.e.lk.caret) - inside; outside != 0 {
		t.Fatalf("found %d caret-colored pixels outside composition caret rect %+v", outside, expected)
	}
}

func blockOfKindHarness(e *Editor, kind leafKind) *leaf {
	for _, l := range e.leaves {
		if l.kind == kind {
			return l
		}
	}
	return nil
}
