package vaulthome

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
)

// The regression gates of the stress harness: the page must not build the
// cards the window cannot show. The ceilings leave room for a slower
// machine; they are here so that a change which rebuilds every card fails
// here rather than in a scroll.

// gatePage is a page rendered by a tester, its scroll and grid kept between
// frames.
type gatePage struct {
	tester *ui.Tester
	scroll ui.ScrollState
	grid   GridState
	model  ViewModel
}

func newGatePage(w, h, notes int, long bool) *gatePage {
	p := &gatePage{}
	cards := perfCards(notes)
	if long {
		src := longNoteSource()
		for i := range cards {
			cards[i].Doc = markdownui.Parse(src)
		}
	}
	p.model = ViewModel{
		Title: "All notes", Mode: Grid, Cards: cards,
		Scroll: &p.scroll, Grid: &p.grid, ScrollEdge: true,
	}
	p.tester = ui.NewTester(func(c *ui.Context) { Render(c, p.model, nil) }, w, h)
	return p
}

// settleGate lays the page out and lets its cards reach their places: the
// first frames give the grid its width and slide a card whose column changed.
func settleGate(p *gatePage) {
	for i := 0; i < 3; i++ {
		p.tester.Advance(300 * time.Millisecond)
		p.tester.Frame()
	}
}

func longNoteSource() string {
	var b strings.Builder
	b.WriteString("# A long note\n\n")
	for i := 0; i < 40; i++ {
		b.WriteString("A paragraph long enough to wrap across a line or two of the preview body, which is the point of a preview.\n\n")
	}
	return b.String()
}

// countText counts the texts equal to s in the last frame.
func countText(p *gatePage, s string) int {
	n := 0
	for _, text := range p.tester.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

// TestGridBuildsOnlyCardsNearTheWindow checks that a collection of forty
// notes builds the handful the window can show, not all forty, and that the
// page still reaches its last card when scrolled: the cards that are not
// built keep their room.
func TestGridBuildsOnlyCardsNearTheWindow(t *testing.T) {
	const notes = 40
	p := newGatePage(900, 680, notes, false)
	settleGate(p)
	built := countText(p, "Projects/Atlas")
	if built == 0 {
		t.Fatal("no card was built")
	}
	if built >= notes {
		t.Fatalf("built %d of %d cards on a 900x680 window: nothing was culled", built, notes)
	}
	if p.scroll.MaxY <= 0 {
		t.Fatalf("the page has nowhere to scroll: max y=%v", p.scroll.MaxY)
	}
	p.scroll.Y = p.scroll.MaxY
	settleGate(p)
	if foot := countText(p, "Projects/Atlas"); foot == 0 {
		t.Fatal("no card at the foot of the page")
	}
	last := 0
	for i := notes; i > notes-4; i-- {
		if p.tester.HasText("Note " + itoa(i)) {
			last++
		}
	}
	if last == 0 {
		t.Fatalf("the foot of the page does not show its last cards: %q", firstTexts(p.tester.Texts(), 8))
	}
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func firstTexts(texts []string, n int) []string {
	if len(texts) < n {
		return texts
	}
	return texts[:n]
}
