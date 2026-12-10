package shell

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dnd"
	"github.com/wheregrassdreams/tarn/internal/ui/drag/dragdrop"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// sidebarState owns the sidebar's scroll and bar press, its folded sections,
// the tree's drag and drop state, and the vault path the tree has selected.
type sidebarState struct {
	scroll ui.ScrollState
	// scrollIndicator keeps the sidebar's bar on screen only while a real
	// offset change is recent. The lane in the view reserves the bar's width
	// whenever the list overflows, so a bar appearing never narrows a row and
	// a bar fading never widens one.
	scrollIndicator scrollbar.Indicator
	// barDrag is the list bar's press in flight.
	barDrag sidebar.BarDrag
	// typesCollapsed, queriesCollapsed and foldersCollapsed fold a sidebar
	// section's rows away behind its label, as Craft's folder heading does.
	typesCollapsed   bool
	queriesCollapsed bool
	foldersCollapsed bool
	// reflow slides the tree rows that a drop, an open folder or a removed
	// note pushed aside.
	reflow dnd.Reflow
	// drop holds the drag a tree folder is springing open for, so a drop can
	// reach a folder inside a closed one.
	drop sidebar.DropState
	// dragItem is the vault item a tree drag carries.
	dragItem dragdrop.VaultItem
	// selectedPath is the vault path the tree and the shell's commands share.
	selectedPath string
}
