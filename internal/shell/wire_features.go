package shell

import (
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/editor"
	"github.com/wheregrassdreams/tarn/internal/shell/features/search"
	tabs "github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
	"github.com/wheregrassdreams/tarn/workspace"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---- The tab strip ----

// renderTabsBar projects the durable workspace tabs onto the frame's strip.
// Card mode keeps the document header inside the card; flat mode moves
// history, info and the document menu into this strip.
func (a *App) renderTabsBar() { a.renderTabsBarFor(a.windowing.viewing) }

// renderTabsBarFor draws the strip a window shows. The tabs are the shared
// workspace's, but the active one is the window's own: a torn-out note keeps
// its pill in the source strip and highlights it in its own window.
func (a *App) renderTabsBarFor(session *window.Session) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	home := a.home.visible && session == nil
	flat := a.panelState.flat && !home
	strip := flat && !a.panelState.tabsInside
	mode := tabs.ModeCard
	style := tabs.StyleFloating
	switch {
	case strip:
		mode, style = tabs.ModeStrip, tabs.StyleChrome
	case flat:
		mode, style = tabs.ModeFlat, tabs.StyleInline
	case a.panelState.tabsInside:
		style = tabs.StyleInline
	}
	activeID := string(a.tabsSnapshot().ActiveTab)
	if session != nil {
		activeID = string(session.Tab)
	}
	history := a.historyFor(session)

	bar := a.stripFor(session, c)
	if entry := a.strips[c]; entry != nil {
		entry.dark = c.Theme().Dark
	}
	bar.SetMode(mode)
	bar.SetStyle(style)
	bar.SetChrome(tabs.Chrome{
		HomeActive: home,
		// Style experiment: the strip is tabs only. Home stays a rail
		// destination, so the pill no longer takes the first slot.
		ShowHome:    false,
		ShowHistory: flat && a.panelState.tabsInside,
		CanBack:     history != nil && history.CanMove(-1),
		CanForward:  history != nil && history.CanMove(1),
		ShowInfo:    flat && a.panelState.tabsInside,
		ShowMore:    flat && a.panelState.tabsInside,
	})
	bar.SetTabs(a.projectStripTabs(session, c.Theme().Dark))
	if flat && a.panelState.tabsInside {
		bar.SetMenu(a.tabMoreItems(workspace.TabID(activeID)))
	} else {
		bar.SetMenu(nil)
	}
	switch style {
	case tabs.StyleChrome:
		bar.SetSurface(theme.Chrome(c.Theme().Dark))
	case tabs.StyleInline:
		bar.SetSurface(theme.Paper(c.Theme().Dark))
	default:
		bar.SetSurface(theme.Canvas(c.Theme().Dark))
	}
	// The strip is placed in a box that already ends at layout.Output.Trailing
	// (the native controls plus the app's own band slot), and the row cases
	// pass the same inset to the band. The bar keeps no second reserve: adding
	// the title bar's report here again is the 6 DIP double reserve the band
	// hand-off removed.
	bar.SetRightInset(0)
	// The card and the tooltip are two channels for the same answer, so only
	// the one the user chose shows: no tip while the card is enabled.
	bar.SetHideTooltip(a.tabPreviewCardEnabled())
	bar.View()

	hover, _ := bar.Hovered()
	a.updateTabPreview(hover)
	ui.Overlay(func() { a.renderTabPreview() })
}

// tabMoreItems is the strip's document menu. Save and export belong to a note
// the editor can write; an image tab has no editor, so those items are absent
// rather than disabled: a greyed Save would still say the picture could be
// saved. The document actions a picture does have — its path, its properties,
// the collection home and close — stay.
func (a *App) tabMoreItems(activeTab workspace.TabID) []tabs.MenuItem {
	image := a.imageDocumentOpen()
	items := make([]tabs.MenuItem, 0, len(tabs.MenuCommands))
	for _, item := range tabs.MenuCommands {
		if image && item.NoteOnly {
			continue
		}
		items = append(items, tabs.MenuItem{
			ID:      item.ID,
			Label:   item.Label(),
			Enabled: item.Action != tabs.MenuClose || activeTab != "",
		})
	}
	return items
}

// dispatchTabMore runs one item of the strip's document menu for the window
// that drew it: withSession has already pointed the app at that window's pane.
// The note-only guard stays here too, so a stale menu or a direct caller
// cannot reach a command the current document does not have.
func (a *App) dispatchTabMore(item string, activeTab workspace.TabID) {
	entry, ok := tabs.MenuCommandByID(item)
	if !ok {
		return
	}
	if entry.NoteOnly && a.imageDocumentOpen() {
		return
	}
	switch entry.Action {
	case tabs.MenuSave:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderSave})
	case tabs.MenuExportMarkdown:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportMarkdown})
	case tabs.MenuExportHTML:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportHTML})
	case tabs.MenuExportPDF:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportPDF})
	case tabs.MenuCopyPath:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderCopyPath})
	case tabs.MenuProperties:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
	case tabs.MenuHome:
		a.showHome()
	case tabs.MenuClose:
		if activeTab != "" {
			a.closeTab(activeTab)
		}
	}
}

// ---- Tab lifecycle and navigation ----

// openNoteInTab is the user-facing "open a note" transition: an already open
// note comes forward, a blank editor surface is reused, and anything else gets
// its own durable tab. History navigation keeps using requestOpen, which
// replaces the focused pane instead of creating tabs.
func (a *App) openNoteInTab(path string) {
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	a.pruneEmptyTabs()
	a.refreshWorkspace()
	defer a.syncTabStrips()
	if a.editorVisible != nil {
		a.editorVisible.Set(true)
	}
	// The tree, search and the overview hand both notes and media to this
	// transition. An image opens the same way a note does: one durable tab
	// whose body is the image document.
	if doctypes.IsImagePath(path) {
		a.openImageInTab(path)
		return
	}
	if err := a.validateTextSource(path); err != nil {
		a.notice(err.Error())
		a.invalidate()
		return
	}
	// The note being left is still the shown one: remember its caret and
	// scroll before the target replaces it.
	a.captureNavigationPosition()
	a.home.visible = false
	a.markRecent(path)
	if tabID, paneID, ok := a.tabForPath(path); ok {
		a.activateTabPane(tabID, paneID)
		// Opening a note that already has a tab still changes the document the
		// window shows. Clicking that pill directly is not recorded; this
		// user-facing open is.
		a.recordNavigation(path)
		return
	}
	if a.workspace.session == nil || a.workspace.host == nil {
		a.requestOpen(path)
		return
	}
	// The initial blank pane (and an untitled note) is a scratch surface; the
	// first real open promotes it instead of leaving an empty tab behind. An
	// image pane is not blank even though it has no note editor: it owns a
	// picture, and the note opens in a tab of its own.
	if a.activePaneIsBlank() {
		a.requestOpen(path)
		return
	}
	a.createTabForPath(path)
}

// openImageInTab applies the tab rules to a picture: its existing tab comes
// forward, a blank workspace is promoted, and every other open gets a new tab
// whose pane is the image document. Opening the same path twice therefore
// focuses the first tab rather than duplicating it.
func (a *App) openImageInTab(path string) {
	a.openImageInTabRecording(path, true)
}

// openImageInTabRecording is openImageInTab with the history push made
// optional: a caller that restores a place rather than navigating (the
// assistant's explicit image effect with record=false) still opens the tab but
// does not record a new entry.
func (a *App) openImageInTabRecording(path string, record bool) {
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	a.captureNavigationPosition()
	a.home.visible = false
	a.markRecent(path)
	if tabID, paneID, ok := a.tabForPath(path); ok {
		a.activateTabPane(tabID, paneID)
		a.sidebar.selectedPath = path
		if record {
			a.recordNavigation(path)
		}
		a.invalidate()
		return
	}
	if a.workspace.session == nil || a.workspace.host == nil {
		return
	}
	if a.activePaneIsBlank() {
		a.openInFocusedPaneRecording(path, record)
		return
	}
	a.createTabForPathRecording(path, record)
}

// activePaneIsBlank reports whether the workspace still shows its scratch
// surface: no note path, no edited source, and no path in the active tab's
// pane. It is the image sibling of openNoteInTab's documentPath check, and it
// never mistakes an image tab or a dirty untitled note for the blank pane.
func (a *App) activePaneIsBlank() bool {
	if a == nil {
		return false
	}
	if a.documentPath() != "" || a.documentSource() != "" {
		return false
	}
	if a.tabsSnapshot().ActiveTab == "" {
		return true
	}
	tab, ok := a.tabByID(a.tabsSnapshot().ActiveTab)
	if !ok {
		return false
	}
	return panePath(tab, tab.ActivePaneID) == ""
}

