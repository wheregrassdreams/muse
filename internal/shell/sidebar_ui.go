package shell

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	documentsave "github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/vault/files"
)

// renderSidebar projects the collection model and the vault's tree onto the
// redesigned sidebar.
func (a *App) renderSidebar(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	a.surfaces.navIconAnchor = ui.Element{}
	// An empty vault has no folder name: filepath.Base("") is ".", which is not
	// a name and not a path either.
	vaultName, vaultPath := "", ""
	if a.root != "" {
		vaultName, vaultPath = a.vaultShownName(), a.root
	}
	model := sidebar.ViewModel{
		AppName:    "Tarn",
		VaultName:  vaultName,
		VaultPath:  vaultPath,
		ShowAI:     a.features.settings != nil && a.features.settings.Runtime().AIEnabled,
		Width:      a.panelState.panelWidth,
		Labels:     sidebar.DefaultLabels(),
		ScrollEdge: a.headerFadeEnabled(), Scroll: &a.sidebar.scroll,
		ScrollIndicator:  &a.sidebar.scrollIndicator,
		ScrollBar:        &a.sidebar.barDrag,
		TypesCollapsed:   a.sidebar.typesCollapsed,
		QueriesCollapsed: a.sidebar.queriesCollapsed,
		FoldersCollapsed: a.sidebar.foldersCollapsed,
		TreeReflow:       &a.sidebar.reflow,
		Drop:             &a.sidebar.drop,
		MoveFolders:      a.moveVaultFolders,
		Rename:           a.renameState.inline,
	}
	if model.VaultName == "." || model.VaultName == string(filepath.Separator) {
		model.VaultName = "Tarn"
	}
	model.Labels.Types = i18n.CollectionTypes()
	model.Labels.Folders = i18n.SidebarFolders()
	model.Labels.EmptyTree = i18n.SidebarEmptyFolders()

	selectedNote := a.selectedTreeNote()
	if selectedNote != "" {
		a.revealSidebarNote(selectedNote)
	}
	pickerPath := ""
	if a.surfaces.navIconPicker != nil && a.surfaces.navIconPicker.IsOpen() {
		pickerPath = a.surfaces.navIconPicker.Snapshot().Path
	}
	for _, collection := range a.library.snapshot.Collections {
		face := collectionFaceFor(collection.Kind)
		if !face.inSidebar {
			// Folders are a way through the vault, not types of note; the
			// sidebar lists types under their own heading.
			continue
		}
		// A counted collection carries how much it holds; the other rows stay
		// bare, because a number on Recent or Archive says nothing a glance at
		// the list does not.
		count := 0
		if face.counted {
			count = len(collection.Notes)
		}
		model.Collections = append(model.Collections, sidebar.Collection{
			ID: collection.ID, Label: a.collectionLabel(collection),
			Icon: a.collectionIcon(collection), Selected: collection.ID == a.library.activeCollection,
			Count: count,
		})
	}
	for _, collection := range a.library.snapshot.Queries {
		// A query row is named by its document's title and carries the query
		// mark; its ID is the same collection ID selection uses.
		model.Queries = append(model.Queries, sidebar.Collection{
			ID: collection.ID, Label: a.collectionLabel(collection),
			Icon: a.collectionIcon(collection), Selected: collection.ID == a.library.activeCollection,
		})
	}
	for _, collection := range a.library.snapshot.Types {
		projected := sidebar.Collection{
			ID: collection.ID, Label: a.typeLabel(collection),
			Icon: a.typeRowIcon(collection), Selected: collection.ID == a.library.activeCollection,
		}
		// A type's icon picker edits the store key that is the collection ID,
		// so the row the picker belongs to is found the same way a tree row's
		// is: by the path the open picker holds.
		if pickerPath != "" && pickerPath == collection.ID {
			projected.Anchor = func(line ui.Element) { a.surfaces.navIconAnchor = line }
		}
		model.Types = append(model.Types, projected)
	}
	model.Tree = a.sidebarTreeRows(selectedNote)
	sidebar.Render(c, model, func(action sidebar.Action) {
		switch action.Kind {
		case sidebar.SelectCollection:
			a.selectCollection(action.CollectionID)
		case sidebar.ExpandFolder:
			a.expandSidebarFolder(action.Path)
		case sidebar.OpenNote:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case sidebar.ToggleFolder:
			a.toggleSidebarFolder(action.Path)
		case sidebar.CopyPath:
			a.copyVaultPath(action.Path)
		case sidebar.CopyLink:
			a.copyVaultLink(action.Path, action.Label)
		case sidebar.NewNoteIn:
			if destination, ok := a.absoluteVaultPath(action.Path); ok {
				a.newFileIn(destination)
			}
		case sidebar.NewFolderIn:
			if destination, ok := a.absoluteVaultPath(action.Path); ok {
				a.newFolderIn(destination)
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
		case sidebar.MoveInto:
			a.moveVaultItem(action.Path, action.TargetPath)
		case sidebar.ArchiveNote:
			// The archive row is a view of the notes' own `archived` field,
			// so the drop writes the field and the row follows.
			a.assignNoteProperty([]string{action.Path}, "archived", "true")
		case sidebar.AssignType:
			// The type row's label is how its type displays; writing it joins
			// the note to the group without renaming the others.
			value := action.Label
			if strings.TrimSpace(value) == "" {
				value = action.CollectionID
			}
			a.assignNoteProperty([]string{action.Path}, "type", value)
		case sidebar.Trash:
			a.trashVaultItem(action.Path)
		case sidebar.ToggleQueries:
			a.sidebar.queriesCollapsed = !a.sidebar.queriesCollapsed
			a.invalidate()
		case sidebar.ToggleTypes:
			a.sidebar.typesCollapsed = !a.sidebar.typesCollapsed
			a.invalidate()
		case sidebar.ToggleFolders:
			a.sidebar.foldersCollapsed = !a.sidebar.foldersCollapsed
			a.invalidate()
		case sidebar.Settings:
			a.openSettings()
		case sidebar.ToggleAI:
			a.selectPanel(shellui.SurfaceAgent)
		case sidebar.OpenFolder:
			a.openFolderDialog()
		case sidebar.OpenFile:
			a.openFileDialog()
		case sidebar.ToggleOutline:
			a.selectPanel(shellui.SurfaceOutline)
		case sidebar.InvokeContextCommand:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.routeExplorerAction(explorer.Action{
					Kind: explorer.InvokeContextCommand, ID: absolute, CommandID: explorer.CommandID(action.CommandID),
				})
			}
		case sidebar.ChangeTypeIcon:
			a.openTypeIconPicker(action.CollectionID)
		case sidebar.RenameType:
			a.beginTypeRename(action.CollectionID)
		case sidebar.RenameTypeEverywhere:
			a.openTypeRenameEverywhere(action.CollectionID)
		case sidebar.RenameTreeRow:
			a.beginTreeRename(action.Path)
		case sidebar.RenameVault:
			a.beginVaultRename()
		case sidebar.RenameDraft:
			a.updateRenameDraft(action.Label)
		case sidebar.CommitRename:
			a.commitRename(action.Label)
		case sidebar.CancelRename:
			a.cancelRename()
		}
	})
}

