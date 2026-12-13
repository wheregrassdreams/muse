package markdown_test

import (
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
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

	// A card's metrics: a narrow content box with its own height, drawn with
	// the preview's unwrapped-code policy.
	metrics := markdownui.PreviewMetrics{ContentWidth: 220, Height: 260, Scale: 1}
	states := map[int]*ui.ScrollState{}
	opts := markdownui.Options{
		BodyFontSize: 10, Padding: 10, ContentWidth: 220,
		Preview: &metrics, CodeNoWrap: true,
		CodeScroll: func(start int) *ui.ScrollState {
			state := states[start]
			if state == nil {
				state = ui.NewScrollState()
				states[start] = state
			}
			return state
		},
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(240)).Children(func() { markdownui.View(doc, opts) })
	}, 400, 880)
	for range 4 {
		tester.Frame()
	}

	if len(states) != 1 {
		t.Fatalf("the card kept %d fence scroll states, want one", len(states))
	}
	var fence *ui.ScrollState
	for _, state := range states {
		fence = state
	}
	if fence.MaxX() != 0 {
		t.Fatalf("30 short lines asked the card's fence for %v DIPs of sideways scroll", fence.MaxX())
	}
}
