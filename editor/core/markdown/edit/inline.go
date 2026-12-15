package edit

import (
	"strings"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/editor/core/text"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// InlineFormat names a semantic CommonMark/GFM inline wrapper.
type InlineFormat uint8

const (
	FormatEmphasis InlineFormat = iota + 1
	FormatStrong
	FormatStrikethrough
	FormatCode
)

// InlineSpan identifies parsed inline content and its exact source
// delimiters. It is derived from this Snapshot's CommonMark/GFM AST.
type InlineSpan struct {
	Content text.Range
	Opening text.Range
	Closing text.Range
	Format  InlineFormat
}

// WrapInline wraps a selection in a Markdown delimiter pair. Empty selections
// insert an empty pair and leave the caret between it; whitespace at selection
// edges remains outside the formatting markers.
func (s *Snapshot) WrapInline(selection text.Selection, open, close string) (Plan, bool) {
	if !utf8.ValidString(open) || !utf8.ValidString(close) || open == "" || close == "" {
		return Plan{}, false
	}
	r := selection.Range()
	a, z := int(r.From), int(r.To)
	if !validRange(s.source, a, z) {
		return Plan{}, false
	}
	for a < z && (s.source[a] == ' ' || s.source[a] == '\t') {
		a++
	}
	for z > a && (s.source[z-1] == ' ' || s.source[z-1] == '\t') {
		z--
	}
	if a == z {
		insert := open + close
		caret := a + len(open)
		result := text.Cursor(text.Offset(caret))
		return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(a), To: text.Offset(a)}, Insert: insert}}, Selection: &result}, true
	}
	newAnchor, newHead := a+len(open), z+len(open)
	if !selection.Forward() {
		newAnchor, newHead = z+len(open), a+len(open)
	}
	result := text.NewSelection(text.Offset(newAnchor), text.Offset(newHead))
	return Plan{
		Edits: []text.Edit{
			{Range: text.Range{From: text.Offset(a), To: text.Offset(a)}, Insert: open},
			{Range: text.Range{From: text.Offset(z), To: text.Offset(z)}, Insert: close},
		},
		Selection: &result,
	}, true
}

// UnwrapInline removes delimiter ranges identified by the CommonMark/GFM
// parser or caller and maps the user's selection over both removals.
func (s *Snapshot) UnwrapInline(selection text.Selection, opening, closing text.Range) (Plan, bool) {
	if !validRange(s.source, int(opening.From), int(opening.To)) || !validRange(s.source, int(closing.From), int(closing.To)) || opening.To > closing.From {
		return Plan{}, false
	}
	selected := selection.Range()
	if !validRange(s.source, int(selected.From), int(selected.To)) {
		return Plan{}, false
	}
	mapRemove := func(at text.Offset, r text.Range) text.Offset {
		if at <= r.From {
			return at
		}
		if at < r.To {
			return r.From
		}
		return at - (r.To - r.From)
	}
	a := mapRemove(mapRemove(selection.Anchor, opening), closing)
	z := mapRemove(mapRemove(selection.Head, opening), closing)
	result := text.NewSelection(a, z)
	return Plan{
		Edits: []text.Edit{
			{Range: closing, Insert: ""},
			{Range: opening, Insert: ""},
		},
		Selection: &result,
	}, true
}

// ToggleInline removes the requested delimiters when they directly wrap the
// selected source; otherwise it wraps the selection. It is intentionally
// syntax-local and never normalizes unrelated Markdown.
func (s *Snapshot) ToggleInline(selection text.Selection, open, close string) (Plan, bool) {
	r := selection.Range()
	a, z := int(r.From), int(r.To)
	if !validRange(s.source, a, z) || open == "" || close == "" {
		return Plan{}, false
	}
	if a >= len(open) && z+len(close) <= len(s.source) && strings.HasPrefix(s.source[a-len(open):a], open) && strings.HasPrefix(s.source[z:], close) {
		return s.UnwrapInline(selection,
			text.Range{From: text.Offset(a - len(open)), To: text.Offset(a)},
			text.Range{From: text.Offset(z), To: text.Offset(z + len(close))},
		)
	}
	return s.WrapInline(selection, open, close)
}

