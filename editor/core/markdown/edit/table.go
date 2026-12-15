package edit

import (
	"strings"

	"github.com/wheregrassdreams/tarn/editor/core/text"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// TableLine is a parser-confirmed GFM table line with unescaped pipe offsets.
// Pipe and cell ranges refer to the source snapshot and include original cell
// padding, so text edits do not need to normalize untouched cells.
type TableLine struct {
	Range        text.Range
	Pipes        []text.Offset
	Cells        []text.Range
	LeadingPipe  bool
	TrailingPipe bool
}

// Table is the standard GFM table structure at a source range. Lines[0] is
// the header, Lines[1] the delimiter, and later lines are data rows.
type Table struct {
	Range  text.Range
	Lines  []TableLine
	Prefix string
}

// CellRect is an editor-owned rectangular selection expressed in logical row
// coordinates: row 0 is the header and row 1 is the first data row. The GFM
// delimiter row is intentionally omitted from selection coordinates.
type CellRect struct {
	FirstRow, LastRow       int
	FirstColumn, LastColumn int
}

// TableAt returns a table when at falls inside one recognized by the GFM AST.
func (s *Snapshot) TableAt(at text.Offset) (Table, bool) {
	n := s.nodeAt(int(at), func(n ast.Node) bool { _, ok := n.(*east.Table); return ok })
	if n == nil {
		n = s.tableAtLineBoundary(int(at))
	}
	if n == nil {
		return Table{}, false
	}
	start, end, ok := sourceBounds(n)
	if !ok || start < 0 || end > len(s.source) {
		return Table{}, false
	}
	start = strings.LastIndex(s.source[:start], "\n") + 1
	if next := strings.IndexByte(s.source[end:], '\n'); next >= 0 {
		end += next
	}
	table := Table{Range: text.Range{From: text.Offset(start), To: text.Offset(end)}}
	for lineStart := start; lineStart < end; {
		lineEnd := strings.IndexByte(s.source[lineStart:end], '\n')
		if lineEnd < 0 {
			lineEnd = end
		} else {
			lineEnd += lineStart
		}
		contentEnd := lineEnd
		if contentEnd > lineStart && s.source[contentEnd-1] == '\r' {
			contentEnd--
		}
		line := parseTableLine(s.source, lineStart, contentEnd)
		if len(line.Pipes) < 1 {
			return Table{}, false
		}
		table.Lines = append(table.Lines, line)
		if lineStart == start {
			prefixEnd := lineStart
			for prefixEnd < lineEnd && (s.source[prefixEnd] == ' ' || s.source[prefixEnd] == '\t' || s.source[prefixEnd] == '>') {
				prefixEnd++
			}
			table.Prefix = s.source[lineStart:prefixEnd]
		}
		if lineEnd == end {
			break
		}
		lineStart = lineEnd + 1
	}
	if len(table.Lines) < 2 {
		return Table{}, false
	}
	return table, true
}

// tableAtLineBoundary resolves source positions on the leading pipe or
// indentation of a table row. Goldmark's table line segments can begin at the
// first cell rather than at the physical line start, while editing commands
// legitimately address the row at byte zero.
func (s *Snapshot) tableAtLineBoundary(at int) ast.Node {
	if s == nil || s.root == nil || at < 0 || at > len(s.source) {
		return nil
	}
	var found ast.Node
	var visit func(ast.Node)
	visit = func(parent ast.Node) {
		for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
			if _, ok := n.(*east.Table); ok {
				start, end, valid := sourceBounds(n)
				if valid {
					lineStart := strings.LastIndex(s.source[:start], "\n") + 1
					lineEnd := end
					if next := strings.IndexByte(s.source[end:], '\n'); next >= 0 {
						lineEnd += next
					}
					if lineStart <= at && at <= lineEnd {
						found = n
					}
				}
			}
			visit(n)
		}
	}
	visit(s.root)
	return found
}

