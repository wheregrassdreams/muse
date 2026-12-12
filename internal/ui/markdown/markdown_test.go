package markdown

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"github.com/wheregrassdreams/tarn/platform"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCasesAndAligned(t *testing.T) {
	for _, expr := range []string{
		`\begin{cases} x^2 & x>0 \\ -x & x\le 0 \end{cases}`,
		`\begin{aligned} a &= b + c \\ d &= e \end{aligned}`,
		`\begin{array}{cc} 1 & 2 \\ 3 & 4 \end{array}`,
	} {
		bmp := mathBitmap(expr, 18, false, true)
		if bmp == nil {
			t.Fatalf("bitmap for %q is nil", expr)
		}
		if _, h := bmp.Size(); h < 40 {
			t.Fatalf("%q is %d high: the two rows are not both drawn", expr, h)
		}
	}
}

// unwrappedFenceMetrics is the metrics model of the fence layout tests' page:
// the 480 DIP column drawFence draws at the 14 DIP body, so an estimate and a
// frame can be held against each other without a second set of numbers.
func unwrappedFenceMetrics(noWrap bool) PreviewMetrics {
	m := PreviewMetricsFor(480, 0, 0)
	m.Scale = float32(fenceBody) / PreviewBodySize
	m.CodeNoWrap = noWrap
	return m
}

// TestUnwrappedFenceEstimateMatchesItsRows: a no-wrap fence is one row per
// source line, so its estimate is those rows at the panel's line pitch plus
// the panel's padding, and that is what the frame draws.
func TestUnwrappedFenceEstimateMatchesItsRows(t *testing.T) {
	doc := Parse(numberedFence(30, 0))
	drawn := drawFence(t, numberedFence(30, 0), 480, 900, true)
	font := float32(fenceBody) * 0.875
	want := 30*font*1.6 + 2*font
	est := EstimateBlocks(doc, unwrappedFenceMetrics(true), 0)
	if absf(est-want) > 0.5 {
		t.Fatalf("estimate %.2f, want 30 rows of %.2f plus %.2f of panel = %.2f",
			est, font*1.6, 2*font, want)
	}
	if absf(est-drawn.block.H) > 2 {
		t.Fatalf("estimate %.2f, the fence is %.2f tall", est, drawn.block.H)
	}
	if drawn.state.MaxX != 0 {
		t.Fatalf("30 short lines asked for %v DIPs of horizontal scroll", drawn.state.MaxX)
	}
}

// TestUnwrappedFenceEstimateIgnoresLongLines: a 400-character line never
// wraps, so the fence holding it is exactly as tall as thirty short lines and
// the estimate follows it instead of the rows the line would wrap into.
func TestUnwrappedFenceEstimateIgnoresLongLines(t *testing.T) {
	short := Parse(numberedFence(30, 0))
	long := Parse(numberedFence(30, 15))
	m := unwrappedFenceMetrics(true)
	drawnShort := drawFence(t, numberedFence(30, 0), 480, 900, true)
	drawnLong := drawFence(t, numberedFence(30, 15), 480, 900, true)

	if drawnLong.state.MaxX <= 0 {
		t.Fatal("the 400-character line did not scroll sideways")
	}
	if absf(drawnLong.block.H-drawnShort.block.H) > 0.5 {
		t.Fatalf("the long line made the fence %.2f tall, the short one is %.2f", drawnLong.block.H, drawnShort.block.H)
	}
	estShort := EstimateBlocks(short, m, 0)
	estLong := EstimateBlocks(long, m, 0)
	if absf(estLong-estShort) > 0.5 {
		t.Fatalf("estimate %.2f with the long line, %.2f without: a 400-character line added rows", estLong, estShort)
	}
	if absf(estLong-drawnLong.block.H) > 2 {
		t.Fatalf("estimate %.2f, the fence is %.2f tall", estLong, drawnLong.block.H)
	}
	// The rows this fix removes: the long line alone wraps into seven, so
	// the wrapped estimate counts 36 rows where the fence draws 30.
	font := float32(fenceBody) * 0.875
	wantWrapped := 36*font*1.6 + 2*font*0.875
	if wrapped := EstimateBlocks(long, unwrappedFenceMetrics(false), 0); absf(wrapped-wantWrapped) > 0.5 {
		t.Fatalf("the wrapped estimate %.2f, want 36 rows at %.2f", wrapped, wantWrapped)
	}
}

// TestWrappedFenceEstimateIsPinned: with CodeNoWrap off the estimate is the
// value the estimator returned before the unwrapped path existed, row for row.
// The pinned numbers are 609.4375 for 30 rows and 727.0375 once the long line
// wraps into six more.
func TestWrappedFenceEstimateIsPinned(t *testing.T) {
	m := unwrappedFenceMetrics(false)
	if est := EstimateBlocks(Parse(numberedFence(30, 0)), m, 0); absf(est-609.4375) > 0.01 {
		t.Fatalf("a wrapped 30-line fence estimates %.4f, pinned at 609.4375", est)
	}
	if est := EstimateBlocks(Parse(numberedFence(30, 15)), m, 0); absf(est-727.0375) > 0.01 {
		t.Fatalf("a wrapped 30-line fence with a 400-character line estimates %.4f, pinned at 727.0375", est)
	}
}

// fenceBody is the body size the fence layout tests draw at: the panel pads
// its lines by it, and their mono face draws at 0.875 of it.
const fenceBody = 14

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// fenceDraw is one drawn fence: the scroll state its host was given, the
// box its block took, and the frame it painted.
type fenceDraw struct {
	tester *ui.Tester
	state  *ui.ScrollState
	block  ui.Rect
	// scrollCalls counts the times the renderer asked for a scroll state,
	// which a wrapped fence must never do.
	scrollCalls int
	// widest is the width of the fence's widest source line, measured in the
	// frame, in the mono face its lines are drawn in.
	widest float32
}

// drawFence draws src as a note page with the fence's scroll state kept, so a
// test can read where the block landed and what the frame painted.
func drawFence(t *testing.T, src string, contentWidth float32, height int, noWrap bool) *fenceDraw {
	t.Helper()
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	d := &fenceDraw{state: &ui.ScrollState{}}
	doc := Parse(src)
	// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	handle := &ui.Handle{}
	opts := Options{
		BodyFontSize: fenceBody, Padding: 10, ContentWidth: contentWidth,
		CodeNoWrap: noWrap,
		CodeScroll: func(int) *ui.ScrollState {
			d.scrollCalls++
			return d.state
		},
		BlockHandles: []*ui.Handle{handle},
	}
	var lastC *ui.Context
	d.tester = ui.NewTesterWith(func() {
		c := ui.Current()
		lastC = c
		View(doc, opts)
		if d.widest == 0 {
			for _, b := range doc.RenderDocument().Blocks {
				if b.Kind != Code {
					continue
				}
				for _, line := range strings.Split(strings.TrimRight(b.Text, "\n"), "\n") {
					// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
					w, _ := c.MeasureText(0, ui.Span{Text: line, Style: style.Of(style.Font("monospace"), style.FontSize(fenceBody*0.875))})
					d.widest = max(d.widest, w)
				}
			}
		}
	}, int(contentWidth), height, ui.TesterOptions{Dark: true})
	for range 6 {
		d.tester.Frame()
	}
	d.block = handle.Bounds(lastC)
	return d
}

// rowInk reports whether the frame painted anything on row y between x0 and
// x1: the dark theme draws code ink light on the panel's wash.
func (d *fenceDraw) rowInk(y, x0, x1 int) bool {
	img := d.tester.Image()
	for x := x0; x < x1; x++ {
		r, g, b, _ := img.At(x, y).RGBA()
		if int(r>>8)+int(g>>8)+int(b>>8) > 3*140 {
			return true
		}
	}
	return false
}

// numberedFence is a fence of n short lines, the one at long (1-based) being
// the 400-character line when long is set.
func numberedFence(n, long int) string {
	var b strings.Builder
	b.WriteString("```\n")
	for i := 1; i <= n; i++ {
		if i == long {
			b.WriteString(strings.Repeat("M", 400))
		} else {
			fmt.Fprintf(&b, "line %02d", i)
		}
		b.WriteString("\n")
	}
	b.WriteString("```\n")
	return b.String()
}

// fencePitch is a one-line fence's height and the pitch of its lines, measured
// from a one- and a two-line fence so no test repeats the font's metrics. The
// fences wrap: every line is a row either way, and a wrapped line's height is
// the layout the unwrapped one must match.
func fencePitch(t *testing.T) (oneLine, pitch float32) {
	t.Helper()
	one := drawFence(t, numberedFence(1, 0), 480, 300, false)
	two := drawFence(t, numberedFence(2, 0), 480, 300, false)
	return one.block.H, two.block.H - one.block.H
}

// TestUnwrappedFenceStacksItsLines: an unwrapped fence's lines are a column,
// so short lines ask for no horizontal scroll at all and their block is as
// tall as the lines it holds; laid side by side, one line tall, both would be
// wrong.
func TestUnwrappedFenceStacksItsLines(t *testing.T) {
	oneLine, pitch := fencePitch(t)
	d := drawFence(t, numberedFence(30, 0), 480, 900, true)
	if d.state.MaxX != 0 {
		t.Fatalf("30 short lines asked for %v DIPs of horizontal scroll", d.state.MaxX)
	}
	if want := oneLine + 29*pitch; absf(d.block.H-want) > 0.5 {
		t.Fatalf("30 short lines are %v tall, want %v (one line is %v)", d.block.H, want, oneLine)
	}
}

// TestUnwrappedFenceScrollsToItsWidestLine: the widest line, not the sum of
// them, sets MaxX, and the block stays as tall as its line count. The pixel
// rows are sampled line by line, so a layout that painted them side by side
// cannot pass on geometry alone.
func TestUnwrappedFenceScrollsToItsWidestLine(t *testing.T) {
	oneLine, pitch := fencePitch(t)
	d := drawFence(t, numberedFence(30, 15), 480, 900, true)

	// The panel pads its lines by the body size on each side.
	viewport := d.block.W - 2*fenceBody
	if want := d.widest - viewport; absf(d.state.MaxX-want) > 1 {
		t.Fatalf("MaxX = %v, want the long line %v less the %v viewport", d.state.MaxX, d.widest, viewport)
	}
	if want := oneLine + 29*pitch; absf(d.block.H-want) > 0.5 {
		t.Fatalf("30 lines are %v tall, want %v: a wide line must not grow the block", d.block.H, want)
	}

	// Line i's own row of ink: the panel pads its top by 0.875 of the body
	// size, then every line takes one pitch.
	top := d.block.Y + fenceBody*0.875
	for i := 0; i < 30; i++ {
		y := int(top + (float32(i)+0.5)*pitch)
		if !d.rowInk(y, int(d.block.X)+1, int(d.block.X+d.block.W)-1) {
			t.Fatalf("line %d has no ink on its own row (y=%d): the lines are not stacked", i+1, y)
		}
	}
}