// InlineAt finds the smallest parsed span of the requested format containing
// a selection/caret and returns the source delimiter ranges around its content.
func (s *Snapshot) InlineAt(selection text.Selection, format InlineFormat) (InlineSpan, bool) {
	r := selection.Range()
	if !validRange(s.source, int(r.From), int(r.To)) {
		return InlineSpan{}, false
	}
	var found InlineSpan
	foundSize := len(s.source) + 1
	var visit func(ast.Node)
	visit = func(parent ast.Node) {
		for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
			if parsedFormat(node) == format {
				start, end, ok := sourceBounds(node)
				if ok && start <= int(r.From) && end >= int(r.To) {
					span, ok := delimitersFor(s.source, start, end, format)
					if ok && end-start < foundSize {
						found, foundSize = span, end-start
					}
				}
			}
			visit(node)
		}
	}
	visit(s.root)
	return found, foundSize <= len(s.source)
}

// ToggleFormat toggles a semantic inline format using parser-projected source
// delimiters when formatting already exists, otherwise it inserts delimiters.
func (s *Snapshot) ToggleFormat(selection text.Selection, format InlineFormat) (Plan, bool) {
	open, close, ok := formatDelimiters(format)
	if !ok {
		return Plan{}, false
	}
	if span, found := s.InlineAt(selection, format); found {
		return s.UnwrapInline(selection, span.Opening, span.Closing)
	}
	return s.WrapInline(selection, open, close)
}

func parsedFormat(node ast.Node) InlineFormat {
	switch value := node.(type) {
	case *ast.Emphasis:
		if value.Level == 1 {
			return FormatEmphasis
		}
		return FormatStrong
	case *ast.CodeSpan:
		return FormatCode
	case *east.Strikethrough:
		return FormatStrikethrough
	default:
		return 0
	}
}

func formatDelimiters(format InlineFormat) (string, string, bool) {
	switch format {
	case FormatEmphasis:
		return "*", "*", true
	case FormatStrong:
		return "**", "**", true
	case FormatStrikethrough:
		return "~~", "~~", true
	case FormatCode:
		return "`", "`", true
	default:
		return "", "", false
	}
}

func delimitersFor(source string, start, end int, format InlineFormat) (InlineSpan, bool) {
	if start <= 0 || end >= len(source) || start >= end {
		return InlineSpan{}, false
	}
	left, right := byte(0), byte(0)
	length := 1
	switch format {
	case FormatEmphasis, FormatStrong:
		left, right = source[start-1], source[end]
		if left != '*' && left != '_' || right != left {
			return InlineSpan{}, false
		}
		length = 1
		if format == FormatStrong {
			length = 2
		}
	case FormatStrikethrough:
		left, right, length = '~', '~', 2
	case FormatCode:
		left, right = '`', '`'
	default:
		return InlineSpan{}, false
	}
	leftCount := 0
	for i := start - 1; i >= 0 && source[i] == left; i-- {
		leftCount++
	}
	rightCount := 0
	for i := end; i < len(source) && source[i] == right; i++ {
		rightCount++
	}
	if format == FormatCode {
		length = leftCount
		if rightCount != length {
			return InlineSpan{}, false
		}
	}
	if format == FormatEmphasis || format == FormatStrong || format == FormatStrikethrough {
		length = min(length, leftCount, rightCount)
	}
	if length == 0 || start-length < 0 || end+length > len(source) {
		return InlineSpan{}, false
	}
	return InlineSpan{
		Content: text.Range{From: text.Offset(start), To: text.Offset(end)},
		Opening: text.Range{From: text.Offset(start - length), To: text.Offset(start)},
		Closing: text.Range{From: text.Offset(end), To: text.Offset(end + length)},
		Format:  format,
	}, true
}

// Link wraps a selection with a Markdown link and places the caret in the
// destination. When the selected text is an HTTP(S) URL, it becomes both the
// label and initial destination.
func (s *Snapshot) Link(selection text.Selection) (Plan, bool) {
	r := selection.Range()
	a, z := int(r.From), int(r.To)
	if !validRange(s.source, a, z) {
		return Plan{}, false
	}
	selected := s.source[a:z]
	if a == z {
		result := text.Cursor(text.Offset(a + 1))
		return Plan{Edits: []text.Edit{{Range: r, Insert: "[]()"}}, Selection: &result}, true
	}
	if strings.HasPrefix(selected, "http://") || strings.HasPrefix(selected, "https://") {
		insert := "[" + selected + "](" + selected + ")"
		result := text.NewSelection(text.Offset(a+1), text.Offset(a+1+len(selected)))
		return Plan{Edits: []text.Edit{{Range: r, Insert: insert}}, Selection: &result}, true
	}
	result := text.Cursor(text.Offset(z + 3))
	return Plan{Edits: []text.Edit{
		{Range: text.Range{From: text.Offset(z), To: text.Offset(z)}, Insert: "]()"},
		{Range: text.Range{From: text.Offset(a), To: text.Offset(a)}, Insert: "["},
	}, Selection: &result}, true
}
