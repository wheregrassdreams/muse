package shell

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/workspace"
)

// windowSession is what a window is looking at. The workspace is shared; a
// window only remembers which pane and tab it shows, so tearing a tab out is
// a second view of the same vault rather than a second application.
//
// The logical state — the tab and pane it focuses, its navigation history and
// whether it is the first window — lives in applicationwindow.Session, which
// owns those transitions. This adapter adds the two things only the toolkit
// knows: the MyGo window and the workbench that composes its frame.
type windowSession struct {
	*applicationwindow.WindowSession
	win *mygo.Window
	// workbench is this window's frame composer. It is built once and keeps
	// its ports on this session, so one window's chrome and canvas are never
	// composed from another window's state.
	workbench *shellui.WorkbenchHost
}

// viewFor returns the window's view: the one workbench over the shared app,
// scoped to the session while that window's frame is built.
func (a *App) viewFor(session *windowSession) func(*ui.Context) {
	return func(c *ui.Context) { a.renderWindow(c, session) }
}

// installWindowOpener gives the app the shell's way to open another window.
// The app owns what that window shows and when its session ends; the shell
// owns the window's chrome and the close notification.
func (a *App) installWindowOpener(runtime *shellui.Runtime) {
	if a == nil || runtime == nil {
		return
	}
	a.windowing.openToolWindow = runtime.OpenToolWindow
	a.windowing.openWindow = func(session *windowSession) *mygo.Window {
		window := runtime.OpenAuxiliaryWindow(a.viewFor(session), a.windowTitle(session), func() {
			a.endWindowSession(session)
		})
		if window != nil {
			window.OnFocus(func() { a.windowing.focused = session })
		}
		return window
	}
}

// openTabWindow opens the note a torn-out pill shows in a window of its own.
// Nothing is moved: the tab stays in the shared workspace, so the source
// window keeps showing it and both windows view the same vault.
func (a *App) openTabWindow(tabID workspace.TabID, path string) {
	if a == nil {
		return
	}
	tab, ok := a.tabForWindow(tabID, path)
	if !ok {
		return
	}
	if err := a.ensureTabPane(tab); err != nil {
		a.notice(err.Error())
		return
	}
	session := &windowSession{WindowSession: applicationwindow.NewWindowSession(
		applicationwindow.ID(tab.ID), tab.ID, tab.ActivePaneID, false,
	)}
	session.Record(panePath(tab, tab.ActivePaneID))
	if a.windowing.openWindow != nil {
		session.win = a.windowing.openWindow(session)
	}
	a.windowing.sessions = append(a.windowing.sessions, session)
	if session.win == nil {
		// The toolkit has no window to give (a headless app, a stopped event
		// loop): the session is still what a window would show, and the tab
		// keeps its source window. The shell's opener ends the session when a
		// real window closes.
		return
	}
	// A new window comes up focused: app-wide commands (Cmd+S, the menus)
	// act on its note from here on.
	a.windowing.focused = session
	a.titleWindow(session)
}

// tabForWindow finds the tab a torn-out pill shows. The id comes from the
// strip; the vault-relative path is the fallback for a release that outlived
// the tab it named.
func (a *App) tabForWindow(tabID workspace.TabID, path string) (workspace.Tab, bool) {
	if tab, ok := a.tabByID(tabID); ok {
		return tab, true
	}
	if absolute, ok := a.absoluteVaultPath(path); ok {
		if id, _, live := a.tabForPath(absolute); live {
			return a.tabByID(id)
		}
	}
	return workspace.Tab{}, false
}

// tabByID resolves a tab of the shared workspace by identity.
func (a *App) tabByID(tabID workspace.TabID) (workspace.Tab, bool) {
	if a == nil || tabID == "" {
		return workspace.Tab{}, false
	}
	for _, tab := range a.workspace.state.Tabs {
		if tab.ID == tabID {
			return tab, true
		}
	}
	return workspace.Tab{}, false
}

// ensureTabPane gives a tab's active pane a live surface. A tab can sit in the
// strip before its panes were ever built — only the tab a window activated has
// built them — and a second window needs the content it will draw.
func (a *App) ensureTabPane(tab workspace.Tab) error {
	if a == nil || a.workspace.host == nil {
		return nil
	}
	pane := tab.ActivePaneID
	if pane == "" || !a.workspace.host.PaneHandle(pane).IsZero() {
		return nil
	}
	path := panePath(tab, pane)
	if path == "" {
		// An untitled pane has no file to reopen, so there is nothing a
		// second window could show.
		return nil
	}
	// Creating a surface focuses it, and this tab may not be the one the
	// source window shows: give the source its focus back afterwards.
	previous := a.workspace.host.PaneHandle(a.focusedPane())
	if _, err := a.workspace.host.OpenPane(workspaceui.PaneRequest{TabID: tab.ID, PaneID: pane, Path: path}); err != nil {
		return err
	}
	if !previous.IsZero() && a.windowing.windows != nil {
		a.windowing.windows.Focus(previous)
	}
	return nil
}

