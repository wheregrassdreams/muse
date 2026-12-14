package shell

import (
	"github.com/egoist/mygo/ui"
	documentsave "github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	chromehost "github.com/wheregrassdreams/tarn/internal/shell/chrome"
	"github.com/wheregrassdreams/tarn/internal/shell/features/explorer"
	"github.com/wheregrassdreams/tarn/internal/shell/features/linkpeek"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	mdoc "github.com/wheregrassdreams/tarn/markdown/render"
	"github.com/wheregrassdreams/tarn/vault/files"
	"path"
	"path/filepath"
	"strings"
)

// Hosts wiring: readers/assembly for window-level retained hosts; root owns their state.

// newChromeHost builds the window's title-band host over the readers that
// window follows: its size and title bar, its sidebar host's widths and
// reveal, and the two app decisions the band reserves room for (which dock
// the strip is in, and whether the inspector toggle stands in the band).
func (a *App) newChromeHost(host *window.FrameHost, session *window.Session) *chromehost.Host {
	sidebarHost := host.SidebarHost()
	placement := activeInspectorTogglePlacement()
	win, bar := window.ChromeWindow(), window.ChromeBar()
	return chromehost.New(chromehost.Inputs{
		Window: win, Bar: bar,
		PanelOpen:            window.ChromePanelOpen(sidebarHost),
		PanelReveal:          window.ChromePanelReveal(sidebarHost, win, bar),
		LeadingSidebarWidth:  window.ChromeSidebarWidth(sidebarHost, sidebar.Leading),
		TrailingSidebarWidth: window.ChromeSidebarWidth(sidebarHost, sidebar.Trailing),
		TabsInside: chromeReader[bool](func() bool {
			return !a.chromeTabsOutside(session)
		}),
		InspectorOpen:        window.ChromeInspectorOpen(sidebarHost),
		BandMin:              appearance.ChromeBand,
		TabHeight:            appearance.ChromeBand,
		TabGap:               8,
		CanvasInset:          appearance.CanvasInset,
		LeadingAppWidth:      window.ChromeLeadingAppWidth(),
		TrailingAppWidth:     window.ChromeTrailingAppWidth(placement),
		InspectorToggleWidth: appearance.ToggleSize,
		ToggleInset:          window.ChromeToggleInset(),
	})
}

// chromeReader adapts an app function to the band's reader interface. The
// function is read inside the band's Dynamic, so whatever it reads is tracked
// there; Peek runs the same function, because the app's state is a plain value
// rather than a signal.
type chromeReader[T any] func() T

func (r chromeReader[T]) Get() T {
	if r == nil {
		var zero T
		return zero
	}
	return r()
}

func (r chromeReader[T]) Peek() T { return r.Get() }

// chromeTabsOutside is the band's dock decision for the window being drawn:
// the same expression windowFrame uses, so the band's TabsInside and the
// canvas's TabsOutside cannot disagree.
func (a *App) chromeTabsOutside(session *window.Session) bool {
	surface := a.mainSurface(session)
	if a.override != nil {
		surface.Kind = *a.override
	}
	return surface.Kind == window.Document || !a.panelState.tabsInside
}

// sidebarHostConfig is the window's opening sidebar state: the persisted
// preference, or (with no preference yet) open at the host's fitted width.
func (a *App) sidebarHostConfig() sidebar.Config {
	open, width := true, float64(0)
	if a != nil && a.features.settings != nil {
		open, width = a.features.settings.SidebarPreference()
	}
	trailing := sidebar.DefaultLimits(sidebar.Trailing)
	trailing.Default = layout.InspectorColumnWidth(
		propertypanel.SheetWidth, appearance.CanvasInset, layout.DefaultSeam, appearance.FrameInsets().Right)
	return sidebar.Config{
		Leading:  sidebar.DefaultLimits(sidebar.Leading),
		Trailing: trailing,
		Default:  sidebar.Persisted{Open: open, Width: float32(width)},
	}
}

// sidebarHost is the window's sidebar host: the one owner of open, width,
// reveal and surface for that window.
func (a *App) sidebarHost(session *window.Session) *sidebar.Host {
	w := a.windowHostFor(session)
	if w == nil {
		return nil
	}
	return w.SidebarHost()
}