func (a *App) tabForPath(path string) (workspace.TabID, workspace.PaneID, bool) {
	if a == nil {
		return "", "", false
	}
	for _, tab := range a.tabsSnapshot().Tabs {
		for _, pane := range tab.Panes() {
			if tabs.SameDocumentPath(pane.Document.Path, path) {
				return tab.ID, pane.ID, true
			}
		}
	}
	return "", "", false
}

func (a *App) createTabForPath(path string) {
	a.createTabForPathRecording(path, true)
}

// createTabForPathRecording is createTabForPath with the history push made
// optional. Capturing the outgoing document's place still happens: whichever
// entry the reader leaves, it must keep where it was left.
func (a *App) createTabForPathRecording(path string, record bool) {
	if a == nil || a.workspace.session == nil || a.workspace.host == nil {
		return
	}
	// A direct caller may not have passed through openNoteInTab; the document
	// being replaced still owns the moment being captured.
	a.captureNavigationPosition()
	tabID := a.nextTabID()
	paneID := a.nextPaneID()
	tab := workspace.Tab{
		ID: tabID, ActivePaneID: paneID,
		Layout: workspace.Leaf(workspace.Pane{ID: paneID, Document: workspace.Document{Path: path}}),
	}
	if err := a.workspace.session.CreateTab(tab, true); err != nil {
		a.notice(err.Error())
		return
	}
	a.refreshTabs()
	a.workspace.activePane = paneID
	if _, err := a.workspace.host.OpenPane(window.PaneRequest{
		TabID: tabID, PaneID: paneID, Path: path, Focused: true,
	}); err != nil {
		_, _ = a.workspace.session.CloseTab(tabID)
		a.refreshTabs()
		a.notice(err.Error())
		return
	}
	a.sidebar.selectedPath = path
	a.home.visible = false
	if record {
		a.recordNavigation(path)
	}
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.persistWorkspace(a.tabsSnapshot())
	a.invalidate()
}

func (a *App) activateTab(tabID workspace.TabID) {
	if a == nil || a.workspace.session == nil {
		return
	}
	a.home.visible = false
	if a.tabsSnapshot().ActiveTab == tabID {
		if pane := tabs.ActiveTabPane(a.tabsSnapshot(), tabID); pane != "" && a.workspace.host != nil {
			if handle := a.workspace.host.PaneHandle(pane); !handle.IsZero() {
				if a.windowing.windows != nil {
					a.windowing.windows.Focus(handle)
				}
				a.sidebar.selectedPath = a.activeDocumentPath()
				a.invalidate()
				return
			}
		}
	}
	// A torn-out window's activation goes through the window service so its
	// own session follows the tab it now shows. The first window keeps
	// following the shared workspace rather than a stored tab, so its
	// activation stays a durable-session call: attaching a tab to the primary
	// session would end that follow.
	if frame := a.frameSession(); frame != nil && a.workspace.windowService != nil {
		if err := a.workspace.windowService.Activate(frame.WindowSession, tabID); err != nil {
			a.notice(err.Error())
			return
		}
		a.restoreActiveTab()
		return
	}
	if _, err := a.workspace.session.ActivateTab(tabID); err != nil {
		a.notice(err.Error())
		return
	}
	a.restoreActiveTab()
	a.refreshWorkspace()
	a.syncTabStrips()
}

// frameSession is the auxiliary window whose frame is being dispatched for,
// or nil when the first window (or an app-wide caller outside a frame) acts.
func (a *App) frameSession() *window.Session {
	if a == nil {
		return nil
	}
	return a.windowing.viewing
}

func (a *App) activateTabPane(tabID workspace.TabID, paneID workspace.PaneID) {
	if a == nil || a.workspace.session == nil {
		return
	}
	a.home.visible = false
	if a.tabsSnapshot().ActiveTab == tabID && paneID != "" && a.workspace.host != nil {
		if handle := a.workspace.host.PaneHandle(paneID); !handle.IsZero() {
			if a.windowing.windows != nil {
				a.windowing.windows.Focus(handle)
			}
			a.sidebar.selectedPath = a.activeDocumentPath()
			a.invalidate()
			return
		}
	}
	frame := a.frameSession()
	if frame != nil && a.workspace.windowService != nil {
		// The service applies the activation and moves the frame's session;
		// the pane it selected is read back from the durable session, which
		// is what the direct call below returns.
		if err := a.workspace.windowService.Activate(frame.WindowSession, tabID); err != nil {
			a.notice(err.Error())
			return
		}
		if paneID != "" && paneID != tabs.ActiveTabPane(a.workspace.session.Snapshot(), tabID) {
			if err := a.workspace.windowService.Focus(frame.WindowSession, tabID, paneID); err != nil {
				a.notice(err.Error())
				return
			}
		}
		a.restoreActiveTab()
		return
	}
	active, err := a.workspace.session.ActivateTab(tabID)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if paneID != "" && paneID != active {
		if err := a.workspace.session.Focus(tabID, paneID); err != nil {
			a.notice(err.Error())
			return
		}
	}
	a.restoreActiveTab()
}

// restoreActiveTab asks the durable session for a restore plan for its current
// active tab, then lets the workspace host replace the live pane slots.
func (a *App) restoreActiveTab() {
	if a == nil || a.workspace.session == nil || a.workspace.host == nil {
		return
	}
	// Restore may normalize the state (dropping documents it cannot own), so
	// the projection refreshes from the session after it, before the host
	// builds the plan. A failed restore still leaves the strip current.
	plan, err := a.workspace.session.Restore(a.workspace.session.Snapshot())
	a.refreshTabs()
	if err != nil {
		a.notice(err.Error())
		return
	}
	// Activating a tab shows its panes but keeps the other tabs' live surfaces
	// (and their save workflows) running in the background.
	if err := a.workspace.host.ActivateRestorePlan(plan); err != nil {
		a.notice(err.Error())
		return
	}
	a.workspace.activePane = plan.ActivePane
	a.sidebar.selectedPath = a.activeDocumentPath()
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.persistWorkspace(a.tabsSnapshot())
	a.invalidate()
}

func (a *App) closeTab(tabID workspace.TabID) {
	if a == nil || a.workspace.session == nil {
		return
	}
	defer a.syncTabStrips()
	state := a.workspace.session.Snapshot()
	var closed workspace.Tab
	found := false
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			closed, found = tab, true
			break
		}
	}
	if !found {
		return
	}
	wasActive := state.ActiveTab == tabID
	// Closing a tab is leaving its notes: capture every pane's place before
	// its surface is disposed, so reopening the note from the sidebar, the
	// palette or history returns to it even though no navigation happened.
	for _, pane := range closed.Panes() {
		a.capturePlaceForPane(pane.ID)
		a.forgetPendingRestore(pane.ID)
	}
	next, err := a.workspace.session.CloseTab(tabID)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if a.workspace.host != nil {
		for _, pane := range closed.Panes() {
			_ = a.workspace.host.ClosePaneSlot(pane.ID)
		}
	}
	if wasActive {
		if next == "" {
			a.refreshTabs()
			a.workspace.activePane = ""
			a.sidebar.selectedPath = ""
			a.home.visible = true
			a.persistWorkspace(a.tabsSnapshot())
			a.invalidate()
			return
		}
		a.restoreActiveTab()
		return
	}
	a.refreshTabs()
	a.persistWorkspace(a.tabsSnapshot())
	a.invalidate()
}

func (a *App) nextTabID() workspace.TabID   { return tabs.NextTabID(a.tabsSnapshot()) }
func (a *App) nextPaneID() workspace.PaneID { return tabs.NextPaneID(a.tabsSnapshot()) }

// tabTitle projects the durable document title for a tab. It prefers the
// vault index (YAML title, then filename), then the filename, then the
// untitled label for a blank pane.
func (a *App) tabTitle(tab workspace.Tab) string {
	for _, pane := range tab.Panes() {
		path := pane.Document.Path
		if strings.TrimSpace(path) == "" {
			continue
		}
		if a.workspace.vault != nil {
			if relative, ok := a.vaultRelativePath(path); ok {
				if document, ok := a.workspace.vault.Document(relative); ok && strings.TrimSpace(document.Title) != "" {
					return document.Title
				}
			}
		}
		name := filepath.Base(path)
		return strings.TrimSuffix(name, filepath.Ext(name))
	}
	return i18n.DocumentUntitled()
}

var _ = workspace.DefaultTabID

