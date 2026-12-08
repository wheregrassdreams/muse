package markdown_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/previewcard"
)

// TestFenceInACardStacksItsLines: a card draws its fences with the page's
// renderer, so its lines stack too. Laid side by side, 30 short lines would
// run far past the card and hand the fence a MaxX of their sum.
func TestFenceInACardStacksItsLines(t *testing.T) {
	var b strings.Builder
	b.WriteString("```\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "line %02d\n", i)
	}
	b.WriteString("```\n")
	doc := markdownui.Parse(b.String())

	var geom previewcard.Geometry
	model := previewcard.ViewModel{
		Body: doc, Width: 320, Height: 800, MaxHeight: 800,
		Density: previewcard.CardDensity, Images: previewcard.CardImages,
		Surface: previewcard.GridSurface, Geometry: &geom, CodeNoWrap: true,
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(320).Children(func() { previewcard.Render(c, model) })
	}, 400, 880)
	for range 4 {
		tester.Frame()
	}

	if len(geom.CodeScrolls) != 1 {
		t.Fatalf("the card kept %d fence scroll states, want one", len(geom.CodeScrolls))
	}
	var fence *ui.ScrollState
	for _, state := range geom.CodeScrolls {
		fence = state
	}
	if fence.MaxX != 0 {
		t.Fatalf("30 short lines asked the card's fence for %v DIPs of sideways scroll", fence.MaxX)
	}
}
