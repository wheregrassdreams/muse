package noteeditor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/workspace"
)

// AnchorNote names the document a preview anchor belongs to. A saved note is
// its path; a new one has none until its first save, and the pane that holds
// it is the only identity it has.
func AnchorNote(commands Commands, pane workspace.PaneID) string {
	if commands != nil {
		if path := commands.Snapshot().Path; path != "" {
			return path
		}
	}
	return "pane:" + string(pane)
}

// PointerOffset maps a window point to a source offset in the editor. It
// returns 0 when the point is outside the document or no editor is available.
func PointerOffset(commands Commands, x, y float32) int {
	if commands == nil {
		return 0
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		return 0
	}
	if offset := navigation.OffsetAt(x, y); offset >= 0 {
		return offset
	}
	return 0
}

// RangeRectFor resolves a source range to the window rect the editor's current
// layout gives it.
func RangeRectFor(commands Commands, from, to int) (ui.Rect, bool) {
	if commands == nil {
		return ui.Rect{}, false
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		return ui.Rect{}, false
	}
	return navigation.RangeRect(from, to)
}
