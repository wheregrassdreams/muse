package backlinks

import "testing"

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
