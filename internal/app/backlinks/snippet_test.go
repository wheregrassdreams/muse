package backlinks

import (
	"strings"
	"testing"
)

func TestSnippetShowsTheLinesAroundTheLink(t *testing.T) {
	source := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight"
	// The link sits in "four".
	offset := len("one\ntwo\nthree\n")
	lines, focus := Snippet(source, offset)
	if len(lines) != 6 {
		t.Fatalf("lines = %q", lines)
	}
	if lines[focus] != "four" {
		t.Fatalf("focus line = %q, want four", lines[focus])
	}
	if lines[0] != "two" {
		t.Fatalf("first line = %q, want two", lines[0])
	}
}

func TestSnippetKeepsTheStartAndEndWhole(t *testing.T) {
	lines, focus := Snippet("first\nsecond\nthird", 0)
	if focus != 0 || len(lines) != 3 || lines[0] != "first" {
		t.Fatalf("start: %q focus %d", lines, focus)
	}
	lines, focus = Snippet("first\nsecond\nthird", len("first\nsecond\nthird"))
	if lines[focus] != "third" {
		t.Fatalf("end: %q focus %d", lines, focus)
	}
	if lines, _ := Snippet("", 0); lines != nil {
		t.Fatalf("empty note gave %q", lines)
	}
}

func TestSnippetQuoteMarksTheReadableWords(t *testing.T) {
	source := "one\nThis links to [[Atlas|the atlas]] and [[Other]]."
	offset := strings.Index(source, "[[Atlas")
	quote := SnippetQuote(source, offset)
	if len(quote.Lines) != 2 || quote.Focus != 1 {
		t.Fatalf("quote = %+v", quote)
	}
	if want := "This links to the atlas and Other."; quote.Lines[1] != want {
		t.Fatalf("readable line = %q, want %q", quote.Lines[1], want)
	}
	if got := quote.Lines[1][quote.Start:quote.End]; got != "the atlas" {
		t.Fatalf("washed range = %q, want the alias's words", got)
	}
}

func TestSnippetQuoteLeavesTheRangeEmptyWithoutAToken(t *testing.T) {
	quote := SnippetQuote("A line with no wiki link.", 2)
	if len(quote.Lines) != 1 {
		t.Fatalf("lines = %q", quote.Lines)
	}
	if quote.Start != -1 || quote.End != -1 {
		t.Fatalf("range = %d..%d, want none", quote.Start, quote.End)
	}
}
