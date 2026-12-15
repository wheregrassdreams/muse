package edit

import (
	"strings"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

// SplitParagraph inserts a Markdown line break at a source caret and repeats
// the current quote/list continuation prefix. The parser is used to identify
// list context; source bytes decide exact whitespace and line ending.
func (s *Snapshot) SplitParagraph(at text.Offset) (Plan, bool) {
	if !validRange(s.source, int(at), int(at)) {
		return Plan{}, false
	}
	start := strings.LastIndex(s.source[:at], "\n") + 1
	_, inList := s.ListItemAt(at)
	prefix := continuationPrefix(s.source, start, int(at), inList)
	insert := s.EOL() + prefix
	from, to := int(at), int(at)
	if inList {
		for from > start && (s.source[from-1] == ' ' || s.source[from-1] == '\t') {
			from--
		}
		lineEnd := strings.IndexByte(s.source[to:], '\n')
		if lineEnd >= 0 {
			lineEnd += to
		} else {
			lineEnd = len(s.source)
		}
		for to < lineEnd && (s.source[to] == ' ' || s.source[to] == '\t') {
			to++
		}
	}
	caret := from + len(insert)
	selection := text.Cursor(text.Offset(caret))
	return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}, Insert: insert}}, Selection: &selection}, true
}

// JoinWithPrevious removes the line break immediately before the caret and
// the Markdown continuation prefix on the current line. The caller can supply
// a separator (usually empty or one space) to preserve word boundaries.
func (s *Snapshot) JoinWithPrevious(at text.Offset, separator string) (Plan, bool) {
	if !validRange(s.source, int(at), int(at)) || !utf8.ValidString(separator) {
		return Plan{}, false
	}
	lineStart := strings.LastIndex(s.source[:at], "\n") + 1
	if lineStart == 0 {
		return Plan{}, false
	}
	breakStart := lineStart - 1
	if breakStart > 0 && s.source[breakStart-1] == '\r' {
		breakStart--
	}
	prefixEnd := lineStart
	for prefixEnd < len(s.source) && (s.source[prefixEnd] == ' ' || s.source[prefixEnd] == '\t') {
		prefixEnd++
	}
	for prefixEnd < len(s.source) && s.source[prefixEnd] == '>' {
		prefixEnd++
		if prefixEnd < len(s.source) && s.source[prefixEnd] == ' ' {
			prefixEnd++
		}
	}
	from, to := breakStart, prefixEnd
	insert := separator
	selection := text.Cursor(text.Offset(from + len(insert)))
	return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}, Insert: insert}}, Selection: &selection}, true
}

func continuationPrefix(source string, lineStart, caret int, inList bool) string {
	lineEnd := strings.IndexByte(source[caret:], '\n')
	if lineEnd >= 0 {
		lineEnd += caret
	} else {
		lineEnd = len(source)
	}
	line := source[lineStart:lineEnd]
	indentEnd := 0
	for indentEnd < len(line) && (line[indentEnd] == ' ' || line[indentEnd] == '\t') {
		indentEnd++
	}
	prefix := line[:indentEnd]
	for indentEnd < len(line) && line[indentEnd] == '>' {
		indentEnd++
		if indentEnd < len(line) && line[indentEnd] == ' ' {
			indentEnd++
		}
		prefix = line[:indentEnd]
	}
	// Markdown list items continue at the content column, while blank list
	// lines retain only indentation. Use the parser's list item classification
	// to avoid treating arbitrary hyphenated prose as a list.
	if inList {
		markerStart := 0
		for markerStart < len(line) && (line[markerStart] == ' ' || line[markerStart] == '\t' || line[markerStart] == '>') {
			markerStart++
		}
		markerLength := listMarkerEnd(line[markerStart:])
		if markerLength > 0 {
			prefix = line[:markerStart+markerLength]
			bytes := []byte(prefix)
			for i, c := range bytes {
				if c != ' ' && c != '\t' && c != '>' {
					bytes[i] = ' '
				}
			}
			prefix = string(bytes)
		}
	}
	return prefix
}

func listMarkerEnd(line string) int {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	start := i
	if i < len(line) && (line[i] == '-' || line[i] == '+' || line[i] == '*') {
		i++
	} else {
		for i < len(line) && line[i] >= '0' && line[i] <= '9' {
			i++
		}
		if i == start || i >= len(line) || (line[i] != '.' && line[i] != ')') {
			return 0
		}
		i++
	}
	if i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') && i-start < 6 {
			i++
		}
		return i
	}
	return 0
}
