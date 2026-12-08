package frontmatter

import "strings"

// Span is the one description of where a note's YAML frontmatter lives. Every
// layer that needs to know where the body begins — the parser mask, the paint
// filter, the caret domain, search, the properties panel — asks SpanOf, so the
// rules below are decided once.
//
// A span is [Start, End) with BodyStart at the first byte of the body:
//
//   - Start is always 0: the prefix that is not body begins at the first byte.
//     A UTF-8 BOM is tolerated and is inside the span, so no caret or search
//     can address the bytes before the opening delimiter either.
//   - The opening line is exactly "---" after trailing spaces, tabs and CR are
//     trimmed, and it must end with a line break. A first line of "----", " ---"
//     or a file that is only "---" has no frontmatter.
//   - The block closes at the first later line whose content, at column 0 after
//     trailing spaces, tabs and CR are trimmed, is "---" or "...". An indented
//     marker is YAML content (a block scalar's text), not a delimiter.
//   - End is the offset of the line break that ends the closing delimiter line,
//     or len(src) when the file ends there. BodyStart is End plus that break.
//     For CRLF, the closing line's CR is inside [Start, End).
//   - An empty pair ("---" immediately closed by "---" or "...") is
//     frontmatter. Its YAML is empty, so the properties panel shows no fields,
//     and the body begins after the closing delimiter line.
//   - An opening "---" with no closing line is not frontmatter: Has is false
//     and every offset is 0. The line is Markdown (a thematic break) and Parse
//     reports the missing delimiter as an error, but no byte is treated as
//     hidden and nothing is truncated. Opens reports this case.
//   - CRLF uses the same rules; only the byte offsets differ.
//
// The zero Span means "this note has no frontmatter"; all its offsets are 0.
type Span struct {
	Start     int
	End       int
	BodyStart int
	Has       bool
}

// SpanOf returns the frontmatter span of src. It is the only scanner in the
// tree: document/frontmatter, the editor, symbols and the vault index all use
// this function instead of re-deriving the delimiters.
func SpanOf(src string) Span {
	open, ok := openingLine(src)
	if !ok {
		return Span{}
	}
	for off := open; off <= len(src); {
		end := lineBreak(src, off)
		if isClosingDelimiter(src[off:end]) {
			body := end
			if end < len(src) {
				body = end + 1
			}
			return Span{Start: 0, End: end, BodyStart: body, Has: true}
		}
		if end >= len(src) {
			break
		}
		off = end + 1
	}
	return Span{}
}

// Opens reports whether src starts with a frontmatter opening delimiter and a
// line break, whether or not the block closes. Parse uses it to report a
// missing closing delimiter; it never turns an opened block into body text.
func Opens(src string) bool {
	_, ok := openingLine(src)
	return ok
}

// YAMLRange returns the byte range of the YAML text inside the span: after the
// opening delimiter's line break, up to the start of the closing delimiter
// line. src must be the string SpanOf was called with. A span without YAML
// (the empty pair) returns an empty range.
func (s Span) YAMLRange(src string) (start, end int) {
	if !s.Has {
		return 0, 0
	}
	open, ok := openingLine(src)
	if !ok || open > s.End {
		return 0, 0
	}
	closeStart := strings.LastIndexByte(src[:s.End], '\n') + 1
	if closeStart < open {
		closeStart = s.End
	}
	return open, closeStart
}

// YAML returns the authored YAML text of the span.
func (s Span) YAML(src string) string {
	start, end := s.YAMLRange(src)
	return src[start:end]
}

// Body returns the note after its frontmatter: src[BodyStart:] when there is a
// span, src itself otherwise.
func (s Span) Body(src string) string {
	if !s.Has {
		return src
	}
	return src[s.BodyStart:]
}

// Mask returns src with every byte of [Start, End) replaced by a space, keeping
// line breaks and every offset intact. It is how search and the parser read a
// note without seeing the hidden YAML: a query cannot match inside the masked
// range, and a match after it still reports its original byte offset.
func (s Span) Mask(src string) string {
	if !s.Has || s.End <= s.Start {
		return src
	}
	end := min(s.End, len(src))
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < end; i++ {
		switch src[i] {
		case '\n', '\r':
			b.WriteByte(src[i])
		default:
			b.WriteByte(' ')
		}
	}
	b.WriteString(src[end:])
	return b.String()
}

// openingLine returns the offset just after the opening delimiter's line break.
// ok is false when the first line is not a delimiter or does not end with a
// break (a lone "---" is Markdown, not an opened block).
func openingLine(src string) (int, bool) {
	i := 0
	if strings.HasPrefix(src, "\ufeff") {
		i = len("\ufeff")
	}
	end := lineBreak(src, i)
	if end >= len(src) {
		return 0, false
	}
	if strings.TrimRight(src[i:end], " \t\r") != "---" {
		return 0, false
	}
	return end + 1, true
}

// lineBreak returns the offset of the line break ending the line at off, or
// len(src) when the line is the last one.
func lineBreak(src string, off int) int {
	if i := strings.IndexByte(src[off:], '\n'); i >= 0 {
		return off + i
	}
	return len(src)
}

// isClosingDelimiter reports whether a line, with trailing spaces, tabs and CR
// removed, is a frontmatter closing delimiter. Markers are only markers at
// column 0: an indented "---" can be the content of a block scalar.
func isClosingDelimiter(line string) bool {
	switch strings.TrimRight(line, " \t\r") {
	case "---", "...":
		return true
	}
	return false
}