func parseTableLine(source string, start, end int) TableLine {
	line := TableLine{Range: text.Range{From: text.Offset(start), To: text.Offset(end)}}
	backticks := 0
	for i := start; i < end; i++ {
		switch source[i] {
		case '`':
			j := i + 1
			for j < end && source[j] == '`' {
				j++
			}
			count := j - i
			if backticks == 0 {
				backticks = count
			} else if count == backticks {
				backticks = 0
			}
			i = j - 1
		case '|':
			if backticks == 0 && !escaped(source, i, start) {
				line.Pipes = append(line.Pipes, text.Offset(i))
			}
		}
	}
	if len(line.Pipes) > 0 {
		line.LeadingPipe = strings.TrimSpace(source[start:int(line.Pipes[0])]) == ""
		line.TrailingPipe = strings.TrimSpace(source[int(line.Pipes[len(line.Pipes)-1])+1:end]) == ""
		cellStart, cellEnd := start, end
		if line.LeadingPipe {
			cellStart = int(line.Pipes[0]) + 1
		}
		if line.TrailingPipe {
			cellEnd = int(line.Pipes[len(line.Pipes)-1])
		}
		for i, pipeOffset := range line.Pipes {
			if line.LeadingPipe && i == 0 || line.TrailingPipe && i == len(line.Pipes)-1 {
				continue
			}
			pipe := int(pipeOffset)
			line.Cells = append(line.Cells, text.Range{From: text.Offset(cellStart), To: text.Offset(pipe)})
			cellStart = pipe + 1
		}
		if cellStart <= cellEnd {
			line.Cells = append(line.Cells, text.Range{From: text.Offset(cellStart), To: text.Offset(cellEnd)})
		}
	}
	return line
}

func escaped(source string, at, floor int) bool {
	count := 0
	for i := at - 1; i >= floor && source[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}

// InsertTableRowBefore inserts a blank row before the displayed row — every
// row equal, the header included. Before row zero the blank line becomes the
// header and the old header becomes the first data row, the separator
// staying directly below the header it serves; elsewhere a blank data row
// joins the body. Row len(rows) appends below the last. The caret lands in
// the new row's `column` cell.
func (s *Snapshot) InsertTableRowBefore(at text.Offset, row, column int) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || len(table.Lines) < 2 || row < 0 || row > len(table.Lines)-1 {
		return Plan{}, false
	}
	columns := len(table.Lines[0].Cells)
	if columns == 0 {
		return Plan{}, false
	}
	blank := table.Prefix + "|" + strings.Repeat("   |", columns)
	count := len(table.Lines) - 1
	// Every branch places the new line at spanFrom; the header transfer is
	// the one branch whose span replaces the lines it rearranges.
	var spanFrom, spanTo int
	var insert string
	switch {
	case row == 0:
		// The header transfer: the blank line takes the header's place, the
		// old header becomes the first data row, and the separator travels
		// with the header it serves.
		spanFrom = int(table.Lines[0].Range.From)
		spanTo = s.lineEndWithEOL(table.Lines[1])
		insert = blank + s.EOL() + s.sourceLine(table.Lines[1]) + s.EOL() + s.sourceLine(table.Lines[0])
		if spanTo > int(table.Lines[1].Range.To) {
			// The span absorbed the separator's own end-of-line; the old
			// header line still needs one of its own.
			insert += s.EOL()
		}
	case row < count:
		spanFrom = int(table.Lines[row+1].Range.From)
		spanTo = spanFrom
		insert = blank + s.EOL()
	default:
		// Below the last row: the blank line joins the document the way the
		// line above it ends, newline or not.
		spanFrom = int(table.Lines[count].Range.To)
		spanTo = spanFrom
		if spanFrom < len(s.source) && s.source[spanFrom] == '\r' && spanFrom+1 < len(s.source) && s.source[spanFrom+1] == '\n' {
			spanFrom, spanTo = spanFrom+2, spanFrom+2
			insert = blank + s.EOL()
		} else if spanFrom < len(s.source) && s.source[spanFrom] == '\n' {
			spanFrom, spanTo = spanFrom+1, spanFrom+1
			insert = blank + s.EOL()
		} else {
			insert = s.EOL() + blank
		}
	}
	if column < 0 {
		column = 0
	}
	if column > columns-1 {
		column = columns - 1
	}
	selection := text.Cursor(text.Offset(spanFrom + len(table.Prefix) + 2 + column*4))
	return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(spanFrom), To: text.Offset(spanTo)}, Insert: insert}}, Selection: &selection}, true
}