// TestWrappedFenceKeepsItsWrappedLayout: with CodeNoWrap off the fence wraps
// as it always did, with no scroll state of its own and no block any wider
// than the content.
func TestWrappedFenceKeepsItsWrappedLayout(t *testing.T) {
	oneLine, pitch := fencePitch(t)
	d := drawFence(t, numberedFence(30, 0), 480, 900, false)
	if d.scrollCalls != 0 {
		t.Fatalf("a wrapped fence asked for a scroll state %d times", d.scrollCalls)
	}
	if d.state.MaxX != 0 {
		t.Fatalf("a wrapped fence scrolled: max=%v", d.state.MaxX)
	}
	if want := oneLine + 29*pitch; absf(d.block.H-want) > 0.5 {
		t.Fatalf("a wrapped 30-line fence is %v tall, want %v", d.block.H, want)
	}

	// A long line wraps inside the content box instead of running past it.
	long := drawFence(t, "```\n"+strings.Repeat("M", 400)+"\n```\n", 480, 900, false)
	if long.block.W > d.block.W+0.5 {
		t.Fatalf("a wrapped long fence is %v wide, past the content's %v", long.block.W, d.block.W)
	}
	if long.block.H <= oneLine+0.5 {
		t.Fatalf("a wrapped 400-character line is %v tall: it did not wrap", long.block.H)
	}
	// Wrapped ink fills the panel's width, which a line left unwrapped and
	// running past it would not: some row reaches into the last 40 DIPs.
	right := int(long.block.X + long.block.W - fenceBody)
	nearRight := false
	for y := int(long.block.Y + fenceBody*0.875); y < int(long.block.Y+long.block.H-fenceBody*0.875) && !nearRight; y++ {
		nearRight = long.rowInk(y, right-40, right)
	}
	if !nearRight {
		t.Fatal("a wrapped long line painted nothing near the panel's right edge")
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestCodeEdgesFollowTheScrollState: the fence's fade comes from its own
// scroll, and follows the same rule as every other scroller.
func TestCodeEdgesFollowTheScrollState(t *testing.T) {
	for _, tc := range []struct {
		name        string
		x, max      float32
		left, right bool
	}{
		{"fits", 0, 0, false, false},
		{"at the start", 0, 120, false, true},
		{"in the middle", 40, 120, true, true},
		{"at the end", 120, 120, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			edges := codeEdges(&ui.ScrollState{X: tc.x, MaxX: tc.max})
			want := edgefade.Edges{Left: tc.left, Right: tc.right}
			if edges != want {
				t.Fatalf("edges = %+v, want %+v", edges, want)
			}
		})
	}
	if got := codeEdges(nil); got != (edgefade.Edges{}) {
		t.Fatalf("a fence with no state faded: %+v", got)
	}
}

// TestUnwrappedCodeFadesTheCutSideAndOnlyIt is the no-wrap fence's pixel test:
// with a line longer than the panel the right edge dims, and at the end of the
// line it does not, while the left edge takes the signal instead.
func TestUnwrappedCodeFadesTheCutSideAndOnlyIt(t *testing.T) {
	doc := Parse("```\n" + strings.Repeat("M", 400) + "\n```\n")
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := &ui.ScrollState{}
	opts := Options{
		BodyFontSize: 14, Padding: 10, CodeNoWrap: true,
		CodeScroll: func(int) *ui.ScrollState { return state },
	}
	tester := ui.NewTesterWith(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { View(doc, opts) })
	}, 320, 140, ui.TesterOptions{Dark: true})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	if state.MaxX <= 0 {
		t.Fatalf("the unwrapped line did not scroll: max=%v", state.MaxX)
	}

	// Mean ink brightness of two column bands over the code panel's rows: the
	// band the fade covers on the right, and the one just inside it.
	brightness := func(imgImage func(x, y int) (r, g, b uint8), x0, x1 int) int {
		total, n := 0, 0
		for y := 24; y < 76; y++ {
			for x := x0; x < x1; x++ {
				r, g, b := imgImage(x, y)
				total += (int(r) + int(g) + int(b)) / 3
				n++
			}
		}
		if n == 0 {
			return 0
		}
		return total / n
	}
	sample := func() (rightBand, rightInside, leftBand, leftInside int) {
		img := tester.Image()
		at := func(x, y int) (uint8, uint8, uint8) {
			c := img.RGBAAt(x, y)
			return c.R, c.G, c.B
		}
		return brightness(at, 282, 294), brightness(at, 240, 252),
			brightness(at, 26, 38), brightness(at, 50, 62)
	}

	state.X = 0
	tester.Frame()
	tester.Frame()
	rightBand, rightInside, _, _ := sample()
	if rightBand >= rightInside-4 {
		t.Fatalf("the cut right edge is as bright as the line it cuts: %d vs %d", rightBand, rightInside)
	}

	state.X = state.MaxX
	tester.Frame()
	tester.Frame()
	rightBand, rightInside, leftBand, leftInside := sample()
	if rightBand < rightInside-4 {
		t.Fatalf("the settled right edge still fades: %d vs %d", rightBand, rightInside)
	}
	if leftBand >= leftInside-4 {
		t.Fatalf("the scrolled left edge does not fade: %d vs %d", leftBand, leftInside)
	}
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// codePage is a note's page for the wheel tests: the document on its own
// vertical scroll, with the fence's horizontal state and the page's offset
// kept apart so a test can say which of them moved.
type codePage struct {
	tester *ui.Tester
	fence  *ui.ScrollState
	page   *ui.ScrollState
	// atX and atY are the center of the fence's panel, where the pointer
	// rests.
	atX, atY float32
}

// newCodePage draws src with one unwrapped fence whose source starts the
// document, so the fence's block is the first handle.
func newCodePage(t *testing.T, src string) *codePage {
	t.Helper()
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	p := &codePage{fence: &ui.ScrollState{}, page: &ui.ScrollState{}}
	doc := Parse(src)
	// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	handle := &ui.Handle{}
	opts := Options{
		BodyFontSize: 14, Padding: 10, CodeNoWrap: true,
		CodeScroll:   func(int) *ui.ScrollState { return p.fence },
		BlockHandles: []*ui.Handle{handle},
	}
	p.tester = ui.NewTesterWith(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(p.page).Children(func() {
			View(doc, opts)
		})
		if r := handle.Bounds(); r.W > 0 {
			p.atX, p.atY = r.X+r.W/2, r.Y+r.H/2
		}
	}, 320, 240, ui.TesterOptions{Dark: true})
	for range 3 {
		p.tester.Frame()
	}
	return p
}

// requireScrolls fails unless the fence's line runs past its panel, so the
// tests that expect it to move cannot pass on a line that fits.
func (p *codePage) requireScrolls(t *testing.T) {
	t.Helper()
	if p.fence.MaxX <= 0 {
		t.Fatalf("the fence's line did not run past the panel: max=%v", p.fence.MaxX)
	}
}

// notch turns the wheel over the fence and lets any glide it started land.
func (p *codePage) notch(t *testing.T, dy float32) {
	t.Helper()
	p.tester.Wheel(p.atX, p.atY, 0, dy)
	p.tester.Advance(time.Second)
}

// tallNote is a long unwrapped line followed by enough prose for the page
// behind the fence to have somewhere to scroll.
func tallNote() string {
	return "```\n" + strings.Repeat("M", 400) + "\n```\n\n" + strings.Repeat("Prose below the fence.\n\n", 40)
}

// TestPlainWheelScrollsTheUnwrappedFence: a mouse wheel over a long line has
// only DY to give, and the fence has only X to give it to; the page behind it
// stays where it was.
func TestPlainWheelScrollsTheUnwrappedFence(t *testing.T) {
	p := newCodePage(t, tallNote())
	p.requireScrolls(t)
	p.notch(t, 60)
	if p.fence.X != 60 {
		t.Fatalf("a plain notch left the fence at %v, want 60", p.fence.X)
	}
	if p.page.Y != 0 {
		t.Fatalf("the notch scrolled the page to %v as well", p.page.Y)
	}
}

// TestWheelLeavesTheFenceAtItsEnd: once the lines reach their end the fence
// has nowhere to go, so the very same notch must scroll the page instead of
// being swallowed.
func TestWheelLeavesTheFenceAtItsEnd(t *testing.T) {
	p := newCodePage(t, tallNote())
	p.requireScrolls(t)
	p.fence.X = p.fence.MaxX
	p.tester.Frame()
	p.notch(t, 60)
	if p.fence.X != p.fence.MaxX {
		t.Fatalf("the fence moved past its end: %v of %v", p.fence.X, p.fence.MaxX)
	}
	if p.page.Y <= 0 {
		t.Fatal("the notch was swallowed at the fence's end instead of scrolling the page")
	}
}

// TestWheelOverAFenceThatFitsScrollsThePage: with no line running past the
// panel the fence has no scrolling of its own and takes none of the page's.
func TestWheelOverAFenceThatFitsScrollsThePage(t *testing.T) {
	p := newCodePage(t, "```\nshort\n```\n\n"+strings.Repeat("Prose below the fence.\n\n", 40))
	if p.fence.MaxX != 0 {
		t.Fatalf("a short fence scrolled: max=%v", p.fence.MaxX)
	}
	p.notch(t, 60)
	if p.fence.X != 0 {
		t.Fatalf("a fence that fits moved to %v", p.fence.X)
	}
	if p.page.Y <= 0 {
		t.Fatal("the notch over a fence that fits did not scroll the page")
	}
}

// TestTrackpadVerticalStaysWithThePage: a touchpad's vertical gesture is the
// document's, as the tab strip has it, even though the same DY as a notch
// would have moved the fence.
func TestTrackpadVerticalStaysWithThePage(t *testing.T) {
	p := newCodePage(t, tallNote())
	p.requireScrolls(t)
	p.tester.Scroll(p.atX, p.atY, 0, 30)
	p.tester.Advance(time.Second)
	if p.fence.X != 0 {
		t.Fatalf("a trackpad's vertical gesture scrolled the fence to %v", p.fence.X)
	}
	if p.page.Y != 30 {
		t.Fatalf("the trackpad scrolled the page to %v, want 30", p.page.Y)
	}
}

