package shell

import (
	"strings"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/core/workspace"
)

// A navigation history entry is a document the window showed, not a tab it
// activated: clicking a pill is a view switch, while opening a note from the
// tree, the overview, search, quick open, a link, or the back/forward arrows is
// a navigation. Every window keeps its own history, so tearing a tab out does
// not make one window's back button walk another window's notes.

// historyFor returns the navigation history of the window a frame belongs to.
// The first window is the primary session's history; a torn-out window
// carries its own.
func (a *App) historyFor(session *windowSession) *workspace.DocumentHistory {
	if a == nil {
		return nil
	}
	if session != nil {
		return session.History
	}
	if a.windowing.primary != nil {
		return a.windowing.primary.History
	}
	return nil
}

// activeHistory is the history of the window being drawn or dispatched for.
func (a *App) activeHistory() *workspace.DocumentHistory {
	if a == nil {
		return nil
	}
	return a.historyFor(a.windowing.viewing)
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
// document into that document's history entry and the vault's place cache.
// It runs before a navigation starts, while the outgoing document is still
// the one on screen; the entry a navigation pushes starts at zero and is
// filled in the same way when it is left later. The path check keeps a tab
// switch from lending one note's place to another note's entry, and a
// document the app never showed stays at zero.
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
	if !sameDocumentPath(commands.Snapshot().Path, current) {
		return
	}
	place, ok := placeOfCommands(commands)
	if !ok {
		return
	}
	history.SetCurrentPlace(place)
	a.rememberPlaceInCache(place)
}

// restoreFrameLimit bounds how many frames a place restore may wait for a
// document to load and lay out. It is a safety valve against a target that
// never arrives, not a normal timeout: a note lays out within a frame or two.
const restoreFrameLimit = 120

// historyRestore is one pane's place waiting to be applied. It is keyed by
// pane, so a startup that opens several panes does not let the last one
// overwrite the others; the frame that applies a place removes its record.
type historyRestore struct {
	path     string
	place    workspace.Place
	attempts int
}

// requestPositionRestore remembers where a history target or a stored place
// was left. The open that follows may load and lay the pane out
// asynchronously, so the place waits for applyPendingRestore instead of being
// applied to whatever document happens to be showing now.
func (a *App) requestPositionRestore(pane workspace.PaneID, path string, place workspace.Place) {
	if a == nil || path == "" {
		return
	}
	if a.pendingRestores == nil {
		a.pendingRestores = make(map[workspace.PaneID]historyRestore)
	}
	place.Path = path
	a.pendingRestores[pane] = historyRestore{path: path, place: place}
}

// forgetPendingRestore drops a pane's waiting place when the pane goes away.
func (a *App) forgetPendingRestore(pane workspace.PaneID) {
	if a == nil {
		return
	}
	delete(a.pendingRestores, pane)
}

// paneAwaitingRestore is the pane a frame shows: its session's pane for a
// torn-out window, the workspace's focused pane for the first window.
func (a *App) paneAwaitingRestore(session *windowSession) workspace.PaneID {
	if a == nil || a.workspace.host == nil {
		return ""
	}
	if session != nil && session.Pane != "" {
		return session.Pane
	}
	return a.workspace.host.FocusedPane(a.workspace.activePane)
}

// applyPendingRestore opens a committed entry's place once the pane shows that
// document and the editor has laid it out. RestorePlace reports false until
// then, so a load is retried on later frames; on success the pending record is
// dropped and no later frame touches the view. An image document stores no
// place, so its restore finishes as soon as the image is shown.
func (a *App) applyPendingRestore(session *windowSession) bool {
	if a == nil || len(a.pendingRestores) == 0 {
		return false
	}
	pane := a.paneAwaitingRestore(session)
	restore, ok := a.pendingRestores[pane]
	if !ok {
		return false
	}
	restore.attempts++
	if restore.attempts > restoreFrameLimit {
		delete(a.pendingRestores, pane)
		return false
	}
	if doctypes.IsImagePath(restore.path) {
		if a.imageDocumentOpen() && sameDocumentPath(a.imageDocumentPath(), restore.path) {
			delete(a.pendingRestores, pane)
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
	if place := commands.PlaceCommands(); place != nil {
		if !place.RestorePlace(surfacePlace(restore.place)) {
			a.invalidate()
			return false
		}
		delete(a.pendingRestores, pane)
		return true
	}
	navigation := commands.NavigationCommands()
	if navigation == nil {
		delete(a.pendingRestores, pane)
		return false
	}
	if !navigation.RestorePosition(restore.place.Caret, restore.place.Scroll) {
		a.invalidate()
		return false
	}
	delete(a.pendingRestores, pane)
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
	// moment its whole place describes that document's entry.
	a.captureNavigationPosition()
	if !history.Commit(target) {
		return
	}
	a.openNoteInTab(target.Path)
	// An already open note is laid out: its place lands now, without a reload.
	// A freshly opened one finishes in applyPendingRestore once laid out.
	if pane, ok := a.paneForDocument(target.Path); ok {
		a.requestPositionRestore(pane, target.Path, target.Entry)
		a.applyPendingRestore(a.windowing.viewing)
	}
}
