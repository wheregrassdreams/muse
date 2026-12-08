package editor

import (
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
)

// TableSnapshot is a detached, read-only copy of one Markdown table for a
// full-window preview. It owns strings only: no parser leaf, no source range,
// no selection, so the preview may outlive the edit that produced it.
//
// HeaderRows counts the source rows that belong to the table header. A GFM
// table always has exactly one (the alignment delimiter line is not a row),
// and zero is left for a host that builds a snapshot without one.
type TableSnapshot struct {
	Cells      [][]string
	Alignments []tablemodel.Alignment
	HeaderRows int
}

// Rows returns the snapshot's row count.
func (s TableSnapshot) Rows() int { return len(s.Cells) }

// Columns returns the widest row's cell count. Ragged source rows are padded
// to it with empty cells when the snapshot is taken.
func (s TableSnapshot) Columns() int {
	cols := 0
	for _, row := range s.Cells {
		cols = max(cols, len(row))
	}
	return cols
}

// previewTableSnapshot copies the whole table at lineStart for the preview. The
// caret plays no part: the snapshot covers every row including the header,
// and a table whose source is showing snapshots the same cells.
func (e *Editor) previewTableSnapshot(lineStart int) (TableSnapshot, bool) {
	if e == nil {
		return TableSnapshot{}, false
	}
	view, ok := (editorTableHost{editor: e}).TableView(lineStart)
	if !ok || len(view.Rows) == 0 {
		return TableSnapshot{}, false
	}
	cols := 0
	for _, row := range view.Rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return TableSnapshot{}, false
	}
	grid := tablemodel.Grid{LineStart: view.LineStart, Rows: len(view.Rows), Cols: cols}
	region := grid.Region(
		tablemodel.Cell{Row: 0, Col: 0},
		tablemodel.Cell{Row: len(view.Rows) - 1, Col: cols - 1},
		true,
	)
	if region == nil {
		return TableSnapshot{}, false
	}
	matrix, ok := tablemodel.CopyRegion(view, *region)
	if !ok {
		return TableSnapshot{}, false
	}
	// CopyRegion already allocates detached cells; copying the slices here
	// keeps the snapshot independent of its own caller as well.
	cells := make([][]string, len(matrix.Cells))
	for i, row := range matrix.Cells {
		cells[i] = append([]string(nil), row...)
	}
	return TableSnapshot{
		Cells:      cells,
		Alignments: append([]tablemodel.Alignment(nil), matrix.Alignments...),
		HeaderRows: 1,
	}, true
}

// previewTable hands a detached whole-table snapshot to the host's preview
// surface. It reports false when the host has no preview or lineStart is not
// a table.
func (e *Editor) previewTable(lineStart int) bool {
	if e == nil || e.opts.OnTablePreview == nil {
		return false
	}
	snapshot, ok := e.previewTableSnapshot(lineStart)
	if !ok {
		return false
	}
	e.opts.OnTablePreview(snapshot)
	return true
}
