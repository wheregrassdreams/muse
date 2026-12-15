package edit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wheregrassdreams/tarn/editor/core/text"
	"github.com/yuin/goldmark/ast"
)

// ListItem describes one parser-confirmed CommonMark list item. Offsets are
// byte offsets into the snapshot; marker text and continuation indentation
// are preserved from source.
type ListItem struct {
	Range        text.Range
	Line         text.Range
	Marker       text.Range
	ContentStart text.Offset
	Prefix       string
	MarkerText   string
	Ordered      bool
	Number       int
	Task         bool
	Checked      bool
	Indent       int
}

// ListItemAt resolves the nearest CommonMark list item at a source offset.
// It returns false when Goldmark does not recognize a list item there.
func (s *Snapshot) ListItemAt(at text.Offset) (ListItem, bool) {
	if at < 0 || int(at) > len(s.source) {
		return ListItem{}, false
	}
	lineStart := strings.LastIndex(s.source[:at], "\n") + 1
	lineEnd := strings.IndexByte(s.source[lineStart:], '\n')
	if lineEnd < 0 {
		lineEnd = len(s.source)
	} else {
		lineEnd += lineStart
	}
	var n ast.Node
	var visit func(ast.Node)
	visit = func(parent ast.Node) {
		for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
			start, end, ok := sourceBounds(child)
			if !ok || end < lineStart || start > lineEnd {
				continue
			}
			if _, ok := child.(*ast.ListItem); ok {
				n = child
			}
			visit(child)
		}
	}
	visit(s.root)
	var start, end int
	if n == nil {
		// Goldmark intentionally omits source spans for an empty list item.
		// Its list marker is nevertheless an editable source construct. Use the
		// standard marker grammar here, while excluding fenced/indented code.
		if s.nodeAt(lineStart, func(node ast.Node) bool {
			switch node.(type) {
			case *ast.FencedCodeBlock, *ast.CodeBlock:
				return true
			default:
				return false
			}
		}) != nil {
			return ListItem{}, false
		}
		line := s.source[lineStart:lineEnd]
		markerStart := 0
		for markerStart < len(line) && (line[markerStart] == ' ' || line[markerStart] == '\t' || line[markerStart] == '>') {
			markerStart++
		}
		markerLen := listMarkerEnd(line[markerStart:])
		if markerLen == 0 {
			return ListItem{}, false
		}
		start, end = lineStart+markerStart+markerLen, lineEnd
	}
	if n != nil {
		var ok bool
		start, end, ok = sourceBounds(n)
		if !ok {
			return ListItem{}, false
		}
	}
	itemEnd := end
	for itemEnd < len(s.source) && s.source[itemEnd] != '\n' {
		itemEnd++
	}
	lineStart = strings.LastIndex(s.source[:start], "\n") + 1
	lineEnd = strings.IndexByte(s.source[lineStart:], '\n')
	if lineEnd < 0 {
		lineEnd = len(s.source)
	} else {
		lineEnd += lineStart
	}
	line := s.source[lineStart:lineEnd]
	markerEnd := listMarkerEnd(line)
	if markerEnd == 0 {
		return ListItem{}, false
	}
	markerStart := 0
	for markerStart < len(line) && (line[markerStart] == ' ' || line[markerStart] == '\t' || line[markerStart] == '>') {
		markerStart++
	}
	marker := line[markerStart:markerEnd]
	item := ListItem{
		Range:        text.Range{From: text.Offset(lineStart), To: text.Offset(itemEnd)},
		Line:         text.Range{From: text.Offset(lineStart), To: text.Offset(lineEnd)},
		Marker:       text.Range{From: text.Offset(lineStart + markerStart), To: text.Offset(lineStart + markerEnd)},
		ContentStart: text.Offset(lineStart + markerEnd), Prefix: line[:markerStart], MarkerText: marker,
		Indent: markerStart,
	}
	trimmed := strings.TrimSpace(marker)
	if len(trimmed) >= 1 && (trimmed[0] == '-' || trimmed[0] == '+' || trimmed[0] == '*') {
		item.Task = strings.HasPrefix(strings.TrimSpace(s.source[item.ContentStart:lineEnd]), "[ ]") || strings.HasPrefix(strings.TrimSpace(s.source[item.ContentStart:lineEnd]), "[x]") || strings.HasPrefix(strings.TrimSpace(s.source[item.ContentStart:lineEnd]), "[X]")
		content := strings.TrimSpace(s.source[item.ContentStart:lineEnd])
		item.Checked = strings.HasPrefix(content, "[x]") || strings.HasPrefix(content, "[X]")
	} else {
		i := 0
		for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
			i++
		}
		if i > 0 {
			item.Number, _ = strconv.Atoi(trimmed[:i])
			item.Ordered = true
		}
	}
	return item, true
}

