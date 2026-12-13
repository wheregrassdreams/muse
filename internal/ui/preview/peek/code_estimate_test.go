package peek

import (
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
)

// cardFenceDoc is a fence of n short lines; the one at long (1-based) is a
// 400-character line when long is set.
func cardFenceDoc(n, long int) *markdownui.Doc {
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
	return markdownui.Parse(b.String())
}

// drawFenceCard draws one fence in a grid card and reports where the frame
// put it. The card's width and body are the grid's, so its estimate and its
// drawing are the numbers the masonry sees.
func drawFenceCard(t *testing.T, doc *markdownui.Doc, noWrap bool) (Layout, ViewModel) {
	t.Helper()
	var geom Geometry
	var layout Layout
	model := ViewModel{
		Body: doc, Width: 320, MaxHeight: 800,
		Density: CardDensity, Images: CardImages, Surface: GridSurface,
		Geometry: &geom, CodeNoWrap: noWrap,
		Measure: func(l Layout) { layout = l },
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(320)).Children(func() { Render(model) })
	}, 400, 900)
	for range 4 {
		tester.Frame()
	}
	return layout, model
}

// TestUnwrappedFenceCardEstimateMatchesTheDrawing: the masonry trusts
// EstimateHeight, so a no-wrap fence must cost the card the rows it draws,
// and a wrapped one must keep the number it was estimated at before.
func TestUnwrappedFenceCardEstimateMatchesTheDrawing(t *testing.T) {
	doc := cardFenceDoc(30, 0)
	layout, model := drawFenceCard(t, doc, true)
	if len(layout.Blocks) != 1 {
		t.Fatalf("the card measured %d blocks, want the fence", len(layout.Blocks))
	}
	if est, drawn := EstimateHeight(model), layout.Card.H; abs(est-drawn) > 2 {
		t.Fatalf("estimate %.2f, the card is %.2f tall", est, drawn)
	}
	if est, drawn := markdownui.EstimateBlocks(doc, model.metrics(0), 0), layout.Blocks[0].H; abs(est-drawn) > 2 {
		t.Fatalf("estimate %.2f for the fence, it is drawn %.2f tall", est, drawn)
	}

	wrapped, wrappedModel := drawFenceCard(t, doc, false)
	if len(wrapped.Blocks) != 1 {
		t.Fatalf("the wrapped card measured %d blocks, want the fence", len(wrapped.Blocks))
	}
	// Pinned: the wrapped fence's slot must not move. The estimate is the
	// one the estimator returned before the unwrapped path existed.
	if est := EstimateHeight(wrappedModel); abs(est-501.078125) > 0.01 {
		t.Fatalf("the wrapped card estimates %.4f, pinned at 501.078125", est)
	}
}

// TestUnwrappedFenceCardEstimateHoldsALongLine: a 400-character line wraps
// into rows the fence never draws, so the estimate must keep the 30-line
// card while the fence scrolls that line sideways inside it.
func TestUnwrappedFenceCardEstimateHoldsALongLine(t *testing.T) {
	shortLayout, shortModel := drawFenceCard(t, cardFenceDoc(30, 0), true)
	longLayout, longModel := drawFenceCard(t, cardFenceDoc(30, 15), true)

	if abs(longLayout.Card.H-shortLayout.Card.H) > 0.5 {
		t.Fatalf("the long line drew the card %.2f tall, the short one %.2f", longLayout.Card.H, shortLayout.Card.H)
	}
	estShort, estLong := EstimateHeight(shortModel), EstimateHeight(longModel)
	if abs(estLong-estShort) > 0.5 {
		t.Fatalf("estimate %.2f with the long line, %.2f without: the line added rows", estLong, estShort)
	}
	if abs(estLong-longLayout.Card.H) > 2 {
		t.Fatalf("estimate %.2f, the card is %.2f tall", estLong, longLayout.Card.H)
	}

	// The estimate is a height model only: the block keeps the content
	// width and the long line stays the fence's own sideways scroll.
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var fence *ui.ScrollState
	for _, state := range longModel.Geometry.CodeScrolls {
		fence = state
	}
	if fence == nil || fence.MaxX() <= 0 {
		t.Fatalf("the fence did not scroll its long line: %+v", longModel.Geometry.CodeScrolls)
	}
	if block := longLayout.Blocks[0]; block.W > longModel.contentWidth()+1 {
		t.Fatalf("the fence is %.2f wide, past the content's %.2f", block.W, longModel.contentWidth())
	}
}
