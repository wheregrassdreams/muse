// Package tablepreview renders one Markdown table in the shared full-window
// viewer: an opaque paper plate under the transparent table, a read-only
// grid whose cells keep their inline Markdown styling, and text selection
// whose copy is the displayed plain text as tab-separated cells and
// newline-separated rows.
//
// It owns no editor state. The editor hands it a detached Snapshot through
// Options.OnTablePreview; the app hosts it behind hosting.ModalOverlay, and
// internal/ui/preview/viewer supplies the scrim, chrome, gestures and selection.
package tablepreview

import (
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
)

// Snapshot is the detached table a preview draws. Cells are the raw source
// cell text including inline Markdown (layout parses each cell once and paints
// its styled spans), row-major and including the header row; ragged source
// rows are padded with empty cells by the editor's snapshot. Alignments is
// indexed by column and may be shorter than a row. HeaderRows is the number
// of leading rows drawn with the header weight (one for a GFM table).
//
// The preview copies the snapshot again when it is opened, so later edits to
// the document (or to the caller's slices) cannot change what it shows.
type Snapshot struct {
	Cells      [][]string
	Alignments []tablemodel.Alignment
	HeaderRows int
}

// Rows returns the number of body and header rows.
func (s Snapshot) Rows() int { return len(s.Cells) }

// Columns returns the widest row's cell count.
func (s Snapshot) Columns() int {
	cols := 0
	for _, row := range s.Cells {
		cols = max(cols, len(row))
	}
	return cols
}

// clone detaches every slice in the snapshot.
func (s Snapshot) clone() Snapshot {
	cells := make([][]string, len(s.Cells))
	for i, row := range s.Cells {
		cells[i] = append([]string(nil), row...)
	}
	return Snapshot{
		Cells:      cells,
		Alignments: append([]tablemodel.Alignment(nil), s.Alignments...),
		HeaderRows: s.HeaderRows,
	}
}
