package textlayout

import (
	"math"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fastLaneCorpus is the text the fast lane must be indistinguishable from the
// smart path on: ordinary prose, source-preserved lines, styled runs and
// inline objects. Widths cover the editor's column and narrower ones, where
// Knuth-Plass and native wrapping tend to choose different breaks.
func fastLaneCorpus() []string {
	words := strings.Fields("the quick brown fox jumps over a lazy dog and keeps running through the meadow while every good boy deserves fudge because architecture overview describes the larger system small change should update only affected view long notes remain comfortable to work with markdown document editor preview rendering formula inline display source inspect editing commands braces operators numbers colors review checklist flowchart labels arrows legible current page width wrap cleanly breathing room above below byte for intact syntax appears")
	var joined strings.Builder
	for i, w := range words {
		if i > 0 {
			joined.WriteByte(' ')
		}
		joined.WriteString(w)
	}
	return []string{
		"Paragraph 00000: A large Markdown document should keep layout work bounded while scrolling through many independent blocks. The quick brown fox jumps over the lazy dog.",
		"This note records the rendering choices for Atlas. The architecture overview's architecture section describes the larger system; this page focuses on how a note becomes a readable preview.",
		"The editor keeps Markdown editable while drawing the result directly in the\ndocument. A small change should update only the affected view, so long notes\nremain comfortable to work with.",
		"Every good boy deserves fudge, and the quick brown fox jumps over the lazy dog while the band plays on, because the meadow is wide and the afternoon is long.",
		joined.String(),
		joined.String() + ". " + joined.String() + ".",
		"One short line.",
		"word",
	}
}

// TestFastLaneMatchesSmartPath proves the fast lane ships nothing the smart
// path would lay out differently: every accepted paragraph is compared line by
// line and caret by caret with the path it replaced.
func TestFastLaneMatchesSmartPath(t *testing.T) {
	fonts := []ui.Font{
		{Family: "sans-serif", Size: 16, LineHeight: 1.7},
		{Family: "serif", Size: 18, LineHeight: 1.5},
	}
	spansets := [][]ui.Span{
		{{Text: ""}},
	}
	for _, text := range fastLaneCorpus() {
		spansets[0][0].Text = text
	}
	for _, text := range fastLaneCorpus() {
		for _, font := range fonts {
			for _, width := range []float32{320, 420, 620, 820} {
				spans := []ui.Span{{Text: text}}
				shape := ui.TextShape{Width: width}
				fast := Shape(spans, font, shape, true)
				disableFastLane = true
				smart := Shape(spans, font, shape, true)
				disableFastLane = false
				if !sameLayout(t, fast, smart) {
					t.Fatalf("fast lane changed %q at width %v (font %+v)", text[:min(40, len(text))], width, font)
				}
			}
		}
	}
	// Styled runs must keep their glyph geometry too.
	styled := []ui.Span{
		{Text: "A paragraph with "},
		{Text: "bold words", Style: s.FontWeight(700)},
		{Text: " and a "},
		{Text: "link inside it", Style: s.Of(s.Underline(true), s.TextColor(s.Hex("#526b82")))},
		{Text: ", then ordinary prose that wraps around the column so the line break matters."},
	}
	for _, width := range []float32{320, 620, 820} {
		shape := ui.TextShape{Width: width}
		fast := Shape(styled, fonts[0], shape, true)
		disableFastLane = true
		smart := Shape(styled, fonts[0], shape, true)
		disableFastLane = false
		if !sameLayout(t, fast, smart) {
			t.Fatalf("fast lane changed styled text at width %v", width)
		}
	}
}

func sameLayout(t *testing.T, a, b *Layout) bool {
	t.Helper()
	al, bl := a.Lines(), b.Lines()
	if len(al) != len(bl) {
		return false
	}
	for i := range al {
		if al[i].Start != bl[i].Start || al[i].End != bl[i].End {
			return false
		}
		if math.Abs(float64(al[i].Rect.Y-bl[i].Rect.Y)) > 0.01 {
			return false
		}
		for u := al[i].Start; u <= al[i].End; u++ {
			if math.Abs(float64(a.Caret(u).X-b.Caret(u).X)) > 0.01 {
				return false
			}
			if math.Abs(float64(a.Caret(u).Y-b.Caret(u).Y)) > 0.01 {
				return false
			}
		}
	}
	aw, ah := a.Size()
	bw, bh := b.Size()
	return math.Abs(float64(aw-bw)) <= 0.01 && math.Abs(float64(ah-bh)) <= 0.01
}

func TestFastLaneRejectsSplitSourceLines(t *testing.T) {
	// A source line wider than the column needs a second native break; the
	// smart path may balance it differently, so it must stay on the smart path.
	text := strings.Repeat("one long source line that has to wrap inside itself because it is much wider than the column ", 2)
	l := Shape([]ui.Span{{Text: text}}, ui.Font{Size: 16}, ui.TextShape{Width: 240}, true)
	if len(l.segments) == 0 {
		t.Fatal("a source line that wraps did not use the smart path")
	}
}

func TestFastLaneCJKStaysSmart(t *testing.T) {
	text := strings.Repeat("中文排版应当保留原始内容，智能选择断行位置，并使中英文 spacing 保持自然。", 3)
	l := Shape([]ui.Span{{Text: text}}, ui.Font{Size: 16}, ui.TextShape{Width: 320}, true)
	if len(l.segments) == 0 {
		t.Fatal("CJK text did not use the smart path")
	}
}

// BenchmarkLatinParagraph is the cost of one 160-character, two-line prose
// paragraph at the editor's column: the fast lane against the smart path it
// replaces. CPU time.
func BenchmarkLatinParagraph(b *testing.B) {
	text := "Paragraph 00000: A large Markdown document should keep layout work bounded while scrolling through many independent blocks. The quick brown fox jumps over the lazy dog."
	font := ui.Font{Family: "sans-serif", Size: 16, LineHeight: 1.7}
	shape := ui.TextShape{Width: 820}
	spans := []ui.Span{{Text: text}}
	b.Run("fast", func(b *testing.B) {
		for b.Loop() {
			Shape(spans, font, shape, true)
		}
	})
	b.Run("smart", func(b *testing.B) {
		disableFastLane = true
		defer func() { disableFastLane = false }()
		for b.Loop() {
			Shape(spans, font, shape, true)
		}
	})
}
