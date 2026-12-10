package shell

import (
	"github.com/egoist/mygo/ui"

	tabsui "github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
)

// tabsState owns the strip's interaction state: its scroll, the reorder in
// flight, the pill's press and hover, the join a frame chose, and the preview
// card with the page snapshots it draws.
type tabsState struct {
	scroll ui.ScrollState
	// drag is the strip's reorder in flight: the tab out of the flow and
	// the gap where it would land.
	drag tabsui.DragState
	// press is the pill's squeeze while it is held, pressed what the
	// strip reported this frame, and hover the pill the pointer rests on;
	// preview owns the card's dwell, slide and leave grace.
	press   tabsui.Press
	pressed tabsui.Pressed
	hold    tabPressState
	hover   tabsui.Hover
	// join is the chosen pill this frame, which the editor's own surface
	// reads to grow the joined tab's tongue under it.
	join    tabsui.Join
	preview tabPreviewState
	// snapshots keeps the page canvases of the tab under the pointer
	// and the few it just left, so returning to one is one image draw. It is
	// bounded; a snapshot is only ever taken on a miss, inside the card's
	// paint.
	snapshots tabPreviewSnapshots
}