// DeleteTableRow removes the displayed row — every row equal. Row zero is
// the header transfer: the first data row promotes into its place, with the
// separator directly below the header it now serves.
func (s *Snapshot) DeleteTableRow(at text.Offset, row int) (Plan, bool) {
	return s.DeleteTableRows(at, row, row)
}

// DeleteTableRows removes the displayed rows first..last, inclusive. A
// range covering row zero transfers the header: the first surviving data
// row promotes into it, the separator directly below. A range covering
// every row is refused — the survivor it would need does not exist.
func (s *Snapshot) DeleteTableRows(at text.Offset, first, last int) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || len(table.Lines) < 2 || first < 0 || first > last || last > len(table.Lines)-2 {
		return Plan{}, false
	}
	var from, to int
	var insert string
	if first == 0 {
		// The transfer absorbs the header, the separator and every selected
		// data row; the first surviving data row promotes into the header,
		// the separator directly below it.
		promote := last + 1
		if promote > len(table.Lines)-2 {
			return Plan{}, false
		}
		from = int(table.Lines[0].Range.From)
		to = s.lineEndWithEOL(table.Lines[promote+1])
		insert = s.sourceLine(table.Lines[promote+1]) + s.EOL() + s.sourceLine(table.Lines[1]) + s.EOL()
	} else {
		// Body rows only: their source lines leave, everything else keeps
		// its bytes.
		from = int(table.Lines[first+1].Range.From)
		to = s.lineEndWithEOL(table.Lines[last+1])
	}
	selection := text.Cursor(text.Offset(from))
	return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}, Insert: insert}}, Selection: &selection}, true
}

// lineEndWithEOL is the offset just past a line's end-of-line, or the
// line's end when it is the document's last.
func (s *Snapshot) lineEndWithEOL(line TableLine) int {
	to := int(line.Range.To)
	if to+1 < len(s.source) && s.source[to] == '\r' && s.source[to+1] == '\n' {
		return to + 2
	}
	if to < len(s.source) && s.source[to] == '\n' {
		return to + 1
	}
	return to
}

// sourceLine is one table line's own bytes, prefixes and all.
func (s *Snapshot) sourceLine(line TableLine) string {
	return s.source[int(line.Range.From):int(line.Range.To)]
}

// ReplaceTableCell replaces one cell's complete Markdown source. The caller
// supplies the desired cell content (including any inline Markdown); offsets
// remain within the single text engine document.
func (s *Snapshot) ReplaceTableCell(at text.Offset, sourceRow, column int, value string) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || sourceRow < 0 || sourceRow >= len(table.Lines) || column < 0 || column >= len(table.Lines[sourceRow].Cells) {
		return Plan{}, false
	}
	cell := table.Lines[sourceRow].Cells[column]
	if !validRange(s.source, int(cell.From), int(cell.To)) {
		return Plan{}, false
	}
	insert := preserveCellPadding(s.source, cell, value)
	return Plan{Edits: []text.Edit{{Range: cell, Insert: insert}}}, true
}

// FillTableSelection applies typed text to the first selected cell and clears
// the remaining selected cells in one transaction. It is the source-edit
// portion of rectangular table typing; selection geometry/navigation remains
// owned by the editor engine.
func (s *Snapshot) FillTableSelection(at text.Offset, rect CellRect, value string) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || rect.FirstRow < 0 || rect.LastRow < rect.FirstRow || rect.FirstColumn < 0 || rect.LastColumn < rect.FirstColumn {
		return Plan{}, false
	}
	plan := Plan{}
	for logicalRow := rect.FirstRow; logicalRow <= rect.LastRow; logicalRow++ {
		sourceRow := logicalRow
		if logicalRow > 0 {
			sourceRow++ // skip the GFM delimiter line
		}
		if sourceRow >= len(table.Lines) {
			return Plan{}, false
		}
		line := table.Lines[sourceRow]
		for column := rect.FirstColumn; column <= rect.LastColumn; column++ {
			if column >= len(line.Cells) {
				continue // source rows may be shorter than the table header
			}
			cell := line.Cells[column]
			replacement := ""
			if logicalRow == rect.FirstRow && column == rect.FirstColumn {
				replacement = value
				raw := s.source[int(cell.From):int(cell.To)]
				leading := len(raw) - len(strings.TrimLeft(raw, " \t"))
				selection := text.Cursor(cell.From + text.Offset(leading+len(value)))
				plan.Selection = &selection
			}
			plan.Edits = append(plan.Edits, text.Edit{Range: cell, Insert: preserveCellPadding(s.source, cell, replacement)})
		}
	}
	if len(plan.Edits) == 0 {
		return Plan{}, false
	}
	if err := validatePlan(s.source, plan); err != nil {
		return Plan{}, false
	}
	return plan, true
}

