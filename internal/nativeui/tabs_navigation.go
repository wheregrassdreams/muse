package nativeui

import (
	"fmt"
	"path/filepath"
	"strings"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	workspaceui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/workspace"
	"github.com/wheregrassdreams/tarn/internal/workspace"
)

// openNoteInTab is the user-facing "open a note" transition: an already open
// note comes forward, a blank editor surface is reused, and anything else gets
// its own durable tab. History navigation keeps using requestOpen, which
// replaces the focused pane instead of creating tabs.
func (a *App) openNoteInTab(path string) {
	if a == nil || strings.TrimSpace(path) == "" {
		return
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
	a.homeVisible = false
	a.markRecent(path)
	if tabID, paneID, ok := a.tabForPath(path); ok {
		a.activateTabPane(tabID, paneID)
		// Opening a note that already has a tab still changes the document the
		// window shows. Clicking that pill directly is not recorded; this
		// user-facing open is.
		a.recordNavigation(path)
		return
	}
	if a.workspaceSession == nil || a.workspaceHost == nil {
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
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	a.captureNavigationPosition()
	a.homeVisible = false
	a.markRecent(path)
	if tabID, paneID, ok := a.tabForPath(path); ok {
		a.activateTabPane(tabID, paneID)
		a.selectedPath = path
		a.recordNavigation(path)
		a.invalidate()
		return
	}
	if a.workspaceSession == nil || a.workspaceHost == nil {
		return
	}
	if a.activePaneIsBlank() {
		a.openInFocusedPane(path)
		return
	}
	a.createTabForPath(path)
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
	if a.workspaceState.ActiveTab == "" {
		return true
	}
	tab, ok := a.tabByID(a.workspaceState.ActiveTab)
	if !ok {
		return false
	}
	return panePath(tab, tab.ActivePaneID) == ""
}

func (a *App) tabForPath(path string) (workspace.TabID, workspace.PaneID, bool) {
	if a == nil {
		return "", "", false
	}
	for _, tab := range a.workspaceState.Tabs {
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
	if a == nil || a.workspaceSession == nil || a.workspaceHost == nil {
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
	if err := a.workspaceSession.CreateTab(tab, true); err != nil {
		a.notice(err.Error())
		return
	}
	a.workspaceState = a.workspaceSession.Snapshot()
	a.activePane = paneID
	if _, err := a.workspaceHost.OpenPane(workspaceui.PaneRequest{
		TabID: tabID, PaneID: paneID, Path: path, Focused: true,
	}); err != nil {
		_, _ = a.workspaceSession.CloseTab(tabID)
		a.workspaceState = a.workspaceSession.Snapshot()
		a.notice(err.Error())
		return
	}
	a.selectedPath = path
	a.homeVisible = false
	a.recordNavigation(path)
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	_ = a.workspaceRestorer.Persist(a.workspaceState)
	a.invalidate()
}

func (a *App) activateTab(tabID workspace.TabID) {
	if a == nil || a.workspaceSession == nil {
		return
	}
	a.homeVisible = false
	if a.workspaceState.ActiveTab == tabID {
		if pane := activeTabPane(a.workspaceState, tabID); pane != "" && a.workspaceHost != nil {
			if handle := a.workspaceHost.PaneHandle(pane); !handle.IsZero() {
				if a.windows != nil {
					a.windows.Focus(handle)
				}
				a.selectedPath = a.activeDocumentPath()
				a.invalidate()
				return
			}
		}
	}
	if _, err := a.workspaceSession.ActivateTab(tabID); err != nil {
		a.notice(err.Error())
		return
	}
	a.restoreActiveTab()
}

func (a *App) activateTabPane(tabID workspace.TabID, paneID workspace.PaneID) {
	if a == nil || a.workspaceSession == nil {
		return
	}
	a.homeVisible = false
	if a.workspaceState.ActiveTab == tabID && paneID != "" && a.workspaceHost != nil {
		if handle := a.workspaceHost.PaneHandle(paneID); !handle.IsZero() {
			if a.windows != nil {
				a.windows.Focus(handle)
			}
			a.selectedPath = a.activeDocumentPath()
			a.invalidate()
			return
		}
	}
	active, err := a.workspaceSession.ActivateTab(tabID)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if paneID != "" && paneID != active {
		if err := a.workspaceSession.Focus(tabID, paneID); err != nil {
			a.notice(err.Error())
			return
		}
	}
	a.restoreActiveTab()
}

// restoreActiveTab asks the durable session for a restore plan for its current
// active tab, then lets the workspace host replace the live pane slots.
func (a *App) restoreActiveTab() {
	if a == nil || a.workspaceSession == nil || a.workspaceHost == nil {
		return
	}
	state := a.workspaceSession.Snapshot()
	plan, err := a.workspaceSession.Restore(state)
	if err != nil {
		a.notice(err.Error())
		return
	}
	// Activating a tab shows its panes but keeps the other tabs' live surfaces
	// (and their save workflows) running in the background.
	if err := a.workspaceHost.ActivateRestorePlan(plan); err != nil {
		a.notice(err.Error())
		return
	}
	a.workspaceState = a.workspaceSession.Snapshot()
	a.activePane = plan.ActivePane
	a.selectedPath = a.activeDocumentPath()
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	_ = a.workspaceRestorer.Persist(a.workspaceState)
	a.invalidate()
}

func (a *App) closeTab(tabID workspace.TabID) {
	if a == nil || a.workspaceSession == nil {
		return
	}
	var closed workspace.Tab
	found := false
	for _, tab := range a.workspaceState.Tabs {
		if tab.ID == tabID {
			closed, found = tab, true
			break
		}
	}
	if !found {
		return
	}
	wasActive := a.workspaceState.ActiveTab == tabID
	// Closing a tab is leaving its notes: capture every pane's place before
	// its surface is disposed, so reopening the note from the sidebar, the
	// palette or history returns to it even though no navigation happened.
	for _, pane := range closed.Panes() {
		a.capturePlaceForPane(pane.ID)
		a.forgetPendingRestore(pane.ID)
	}
	next, err := a.workspaceSession.CloseTab(tabID)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if a.workspaceHost != nil {
		for _, pane := range closed.Panes() {
			_ = a.workspaceHost.ClosePaneSlot(pane.ID)
		}
	}
	if wasActive {
		if next == "" {
			a.workspaceState = a.workspaceSession.Snapshot()
			a.activePane = ""
			a.selectedPath = ""
			a.homeVisible = true
			_ = a.workspaceRestorer.Persist(a.workspaceState)
			a.invalidate()
			return
		}
		a.restoreActiveTab()
		return
	}
	a.workspaceState = a.workspaceSession.Snapshot()
	_ = a.workspaceRestorer.Persist(a.workspaceState)
	a.invalidate()
}

func (a *App) nextTabID() workspace.TabID {
	for index := 1; ; index++ {
		id := workspace.TabID(fmt.Sprintf("tab-%d", index))
		exists := false
		for _, tab := range a.workspaceState.Tabs {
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
		for _, tab := range a.workspaceState.Tabs {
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
		if a.vault != nil {
			if relative, ok := a.vaultRelativePath(path); ok {
				if document, ok := a.vault.Document(relative); ok && strings.TrimSpace(document.Title) != "" {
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