// relocateTabDocuments carries every open tab through one completed vault
// move. The durable workspace is the authority on which document a tab shows,
// so the remap happens there first and then reaches the live surfaces: a note
// pane keeps its buffer and caret, an image pane reopens the picture it showed
// from its new path. A move that produced no relocated pane changes nothing.
func (a *App) relocateTabDocuments(move vaultfileapp.FileMove) bool {
	if a == nil || move.Source == "" || move.Target == "" {
		return false
	}
	moved := false
	if a.workspace.session != nil {
		_, relocations, err := a.workspace.session.RemapDocuments(func(path string) string {
			return remapMovedPath(path, move)
		})
		if err == nil && len(relocations) > 0 {
			a.refreshTabs()
			for _, relocation := range relocations {
				a.relocatePaneDocument(relocation)
			}
			a.persistWorkspace(a.tabsSnapshot())
			moved = true
		}
	}
	// A pane's editor can show a document its durable tab has not recorded
	// yet — an open written straight into the pane. The file moved anyway, so
	// the editor follows it by the path it already holds. A pane the remap
	// above carried now shows the target and is not matched here.
	for _, open := range a.workspace.paneDocuments {
		if open == nil || open.content == nil || a.documents.repository == nil {
			continue
		}
		if filepath.Clean(open.content.Snapshot().Path) != filepath.Clean(move.Source) {
			continue
		}
		note, err := a.documents.repository.Read(move.Target)
		if err != nil {
			continue
		}
		if err := open.content.Relocate(note); err == nil {
			moved = true
		}
	}
	if !moved {
		return false
	}
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.invalidate()
	return true
}

// relocatePaneDocument moves one pane's live surface to the document its tab
// now names. The image branch is checked first because an image pane has no
// note editor and no pane document: it owns a viewer, and the viewer reopens
// the picture at the new path while keeping its zoom.
func (a *App) relocatePaneDocument(relocation workspace.DocumentRelocation) {
	if a == nil {
		return
	}
	if open := a.surfaces.imagePanes[relocation.PaneID]; open != nil {
		open.path = relocation.To
		open.content.Relocate(relocation.To)
		return
	}
	open := a.workspace.paneDocuments[relocation.PaneID]
	if open == nil || open.content == nil || a.documents.repository == nil {
		return
	}
	note, err := a.documents.repository.Read(relocation.To)
	if err != nil {
		return
	}
	_ = open.content.Relocate(note)
}

// tabTargetLeavesDocuments reports whether target is a path no tab should
// follow: outside the active vault, or inside the vault's own .trash. The
// tree, search and the agent never offer such a document, and a tab that kept
// one would show a file the workspace does not own. Callers close the tab
// instead of remapping it, which is also what the tree's trash already does.
func (a *App) tabTargetLeavesDocuments(target string) bool {
	if a == nil || a.root == "" || target == "" {
		return false
	}
	root := filepath.Clean(a.root)
	if !pathAtOrInside(root, target) {
		return true
	}
	return pathAtOrInside(filepath.Join(root, ".trash"), target)
}

// paneImage is one workspace pane showing a media document. The picture is a
// body of the note editor's page surface, so a picture tab owns its own page
// instead of borrowing the focused note pane. The content identity is kept so
// a replaced surface cannot release the one that replaced it.
type paneImage struct {
	path    string
	content *noteeditor.MediaContent
}

// openImagePane creates the media body for one workspace pane. It is the image
// sibling of openWorkspacePane's note editor: the tab host only names a path,
// and the note editor's page surface renders the pane body. The image and the
// note therefore share one page frame, one metadata line and one lifecycle.
func (a *App) openImagePane(request window.PaneRequest) (hostingui.Handle, error) {
	if a == nil || a.windowing.windows == nil {
		return hostingui.Handle{}, errors.New("nativeui: workspace window host is unavailable")
	}
	var content *noteeditor.MediaContent
	var hasImage bool
	// The shell's main area draws the header, the metadata row and the body
	// top for every content kind, so a media body is mounted with no page
	// options of its own.
	content, hasImage = noteeditor.NewMediaContent(request.Path, a.storage.imageCache, a.storage.imageFiles, noteeditor.Options{}, a.imageMediaCallbacks(request.PaneID, func() *noteeditor.MediaContent { return content }))
	handle, err := a.windowing.windows.Open(content, hostingui.Placement{
		Host: window.MainHost, Pane: hostingui.PaneID(request.PaneID), Layer: hostingui.PaneContent,
	})
	if err != nil {
		content.Close()
		return hostingui.Handle{}, err
	}
	if a.surfaces.imagePanes == nil {
		a.surfaces.imagePanes = make(map[workspace.PaneID]*paneImage)
	}
	a.surfaces.imagePanes[request.PaneID] = &paneImage{path: request.Path, content: content}
	if request.Focused {
		a.workspace.activePane = request.PaneID
		a.selectImageDocument(request.Path)
	}
	if !hasImage {
		a.notice(i18n.ImageDecodeError(filepath.Base(request.Path)))
	}
	a.invalidate()
	return handle, nil
}

// imageMediaCallbacks are the app ports a picture pane's media body is built
// with. The load callback is the one that leaves Loading: the decode finishes
// on a worker, so the repaint request and the failure notice are marshalled to
// the UI thread. Without that request the pane stays on its loading label
// until something else draws.
func (a *App) imageMediaCallbacks(pane workspace.PaneID, content func() *noteeditor.MediaContent) noteeditor.MediaCallbacks {
	return noteeditor.MediaCallbacks{
		OnOpenPreview: a.openImagePreview,
		OnCopy:        a.copyImageObject,
		OnClose:       func() { a.releasePaneImage(pane, content()) },
		OnImageLoad: func() {
			a.onMain(func() {
				media := content()
				if media != nil && !media.State().TooLarge() && !media.State().HasImage() {
					a.notice(i18n.ImageDecodeError(filepath.Base(media.Path())))
				}
				// A repaint alone leaves the retained page on its loading
				// label: the media body reads the decode state while the
				// workspace builds, so ask for the revision bump too.
				a.refreshWorkspace()
				a.invalidate()
			})
		},
	}
}

// releasePaneImage forgets one pane's image surface when it closes. The
// identity check keeps a replaced surface from releasing its successor, which
// the window host opens before it closes the old content.
func (a *App) releasePaneImage(pane workspace.PaneID, content *noteeditor.MediaContent) {
	if a == nil || a.surfaces.imagePanes == nil {
		return
	}
	open := a.surfaces.imagePanes[pane]
	if open == nil || (content != nil && open.content != content) {
		return
	}
	delete(a.surfaces.imagePanes, pane)
	a.invalidate()
}

// imagePanePath is the image one live pane shows, or "" for a note pane.
func (a *App) imagePanePath(pane workspace.PaneID) string {
	if a == nil || a.surfaces.imagePanes == nil {
		return ""
	}
	open := a.surfaces.imagePanes[pane]
	if open == nil || open.content == nil || open.content.IsClosed() {
		return ""
	}
	return open.path
}

// selectImageDocument makes the media document the app's selected document.
// The properties sheet is not closed: a media document has its own projection,
// and switching to it re-projects the open sheet from a note's facts to the
// picture's. The panel stays where the reader left it.
func (a *App) selectImageDocument(path string) {
	if a == nil {
		return
	}
	if a.features.properties != nil {
		a.features.properties.CancelEdit()
	}
	if path != "" {
		a.sidebar.selectedPath = path
	}
}

// copyImageObject copies an image as an internal embed. The focused pane owns
// the editor command when it is a note; an image tab has no editor of its own,
// so any live note pane still supplies the same clipboard command.
func (a *App) copyImageObject(path string) {
	if a == nil {
		return
	}
	if commands := a.noteEditor(); commands != nil {
		commands.ClipboardCommands().CopyImageObject(path)
		return
	}
	for _, document := range a.workspace.paneDocuments {
		if document == nil || document.content == nil {
			continue
		}
		document.content.ClipboardCommands().CopyImageObject(path)
		return
	}
}

// activeViewPane is the pane the window being drawn shows: a torn-out window's
// own pane, or the shared workspace's focused pane.
func (a *App) activeViewPane() workspace.PaneID {
	if a == nil {
		return ""
	}
	if a.windowing.viewing != nil && a.windowing.viewing.Pane != "" {
		return a.windowing.viewing.Pane
	}
	return a.focusedPane()
}

// activeDocumentPath is the file the shown pane presents, whether the pane is
// the note editor or the image document. Selection belongs to the shown
// document, so an image tab keeps its sidebar row highlighted like a note.
func (a *App) activeDocumentPath() string {
	if a == nil {
		return ""
	}
	if path := a.documentPath(); path != "" {
		return path
	}
	return a.imagePanePath(a.activeViewPane())
}

// documentType is the registered type of the document the window shows. The
// header, the tab and the properties projection read this answer rather than
// re-deriving a kind from a path or a file extension.
func (a *App) documentType() *doctypes.Type {
	if a == nil {
		return nil
	}
	return doctypes.TypeOfPath(a.activeDocumentPath())
}

func (a *App) documentTypeID() string {
	if tp := a.documentType(); tp != nil {
		return tp.ID
	}
	return ""
}