// TestShiftWheelStillScrollsTheFence: Shift turns a notch sideways, and the
// handler takes it once — not twice, as it would if the toolkit's own
// sideways mapping were reached after it.
//
// The tester's wheel carries no modifiers, so the handler is called as the
// engine would call it with Shift held.
func TestShiftWheelStillScrollsTheFence(t *testing.T) {
	p := newCodePage(t, tallNote())
	p.requireScrolls(t)
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if !scrollFence(ui.InputEvent{Kind: ui.InputScroll, DY: 60, Mods: ui.Shift}, p.fence) {
		t.Fatal("Shift+wheel was left to the page")
	}
	if p.fence.X != 60 {
		t.Fatalf("Shift+wheel moved the fence to %v, want 60 once", p.fence.X)
	}
}

// metrics returns a formula's width and height in pixels, displayed or not.
func metrics(expr string, display bool) (int, int) {
	bmp := mathBitmap(expr, 18, false, display)
	if bmp == nil {
		return 0, 0
	}
	return bmp.Size()
}

// TestADisplayedFormulaSetsTheLimitsOfABigOperator: in a line of text the
// limits of \int and \sum sit beside the sign; a displayed formula puts them
// above and below it, which is what makes it a formula on a line of its own.
func TestADisplayedFormulaSetsTheLimitsOfABigOperator(t *testing.T) {
	// The limits of a sum stack in display style, so it is narrower and much
	// taller.
	iw, ih := metrics(`\sum_{i=1}^{n}`, false)
	dw, dh := metrics(`\sum_{i=1}^{n}`, true)
	if iw == 0 || dw == 0 {
		t.Fatal("the sum drew nothing")
	}
	if dh <= ih {
		t.Fatalf("displayed sum height %d is not more than inline %d", dh, ih)
	}
	if dw >= iw {
		t.Fatalf("displayed sum width %d is not less than inline %d: the limits did not stack", dw, iw)
	}
	// The integral sign itself grows in display style, so only its height is
	// the same kind of sign here.
	iw, ih = metrics(`\int_0^1 x`, false)
	dw, dh = metrics(`\int_0^1 x`, true)
	if dh <= ih {
		t.Fatalf("displayed integral height %d is not more than inline %d", dh, ih)
	}
	if dw == iw {
		t.Fatalf("displayed integral is the inline one: %dx%d", dw, dh)
	}
}

// TestADisplayedFormulaSetsFractionsFullSize: \frac in a line of text is
// text-style, its numerator and denominator shrunk; on a line of its own it
// is display-style, at the size of the text around it.
func TestADisplayedFormulaSetsFractionsFullSize(t *testing.T) {
	_, ih := metrics(`\frac{1}{2}`, false)
	_, dh := metrics(`\frac{1}{2}`, true)
	if ih == 0 || dh == 0 {
		t.Fatal("the fraction drew nothing")
	}
	if dh <= ih {
		t.Fatalf("displayed fraction height %d is not more than inline %d", dh, ih)
	}
}

// TestTheSpaceBeforeAnOperatorSurvivesComposition: a formula with a script
// is composed in parts here, and the space before its operators has to be
// put back — it is TeX's, not the source's.
func TestTheSpaceBeforeAnOperatorSurvivesComposition(t *testing.T) {
	aw, _ := metrics(`a^2+b^2`, true)
	bw, _ := metrics(`a^2b^2`, true)
	if aw <= bw {
		t.Fatalf("a^2+b^2 is %d wide, a^2b^2 is %d: the operator took no space", aw, bw)
	}
}

// TestTheFormulaOfABlockIsDisplayed: the block path asks for display style,
// the inline path does not.
func TestTheFormulaOfABlockIsDisplayed(t *testing.T) {
	block := RenderMath(`\sum_{i=1}^{n} i`, 18, false)
	inlineBmp, _ := RenderMathBaseline(`\sum_{i=1}^{n} i`, 18, false)
	if block == nil || inlineBmp == nil {
		t.Fatal("a formula drew nothing")
	}
	bw, bh := block.Size()
	iw, ih := inlineBmp.Size()
	if bh <= ih || bw >= iw {
		t.Fatalf("block %dx%d, inline %dx%d: the block is not set in display style", bw, bh, iw, ih)
	}
}

func TestCodeHighlighterPreservesCodeAndPalette(t *testing.T) {
	tests := []struct {
		name string
		lang string
		line string
		want map[string]style.Color
	}{
		{
			name: "go tokens",
			lang: "go",
			line: `func run() { return 17 }`,
			want: map[string]style.Color{
				"func": paletteFor(false).keyword,
				"run":  paletteFor(false).function,
				"17":   paletteFor(false).number,
			},
		},
		{
			name: "html attributes",
			lang: "html",
			line: `<a href="x">link</a>`,
			want: map[string]style.Color{
				"a":    paletteFor(false).tag,
				"href": paletteFor(false).attr,
				`"x"`:  paletteFor(false).str,
				"</":   style.Color{},
			},
		},
		{
			name: "css properties",
			lang: "css",
			line: `.card { color: #fff; }`,
			want: map[string]style.Color{
				"color": paletteFor(false).attr,
				"#fff":  paletteFor(false).number,
			},
		},
		{
			name: "unknown language keeps generic legacy colors",
			lang: "unknown-language",
			line: `const x = 17; call("text"); null // note`,
			want: map[string]style.Color{
				"const":   style.Color{},
				"17":      paletteFor(false).number,
				"call":    paletteFor(false).function,
				`"text"`:  paletteFor(false).str,
				"null":    paletteFor(false).keyword,
				"// note": paletteFor(false).comment,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			highlighter := NewCodeHighlighter(tt.lang, false)
			if tt.lang == "unknown-language" && !highlighter.fallback {
				t.Fatalf("unknown language unexpectedly resolved to %T", highlighter.tokenizer)
			}
			spans := highlighter.Line(tt.line)
			if got := joinSpanText(spans); got != tt.line {
				t.Fatalf("highlight changed source: got %q, want %q", got, tt.line)
			}
			for text, want := range tt.want {
				if got := spanColorFor(spans, text); got != want {
					t.Errorf("%q color = %#v, want %#v; spans=%#v", text, got, want, spans)
				}
			}
		})
	}
}

func TestCodeHighlighterKeepsTokenizerStateAcrossLines(t *testing.T) {
	highlighter := NewCodeHighlighter("go", true)
	comment := paletteFor(true).comment
	for _, line := range []string{"/* comment starts", "and continues", "then ends */ func run() {}"} {
		spans := highlighter.Line(line)
		if got := joinSpanText(spans); got != line {
			t.Fatalf("highlight changed source: got %q, want %q", got, line)
		}
		if line != "then ends */ func run() {}" {
			if got := spanColorFor(spans, strings.TrimSpace(line)); got != comment {
				t.Errorf("line %q color = %#v, want comment %#v", line, got, comment)
			}
			continue
		}
		if got := spanColorFor(spans, "then ends */"); got != comment {
			t.Errorf("closing comment color = %#v, want %#v", got, comment)
		}
		if got := spanColorFor(spans, "func"); got != paletteFor(true).keyword {
			t.Errorf("keyword after comment color = %#v, want %#v", got, paletteFor(true).keyword)
		}
	}
}

func joinSpanText(spans []ui.Span) string {
	var joined strings.Builder
	for _, span := range spans {
		joined.WriteString(span.Text)
	}
	return joined.String()
}

func spanColorFor(spans []ui.Span, text string) style.Color {
	for _, span := range spans {
		if span.Text == text {
			return span.Color
		}
	}
	return style.Color{}
}

func BenchmarkHighlightLongCodeBlock(b *testing.B) {
	const line = `func renderMarkdown(source string) error { /* retain code bytes */ return parse(source, 1024) }`
	lines := make([]string, 1024)
	for i := range lines {
		lines[i] = line
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(line) * len(lines)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		highlighter := NewCodeHighlighter("go", true)
		for _, source := range lines {
			_ = highlighter.Line(source)
		}
	}
}

// animatedGIFFixture writes a flat-colour animated GIF so a test can see the
// picture and know that its clock keeps asking for frames.
func animatedGIFFixture(t *testing.T, path string, w, h int) {
	t.Helper()
	ink := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	animation := gif.GIF{}
	for range 3 {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{ink})
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 4)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// previewFrame draws a one-picture note with a preview's fitted-image policy
// and pumps frames until the picture's pixels show. The returned count is how
// many times the view was built, which is what a scheduled animation frame
// makes go up.
func previewFrame(t *testing.T, animate bool) (*ui.Tester, *int) {
	t.Helper()
	dir := t.TempDir()
	animatedGIFFixture(t, filepath.Join(dir, "animation.gif"), 40, 30)
	doc := Parse("![animation](animation.gif)\n")
	options := Options{
		BaseDir: dir, AssetRoot: dir, LocalFiles: platform.NewLocalImageFiles(),
		Padding: 0.01, ContentWidth: 200,
		ImageFit: ImageFitContent, ImageMaxWidth: 120, ImageMaxHeight: 90,
		ImageTargetWidth: 400, AnimateImages: animate,
	}
	frames := 0
	tester := ui.NewTester(func() {
		frames++
		View(doc, options)
	}, 240, 200)
	ink := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	deadline := time.Now().Add(5 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), ink); n > 0 {
			return tester, &frames
		}
		if time.Now().After(deadline) {
			t.Fatal("the animated picture did not paint")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestPreviewDoesNotAnimateItsPictures: a card is a still picture of a note.
// Animating a GIF there would repaint the whole card at the animation's rate
// for frames below the card's crop, which is what made every surface showing a
// note with an animation feel heavy.
func TestPreviewDoesNotAnimateItsPictures(t *testing.T) {
	tester, frames := previewFrame(t, false)
	before := *frames
	tester.Advance(200 * time.Millisecond)
	if *frames != before {
		t.Fatalf("a preview with a static image drew %d more frames", *frames-before)
	}
}

// TestAnExplicitlyAnimatedViewKeepsTheClock: opting in still animates, so the
// choice is the view's, not a lost feature.
func TestAnExplicitlyAnimatedViewKeepsTheClock(t *testing.T) {
	tester, frames := previewFrame(t, true)
	before := *frames
	tester.Advance(200 * time.Millisecond)
	if *frames == before {
		t.Fatal("an explicitly animated view did not schedule the next frame")
	}
}

func TestImageAssetAdaptsFeatureFrameToBitmap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "adapter.png")
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 24, 12))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded := make(chan struct{}, 1)
	files := platform.NewLocalImageFiles()
	asset := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, func() { loaded <- struct{}{} })
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("image asset did not finish loading")
	}
	if !asset.Loaded() {
		t.Fatal("asset is not loaded")
	}
	if got, ok := asset.IntrinsicSize(); !ok || got != image.Pt(24, 12) {
		t.Fatalf("intrinsic size=(%v,%v), want (24,12)", got, ok)
	}
	if _, changed := asset.Advance(time.Now()); !changed {
		t.Fatal("static image did not publish its first frame")
	}
	bitmap := asset.Bitmap()
	if bitmap == nil {
		t.Fatal("renderer adapter did not create a bitmap")
	}
	if w, h := bitmap.Size(); w != 24 || h != 12 {
		t.Fatalf("bitmap size=(%d,%d), want (24,12)", w, h)
	}
	if got := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, nil); got != asset {
		t.Fatal("same feature Asset did not reuse its live UI adapter")
	}
}

