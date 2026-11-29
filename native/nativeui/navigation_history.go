package nativeui

import (
	"strings"

	workspaceapp "muse/application/workspace"
	doctypes "muse/document/types"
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

// restoreFrameLimit bounds how many frames a position restore may wait for a
// document to load and lay out. It is a safety valve against a target that
// never arrives, not a normal timeout: a note lays out within a frame or two.
const restoreFrameLimit = 120

// historyRestore is the one position waiting to be applied. It is a value on
// App, not a list: a newer navigation replaces it, and the frame that applies
// it clears it.
type historyRestore struct {
	session *windowSession
	path    string
	caret   int
	scroll  float32
}

// requestPositionRestore remembers where the committed history target was
// left. The open that follows may load and lay the pane out asynchronously, so
// the position waits for applyPendingRestore instead of being applied to
// whatever document happens to be showing now.
func (a *App) requestPositionRestore(session *windowSession, target workspaceapp.NavigationTarget) {
	if a == nil || target.Path == "" {
		return
	}
	a.pendingRestore = historyRestore{
		session: session, path: target.Path, caret: target.Caret, scroll: target.Scroll,
	}
	a.restorePending = true
	a.restoreAttempts = 0
}

// applyPendingRestore opens a committed entry's place once the pane shows that
// document and the editor has laid it out. RestorePosition reports false until
// then, so a load is retried on later frames; on success the pending record is
// dropped and no later frame touches the view. An image document stores no
// position, so its restore finishes as soon as the image is shown.
func (a *App) applyPendingRestore(session *windowSession) bool {
	if a == nil || !a.restorePending || a.pendingRestore.session != session {
		return false
	}
	restore := a.pendingRestore
	a.restoreAttempts++
	if a.restoreAttempts > restoreFrameLimit {
		a.restorePending = false
		return false
	}
	if doctypes.IsImagePath(restore.path) {
		if a.imageDocumentOpen() && sameDocumentPath(a.imageDocumentPath(), restore.path) {
			a.restorePending = false
			return true
		}
		a.invalidate()
		return false
	}
	commands := a.noteEditorFor(session)
	if commands == nil || !sameDocumentPath(commands.Snapshot().Path, restore.path) {
		a.invalidate()
		return false
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		a.restorePending = false
		return false
	}
	if !navigation.RestorePosition(restore.caret, restore.scroll) {
		a.invalidate()
		return false
	}
	a.restorePending = false
	return true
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
	a.requestPositionRestore(a.viewing, target)
	a.openNoteInTab(target.Path)
	// An already open note is laid out: its place lands now, without a reload.
	// A freshly opened one finishes in applyPendingRestore once laid out.
	a.applyPendingRestore(a.viewing)
}