// ContinueList handles Enter in a recognized list item. It preserves marker
// style, increments ordered markers, restarts task boxes unchecked, and exits
// an empty item by removing its marker while retaining quote indentation.
func (s *Snapshot) ContinueList(at text.Offset) (Plan, bool) {
	item, ok := s.ListItemAt(at)
	if !ok || at < item.ContentStart || at > item.Line.To {
		return Plan{}, false
	}
	lineText := s.source[item.Line.From:item.Line.To]
	content := strings.TrimSpace(s.source[item.ContentStart:item.Line.To])
	if content == "" || item.Task && (content == "[ ]" || content == "[x]" || content == "[X]") {
		from, to := int(item.Line.From), int(item.Line.To)
		insert := item.Prefix
		if to < len(s.source) && s.source[to] == '\n' {
			to++
		} else if from > 0 {
			from--
		}
		selection := text.Cursor(text.Offset(from + len(insert)))
		return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}, Insert: insert}}, Selection: &selection}, true
	}
	marker := item.MarkerText
	if item.Ordered {
		markerRun := strings.TrimSpace(marker)
		sep := markerRun[len(markerRun)-1:]
		marker = fmt.Sprintf("%d%s ", item.Number+1, sep)
	} else if item.Task {
		trimmed := strings.TrimSpace(marker)
		marker = trimmed[:1] + " [ ] "
	}
	insert := s.EOL() + item.Prefix + marker
	caret := int(at) + len(insert)
	// Enter splits at the caret; text after it moves to the continuation item.
	selection := text.Cursor(text.Offset(caret))
	_ = lineText
	return Plan{Edits: []text.Edit{{Range: text.Range{From: at, To: at}, Insert: insert}}, Selection: &selection}, true
}

// ListContinuationFacts are parser facts for an Enter split in a list item.
// Muse's block parser supplies these facts because it also models nested list
// and quote containers and list tightness.
type ListContinuationFacts struct {
	Caret, ItemStart, ContentStart, ItemEnd text.Offset
	Marker                                  rune
	Ordered                                 bool
	Number                                  int
	Task                                    bool
	Tight                                   bool
}

// ContinueListAt plans a list split from parser-derived item facts while
// preserving Muse's source-level container, looseness, and whitespace rules.
func (s *Snapshot) ContinueListAt(in ListContinuationFacts) (Plan, bool) {
	itemStart, contentStart, itemEnd, caret := int(in.ItemStart), int(in.ContentStart), int(in.ItemEnd), int(in.Caret)
	if itemStart < 0 || contentStart < itemStart || itemEnd < contentStart ||
		!validRange(s.source, itemStart, itemEnd) || !validRange(s.source, contentStart, itemEnd) ||
		caret < contentStart || caret > itemEnd || !boundary(s.source, caret) {
		return Plan{}, false
	}
	lineStart := strings.LastIndexByte(s.source[:itemStart], '\n') + 1
	outer := blankListMarkers(s.source[lineStart:itemStart])
	marker := string(in.Marker) + " "
	if in.Ordered {
		marker = fmt.Sprintf("%d%c ", in.Number+1, in.Marker)
	} else if in.Marker == 0 {
		marker = "- "
	}
	if in.Task {
		marker += "[ ] "
	}
	separator := "\n"
	if !in.Tight {
		separator = "\n" + blankParagraphPrefix(outer) + "\n"
	}
	from, to := caret, caret
	for from > contentStart && s.source[from-1] == ' ' {
		from--
	}
	for to < itemEnd && s.source[to] == ' ' {
		to++
	}
	insert := separator + outer + marker
	selection := text.Cursor(text.Offset(from + len(insert)))
	return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}, Insert: insert}}, Selection: &selection}, true
}

// ListExitFacts are parser and editor structure facts for leaving a list.
// ItemDepth and HasPreviousLeaf are supplied by the host; all source edits are
// planned against this snapshot.
type ListExitFacts struct {
	MarkerStart, ContentStart   text.Offset
	LineStart, LineEnd, ItemEnd text.Offset
	Caret                       text.Offset
	ItemDepth                   int
	HasPreviousLeaf             bool
}

type ListExitKind uint8

const (
	ListExitNone ListExitKind = iota
	ListExitOutdent
	ListExitEmpty
	ListExitMarker
)

type ListExitPlan struct {
	Kind          ListExitKind
	Plan          Plan
	AtDocumentEnd bool
}