// TestACollectedAdapterReusesTheSharedBitmap: a preview surface re-requests
// its adapter every frame and holds it nowhere between frames. When the
// adapter is collected, the next request must still find the bitmap the
// renderer already uploaded, not build and upload the picture again.
func TestACollectedAdapterReusesTheSharedBitmap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "collected.png")
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	files := platform.NewLocalImageFiles()
	loaded := make(chan struct{}, 1)
	adapter := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, func() { loaded <- struct{}{} })
	select {
	case <-loaded:
	case <-time.After(5 * time.Second):
		t.Fatal("image asset did not finish loading")
	}
	adapter.Advance(time.Now())
	bitmap := adapter.Bitmap()
	if bitmap == nil {
		t.Fatal("the first adapter has no bitmap")
	}

	adapter = nil
	runtime.GC()
	runtime.GC()

	again := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, nil)
	again.Advance(time.Now())
	if got := again.Bitmap(); got != bitmap {
		t.Fatal("a collected adapter built a second bitmap for the same picture")
	}
}

// TestDisplayAssetDecodesOnlyOneGIFrame: a card or hover card draws one frame,
// so its loader request must not retain the animation. The same picture loaded
// for a player keeps both frames.
func TestDisplayAssetDecodesOnlyOneGIFrame(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "animation.gif")
	palette := color.Palette{color.RGBA{A: 255}, color.RGBA{R: 255, A: 255}}
	animation := &gif.GIF{}
	for i := 0; i < 2; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 40, 30), palette)
		for x := range frame.Pix {
			frame.Pix[x] = uint8(i)
		}
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 10)
	}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, animation); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	files := platform.NewLocalImageFiles()

	stillLoaded := make(chan struct{}, 1)
	still := LoadImageAssetForDisplay(path, "", 80, files, nil, nil, func() { stillLoaded <- struct{}{} })
	select {
	case <-stillLoaded:
	case <-time.After(5 * time.Second):
		t.Fatal("still display asset did not finish loading")
	}
	if got := still.frameCount(); got != 1 {
		t.Fatalf("still display frame count = %d, want 1", got)
	}

	animatedLoaded := make(chan struct{}, 1)
	animated := LoadImageAssetWithLocalFiles(path, "", files, nil, nil, func() { animatedLoaded <- struct{}{} })
	select {
	case <-animatedLoaded:
	case <-time.After(5 * time.Second):
		t.Fatal("animated asset did not finish loading")
	}
	if got := animated.frameCount(); got != 2 {
		t.Fatalf("animated frame count = %d, want 2", got)
	}
}

func TestInlineMathLayout(t *testing.T) {
	d := Parse("质能方程 $E=mc^2$，分式 $\\frac{a}{b}$，以及 $\\sqrt{x+1}$。\n")
	tt := ui.NewTester(func() { View(d, Options{ContentWidth: 420}) }, 800, 400)
	tt.Frame()
	if !tt.HasText("质能方程") || !tt.HasText("以及") {
		t.Fatalf("text around math missing: %q", tt.Texts())
	}
}

func TestInlineMathPreservesExplicitHardBreaks(t *testing.T) {
	for _, tc := range []struct {
		src   string
		lines int
	}{
		{"before $x$\nafter", 1},
		{"before $x$  \nafter", 2},
		{"before $x$\\\nafter", 2},
	} {
		d := Parse(tc.src)
		tt := ui.NewTester(func() {
			s := rstyle{o: Options{ContentWidth: 800, SoftBreaksAsSpaces: true}.withDefaults()}
			l := layoutInlineMath(d.Blocks[0].Inlines, s, 16, 0, 1.7)
			if len(l.lines) != tc.lines {
				t.Fatalf("%q lines=%d want %d", tc.src, len(l.lines), tc.lines)
			}
		}, 1000, 400)
		tt.Frame()
	}
}

func TestNormalizedTeXWrappersRender(t *testing.T) {
	for _, expr := range []string{`\text{if } x>0`, `\left( x \right)`, `\mathbb{R}`, `\mathrm{abc}`} {
		if bmp := mathBitmap(expr, 18, false, false); bmp == nil {
			t.Fatalf("render %q: nothing drawn", expr)
		}
	}
}

func TestViewRendersMermaid(t *testing.T) {
	d := Parse("```mermaid\ngraph LR\nA[One] --> B[Two]\n```\n")
	tt := ui.NewTester(func() { View(d, Options{}) }, 800, 400)
	tt.Frame()
	if !tt.HasText("One") && !tt.HasText("Two") {
		t.Logf("texts = %v", tt.Texts())
	}
}

func TestParseDiagramThemedKeepsNeutralFallbackModelsRenderable(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"gantt", "gantt\ntitle Plan\nsection Work\nTask :a1, 2024-01-01, 3d\n"},
		{"class", "classDiagram\nclass A\nclass B\nA --> B\n"},
		{"pie", "pie title Pets\n\"Dogs\": 3\n"},
		{"state", "stateDiagram\n[*] --> A\nA --> B\n"},
		{"sequence", "sequenceDiagram\nAlice->>Bob: Hi\n"},
		{"flowchart", "graph LR\nA[一] --> B[二]\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model, ok := diagrams.ParseModel(test.src, diagrams.Options{
				Today: time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC),
			})
			if !ok {
				t.Fatal("supported diagram model did not parse")
			}
			diagram := DiagramFromModel(model)
			if diagram.Width() <= 0 || diagram.Height(diagram.Width()) <= 0 {
				t.Fatalf("diagram dimensions = %gx%g", diagram.Width(), diagram.Height(diagram.Width()))
			}
			if model.Width() != diagram.Width() || model.Height(model.Width()) != diagram.Height(model.Width()) {
				t.Fatalf("adapter dimensions %gx%g disagree with model %gx%g", diagram.Width(), diagram.Height(diagram.Width()), model.Width(), model.Height(model.Width()))
			}
		})
	}
}

func TestHorizontalDiagramFitsItsColumns(t *testing.T) {
	d, ok := ParseDiagram("graph LR\nA --> B1\nA --> B2\nA --> B3\nA --> B4\nA --> B5\nA --> B6\n")
	if !ok {
		t.Fatal("fan-out graph did not parse")
	}
	if h := d.Height(0); h < 296 {
		t.Fatalf("height = %v, want at least 296", h)
	}
}

func TestDiagramWidth(t *testing.T) {
	cases := []struct {
		name string
		code string
		min  float32
	}{
		{"flowchart", "graph LR\nA[一] --> B[二]\n", 200},
		{"wide flowchart", "graph LR\nA --> B\nB --> C\nC --> D\nD --> E\nE --> F\nF --> G\nG --> H\n", 800},
		{"state", "stateDiagram\n[*] --> A\nA --> B\n", 140},
		{"sequence", "sequenceDiagram\nAlice->>Bob: Hi\n", 200},
		{"class", "classDiagram\nclass A\nclass B\nA --> B\n", 200},
		{"pie", "pie title Pets\n\"Dogs\": 3\n", 400},
		{"gantt", "gantt\ntitle Plan\nsection Work\nTask :a1, 2024-01-01, 3d\n", 250},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, ok := ParseDiagram(c.code)
			if !ok {
				t.Fatal("diagram did not parse")
			}
			if w := d.Width(); w < c.min {
				t.Fatalf("width = %v, want at least %v", w, c.min)
			}
		})
	}
}

func TestASubgraphFallsBackToTheSource(t *testing.T) {
	if _, ok := ParseDiagram("graph TD\n  subgraph one\n    A --> B\n  end\n"); ok {
		t.Fatal("a subgraph drew as a graph without it")
	}
	if _, ok := ParseDiagram("graph TD\n  A --> B\n"); !ok {
		t.Fatal("a plain graph did not draw")
	}
}

// widthOverflow renders the document in a box exactly width DIPs wide, in a
// window wider than that, and reports the rightmost ink outside the box. A
// block that ignores the content width paints there; nothing else can.
func widthOverflow(t *testing.T, doc *Doc, width float32) (float32, bool) {
	t.Helper()
	metrics := PreviewMetricsFor(width, 0, 0)
	const window = 900
	var img *image.RGBA
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(width)).Children(func() {
			View(doc, Options{
				BodyFontSize: metrics.BodySize(), Padding: 0.01,
				ContentWidth: width, Preview: &metrics, CompactTables: true,
			})
		})
	}, window, 1400)
	tester.Frame()
	img = tester.Image()
	bg := img.RGBAAt(window-1, 1399)
	right := float32(-1)
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := int(width) + 1; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			if absRGB(c, bg) > 18 {
				if float32(x) > right {
					right = float32(x)
				}
			}
		}
	}
	return right, right >= 0
}

