package editor

import (
	"strings"
	"testing"

	"github.com/wheregrassdreams/muse-editor/text/helix"
)

func placeTestSource() string {
	return "# Top\n\nIntro paragraph that stays visible while another section folds.\n\n" +
		"## Child\n\nChild paragraph.\n\n### Grandchild\n\nGrandchild paragraph.\n\n" +
		"# Next\n\n```go\n" + strings.Repeat("wide ", 80) + "\n```\n"
}

func TestPlaceCapturesAndRestoresSelectionFoldsAndHorizontalScroll(t *testing.T) {
	h := newHarness(t, placeTestSource())
	h.e.opts.MaxWidth = 430
	h.e.invalidate()
	h.frame()

	child := headingAtSource(t, h.e, "## Child")
	h.e.toggleFold(child)
	h.frame()
	var code *leaf
	for _, l := range h.e.leaves {
		if l.kind == kCode {
			code = l
			break
		}
	}
	if code == nil {
		t.Fatal("fixture has no code block")
	}
	h.e.layoutIfNeeded()
	if !h.e.setBlockHorizontal(code, 42) {
		t.Fatal("code block did not scroll horizontally")
	}
	h.frame()

	intro := strings.Index(h.e.Source(), "Intro paragraph")
	h.e.Select(intro, intro+5)
	h.frame()
	place := h.e.Place()
	if place.Selection.Start != intro || place.Selection.End != intro+5 {
		t.Fatalf("place selection = %+v, want intro...intro+5", place.Selection)
	}
	if len(place.Folds) != 1 || place.Folds[0].Start != child.lineStart {
		t.Fatalf("place folds = %+v, want the Child section", place.Folds)
	}
	if len(place.Horizontal) != 1 || place.Horizontal[0].Offset != code.lineStart || place.Horizontal[0].X == 0 {
		t.Fatalf("place horizontal = %+v, want the code block at %d", place.Horizontal, code.lineStart)
	}

	// Reset every part of the view the place should bring back.
	h.e.resetFolds()
	if !h.e.setBlockHorizontal(code, 0) {
		t.Fatal("code block did not scroll back")
	}
	h.e.Select(0, 0)
	h.frame()

	if !h.e.RestorePlace(place) {
		t.Fatal("RestorePlace refused a laid-out document")
	}
	h.frame()
	got := h.e.Place()
	if got.Selection != place.Selection {
		t.Fatalf("restored selection = %+v, want %+v", got.Selection, place.Selection)
	}
	if len(got.Folds) != 1 || got.Folds[0].Start != place.Folds[0].Start {
		t.Fatalf("restored folds = %+v, want %+v", got.Folds, place.Folds)
	}
	if len(got.Horizontal) != 1 || got.Horizontal[0].Offset != place.Horizontal[0].Offset || got.Horizontal[0].X != place.Horizontal[0].X {
		t.Fatalf("restored horizontal = %+v, want %+v", got.Horizontal, place.Horizontal)
	}
}

func TestPlaceRestoresVisualModeAndSelection(t *testing.T) {
	h := newHarness(t, "alpha beta gamma delta\n")
	h.e.SetKeymap("vim")
	h.e.Select(6, 15)
	h.e.modalSetMode(helix.ModeVisual)
	h.frame()
	place := h.e.Place()
	if place.Mode != "visual" || place.Selection.Start != 6 || place.Selection.End != 15 {
		t.Fatalf("place = %+v, want a visual selection", place)
	}

	h.e.modalSetMode(helix.ModeNormal)
	h.e.Select(0, 0)
	h.frame()
	if !h.e.RestorePlace(place) {
		t.Fatal("RestorePlace refused a laid-out document")
	}
	if got := h.e.Place(); got.Mode != "visual" || got.Selection != place.Selection {
		t.Fatalf("restored place = %+v, want %+v", got, place)
	}
	if h.e.vimController().Mode() != helix.ModeVisual {
		t.Fatalf("restored mode = %q, want Visual", h.e.vimController().Mode())
	}
}

func TestPlaceRestoreClampsAShrunkenDocument(t *testing.T) {
	h := newHarness(t, strings.Repeat("alpha beta gamma delta\n", 400))
	h.e.opts.MaxWidth = 430
	h.frame()
	place := Place{
		Caret: 1 << 20, Selection: TextRange{Start: 12, End: 1 << 20}, Scroll: 4000,
		Horizontal: []BlockScroll{{Offset: 0, X: 900}},
		Folds:      []TextRange{{Start: 2, End: 99}},
	}
	if !h.e.RestorePlace(place) {
		t.Fatal("RestorePlace refused a laid-out document")
	}
	got := h.e.Place()
	if got.Caret != len(h.e.Source()) || got.Selection.End != len(h.e.Source()) {
		t.Fatalf("caret/selection not clamped: %+v (length %d)", got, len(h.e.Source()))
	}
	if got.Scroll < 0 || got.Scroll > h.e.scroll.MaxY+1 {
		t.Fatalf("scroll not clamped: %v max %v", got.Scroll, h.e.scroll.MaxY)
	}
	if len(got.Folds) != 0 {
		t.Fatalf("fold whose heading vanished survived: %+v", got.Folds)
	}
}

func TestPlaceRestoreDoesNotRevealOrPageJumpLater(t *testing.T) {
	source := strings.Repeat("line that fills the view\n", 160)
	h := newHarness(t, source)
	h.e.opts.MaxWidth = 430
	h.frame()
	place := Place{Caret: 50, Selection: TextRange{Start: 40, End: 50}, Scroll: 300}
	if !h.e.RestorePlace(place) {
		t.Fatal("RestorePlace refused a laid-out document")
	}
	h.frame()
	for i := 0; i < 3; i++ {
		h.frame()
		if got := h.e.Place(); got.Caret != 50 || got.Scroll != 300 {
			t.Fatalf("later frame moved the restored place: %+v", got)
		}
	}
}