// selectedTreeNote is the vault-relative document the tree marks as open. It
// is the shown document whether the pane renders a note or a picture: an image
// tab keeps its row selected exactly as a note tab does, instead of dropping
// the selection because an editor path does not exist.
func (a *App) selectedTreeNote() string {
	if a == nil || a.home.visible {
		return ""
	}
	relative, ok := a.vaultRelativePath(a.activeDocumentPath())
	if !ok {
		return ""
	}
	return relative
}

// sidebarTreeRows projects the vault's file tree onto the sidebar's rows. The
// explorer controller owns expansion and the row cache; the sidebar only draws
// what it is given.
func (a *App) sidebarTreeRows(selected string) []sidebar.TreeRow {
	if a == nil || a.root == "" || a.features.fileTree == nil {
		return nil
	}
	rows := a.features.fileTree.Rows(a.root, explorer.CatalogPort{
		Children:    a.catalogChildren,
		VisibleFile: doctypes.IsVisibleWorkspacePath,
		Pending:     a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready,
		Revision:    a.workspace.vaultSnapshot.FilesRevision,
	})
	result := make([]sidebar.TreeRow, 0, len(rows))
	pickerPath := ""
	if a.surfaces.navIconPicker != nil && a.surfaces.navIconPicker.IsOpen() {
		pickerPath = a.surfaces.navIconPicker.Snapshot().Path
	}
	for _, row := range rows {
		relative, ok := a.vaultRelativePath(row.Path)
		if !ok {
			continue
		}
		title := filepath.Base(row.Path)
		if !row.Directory && doctypes.IsMarkdownPath(row.Path) {
			// A note shows its name, not the file's extension.
			title = strings.TrimSuffix(title, filepath.Ext(title))
		}
		projected := sidebar.TreeRow{
			Path: relative, Title: title, Depth: row.Depth,
			Directory: row.Directory, Expanded: a.features.fileTree.IsExpanded(row.Path),
			Selected: selected != "" && relative == selected,
			Icon:     a.treeIcon(row.Path, row.Directory),
			ContextCommands: []sidebar.ContextCommand{
				{ID: string(explorer.CommandChangeIcon), Label: i18n.FilesChangeIcon(), Enabled: true},
			},
		}
		if row.Directory {
			projected.Count = a.directChildCount(row.Path)
		} else if doctypes.IsImagePath(relative) {
			// The tree row's slot carries the picture itself once it is ready;
			// the row's chosen icon stays as the fallback.
			projected.Thumbnail = a.thumbnailFor(row.Path)
		}
		if pickerPath != "" && pickerPath == relative {
			projected.Anchor = func(line ui.Element) { a.surfaces.navIconAnchor = line }
		}
		result = append(result, projected)
	}
	return result
}