// BackspaceTableColumn removes a matching suffix from every selected data
// cell in one column. It preserves the GFM header/delimiter and leaves cells
// that no longer end with the exact typed suffix unchanged.
func (s *Snapshot) BackspaceTableColumn(at text.Offset, column int, suffix string) (Plan, bool) {
	return s.backspaceTableColumn(at, column, suffix, false)
}

// BackspaceTableColumnIncludingHeader removes a matching suffix from every
// cell, including the header, while always preserving the delimiter row.
func (s *Snapshot) BackspaceTableColumnIncludingHeader(at text.Offset, column int, suffix string) (Plan, bool) {
	return s.backspaceTableColumn(at, column, suffix, true)
}

func (s *Snapshot) backspaceTableColumn(at text.Offset, column int, suffix string, includeHeader bool) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || column < 0 || suffix == "" {
		return Plan{}, false
	}
	plan := Plan{}
	for rowIndex, line := range table.Lines {
		if rowIndex == 1 || rowIndex == 0 && !includeHeader || column >= len(line.Cells) {
			continue
		}
		cell := line.Cells[column]
		raw := s.source[int(cell.From):int(cell.To)]
		trimmedEnd := len(raw) - len(strings.TrimRight(raw, " \t"))
		contentEnd := len(raw) - trimmedEnd
		if contentEnd < len(suffix) || !strings.HasSuffix(raw[:contentEnd], suffix) {
			continue
		}
		from := cell.To - text.Offset(trimmedEnd+len(suffix))
		to := cell.To - text.Offset(trimmedEnd)
		plan.Edits = append(plan.Edits, text.Edit{Range: text.Range{From: from, To: to}, Insert: ""})
	}
	if len(plan.Edits) == 0 {
		return Plan{}, false
	}
	return plan, true
}

func preserveCellPadding(source string, cell text.Range, value string) string {
	raw := source[int(cell.From):int(cell.To)]
	leading := len(raw) - len(strings.TrimLeft(raw, " \t"))
	trailing := len(raw) - len(strings.TrimRight(raw, " \t"))
	if leading+trailing > len(raw) {
		trailing = len(raw) - leading
	}
	return raw[:leading] + value + raw[len(raw)-trailing:]
}

// MoveTableRow moves one data row to another data-row position. Header and
// delimiter rows cannot be moved. The operation replaces only the affected
// contiguous row span and preserves each row's original cell bytes.
func (s *Snapshot) MoveTableRow(at text.Offset, fromRow, toRow int) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || fromRow < 2 || toRow < 2 || fromRow >= len(table.Lines) || toRow >= len(table.Lines) || fromRow == toRow {
		return Plan{}, false
	}
	first, last := min(fromRow, toRow), max(fromRow, toRow)
	from := int(table.Lines[first].Range.From)
	to := int(table.Lines[last].Range.To)
	trailingEOL := false
	if to+1 < len(s.source) && s.source[to] == '\r' && s.source[to+1] == '\n' {
		to += 2
		trailingEOL = true
	} else if to < len(s.source) && s.source[to] == '\n' {
		to++
		trailingEOL = true
	}
	rows := make([]string, 0, last-first+1)
	for row := first; row <= last; row++ {
		line := table.Lines[row]
		rows = append(rows, s.source[int(line.Range.From):int(line.Range.To)])
	}
	moveIndex := fromRow - first
	moveTo := toRow - first
	moving := rows[moveIndex]
	rows = append(rows[:moveIndex], rows[moveIndex+1:]...)
	rows = append(rows, "")
	copy(rows[moveTo+1:], rows[moveTo:])
	rows[moveTo] = moving
	insert := strings.Join(rows, s.EOL())
	if trailingEOL {
		insert += s.EOL()
	}
	return Plan{Edits: []text.Edit{{Range: text.Range{From: text.Offset(from), To: text.Offset(to)}, Insert: insert}}}, true
}

