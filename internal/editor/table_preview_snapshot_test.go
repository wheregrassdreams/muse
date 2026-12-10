package editor

import (
	"reflect"
	"strings"
	"testing"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

const previewTableSource = "Before.\n\n" +
	"| Name | Value | Note |\n" +
	"| :--- | :---: | ---: |\n" +
	"| a \\| b | 1 |\n" +
	"| 中文 | 2 | a longer cell |\n" +
	"\nAfter.\n"

func snapshotOf(t *testing.T, h *harness, table *leaf) TableSnapshot {
	t.Helper()
	var got TableSnapshot
	var calls int
	opts := h.e.Options()
	opts.OnTablePreview = func(snapshot TableSnapshot) {
		got, calls = snapshot, calls+1
	}
	h.e.SetOptions(opts)
	if !h.e.previewTable(table.lineStart) {
		t.Fatal("previewTable reported no table")
	}
	if calls != 1 {
		t.Fatalf("OnTablePreview called %d times", calls)
	}
	return got
}

func TestTablePreviewSnapshotCopiesHeaderRaggedRowsAndAlignments(t *testing.T) {
	h := newHarness(t, previewTableSource)
	table := documentTestTable(t, h.e)
	snapshot := snapshotOf(t, h, table)
	if want := []string{"Name", "Value", "Note"}; !reflect.DeepEqual(snapshot.Cells[0], want) {
		t.Fatalf("header = %q, want %q", snapshot.Cells[0], want)
	}
	if snapshot.HeaderRows != 1 {
		t.Fatalf("header rows = %d, want 1", snapshot.HeaderRows)
	}
	if len(snapshot.Cells) != 3 {
		t.Fatalf("rows = %d, want header plus two body rows: %q", len(snapshot.Cells), snapshot.Cells)
	}
	if got := snapshot.Cells[1][0]; got != `a \| b` {
		t.Fatalf("escaped pipe cell = %q, want the source text", got)
	}
	if len(snapshot.Cells[1]) != 3 || snapshot.Cells[1][2] != "" {
		t.Fatalf("ragged row = %q, want three cells padded with an empty one", snapshot.Cells[1])
	}
	if got := snapshot.Cells[2][0]; got != "中文" {
		t.Fatalf("CJK cell = %q", got)
	}
	wantAlign := []tablemodel.Alignment{tablemodel.AlignmentLeft, tablemodel.AlignmentCenter, tablemodel.AlignmentRight}
	if !reflect.DeepEqual(snapshot.Alignments, wantAlign) {
		t.Fatalf("alignments = %v, want %v", snapshot.Alignments, wantAlign)
	}
	if snapshot.Rows() != 3 || snapshot.Columns() != 3 {
		t.Fatalf("snapshot shape = %d × %d", snapshot.Rows(), snapshot.Columns())
	}
}

func TestTablePreviewSnapshotIgnoresTheCaret(t *testing.T) {
	h := newHarness(t, previewTableSource)
	table := documentTestTable(t, h.e)
	inside := snapshotOf(t, h, table)

	h.caretAt(len(h.e.Source()))
	outside := snapshotOf(t, h, table)
	if !reflect.DeepEqual(inside, outside) {
		t.Fatalf("caret changed the snapshot:\n inside %q\n outside %q", inside.Cells, outside.Cells)
	}
}

func TestTablePreviewSnapshotIsDetachedFromLaterEdits(t *testing.T) {
	h := newHarness(t, previewTableSource)
	table := documentTestTable(t, h.e)
	snapshot := snapshotOf(t, h, table)
	before := snapshot.Cells[1][0]

	offset := strings.Index(h.e.Source(), `a \| b`)
	if offset < 0 {
		t.Fatal("escaped cell not found in the source")
	}
	h.caretAt(offset + 1)
	h.typ("X")
	h.frame()
	if !strings.Contains(h.e.Source(), "aX") {
		t.Fatalf("the test edit did not reach the source: %q", h.e.Source())
	}
	if got := snapshot.Cells[1][0]; got != before {
		t.Fatalf("snapshot cell changed after an edit: %q, want %q", got, before)
	}
	if got := snapshotOf(t, h, table).Cells[1][0]; got == before {
		t.Fatalf("a new snapshot still holds the old text %q", got)
	}
}

func TestTablePreviewOptionIgnoresNonTableLines(t *testing.T) {
	h := newHarness(t, previewTableSource)
	calls := 0
	opts := h.e.Options()
	opts.OnTablePreview = func(TableSnapshot) { calls++ }
	h.e.SetOptions(opts)
	if h.e.previewTable(0) {
		t.Fatal("previewTable accepted a paragraph line")
	}
	if calls != 0 {
		t.Fatalf("OnTablePreview called %d times for a paragraph", calls)
	}
}

func TestTablePreviewActionOpensTheWholeTableFromTheHoverRow(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| one | two |\n\nAfter.\n"
	h := newHarness(t, src)
	var got TableSnapshot
	opts := h.e.Options()
	opts.OnTablePreview = func(snapshot TableSnapshot) { got = snapshot }
	h.e.SetOptions(opts)
	h.frame()
	table := documentTestTable(t, h.e)
	h.tt.Move(h.e.colX+40, table.y+20-h.e.scroll.Y)
	h.frame()
	action, ok := h.tt.Find(i18n.EditorTablePreviewAction())
	if !ok {
		t.Fatalf("the table hover row has no preview action; texts=%v", h.tt.Texts())
	}
	h.tt.ClickAt(action.X+action.W/2, action.Y+action.H/2)
	h.frame()
	if len(got.Cells) != 2 || got.Cells[0][0] != "甲" || got.Cells[1][1] != "two" {
		t.Fatalf("preview snapshot = %q, want the header and body rows", got.Cells)
	}
	if h.e.Source() != src {
		t.Fatalf("previewing changed the source: %q", h.e.Source())
	}
}
