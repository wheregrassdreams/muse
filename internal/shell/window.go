package shell

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/internal/shell/window"

	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/workspace"
)

// dedupeRestoredTabs collapses single-document tabs that point at the same
// file. Older builds could persist duplicates when a note was opened once by
// path and once from the recent list; split tabs are left alone.
func dedupeRestoredTabs(state workspace.State) workspace.State {
	seen := make(map[string]workspace.TabID, len(state.Tabs))
	kept := make([]workspace.Tab, 0, len(state.Tabs))
	for _, tab := range state.Tabs {
		panes := tab.Panes()
		if len(panes) == 1 && panes[0].Document.Path != "" {
			key := filepath.Clean(panes[0].Document.Path)
			if first, ok := seen[key]; ok {
				if state.ActiveTab == tab.ID {
					state.ActiveTab = first
				}
				continue
			}
			seen[key] = tab.ID
		}
		kept = append(kept, tab)
	}
	state.Tabs = kept
	if len(kept) > 0 {
		found := false
		for _, tab := range kept {
			if tab.ID == state.ActiveTab {
				found = true
				break
			}
		}
		if !found {
			state.ActiveTab = kept[len(kept)-1].ID
		}
	}
	return state
}

// openWorkspacePane translates one application restore descriptor into a
// feature-owned note surface and a generic window slot.
func (a *App) openWorkspacePane(request window.PaneRequest) (hostingui.Handle, error) {
	if a == nil || a.windowing.windows == nil {
		return hostingui.Handle{}, errors.New("nativeui: workspace window host is unavailable")
	}
	// A media document is a document of its own: the composition root asks the
	// registry which surface the type opens in, and the media surface renders
	// the tab body. The note editor never sees the file's bytes.
	if request.Path != "" {
		if tp := doctypes.TypeOfPath(request.Path); tp.IsMedia() {
			return a.openImagePane(request)
		}
	}
	note := document.NewRecord("", "", document.RevisionOf(""))
	if request.Path != "" {
		if a.documents.service == nil {
			return hostingui.Handle{}, errors.New("nativeui: document repository is unavailable")
		}
		loaded, err := a.documents.service.Open(request.Path)
		if err != nil {
			return hostingui.Handle{}, err
		}
		note = loaded
	}
	var owner *noteeditor.Content
	content, err := noteeditor.NewNativeContent(request.PaneID, note, request.CursorOffset,
		noteeditor.Dependencies{
			Documents: a.documents.repository, Recovery: a.documents.recovery,
			History: a.documents.history, Events: a.documents.events,
		}, noteeditor.NativeEditorOptions{Editor: a.editorOptionsFor(note.Path, note.Source)}, func(action noteeditor.Action) {
			switch action.Kind {
			case noteeditor.DocumentChanged:
				if a.features.activeLinks != nil {
					a.features.activeLinks.ScheduleDocument(action.Snapshot.Path, action.Snapshot.DiskSource, time.Now())
				}
			case noteeditor.ContentClosed:
				// Disposal stops this pane's workflow. The identity check keeps
				// a replaced surface from releasing its successor.
				a.releasePaneDocument(action.PaneID, owner)
			}
			a.invalidate()
		})
	if err != nil {
		return hostingui.Handle{}, err
	}
	owner = content
	if modal := content.ModalCommands(); modal != nil && a.features.settings != nil {
		modal.SetKeymap(a.features.settings.Runtime().Editor.Keymap)
	}
	handle, err := a.windowing.windows.Open(content, hostingui.Placement{
		Host: window.MainHost, Pane: hostingui.PaneID(request.PaneID), Layer: hostingui.PaneContent,
	})
	if err != nil {
		content.Close()
		return hostingui.Handle{}, err
	}
	// The pane owns its own save workflow from the moment its content exists.
	a.registerPaneDocument(request.PaneID, content)
	// A note with a stored place opens at it. An explicit cursor offset (a
	// restored workspace's own position, or a caller naming a heading) wins:
	// the caller asked for that spot deliberately.
	if request.Path != "" && request.CursorOffset == 0 {
		a.requestOpenPlace(request.PaneID, request.Path)
	}
	if request.Focused {
		a.workspace.activePane = request.PaneID
		a.configureActiveNote(0)
		if focus := content.FocusCommands(); focus != nil {
			focus.Focus()
		}
	}
	return handle, nil
}

// attachWindow is the shell's OnWindow: it keeps the window so state that
// changes outside a frame (a watcher, a theme change, a finished load) can
// ask for the frame that shows it.
func (a *App) attachWindow(w *mygo.Window) {
	if a == nil || w == nil {
		return
	}
	a.windowing.win = w
	// The first window taking the keyboard takes the app-wide commands back
	// from whichever torn-out window held them.
	w.OnFocus(func() { a.windowing.focused = nil })
}

// windowInvalidate asks a live window for a frame; a test replaces it to see
// that a state change schedules one.
var windowInvalidate = func(w *mygo.Window) {
	// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
	w.Invalidate()
}

