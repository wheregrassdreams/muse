package markdown

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fenceBody is the body size the fence layout tests draw at: the panel pads
// its lines by it, and their mono face draws at 0.875 of it.
const fenceBody = 14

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
	d := &fenceDraw{state: &ui.ScrollState{}}
	doc := Parse(src)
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
	d.tester = ui.NewTesterWith(func(c *ui.Context) {
		lastC = c
		View(c, doc, opts)
		if d.widest == 0 {
			for _, b := range doc.RenderDocument().Blocks {
				if b.Kind != Code {
					continue
				}
				for _, line := range strings.Split(strings.TrimRight(b.Text, "\n"), "\n") {
					w, _ := c.MeasureText(0, ui.Span{Text: line, Font: "monospace", Size: fenceBody * 0.875})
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