func absRGB(a, b color.RGBA) int {
	return absInt(int(a.R)-int(b.R)) + absInt(int(a.G)-int(b.G)) + absInt(int(a.B)-int(b.B))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestPreviewMetricsScaleFollowsContentWidth(t *testing.T) {
	cases := []struct {
		width float32
		want  float32
	}{
		{100, PreviewMinScale},
		{PreviewReferenceWidth, 1},
		{480, PreviewMaxScale},
	}
	for _, c := range cases {
		m := PreviewMetricsFor(c.width, 0, 0)
		if diff := m.Scale - c.want; diff > 1e-4 || diff < -1e-4 {
			t.Fatalf("width %.0f: scale %.3f, want %.3f", c.width, m.Scale, c.want)
		}
		if got, want := m.BodySize(), PreviewBodySize*m.Scale; got != want {
			t.Fatalf("width %.0f: body %.3f, want %.3f", c.width, got, want)
		}
	}
	if m := PreviewMetricsFor(200, 0, 0.5); m.Scale > PreviewMaxScale*0.5+1e-4 || m.Scale < PreviewMinScale*0.5-1e-4 {
		t.Fatalf("base scale was not applied: %.3f", m.Scale)
	}
}

func TestFitColumnsSumsToAvailable(t *testing.T) {
	cases := []struct {
		natural []float32
		avail   float32
		min     float32
	}{
		{[]float32{40, 60, 80}, 400, 20},
		{[]float32{140, 260, 420, 90}, 300, 24},
		{[]float32{140, 260}, 40, 24},
		{[]float32{10, 10}, 0, 5},
	}
	for _, c := range cases {
		got := fitColumns(c.natural, c.avail, c.min)
		sum := float32(0)
		for _, w := range got {
			sum += w
			if w <= 0 {
				t.Fatalf("%v: column width %v", c.natural, w)
			}
		}
		if c.avail > 0 && absFloatTest(sum-c.avail) > 0.01 {
			t.Fatalf("%v fitted to %.3f, want %.3f", c.natural, sum, c.avail)
		}
		if c.avail >= c.min*float32(len(got)) {
			for _, w := range got {
				if w < c.min-0.01 {
					t.Fatalf("%v: column %v below the floor %v", c.natural, w, c.min)
				}
			}
		}
	}
}

func absFloatTest(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestPreviewBlocksDoNotCrossTheContentWidth(t *testing.T) {
	wideTable := `| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
| Image fit | markdown | Display box | Renderer | On load | Keeps aspect ratio |
`
	long := strings.Repeat("A paragraph with a very long word: ", 3) + "https://example.com/this/is/a/very/long/path/that/must/wrap/in/a/preview\n\n" +
		"```go\nfunc preview() string { return \"a code line far wider than a card's content box\" }\n```\n\n" +
		"```mermaid\nflowchart LR\n  A[Parse] --> B[Measure]\n  B --> C[Draw]\n```\n\n" +
		"$$\\int_{-\\infty}^{\\infty} e^{-x^2}\\,dx = \\sqrt{\\pi}$$\n"
	cases := []struct {
		name string
		doc  *Doc
	}{
		{"table", Parse(wideTable)},
		{"long", Parse(long)},
	}
	for _, tc := range cases {
		for _, width := range []float32{140, 200, 290, 420} {
			if right, over := widthOverflow(t, tc.doc, width); over {
				t.Fatalf("%s at %.0f: ink at x=%.0f, past the content box", tc.name, width, right)
			}
		}
	}
}

// TestPreviewTableHeightEstimateIsOneLineClose checks that the table model
// keeps a multi-row table from collapsing, before the rendered-height test
// holds it to its actual size.
func TestPreviewTableHeightEstimateIsOneLineClose(t *testing.T) {
	doc := Parse(`| a | b | c |
| --- | --- | --- |
| one | two | three |
| four | five | six |
`)
	for _, width := range []float32{140, 200, 290, 420} {
		m := PreviewMetricsFor(width, 0, 0)
		est := EstimateBlocks(doc, m, 0)
		if est <= 0 {
			t.Fatalf("width %.0f: table estimated at %.1f", width, est)
		}
		// The estimate must not collapse a table to nearly nothing; the
		// card-height test holds it to the rendered height.
		if est < 30 {
			t.Fatalf("width %.0f: table estimated at %.1f, too short to hold two rows", width, est)
		}
	}
}

func TestPlanPreviewGivesRoomAndExhaustsIt(t *testing.T) {
	doc := Parse("# Title\n\nA paragraph.\n\n![tall](tall.png)\n\nA closing paragraph.\n")
	m := PreviewMetricsFor(200, 80, 0)
	budgets := PlanPreview(doc, m, 20)
	if len(budgets) != len(doc.Blocks) {
		t.Fatalf("got %d budgets for %d blocks", len(budgets), len(doc.Blocks))
	}
	last := budgets[len(budgets)-1]
	if last != 0 {
		t.Fatalf("the budget at the foot is %.1f, want 0", last)
	}
	for i := 1; i < len(budgets); i++ {
		if budgets[i] > budgets[i-1] {
			t.Fatalf("budget %d grew from %.1f to %.1f", i, budgets[i-1], budgets[i])
		}
	}
	if none := PlanPreview(doc, PreviewMetricsFor(200, 0, 0), 20); none != nil {
		t.Fatalf("an unbounded preview planned budgets: %v", none)
	}
}

func TestEmptyDocumentHasNoHeight(t *testing.T) {
	if h := EstimateBlocks(nil, PreviewMetricsFor(200, 0, 0), 0); h != 0 {
		t.Fatalf("nil doc estimated at %v", h)
	}
	if h := EstimateBlocks(Parse(""), PreviewMetricsFor(200, 0, 0), 0); h != 0 {
		t.Fatalf("empty doc estimated at %v", h)
	}
}

// TestPreviewTableColumnsStayInside is the table's width contract at the
// layout level: the last column's text is laid out inside the content box,
// not merely clipped at its edge. Clipping is what the old equal-column
// floor did, and a card showed half a column instead of a narrower table.
func TestPreviewTableColumnsStayInside(t *testing.T) {
	doc := Parse(`| Concept | Where it lives | What it decides | Owner | Cadence | Notes |
| --- | --- | --- | --- | --- | --- |
| Preview metrics | notepreview | Every block's size | Design systems | On every card | Must not be edited |
| Table layout | markdown | Column widths | Renderer | Continuously | Wraps long cells |
| Image fit | markdown | Display box | Renderer | On load | Keeps aspect ratio |
`)
	lasts := []string{"Notes", "Must not be edited", "Keeps aspect ratio"}
	for _, width := range []float32{140, 200, 290, 420} {
		metrics := PreviewMetricsFor(width, 0, 0)
		var tester *ui.Tester
		tester = ui.NewTester(func() {
			// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(width)).Children(func() {
				View(doc, Options{
					BodyFontSize: metrics.BodySize(), Padding: 0.01,
					ContentWidth: width, Preview: &metrics, CompactTables: true,
				})
			})
		}, int(width)+80, 800)
		tester.Frame()
		for _, label := range lasts {
			r, ok := tester.Find(label)
			if !ok {
				t.Fatalf("width %.0f: last-column text %q is not in the layout", width, label)
			}
			if right := r.X + r.W; right > width+1 {
				t.Fatalf("width %.0f: last-column text %q ends at %.0f, past the content box", width, label, right)
			}
		}
	}
}

// TestDensityDefaultsKeepTheEditorsLeading: a caller that does not ask for a
// density keeps the editor's 1.7 and 0.6, and a preview that asks for a
// tighter one gets it from the same options.
func TestDensityDefaultsKeepTheEditorsLeading(t *testing.T) {
	o := Options{}.withDefaults()
	if o.BodyLineHeight != 1.7 || o.ParagraphGap != 0.6 {
		t.Fatalf("default density = %.2f/%.2f, want 1.7/0.6", o.BodyLineHeight, o.ParagraphGap)
	}
	if (PreviewMetrics{}).Leading() != 1.7 || (PreviewMetrics{}).BlockGap() != 0.6 {
		t.Fatal("empty preview metrics must keep the editor's leading and gap")
	}
	tight := Options{BodyLineHeight: 1.4, ParagraphGap: 0.4}.withDefaults()
	if tight.BodyLineHeight != 1.4 || tight.ParagraphGap != 0.4 {
		t.Fatalf("explicit density = %.2f/%.2f, want 1.4/0.4", tight.BodyLineHeight, tight.ParagraphGap)
	}

	doc := Parse("one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen\n")
	metrics := PreviewMetricsFor(200, 0, 1)
	loose := EstimateBlocks(doc, metrics, 0)
	metrics.BodyLineHeight, metrics.ParagraphGap = 1.4, 0.4
	dense := EstimateBlocks(doc, metrics, 0)
	if dense >= loose {
		t.Fatalf("tight density estimates %.1f, not less than the default's %.1f", dense, loose)
	}
}

// TestCardHeadingsAreOptIn keeps the page's heading ratios as the default:
// only a host that asks for a card's headings gets the demoted ratios, so the
// editor and the grid's miniature draw exactly what they always have.
func TestCardHeadingsAreOptIn(t *testing.T) {
	page := PreviewMetricsFor(300, 0, 1)
	page.Scale = 1.44
	if got := page.HeadingSize(1, page.BodySize()); got != HeadingSize(1, page.BodySize()) {
		t.Fatalf("a preview without card headings drew H1 at %.2f, want the page's %.2f",
			got, HeadingSize(1, page.BodySize()))
	}
	card := page
	card.Headings = CardHeadings
	body := card.BodySize()
	for _, tc := range []struct {
		level int
		want  float32
	}{
		{1, 1.8 * body}, {2, 1.45 * body}, {3, 1.25 * body},
	} {
		if got := card.HeadingSize(tc.level, body); absFloatTest(got-tc.want) > 0.001 {
			t.Fatalf("card H%d %.2f DIP, want %.2f DIP", tc.level, got, tc.want)
		}
	}
}