// invalidate schedules a redraw of every live window. Before the shell creates
// a window there is no presentation tree to invalidate.
func (a *App) invalidate() {
	if a == nil {
		return
	}
	if a.windowing.win != nil && !a.windowing.win.IsDestroyed() {
		windowInvalidate(a.windowing.win)
	}
	for _, session := range a.windowing.sessions {
		if session.Window != nil && !session.Window.IsDestroyed() {
			windowInvalidate(session.Window)
		}
	}
}

// refreshOverlays rebuilds the modal/overlay layer after it opens or closes.
// A refresh asked for while the window builds is a no-op: writing the
// revision would re-run the overlay scope from inside the build that is
// reading it, which is the self-waking effect MyGo reports.
func (a *App) refreshOverlays() {
	if a == nil || a.overlayRev == nil {
		return
	}
	if a.building {
		// The overlay scope is being made from this build: writing the
		// revision now would re-run it inside itself. Post one handler pass
		// for the next frame so an overlay opened or closed by a handler
		// that ran while building still shows immediately afterwards. A
		// build run outside any window (a state-level test) has no context
		// to post to; its explicit refresh after end() still moves the
		// revision.
		a.postOverlayRefresh()
		return
	}
	a.overlayRev.Update(func(v uint64) uint64 { return v + 1 })
}

// postOverlayRefresh queues one overlay revision bump after the current
// build, coalescing multiple requests into one pass.
func (a *App) postOverlayRefresh() {
	if a == nil || a.overlayRefreshQueued {
		return
	}
	c := shellCurrentContext()
	if c == nil {
		return
	}
	a.overlayRefreshQueued = true
	c.Post(func() {
		a.overlayRefreshQueued = false
		if a.overlayRev != nil {
			a.overlayRev.Update(func(v uint64) uint64 { return v + 1 })
		}
	})
}

// shellCurrentContext is ui.Current with a nil answer outside a window, as a
// state-level test or a standalone helper calling refreshOverlays.
func shellCurrentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

// beginBuild marks the window's view as building and returns the function
// that clears it. refresh* must not write their revisions until the build
// ends: a write re-runs the very scope that is being made. The shell's root
// view installs the whole-window guard; the overlay pass uses it locally so
// the rule is exercised even before that hook lands.
func (a *App) beginBuild() func() {
	if a == nil {
		return func() {}
	}
	previous := a.building
	a.building = true
	return func() { a.building = previous }
}

// tabsSnapshot is the tab UI's one read of workspace state: the projection's
// cached snapshot, never a second copy. Earlier builds kept a writable
// workspaceState.state beside the session, so open, close and move could each
// update a different one. The fallback covers an App built without
// initializeWorkspace (unit tests): it is still session-backed, not a copy.
func (a *App) tabsSnapshot() workspace.State {
	if a == nil {
		return workspace.State{}
	}
	if a.tabsView != nil {
		return a.tabsView.Snapshot()
	}
	if a.workspace.session != nil {
		return a.workspace.session.Snapshot()
	}
	return workspace.State{}
}

// refreshTabs re-reads the durable session into the projection after a tab
// mutation. It is the only way tab state changes: open, close, move, activate,
// split and document remap all call it once their session call returns.
func (a *App) refreshTabs() {
	if a == nil {
		return
	}
	if a.tabsView != nil {
		a.tabsView.Refresh()
	}
}

// syncTabStrips pushes the projection's snapshot into every live strip. The
// strips are retained: their signals carry the change, and no host revision
// rebuilds them. Callers refresh the projection from the session first, so a
// mutation refreshes once and every strip reads that one snapshot.
func (a *App) syncTabStrips() {
	if a == nil {
		return
	}
	for _, entry := range a.strips {
		if entry.strip == nil {
			continue
		}
		entry.strip.SetTabs(a.projectStripTabs(entry.session, entry.dark))
	}
}

// refreshWorkspace rebuilds the page/editor subtree after a structural
// transition such as opening or activating a document.
func (a *App) refreshWorkspace() {
	if a == nil || a.workspaceRev == nil || a.building {
		return
	}
	a.workspaceRev.Update(func(v uint64) uint64 { return v + 1 })
}

// refreshSidebar rebuilds only the sidebar's retained subtree after a model
// change. Call it from callbacks or handlers, never from the sidebar's own
// build.
//
// The library is part of that model: the collection rows count from it, and
// the overview projects it. Rebuilding it here keeps one trigger for both, so
// a model change that reaches the sidebar also reaches the page it opens; it
// is a no-op unless a revision or the recent list moved.
func (a *App) refreshSidebar() {
	if a == nil || a.sidebarRev == nil || a.building {
		return
	}
	a.refreshLibrary()
	a.sidebarRev.Update(func(v uint64) uint64 { return v + 1 })
}

// persistWorkspace records state, ignoring the expected ErrUnavailable and showing other errors once.
func (a *App) persistWorkspace(state workspace.State) {
	if err := a.workspaceRestorer.Persist(state); err != nil && !errors.Is(err, workspace.ErrUnavailable) && err.Error() != a.statusLine.text {
		a.notice(err.Error())
	}
}
