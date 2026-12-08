package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/blockactions"
)

func mathLeaf(h *harness) *leaf {
	for _, l := range h.e.leaves {
		if l.kind == kMath {
			return l
		}
	}
	return nil
}

// TestMathHasItsSourceRow: math declared CapSourceView and no control ever
// reached it. The block now carries the family's source mark at its own
// top-right — 24 DIP, inset 8, on the paper plate — and the row is the one
// documented gesture that opens the TeX.
func TestMathHasItsSourceRow(t *testing.T) {
	h := newHarness(t, "before\n\n$$\nx^2 + 1\n$$\n\nafter\n")
	l := mathLeaf(h)
	if l == nil {
		t.Fatal("the source made no math block")
	}
	h.tt.Move(l.x+40, l.y+l.h/2-h.e.scroll.Y)
	h.frame()
	h.frame()
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the math source action is missing; labels=%v", h.tt.Texts())
	}
	want := ui.Rect{
		X: h.e.elemRect.X + l.x + l.w - blockactions.DefaultPadding - actionbutton.DefaultSize,
		Y: h.e.elemRect.Y - h.e.scroll.Y + l.y + blockactions.DefaultPadding,
		W: actionbutton.DefaultSize, H: actionbutton.DefaultSize,
	}
	if !rectNear(action, want) {
		t.Fatalf("math source action = %+v, want the family anchor %+v", action, want)
	}
	info, ok := h.tt.Access(i18n.EditorSourceAction())
	if !ok || !info.Focusable {
		t.Fatalf("the math source action is not a named Tab stop: %+v", info)
	}
	if info.Description != i18n.EditorSourceAction() {
		t.Fatalf("math source tooltip = %q", info.Description)
	}

	caret := h.e.Caret()
	h.tt.ClickAt(action.X+action.W/2, action.Y+action.H/2)
	h.frame()
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the source action moved the caret: %d -> %d", caret, h.e.Caret())
	}
	l = mathLeaf(h)
	if l == nil || l.view == nil || !strings.Contains(l.view.disp.text, "x^2") {
		t.Fatalf("the source action did not show the TeX: %+v", l)
	}
	if !h.e.sourceOpen(l) {
		t.Fatal("the math block did not enter its source state")
	}
	// The same row puts the typeset formula back.
	action, ok = h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the source view has no source action; labels=%v", h.tt.Texts())
	}
	h.tt.ClickAt(action.X+action.W/2, action.Y+action.H/2)
	h.frame()
	h.frame()
	l = mathLeaf(h)
	if l == nil || l.view == nil || l.view.block == nil {
		t.Fatal("the source action did not bring the typeset formula back")
	}
	if h.e.sourceOpen(l) {
		t.Fatal("the math block still reports its source open")
	}
}

// TestMathRowLeavesWithThePointer: the row is the reveal rule's, not a
// permanent mark: with the caret off the block and the pointer away,
// nothing of the family floats over the formula.
func TestMathRowLeavesWithThePointer(t *testing.T) {
	h := newHarness(t, "before\n\n$$\nx^2 + 1\n$$\n\nafter\n")
	h.caretAt(0)
	l := mathLeaf(h)
	h.tt.Move(l.x+40, l.y+l.h/2-h.e.scroll.Y)
	h.frame()
	if _, ok := h.tt.Find(i18n.EditorSourceAction()); !ok {
		t.Fatal("the row is missing while the pointer is on the block")
	}
	h.tt.Move(5, float32(h.tt.Image().Bounds().Dy())-5)
	h.frame()
	if _, ok := h.tt.Find(i18n.EditorSourceAction()); ok {
		t.Fatal("the row stayed after the pointer left the block")
	}
}
