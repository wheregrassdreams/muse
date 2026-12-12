package vaulthome

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
)

// TestANoteOverTheOverviewLightsNoCard: a card's hover is its outline, and a
// drag is a move, not a hover: the card under a note being dragged keeps its
// resting outline, and takes the hover again once the hand lets go.
func TestANoteOverTheOverviewLightsNoCard(t *testing.T) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	var scroll ui.ScrollState
	model := ViewModel{Title: "All", Mode: List, Scroll: &scroll,
		Cards: []Card{{Path: "a.md", Title: "Alpha"}, {Path: "b.md", Title: "Beta"}}}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// A note of the tree, to carry across the page.
			note := ui.Box().Style(s.Width(80), s.Height(20)).Label("note")
			dnd.Carries(note, dnd.Item{Kind: dnd.Note, ID: "notes/a.md"}, "tree")
			Render(model, nil)
		})
	}, 700, 500)
	tester.Frame()
	note, ok := tester.Find("note")
	if !ok {
		t.Fatalf("the note to drag is missing; texts=%v", tester.Texts())
	}
	beta, ok := tester.Find("Beta")
	if !ok {
		t.Fatalf("the card to cross is missing; texts=%v", tester.Texts())
	}
	// The card's outline: a hairline on its own box, at its middle, which no
	// copy of a drag hangs over.
	outline := func() color.RGBA {
		return tester.Image().RGBAAt(int(beta.X), int(beta.Y+beta.H/2))
	}
	rest := outline()

	tester.Move(beta.X+80, beta.Y+beta.H/2)
	tester.Frame()
	hover := outline()
	if hover == rest {
		t.Fatalf("a hovered card keeps its resting outline %v", rest)
	}
	tester.Move(600, 460)
	tester.Frame()
	if got := outline(); got != rest {
		t.Fatalf("the card rests at %v, want %v", got, rest)
	}

	tester.Press(note.X+4, note.Y+4)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.Move(note.X+4+(beta.X+80-(note.X+4))*f, note.Y+4+(beta.Y+beta.H/2-(note.Y+4))*f)
	}
	tester.Frame()
	if got := outline(); got != rest {
		t.Fatalf("the card a drag crosses has outline %v, want its resting %v", got, rest)
	}

	tester.Release(beta.X+80, beta.Y+beta.H/2)
	tester.Frame()
	tester.Move(beta.X+80, beta.Y+beta.H/2)
	tester.Frame()
	if got := outline(); got != hover {
		t.Fatalf("the card hovers again at %v, want %v", got, hover)
	}
}
