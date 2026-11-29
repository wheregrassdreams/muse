package nativeui

import (
	"strings"

	workspaceapp "muse/application/workspace"
)

// A navigation history entry is a document the window showed, not a tab it
// activated: clicking a pill is a view switch, while opening a note from the
// tree, the overview, search, quick open, a link, or the back/forward arrows is
// a navigation. Every window keeps its own history, so tearing a tab out does
// not make one window's back button walk another window's notes.

// historyFor returns the navigation history of the window a frame belongs to.
// The first window follows the shared workspace and keeps the app's history; a
// torn-out window carries its own.
func (a *App) historyFor(session *windowSession) *workspaceapp.DocumentHistory {
	if a == nil {
		return nil
	}
	if session != nil {
		return session.history
	}
	return a.navigationHistory
}

// activeHistory is the history of the window being drawn or dispatched for.
func (a *App) activeHistory() *workspaceapp.DocumentHistory {
	if a == nil {
		return nil
	}
	return a.historyFor(a.viewing)
}

// recordNavigation records one document the active window is now showing.
// Push ignores a repeat of the current entry and drops the forward branch.
func (a *App) recordNavigation(path string) {
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	if history := a.activeHistory(); history != nil {
		history.Push(path)
	}
}

// navigateDocumentHistory moves the active window one entry back or forward.
// Commit happens before the target is shown: the open is a consequence of the
// committed entry, not a new navigation, so the forward branch stays intact
// until the user navigates somewhere new. A path whose tab was closed opens as
// a fresh tab instead of resurrecting the closed one.
func (a *App) navigateDocumentHistory(delta int) {
	history := a.activeHistory()
	if history == nil {
		return
	}
	target, ok := history.Plan(delta)
	if !ok {
		return
	}
	if !history.Commit(target) {
		return
	}
	a.openNoteInTab(target.Path)
}