// InsertTableColumn inserts an empty column at a zero-based cell position.
// Existing cell bytes remain untouched; only a delimiter/cell boundary is
// inserted into each source line.
func (s *Snapshot) InsertTableColumn(at text.Offset, column int) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok {
		return Plan{}, false
	}
	columns := len(table.Lines[0].Cells)
	if column < 0 || column > columns {
		return Plan{}, false
	}
	plan := Plan{}
	for rowIndex, line := range table.Lines {
		if len(line.Cells) != columns {
			return Plan{}, false
		}
		replacement := rebuildTableLine(s.source, line, column, true, rowIndex == 1)
		plan.Edits = append(plan.Edits, text.Edit{Range: line.Range, Insert: replacement})
	}
	if err := validatePlan(s.source, plan); err != nil {
		return Plan{}, false
	}
	return plan, true
}

// DeleteTableColumn removes one zero-based column while preserving every
// other cell's exact source bytes and the table's outer pipe style.
func (s *Snapshot) DeleteTableColumn(at text.Offset, column int) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok {
		return Plan{}, false
	}
	columns := len(table.Lines[0].Cells)
	if column < 0 || column >= columns || columns < 2 {
		return Plan{}, false
	}
	plan := Plan{}
	for rowIndex, line := range table.Lines {
		if len(line.Cells) != columns {
			return Plan{}, false
		}
		replacement := rebuildTableLine(s.source, line, column, false, rowIndex == 1)
		plan.Edits = append(plan.Edits, text.Edit{Range: line.Range, Insert: replacement})
	}
	if err := validatePlan(s.source, plan); err != nil {
		return Plan{}, false
	}
	return plan, true
}

func rebuildTableLine(source string, line TableLine, column int, insert bool, delimiter bool) string {
	if len(line.Pipes) == 0 {
		return source[line.Range.From:line.Range.To]
	}
	var b strings.Builder
	lineStart := int(line.Range.From)
	if line.LeadingPipe {
		b.WriteString(source[lineStart : int(line.Pipes[0])+1])
	} else if len(line.Cells) > 0 {
		b.WriteString(source[lineStart:int(line.Cells[0].From)])
	}
	written := 0
	for i := 0; i < len(line.Cells); i++ {
		if insert && i == column {
			if written > 0 {
				b.WriteByte('|')
			}
			if delimiter {
				b.WriteString(" --- ")
			} else {
				b.WriteString("   ")
			}
			written++
		}
		if !insert && i == column {
			continue
		}
		if written > 0 {
			b.WriteByte('|')
		}
		cell := line.Cells[i]
		b.WriteString(source[int(cell.From):int(cell.To)])
		written++
	}
	if insert && column == len(line.Cells) {
		if written > 0 {
			b.WriteByte('|')
		}
		if delimiter {
			b.WriteString(" --- ")
		} else {
			b.WriteString("   ")
		}
	}
	if line.TrailingPipe {
		b.WriteByte('|')
		b.WriteString(source[int(line.Pipes[len(line.Pipes)-1])+1 : int(line.Range.To)])
	}
	return b.String()
}

// AlignTableColumn rewrites one GFM delimiter cell and leaves other line
// bytes untouched. Alignment is one of "none", "left", "center", "right".
func (s *Snapshot) AlignTableColumn(at text.Offset, column int, alignment string) (Plan, bool) {
	table, ok := s.TableAt(at)
	if !ok || len(table.Lines) < 2 {
		return Plan{}, false
	}
	if column < 0 || column >= len(table.Lines[1].Cells) {
		return Plan{}, false
	}
	cell := table.Lines[1].Cells[column]
	value := "---"
	switch alignment {
	case "none":
	case "left":
		value = ":---"
	case "center":
		value = ":---:"
	case "right":
		value = "---:"
	default:
		return Plan{}, false
	}
	return Plan{Edits: []text.Edit{{Range: cell, Insert: " " + value + " "}}}, true
}
