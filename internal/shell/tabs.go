package shell

import (
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	tabs "github.com/wheregrassdreams/tarn/internal/shell/features/tabstrip"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/images"
	vaultfileapp "github.com/wheregrassdreams/tarn/vault/files"
	"github.com/wheregrassdreams/tarn/workspace"
	"os"
	"path/filepath"
	"strings"
)

// ---- The tab strip ----

// renderTabsBar projects the durable workspace tabs onto the frame's strip.
// Card mode keeps the document header inside the card; flat mode moves
// history, info and the document menu into this strip.
func (a *App) renderTabsBar() { a.renderTabsBarFor(a.windowing.viewing) }

// renderTabsBarFor draws the strip a window shows. The tabs are the shared
// workspace's, but the active one is the window's own: a torn-out note keeps
// its pill in the source strip and highlights it in its own window.
func (a *App) renderTabsBarFor(session *windowSession) {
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
	activeID := string(a.workspace.state.ActiveTab)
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

// tabTypeFacts resolves what the strip draws about a tab's document: the
// registered type's ID and whether its body opens on the media surface. A path
// no type claims has no type and is not media; IsMedia owns the answer so the
// strip cannot drift from the surface the composition root opens.
func tabTypeFacts(absolute string) (typeID string, isImage bool) {
	if absolute == "" {
		return "", false
	}
	tp := doctypes.TypeOfPath(absolute)
	if tp == nil {
		return "", false
	}
	return tp.ID, tp.IsMedia()
}

// ---- The strip's document menu ----

// tabMenuAction is one command of the strip's document menu. The id is the
// string the menu reports back, so rendering, filtering and dispatch all read
// the same row instead of three parallel lists.
type tabMenuAction uint8

const (
	tabMenuInvalid tabMenuAction = iota
	tabMenuSave
	tabMenuExportMarkdown
	tabMenuExportHTML
	tabMenuExportPDF
	tabMenuCopyPath
	tabMenuProperties
	tabMenuHome
	tabMenuClose
)

type tabMenuItem struct {
	action   tabMenuAction
	id       string
	label    func() string
	noteOnly bool
}

// tabMenuItems is the strip's document menu, in order. noteOnly marks the
// commands that write a note: an image tab has no editor, so they are absent.
var tabMenuItems = [...]tabMenuItem{
	{action: tabMenuSave, id: "save", label: i18n.MenuSave, noteOnly: true},
	{action: tabMenuExportMarkdown, id: "export-md", label: i18n.DocumentExportMarkdown, noteOnly: true},
	{action: tabMenuExportHTML, id: "export-html", label: i18n.DocumentExportHTML, noteOnly: true},
	{action: tabMenuExportPDF, id: "export-pdf", label: i18n.DocumentExportPDF, noteOnly: true},
	{action: tabMenuCopyPath, id: "copy-path", label: i18n.DocumentCopyPathMenu},
	{action: tabMenuProperties, id: "properties", label: i18n.DocumentInfo},
	{action: tabMenuHome, id: "home", label: i18n.CollectionHome},
	{action: tabMenuClose, id: "close", label: i18n.CommonClose},
}

func tabMenuItemByID(id string) (tabMenuItem, bool) {
	for _, item := range tabMenuItems {
		if item.id == id {
			return item, true
		}
	}
	return tabMenuItem{}, false
}

// tabMoreItems is the strip's document menu. Save and export belong to a note
// the editor can write; an image tab has no editor, so those items are absent
// rather than disabled: a greyed Save would still say the picture could be
// saved. The document actions a picture does have — its path, its properties,
// the collection home and close — stay.
func (a *App) tabMoreItems(activeTab workspace.TabID) []tabs.MenuItem {
	image := a.imageDocumentOpen()
	items := make([]tabs.MenuItem, 0, len(tabMenuItems))
	for _, item := range tabMenuItems {
		if image && item.noteOnly {
			continue
		}
		items = append(items, tabs.MenuItem{
			ID:      item.id,
			Label:   item.label(),
			Enabled: item.action != tabMenuClose || activeTab != "",
		})
	}
	return items
}

// dispatchTabMore runs one item of the strip's document menu for the window
// that drew it: withSession has already pointed the app at that window's pane.
// The note-only guard stays here too, so a stale menu or a direct caller
// cannot reach a command the current document does not have.
func (a *App) dispatchTabMore(item string, activeTab workspace.TabID) {
	entry, ok := tabMenuItemByID(item)
	if !ok {
		return
	}
	if entry.noteOnly && a.imageDocumentOpen() {
		return
	}
	switch entry.action {
	case tabMenuSave:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderSave})
	case tabMenuExportMarkdown:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportMarkdown})
	case tabMenuExportHTML:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportHTML})
	case tabMenuExportPDF:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderExportPDF})
	case tabMenuCopyPath:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderCopyPath})
	case tabMenuProperties:
		a.dispatchEditorHeader(noteeditor.HeaderAction{Kind: noteeditor.HeaderOpenProperties})
	case tabMenuHome:
		a.showHome()
	case tabMenuClose:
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
	if a.workspace.state.ActiveTab == "" {
		return true
	}
	tab, ok := a.tabByID(a.workspace.state.ActiveTab)
	if !ok {
		return false
	}
	return panePath(tab, tab.ActivePaneID) == ""
}

