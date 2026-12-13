package workspace

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// state owns only transient presentation state for the workspace-search
// surface. The application supplies recent notes and matched results in View.
type state struct {
	open            bool
	visible         bool
	closing         bool
	openStart       time.Time
	closeStart      time.Time
	query           string
	mode            Mode
	scope           string
	sort            SortMode
	selected        int
	revealSelection bool
	visibleCount    int
	scroll          *ui.ScrollState
	indicator       scrollbar.Indicator
	inputFocus      ui.Element
	// The signals the retained view follows: the state stays the one
	// source the host reads, and these mirror it for the elements.
	visibleSig *ui.Signal[bool]
	querySig   *ui.Signal[string]
	modeSig    *ui.Signal[Mode]
	scopeSig   *ui.Signal[string]
	sortSig    *ui.Signal[SortMode]
	selSig     *ui.Signal[int]
	// revSig changes whenever the row order can: a query, scope, sort or
	// mode change rebuilds the results.
	revSig *ui.Signal[uint64]
	// alphaSig and scaleSig carry the surface's open/close motion.
	alphaSig *ui.Signal[float32]
	scaleSig *ui.Signal[float32]
}

func newState() state {
	return state{
		mode:       FullText,
		scroll:     ui.NewScrollState(),
		visibleSig: ui.NewSignal(false),
		querySig:   ui.NewSignal(""),
		modeSig:    ui.NewSignal(FullText),
		scopeSig:   ui.NewSignal(""),
		sortSig:    ui.NewSignal(SortNatural),
		selSig:     ui.NewSignal(0),
		revSig:     ui.NewSignal(uint64(0)),
		alphaSig:   ui.NewSignal(float32(1)),
		scaleSig:   ui.NewSignal(float32(1)),
	}
}

// syncSignals copies the state's fields into its signals. Tests and hosts
// may set a field directly before the view is made; this is what the
// retained elements read.
func (s *state) syncSignals() {
	if s.visibleSig == nil {
		*s = newState()
		return
	}
	// The dialog opens last: its content reads the other signals, and an
	// open before they are set made the field take the last query again.
	s.querySig.Set(s.query)
	s.modeSig.Set(s.mode)
	s.scopeSig.Set(s.scope)
	s.sortSig.Set(s.sort)
	s.selSig.Set(s.selected)
	s.visibleSig.Set(s.visible)
}

// bumpRows tells the view's result list that the row order changed.
func (s *state) bumpRows() {
	if s.revSig != nil {
		s.revSig.Set(s.revSig.Peek() + 1)
	}
}

func (s *state) selectedNow() int {
	if s.selSig == nil {
		return s.selected
	}
	return s.selSig.Peek()
}

func (s *state) show() {
	if s == nil {
		return
	}
	s.open = true
	s.visible = true
	s.closing = false
	s.openStart = time.Time{}
	s.closeStart = time.Time{}
	s.query = ""
	s.scope = ""
	s.sort = SortNatural
	s.selected = 0
	s.revealSelection = false
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
	s.syncSignals()
	s.bumpRows()
}

// close starts the surface's exit. It stays visible until the motion reaches
// its far endpoint; the renderer owns that clock so an action never needs a
// Context.
func (s *state) close() {
	if s == nil || (!s.open && !s.visible) {
		return
	}
	s.open = false
	s.closing = true
	s.visible = true
	s.closeStart = time.Time{}
}

func (s state) isOpen() bool       { return s.open }
func (s state) queryValue() string { return s.query }
func (s state) modeValue() Mode    { return s.mode }
func (s state) selection() int     { return s.selected }
func (s state) scopeValue() string { return s.scope }
func (s state) sortValue() SortMode {
	return s.sort
}

