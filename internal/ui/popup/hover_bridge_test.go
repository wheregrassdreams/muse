package popup

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

type hoverRecorder struct {
	target string
	anchor Anchor
}

func (h *hoverRecorder) Hover(t string, a Anchor) { h.target, h.anchor = t, a }

func TestHoverBridgeTranslatesRangeAndPoint(t *testing.T) {
	rec := &hoverRecorder{}
	invalidated := 0
	b := &HoverBridge{
		Note:       func() string { return "note.md" },
		OffsetAt:   func(x, y float32) int { return int(x + y) },
		Host:       func() HoverHost { return rec },
		Invalidate: func() { invalidated++ },
	}
	b.HoverRange(" Target ", 4, 9)
	if rec.target != "Target" || rec.anchor != (Anchor{Note: "note.md", From: 4, To: 9}) || invalidated != 1 {
		t.Fatalf("range = %+v target=%q invalidated=%d", rec.anchor, rec.target, invalidated)
	}
	b.HoverPoint("Target", 10, 5)
	if rec.anchor.From != 15 || rec.anchor.To != 15 {
		t.Fatalf("point anchor = %+v", rec.anchor)
	}
	b.HoverRange("", 0, 0)
	if rec.target != "" || rec.anchor.Valid() {
		t.Fatalf("empty hover = %q %+v", rec.target, rec.anchor)
	}
}

func TestHoverBridgeNilSafe(t *testing.T) {
	var b *HoverBridge
	b.HoverRange("x", 0, 1)
	b.HoverPoint("x", 0, 0)
}

func TestAnchorResolverGatesAndResolves(t *testing.T) {
	enabled := true
	r := &AnchorResolver{
		Note:    func() string { return "note.md" },
		Enabled: func() bool { return enabled },
		RangeRect: func(from, to int) (ui.Rect, bool) {
			return ui.Rect{X: float32(from), W: float32(to)}, from == 1 && to == 3
		},
	}
	anchor := Anchor{Note: "note.md", From: 1, To: 3}
	rect, ok := r.Resolve(anchor)
	if !ok || rect != (ui.Rect{X: 1, W: 3}) {
		t.Fatalf("resolve = %+v ok=%v", rect, ok)
	}
	if _, ok := r.Resolve(Anchor{Note: "other.md", From: 1, To: 3}); ok {
		t.Fatal("resolved another document's anchor")
	}
	enabled = false
	if _, ok := r.Resolve(anchor); ok {
		t.Fatal("resolved while disabled")
	}
	if _, ok := (*AnchorResolver)(nil).Resolve(anchor); ok {
		t.Fatal("nil resolver resolved")
	}
}
