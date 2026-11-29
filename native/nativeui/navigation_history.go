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

// captureNavigationPosition writes where the window is leaving the current
// document into that document's history entry. It runs before a navigation
// starts, while the outgoing document is still the one on screen; the entry a
// navigation pushes starts at zero and is filled in the same way when it is
// left later. The path check keeps a tab switch from lending one note's caret
// to another note's entry, and a document the app never showed stays at zero.
func (a *App) captureNavigationPosition() {
	if a == nil {
		return
	}
	history := a.activeHistory()
	if history == nil {
		return
	}
	current, ok := history.Current()
	if !ok || current == "" {
		return
	}
	// An image document has no caret and no editor position to remember.
	if a.imageDocumentOpen() {
		if path := a.imageDocumentPath(); sameDocumentPath(path, current) {
			history.SetCurrentPosition(0, 0)
		}
		return
	}
	commands := a.noteEditor()
	if commands == nil {
		return
	}
	snapshot := commands.Snapshot()
	if !sameDocumentPath(snapshot.Path, current) {
		return
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		return
	}
	history.SetCurrentPosition(navigation.Caret(), navigation.ScrollY())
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
	// The window is still showing the document it is leaving, so this is the
	// moment its caret and scroll describe that document's entry.
	a.captureNavigationPosition()
	if !history.Commit(target) {
		return
	}
	a.openNoteInTab(target.Path)
}
