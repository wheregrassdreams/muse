package nativeui

import (
	"github.com/egoist/mygo/ui"

	"muse/locales"
	library "muse/nativeui/workbench/features/library"
	"muse/nativeui/workbench/features/vaulthome"
	windowcontrols "muse/nativeui/workbench/framework/shell/windowcontrols"
)

// renderCollectionHome draws the overview of the selected collection. It is
// not a tab: the tab strip stays visible above it and no tab is active.
func (a *App) renderCollectionHome(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	collection, _ := a.activeCollectionModel()
	notes := a.activeCollectionNotes()
	cards := make([]vaulthome.Card, 0, len(notes))
	for _, note := range notes {
		cards = append(cards, a.homeCard(note))
	}
	mode := vaulthome.Grid
	if a.homeMode == int(vaulthome.List) {
		mode = vaulthome.List
	}
	title := collection.Label
	if collection.ID != "" {
		title = a.collectionLabel(collection)
	}
	model := vaulthome.ViewModel{
		Title: title, CountLabel: locales.WorkspaceNoteCount(len(notes)),
		Mode: mode, Search: a.homeSearch, Scroll: &a.homeScroll, Grid: &a.homeGrid,
		ScrollEdge: a.headerFadeEnabled(),
		EdgeFade: func(c *ui.Context, headerHeight, scrollY float32) {
			windowcontrols.RenderHeaderFade(c, &a.headerFadeCache, true, headerHeight, scrollY, c.Theme().Background)
		},
		SearchPlaceholder: locales.CollectionSearchPlaceholder(),
		Cards:             cards,
		EmptyTitle:        locales.CollectionEmptyTitle(),
		EmptyMessage:      locales.CollectionEmptyMessage(),
		NewLabel:          locales.CollectionNewNote(),
		OpenLabel:         locales.CollectionOpenFile(),
		MoveFolders:       a.moveVaultFolders,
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

var _ = library.IDAll
