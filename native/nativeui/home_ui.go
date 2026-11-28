package nativeui

import (
	"github.com/egoist/mygo/ui"

	"muse/locales"
	library "muse/nativeui/workbench/features/library"
	"muse/nativeui/workbench/features/vaulthome"
	shellui "muse/nativeui/workbench/framework/shell"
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
		doc := a.previewDoc(note)
		cards = append(cards, vaulthome.Card{
			Path: note.Path, Title: note.Title, Tags: note.Tags,
			Doc: doc, Meta: note.Folder, Preview: a.previewOptions(note),
		})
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
		HeaderInset:       shellui.HeaderInset(a.panelW, a.panelWidth),
		ScrollEdge:        a.headerFadeEnabled(),
		SearchPlaceholder: locales.CollectionSearchPlaceholder(),
		Cards:             cards,
		EmptyTitle:        locales.CollectionEmptyTitle(),
		EmptyMessage:      locales.CollectionEmptyMessage(),
		NewLabel:          locales.CollectionNewNote(),
		OpenLabel:         locales.CollectionOpenFile(),
	}
	vaulthome.Render(c, model, func(action vaulthome.Action) {
		switch action.Kind {
		case vaulthome.OpenNote:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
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
