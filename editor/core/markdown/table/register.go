package table

import "strings"

// Register is a detached table selection copied for clipboard or Vim put.
// Its cell data is private so callers cannot mutate a pending register after
// creating it.
type Register struct {
	axis         Axis
	rows         [][]string
	alignments   []Alignment
	header       []string
	whole        bool
	region       bool
	sourceHeader bool
}

// NewRegister builds a detached copy of a selected table value.
func NewRegister(axis Axis, rows [][]string, alignments []Alignment, header []string, whole, region, sourceHeader bool) *Register {
	return &Register{
		axis: axis, rows: cloneRows(rows), alignments: append([]Alignment(nil), alignments...),
		header: append([]string(nil), header...), whole: whole, region: region, sourceHeader: sourceHeader,
	}
}

func (r Register) Axis() Axis         { return r.axis }
func (r Register) Whole() bool        { return r.whole }
func (r Register) Region() bool       { return r.region }
func (r Register) SourceHeader() bool { return r.sourceHeader }

// Rows returns a detached copy of the selected table rows.
func (r Register) Rows() [][]string { return cloneRows(r.rows) }

// Alignments returns a detached copy of the selected column alignments.
func (r Register) Alignments() []Alignment { return append([]Alignment(nil), r.alignments...) }

// Header returns the source table header when the selection excludes it.
func (r Register) Header() []string { return append([]string(nil), r.header...) }

// Matrix returns the copied cell data in the shape used by table operations.
func (r Register) Matrix() Matrix {
	return Matrix{Cells: cloneRows(r.rows), Alignments: append([]Alignment(nil), r.alignments...)}
}

// RowsWithHeader returns the source header followed by copied rows when the
// register represents selected rows below that header.
func (r Register) RowsWithHeader() [][]string {
	rows := cloneRows(r.rows)
	if len(r.header) > 0 {
		rows = append([][]string{append([]string(nil), r.header...)}, rows...)
	}
	return rows
}

// Markdown serializes a copied table selection as Markdown table text.
func (r Register) Markdown() string {
	rows := r.rows
	if r.region && len(rows) > 0 {
		return serializeRegisterRows(rows, r.alignments)
	}
	if len(r.header) > 0 {
		rows = append([][]string{r.header}, rows...)
	}
	return serializeRegisterRows(rows, r.alignments)
}

func serializeRegisterRows(rows [][]string, alignments []Alignment) string {
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteByte('|')
		for _, cell := range row {
			b.WriteByte(' ')
			b.WriteString(cell)
			b.WriteString(" |")
		}
		if i == 0 {
			b.WriteString("\n|")
			for col := range row {
				separator := "---"
				if col < len(alignments) {
					switch alignments[col] {
					case AlignmentLeft:
						separator = ":---"
					case AlignmentCenter:
						separator = ":---:"
					case AlignmentRight:
						separator = "---:"
					}
				}
				b.WriteString(" " + separator + " |")
			}
		}
	}
	return b.String()
}

func cloneRows(rows [][]string) [][]string {
	if rows == nil {
		return nil
	}
	clone := make([][]string, len(rows))
	for i := range rows {
		clone[i] = append([]string(nil), rows[i]...)
	}
	return clone
}