// mediaDimensions reads a picture's intrinsic size from its header, once per
// path. It is the properties sheet's dimensions row; the page itself already
// holds the decoded bitmap and does not call this.
func (a *App) mediaDimensions(path string) (int, int, bool) {
	if a == nil || path == "" {
		return 0, 0, false
	}
	if cached, ok := a.surfaces.mediaSizes.Load(path); ok {
		size := cached.(mediaSize)
		return size.width, size.height, size.ok
	}
	size := mediaSize{}
	if data, err := os.ReadFile(path); err == nil {
		if point, ok := images.IntrinsicSize(data); ok {
			size.width, size.height, size.ok = point.X, point.Y, true
		}
	}
	a.surfaces.mediaSizes.Store(path, size)
	return size.width, size.height, size.ok
}

type mediaSize struct {
	width, height int
	ok            bool
}

// thumbnailStore is the sidebar's and the tabs' one thumbnail cache. It is
// built on first use, after the image filesystem capability exists, and its
// decode budget is stated by the component: 256 entries and 2^21 pixels,
// evicting the least recently used entry first. When the composition root
// supplies a persistent cache, encoded blobs survive launches and evictions;
// without one the store remains memory-only exactly as before.
func (a *App) thumbnailStore() *thumbnail.Store {
	if a == nil || a.storage.imageFiles == nil {
		return nil
	}
	if a.storage.thumbnails == nil {
		a.storage.thumbnails = thumbnail.NewStore(thumbnail.Options{
			Files:   a.storage.imageFiles,
			Cache:   a.storage.thumbnailCache,
			OnReady: a.invalidate,
		})
	}
	return a.storage.thumbnails
}

// thumbnailFor is the host's lookup at the sidebar's and the tabs' 14 DIP
// icon slot. It asks the store with the path only, so a stat stays off the
// frame path; a picture that is not ready (or cannot be decoded) returns nil
// and the row keeps its ordinary icon.
func (a *App) thumbnailFor(path string) *ui.Bitmap {
	return a.thumbnailForSize(path, thumbnail.SlotSize)
}

// thumbnailForSize is the host's one thumbnail lookup at a chosen DIP edge.
// The store decodes for the edge asked and caches by content, so the search
// pane's 40 DIP slot gets a 40 DIP picture rather than an upscaled 14 DIP
// icon, and asking never decodes on the frame path.
func (a *App) thumbnailForSize(path string, size float32) *ui.Bitmap {
	store := a.thumbnailStore()
	if store == nil || path == "" {
		return nil
	}
	return store.Thumbnail(thumbnail.Source{Path: path}, size)
}

// searchThumbnail is the search pane's row-picture gate. Only an image row
// asks the store, and it asks at the pane's own 40 DIP media slot. The pane
// builds its View only while it is on screen, so a closed pane reads nothing.
// A nil answer (still loading, undecodable, or a vector such as SVG, which the
// store keeps as an icon) leaves the row's Image glyph in place.
func (a *App) searchThumbnail(path string) *ui.Bitmap {
	if !doctypes.IsImagePath(path) {
		return nil
	}
	return a.thumbnailForSize(path, search.SlotSize)
}

// pruneEmptyTabs removes placeholder tabs whose panes have no document path.
// A restored empty workspace can carry one; it would otherwise survive beside
// the first real tab and be dropped by Restore later, making the last close
// look like it removed every tab.
func (a *App) pruneEmptyTabs() {
	if a == nil || a.workspace.session == nil {
		return
	}
	state := a.workspace.session.Snapshot()
	changed := false
	for _, tab := range state.Tabs {
		empty := true
		for _, pane := range tab.Panes() {
			if strings.TrimSpace(pane.Document.Path) != "" {
				empty = false
				break
			}
		}
		if empty {
			if _, err := a.workspace.session.CloseTab(tab.ID); err == nil {
				changed = true
			}
		}
	}
	if changed {
		a.refreshTabs()
	}
}

// ---- Per-window strip registry ----

// stripEntry is one window's tab bar. The workspace's tabs are shared, but a
// strip's scroll, hover, press, drag and reveal belong to the window showing
// it.
type stripEntry struct {
	session *window.Session
	strip   *tabs.Strip
	// dark is the appearance the entry last drew in, so a model change
	// outside a frame can project icons in the same appearance.
	dark bool
}

// stripFor returns the strip of the window whose context c is, making it on
// the first frame that window draws. It must run while that window's view is
// current.
func (a *App) stripFor(session *window.Session, c *ui.Context) *tabs.Strip {
	if a.strips == nil {
		a.strips = map[*ui.Context]*stripEntry{}
	}
	entry := a.strips[c]
	if entry == nil {
		entry = &stripEntry{session: session}
		a.strips[c] = entry
	}
	if entry.session != session {
		entry.session = session
	}
	if entry.strip == nil {
		entry.strip = tabs.NewStrip(tabs.StripOptions{
			Dispatch: func(action tabs.StripAction) { a.dispatchStripAction(session, action) },
		})
	}
	return entry.strip
}

// frameStrip returns the strip of the window building this frame, if it has
// one yet.
func (a *App) frameStrip() *tabs.Strip {
	c := ui.Current()
	if a == nil || c == nil {
		return nil
	}
	if entry := a.strips[c]; entry != nil {
		return entry.strip
	}
	return nil
}

// forgetStrip drops a closed window's strip, and with it its scroll, drag and
// animation state. It is called from the window's end, where no frame of that
// window can be building.
func (a *App) forgetStrip(session *window.Session) {
	if a == nil {
		return
	}
	for c, entry := range a.strips {
		if entry.session == session {
			delete(a.strips, c)
		}
	}
}

// projectStripTabs maps the durable workspace's tabs onto what a strip draws,
// with the active tab resolved for session.
func (a *App) projectStripTabs(session *window.Session, dark bool) []tabs.StripTab {
	state := a.tabsSnapshot()
	home := a.home.visible && session == nil
	activeID := state.ActiveTab
	if session != nil {
		activeID = session.Tab
	}
	dirty := false
	if !home && activeID != "" {
		dirty = a.documentSnapshotFor(session).Dirty
	}
	out := make([]tabs.StripTab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		path, absolute := "", ""
		if panes := tab.Panes(); len(panes) > 0 {
			absolute = panes[0].Document.Path
			if relative, ok := a.vaultRelativePath(absolute); ok {
				path = relative
			}
		}
		var thumb *ui.Bitmap
		typeID, isImage := tabs.TabTypeFacts(absolute)
		if isImage {
			thumb = a.thumbnailFor(absolute)
		}
		out = append(out, tabs.StripTab{
			ID: string(tab.ID), Title: a.tabTitle(tab),
			Active: !home && tab.ID == activeID,
			Dirty:  dirty && tab.ID == activeID,
			Path:   path, Type: typeID, Image: isImage, Thumbnail: thumb,
		})
	}
	return out
}

// dispatchStripAction is the strip's one intent channel for a window.
func (a *App) dispatchStripAction(session *window.Session, action tabs.StripAction) {
	c := ui.Current()
	switch action.Kind {
	case tabs.Activate:
		if c != nil {
			a.tabs.preview.muted = action.TabID
			a.tabs.preview.mutedSeen = c.Now()
		}
		if session != nil {
			a.showSessionTab(session, workspace.TabID(action.TabID))
			return
		}
		a.activateTab(workspace.TabID(action.TabID))
	case tabs.Close:
		a.closeTab(workspace.TabID(action.TabID))
	case tabs.CloseOthers:
		a.closeOtherTabs(workspace.TabID(action.TabID))
	case tabs.CopyPath:
		a.copyVaultPath(action.Path)
	case tabs.CopyLink:
		a.copyVaultLink(action.Path, action.Label)
	case tabs.Reveal:
		a.revealInSidebar(action.Path)
	case tabs.MoveTab:
		if a.workspace.session == nil {
			return
		}
		if err := a.workspace.session.MoveTab(workspace.TabID(action.TabID), action.Index); err != nil {
			return
		}
		a.refreshTabs()
		a.persistWorkspace(a.tabsSnapshot())
		a.invalidate()
	case tabs.OpenPath:
		if absolute, ok := a.absoluteVaultPath(action.Path); ok {
			a.openNoteInTab(absolute)
		}
	case tabs.OpenInNewWindow:
		a.openTabWindow(workspace.TabID(action.TabID), action.Path)
	case tabs.NewTab:
		if a.root != "" {
			a.newFileIn(a.activeDirectory())
		} else {
			a.newDoc()
		}
	case tabs.Home:
		a.showHome()
	case tabs.Back:
		a.withSession(session, func() { a.navigateDocumentHistory(-1) })
	case tabs.Forward:
		a.withSession(session, func() { a.navigateDocumentHistory(1) })
	case tabs.Info:
		a.withSession(session, func() {
			a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
		})
	case tabs.More:
		a.withSession(session, func() { a.dispatchTabMore(action.ItemID, activeIDFor(a, session)) })
	}
}

// activeIDFor is the tab a window shows, which a more-menu command acts on.
func activeIDFor(a *App, session *window.Session) workspace.TabID {
	if session != nil {
		return session.Tab
	}
	return a.tabsSnapshot().ActiveTab
}