// motion returns the surface's visibility, 0 at its near endpoint and 1 at
// rest, whether it is leaving, and whether the motion is over. ReduceMotion
// keeps the same endpoints without the travel.
func (s *state) motion(now time.Time, reduce bool) (p float32, closing, done bool) {
	if s == nil {
		return 0, false, true
	}
	if s.closing {
		if reduce {
			return 0, true, true
		}
		if s.closeStart.IsZero() {
			s.closeStart = now
		}
		elapsed := now.Sub(s.closeStart)
		if elapsed >= surfaceCloseDuration {
			return 0, true, true
		}
		return 1 - float32(elapsed)/float32(surfaceCloseDuration), true, false
	}
	if !s.open {
		return 0, false, true
	}
	if reduce {
		return 1, false, false
	}
	if s.openStart.IsZero() {
		s.openStart = now
	}
	elapsed := now.Sub(s.openStart)
	if elapsed >= surfaceOpenDuration {
		return 1, false, false
	}
	return float32(elapsed) / float32(surfaceOpenDuration), false, false
}

func (s *state) setQuery(query string) {
	if s == nil || s.query == query {
		return
	}
	s.query = query
	s.scope = ""
	s.selected = 0
	s.revealSelection = false
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
	s.syncSignals()
	s.bumpRows()
}

func (s *state) setScope(scope string) {
	if s == nil || s.scope == scope {
		return
	}
	s.scope = scope
	s.selected = 0
	s.revealSelection = false
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
	s.syncSignals()
	s.bumpRows()
}

func (s *state) toggleSort() {
	if s == nil {
		return
	}
	if s.sort == SortTitle {
		s.sort = SortNatural
	} else {
		s.sort = SortTitle
	}
	s.selected = 0
	s.revealSelection = false
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
	s.syncSignals()
	s.bumpRows()
}

func (s *state) focusInput() {
	if s != nil && s.inputFocus.Valid() {
		s.inputFocus.Focus()
	}
}

// visibleResults estimates the rows the list shows from its scroll offset:
// the list's row height is fixed (surface.rowH), and the pane holds
// surfaceRows when it has its settled height.
func (s state) visibleResults() (first, last int) {
	count := s.visibleCount
	if count <= 0 {
		return 0, -1
	}
	first = max(int(max(s.scroll.Y(), 0)/surface.rowH), 0)
	last = min(first+surfaceRows-1, count-1)
	return first, last
}

func (s *state) setMode(mode Mode) {
	if s == nil || (mode != FullText && mode != Literal) {
		return
	}
	s.mode = mode
	s.selected = 0
	s.revealSelection = false
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
	s.syncSignals()
	s.bumpRows()
}
func (s *state) selectResult(index int, reveal bool) {
	if s == nil {
		return
	}
	s.selected = max(index, 0)
	s.revealSelection = reveal
	if s.selSig != nil {
		s.selSig.Set(s.selected)
	}
}

// Apply commits view-state transitions from typed actions. The application
// still owns query execution and performs navigation for OpenResult/OpenRecent.
func (s *state) apply(action Action) {
	if s == nil {
		return
	}
	switch action.Kind {
	case QueryChanged:
		s.setQuery(action.Query)
	case ModeChanged:
		s.setMode(action.Mode)
	case MoveSelection:
		s.selectResult(action.Index, true)
	case Dismiss:
		s.close()
	}
}

// items projects the view to the row order the surface is showing: the
// active folder scope, then the chosen sort. It is the only filtering this
// panel does; the engine's hits and their relevance order are untouched.
func (s *state) items(view View) []int {
	recent := strings.TrimSpace(s.query) == ""
	paths, titles, n := viewRows(view, recent)
	if n < 0 {
		return nil
	}
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if s.scope == "" || scopeOf(paths(i)) == s.scope {
			out = append(out, i)
		}
	}
	if s.sort == SortTitle {
		sort.SliceStable(out, func(a, b int) bool {
			left, right := strings.ToLower(titles(out[a])), strings.ToLower(titles(out[b]))
			if left == right {
				return paths(out[a]) < paths(out[b])
			}
			return left < right
		})
	}
	return out
}

