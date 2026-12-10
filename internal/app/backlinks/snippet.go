package backlinks

import "strings"

const (
	// snippetBefore and snippetAfter are how many lines of the note the
	// preview shows around the link: enough to read why it was made, and no
	// more, so the panel stays a glance rather than a second editor.
	snippetBefore = 2
	snippetAfter  = 3
)

// Snippet returns the note's lines around the link at offset, and which of
// them holds it. Offset is a byte offset into source, as the link index
// records it; a line is what the note reads as one when it is written.
func Snippet(source string, offset int) (lines []string, focus int) {
	if source == "" {
		return nil, 0
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(source) {
		offset = len(source)
	}
	all := strings.Split(source, "\n")
	line := strings.Count(source[:offset], "\n")
	if line >= len(all) {
		line = len(all) - 1
	}
	from := max(0, line-snippetBefore)
	to := min(len(all), line+snippetAfter+1)
	lines = make([]string, 0, to-from)
	for _, text := range all[from:to] {
		lines = append(lines, strings.TrimRight(text, "\r"))
	}
	// A trailing run of blank lines reads as the end of the note rather than
	// as context: take it off the preview.
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" && len(lines)-1 > line-from {
		lines = lines[:len(lines)-1]
	}
	return lines, line - from
}

// Quote is the excerpt the preview column shows for one link: the note's
// lines around it, the line the link sits in, and the byte range of the
// readable words that match. Start == End means the link's own token could
// not be found, so there is nothing to wash.
type Quote struct {
	Lines []string
	Focus int
	Start int
	End   int
}

// SnippetQuote is Snippet plus the matched range. Wiki syntax is read as the
// words it stands for ("[[Atlas|the atlas]]" reads "the atlas"), so the
// range marks the words the reader sees rather than the brackets; that is
// the fragment the design's quote washes.
func SnippetQuote(source string, offset int) Quote {
	lines, focus := Snippet(source, offset)
	if len(lines) == 0 {
		return Quote{}
	}
	quote := Quote{Lines: make([]string, len(lines)), Focus: focus, Start: -1, End: -1}
	for i, line := range lines {
		quote.Lines[i] = readable(line)
	}
	raw := lines[focus]
	lineStart := strings.LastIndex(source[:min(max(offset, 0), len(source))], "\n") + 1
	column := offset - lineStart
	if column < 0 || column > len(raw) {
		return quote
	}
	closeAt := strings.Index(raw[column:], "]]")
	if closeAt < 0 {
		return quote
	}
	tokenEnd := column + closeAt + 2
	// readable() of the prefix and of the token are independent, because a
	// token never nests: the prefix maps to the same bytes the whole line
	// maps to before the token.
	quote.Start = len(readable(raw[:column]))
	quote.End = quote.Start + len(readable(raw[column:tokenEnd]))
	return quote
}