// ExitList plans source changes when Enter leaves a list item. The host keeps
// ownership of outdent mechanics and phantom paragraph presentation.
func (s *Snapshot) ExitList(in ListExitFacts) (ListExitPlan, bool) {
	markerStart, contentStart := int(in.MarkerStart), int(in.ContentStart)
	lineStart, lineEnd, itemEnd, caret := int(in.LineStart), int(in.LineEnd), int(in.ItemEnd), int(in.Caret)
	if in.ItemDepth < 1 || markerStart < 0 || contentStart < markerStart ||
		lineStart < 0 || lineStart > markerStart || lineEnd < lineStart ||
		itemEnd < contentStart || lineEnd > len(s.source) || itemEnd > len(s.source) ||
		!validRange(s.source, markerStart, contentStart) || !validRange(s.source, lineStart, lineEnd) ||
		!boundary(s.source, caret) {
		return ListExitPlan{}, false
	}
	if in.ItemDepth > 1 {
		return ListExitPlan{Kind: ListExitOutdent}, true
	}
	if strings.TrimSpace(s.source[contentStart:itemEnd]) == "" {
		from, to := lineStart, lineEnd
		atEnd := false
		if lineEnd < len(s.source) {
			to++
		} else {
			from = max(lineStart-1, 0)
			atEnd = true
		}
		selection := text.Cursor(text.Offset(from))
		return ListExitPlan{Kind: ListExitEmpty, Plan: Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}}}, Selection: &selection}, AtDocumentEnd: atEnd}, true
	}
	edits := []text.Edit{{Range: text.Range{From: text.Offset(markerStart), To: text.Offset(contentStart)}}}
	selectionAt := markerStart
	if lineStart > 0 && in.HasPreviousLeaf {
		prefix := blankParagraphPrefix(blankListMarkers(s.source[lineStart:markerStart])) + "\n"
		edits = append(edits, text.Edit{Range: text.Range{From: text.Offset(lineStart), To: text.Offset(lineStart)}, Insert: prefix})
		selectionAt += len(prefix)
	}
	selection := text.Cursor(text.Offset(selectionAt))
	return ListExitPlan{Kind: ListExitMarker, Plan: Plan{Edits: edits, Selection: &selection}}, true
}

func blankListMarkers(prefix string) string {
	b := []byte(prefix)
	for i, c := range b {
		if c != '>' && c != ' ' && c != '\t' {
			b[i] = ' '
		}
	}
	return string(b)
}

func blankParagraphPrefix(prefix string) string {
	if i := strings.LastIndexByte(prefix, '>'); i >= 0 {
		return prefix[:i+1]
	}
	return ""
}

// IndentList adds one Markdown continuation level to the current list item.
func (s *Snapshot) IndentList(at text.Offset) (Plan, bool) {
	item, ok := s.ListItemAt(at)
	if !ok {
		return Plan{}, false
	}
	lines := sourceLineStarts(s.source, int(item.Range.From), int(item.Range.To))
	plan := Plan{}
	shift := 0
	for _, line := range lines {
		plan.Edits = append(plan.Edits, text.Edit{Range: text.Range{From: text.Offset(line), To: text.Offset(line)}, Insert: "  "})
		if line <= int(at) {
			shift += 2
		}
	}
	selection := text.Cursor(at + text.Offset(shift))
	plan.Selection = &selection
	return plan, true
}

// LiftList removes one indentation level from the current item when one is
// present. It leaves the item untouched at the outermost level.
func (s *Snapshot) LiftList(at text.Offset) (Plan, bool) {
	item, ok := s.ListItemAt(at)
	if !ok || item.Indent == 0 {
		return Plan{}, false
	}
	lines := sourceLineStarts(s.source, int(item.Range.From), int(item.Range.To))
	plan := Plan{}
	shift := 0
	for _, line := range lines {
		remove := leadingIndent(s.source, line, 2)
		if remove == 0 {
			continue
		}
		plan.Edits = append(plan.Edits, text.Edit{Range: text.Range{From: text.Offset(line), To: text.Offset(line + remove)}, Insert: ""})
		if line <= int(at) {
			shift += remove
		}
	}
	if len(plan.Edits) == 0 {
		return Plan{}, false
	}
	selection := text.Cursor(at - text.Offset(shift))
	plan.Selection = &selection
	return plan, true
}

func sourceLineStarts(source string, from, to int) []int {
	starts := []int{from}
	for at := from; at < to; at++ {
		if source[at] == '\n' && at+1 <= to {
			starts = append(starts, at+1)
		}
	}
	return starts
}

func leadingIndent(source string, at, maxWidth int) int {
	count := 0
	for at+count < len(source) && count < maxWidth && (source[at+count] == ' ' || source[at+count] == '\t') {
		count++
	}
	return count
}