func (a *App) tabForPath(path string) (workspace.TabID, workspace.PaneID, bool) {
	if a == nil {
		return "", "", false
	}
	for _, tab := range a.workspace.state.Tabs {
		for _, pane := range tab.Panes() {
			if sameDocumentPath(pane.Document.Path, path) {
				return tab.ID, pane.ID, true
			}
		}
	}
	return "", "", false
}

func activeTabPane(state workspace.State, tabID workspace.TabID) workspace.PaneID {
	for _, tab := range state.Tabs {
		if tab.ID == tabID {
			return tab.ActivePaneID
		}
	}
	return ""
}

func sameDocumentPath(left, right string) bool {
	if left == "" || right == "" {
		return false
	}
	return filepath.Clean(left) == filepath.Clean(right)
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
	a.workspace.state = a.workspace.session.Snapshot()
	a.workspace.activePane = paneID
	if _, err := a.workspace.host.OpenPane(workspaceui.PaneRequest{
		TabID: tabID, PaneID: paneID, Path: path, Focused: true,
	}); err != nil {
		_, _ = a.workspace.session.CloseTab(tabID)
		a.workspace.state = a.workspace.session.Snapshot()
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
	a.persistWorkspace(a.workspace.state)
	a.invalidate()
}

func (a *App) activateTab(tabID workspace.TabID) {
	if a == nil || a.workspace.session == nil {
		return
	}
	a.home.visible = false
	if a.workspace.state.ActiveTab == tabID {
		if pane := activeTabPane(a.workspace.state, tabID); pane != "" && a.workspace.host != nil {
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
func (a *App) frameSession() *windowSession {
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
	if a.workspace.state.ActiveTab == tabID && paneID != "" && a.workspace.host != nil {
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
		if paneID != "" && paneID != activeTabPane(a.workspace.session.Snapshot(), tabID) {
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
	state := a.workspace.session.Snapshot()
	plan, err := a.workspace.session.Restore(state)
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
	a.workspace.state = a.workspace.session.Snapshot()
	a.workspace.activePane = plan.ActivePane
	a.sidebar.selectedPath = a.activeDocumentPath()
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.persistWorkspace(a.workspace.state)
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
			a.workspace.state = a.workspace.session.Snapshot()
			a.workspace.activePane = ""
			a.sidebar.selectedPath = ""
			a.home.visible = true
			a.persistWorkspace(a.workspace.state)
			a.invalidate()
			return
		}
		a.restoreActiveTab()
		return
	}
	a.workspace.state = a.workspace.session.Snapshot()
	a.persistWorkspace(a.workspace.state)
	a.invalidate()
}

func (a *App) nextTabID() workspace.TabID {
	for index := 1; ; index++ {
		id := workspace.TabID(fmt.Sprintf("tab-%d", index))
		exists := false
		for _, tab := range a.workspace.state.Tabs {
			if tab.ID == id {
				exists = true
				break
			}
		}
		if !exists {
			return id
		}
	}
}

func (a *App) nextPaneID() workspace.PaneID {
	for index := 1; ; index++ {
		id := workspace.PaneID(fmt.Sprintf("pane-%d", index))
		exists := false
		for _, tab := range a.workspace.state.Tabs {
			for _, pane := range tab.Panes() {
				if pane.ID == id {
					exists = true
					break
				}
			}
			if exists {
				break
			}
		}
		if !exists {
			return id
		}
	}
}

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
		state, relocations, err := a.workspace.session.RemapDocuments(func(path string) string {
			return remapMovedPath(path, move)
		})
		if err == nil && len(relocations) > 0 {
			a.workspace.state = state
			for _, relocation := range relocations {
				a.relocatePaneDocument(relocation)
			}
			a.persistWorkspace(state)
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
func (a *App) openImagePane(request workspaceui.PaneRequest) (hostingui.Handle, error) {
	if a == nil || a.windowing.windows == nil {
		return hostingui.Handle{}, errors.New("nativeui: workspace window host is unavailable")
	}
	// The metadata row projects from this pane's own path, not from the active
	// document: a background picture pane must not wear the focused note's
	// type or links. A relocate reopens the picture, so the closure asks the
	// body for its current path.
	var content *noteeditor.MediaContent
	path := func() string {
		if content != nil {
			return content.Path()
		}
		return request.Path
	}
	var hasImage bool
	content, hasImage = noteeditor.NewMediaContent(request.Path, a.storage.imageCache, a.storage.imageFiles, a.imagePageOptions(path), a.imageMediaCallbacks(request.PaneID, func() *noteeditor.MediaContent { return content }))
	handle, err := a.windowing.windows.Open(content, hostingui.Placement{
		Host: workspaceui.MainHost, Pane: hostingui.PaneID(request.PaneID), Layer: hostingui.PaneContent,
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

// imagePageOptions is the page chrome a media body draws in: the note page's
// top inset and the note's metadata component on the note's row. The app owns
// the row's projection, so the editor surface never imports the properties
// feature.
func (a *App) imagePageOptions(path func() string) noteeditor.PageOptions {
	return noteeditor.PageOptions{
		TopInset:       func() float32 { return a.pageTopInset() },
		MetadataHeight: func() float32 { return propertypanel.MetadataRowHeight },
		Metadata: func() {
			propertypanel.RenderMetadataLine(propertypanel.ViewModel{
				DocumentType:  i18n.MediaDocumentType(),
				BacklinkCount: len(a.backlinkSourcesFor(path())),
			}, func(action propertypanel.Action) {
				if action.Kind == propertypanel.OpenBacklinks {
					a.openLinks()
				}
			})
		},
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
	return a.thumbnailForSize(path, searchui.SlotSize)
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
		a.workspace.state = a.workspace.session.Snapshot()
	}
}

// ---- Per-window strip registry ----

// stripEntry is one window's tab bar. The workspace's tabs are shared, but a
// strip's scroll, hover, press, drag and reveal belong to the window showing
// it.
type stripEntry struct {
	session *windowSession
	strip   *tabs.Strip
	// dark is the appearance the entry last drew in, so a model change
	// outside a frame can project icons in the same appearance.
	dark bool
}

// stripFor returns the strip of the window whose context c is, making it on
// the first frame that window draws. It must run while that window's view is
// current.
func (a *App) stripFor(session *windowSession, c *ui.Context) *tabs.Strip {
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
		entry.strip = tabs.New(tabs.Options{
			Dispatch: func(action tabs.Action) { a.dispatchStripAction(session, action) },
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
func (a *App) forgetStrip(session *windowSession) {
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
func (a *App) projectStripTabs(session *windowSession, dark bool) []tabs.Tab {
	state := a.workspace.state
	if a.tabsView != nil {
		state = a.tabsView.Snapshot()
	}
	home := a.home.visible && session == nil
	activeID := state.ActiveTab
	if session != nil {
		activeID = session.Tab
	}
	dirty := false
	if !home && activeID != "" {
		dirty = a.documentSnapshotFor(session).Dirty
	}
	out := make([]tabs.Tab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		path, absolute := "", ""
		if panes := tab.Panes(); len(panes) > 0 {
			absolute = panes[0].Document.Path
			if relative, ok := a.vaultRelativePath(absolute); ok {
				path = relative
			}
		}
		var thumb *ui.Bitmap
		typeID, isImage := tabTypeFacts(absolute)
		if isImage {
			thumb = a.thumbnailFor(absolute)
		}
		out = append(out, tabs.Tab{
			ID: string(tab.ID), Title: a.tabTitle(tab),
			Active: !home && tab.ID == activeID,
			Dirty:  dirty && tab.ID == activeID,
			Path:   path, Type: typeID, Image: isImage, Thumbnail: thumb,
		})
	}
	return out
}

// dispatchStripAction is the strip's one intent channel for a window.
func (a *App) dispatchStripAction(session *windowSession, action tabs.Action) {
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
		a.workspace.state = a.workspace.session.Snapshot()
		a.persistWorkspace(a.workspace.state)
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
func activeIDFor(a *App, session *windowSession) workspace.TabID {
	if session != nil {
		return session.Tab
	}
	return a.workspace.state.ActiveTab
}

// stripForSession returns the strip a window draws, for the host's reads
// outside that window's own frame (tests, the preview card).
func (a *App) stripForSession(session *windowSession) *tabs.Strip {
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
