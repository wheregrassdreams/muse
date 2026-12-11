package shell

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	applicationwindow "github.com/wheregrassdreams/tarn/internal/application/window"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/workspace"
	"strings"
	"time"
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
	place    workspace.Position
	attempts int
}

// requestPositionRestore remembers where a history target or a stored place
// was left. The open that follows may load and lay the pane out
// asynchronously, so the place waits for applyPendingRestore instead of being
// applied to whatever document happens to be showing now.
func (a *App) requestPositionRestore(pane workspace.PaneID, path string, place workspace.Position) {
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

// placeSaveDelay is how long a changed place waits before the cache is
// rewritten. Places change on navigation and on closing a tab, never on a
// keystroke; the delay still coalesces a burst of opens into one atomic write.
const placeSaveDelay = 750 * time.Millisecond

// placeOfCommands captures a whole place from a live pane. A renderer with
// only caret and scroll still yields a usable place; the richer port adds the
// selection's direction, the folds, the block scroll and the Vim mode.
func placeOfCommands(commands noteeditor.Commands) (workspace.Position, bool) {
	if commands == nil {
		return workspace.Position{}, false
	}
	snapshot := commands.Snapshot()
	path := workspace.NormalizePlacePath(snapshot.Path)
	if path == "" {
		return workspace.Position{}, false
	}
	place := workspace.Position{Path: path}
	if navigation := commands.NavigationCommands(); navigation != nil {
		place.Caret = navigation.Caret()
		place.Scroll = navigation.ScrollY()
		selected := navigation.SelectionRange()
		place.Selection = workspace.TextRange{Start: selected.Start, End: selected.End}
	}
	if commands := commands.PlaceCommands(); commands != nil {
		captured := commands.Place()
		place.Caret = captured.Caret
		place.Selection = workspace.TextRange{
			Start: captured.Selection.Start,
			End:   captured.Selection.End,
		}
		place.Scroll = captured.Scroll
		place.Horizontal = blockScrollsFromSurface(captured.Horizontal)
		place.Folds = textRangesFromSurface(captured.Folds)
		place.Mode = captured.Mode
	}
	return place, true
}

func surfacePlace(place workspace.Position) noteeditor.Place {
	return noteeditor.Place{
		Caret:      place.Caret,
		Selection:  noteeditor.TextRange{Start: place.Selection.Start, End: place.Selection.End},
		Scroll:     place.Scroll,
		Horizontal: blockScrollsToSurface(place.Horizontal),
		Folds:      textRangesToSurface(place.Folds),
		Mode:       place.Mode,
	}
}

func blockScrollsFromSurface(items []noteeditor.BlockScroll) []workspace.BlockScroll {
	if len(items) == 0 {
		return nil
	}
	result := make([]workspace.BlockScroll, len(items))
	for i, item := range items {
		result[i] = workspace.BlockScroll{Offset: item.Offset, X: item.X}
	}
	return result
}

func blockScrollsToSurface(items []workspace.BlockScroll) []noteeditor.BlockScroll {
	if len(items) == 0 {
		return nil
	}
	result := make([]noteeditor.BlockScroll, len(items))
	for i, item := range items {
		result[i] = noteeditor.BlockScroll{Offset: item.Offset, X: item.X}
	}
	return result
}

func textRangesFromSurface(items []noteeditor.TextRange) []workspace.TextRange {
	if len(items) == 0 {
		return nil
	}
	result := make([]workspace.TextRange, len(items))
	for i, item := range items {
		result[i] = workspace.TextRange{Start: item.Start, End: item.End}
	}
	return result
}

func textRangesToSurface(items []workspace.TextRange) []noteeditor.TextRange {
	if len(items) == 0 {
		return nil
	}
	result := make([]noteeditor.TextRange, len(items))
	for i, item := range items {
		result[i] = noteeditor.TextRange{Start: item.Start, End: item.End}
	}
	return result
}

// setPlaceRepository installs the vault place repository and forgets any
// cache loaded from a previous one.
func (a *App) setPlaceRepository(repository workspace.PlaceRepository) {
	if a == nil {
		return
	}
	a.placeRepository = repository
	a.places = nil
	a.placeRoot = ""
	a.placesDirty = false
}

// placeCache returns the current vault's place cache, loading it on first
// use. A vault switch saves the old cache before loading the new one, so two
// vaults never share a place even though they share the cache root.
func (a *App) placeCache() *workspace.PlaceCache {
	if a == nil || a.placeRepository == nil {
		return nil
	}
	root := workspace.NormalizePlacePath(a.root)
	if root == "" {
		return nil
	}
	if a.places != nil && a.placeRoot == root {
		return a.places
	}
	if a.places != nil {
		_ = a.places.Save()
	}
	a.places = workspace.NewPlaceCache(a.placeRepository, root)
	a.placeRoot = root
	a.placesDirty = false
	return a.places
}

// rememberPlaceInCache records a place in the current vault's cache and marks
// the file for a debounced write. The in-memory cache is immediate, so a note
// reopened before the debounce fires still returns to its place.
func (a *App) rememberPlaceInCache(place workspace.Position) {
	cache := a.placeCache()
	if cache == nil || place.Path == "" {
		return
	}
	if cache.Put(place) {
		a.markPlacesDirty()
	}
}

// markPlacesDirty schedules a cache write. The app's shared tick owns the
// clock, so a burst of captures becomes one atomic save.
func (a *App) markPlacesDirty() {
	if a == nil {
		return
	}
	a.placesDirty = true
	a.placesDirtyAt = time.Now()
	a.invalidate()
}

// maybeSavePlaces writes the cache when a change has settled.
func (a *App) maybeSavePlaces(now time.Time) {
	if a == nil || !a.placesDirty || a.places == nil {
		return
	}
	if now.Sub(a.placesDirtyAt) < placeSaveDelay {
		return
	}
	a.flushPlaces()
}

// flushPlaces prunes deleted paths and writes the cache now. It is used by the
// debounce and when the window is closing, where waiting is not an option.
func (a *App) flushPlaces() {
	if a == nil || a.places == nil {
		return
	}
	if err := a.places.Save(); err != nil {
		return
	}
	a.placesDirty = false
}

// persistPlacesNow captures every open note's place and writes the cache. It
// is the shutdown path: a note left open in a tab has no navigation to capture
// it, and the next launch should still find it where it was.
func (a *App) persistPlacesNow() {
	if a == nil {
		return
	}
	a.captureAllPlaces()
	a.flushPlaces()
}

// captureAllPlaces records the place of every live note pane. A pane whose
// content is gone or shows another document is skipped.
func (a *App) captureAllPlaces() {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return
	}
	for _, tab := range a.workspace.state.Tabs {
		for _, pane := range tab.Panes() {
			a.capturePlaceForPane(pane.ID)
		}
	}
}

