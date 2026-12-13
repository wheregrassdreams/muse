package tabstriplegacy

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// dragTester draws a note above the strip, as the tree shows one, so a drag can
// cross the pills without coming from them.
func dragTester(model ViewModel, width, height int) *ui.Tester {
	return ui.NewTesterWith(func() {
		c := ui.Current()
		// TODO(mygo 1.0): .Background(theme.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Paper(c.Theme().Dark))).Children(func() {
			note := ui.Box().Style(s.Width(90), s.Height(22)).Label("note")
			dnd.Carries(note, dnd.Item{Kind: dnd.Note, ID: "notes/a.md", Label: "a"}, "tree")
			Render(model, func(Action) {})
		})
	}, float32(width), float32(height), ui.TesterOptions{})
}

// TestANoteOverTheStripLightsNoPill: a drag is a move, not a hover. The strip
// shows it would take the note with its own fill, while the pill under the
// pointer keeps its resting fill; once the hand lets go the hover comes back.
func TestANoteOverTheStripLightsNoPill(t *testing.T) {
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true,
		Tabs: []Tab{{ID: "a", Title: "Alpha", Active: true}, {ID: "b", Title: "Beta"}, {ID: "c", Title: "Gamma"}},
	}
	tester := dragTester(model, 700, 120)
	tester.Frame()
	note, ok := tester.Find("note")
	if !ok {
		t.Fatalf("the note to drag is missing; texts=%v", tester.Texts())
	}
	beta, ok := tester.Find("Beta")
	if !ok {
		t.Fatalf("the pill to cross is missing; texts=%v", tester.Texts())
	}
	// Inside the pill, above the label: only its own fill paints there.
	pill := func() color.RGBA { return tester.Image().RGBAAt(int(beta.X+20), int(beta.Y+6)) }
	// The bar's spare width, past the last control.
	bar := func() color.RGBA { return tester.Image().RGBAAt(690, 44) }
	rest, restBar := pill(), bar()

	tester.MoveTo(ui.Point{X: beta.X + 20, Y: beta.Y + 22})
	tester.Frame()
	hovered := pill()
	if hovered == rest {
		t.Fatalf("a hovered pill paints its resting fill %v", rest)
	}
	tester.MoveTo(ui.Point{X: 400, Y: 110})
	tester.Frame()
	if got := pill(); got != rest {
		t.Fatalf("the pill rests at %v, want %v", got, rest)
	}

	// Take the note by its corner, so its copy hangs below the pointer and the
	// pill's top, where the fill is read, stays the pill's own.
	dragOver(tester, note.X+4, note.Y+4, beta.X+20, beta.Y+22)
	tester.Frame()
	// The strip's drop fill shows through a pill that paints none of its own:
	// the pill's fill would be the darker hover, not the bar's wash.
	if got, want := pill(), bar(); got != want {
		t.Fatalf("the pill a drag crosses paints %v, want the strip's drop %v", got, want)
	}
	if got := bar(); got == restBar {
		t.Fatalf("the strip shows no drop for the note over it: bar %v", got)
	}

	tester.Release(ui.Point{X: beta.X + 20, Y: beta.Y + 22})
	tester.Frame()
	tester.MoveTo(ui.Point{X: beta.X + 20, Y: beta.Y + 22})
	tester.Frame()
	if got := pill(); got != hovered {
		t.Fatalf("the pill hovers again at %v, want %v", got, hovered)
	}
}

// TestAReorderedTabStillShowsItsGap: a pill out of the flow keeps the strip's
// own mark of where it would land — the gap, not a hover on the pill it
// crosses.
func TestAReorderedTabStillShowsItsGap(t *testing.T) {
	model := ViewModel{
		Mode: Card, Style: Floating, ShowHome: true, Drag: &DragState{},
		Tabs: []Tab{{ID: "a", Title: "Alpha", Active: true}, {ID: "b", Title: "Beta"}, {ID: "c", Title: "Gamma"}},
	}
	tester := dragTester(model, 700, 120)
	tester.Frame()
	alpha, _ := tester.Find("Alpha")
	gamma, _ := tester.Find("Gamma")
	// The gap is the strip's own fill where the pill would land, over the
	// window's paper: the bar itself is transparent at rest.
	gap := rgba(theme.SidebarSelected(false).Alpha(0.55).Over(theme.Paper(false)))
	gapPixels := func() int {
		img := tester.Image()
		count := 0
		for y := 8; y < 36; y++ {
			for x := 0; x < 700; x++ {
				got := img.RGBAAt(x, y)
				if near(got, gap) {
					count++
				}
			}
		}
		return count
	}
	if before := gapPixels(); before != 0 {
		t.Fatalf("the strip paints a gap at rest: %d pixels", before)
	}
	dragOver(tester, alpha.X+alpha.W/2, alpha.Y+alpha.H/2, gamma.X+8, gamma.Y+gamma.H/2)
	tester.Frame()
	if got := gapPixels(); got == 0 {
		t.Fatalf("the strip paints no gap while a pill is out of the flow, want %v", gap)
	}
	tester.Release(ui.Point{X: gamma.X + 8, Y: gamma.Y + gamma.H/2})
	tester.Frame()
}

// dragOver presses at from, moves in steps to to and stays pressed there: a
// press that moved is a drag, and the steps let the strip judge each place.
func dragOver(tester *ui.Tester, fromX, fromY, toX, toY float32) {
	tester.Press(ui.Point{X: fromX, Y: fromY}, 0)
	for step := 1; step <= 4; step++ {
		f := float32(step) / 4
		tester.MoveTo(ui.Point{X: fromX + (toX-fromX)*f, Y: fromY + (toY-fromY)*f})
	}
}

// rgba is a color as the window paints it.
func rgba(c s.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// near reports whether got is want within the rounding of a blended color.
func near(got, want color.RGBA) bool {
	return abs(int(got.R)-int(want.R)) <= 2 && abs(int(got.G)-int(want.G)) <= 2 && abs(int(got.B)-int(want.B)) <= 2
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