// stripForSession returns the strip a window draws, for the host's reads
// outside that window's own frame (tests, the preview card).
func (a *App) stripForSession(session *window.Session) *tabs.Strip {
	if a == nil {
		return nil
	}
	for _, entry := range a.strips {
		if entry.session == session {
			return entry.strip
		}
	}
	return nil
}

// ---- Card state, hover and motion ----

// A tab's preview follows the house hover-card rules: the pointer rests for the
// same dwell the wiki-link preview uses, a leave keeps the card alive for the
// same grace, and the card is the note's page in a mat, not a tooltip.
const (
	tabPreviewDwell = 700 * time.Millisecond
	// tabPreviewUnmuteAfter is how long the pointer must stay off the pill a
	// click settled before that pill may preview again.
	tabPreviewUnmuteAfter = 250 * time.Millisecond
	tabPreviewLeave       = 220 * time.Millisecond
	tabPreviewIn          = 120 * time.Millisecond
	tabPreviewOut         = 110 * time.Millisecond
	tabPreviewFrame       = 16 * time.Millisecond

	// tabPreviewInScale is where the entrance starts: the card arrives at 96 %
	// of its box, so its appearance is a short scale and fade and the position
	// spring never has to carry the whole arrival.
	tabPreviewInScale float32 = 0.96

	// tabPreviewWidth and tabPreviewHeight are the card's box, eye-tuned
	// against Craft's preview: a little more square than the old 340 x 240.
	// The mat insets it and the page miniature's scale follows what is left;
	// a narrow window narrows the card — never the type: the page keeps its
	// scale floor and the mat crops instead.
	tabPreviewWidth  float32 = 285
	tabPreviewHeight float32 = 230
	tabPreviewGap    float32 = 6
	// tabPreviewWindowMargin keeps the card off the window's edge.
	tabPreviewWindowMargin float32 = 8
)

// tabPreviewState is one window's tab preview: where it is, where it is going,
// and which note it is showing.
type tabPreviewState struct {
	shown   bool
	closing time.Time
	opened  time.Time

	// muted is the pill a click just settled, and mutedSeen the last frame the
	// pointer was still on it. The visit that began with a click raises no
	// card. The mute lifts when the pointer rests on another pill, or when it
	// has been off this one long enough that coming back is a new visit — not
	// on a single frame without a hover, because switching windows produces
	// exactly one such frame and used to lift the mute immediately.
	muted     string
	mutedSeen time.Time

	// target is the rect the hovered pill reports; at is the card's own rect,
	// driven by the house spring (internal/ui/motion) so the frame
	// follows the pointer from the first frame and keeps its momentum when a
	// new pill moves the target. vel is that momentum in DIP/s per axis, and
	// stepped is the last time the spring advanced, so a step integrates the
	// time that really passed.
	target  ui.Rect
	at      ui.Rect
	vel     ui.Rect
	stepped time.Time

	tabID, path string
	dark        bool
	snapshot    tabPreviewSnapshot
	// picture is an image tab's card content. An image never reaches the page
	// above: its bytes are not Markdown, and parsing them would cost a large
	// file's whole decode for a card that cannot show text anyway.
	picture tabPreviewPicture
	// scroll is the hovered tab's own pane offset, in page DIPs: the card
	// shows what switching to that tab would show, not the top of the file.
	scroll float32
}

// tabPreviewCardEnabled is the user's choice of hover affordance: the page
// miniature, or the pill's tooltip. The card is the default.
func (a *App) tabPreviewCardEnabled() bool {
	if a == nil || a.features.settings == nil {
		return true
	}
	return a.features.settings.Runtime().Appearance.TabPreviewCard
}

// updateTabPreview advances the dwell, the slide and the leave grace from the
// hover the strip reported this frame.
func (a *App) updateTabPreview(hover tabs.HoverInfo) {
	c := ui.Current()
	if !a.tabPreviewCardEnabled() {
		// The tooltip is the channel now: no dwell, no timers, and a card
		// that was open when the setting flipped closes on this frame.
		if a.tabs.preview.tabID != "" || a.tabs.preview.shown {
			a.tabs.preview = tabPreviewState{}
		}
		return
	}
	now := c.Now()
	st := &a.tabs.preview
	// A pill the pointer just clicked is not asking for a preview: the click
	// already did what the card would describe. The mute lifts as soon as the
	// pointer rests on another pill, or leaves this one, so the card is only
	// suppressed for the visit that began with a click — an active pill whose
	// title is truncated can still be previewed by coming back to it.
	if st.muted != "" {
		switch {
		case hover.Valid && hover.TabID != st.muted:
			st.muted = ""
		case hover.Valid:
			st.mutedSeen = now
		case now.Sub(st.mutedSeen) > tabPreviewUnmuteAfter:
			st.muted = ""
		}
	}
	if hover.Valid && hover.TabID == st.muted {
		hover = tabs.HoverInfo{}
	}

	if hover.Valid {
		if hover.TabID != st.tabID {
			wasShown := st.shown
			st.tabID, st.path = hover.TabID, hover.Path
			// A tab the pointer visited before brings its page canvas back:
			// the card is drawn from it at once, and refresh below only asks
			// for a new capture if the page, its place or the card changed.
			st.snapshot = a.tabs.snapshots.get(workspace.TabID(hover.TabID))
			st.picture = tabPreviewPicture{}
			if !wasShown {
				st.opened = now
			}
			st.closing = time.Time{}
		}
		st.dark = c.Theme().Dark
		windowW := c.Size().Get().Width
		if doctypes.IsImagePath(hover.Path) {
			// A picture tab's card is the picture, not its bytes read as a
			// page: the viewer's own loader decodes it at the card's width,
			// and the caption below carries the facts a reader wants.
			st.snapshot = tabPreviewSnapshot{}
			st.scroll = 0
			st.picture = a.refreshTabPreviewPicture(st.picture, hover.Path, tabPreviewCardWidth(windowW))
		} else {
			// The pane is read every frame: its buffer covers unsaved edits and
			// its scroll is the place switching to the tab would land on. The
			// page itself is painted only when its revision, place or card
			// changed; the rest of the time the card is one image.
			st.picture = tabPreviewPicture{}
			a.refreshTabPreviewSnapshot(st, workspace.TabID(hover.TabID), hover.Path)
		}
		st.target = ui.Rect{
			X: hover.Rect.X,
			Y: hover.Rect.Y + hover.Rect.H + tabPreviewGap,
			W: tabPreviewCardWidth(windowW),
			H: tabPreviewHeight,
		}
		if !st.shown && now.Sub(st.opened) >= tabPreviewDwell {
			st.shown = true
			// Open at the pill's place and at rest: the scale and fade bring
			// the card in, and only a later target change has to travel.
			st.at, st.vel, st.stepped = st.target, ui.Rect{}, now
		}
		if st.shown {
			motion.Frame(true)
		} else {
			// 1.0 runs fn later instead of asking for a frame: the dwell
			// elapsing asks the window for the frame that shows the card.
			c.After(tabPreviewDwell-now.Sub(st.opened), a.invalidate)
		}
	} else if st.tabID != "" {
		if !st.shown {
			// The pointer left before the dwell finished, so no card ever
			// opened: there is nothing to fade, and the state must not linger
			// as a card that shows up after the pointer is gone.
			st.resetKeepMute()
			return
		}
		if st.closing.IsZero() {
			st.closing = now.Add(tabPreviewLeave)
		}
		if now.Before(st.closing) {
			// The leave grace is a plain clock: the frame it comes due on
			// advances the card to its fade-out.
			c.After(tabPreviewFrame, a.invalidate)
		} else if now.Sub(st.closing) < tabPreviewOut {
			motion.Frame(true) // the fade-out is still drawing
		} else {
			st.resetKeepMute()
		}
	}
}

// slideTabPreview advances the card's position spring by the time that has
// really passed since the last advance. The primitive owns the integrator and
// the tokens; the card hands it its state and takes it back, so a resting card
// is exactly the target and a retarget keeps the velocity it had.
// resetKeepMute clears the card's state but keeps the pill a click muted, so
// the reset that ends a cancelled dwell cannot also cancel the mute and let the
// card appear a dwell later on the same visit.
func (st *tabPreviewState) resetKeepMute() {
	muted, seen := st.muted, st.mutedSeen
	*st = tabPreviewState{muted: muted, mutedSeen: seen}
}

func (st *tabPreviewState) slideTabPreview(now time.Time) {
	spring := motion.RectSpring{Value: st.at, Velocity: st.vel, Target: st.target, At: st.stepped}
	spring.Advance(now)
	st.at, st.vel, st.stepped = spring.Value, spring.Velocity, spring.At
}

