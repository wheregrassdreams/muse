package blockcopy

import (
	"html"
	"strings"
)

// TableBlock is a rectangular block of cells. HTML and MarkdownText override the
// generated forms when the renderer already has better output (inline bold,
// source alignment); Rows is what TSV and Plain always use.
type TableBlock struct {
	Rows         [][]string
	Header       bool
	HTML         string
	MarkdownText string
}

func (t TableBlock) Flavours(ctx CopyContext) []Flavour {
	var out []Flavour
	if ctx.Styled {
		out = append(out, withKind(RichText, Flavour{Text: t.html()}))
	}
	out = append(out, withKind(TSV, Flavour{Text: t.tsv()}))
	out = append(out, withKind(Markdown, Flavour{Text: t.markdown()}))
	out = append(out, withKind(Plain, Flavour{Text: t.tsv()}))
	return out
}

func (TableBlock) CopyLabel() string { return "Copied table" }

func (t TableBlock) html() string {
	if t.HTML != "" {
		return t.HTML
	}
	if len(t.Rows) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<table>")
	body := t.Rows
	if t.Header && len(body) > 0 {
		b.WriteString("<thead><tr>")
		for _, cell := range body[0] {
			b.WriteString("<th>")
			b.WriteString(htmlCell(cell))
			b.WriteString("</th>")
		}
		b.WriteString("</tr></thead>")
		body = body[1:]
	}
	b.WriteString("<tbody>")
	for _, row := range body {
		b.WriteString("<tr>")
		for _, cell := range row {
			b.WriteString("<td>")
			b.WriteString(htmlCell(cell))
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return b.String()
}

func htmlCell(cell string) string {
	cell = html.EscapeString(cell)
	cell = strings.ReplaceAll(cell, "\r\n", "<br>")
	cell = strings.ReplaceAll(cell, "\n", "<br>")
	return strings.ReplaceAll(cell, "\r", "<br>")
}

// tsv writes one record per line and one field per cell. A tab or newline
// inside a cell would break that shape, so it becomes a space: a spreadsheet
// shows the words in one cell rather than splitting the table.
func (t TableBlock) tsv() string {
	var b strings.Builder
	for i, row := range t.Rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		for j, cell := range row {
			if j > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(tsvCell(cell))
		}
	}
	return b.String()
}

func tsvCell(cell string) string {
	cell = strings.ReplaceAll(cell, "\r\n", " ")
	cell = strings.ReplaceAll(cell, "\n", " ")
	cell = strings.ReplaceAll(cell, "\r", " ")
	return strings.ReplaceAll(cell, "\t", " ")
}

// markdown writes a pipe table. Markdown requires a header row, so the first
// row is one even when the selection was body-only, which is also what the
// editor's table register does.
func (t TableBlock) markdown() string {
	if t.MarkdownText != "" {
		return t.MarkdownText
	}
	if len(t.Rows) == 0 {
		return ""
	}
	cols := 0
	for _, row := range t.Rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return ""
	}
	var b strings.Builder
	writeRow := func(row []string) {
		b.WriteByte('|')
		for c := 0; c < cols; c++ {
			b.WriteString(" ")
			if c < len(row) {
				b.WriteString(markdownCell(row[c]))
			}
			b.WriteString(" |")
		}
	}
	writeRow(t.Rows[0])
	b.WriteString("\n|")
	for c := 0; c < cols; c++ {
		b.WriteString(" --- |")
	}
	for _, row := range t.Rows[1:] {
		b.WriteByte('\n')
		writeRow(row)
	}
	return b.String()
}

func markdownCell(cell string) string {
	cell = strings.ReplaceAll(cell, "|", "\\|")
	cell = strings.ReplaceAll(cell, "\r\n", "<br>")
	cell = strings.ReplaceAll(cell, "\n", "<br>")
	return strings.ReplaceAll(cell, "\r", "<br>")
}
