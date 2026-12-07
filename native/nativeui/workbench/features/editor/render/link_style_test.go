package render

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLinkUnderlineOffsetScalesWithTheType(t *testing.T) {
	if got := LinkUnderlineOffset(15); got != 1.5 {
		t.Fatalf("offset at 15 DIP = %.2f, want 1.5", got)
	}
	if got := LinkUnderlineOffset(20); got != 2 {
		t.Fatalf("offset at 20 DIP = %.2f, want 2", got)
	}
}

func TestResolveInlineStyleLinkRestAndHover(t *testing.T) {
	base := Style{
		Text: ui.RGB(20, 30, 40), Muted: ui.RGB(80, 90, 100),
		Link: ui.RGB(20, 60, 180), LinkHover: ui.RGB(100, 20, 180),
	}
	internal := ResolveInlineStyle(base, InlineStyle{Link: true}, 15)
	if internal.Color != base.Link || internal.Underline {
		t.Fatalf("internal link at rest = %+v, want link ink and no underline", internal)
	}
	external := ResolveInlineStyle(base, InlineStyle{Link: true, LinkExternal: true}, 15)
	if !external.Underline || external.UnderlineOffset != 1.5 || external.DecorationThickness != 1 {
		t.Fatalf("external link at rest = %+v, want a 1 DIP hairline 1.5 below the baseline", external)
	}
	if external.DecorationColor.A == 255 || external.DecorationColor.A == 0 {
		t.Fatalf("external rest underline alpha = %d, want a quiet hairline", external.DecorationColor.A)
	}
	hover := ResolveInlineStyle(base, InlineStyle{Link: true, LinkGlow: 1}, 15)
	if hover.Color != base.LinkHover || !hover.Underline || hover.DecorationColor.A != 255 {
		t.Fatalf("hovered internal link = %+v, want the lifted ink and its full underline", hover)
	}
	half := ResolveInlineStyle(base, InlineStyle{Link: true, LinkGlow: .5}, 15)
	if half.Color == base.Link || half.Color == base.LinkHover {
		t.Fatalf("mid-transition link = %+v, want a mix of rest and hover", half)
	}
}