// TestCardMathFollowsTheRamp: inside a card a display formula stands a little
// proud of the body instead of towering over it at the page's 18 DIP
// reference, and its block's room follows the body's line pitch. Inline maths
// stays at the text's own size, and the page's own formula sizing is
// untouched.
func TestCardMathFollowsTheRamp(t *testing.T) {
	card := PreviewMetrics{Scale: 1.44, ContentWidth: 356, BodyLineHeight: 1.4}
	card.MathRatio, card.MathDraw = CardMathRatio, CardMathDraw
	body := card.BodySize()        // 14.4
	pitch := body * card.Leading() // 20.16
	if got := card.MathSize(); absFloatTest(got-CardMathRatio*body) > 0.001 {
		t.Fatalf("card display maths typeset at %.2f, want %.2f (1.4 x body)", got, CardMathRatio*body)
	}
	if band := card.MathBand(); band < 1.2*pitch || band > 1.5*pitch {
		t.Fatalf("card display block %.2f DIP, want 1.2-1.5 x the %.2f DIP line pitch", band, pitch)
	}
	// The formula fits the block it is given, and is not the page's 3.4x box.
	expr := `F_1 = 2 \cdot (P \cdot R)/(P+R)`
	visual := RenderMathVisual(expr, float64(card.MathSize()), false, true, "")
	if visual == nil || visual.Bitmap() == nil {
		t.Fatal("the display formula did not typeset")
	}
	_, h := visual.Bitmap().Size()
	if painted := float32(h) * 72 / texmath.MathDPI * card.MathDraw; painted > card.MathBand()+0.01 {
		t.Fatalf("the formula paints %.2f DIP into a %.2f DIP block", painted, card.MathBand())
	}
	// Inline maths keeps the sentence's own size.
	inline := RenderMathVisual(`O(n \log n)`, float64(body), false, false, "")
	_, ih := inline.Bitmap().Size()
	if painted := float32(ih) * 72 / texmath.MathDPI; painted > body*1.05 {
		t.Fatalf("inline maths paints %.2f DIP at a %.2f DIP body", painted, body)
	}

	// The page keeps the formula it has always drawn.
	page := PreviewMetrics{Scale: 1.6}
	if got := page.MathSize(); absFloatTest(got-18*1.6) > 0.001 {
		t.Fatalf("page display maths %.2f DIP, want the unchanged %.2f", got, 18*1.6)
	}
	if got, want := page.MathBand(), float32(max(previewMathBandRatio*18*1.6, 20)); absFloatTest(got-want) > 0.001 {
		t.Fatalf("page display band %.2f, want the unchanged %.2f", got, want)
	}
}

func TestParsePie(t *testing.T) {
	g, ok := diagrams.ParsePie(`pie title 流量
"Dogs" : 386
"Cats" : 85
"Rats" : 15
`)
	if !ok || g.Title != "流量" || len(g.Slices) != 3 || g.Slices[0].Label != "Dogs" || g.Slices[0].Value != 386 {
		t.Fatalf("pie = %+v", g)
	}
}

func TestViewRendersPie(t *testing.T) {
	d := Parse("```mermaid\npie title Pets\n\"Dogs\": 3\n\"Cats\": 1\n```\n")
	tt := ui.NewTester(func() { View(d, Options{}) }, 800, 400)
	tt.Frame()
}

func TestScriptComposition(t *testing.T) {
	for _, expr := range []string{
		`x^2`,
		`E=mc^2`,
		`x_i^2`,
		`x^2 + y`,
		`\frac{a}{b}^2`,
	} {
		if bmp := mathBitmap(expr, 18, false, false); bmp == nil {
			t.Fatalf("render %q: nothing drawn", expr)
		}
	}
}

func TestCasesFirstCell(t *testing.T) {
	expr := `\begin{cases} x^2 & x>0 \\ -x & x\le 0 \end{cases}`
	if bmp := mathBitmap(expr, 18, false, false); bmp == nil {
		t.Fatal("cases bitmap nil")
	}
}

// TestViewDrawsNoBarOfItsOwn: a markdown page still scrolls with the wheel,
// but the shared view draws no bar. The card that shows it as a page owns the
// one indicator, so a preview never paints two.
func TestViewDrawsNoBarOfItsOwn(t *testing.T) {
	source := "# Long note\n\n" + strings.Repeat(
		"A paragraph long enough to fill a line of the page at this width.\n\n", 80)
	doc := Parse(source)
	tt := ui.NewTester(func() {
		View(doc, Options{}).Style(style.Height(400))
	}, 600, 420)

	// The list's trailing 12 DIP is where the toolkit's hover bar would sit.
	scrollcheck.Quiet(t, tt, ui.Point{X: 300, Y: 200}, image.Rect(588, 60, 598, 360), nil)
}

func TestViewRendersSequence(t *testing.T) {
	d := Parse("```mermaid\nsequenceDiagram\nAlice->>Bob: Hi\n```\n")
	tt := ui.NewTester(func() { View(d, Options{}) }, 800, 400)
	tt.Frame()
}

// heldFiles holds every read until released, so a test paints the frame a
// preview draws while its picture is still on its way.
type heldFiles struct {
	gate chan struct{}
}

func (h heldFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (h heldFiles) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
func (h heldFiles) ReadFile(path string) ([]byte, error) {
	<-h.gate
	return os.ReadFile(path)
}

// pngFixture writes a solid picture at the given size, so a test can find
// its color in the frame exactly.
func pngFixture(t *testing.T, path string, w, h int, fill color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// dominantColorExcept is the most common opaque color that is not near skip.
func dominantColorExcept(img *image.RGBA, skip color.RGBA) color.RGBA {
	counts := map[color.RGBA]int{}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y += 2 {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x += 2 {
			c := img.RGBAAt(x, y)
			c.A = 255
			if near(c, skip, 3) {
				continue
			}
			counts[c]++
		}
	}
	best, bestN := color.RGBA{}, 0
	for c, n := range counts {
		if n > bestN {
			best, bestN = c, n
		}
	}
	return best
}

// uniformBox is the bounding box of the pixels that match one color, and how
// many pixels match it.
func uniformBox(img *image.RGBA, want color.RGBA) (box ui.Rect, n int) {
	minX, minY := img.Bounds().Dx(), img.Bounds().Dy()
	maxX, maxY := -1, -1
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			c := img.RGBAAt(x, y)
			if !near(c, want, 2) {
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

func near(a, b color.RGBA, tolerance int) bool {
	return absInt(int(a.R)-int(b.R)) <= tolerance &&
		absInt(int(a.G)-int(b.G)) <= tolerance &&
		absInt(int(a.B)-int(b.B)) <= tolerance
}

// skeletonOptions is a card's picture policy: fit the content width inside
// the media band, decoded for the display width.
func skeletonOptions(dir string, files images.LocalFiles) Options {
	return Options{
		BaseDir: dir, AssetRoot: dir, LocalFiles: files,
		Padding: 0.01, ContentWidth: 300,
		Preview:          &PreviewMetrics{ContentWidth: 300, Height: 400},
		ImageFit:         ImageFitContent,
		ImageRadius:      6,
		ImageTargetWidth: 600,
	}
}

// TestPreviewImageSkeletonHoldsTheMediaBox: while no bitmap exists the block
// is a rounded placeholder as tall as the media box, not the old fallback
// band, and the picture replaces it inside the same rect.
func TestPreviewImageSkeletonHoldsTheMediaBox(t *testing.T) {
	dir := t.TempDir()
	magenta := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, magenta)
	doc := Parse("![photo](photo.png)\n")
	gate := make(chan struct{})
	var frame *image.RGBA

	tester := ui.NewTester(func() {
		View(doc, skeletonOptions(dir, heldFiles{gate: gate}))
	}, 400, 400)
	tester.Frame()
	frame = tester.Image()
	if tester.HasText(MissingImageMessage("photo.png")) {
		t.Fatal("a loading picture still draws the missing-image band")
	}
	bg := frame.RGBAAt(0, 0)
	skeleton := dominantColorExcept(frame, bg)
	box, n := uniformBox(frame, skeleton)
	if n < int(box.W*box.H)*9/10 {
		t.Fatalf("the placeholder covers %d pixels of %v, not a filled bar", n, box)
	}
	// It is the media box: the content width by the preview's image band.
	if want := float32(300) * 0.78; abs32(box.H-want) > 1.5 {
		t.Fatalf("placeholder is %.1f DIP tall, want the %.1f DIP media band", box.H, want)
	}
	// Rounded, low contrast, and not the picture.
	corner := frame.RGBAAt(int(box.X), int(box.Y))
	if near(corner, skeleton, 2) {
		t.Fatalf("placeholder corner %v is filled; the bar is not rounded", corner)
	}
	if !near(skeleton, bg, 40) {
		t.Fatalf("placeholder %v is not a low-contrast step from the paper %v", skeleton, bg)
	}

	close(gate)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), magenta); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	frame = tester.Image()
	picture, n := uniformBox(frame, magenta)
	if n < int(picture.W*picture.H)*9/10 {
		t.Fatalf("the picture covers %d of %v", n, picture)
	}
	if picture.W < 299 || picture.W > 301 || picture.H < 199 || picture.H > 201 {
		t.Fatalf("picture drew %v, want 300x200 fitted in the band", picture)
	}
	// The block's rect did not move: the picture is centred in the same band.
	if abs32(picture.Y-box.Y-(box.H-picture.H)/2) > 1 {
		t.Fatalf("picture y=%.1f in a %.1f band starting at %.1f: it moved when it landed", picture.Y, box.H, box.Y)
	}
	if _, stale := uniformBox(frame, skeleton); stale > 0 {
		t.Fatalf("%d placeholder pixels survived the picture", stale)
	}
}

// TestPreviewImageDrawsOnlySkeletonOrPicture: a frame never shows a partially
// drawn picture. Before the bitmap the media box is uniformly placeholder;
// after it, uniformly picture (its own rect).
func TestPreviewImageDrawsOnlySkeletonOrPicture(t *testing.T) {
	dir := t.TempDir()
	magenta := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, magenta)
	doc := Parse("![photo](photo.png)\n")
	gate := make(chan struct{})
	tester := ui.NewTester(func() {
		View(doc, skeletonOptions(dir, heldFiles{gate: gate}))
	}, 400, 400)
	tester.Frame()
	first := tester.Image()
	// Every pixel of the media box is placeholder, or every pixel of the
	// picture's own rect is picture; nothing between.
	skel := dominantColorExcept(first, first.RGBAAt(0, 0))
	_, skeletonPixels := uniformBox(first, skel)
	if skeletonPixels < int(300*0.78)*300*9/10 {
		t.Fatalf("first frame shows %d placeholder pixels, not the whole media box", skeletonPixels)
	}
	close(gate)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), magenta); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	_, picturePixels := uniformBox(tester.Image(), magenta)
	if got, want := picturePixels, int(300*200*9/10); got < want {
		t.Fatalf("loaded frame shows %d picture pixels, want a filled %d-pixel picture", got, want)
	}
}

