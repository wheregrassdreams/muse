package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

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
	p := &codePage{fence: &ui.ScrollState{}, page: &ui.ScrollState{}}
	doc := Parse(src)
	handle := &ui.Handle{}
	opts := Options{
		BodyFontSize: 14, Padding: 10, CodeNoWrap: true,
		CodeScroll:   func(int) *ui.ScrollState { return p.fence },
		BlockHandles: []*ui.Handle{handle},
	}
	p.tester = ui.NewTesterWith(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(p.page).Children(func() {
			View(c, doc, opts)
		})
		if r := handle.Bounds(c); r.W > 0 {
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
	if !scrollFence(ui.InputEvent{Kind: ui.InputScroll, DY: 60, Mods: ui.Shift}, p.fence) {
		t.Fatal("Shift+wheel was left to the page")
	}
	if p.fence.X != 60 {
		t.Fatalf("Shift+wheel moved the fence to %v, want 60 once", p.fence.X)
	}
}
