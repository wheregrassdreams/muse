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
