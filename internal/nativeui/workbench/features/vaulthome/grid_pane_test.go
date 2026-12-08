package vaulthome

import (
	"testing"

	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/markdown"
)

// TestGridWithoutAHostWidthNeverFillsThePane: with a grid state but no width
// from its host yet, the overview leaves the page empty for the frame that has
// no width instead of laying the cards out at their parent's width — the
// fallback that drew one card across the content pane. The next frame measures
// the grid box and every card is a column again.
func TestGridWithoutAHostWidthNeverFillsThePane(t *testing.T) {
	doc := markdownui.Parse("# Alpha\n\nbody line")
	cards := []Card{
		{Path: "a.md", Title: "Card Alpha", Doc: doc},
		{Path: "b.md", Title: "Card Beta", Doc: doc},
		{Path: "c.md", Title: "Card Gamma", Doc: doc},
	}
	var state GridState
	var widths []float32
	const pane = float32(1200 - 264)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Width(264).FillHeight()
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				Render(c, ViewModel{Title: "全部笔记", Grid: &state, Cards: cards}, nil)
				widths = append(widths, state.CardWidth())
			})
		})
	}, 1200, 800)
	tt.Frame()
	if len(widths) < 2 {
		t.Fatalf("the grid built %d frames", len(widths))
	}
	for i, width := range widths {
		if width > pane/2 {
			t.Fatalf("build %d gave a card %.1f DIP in a %.1f DIP pane", i, width, pane)
		}
	}
	if got := widths[len(widths)-1]; got <= 0 {
		t.Fatalf("the measured frame gave the cards no width")
	}
	if _, ok := tt.Find("Card Alpha"); !ok {
		t.Fatalf("the measured frame drew no cards; texts=%q", tt.Texts())
	}
}
