package text_test

import (
	"testing"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

func TestExtendedGraphemeBoundaries(t *testing.T) {
	const source = "a\u0301👨‍👩‍👧‍👦🇺🇸b"
	view := text.MustBuffer(source).View()
	index := view.Graphemes()
	if got, want := index.Count(text.Range{From: 0, To: text.Offset(view.Len())}), 4; got != want {
		t.Fatalf("grapheme count=%d want=%d", got, want)
	}
	var boundaries []text.Offset
	for pos := text.Offset(0); pos < text.Offset(view.Len()); pos = index.Next(pos) {
		boundaries = append(boundaries, pos)
	}
	boundaries = append(boundaries, text.Offset(view.Len()))
	want := []text.Offset{0, 3, 28, 36, 37}
	if len(boundaries) != len(want) {
		t.Fatalf("boundaries=%v want=%v", boundaries, want)
	}
	for i := range want {
		if boundaries[i] != want[i] {
			t.Fatalf("boundaries=%v want=%v", boundaries, want)
		}
		if !index.IsBoundary(boundaries[i]) {
			t.Fatalf("expected boundary %d was rejected", boundaries[i])
		}
	}
	for _, offset := range []text.Offset{1, 2, 4, 7, 10, 14, 18, 21, 25, 29, 32, 33, 34, 35} {
		if index.IsBoundary(offset) {
			t.Fatalf("interior byte offset %d was accepted as grapheme boundary", offset)
		}
	}
	boundarySet := make(map[text.Offset]bool, len(want))
	for _, offset := range want {
		boundarySet[offset] = true
	}
	for offset := text.Offset(1); offset < text.Offset(view.Len()); offset++ {
		b, _ := view.ByteAt(offset)
		if utf8.RuneStart(b) && index.IsBoundary(offset) != boundarySet[offset] {
			t.Fatalf("rune boundary %d isBoundary=%v want=%v", offset, index.IsBoundary(offset), boundarySet[offset])
		}
	}
	if got := index.Previous(28); got != 3 {
		t.Fatalf("previous grapheme boundary=%d want=3", got)
	}
}