func paneInTab(tab workspace.Tab, pane workspace.PaneID) bool {
	for _, open := range tab.Panes() {
		if open.ID == pane {
			return true
		}
	}
	return false
}

func panePath(tab workspace.Tab, pane workspace.PaneID) string {
	for _, open := range tab.Panes() {
		if open.ID == pane {
			return open.Document.Path
		}
	}
	return ""
}

// sessionTab resolves the tab a window shows and keeps its pane honest as the
// shared workspace re-splits. false means the tab is gone and the window has
// nothing left to show.
func (a *App) sessionTab(session *windowSession) (workspace.Tab, bool) {
	if session == nil || session.Tab == "" {
		return workspace.Tab{}, false
	}
	tab, ok := a.tabByID(session.Tab)
	if !ok {
		return workspace.Tab{}, false
	}
	if session.Pane == "" || !paneInTab(tab, session.Pane) {
		session.Pane = tab.ActivePaneID
	}
	return tab, true
}

// windowHasContent reports whether a window still has a tab to show. The
// shared workspace may close a tab (a move, a trash) that a window shows; that
// window then closes instead of painting an empty shell, and every other
// window keeps its own state.
func (a *App) windowHasContent(session *windowSession) bool {
	if session == nil {
		return true
	}
	if _, ok := a.sessionTab(session); ok {
		return true
	}
	a.closeSessionWindow(session)
	return false
}

// showSessionTab points a window at another tab of the shared workspace,
// building that tab's surface if it was never shown. The tab was already open;
// other windows keep their own tab.
func (a *App) showSessionTab(session *windowSession, tabID workspace.TabID) {
	if a == nil || session == nil || tabID == "" {
		return
	}
	tab, ok := a.tabByID(tabID)
	if !ok {
		return
	}
	if err := a.ensureTabPane(tab); err != nil {
		a.notice(err.Error())
		return
	}
	session.Attach(tab.ID, tab.ActivePaneID)
	a.titleWindow(session)
	a.invalidate()
}

// endWindowSession forgets a window without touching the shared workspace: the
// tab, its content and every other window stay exactly as they were.
func (a *App) endWindowSession(session *windowSession) {
	if a == nil || session == nil {
		return
	}
	if a.windowing.focused == session {
		a.windowing.focused = nil
	}
	for i, open := range a.windowing.sessions {
		if open == session {
			a.windowing.sessions = append(a.windowing.sessions[:i], a.windowing.sessions[i+1:]...)
			return
		}
	}
}

// closeSessionWindow ends a session and closes the window that showed it. The
// window closes once the frame that decided it has returned: this runs inside
// that window's own draw, and native windows are not destroyed mid-draw.
func (a *App) closeSessionWindow(session *windowSession) {
	if a == nil || session == nil {
		return
	}
	a.endWindowSession(session)
	window := session.win
	if window == nil || window.IsDestroyed() {
		return
	}
	time.AfterFunc(0, func() {
		mygo.RunOnMain(func() {
			if !window.IsDestroyed() {
				window.Close()
			}
		})
	})
}

// windowOf is the toolkit window a frame belongs to: a session's own window, or
// the primary window for the app-wide view.
func (a *App) windowOf(session *windowSession) *mygo.Window {
	if session != nil && session.win != nil {
		return session.win
	}
	return a.windowing.win
}

// withSession routes work that belongs to a window's document — saving,
// exporting, the properties panel — to that window's pane while it runs. A
// window's input arrives outside its frame, so the renderer captures the
// session and hands it back here.
func (a *App) withSession(session *windowSession, fn func()) {
	if a == nil || session == nil {
		if fn != nil {
			fn()
		}
		return
	}
	previous := a.windowing.viewing
	a.windowing.viewing = session
	defer func() { a.windowing.viewing = previous }()
	fn()
}

// windowTitle names a window after the note it shows.
func (a *App) windowTitle(session *windowSession) string {
	if session == nil {
		return ""
	}
	if tab, ok := a.tabByID(session.Tab); ok {
		return a.tabTitle(tab)
	}
	return ""
}

func (a *App) titleWindow(session *windowSession) {
	if session == nil || session.win == nil {
		return
	}
	if title := a.windowTitle(session); title != "" {
		session.win.SetTitle(title)
	}
}