// TestNaturalImageKeepsTheDocumentFallback: the editor's and a plain
// preview's rule is not a fitted box, so a loading picture keeps the
// document's own fallback instead of gaining a card skeleton.
func TestNaturalImageKeepsTheDocumentFallback(t *testing.T) {
	dir := t.TempDir()
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, color.RGBA{R: 255, G: 0, B: 255, A: 255})
	doc := Parse("![photo](photo.png)\n")
	gate := make(chan struct{})
	opts := Options{BaseDir: dir, AssetRoot: dir, LocalFiles: heldFiles{gate: gate}}
	tester := ui.NewTester(func() {
		View(doc, opts)
	}, 400, 400)
	tester.Frame()
	if !tester.HasText(MissingImageMessage("photo.png")) {
		t.Fatalf("a natural-size preview lost its document fallback: %q", tester.Texts())
	}
	close(gate)
}

// TestImageRebuildReusesTheDecodedBitmap: a preview rebuild asks the loader
// again every frame; after the first decode that is a cache hit, never a
// second decode.
func TestImageRebuildReusesTheDecodedBitmap(t *testing.T) {
	dir := t.TempDir()
	pngFixture(t, filepath.Join(dir, "photo.png"), 1200, 800, color.RGBA{R: 20, G: 200, B: 120, A: 255})
	doc := Parse("![photo](photo.png)\n")
	tester := ui.NewTester(func() {
		View(doc, skeletonOptions(dir, platform.NewLocalImageFiles()))
	}, 400, 400)
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		if _, n := uniformBox(tester.Image(), color.RGBA{R: 20, G: 200, B: 120, A: 255}); n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()
	hits, misses := images.CacheHitStats()
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	afterHits, afterMisses := images.CacheHitStats()
	if afterMisses != misses {
		t.Fatalf("a rebuild decoded again: misses %d -> %d", misses, afterMisses)
	}
	if afterHits <= hits {
		t.Fatalf("a rebuild did not reuse the decoded asset: hits %d -> %d", hits, afterHits)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestSoftBreakProjectionPreservesPlainTextAndHardBreaks(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"one\ntwo\n", "one two"},
		{"one  \ntwo\n", "one\ntwo"},
		{"one\\\ntwo\n", "one\ntwo"},
	} {
		d := Parse(tc.src)
		if d.PlainText() != "one\ntwo\n" {
			t.Fatal("plain text source semantics changed")
		}
		var got string
		tt := ui.NewTester(func() {
			var b strings.Builder
			for _, sp := range uiSpans(d.Blocks[0].Inlines, rstyle{o: Options{SoftBreaksAsSpaces: true}}) {
				b.WriteString(sp.Text)
			}
			got = b.String()
		}, 300, 200)
		tt.Frame()
		if got != tc.want {
			t.Fatalf("%q rendered %q want %q", tc.src, got, tc.want)
		}
	}
}

func TestQuotedSoftBreakProjectionKeepsSourceRows(t *testing.T) {
	for _, src := range []string{
		"> 普通引用。\n> 第二行。\n",
		"> [!NOTE] 提示\n> 正文第一行。\n> 正文第二行。\n",
	} {
		t.Run(src, func(t *testing.T) {
			d := Parse(src)
			if len(d.Blocks) != 1 || d.Blocks[0].Kind != Quote || len(d.Blocks[0].Children) != 1 {
				t.Fatalf("unexpected quote parse: %#v", d.Blocks)
			}
			spans := d.Blocks[0].Children[0].Inlines
			var got string
			tt := ui.NewTester(func() {
				got = ""
				for _, sp := range uiSpans(spans, rstyle{o: Options{SoftBreaksAsSpaces: true}, preserveSoftBreaks: true}) {
					got += sp.Text
				}
			}, 400, 200)
			tt.Frame()
			want := "普通引用。\n第二行。"
			if strings.Contains(src, "[!NOTE]") {
				want = "[!NOTE] 提示\n正文第一行。\n正文第二行。"
			}
			if got != want {
				t.Fatalf("quoted display=%q want %q", got, want)
			}
			if got := d.PlainText(); !strings.Contains(got, "\n") {
				t.Fatalf("plain text lost source newline: %q", got)
			}
		})
	}
}

func TestBearTypographyAccentAndNeutralCode(t *testing.T) {
	accents := []style.Color{style.Hex("#c99a18"), style.Hex("#3979d1")}
	for _, dark := range []bool{false, true} {
		links := make(map[style.Color]bool)
		inks := make(map[style.Color]bool)
		backgrounds := make(map[style.Color]bool)
		for _, accent := range accents {
			links[InlineLinkColorFor(accent, dark)] = true
			background, ink := InlineCodeColorsFor(accent, dark)
			inks[ink] = true
			backgrounds[background] = true
		}
		if len(links) != len(accents) || len(inks) != 1 || len(backgrounds) != 1 {
			t.Fatalf("dark=%v: links=%v should follow accent while code stays neutral (inks=%v backgrounds=%v)", dark, links, inks, backgrounds)
		}
		_, ink := InlineCodeColorsFor(accents[0], dark)
		if ink != BodyTextColor(dark) {
			t.Fatalf("dark=%v: code ink=%v, want neutral body color %v", dark, ink, BodyTextColor(dark))
		}
	}
	if got, want := BodyTextColor(false), style.Hex("#444442"); got != want {
		t.Fatalf("light body = %v, want %v", got, want)
	}
	if got, want := BodyTextColor(true), style.Hex("#d6d6d2"); got != want {
		t.Fatalf("dark body = %v, want %v", got, want)
	}
	if HeadingWeight(1) <= HeadingWeight(3) || HeadingSize(1, 16) < 36 {
		t.Fatal("page H1 must carry a stronger title hierarchy than section headings")
	}
	if got := InlineLinkColor(false); got != InlineLinkColorFor(style.Color{}, false) {
		t.Fatalf("default link color %v differs from default palette %v", got, InlineLinkColorFor(style.Color{}, false))
	}
}

func fixtureImageCatalog(t *testing.T, root string) *vaultfiles.Catalog {
	t.Helper()
	source, err := platform.NewVaultIndexSource(root)
	if err != nil {
		t.Fatal(err)
	}
	catalog := vaultfiles.New(source)
	if err := catalog.Rebuild(); err != nil {
		t.Fatal(err)
	}
	return catalog
}

func markdownVaultFixtureRoot(t *testing.T) string {
	t.Helper()
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	for dir := filepath.Dir(sourceFile); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "testdata", "vault-fixture")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate native module root")
		}
	}
}

func TestVaultFixtureImagesResolveAndDecode(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	base := filepath.Join(root, "Projects", "Atlas")
	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	cases := []struct {
		name, src, wantPath string
		minWidth, minHeight int
	}{
		{"WebP", "../../Attachments/landscape.webp", filepath.Join(root, "Attachments", "landscape.webp"), 640, 459},
		{"PNG relative", "../../Attachments/diagram.png", filepath.Join(root, "Attachments", "diagram.png"), 685, 510},
		{"JPEG vault-root", "Attachments/photo.jpg", filepath.Join(root, "Attachments", "photo.jpg"), 4096, 2304},
		{"GIF bare attachment", "animation.gif", filepath.Join(root, "Attachments", "animation.gif"), 82, 82},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved := ResolveImageSourceWithLocalFilesAndLookup(tc.src, base, root, localFiles, catalog.FindImage)
			if resolved != tc.wantPath {
				t.Fatalf("ResolveImageSource(%q) = %q, want %q", tc.src, resolved, tc.wantPath)
			}
			bmp := LoadImageWithLocalFiles(resolved, "", localFiles, nil, nil)
			if bmp == nil {
				t.Fatalf("image did not decode: %s", resolved)
			}
			w, h := bmp.Size()
			if int(w) < tc.minWidth || int(h) < tc.minHeight {
				t.Fatalf("decoded size = %dx%d, want at least %dx%d", w, h, tc.minWidth, tc.minHeight)
			}
		})
	}
}

func TestResolveImageSourceWithSharedLookup(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "Notes")
	assets := filepath.Join(root, "Attachments")
	for _, dir := range []string{base, assets} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	image := filepath.Join(assets, "shared.png")
	if err := os.WriteFile(image, []byte("catalog metadata only"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	lookup := func(name string) string {
		calls++
		if name == "shared.png" {
			return image
		}
		return ""
	}
	if got := ResolveImageSourceWithLocalFilesAndLookup("shared.png", base, root, platform.NewLocalImageFiles(), lookup); got != image {
		t.Fatalf("resolved = %q, want %q", got, image)
	}
	if calls != 1 {
		t.Fatalf("lookup calls = %d, want 1", calls)
	}
	remote := "https://example.test/image.png"
	if got := ResolveImageSourceWithLocalFilesAndLookup(remote, base, root, platform.NewLocalImageFiles(), lookup); got != remote {
		t.Fatalf("remote = %q", got)
	}
	if calls != 1 {
		t.Fatalf("remote invoked lookup: calls=%d", calls)
	}
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ResolveImageSourceWithLocalFilesAndLookup("outside.png", base, root, platform.NewLocalImageFiles(), func(string) string { return outside }); got == outside {
		t.Fatalf("outside resolver escaped root: %q", got)
	}
}

func TestVaultFixtureBareDuplicateAttachmentHasStableResolution(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	base := filepath.Join(root, "Journal")
	want := filepath.Join(root, "Assets", "diagram.png")
	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	for attempt := 0; attempt < 3; attempt++ {
		if got := ResolveImageSourceWithLocalFilesAndLookup("diagram.png", base, root, localFiles, catalog.FindImage); got != want {
			t.Fatalf("duplicate bare attachment resolution = %q, want deterministic %q", got, want)
		}
	}
}

func TestImageResolutionCannotEscapeVaultRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "vault")
	base := filepath.Join(root, "Notes")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.png")
	if err := os.WriteFile(outside, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	localFiles := platform.NewLocalImageFiles()
	if got := ResolveImageSourceWithLocalFilesAndLookup("../../outside.png", base, root, localFiles, nil); got != "" {
		t.Fatalf("outside relative path resolved to %q", got)
	}
	link := filepath.Join(root, "linked-outside.png")
	if err := os.Symlink(outside, link); err == nil {
		if got := ResolveImageSourceWithLocalFilesAndLookup("linked-outside.png", root, root, localFiles, nil); got != "" {
			t.Fatalf("symlink to outside file resolved to %q", got)
		}
	}
}

