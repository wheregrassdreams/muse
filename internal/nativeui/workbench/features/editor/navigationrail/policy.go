package navigationrail

import "strings"

// MaxItems is the most headings the rail will project. The lower bound is
// exact — one heading is not a navigation — but past a few hundred the outline
// stops being something a reader hovers through: the comb's pitch falls under a
// tooth's own thickness, and the panel's list would be longer than any frame
// budget should lay out for a hover. 300 headings at the panel's 30 DIP row is
// a 9,000 DIP list, far past what the surface can scroll usefully. Above it the
// rail and its panel simply do not appear; the outline in the sidebar is the
// surface for a document that size.
const MaxItems = 300

// ShouldShow reports whether the rail has enough content and room to be
// useful. Heights and dimensions use the same logical coordinates as Frame.
func ShouldShow(itemCount int, documentHeight, scrollViewportHeight, viewportWidth, viewportHeight float32) bool {
	return itemCount > 1 && itemCount <= MaxItems &&
		documentHeight > scrollViewportHeight+1 && viewportWidth > 52 && viewportHeight > 52
}

// Excerpt normalizes a section preview to one line and caps it at 140 runes.
func Excerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 140 {
		return strings.TrimSpace(string(runes[:140])) + "…"
	}
	return text
}
