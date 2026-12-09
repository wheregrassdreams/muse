package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/blockactions"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// TestCodeFenceLanguageIsANamedChip: the language word is no longer a paint
// overlay with a generous hit box. It is a real element of the block-action
// family at the block's top-right: 24 DIP high, a name, a tooltip, a Tab stop,
// and the paper plate — and it still toggles the fence's source.
func TestCodeFenceLanguageIsANamedChip(t *testing.T) {
	h := newHarness(t, "```go\nfmt.Println(1)\n```\n")
	h.frame()
	h.frame()
	l := plainCodeLeaf(h)
	if l == nil {
		t.Fatal("the source made no code fence")
	}
	name := "go · " + i18n.EditorSourceAction()
	rect, ok := h.tt.Find(name)
	if !ok {
		t.Fatalf("the language chip is missing by name %q; labels=%v", name, h.tt.Texts())
	}
	info, ok := h.tt.Access(name)
	if !ok {
		t.Fatalf("the language chip has no accessible name; labels=%v", h.tt.Texts())
	}
	if !info.Focusable {
		t.Fatal("the language chip is not a Tab stop")
	}
	if info.Description != name {
		t.Fatalf("language chip tooltip = %q, want %q", info.Description, name)
	}
	if rect.H != actionbutton.DefaultSize {
		t.Fatalf("language chip height = %v, want %v", rect.H, actionbutton.DefaultSize)
	}
	want := ui.Rect{
		X: h.e.elemRect.X + l.x + l.w - blockactions.DefaultPadding - rect.W,
		Y: h.e.elemRect.Y - h.e.scroll.Y + l.y + blockactions.DefaultPadding,
		W: rect.W, H: actionbutton.DefaultSize,
	}
	if !rectNear(rect, want) {
		t.Fatalf("language chip = %+v, want the block's top-right anchor %+v", rect, want)
	}
	// The chip's visible text is the language itself (§24c: a language is a
	// noun), not an icon.
	if !h.tt.HasText("go") {
		t.Fatalf("the chip does not show the language; texts=%v", h.tt.Texts())
	}
	// It sits in a panel on the page, so it wears the paper plate: the page's
	// paper at 72 % over the panel, not the over-media plate a picture uses.
	fill := rgbaAt(h.tt.Image(), int(rect.X)+2, int(rect.Y+rect.H/2))
	wantFill := theme.Paper(false).Alpha(actionbutton.FillOpacity).Over(h.e.lk.panel)
	if fill != wantFill {
		t.Fatalf("language chip fill = %+v, want the paper plate %+v", fill, wantFill)
	}
	caret := h.e.Caret()
	h.tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	h.frame()
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the chip moved the caret from %d to %d", caret, h.e.Caret())
	}
	l = plainCodeLeaf(h)
	if l == nil || l.view == nil || !strings.Contains(l.view.disp.text, "```") {
		t.Fatal("the language chip did not show the fence's source")
	}
	// The same chip closes it again.
	rect, ok = h.tt.Find(name)
	if !ok {
		t.Fatalf("the language chip is missing in the source view; labels=%v", h.tt.Texts())
	}
	h.tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	h.frame()
	h.frame()
	l = plainCodeLeaf(h)
	if l == nil || l.view == nil || strings.Contains(l.view.disp.text, "```") {
		t.Fatal("the language chip did not bring the code back")
	}
}