// directChildCount is how many items the tree would show directly under an
// absolute directory: notes and subfolders, under the same visibility filter
// as the tree. It reads the directory catalog, which memoizes per revision,
// rather than walking the vault a second time.
func (a *App) directChildCount(directory string) int {
	// Catalog entries are vault-relative, so project them from the vault root
	// as the tree's own rows are.
	return len(explorer.ProjectChildren(a.root, a.catalogChildren(directory), doctypes.IsVisibleWorkspacePath))
}

// revealSidebarNote opens the folders around a note the first time the note
// becomes active, so the tree shows where the document is. A folder the user
// closes afterwards stays closed: the reveal only runs when the document
// changes.
func (a *App) revealSidebarNote(relative string) {
	if a == nil || a.features.fileTree == nil || relative == "" || a.panelState.treeRevealedFor == relative {
		return
	}
	a.panelState.treeRevealedFor = relative
	for dir := path.Dir(relative); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
		if absolute, ok := a.absoluteVaultPath(dir); ok {
			a.features.fileTree.SetExpanded(absolute, true)
		}
	}
}

// toggleSidebarFolder opens or closes one tree folder in place.
// expandSidebarFolder opens one closed folder for good, as a drag resting on
// it does: the tree keeps it open afterwards, so the next drop needs no wait.
func (a *App) expandSidebarFolder(relative string) {
	if a == nil || a.features.fileTree == nil {
		return
	}
	absolute, ok := a.absoluteVaultPath(relative)
	if !ok {
		return
	}
	a.features.fileTree.SetExpanded(absolute, true)
	a.sidebar.drop = sidebar.DropState{}
	a.invalidate()
}

func (a *App) toggleSidebarFolder(relative string) {
	if a == nil || a.features.fileTree == nil {
		return
	}
	absolute, ok := a.absoluteVaultPath(relative)
	if !ok {
		return
	}
	a.features.fileTree.SetExpanded(absolute, !a.features.fileTree.IsExpanded(absolute))
	a.invalidate()
}

// catalogChildren supplies Explorer with the vault's current catalog, in the
// vocabulary of its rows.
func (a *App) catalogChildren(directory string) []explorer.CatalogEntry {
	useCases := a.vaultFileUseCases()
	entries := useCases.CatalogChildren(a.workspace.vault, a.storage.directoryCatalog, directory, files.CatalogVersion{
		Ready: a.workspace.vaultSnapshot.CatalogReady, Revision: a.workspace.vaultSnapshot.FilesRevision,
	})
	result := make([]explorer.CatalogEntry, len(entries))
	for i, entry := range entries {
		kind := explorer.CatalogFile
		if entry.Kind == files.EntryDirectory {
			kind = explorer.CatalogDirectory
		}
		result[i] = explorer.CatalogEntry{Path: entry.Path, Kind: kind}
	}
	return result
}

