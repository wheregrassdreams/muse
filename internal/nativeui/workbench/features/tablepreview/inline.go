package tablepreview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/internal/markdown"
)

// The preview's inline vocabulary reuses the editor's document parser rather
// than growing a second parser: muse/markdown.Parse (native/markdown/doc.go:
// Parse) returns the editor's syntax.Span model (a facade alias of
// muse-editor/markdown/syntax.Span), the exact model the page renderer
// consumes. The lighter markdown.InlineRuns projection was considered, but it
// keeps backslash escapes and does not apply CommonMark delimiter rules
// (intraword underscores, arithmetic asterisks, multi-backtick code), so cell
// copy would diverge from the page. This file therefore only adapts the
// parser's spans for the preview (flags, image alt, math fallback) and parses
// each cell once in layout; drawing only shapes the stored spans.
const (
	// monoFamily matches the editor's default inline-code family (View's
	// MonoFont defaults to "monospace").
	monoFamily = "monospace"
	// mathFamily is the editor's inline-math fallback family.
	mathFamily = "Georgia"
	// codeScale is the editor's inline-code size relative to body text.
	codeScale float32 = 0.875
	// boldWeight is the editor's inline bold weight. A header cell already
	// draws at 600, so bold in a header keeps that weight.
	boldWeight = 600
	// imageMarker is what the editor's parser substitutes for an inline
	// image; the preview is read-only and shows the alt text alone.
	imageMarker = "🖼 "
	// inlineProbePrefix shields a cell line from block syntax: a cell is
	// inline content, so "# heading", "- item" and "---" must stay literal
	// text. The prefix is stripped from the first parsed span.
	inlineProbePrefix = "x "
)

// inlineStyle is the visual style of one span inside a table cell. It is the
// subset the preview paints; the editor's Mark covers and math typesetting
// are deliberately not modelled.
type inlineStyle struct {
	bold   bool
	italic bool
	code   bool
	strike bool
	math   bool
	link   string
}

// inlineSpan is a styled run of a cell's display text. It is both the unit of
// wrapping and the unit the renderer shapes, so the copied text and the
// painted glyphs come from the same spans.
type inlineSpan struct {
	text  string
	style inlineStyle
}

// parseInlineCell splits one cell's source into paragraphs of styled spans.
// A Markdown table cell is one source line, but a literal newline (which the
// snapshot never produces for GFM) is kept as a paragraph break, matching the
// previous layout's handling.
func parseInlineCell(source string) [][]inlineSpan {
	lines := strings.Split(source, "\n")
	paragraphs := make([][]inlineSpan, len(lines))
	for i, line := range lines {
		paragraphs[i] = parseInlineLine(line)
	}
	return paragraphs
}

func parseInlineLine(line string) []inlineSpan {
	if line == "" {
		return nil
	}
	// Whitespace-only cells keep their exact text: the parser trims trailing
	// spaces, and copy should preserve what the source cell held.
	if strings.TrimSpace(line) == "" {
		return []inlineSpan{{text: line}}
	}

	probe := inlineProbePrefix + line + "\n"
	doc := markdown.Parse(probe)
	var spans []inlineSpan
	first := true
	converted := false
	for _, block := range doc.Blocks {
		for _, sp := range block.Inlines {
			converted = true
			text := sp.Text
			if first {
				switch {
				case strings.HasPrefix(text, inlineProbePrefix):
					text = text[len(inlineProbePrefix):]
				case text == inlineProbePrefix[:1]:
					text = ""
				default:
					// The parser folded the prefix into styled text, which
					// it never does for the plain prefix; leave the span
					// alone rather than cutting a real character.
				}
				first = false
			}

			style := inlineStyle{
				bold: sp.Bold, italic: sp.Italic, code: sp.Code, strike: sp.Strike,
			}
			if sp.Link != "" {
				style.link = sp.Link
			}
			// The parser projects an inline image as "🖼 alt" carrying the
			// image source as a link. Images are deferred: show the alt text
			// without link styling, never the source markers.
			if raw := sourceAt(probe, sp.SourceStart, sp.SourceEnd); strings.HasPrefix(raw, "![") {
				text = strings.TrimPrefix(text, imageMarker)
				style.italic = false
				style.link = ""
			}
			// Inline math is deferred to its readable Unicode fallback, the
			// same projection the editor uses when it has no typesetter.
			if sp.Math {
				text = markdown.TeXToUnicode(sp.Text)
				style.math = true
				style.italic = false
			}
			if text == "" {
				continue
			}
			spans = appendSpan(spans, inlineSpan{text: text, style: style})
		}
	}
	if !converted {
		// Inline HTML with no text (e.g. a lone tag) leaves the parser with
		// no spans. Fall back to the source text rather than dropping it.
		return []inlineSpan{{text: line}}
	}
	return stripHighlightMarkers(spans)
}

