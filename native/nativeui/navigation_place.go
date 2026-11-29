package nativeui

import (
	"time"

	workspaceapp "muse/application/workspace"
	noteeditor "muse/nativeui/workbench/features/editor/surface"
	"muse/workspace"
)

// placeSaveDelay is how long a changed place waits before the cache is
// rewritten. Places change on navigation and on closing a tab, never on a
// keystroke; the delay still coalesces a burst of opens into one atomic write.
const placeSaveDelay = 750 * time.Millisecond

// placeOfCommands captures a whole place from a live pane. A renderer with
// only caret and scroll still yields a usable place; the richer port adds the
// selection's direction, the folds, the block scroll and the Vim mode.
func placeOfCommands(commands noteeditor.Commands) (workspaceapp.Place, bool) {
	if commands == nil {
		return workspaceapp.Place{}, false
	}
	snapshot := commands.Snapshot()
	path := workspaceapp.NormalizePlacePath(snapshot.Path)
	if path == "" {
		return workspaceapp.Place{}, false
	}
	place := workspaceapp.Place{Path: path}
	if navigation := commands.NavigationCommands(); navigation != nil {
		place.Caret = navigation.Caret()
		place.Scroll = navigation.ScrollY()
		selected := navigation.SelectionRange()
		place.Selection = workspaceapp.TextRange{Start: selected.Start, End: selected.End}
	}
	if commands := commands.PlaceCommands(); commands != nil {
		captured := commands.Place()
		place.Caret = captured.Caret
		place.Selection = workspaceapp.TextRange{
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

func surfacePlace(place workspaceapp.Place) noteeditor.Place {
	return noteeditor.Place{
		Caret:      place.Caret,
		Selection:  noteeditor.TextRange{Start: place.Selection.Start, End: place.Selection.End},
		Scroll:     place.Scroll,
		Horizontal: blockScrollsToSurface(place.Horizontal),
		Folds:      textRangesToSurface(place.Folds),
		Mode:       place.Mode,
	}
}

func blockScrollsFromSurface(items []noteeditor.BlockScroll) []workspaceapp.BlockScroll {
	if len(items) == 0 {
		return nil
	}
	result := make([]workspaceapp.BlockScroll, len(items))
	for i, item := range items {
		result[i] = workspaceapp.BlockScroll{Offset: item.Offset, X: item.X}
	}
	return result
}

func blockScrollsToSurface(items []workspaceapp.BlockScroll) []noteeditor.BlockScroll {
	if len(items) == 0 {
		return nil
	}
	result := make([]noteeditor.BlockScroll, len(items))
	for i, item := range items {
		result[i] = noteeditor.BlockScroll{Offset: item.Offset, X: item.X}
	}
	return result
}

func textRangesFromSurface(items []noteeditor.TextRange) []workspaceapp.TextRange {
	if len(items) == 0 {
		return nil
	}
	result := make([]workspaceapp.TextRange, len(items))
	for i, item := range items {
		result[i] = workspaceapp.TextRange{Start: item.Start, End: item.End}
	}
	return result
}

func textRangesToSurface(items []workspaceapp.TextRange) []noteeditor.TextRange {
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
func (a *App) setPlaceRepository(repository workspaceapp.PlaceRepository) {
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
func (a *App) placeCache() *workspaceapp.PlaceCache {
	if a == nil || a.placeRepository == nil {
		return nil
	}
	root := workspaceapp.NormalizePlacePath(a.root)
	if root == "" {
		return nil
	}
	if a.places != nil && a.placeRoot == root {
		return a.places
	}
	if a.places != nil {
		_ = a.places.Save()
	}
	a.places = workspaceapp.NewPlaceCache(a.placeRepository, root)
	a.placeRoot = root
	a.placesDirty = false
	return a.places
}

// rememberPlaceInCache records a place in the current vault's cache and marks
// the file for a debounced write. The in-memory cache is immediate, so a note
// reopened before the debounce fires still returns to its place.
func (a *App) rememberPlaceInCache(place workspaceapp.Place) {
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
	if a == nil || a.workspaceHost == nil || a.windows == nil {
		return
	}
	for _, tab := range a.workspaceState.Tabs {
		for _, pane := range tab.Panes() {
			a.capturePlaceForPane(pane.ID)
		}
	}
}

// capturePlaceForPane captures one pane's place by handle, without making it
// the focused pane. Closing a tab uses this for every pane in the tab,
// including background ones whose editor state is still live.
func (a *App) capturePlaceForPane(pane workspace.PaneID) (workspaceapp.Place, bool) {
	if a == nil || a.workspaceHost == nil || a.windows == nil {
		return workspaceapp.Place{}, false
	}
	handle := a.workspaceHost.PaneHandle(pane)
	if handle.IsZero() {
		return workspaceapp.Place{}, false
	}
	var place workspaceapp.Place
	found := false
	_ = noteeditor.WithCommands(a.windows, handle, func(commands noteeditor.Commands) error {
		captured, ok := placeOfCommands(commands)
		if !ok {
			return nil
		}
		place, found = captured, true
		return nil
	})
	if !found {
		return workspaceapp.Place{}, false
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
func (a *App) placeForOpen(path string) (workspaceapp.Place, bool) {
	if a == nil || path == "" {
		return workspaceapp.Place{}, false
	}
	path = workspaceapp.NormalizePlacePath(path)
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
	return workspaceapp.Place{}, false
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
