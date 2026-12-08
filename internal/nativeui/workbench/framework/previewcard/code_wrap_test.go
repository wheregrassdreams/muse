package previewcard

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
)

// TestCardGivesEachUnwrappedFenceItsOwnScrollState: the code-wrap preference
// reaches the renderer through the card, and each fence keeps a state the card
// owns, so its fade can follow where that fence was scrolled.
func TestCardGivesEachUnwrappedFenceItsOwnScrollState(t *testing.T) {
	doc := markdownui.Parse("```\n" + strings.Repeat("M", 400) + "\n```\n\n```\n" + strings.Repeat("W", 400) + "\n```\n")
	var geom Geometry
	model := ViewModel{
		Body: doc, Width: 240, MaxHeight: 200, Density: CardDensity,
		Images: CardImages, Surface: GridSurface, Geometry: &geom, CodeNoWrap: true,
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(240).Children(func() { Render(c, model) })
	}, 320, 500)
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if len(geom.CodeScrolls) != 2 {
		t.Fatalf("the card kept %d fence scroll states, want one per fence: %+v", len(geom.CodeScrolls), geom.CodeScrolls)
	}
	for start, state := range geom.CodeScrolls {
		if state.MaxX <= 0 {
			t.Fatalf("the fence at %d did not scroll sideways: max=%v", start, state.MaxX)
		}
	}
}