// treeIcon is the tree's own icon: a chosen one when the folder or file has
// it, a note for Markdown, a plain page for anything else.
func (a *App) treeIcon(path string, directory bool) *ui.SVG {
	if a.surfaces.navIconPicker != nil {
		if id := a.surfaces.navIconPicker.IconID(path); id != "" {
			if icon, ok := componenticons.Lookup(id); ok {
				return icon
			}
		}
	}
	if directory {
		return componenticons.Folder()
	}
	if doctypes.IsMarkdownPath(path) {
		return componenticons.Note()
	}
	return componenticons.File()
}

func (a *App) absoluteVaultPath(relative string) (string, bool) {
	if a == nil || a.root == "" || strings.TrimSpace(relative) == "" {
		return "", false
	}
	return filepath.Join(a.root, filepath.FromSlash(relative)), true
}

// noteProperties is the one backend a note-property mutation goes through:
// the reconcile use case, which routes a note an editing session holds
// through that session's own source and an unopened note through the vault
// store. No caller decides between the two.
func (a *App) noteProperties() *files.NoteProperties {
	if a.storage.noteProps == nil && a.storage.fileOperations != nil {
		a.storage.noteProps = files.NewNoteProperties(a.storage.fileOperations, notePropertiesSessions(a.metadataEditorsFor))
	}
	return a.storage.noteProps
}

type notePropertiesSessions func(string) []documentsave.MetadataSource

func (f notePropertiesSessions) MetadataEditors(absPath string) []documentsave.MetadataSource {
	return f(absPath)
}

// assignNoteProperty applies one frontmatter property to vault-relative
// paths and lets the views follow: the watcher re-indexes the written files,
// and the archive and type counts are views of these fields.
func (a *App) assignNoteProperty(paths []string, key, value string) {
	if a == nil || a.root == "" {
		return
	}
	properties := a.noteProperties()
	changed := false
	for _, rel := range paths {
		absolute, ok := a.absoluteVaultPath(rel)
		if !ok {
			continue
		}
		if err := properties.SetProperty(a.root, absolute, key, value); err != nil {
			a.notice(i18n.NotePropertyFailed(err.Error()))
			continue
		}
		changed = true
	}
	if changed {
		a.invalidate()
	}
}

// metadataEditorsFor is the reconcile port's session half: the live editors
// of every window whose pane shows the note. Panes name documents by their
// vault-relative path, but a document opened by absolute path carries an
// absolute one, so both shapes are resolved before they are compared — a
// miss must mean "no session holds it", never "the path looked different".
// More than one owner is reported as such, so the reconcile can refuse an
// ambiguous note instead of silently writing behind a session's back.
func (a *App) metadataEditorsFor(absPath string) []documentsave.MetadataSource {
	if a == nil || a.root == "" || strings.TrimSpace(absPath) == "" {
		return nil
	}
	target := filepath.Clean(absPath)
	seen := map[*windowSession]bool{}
	var owners []documentsave.MetadataSource
	sessions := append([]*windowSession{a.windowing.viewing, a.windowing.focused}, a.windowing.sessions...)
	for _, session := range sessions {
		if session == nil || seen[session] {
			continue
		}
		seen[session] = true
		tab, ok := a.sessionTab(session)
		if !ok {
			continue
		}
		for _, pane := range tab.Panes() {
			if pane.Document.Path == "" {
				continue
			}
			panePath := pane.Document.Path
			if !filepath.IsAbs(panePath) {
				panePath = filepath.Join(a.root, filepath.FromSlash(panePath))
			}
			if filepath.Clean(panePath) == target {
				if commands := a.noteEditorFor(session); commands != nil {
					owners = append(owners, commands)
					break
				}
			}
		}
	}
	return owners
}

// activeSessionMetadataSource pins the property workflow to the session that
// shows the active document — the session the properties panel sits beside is
// that document's live editor. Untitled documents have no path to resolve and
// report false; their caller keeps its own editor route.
func (a *App) activeSessionMetadataSource() (documentsave.MetadataSource, bool) {
	docPath := a.documentPath()
	if docPath == "" {
		return nil, false
	}
	abs := docPath
	if !filepath.IsAbs(abs) {
		resolved, ok := a.absoluteVaultPath(abs)
		if !ok {
			return nil, false
		}
		abs = resolved
	}
	owners := a.metadataEditorsFor(abs)
	if len(owners) == 1 {
		return owners[0], true
	}
	return nil, false
}
