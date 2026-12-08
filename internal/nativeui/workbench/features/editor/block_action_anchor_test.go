package editor

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/blockactions"
)

// checkBlockAction pins the one rank and the one anchor every block action
// wears: a 24 DIP square (a text chip is 24 high) whose top-right corner is the
// block's own top-right inset 8, with a name, a tooltip and a Tab stop.
func checkBlockAction(t *testing.T, h *harness, label string, docBox ui.Rect) ui.Rect {
	t.Helper()
	box := ui.Rect{
		X: h.e.elemRect.X + docBox.X,
		Y: h.e.elemRect.Y - h.e.scroll.Y + docBox.Y,
		W: docBox.W, H: docBox.H,
	}
	r, ok := h.tt.Find(label)
	if !ok {
		t.Fatalf("%s: the action is missing; labels=%v", label, h.tt.Texts())
	}
	if r.H != actionbutton.DefaultSize {
		t.Fatalf("%s: height = %v, want the rank's %v", label, r.H, actionbutton.DefaultSize)
	}
	if r.X+r.W != box.X+box.W-blockactions.DefaultPadding || r.Y != box.Y+blockactions.DefaultPadding {
		t.Fatalf("%s: action = %+v, want the block's top-right inset %v (block %+v)",
			label, r, blockactions.DefaultPadding, box)
	}
	info, ok := h.tt.Access(label)
	if !ok {
		t.Fatalf("%s: no accessible name", label)
	}
	if !info.Focusable {
		t.Fatalf("%s: not a Tab stop", label)
	}
	if info.Description != label {
		t.Fatalf("%s: tooltip = %q, want the name", label, info.Description)
	}
	if info.Role != ui.RoleButton {
		t.Fatalf("%s: role = %v, want a button", label, info.Role)
	}
	return r
}

func TestEveryBlockActionIsOneRank(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		h := newHarness(t, "before\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n")
		h.caretAt(len(h.e.Source()))
		var tbl *leaf
		for _, l := range h.e.leaves {
			if l.kind == kTable {
				tbl = l
			}
		}
		h.tt.Move(tbl.x+40, tbl.y+20-h.e.scroll.Y)
		h.frame()
		checkBlockAction(t, h, i18n.EditorSourceAction(), h.e.tableSourceBounds(tbl))
	})
	t.Run("code", func(t *testing.T) {
		h := newHarness(t, "```go\nx := 1\n```\n")
		l := plainCodeLeaf(h)
		h.frame()
		checkBlockAction(t, h, "go · "+i18n.EditorSourceAction(), ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h})
	})
	t.Run("mermaid", func(t *testing.T) {
		h := newHarness(t, "```mermaid\ngraph TD\n A --> B\n```\n")
		l := mermaidLeaf(h)
		h.frame()
		checkBlockAction(t, h, "mermaid · "+i18n.EditorSourceAction(), ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h})
	})
	t.Run("math", func(t *testing.T) {
		h := newHarness(t, "before\n\n$$\nx^2 + 1\n$$\n")
		h.caretAt(len(h.e.Source()))
		l := mathLeaf(h)
		h.tt.Move(l.x+40, l.y+l.h/2-h.e.scroll.Y)
		h.frame()
		checkBlockAction(t, h, i18n.EditorSourceAction(), ui.Rect{X: l.x, Y: l.y, W: l.w, H: l.h})
	})
	t.Run("image", func(t *testing.T) {
		h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, color.RGBA{R: 90, G: 120, B: 150, A: 255}))
		hoverPicture(h, hit)
		// The picture's first action is nearest the corner; its source sits
		// one step (24 + 4) to the left, both on the same row.
		preview := checkBlockAction(t, h, i18n.ImagePreviewTitle(), hit.box)
		source, ok := h.tt.Find(i18n.EditorSourceAction())
		if !ok {
			t.Fatalf("the picture's source action is missing; labels=%v", h.tt.Texts())
		}
		if source.X+source.W != preview.X-blockactions.Gap || source.Y != preview.Y {
			t.Fatalf("source action = %+v, want it one gap left of %+v", source, preview)
		}
	})
}