// tabPreviewScale is the card's entrance: it grows from 96 % of its box to the
// whole of it over tabPreviewIn, on its own clock, so the position spring is
// free to carry the card between pills while the appearance arrives.
func (st *tabPreviewState) tabPreviewScale(now time.Time) float32 {
	if !st.shown || !st.closing.IsZero() {
		return 1
	}
	return motion.Tween{
		From: tabPreviewInScale, To: 1, Start: st.opened,
		Duration: tabPreviewIn, Curve: ui.EaseOut,
	}.At(now)
}

// tabPreviewEntranceRect shrinks a card's box about its centre for that scale.
// Scaling the rect keeps the whole appearance — mat, crop, miniature — on the
// entrance's curve; at 96 % the 8 DIP mount still reads as itself.
func tabPreviewEntranceRect(at ui.Rect, scale float32) ui.Rect {
	if scale >= 1 {
		return at
	}
	scale = max(scale, 0)
	insetX := at.W * (1 - scale) / 2
	insetY := at.H * (1 - scale) / 2
	return ui.Rect{X: at.X + insetX, Y: at.Y + insetY, W: at.W - 2*insetX, H: at.H - 2*insetY}
}

// tabPreviewAlpha is the card's opacity: it fades in when it opens and out
// through the leave grace.
func (st *tabPreviewState) tabPreviewAlpha(now time.Time) float32 {
	if st.shown && st.closing.IsZero() {
		return motion.Tween{From: 0, To: 1, Start: st.opened, Duration: tabPreviewIn}.At(now)
	}
	if !st.closing.IsZero() && now.After(st.closing) {
		return motion.Tween{From: 1, To: 0, Start: st.closing, Duration: tabPreviewOut}.At(now)
	}
	return 1
}

// tabPreviewCardWidth keeps the card inside a narrow window: the type never
// shrinks for it — the scale floor and the mat's crop absorb the loss.
func tabPreviewCardWidth(windowW float32) float32 {
	return min(tabPreviewWidth, max(windowW-2*tabPreviewWindowMargin, 1))
}

// tabPreviewLivePane reads the hovered tab's own pane: the text it is editing,
// unsaved included, and where it is scrolled. A tab whose pane was never built
// has no live buffer; the caller falls back to the file on disk.
func (a *App) tabPreviewLivePane(tabID workspace.TabID) (source string, scroll float32, live bool) {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return "", 0, false
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return "", 0, false
	}
	panes := tab.Panes()
	pane := tab.ActivePaneID
	if pane == "" && len(panes) > 0 {
		pane = panes[0].ID
	}
	handle := a.workspace.host.PaneHandle(pane)
	if pane == "" || handle.IsZero() {
		return "", 0, false
	}
	err := noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
		source, live = commands.Source(), true
		if navigation := commands.NavigationCommands(); navigation != nil {
			scroll = max(navigation.ScrollY(), 0)
		}
		return nil
	})
	return source, scroll, live && err == nil
}

// tabPreviewCardX keeps the card fully on screen: a pill near either end of
// the strip nudges the frame inward rather than letting it hang off the window.
func tabPreviewCardX(x, width, windowW float32) float32 {
	margin := tabPreviewWindowMargin
	return min(max(x, margin), max(windowW-width-margin, margin))
}

// renderTabPreview draws the card above the page.
func (a *App) renderTabPreview() {
	c := ui.Current()
	st := &a.tabs.preview
	if !a.tabPreviewCardEnabled() || !st.shown || st.tabID == "" || st.at.W <= 0 || st.at.H <= 0 {
		return
	}
	now := c.Now()
	st.slideTabPreview(now)
	alpha := st.tabPreviewAlpha(now)
	if alpha <= 0 {
		return
	}
	windowW := c.Size().Get().Width
	x := tabPreviewCardX(st.at.X, st.at.W, windowW)
	card := ui.Rect{X: x, Y: st.at.Y, W: st.at.W, H: st.at.H}
	at := tabPreviewEntranceRect(card, st.tabPreviewScale(now))
	if st.picture.path != "" {
		renderTabPreviewPictureCard(st.picture, st.dark, alpha, at)
		return
	}
	renderTabPreviewCard(st, st.dark, alpha, at, func(p *ui.Painter) {
		a.captureTabPreview(p, st)
	})
}

// ---- Page snapshot cache ----

// The tab preview is the page's own snapshot, not a second miniature of it.
//
// The editor already builds a detached render.Frame of the visible page (the
// same frame it paints, and the same one a block drag copies). On a cache miss
// the card has that frame painted once into a ui.Canvas, through a scale, and
// then shows the canvas bitmap: tables, pictures, code, callouts, math and
// diagrams keep the page's own layout, line breaks and scroll. The card only
// supplies the mat, the paper, the crop and the shadow.
const (
	// The mat is a photo mount: 8 DIP of dark board on every side, with a
	// 1 DIP hairline on the outer edge. The page keeps its own corner radius
	// inside it.
	tabPreviewMatInset    float32 = 8
	tabPreviewMatHairline float32 = 1
	tabPreviewMatRadius   float32 = 12
	tabPreviewPageRadius  float32 = 4

	// tabPreviewSnapshotLimit bounds the number of page canvases kept across
	// tab changes. One card shows one; the rest are recent tabs that may be
	// returned to without a fresh capture.
	tabPreviewSnapshotLimit = 4
)

// tabPreviewMat is the mount's fill: near black in both appearances. Unlike
// the paper cards, a mat is deliberately dark — it is the frame around a
// sheet, and the sheet's own paper stays light or dark with the theme.
var tabPreviewMat = s.Hex("#0B0B0C")

// tabPreviewMatBorder is the hairline where the mount meets what is behind
// it: white 10% on dark, and a quiet black 12% in the light appearance.
func tabPreviewMatBorder(dark bool) s.Color {
	if dark {
		return s.RGBA(255, 255, 255, 0.10)
	}
	return s.RGBA(0, 0, 0, 0.12)
}

// tabPreviewSnapshotKey is everything a page snapshot depends on. A change in
// any field is a miss: the canvas is repainted from the page's frame, never
// stretched from a stale one.
type tabPreviewSnapshotKey struct {
	tabID  workspace.TabID
	path   string
	rev    string
	scroll float32
	// width and height are the card's inner box in DIPs; the canvas is that
	// at the display's scale.
	width, height float32
	// scale is the display scale the canvas was captured at, filled in by the
	// capture. Zero until then.
	scale float32
	dark  bool
	font  string
	// column is the page column the snapshot lays out, in DIPs.
	column float32
}

// match reports whether two keys describe the same page at the same place,
// ignoring the display scale (a capture checks that separately).
func (k tabPreviewSnapshotKey) match(other tabPreviewSnapshotKey) bool {
	k.scale, other.scale = 0, 0
	return k == other
}

// tabPreviewSnapshot is the card's page canvas and the key it was drawn for.
type tabPreviewSnapshot struct {
	canvas *ui.Canvas
	key    tabPreviewSnapshotKey
	// pending is the key the next paint must capture. Nil means the canvas is
	// current.
	pending *tabPreviewSnapshotKey
	// mainW is the page column the canvas holds, for the aspect and tests.
	mainW float32
	// detached is the page editor of a tab whose pane was never built. One is
	// kept per card and recreated when the file or its revision changes.
	detached     *editor.Editor
	detachedPath string
	detachedRev  string
	detachedSrc  string
	// lastCapture is how long the last canvas repaint took on the UI thread.
	lastCapture time.Duration
	captures    int
}

// tabPreviewSnapshotBuilds counts the page frames painted into a card. It is
// the one observable of the snapshot path: a test can hold it against the
// number of hovers, and prove a cache hit did not paint the page again.
var tabPreviewSnapshotBuilds int

// tabPreviewSnapshots is the card's snapshot cache: the tab under the pointer
// and the few it just left, newest last. The bound is the point — a canvas is
// a page-sized texture, so the cache must not grow with the tabs a session
// visits. The card's own snapshot is an entry too, so its bytes are counted
// once.
type tabPreviewSnapshots struct {
	entries []tabPreviewSnapshot
}

// get returns the tab's snapshot and marks it as the most recently used. A
// zero snapshot means the tab was never captured (or was evicted).
func (c *tabPreviewSnapshots) get(tabID workspace.TabID) tabPreviewSnapshot {
	for i := range c.entries {
		if c.entries[i].key.tabID != tabID {
			continue
		}
		entry := c.entries[i]
		copy(c.entries[i:], c.entries[i+1:])
		c.entries[len(c.entries)-1] = entry
		return entry
	}
	return tabPreviewSnapshot{}
}

// put records a capture, replacing the tab's previous entry, and evicts the
// least recently used entry beyond the limit.
func (c *tabPreviewSnapshots) put(snapshot tabPreviewSnapshot) {
	snapshot.pending = nil
	for i := range c.entries {
		if c.entries[i].key.tabID == snapshot.key.tabID {
			copy(c.entries[i:], c.entries[i+1:])
			c.entries = c.entries[:len(c.entries)-1]
			break
		}
	}
	c.entries = append(c.entries, snapshot)
	if len(c.entries) > tabPreviewSnapshotLimit {
		c.entries = c.entries[len(c.entries)-tabPreviewSnapshotLimit:]
	}
}