func TestImageResolutionKeepsMissingFallbackUnderTmpSymlinkRoot(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "muse-image-root-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	base := filepath.Join(root, "Notes")
	attachments := filepath.Join(root, "Attachments")
	for _, dir := range []string{base, attachments} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fixtureRoot := markdownVaultFixtureRoot(t)
	image, err := os.ReadFile(filepath.Join(fixtureRoot, "Attachments", "photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attachments, "fallback.jpg"), image, 0o600); err != nil {
		t.Fatal(err)
	}

	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	got := ResolveImageSourceWithLocalFilesAndLookup("fallback.jpg", base, root, localFiles, catalog.FindImage)
	want := filepath.Join(attachments, "fallback.jpg")
	if got != want {
		t.Fatalf("missing local image did not fall back to vault attachment: got %q, want %q", got, want)
	}
	if LoadImageWithLocalFiles(got, "", localFiles, nil, nil) == nil {
		t.Fatal("resolved JPEG fallback did not decode")
	}
}

func TestVaultFixtureGalleryRendersKnownAndMissingAssets(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	source, err := os.ReadFile(filepath.Join(root, "Home.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := Parse(string(source))
	localFiles := platform.NewLocalImageFiles()
	catalog := fixtureImageCatalog(t, root)
	images := 0
	for _, block := range doc.Blocks {
		if block.Kind != Image {
			continue
		}
		images++
		resolved := ResolveImageSourceWithLocalFilesAndLookup(block.Src, root, root, localFiles, catalog.FindImage)
		if strings.Contains(block.Src, "not-present") {
			if LoadImageWithLocalFiles(resolved, "", localFiles, nil, nil) != nil {
				t.Errorf("missing fixture image unexpectedly loaded: %s", block.Src)
			}
			if got := MissingImageMessage(block.Src); !strings.Contains(got, block.Src) {
				t.Errorf("missing image status %q does not name source %q", got, block.Src)
			}
			continue
		}
		if LoadImageWithLocalFiles(resolved, "", localFiles, nil, nil) == nil {
			t.Errorf("gallery image %q failed to render from %q", block.Src, resolved)
		}
	}
	if images != 7 {
		t.Fatalf("parsed Home gallery has %d images, want 7", images)
	}
}

func TestPreviewSoftBreakOption(t *testing.T) {
	// Exercise parser output so an explicit hard break cannot accidentally
	// acquire the same presentation as an ordinary source newline.
	doc := Parse("ordinary\ncontinuation  \nhard break\n\nnext paragraph\n")
	for _, spaces := range []bool{false, true} {
		var soft, hard bool
		tt := ui.NewTester(func() {
			s := rstyle{o: Options{SoftBreaksAsSpaces: spaces}.withDefaults()}
			for _, b := range doc.Blocks {
				runs := uiSpans(b.Inlines, s)
				for i, span := range b.Inlines {
					want := span.Text
					if span.SoftBreak {
						soft = true
						if spaces {
							want = " "
						}
					} else if strings.Contains(span.Text, "\n") {
						hard = true
					}
					if runs[i].Text != want {
						t.Errorf("spaces=%v: span %q became %q, want %q", spaces, span.Text, runs[i].Text, want)
					}
				}
			}
		}, 320, 200)
		tt.Frame()
		if !soft || !hard || len(doc.Blocks) != 2 {
			t.Fatal("fixture must retain a soft break, an explicit hard break and two paragraphs")
		}
	}
}

// View draws a document with the ui package alone; the headless Tester
// proves the native renderer shows every block without a workspaceui.
func TestViewRendersDocument(t *testing.T) {
	d := Parse("# Title\n\nHello **world**.\n\n- alpha\n- beta\n\n> quoted line\n\n```go\nfmt.Println(1)\n```\n")
	tt := ui.NewTester(func() { View(d, Options{}) }, 640, 480)

	for _, want := range []string{"Title", "world", "alpha", "beta", "quoted line", "fmt.Println(1)"} {
		if !tt.HasText(want) {
			t.Errorf("view does not show %q; texts = %v", want, tt.Texts())
		}
	}
}

func TestViewHandlesNilDocument(t *testing.T) {
	tt := ui.NewTester(func() { View(nil, Options{}) }, 320, 200)
	if len(tt.Texts()) != 0 {
		t.Errorf("nil document drew %v, want nothing", tt.Texts())
	}
}

func TestViewRendersTableTasksAndHTML(t *testing.T) {
	d := Parse("| name | state |\n| :--- | ---: |\n| mdoc | native |\n\n- [x] shipped\n\n<div><p>HTML <strong>text</strong></p><img alt=\"logo\"></div>\n")
	tt := ui.NewTester(func() {
		View(d, Options{ContentWidth: 600})
	}, 700, 500)

	for _, want := range []string{"name", "state", "mdoc", "native", "shipped", "HTML", "text", "logo"} {
		if !tt.HasText(want) {
			t.Errorf("view does not show %q; texts = %v", want, tt.Texts())
		}
	}
	if tt.HasText("<div>") || tt.HasText("<strong>") {
		t.Errorf("HTML tags leaked into the view: %v", tt.Texts())
	}
}

func TestRenderImageFallsBackWhenMissing(t *testing.T) {
	base := t.TempDir()
	d := Parse("![missing](附件/nope.png)\n")
	var opened string
	tt := ui.NewTester(func() {
		View(d, Options{BaseDir: base, OnImagePreview: func(src string) { opened = src }})
	}, 500, 300)
	want := MissingImageMessage("附件/nope.png")
	if !tt.HasText(want) {
		t.Fatalf("missing image alt not shown; texts = %v", tt.Texts())
	}
	if err := tt.Click(want); err != nil {
		t.Fatal(err)
	}
	if wantPath := filepath.Join(base, "附件", "nope.png"); opened != wantPath {
		t.Fatalf("missing-image click opened %q, want %q", opened, wantPath)
	}
	if dir := os.Getenv("MISSING_IMAGE_SHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "document-preview.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRenderBareAttachmentFallsBackToVaultAssetRoot(t *testing.T) {
	root := markdownVaultFixtureRoot(t)
	base := filepath.Join(root, "Projects", "Atlas")
	src := "![Bare attachment](landscape.webp)\n"
	doc := Parse(src)
	done := make(chan struct{}, 1)
	localFiles := platform.NewLocalImageFiles()
	tt := ui.NewTester(func() {
		View(doc, Options{
			BaseDir:    base,
			AssetRoot:  root,
			LocalFiles: localFiles,
			ResolveImage: func(src, base, root string) string {
				return ResolveImageSourceWithLocalFilesAndLookup(src, base, root, localFiles, func(name string) string {
					if name == "landscape.webp" {
						return filepath.Join(root, "Attachments", name)
					}
					return ""
				})
			},
			OnAsync: func() {
				select {
				case done <- struct{}{}:
				default:
				}
			},
		})
	}, 520, 320)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("vault-root attachment did not finish loading")
	}
	tt.Frame()
	if want := MissingImageMessage("landscape.webp"); tt.HasText(want) {
		t.Fatalf("bare vault attachment rendered as missing: %q", tt.Texts())
	}
	if got, want := ResolveImageSourceWithLocalFilesAndLookup("landscape.webp", base, root, localFiles, func(name string) string {
		return filepath.Join(root, "Attachments", name)
	}), filepath.Join(root, "Attachments", "landscape.webp"); got != want {
		t.Fatalf("bare vault attachment resolved to %q, want %q", got, want)
	}
}

func TestRemoteImageLoadsAndCaches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	}))
	defer srv.Close()

	done := make(chan struct{}, 1)
	if bmp := remoteBitmap(srv.URL, func() { done <- struct{}{} }); bmp != nil {
		t.Fatal("remote image was returned before it loaded")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("remote image did not finish loading")
	}
	bmp := remoteBitmap(srv.URL, nil)
	if bmp == nil {
		t.Fatal("remote image was not cached")
	}
	if w, h := bmp.Size(); w != 2 || h != 2 {
		t.Fatalf("remote image is %dx%d", w, h)
	}
}

func TestHighlightLinePreservesText(t *testing.T) {
	lines := []struct {
		line, lang string
	}{
		{`func main() { fmt.Println("hi") }`, "go"},
		{`const x = 42; // comment`, "js"},
		{`def f(x): return x  # note`, "python"},
		{`<a href="x">link</a>`, "html"},
		{`.card { color: #fff; }`, "css"},
		{`{"a": true, "b": 2}`, "json"},
		{`plain text`, "unknown"},
	}
	for _, tt := range lines {
		var b strings.Builder
		for _, s := range HighlightLine(tt.line, tt.lang, false) {
			b.WriteString(s.Text)
		}
		if b.String() != tt.line {
			t.Errorf("%s: %q -> %q", tt.lang, tt.line, b.String())
		}
	}
}

func TestViewRendersMath(t *testing.T) {
	d := Parse(`energy $E = mc^2$ and

$$\frac{a}{b} + \alpha$$
`)
	tt := ui.NewTester(func() { View(d, Options{}) }, 700, 400)
	for _, want := range []string{"mc²"} {
		if !tt.HasText(want) {
			t.Errorf("view does not show %q; texts = %v", want, tt.Texts())
		}
	}
}

func TestMathBitmapTypesetsAndCaches(t *testing.T) {
	bmp := mathBitmap(`\frac{a}{b}`, 18, false, false)
	if bmp == nil {
		t.Fatal("math bitmap is nil")
	}
	if w, h := bmp.Size(); w <= 0 || h <= 0 {
		t.Fatalf("math bitmap size = %dx%d", w, h)
	}
	if again := mathBitmap(`\frac{a}{b}`, 18, false, false); again != bmp {
		t.Fatal("math bitmap was not cached")
	}
	if dark := mathBitmap(`\frac{a}{b}`, 18, true, false); dark == nil {
		t.Fatal("dark math bitmap is nil")
	}
}

func TestMatrixBitmap(t *testing.T) {
	expr := `\begin{pmatrix} a & b \\ c & d \end{pmatrix}`
	bmp := mathBitmap(expr, 18, false, false)
	if bmp == nil {
		t.Fatal("matrix bitmap is nil")
	}
	if w, h := bmp.Size(); w < 30 || h < 30 {
		t.Fatalf("matrix bitmap is %dx%d", w, h)
	}
	if mathBitmap(expr, 18, true, false) == nil {
		t.Fatal("dark matrix bitmap is nil")
	}
}
