package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestCanvasPaperIsTheSheetTheCanvasDraws: the rect the home card transition
// expands into is the paper the shell actually paints, for every canvas style:
// the editor card's inset and radius, or the flush editor's whole width.
func TestCanvasPaperIsTheSheetTheCanvasDraws(t *testing.T) {
	content := ui.Rect{X: 248, W: 952, H: 800}

	card, radius := CanvasPaper(content, false, false)
	if want := (ui.Rect{X: 256, Y: 8, W: 936, H: 784}); card != want || radius != 10 {
		t.Fatalf("card paper = %+v radius %v, want %+v radius 10", card, radius, want)
	}
	cardOut, radius := CanvasPaper(content, false, true)
	if want := (ui.Rect{X: 256, Y: titleBandHeight(), W: 936, H: 800 - titleBandHeight() - 8}); cardOut != want || radius != 10 {
		t.Fatalf("card paper beside a chrome strip = %+v radius %v, want %+v radius 10", cardOut, radius, want)
	}
	flat, radius := CanvasPaper(content, true, false)
	if flat != content || radius != 0 {
		t.Fatalf("flat paper = %+v radius %v, want the content %+v flush", flat, radius, content)
	}
	flatOut, radius := CanvasPaper(content, true, true)
	if want := (ui.Rect{X: 248, Y: 44, W: 952, H: 756}); flatOut != want || radius != 0 {
		t.Fatalf("paper under a chrome strip = %+v radius %v, want %+v flush", flatOut, radius, want)
	}
}

// TestCanvasPaperStaysInsideTheContentPane: a window too narrow for the card's
// insets, or too short for the strip, yields no page rather than a negative
// one. The transition reads that as "no geometry" and never starts.
func TestCanvasPaperStaysInsideTheContentPane(t *testing.T) {
	for _, content := range []ui.Rect{
		{W: 4, H: 4}, {W: 4, H: 400}, {W: 400, H: 4}, {W: 0, H: 0},
	} {
		paper, _ := CanvasPaper(content, false, false)
		if paper.W < 0 || paper.H < 0 {
			t.Fatalf("content %+v produced a negative paper %+v", content, paper)
		}
	}
}