// bytes is the pixels the cache holds: one canvas per entry, four bytes a
// pixel. A test reads it to hold the cache to its bound.
func (c *tabPreviewSnapshots) bytes() int {
	total := 0
	for i := range c.entries {
		if c.entries[i].canvas == nil {
			continue
		}
		w, h := c.entries[i].canvas.Size()
		total += w * h * 4
	}
	return total
}

// len is the number of pages the cache holds.
func (c *tabPreviewSnapshots) len() int { return len(c.entries) }

// tabPreviewInnerSize is the page's window inside the mat, in DIPs, for a
// card of cardW DIPs.
func tabPreviewInnerSize(cardW float32) (w, h float32) {
	return max(cardW-2*(tabPreviewMatHairline+tabPreviewMatInset), 0),
		max(tabPreviewHeight-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
}

// refreshTabPreviewSnapshot follows the tab's page: its live revision, where
// its pane is scrolled, and the card's current box and appearance. It requests
// a capture only when one of those changed; the capture itself happens in the
// card's paint, never on a hover tick.
func (a *App) refreshTabPreviewSnapshot(st *tabPreviewState, tabID workspace.TabID, path string) {
	c := ui.Current()
	windowW := c.Size().Get().Width
	innerW, innerH := tabPreviewInnerSize(tabPreviewCardWidth(windowW))
	snapshot := &st.snapshot

	source, scroll, live := a.tabPreviewLivePane(tabID)
	rev := tabPreviewSourceRev(source)
	var (
		column float32
		editor *editor.Editor
	)
	if live {
		// The pane's own column and revision: the card must break lines where
		// the page under the tab does, not where a fixed 700 DIP column would.
		column = a.tabPreviewLiveColumn(tabID)
		// A pane the session has built is the page now: a detached editor the
		// card kept for the same tab must not shadow it.
		snapshot.detached = nil
	} else {
		// A tab whose pane was never built has no live column. Its identity is
		// the file's stat, so the note is read and laid out only when it
		// changed — never once per frame of a hover.
		rev = a.tabPreviewFileRev(path, snapshot.detachedRev)
		scroll = 0
		if snapshot.detached == nil || snapshot.detachedPath != path || snapshot.detachedRev != rev {
			source = a.tabPreviewFileSource(path)
			snapshot.detached = a.newTabPreviewPage(path, source)
			snapshot.detachedPath, snapshot.detachedRev, snapshot.detachedSrc = path, rev, source
		}
		editor = snapshot.detached
		if editor != nil {
			column = editor.PreviewWidth()
		}
	}
	st.scroll = max(scroll, 0)
	st.dark = c.Theme().Dark

	key := tabPreviewSnapshotKey{
		tabID: tabID, path: path, rev: rev, scroll: st.scroll,
		width: innerW, height: innerH,
		dark: c.Theme().Dark, font: c.Theme().Font, column: column,
	}
	if snapshot.canvas != nil && snapshot.key.match(key) {
		return
	}
	// Keep the previous canvas on screen while the new key waits for the
	// card's paint; the capture replaces its pixels in place.
	snapshot.pending = &key
	st.snapshot = *snapshot
}

// tabPreviewLiveColumn reads the hovered tab's page column. It is the column
// the page itself lays out, so the card's line breaks are the page's.
func (a *App) tabPreviewLiveColumn(tabID workspace.TabID) float32 {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return 0
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return 0
	}
	handle := a.workspace.host.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		return 0
	}
	var width float32
	_ = noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
		if preview := commands.PreviewCommands(); preview != nil {
			width = preview.PreviewWidth()
		}
		return nil
	})
	if width <= 0 {
		// A pane that has never been painted has no column yet: the page's
		// standard one is still the page's own measure.
		width = a.editorOptionsFor("", "").MaxWidth
	}
	return width
}

// newTabPreviewPage is the page editor of a tab with no live pane. It is the
// same editor and the same options a pane would build; only the header strip is
// left out, since the card has its own chrome.
func (a *App) newTabPreviewPage(path, source string) *editor.Editor {
	if a == nil {
		return nil
	}
	options := a.editorOptionsFor(path, source)
	options.Header = nil
	options.HeaderHeight = 0
	options.TopInset = 0
	return editor.New(source, options)
}

// captureTabPreview paints the page's pending frame into the card's canvas.
// It runs inside the card's draw callback, on the UI thread, only when a key
// changed; a hit costs one bitmap draw and never touches the page.
func (a *App) captureTabPreview(p *ui.Painter, st *tabPreviewState) {
	snapshot := &st.snapshot
	if snapshot.pending == nil && snapshot.canvas != nil && snapshot.key.scale != p.Scale() {
		// The display scale belongs with the pixels: moving the window to
		// another screen recaptures rather than stretching the old bitmap.
		stale := snapshot.key
		snapshot.pending = &stale
	}
	key := snapshot.pending
	if key == nil {
		return
	}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	cw := int(key.width*scale + 0.5)
	ch := int(key.height*scale + 0.5)
	if cw <= 0 || ch <= 0 {
		snapshot.pending = nil
		return
	}
	if snapshot.canvas == nil || canvasSize(snapshot.canvas) != [2]int{cw, ch} {
		snapshot.canvas = ui.NewCanvas(cw, ch)
	}

	start := time.Now()
	drawn := false
	if live, ok := a.tabPreviewPreviewSource(key.tabID); ok {
		// The pane's own page first: a tab whose pane was built after the card
		// kept a detached editor must be painted from the real page.
		drawn = live.DrawPreview(p, p.Theme(), key.scroll, key.column, snapshot.canvas)
	} else if snapshot.detached != nil {
		drawn = snapshot.detached.DrawPreview(p, p.Theme(), key.scroll, key.column, snapshot.canvas)
	}
	snapshot.lastCapture = time.Since(start)
	if !drawn {
		// Keep the pending key: a pane that appears on a later frame (the tab
		// is activated) gets its capture then. A canvas that already holds a
		// previous frame stays on screen.
		return
	}
	snapshot.key = *key
	snapshot.key.scale = scale
	snapshot.mainW = key.column
	snapshot.pending = nil
	snapshot.captures++
	tabPreviewSnapshotBuilds++
	if a != nil {
		// The capture becomes the tab's cache entry: the card keeps showing
		// this canvas, and coming back to the tab finds it instead of the page.
		a.tabs.snapshots.put(*snapshot)
	}
}

// tabPreviewPreviewSource resolves a live pane's preview capability for the
// frame that paints the card.
func (a *App) tabPreviewPreviewSource(tabID workspace.TabID) (noteeditor.PreviewCommands, bool) {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil || tabID == "" {
		return nil, false
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return nil, false
	}
	handle := a.workspace.host.PaneHandle(tab.ActivePaneID)
	if handle.IsZero() {
		return nil, false
	}
	var preview noteeditor.PreviewCommands
	_ = noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
		preview = commands.PreviewCommands()
		return nil
	})
	return preview, preview != nil
}

func canvasSize(canvas *ui.Canvas) [2]int {
	if canvas == nil {
		return [2]int{}
	}
	w, h := canvas.Size()
	return [2]int{w, h}
}