// sidebarState reads one window's leading sidebar as this frame sees it.
func (a *App) sidebarState(session *window.Session) sidebar.State {
	if h := a.sidebarHost(session); h != nil {
		return h.State(sidebar.Leading)
	}
	return sidebar.State{Open: true, Width: 268, Reveal: 268}
}

// panelOpen reports the current window's sidebar state for the app's own
// queries (menu checks, the outline row, the header). Outside a frame that is
// the focused window, so a second window never reads the first one's host.
func (a *App) panelOpen() bool { return a.sidebarState(a.activeSession()).Open }

// sidebarReveal is the animated width the current window's header and canvas
// left inset follow.
func (a *App) sidebarReveal() float32 { return a.sidebarState(a.activeSession()).Reveal }

// renderSidebar projects the collection model and the vault's tree onto the
// redesigned sidebar.
func (a *App) renderSidebar(session *window.Session) {
	if a == nil || a.sidebarRev == nil {
		a.renderSidebarNow(session)
		return
	}
	ui.Dynamic(func() {
		a.sidebarRev.Get()
		a.renderSidebarNow(session)
	})
}

// sidebarWidth is the leading sidebar's animated frame width as a reader. The
// feature lays its brand row out from it; a reveal follows it through a
// binding, not a rebuild.
func (a *App) sidebarWidth(session *window.Session) ui.Reader[float32] {
	if h := a.sidebarHost(session); h != nil {
		return h.Width(sidebar.Leading)
	}
	return sidebar.FixedWidth(268)
}

