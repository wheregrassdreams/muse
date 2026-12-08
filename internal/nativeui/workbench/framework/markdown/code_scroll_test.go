package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
)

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
			edges := codeEdges(&ui.ScrollState{X: tc.x, MaxX: tc.max})
			want := overflowfade.Edges{Left: tc.left, Right: tc.right}
			if edges != want {
				t.Fatalf("edges = %+v, want %+v", edges, want)
			}
		})
	}
	if got := codeEdges(nil); got != (overflowfade.Edges{}) {
		t.Fatalf("a fence with no state faded: %+v", got)
	}
}

// TestUnwrappedCodeFadesTheCutSideAndOnlyIt is the no-wrap fence's pixel test:
// with a line longer than the panel the right edge dims, and at the end of the
// line it does not, while the left edge takes the signal instead.
func TestUnwrappedCodeFadesTheCutSideAndOnlyIt(t *testing.T) {
	doc := Parse("```\n" + strings.Repeat("M", 400) + "\n```\n")
	state := &ui.ScrollState{}
	opts := Options{
		BodyFontSize: 14, Padding: 10, CodeNoWrap: true,
		CodeScroll: func(int) *ui.ScrollState { return state },
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() { View(c, doc, opts) })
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