// tabPreviewFileRev is the identity of a page read from disk: its modified
// time and size. It costs a stat, so a hover can ask every frame whether the
// file changed without reading it; previous keeps a deleted or unreadable file
// on the page the card already holds.
func (a *App) tabPreviewFileRev(path, previous string) string {
	if a == nil || a.root == "" || path == "" {
		return previous
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return previous
	}
	info, err := os.Stat(filepath.Clean(absolute))
	if err != nil {
		return previous
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

// tabPreviewSourceRev is the identity of a file-backed preview page: the
// source itself, hashed. It changes exactly when the page's content does.
func tabPreviewSourceRev(source string) string {
	const offset64 = 1469598103934665603
	const prime64 = 1099511628211
	hash := uint64(offset64)
	for i := 0; i < len(source); i++ {
		hash ^= uint64(source[i])
		hash *= prime64
	}
	return fmt.Sprintf("%x", hash)
}

// renderTabPreviewCard draws the card: the dark mat, its hairline, and the
// page's snapshot clipped inside. It swallows the pointer and the wheel without
// acting on them, so a move or a click over the card cannot reach the page
// underneath; the snapshot ignores input, so nothing in it activates.
func renderTabPreviewCard(st *tabPreviewState, dark bool, alpha float32, at ui.Rect, capture func(*ui.Painter)) {
	// TODO(mygo 1.0): .Left(at.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(at.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(at.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(at.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tabPreviewMatBorder(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// The card takes the pointer and the wheel without acting on them:
	// OnPointer makes it the hit target, and OnScroll reports the scroll
	// taken so no container underneath scrolls the page.
	card := ui.Box().Key("tab-preview").Style(s.Position(s.Absolute), s.Left(at.X), s.Top(at.Y), s.Width(at.W), s.Height(at.H), s.Padding(tabPreviewMatInset), s.Radius(tabPreviewMatRadius), s.Opacity(alpha), s.ZIndex(40), s.Background(tabPreviewMat), s.BorderWidth(tabPreviewMatHairline), s.BorderColor(tabPreviewMatBorder(dark)), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)}), s.Overflow(s.Clip)).
		OnPointer(func(ui.PointerEvent) {}).
		OnScroll(func(ui.ScrollEvent) bool { return true })
	card.Children(func() {
		innerW, innerH := tabPreviewInnerSize(at.W)
		inner := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(tabPreviewPageRadius), s.Background(theme.Paper(dark)), s.Overflow(s.Clip))
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			// The page's canvas is the card's content: one image on a hit, one
			// page repaint on a miss. The capture happens here, in paint, and
			// the bitmap below it shows the frame the capture just drew.
			ui.Box().Key("tab-preview-page").Style(s.Width(s.Fill), s.Height(s.Fill)).IgnoreInput(true).
				Draw(func(p *ui.Painter, r ui.Rect) {
					if capture != nil {
						capture(p)
					}
					if st != nil && st.snapshot.canvas != nil {
						w, h := st.snapshot.canvas.Size()
						p.ImageRegion(st.snapshot.canvas.Bitmap(),
							ui.Rect{W: float32(w), H: float32(h)},
							ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H},
							ui.ImageOptions{})
						return
					}
					drawTabPreviewPlaceholder(p, r, dark)
				})
		})
	})
}

// drawTabPreviewPlaceholder is the card's one frame without a page: the first
// line's worth of quiet bars on the page's own column, so the card still reads
// as a sheet while the snapshot is being painted.
func drawTabPreviewPlaceholder(p *ui.Painter, r ui.Rect, dark bool) {
	line := ui.Rect{X: r.X + r.W*0.08, Y: r.Y + r.H*0.10, W: r.W * 0.55, H: 7}
	if line.H < 1 {
		return
	}
	ink := theme.PaperBorder(dark).Alpha(0.55)
	p.Fill(line, ink, 3)
	line.Y += 16
	line.W = r.W * 0.72
	p.Fill(line, ink, 3)
	line.Y += 16
	line.W = r.W * 0.64
	p.Fill(line, ink, 3)
}

// tabPreviewFileSource reads a note from disk for a tab with no live pane.
func (a *App) tabPreviewFileSource(path string) string {
	if a == nil || a.root == "" || path == "" {
		return ""
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return ""
	}
	data, err := os.ReadFile(filepath.Clean(absolute))
	if err != nil {
		return ""
	}
	return string(data)
}

// ---- Picture card ----

// tabPreviewPicture is one image tab's card: the picture decoded for the
// card's own box, not the tab's 14 DIP thumbnail upscaled and not the file
// read as a document. The asset publishes its source dimensions before the
// pixels arrive, so the caption can say what the picture is while it loads.
type tabPreviewPicture struct {
	path  string
	asset *images.Asset
}

// refreshTabPreviewPicture starts one decode per hovered picture and reuses it
// while the pointer stays. TargetWidth is the card's content box at the
// display's density, the same policy the page's pictures use, so a large
// photograph is decoded once at the size it can show rather than at its
// source plane.
func (a *App) refreshTabPreviewPicture(picture tabPreviewPicture, path string, width float32) tabPreviewPicture {
	if picture.path == path && picture.asset != nil {
		return picture
	}
	if a == nil || a.storage.imageFiles == nil || path == "" {
		return tabPreviewPicture{path: path}
	}
	absolute, ok := a.absoluteVaultPath(path)
	if !ok {
		return tabPreviewPicture{path: path}
	}
	asset := images.Load(absolute, images.LoadOptions{
		Source:      images.SourceOptions{LocalFiles: a.storage.imageFiles},
		Store:       a.storage.imageCache,
		TargetWidth: imagebitmap.TargetWidth(width),
		// The card draws one still frame, so it must not retain an animation.
		StillOnly: true,
	}, nil, a.invalidate)
	if asset == nil {
		return tabPreviewPicture{path: path}
	}
	return tabPreviewPicture{path: path, asset: asset}
}

// bitmap is the picture the card can draw now, nil until the asset publishes
// its first frame. Still is the card's policy — it publishes a still picture's
// one frame without starting an animation's clock, as a hover card should.
// It must be asked on the UI thread, as drawing is.
func (p tabPreviewPicture) bitmap() *ui.Bitmap {
	if p.asset == nil {
		return nil
	}
	bitmap, _ := imagebitmap.Still(p.asset, nil, 0)
	return bitmap
}

// caption is the line under the picture: the source dimensions and the
// format, which are the two facts a picture's own tab cannot otherwise say.
// Both survive a still-loading asset, because the loader publishes the size
// before the pixels.
func (p tabPreviewPicture) caption() string {
	parts := make([]string, 0, 2)
	if p.asset != nil {
		if size, ok := p.asset.IntrinsicSize(); ok && size.X > 0 && size.Y > 0 {
			parts = append(parts, fmt.Sprintf("%d × %d", size.X, size.Y))
		}
	}
	if format := strings.TrimPrefix(filepath.Ext(p.path), "."); format != "" {
		parts = append(parts, strings.ToUpper(format))
	}
	return strings.Join(parts, " · ")
}

const (
	// tabPreviewCaptionBand is the line the dimensions and format sit on. It
	// is part of the mount, not of the picture: the picture keeps the rest of
	// the inside.
	tabPreviewCaptionBand float32 = 24
	// tabPreviewPicturePad is the mount's own reveal around the picture, so a
	// photograph never bleeds into the mat's hairline.
	tabPreviewPicturePad float32 = 6
)

// renderTabPreviewPictureCard draws an image tab's card as the page card's
// sibling: the same dark mat and outer hairline, but the sheet inside is the
// picture itself, centred and fitted, with its dimensions and format on the
// band below. It swallows the pointer and the wheel without acting on them,
// exactly as the page card does.
func renderTabPreviewPictureCard(picture tabPreviewPicture, dark bool, alpha float32, at ui.Rect) {
	// TODO(mygo 1.0): .Left(at.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(at.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(at.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(at.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tabPreviewMatBorder(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// The picture card takes the pointer and the wheel as the page card does.
	card := ui.Box().Key("tab-preview").Style(s.Position(s.Absolute), s.Left(at.X), s.Top(at.Y), s.Width(at.W), s.Height(at.H), s.Padding(tabPreviewMatInset), s.Radius(tabPreviewMatRadius), s.Opacity(alpha), s.ZIndex(40), s.Background(tabPreviewMat), s.BorderWidth(tabPreviewMatHairline), s.BorderColor(tabPreviewMatBorder(dark)), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)}), s.Overflow(s.Clip)).
		OnPointer(func(ui.PointerEvent) {}).
		OnScroll(func(ui.ScrollEvent) bool { return true })
	card.Children(func() {
		innerW := max(at.W-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
		innerH := max(at.H-2*(tabPreviewMatHairline+tabPreviewMatInset), 0)
		inner := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(tabPreviewPageRadius), s.Background(theme.Paper(dark)), s.Overflow(s.Clip))
		inner.Children(func() {
			if innerW <= 0 || innerH <= 0 {
				return
			}
			caption := picture.caption()
			band := float32(0)
			if caption != "" {
				band = tabPreviewCaptionBand
			}
			viewH := max(innerH-band, 0)
			if bitmap := picture.bitmap(); bitmap != nil {
				bw, bh := ui.ImageSize(bitmap)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bw > 0 && bh > 0 {
					fit := min((innerW-2*tabPreviewPicturePad)/bw, (viewH-2*tabPreviewPicturePad)/bh)
					fit = max(fit, 0)
					// TODO(mygo 1.0): .Width(innerW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(viewH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("tab-preview-picture").Style(s.Position(s.Absolute), s.Width(innerW), s.Height(viewH)).
						Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								// TODO(mygo 1.0): .Size(bw * fit) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Image(bitmap).Key("tab-preview-image").Style(s.Width(bw*fit), s.Height(bh*fit))
							})
						})
				}
			}
			if caption != "" {
				// TODO(mygo 1.0): .Top(viewH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(innerW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("tab-preview-caption").Style(s.Position(s.Absolute), s.Top(viewH), s.Width(innerW), s.Height(band), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(caption).Style(s.FontSize(10.5), s.FontWeight(500), s.TextColor(theme.TextMuted(dark)), s.SingleLine(true), s.Ellipsis("…"))
				})
			}
		})
	})
}