func sourceAt(source string, start, end int) string {
	if start < 0 || end < start || end > len(source) {
		return ""
	}
	return source[start:end]
}

// plainText is the marker-free projection the layout tests compare against
// and the reference for what Copy puts on the clipboard: paragraphs joined
// with newlines, no Markdown markers.
func plainText(source string) string {
	paragraphs := parseInlineCell(source)
	lines := make([]string, len(paragraphs))
	for i, paragraph := range paragraphs {
		lines[i] = spanText(paragraph)
	}
	return strings.Join(lines, "\n")
}

func spanText(spans []inlineSpan) string {
	var b strings.Builder
	size := 0
	for _, span := range spans {
		size += len(span.text)
	}
	b.Grow(size)
	for _, span := range spans {
		b.WriteString(span.text)
	}
	return b.String()
}

// stripHighlightMarkers hides paired ==highlight== delimiters. Highlight
// styling is deferred, but the delimiters must not reach the glyphs or the
// clipboard. Pairing skips code, links and math, so "==" inside a URL or a
// code span survives; an unmatched pair stays literal and is harmless.
//
// The editor's highlight extension (muse-editor/markdown/inline.HighlightRanges)
// pairs the same delimiters, but it consumes []syntax.IncrementalInline, while
// this layout holds []syntax.Span from the document parser. Reusing it would
// require a second, incremental parse model for every cell; the marker pass
// below is the small bridge kept instead.
func stripHighlightMarkers(spans []inlineSpan) []inlineSpan {
	hasMarker := false
	for _, span := range spans {
		if strings.Contains(span.text, "==") {
			hasMarker = true
			break
		}
	}
	if !hasMarker {
		return spans
	}

	type styledRune struct {
		r     rune
		style inlineStyle
	}
	var flat []styledRune
	for _, span := range spans {
		for _, r := range span.text {
			flat = append(flat, styledRune{r: r, style: span.style})
		}
	}
	eligible := func(s styledRune) bool {
		return s.r == '=' && !s.style.code && s.style.link == "" && !s.style.math
	}
	remove := make([]bool, len(flat))
	pending := -1
	for i := 0; i+1 < len(flat); i++ {
		if !eligible(flat[i]) || !eligible(flat[i+1]) {
			continue
		}
		// Only an exactly-two run participates; longer runs stay literal.
		if i > 0 && eligible(flat[i-1]) {
			continue
		}
		if i+2 < len(flat) && eligible(flat[i+2]) {
			i++
			continue
		}
		before, after := rune(' '), rune(' ')
		if i > 0 {
			before = flat[i-1].r
		}
		if i+2 < len(flat) {
			after = flat[i+2].r
		}
		canOpen := !unicode.IsSpace(after) && !isLatinAlnum(before)
		canClose := !unicode.IsSpace(before) && !isLatinAlnum(after)
		switch {
		case pending >= 0 && canClose:
			remove[pending], remove[pending+1] = true, true
			remove[i], remove[i+1] = true, true
			pending = -1
		case canOpen:
			pending = i
		}
		i++
	}

	// Rebuild in style runs: one string per run keeps the pass linear even
	// when a cell holds thousands of runes.
	out := make([]inlineSpan, 0, len(spans))
	var run []rune
	var runStyle inlineStyle
	haveRun := false
	for i, sr := range flat {
		if remove[i] {
			continue
		}
		if haveRun && sr.style != runStyle {
			out = appendSpan(out, inlineSpan{text: string(run), style: runStyle})
			run = run[:0]
		}
		run = append(run, sr.r)
		runStyle = sr.style
		haveRun = true
	}
	if haveRun {
		out = appendSpan(out, inlineSpan{text: string(run), style: runStyle})
	}
	return out
}

// appendSpan appends text, merging it into the previous span when the style
// is the same. It keeps the span list short for wrapping and drawing.
func appendSpan(spans []inlineSpan, span inlineSpan) []inlineSpan {
	if span.text == "" {
		return spans
	}
	if n := len(spans); n > 0 && spans[n-1].style == span.style {
		spans[n-1].text += span.text
		return spans
	}
	return append(spans, span)
}

func isLatinAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// runeWidth is the per-rune width used when a token must break (a long code
// span, a CJK run, an unbroken URL). It measures one rune at a time so the
// break point respects the same font as the span.
func (m *measurer) runeWidth(r rune, weight int, style inlineStyle) float32 {
	var buf [utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], r)
	return m.widthStyled(string(buf[:n]), weight, style)
}
