package editor

import (
	"testing"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
)

// The editor keeps a canonical cell view; tablemodel.Selection is the wire
// value shared with commands and history. The codec must round-trip every
// shape without growing a second source of truth.
func TestTableSelectionViewRoundTripsEngineValue(t *testing.T) {
	cases := []*tableSelection{
		{lineStart: 10, anchorRow: 0, anchorCol: 0, focusRow: 0, focusCol: 0, cellRegion: true, axis: tableCells, right: true, origin: tablemodel.SelectionOriginText},
		{lineStart: 10, anchorRow: 1, anchorCol: 2, focusRow: 3, focusCol: 1, cellRegion: true, axis: tableCells, right: false, origin: tablemodel.SelectionOriginVisualText},
		{lineStart: 20, anchorRow: 2, focusRow: 4, axis: tableRows, activeRow: 4, right: true, origin: tablemodel.SelectionOriginTable},
		{lineStart: 20, anchorCol: 3, focusCol: 1, axis: tableColumns, activeRow: 2, right: false, origin: tablemodel.SelectionOriginTable},
		{lineStart: 20, anchorRow: 0, anchorCol: 0, focusRow: 5, focusCol: 3, cellRegion: true, axis: tableWhole, right: true, origin: tablemodel.SelectionOriginText},
	}
	for _, want := range cases {
		wire := tableSelectionSnapshot(want)
		if wire == nil {
			t.Fatalf("snapshot of %+v is nil", want)
		}
		got := tableSelectionFromSnapshot(wire)
		if got == nil {
			t.Fatalf("restore of %+v is nil", wire)
		}
		if got.lineStart != want.lineStart || got.cellRegion != want.cellRegion || got.axis != want.axis ||
			got.anchorRow != want.anchorRow || got.anchorCol != want.anchorCol ||
			got.focusRow != want.focusRow || got.focusCol != want.focusCol ||
			got.activeRow != want.activeRow || got.right != want.right || got.origin != want.origin {
			t.Fatalf("round trip %+v -> %+v", want, got)
		}
		if got.firstIndex() != want.firstIndex() || got.lastIndex() != want.lastIndex() ||
			got.anchorIndex() != want.anchorIndex() || got.activeIndex() != want.activeIndex() {
			t.Fatalf("derived bounds changed in round trip %+v -> %+v", want, got)
		}
	}
}
