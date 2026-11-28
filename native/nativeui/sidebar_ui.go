package nativeui

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	library "muse/nativeui/workbench/features/library"
	"muse/nativeui/workbench/features/sidebar"
	shellui "muse/nativeui/workbench/framework/shell"
)

// renderSidebar projects the collection model onto the redesigned sidebar.
func (a *App) renderSidebar(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	model := sidebar.ViewModel{
		AppName:    "Muse",
		VaultName:  filepath.Base(a.root),
		ShowAI:     a.settingsPanel != nil && a.settingsPanel.Runtime().AIEnabled,
		Labels:     sidebar.DefaultLabels(),
		ScrollEdge: a.headerFadeEnabled(), Scroll: &a.sidebarScroll,
	}
	if model.VaultName == "." || model.VaultName == string(filepath.Separator) {
		model.VaultName = "Muse"
	}
	model.Labels.Types = locales.CollectionTypes()
	model.Labels.Notes = locales.CollectionNotes()
	model.Labels.EmptyNotes = locales.CollectionEmptyNotes()

	selectedNote := ""
	if !a.homeVisible {
		if relative, ok := a.vaultRelativePath(a.documentPath()); ok {
			selectedNote = relative
		}
	}
	for _, collection := range a.librarySnapshot.Collections {
		if collection.Kind == library.Folder {
			// Folders are a way through the vault, not types of note; the
			// sidebar lists types under their own heading.
			continue
		}
		model.Collections = append(model.Collections, sidebar.Collection{
			ID: collection.ID, Label: a.collectionLabel(collection),
			Icon: a.collectionIcon(collection), Selected: collection.ID == a.activeCollection,
		})
	}
	for _, collection := range a.librarySnapshot.Types {
		model.Types = append(model.Types, sidebar.Collection{
			ID: collection.ID, Label: a.collectionLabel(collection),
			Icon: a.collectionIcon(collection), Selected: collection.ID == a.activeCollection,
		})
	}
	for _, note := range a.librarySnapshot.NotesFor(a.activeCollection) {
		model.Notes = append(model.Notes, sidebar.Note{
			Path: note.Path, Title: note.Title, Icon: a.noteIcon(note),
			Selected: selectedNote != "" && note.Path == selectedNote,
		})
	}
	sidebar.Render(c, model, func(action sidebar.Action) {
		switch action.Kind {
		case sidebar.SelectCollection:
			a.selectCollection(action.CollectionID)
		case sidebar.OpenNote:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case sidebar.Search:
			a.openWorkspaceSearch()
		case sidebar.NewNote:
			if a.root != "" {
				a.newFileIn(a.activeDirectory())
			} else {
				a.newDoc()
			}
		case sidebar.NewFolder:
			if a.root != "" {
				a.newFolderIn(a.root)
			}
		case sidebar.Settings:
			a.openSettings()
		case sidebar.ToggleAI:
			a.togglePanel(shellui.SurfaceAgent)
		case sidebar.OpenFolder:
			a.openFolderDialog()
		case sidebar.OpenFile:
			a.openFileDialog()
		case sidebar.ToggleOutline:
			a.togglePanel(shellui.SurfaceOutline)
		}
	})
}

func (a *App) absoluteVaultPath(relative string) (string, bool) {
	if a == nil || a.root == "" || strings.TrimSpace(relative) == "" {
		return "", false
	}
	return filepath.Join(a.root, filepath.FromSlash(relative)), true
}
