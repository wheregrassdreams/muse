package noteeditor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/workspace"
)

func TestAnchorNoteUsesPathOrPaneIdentity(t *testing.T) {
	if got := AnchorNote(nil, workspace.PaneID("pane-2")); got != "pane:pane-2" {
		t.Fatalf("nil commands anchor = %q", got)
	}
}

func TestPointerOffsetFallsBackToZero(t *testing.T) {
	if got := PointerOffset(nil, 10, 10); got != 0 {
		t.Fatalf("nil commands offset = %d", got)
	}
}

func TestRangeRectForWithoutCommands(t *testing.T) {
	if _, ok := RangeRectFor(nil, 0, 4); ok {
		t.Fatal("nil commands resolved a rect")
	}
}

var _ = ui.Rect{}