// scopes lists the first-level folders the current corpus can be narrowed to,
// most hits first, capped at four so a deep vault cannot overflow the strip.
// The vault root is not a chip: it is what "All" already means.
func (s *state) scopes(view View) []string {
	recent := strings.TrimSpace(s.query) == ""
	paths, _, n := viewRows(view, recent)
	if n <= 0 {
		return nil
	}
	type folder struct {
		name string
		hits int
	}
	folders := make([]folder, 0, 6)
	at := make(map[string]int, 6)
	for i := 0; i < n; i++ {
		scope := scopeOf(paths(i))
		if scope == "" {
			continue
		}
		if i, ok := at[scope]; ok {
			folders[i].hits++
			continue
		}
		at[scope] = len(folders)
		folders = append(folders, folder{name: scope, hits: 1})
	}
	sort.SliceStable(folders, func(a, b int) bool {
		if folders[a].hits != folders[b].hits {
			return folders[a].hits > folders[b].hits
		}
		return folders[a].name < folders[b].name
	})
	out := make([]string, 0, min(len(folders), maxScopeChips))
	for i := 0; i < len(folders) && i < maxScopeChips; i++ {
		out = append(out, folders[i].name)
	}
	return out
}

// reconcileScope drops a folder filter the new query no longer has a folder
// for, so a query cannot leave the surface showing only an empty filter.
func (s *state) reconcileScope(view View) {
	if s == nil || s.scope == "" {
		return
	}
	for _, scope := range s.scopes(view) {
		if scope == s.scope {
			return
		}
	}
	s.setScope("")
}

// viewRows names the row source for the current query: the recents while the
// field is empty, the hits otherwise. n is -1 when no source is ready.
func viewRows(view View, recent bool) (path func(int) string, title func(int) string, n int) {
	if recent {
		recentPath := func(i int) string { return view.Recent[i].Path }
		recentTitle := func(i int) string { return view.Recent[i].Title }
		return recentPath, recentTitle, len(view.Recent)
	}
	if view.Availability != Ready {
		return nil, nil, -1
	}
	resultPath := func(i int) string { return view.Results[i].Path }
	resultTitle := func(i int) string { return view.Results[i].Title }
	return resultPath, resultTitle, len(view.Results)
}

// Handle owns one workspace-search panel state instance. The application may
// query the current intent and submit typed transitions, while the state and
// toolkit list/scroll internals remain private to this package.
type Handle struct{ state state }

func NewHandle() *Handle { return &Handle{state: newState()} }

func (h *Handle) Open() {
	if h != nil {
		h.state.show()
	}
}

func (h *Handle) Close() {
	if h != nil {
		h.state.close()
	}
}

func (h *Handle) IsOpen() bool { return h != nil && h.state.isOpen() }

// Visible reports that the surface is still on screen, which includes the
// 170 ms it spends leaving after IsOpen has gone false. The overlay pass
// keeps drawing while this is true; the logical open state stays false so
// queries, focus and modal ownership end on the dismissal, not the fade.
func (h *Handle) Visible() bool { return h != nil && h.state.visible }
func (h *Handle) Query() string {
	if h == nil {
		return ""
	}
	return h.state.queryValue()
}
func (h *Handle) Mode() Mode {
	if h == nil {
		return FullText
	}
	return h.state.modeValue()
}
func (h *Handle) Selection() int {
	if h == nil {
		return 0
	}
	return h.state.selection()
}

// Scope and Sort expose the surface's own projection state, which the
// application does not need for querying but tests and diagnostics read.
func (h *Handle) Scope() string {
	if h == nil {
		return ""
	}
	return h.state.scopeValue()
}

func (h *Handle) Sort() SortMode {
	if h == nil {
		return SortNatural
	}
	return h.state.sortValue()
}

// Apply lets the composition root request panel state transitions through the
// same typed action contract used by rendered controls.
func (h *Handle) Apply(action Action) {
	if h != nil {
		h.state.apply(action)
	}
}

// InputFocused reports whether the query field has the keyboard focus in the
// frame just committed. The pane opens with it set: the field is the dialog's
// first stop, and its caret is the first frame's sign that typing will land.
func (h *Handle) InputFocused() bool {
	if h == nil {
		return false
	}
	return h.state.inputFocus.Focused()
}

func (h *Handle) FocusInput() {
	if h != nil {
		h.state.focusInput()
	}
}

// VisibleResults returns the row range currently visible in the list. The
// toolkit's scroll state and list implementation remain private to this panel.
func (h *Handle) VisibleResults() (first, last int) {
	if h == nil {
		return 0, -1
	}
	return h.state.visibleResults()
}

func (h *Handle) Render(view View, dispatch func(Action)) {
	if h != nil {
		render(&h.state, view, dispatch)
	}
}