// capturePlaceForPane captures one pane's place by handle, without making it
// the focused pane. Closing a tab uses this for every pane in the tab,
// including background ones whose editor state is still live.
func (a *App) capturePlaceForPane(pane workspace.PaneID) (workspace.Position, bool) {
	if a == nil || a.workspace.host == nil || a.windowing.windows == nil {
		return workspace.Position{}, false
	}
	handle := a.workspace.host.PaneHandle(pane)
	if handle.IsZero() {
		return workspace.Position{}, false
	}
	var place workspace.Position
	found := false
	_ = noteeditor.WithCommands(a.windowing.windows, handle, func(commands noteeditor.Commands) error {
		captured, ok := placeOfCommands(commands)
		if !ok {
			return nil
		}
		place, found = captured, true
		return nil
	})
	if !found {
		return workspace.Position{}, false
	}
	a.rememberPlaceInCache(place)
	if history := a.activeHistory(); history != nil {
		if current, ok := history.CurrentEntry(); ok && sameDocumentPath(current.Path, place.Path) {
			history.SetCurrentPlace(place)
		}
	}
	return place, true
}

// placeForOpen returns the place a note should open at. The cache is the
// newest source (a closed tab writes it immediately), with navigation history
// as the fallback for a session that has not written its cache yet.
func (a *App) placeForOpen(path string) (workspace.Position, bool) {
	if a == nil || path == "" {
		return workspace.Position{}, false
	}
	path = workspace.NormalizePlacePath(path)
	if cache := a.placeCache(); cache != nil {
		if place, ok := cache.Get(path); ok {
			return place, true
		}
	}
	if history := a.activeHistory(); history != nil {
		if entry, ok := history.EntryFor(path); ok && !entry.Zero() {
			return entry, true
		}
	}
	return workspace.Position{}, false
}

// requestOpenPlace queues the stored place for a pane that is about to show a
// note. It is called at the one point every pane surface is created, so a note
// opened from the palette, the sidebar or a restored workspace all arrive at
// their place; back/forward replaces the request with the committed entry.
func (a *App) requestOpenPlace(pane workspace.PaneID, path string) {
	if a == nil || path == "" {
		return
	}
	if place, ok := a.placeForOpen(path); ok {
		a.requestPositionRestore(pane, path, place)
	}
}

// paneForDocument finds the live pane showing a path, for a history target
// that is already open.
func (a *App) paneForDocument(path string) (workspace.PaneID, bool) {
	if a == nil || path == "" {
		return "", false
	}
	if _, pane, ok := a.tabForPath(path); ok {
		return pane, true
	}
	return "", false
}
