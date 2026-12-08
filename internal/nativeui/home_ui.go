package nativeui

import (
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/vaulthome"
	shellui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/shell"
)

// homePageMargin is the overview page's side margin, either side of the grid.
const homePageMargin float32 = 24

// renderCollectionHome draws the overview of the selected collection. It is
// not a tab: the tab strip stays visible above it and no tab is active.
func (a *App) renderCollectionHome(c *ui.Context, pane ui.Rect) {
	if a == nil || c == nil {
		return
	}
	collection, _ := a.activeCollectionModel()
	cards, count, revision := a.homeCardList()
	mode := vaulthome.Grid
	if a.homeMode == int(vaulthome.List) {
		mode = vaulthome.List
	}
	// The page is named the way the type's sidebar row is: a renamed type
	// keeps one name wherever the reader meets it.
	title := a.typeLabel(collection)
	// The tree's own judgment of where a drag in flight would land, only
	// while the tree is the panel showing: a stale answer from a panel
	// since swapped would shrink copies over a sidebar that is not there.
	folderDrop := ""
	if a.panelOpen && a.panel == shellui.SurfaceFiles {
		folderDrop = a.sidebarDrop.OverPath
	}
	model := vaulthome.ViewModel{
		Title: title, CountLabel: i18n.WorkspaceNoteCount(count),
		// The shell measured the content pane; the grid lays out against it
		// instead of measuring its own page, which is zero until the first
		// frame has been laid out.
		Width: max(pane.W-2*homePageMargin, 0),
		Mode:  mode, Search: a.homeSearch, Scroll: &a.homeScroll, ScrollIndicator: &a.homeScrollIndicator,
		Grid:              &a.homeGrid,
		ScrollEdge:        a.headerFadeEnabled(),
		SearchPlaceholder: i18n.CollectionSearchPlaceholder(),
		Cards:             cards,
		Revision:          revision,
		EmptyTitle:        i18n.CollectionEmptyTitle(),
		EmptyMessage:      i18n.CollectionEmptyMessage(),
		NewLabel:          i18n.CollectionNewNote(),
		OpenLabel:         i18n.CollectionOpenFile(),
		MoveFolders:       a.moveVaultFolders,
		FolderDrop:        folderDrop,
	}
	vaulthome.Render(c, model, func(action vaulthome.Action) {
		switch action.Kind {
		case vaulthome.OpenNote:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case vaulthome.CopyPath:
			a.copyVaultPath(action.Path)
		case vaulthome.CopyLink:
			a.copyVaultLink(action.Path, action.Label)
		case vaulthome.Reveal:
			a.revealInSidebar(action.Path)
		case vaulthome.MoveInto:
			a.moveVaultItem(action.Path, action.TargetPath)
		case vaulthome.Trash:
			a.trashVaultItem(action.Path)
		case vaulthome.SetGrid:
			a.homeMode = int(vaulthome.Grid)
			a.invalidate()
		case vaulthome.SetList:
			a.homeMode = int(vaulthome.List)
			a.invalidate()
		case vaulthome.SearchChanged:
			a.homeSearch = action.Query
			a.homeScroll = ui.ScrollState{}
			a.homeGrid = vaulthome.GridState{}
			a.invalidate()
		case vaulthome.NewNote:
			if a.root != "" {
				a.newFileIn(a.activeDirectory())
			} else {
				a.newDoc()
			}
		case vaulthome.OpenFile:
			a.openFileDialog()
		}
	})
}