func (a *App) renderSidebarNow(session *window.Session) {
	c := ui.Current()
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
		Width:      a.sidebarWidth(session),
		Labels:     sidebar.DefaultLabels(),
		ScrollEdge: a.headerFadeEnabled(), Scroll: a.sidebar.scroll,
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
	sidebar.RenderView(model, func(action sidebar.Action) {
		switch action.Kind {
		case sidebar.SelectCollection:
			a.selectCollection(action.CollectionID)
		case sidebar.ExpandFolder:
			a.expandSidebarFolder(action.Path)
		case sidebar.OpenNote:
			a.refreshSidebar()
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case sidebar.ToggleFolder:
			a.refreshSidebar()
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
			a.selectPanel(window.SurfaceAgent)
		case sidebar.OpenFolder:
			a.openFolderDialog()
		case sidebar.OpenFile:
			a.openFileDialog()
		case sidebar.ToggleOutline:
			a.selectPanel(window.SurfaceOutline)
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
	// The tree state is the source of truth, but the sidebar is retained:
	// expanding a folder rebuilds its rows, while a repaint alone leaves the
	// children unbuilt. Ask for the build, then the frame.
	a.sidebar.drop = sidebar.DropState{}
	a.refreshSidebar()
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
	// The sidebar is retained: a repaint alone does not build the children a
	// folder just gained or drop the ones it lost. Ask for the build too, as
	// the drag's spring-open does.
	a.refreshSidebar()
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
	seen := map[*window.Session]bool{}
	var owners []documentsave.MetadataSource
	sessions := append([]*window.Session{a.windowing.viewing, a.windowing.focused}, a.windowing.sessions...)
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

// refreshLibrary rebuilds the collection-first projection only when the vault
// revision or the recent list changed. The projection is pure; this method
// owns the cache key and invalidation of derived previews.
func (a *App) refreshLibrary() {
	if a == nil {
		return
	}
	recents := a.libraryRecentPaths()
	recentKey := strings.Join(recents, "\n")
	if a.library.ready && a.library.root == a.root &&
		a.library.filesRevision == a.workspace.vaultSnapshot.FilesRevision &&
		a.library.indexRevision == a.workspace.vaultSnapshot.IndexRevision &&
		a.library.recentKey == recentKey {
		return
	}
	var port library.VaultPort
	if a.workspace.vault != nil {
		port = a.workspace.vault
	}
	a.library.snapshot = library.Build(a.root, port, recents)
	a.library.root = a.root
	a.library.filesRevision = a.workspace.vaultSnapshot.FilesRevision
	a.library.indexRevision = a.workspace.vaultSnapshot.IndexRevision
	a.library.recentKey = recentKey
	a.library.ready = true
	a.previewDocs = make(map[string]*mdoc.Doc)
	a.home.cards = make(map[homeCardKey]vaulthome.Card)
	// A rebuilt snapshot changes the projection even when its revisions did
	// not move, as a new recent list does: the overview's caches re-derive.
	a.home.viewReady = false
	a.home.filterReady = false
	if _, ok := a.library.snapshot.Collection(a.library.activeCollection); !ok {
		a.library.activeCollection = library.IDRecent
		if _, ok := a.library.snapshot.Collection(a.library.activeCollection); !ok {
			a.library.activeCollection = library.IDAll
		}
	}
	// A rename does not outlive the type it edits: a snapshot without it has
	// no row to hold the field.
	if a.renameState.inline != nil && a.renameState.inline.Kind == sidebar.RenameKindType {
		if _, ok := a.library.snapshot.Collection(a.renameState.inline.ID); !ok {
			a.renameState.inline = nil
		}
	}
}

// libraryRecentPaths is the overview's Recent collection: notes only, because
// that collection is by definition a list of notes ("Inbox", "All notes",
// "Recent"). Pictures are recent documents too, but they are shown by the
// search pane's recent list rather than projected as note cards here.
func (a *App) libraryRecentPaths() []string {
	if a == nil || a.storage.recents == nil {
		return nil
	}
	entries := a.storage.recents.LiveNotes(a.root, 8)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if relative, ok := a.vaultRelativePath(entry.Path); ok {
			paths = append(paths, relative)
		}
	}
	return paths
}

func (a *App) markRecent(path string) {
	if a == nil || a.storage.recents == nil || strings.TrimSpace(path) == "" {
		return
	}
	_ = a.storage.recents.Add(path, false)
}

// selectCollection is the navigation entry point for the collection-first
// sidebar. It returns to the overview even when notes are already open.
func (a *App) selectCollection(id string) {
	if a == nil || strings.TrimSpace(id) == "" {
		return
	}
	// Selecting is a navigation into the collection's model: rebuild the
	// library first so a selection made after the vault changed is judged
	// against the current set, not the one the last frame built.
	a.refreshLibrary()
	if _, ok := a.library.snapshot.Collection(id); !ok {
		return
	}
	a.library.activeCollection = id
	a.home.visible = true
	if a.editorVisible != nil {
		a.editorVisible.Set(false)
	}
	a.home.search = ""
	a.refreshSidebar()
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	a.home.scroll = ui.NewScrollState()
	a.home.grid = vaulthome.GridState{}
	a.invalidate()
}

func (a *App) showHome() {
	if a == nil {
		return
	}
	a.home.visible = true
	if a.editorVisible != nil {
		a.editorVisible.Set(false)
	}
	a.invalidate()
}

func (a *App) activeDirectory() string {
	if a == nil {
		return ""
	}
	collection, ok := a.activeCollectionModel()
	if !ok {
		return a.root
	}
	face := collectionFaceFor(collection.Kind)
	if !face.folderScoped || collection.Folder == "" {
		return a.root
	}
	return filepath.Join(a.root, collection.Folder)
}

// homeViewKey identifies one projection of the overview's cards: the
// collection at a vault revision, under a search text, in a presentation.
type homeViewKey struct {
	root       string
	collection string
	files      uint64
	index      uint64
	search     string
	mode       int
}

// homeFilterKey identifies the notes a search left. It is a prefix of the
// view key so a growing query can narrow the previous result instead of
// scanning the whole collection again.
type homeFilterKey struct {
	root       string
	collection string
	files      uint64
	index      uint64
	query      string
}

func (a *App) activeCollectionModel() (library.Collection, bool) {
	if a == nil {
		return library.Collection{}, false
	}
	return a.library.snapshot.Collection(a.library.activeCollection)
}

// homeCardList returns the overview's cards, its note count and a revision
// that changes with them. A frame reuses the slice it built the frame before:
// the collection is filtered and projected only when the vault revision, the
// search text, the mode or the collection changes.
func (a *App) homeCardList() (cards []vaulthome.Card, count int, revision uint64) {
	key := a.overviewKey()
	if a.home.viewReady && a.home.viewKey == key {
		return a.home.viewCards, a.home.viewCount, a.home.viewRevision
	}
	notes := a.filteredHomeNotes(key)
	cards = make([]vaulthome.Card, len(notes))
	for i := range notes {
		cards[i] = a.homeCard(notes[i])
		cards[i].Variant = i
	}
	a.home.viewKey = key
	a.home.viewCards = cards
	a.home.viewCount = len(notes)
	a.home.viewReady = true
	a.home.viewRevision++
	return cards, len(notes), a.home.viewRevision
}

func (a *App) overviewKey() homeViewKey {
	return homeViewKey{
		root: a.root, collection: a.library.activeCollection,
		files: a.library.filesRevision, index: a.library.indexRevision,
		search: searchKey(a.home.search), mode: a.home.mode,
	}
}

// searchKey is the text a search matches: trimmed, in the case the filter
// compares in. The cache keys on it, so "Note" and "note " are one query.
func searchKey(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

// activeCollectionNotes is the collection's notes under the current search.
// It is cached by revision and query; a frame never rescans the collection.
func (a *App) activeCollectionNotes() []library.Note {
	key := a.overviewKey()
	return a.filteredHomeNotes(key)
}

// filteredHomeNotes returns the notes of the key's collection that its search
// keeps. The last result is reused when the query only grew, so each keystroke
// narrows what the previous one matched rather than walking every note again.
func (a *App) filteredHomeNotes(key homeViewKey) []library.Note {
	fkey := homeFilterKey{
		root: key.root, collection: key.collection,
		files: key.files, index: key.index, query: key.search,
	}
	if a.home.filterReady && a.home.filterKey == fkey {
		return a.home.filterNotes
	}
	var base []library.Note
	reuse := a.home.filterReady &&
		a.home.filterKey.root == fkey.root &&
		a.home.filterKey.collection == fkey.collection &&
		a.home.filterKey.files == fkey.files &&
		a.home.filterKey.index == fkey.index &&
		strings.HasPrefix(fkey.query, a.home.filterKey.query)
	if reuse {
		base = a.home.filterNotes
	} else {
		base = a.library.snapshot.NotesFor(key.collection)
	}
	notes := base
	if key.search != "" {
		notes = make([]library.Note, 0, len(base))
		for _, note := range base {
			if strings.Contains(strings.ToLower(note.Title), key.search) ||
				strings.Contains(strings.ToLower(note.Body), key.search) {
				notes = append(notes, note)
			}
		}
	}
	a.home.filterKey = fkey
	a.home.filterNotes = notes
	a.home.filterReady = true
	return notes
}

// collectionFace is the UI policy for one collection Kind: how it is named
// and drawn, whether the sidebar lists it, whether it carries a note count,
// and whether a new note made from it belongs inside its folder. The face
// lives in nativeui, not in library, because copy and icons are presentation.
type collectionFace struct {
	label        func(library.Collection) string
	icon         func(*App, library.Collection) *ui.SVG
	inSidebar    bool
	counted      bool
	folderScoped bool
}

// collectionFaces is the one place a Kind's presentation is decided: a new
// Kind is added here rather than to five switches.
var collectionFaces = map[library.Kind]collectionFace{
	library.Inbox: {
		label: func(library.Collection) string { return i18n.CollectionInbox() },
		icon:  staticCollectionIcon(componenticons.Inbox), inSidebar: true, counted: true,
	},
	library.All: {
		label: func(library.Collection) string { return i18n.CollectionAll() },
		icon:  staticCollectionIcon(componenticons.AllNotes), inSidebar: true, counted: true,
	},
	library.Recent: {
		label: func(library.Collection) string { return i18n.CollectionRecent() },
		icon:  staticCollectionIcon(componenticons.Clock), inSidebar: true,
	},
	library.Archive: {
		label: func(library.Collection) string { return i18n.CollectionArchive() },
		icon:  staticCollectionIcon(componenticons.Archive), inSidebar: true,
	},
	library.Folder: {
		label: plainCollectionLabel, icon: folderCollectionIcon,
		inSidebar: false, folderScoped: true,
	},
	library.Type: {
		label: plainCollectionLabel,
		icon:  staticCollectionIcon(componenticons.File), inSidebar: true,
	},
	library.Query: {
		label: plainCollectionLabel,
		icon:  staticCollectionIcon(componenticons.Search), inSidebar: true,
	},
}

// defaultCollectionFace keeps an unregistered Kind readable and listed, drawn
// as a folder and uncounted, matching the switches this table replaced.
var defaultCollectionFace = collectionFace{
	label: plainCollectionLabel, icon: folderCollectionIcon, inSidebar: true,
}

// collectionFaceFor resolves a Kind's policy, falling back to the plain face
// so a Kind the table does not know still renders.
func collectionFaceFor(kind library.Kind) collectionFace {
	if face, ok := collectionFaces[kind]; ok {
		return face
	}
	return defaultCollectionFace
}

// plainCollectionLabel is the authored label a folder, type or query carries.
func plainCollectionLabel(collection library.Collection) string { return collection.Label }

// staticCollectionIcon adapts a fixed glyph to a face's icon policy.
func staticCollectionIcon(icon func() *ui.SVG) func(*App, library.Collection) *ui.SVG {
	return func(*App, library.Collection) *ui.SVG { return icon() }
}

// folderCollectionIcon is a folder collection's navigation icon, which is
// per-path policy rather than a fixed glyph.
func folderCollectionIcon(a *App, collection library.Collection) *ui.SVG {
	if a != nil && a.surfaces.navIconPicker != nil && collection.Folder != "" {
		if icon := a.surfaces.navIconPicker.IconForPath(filepath.Join(a.root, collection.Folder), true); icon != nil {
			return icon
		}
	}
	return componenticons.Folder()
}

func (a *App) collectionLabel(collection library.Collection) string {
	return collectionFaceFor(collection.Kind).label(collection)
}

func (a *App) collectionIcon(collection library.Collection) *ui.SVG {
	return collectionFaceFor(collection.Kind).icon(a, collection)
}

func (a *App) noteIcon(note library.Note) *ui.SVG {
	if a == nil || a.surfaces.navIconPicker == nil || note.Path == "" {
		return componenticons.Note()
	}
	absolute := filepath.Join(a.root, filepath.FromSlash(note.Path))
	if id := a.surfaces.navIconPicker.IconID(absolute); id != "" {
		if icon, ok := componenticons.Lookup(id); ok {
			return icon
		}
	}
	return componenticons.Note()
}

// homeCardKey identifies one note's overview projection at a library
// revision. A new snapshot clears the cache, and the revisions also keep a
// still-rendered old card from being served after the snapshot moved on.
type homeCardKey struct {
	path          string
	filesRevision uint64
	indexRevision uint64
}

// homeCard returns the overview card for a note, parsing and preparing its
// preview only once per library revision instead of once per frame.
func (a *App) homeCard(note library.Note) vaulthome.Card {
	key := homeCardKey{path: note.Path, filesRevision: a.library.filesRevision, indexRevision: a.library.indexRevision}
	if card, ok := a.home.cards[key]; ok {
		return card
	}
	card := vaulthome.Card{
		Path: note.Path, Title: note.Title, Tags: note.Tags,
		Doc: a.previewDoc(note), Meta: note.Folder, Preview: a.previewOptions(note),
	}
	if a.home.cards == nil {
		a.home.cards = make(map[homeCardKey]vaulthome.Card)
	}
	a.home.cards[key] = card
	return card
}

func (a *App) previewDoc(note library.Note) *mdoc.Doc {
	if a.previewDocs == nil {
		a.previewDocs = make(map[string]*mdoc.Doc)
	}
	if doc, ok := a.previewDocs[note.Path]; ok {
		return doc
	}
	doc := mdoc.Parse(linkpeek.PreviewSource(note.Body, 0))
	a.previewDocs[note.Path] = doc
	return doc
}

// previewOptions is the hover-preview environment reused by overview cards:
// the same image resolution and read-only Markdown pipeline, with the card
// setting its own smaller body size.
func (a *App) previewOptions(note library.Note) markdownui.Options {
	base := a.root
	if note.Path != "" {
		base = filepath.Dir(filepath.Join(a.root, filepath.FromSlash(note.Path)))
	}
	return markdownui.Options{
		BodyFontSize: 11.5, Padding: 0.01, BaseDir: base, AssetRoot: a.root,
		ImageCacheStore: a.storage.imageCache, LocalFiles: a.storage.imageFiles,
		ResolveImage: a.resolveVaultImage, OnAsync: a.invalidate,
	}
}
