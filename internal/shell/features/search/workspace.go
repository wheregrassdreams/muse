// Package search renders workspace search and find/replace and translates
// their interaction into typed actions. Query execution, matching, and
// navigation remain application concerns.
package search

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/image/thumbnail"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/wheelscope"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	keycapui "github.com/wheregrassdreams/tarn/internal/ui/widgets/keycap"
	domainsearch "github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"sort"
	"strings"
	"time"
)

// workspaceState owns only transient presentation workspaceState for the workspace-search
// surface. The application supplies recent notes and matched results in View.
type workspaceState struct {
	open            bool
	visible         bool
	closing         bool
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
	// p is the surface's visibility, 0 at its near endpoint and 1 at rest:
	// the one value the scale, the opacity and the backdrop follow. It is
	// made when the pane opens, at a point where a window is current.
	p *ui.Animated
}

func newWorkspaceState() workspaceState {
	return workspaceState{
		mode:       FullText,
		scroll:     ui.NewScrollState(),
		visibleSig: ui.NewSignal(false),
		querySig:   ui.NewSignal(""),
		modeSig:    ui.NewSignal(FullText),
		scopeSig:   ui.NewSignal(""),
		sortSig:    ui.NewSignal(SortNatural),
		selSig:     ui.NewSignal(0),
		revSig:     ui.NewSignal(uint64(0)),
	}
}

// syncSignals copies the state's fields into its signals. Tests and hosts
// may set a field directly before the view is made; this is what the
// retained elements read.
func (s *workspaceState) syncSignals() {
	if s.visibleSig == nil {
		*s = newWorkspaceState()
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
func (s *workspaceState) bumpRows() {
	if s.revSig != nil {
		s.revSig.Set(s.revSig.Peek() + 1)
	}
}

func (s *workspaceState) selectedNow() int {
	if s.selSig == nil {
		return s.selected
	}
	return s.selSig.Peek()
}

func (s *workspaceState) show() {
	if s == nil {
		return
	}
	s.open = true
	s.visible = true
	s.closing = false
	s.query = ""
	s.scope = ""
	s.sort = SortNatural
	s.selected = 0
	s.revealSelection = false
	s.scroll = ui.NewScrollState()
	s.indicator = scrollbar.Indicator{}
	s.syncSignals()
	s.bumpRows()
	// The entrance is the animated value: 0 is the pane's near endpoint and
	// 1 its resting place. The value is made here, in the open handler, so it
	// belongs to the window rather than to one build of the overlay.
	if p := s.ensureMotion(); p != nil {
		p.Set(1)
	}
}

// close starts the surface's exit. It stays visible until the animated value
// reaches its far endpoint; a Transition cannot report that a leave finished
// (a known limit in v1), so the exit is the same animated value.
func (s *workspaceState) close() {
	if s == nil || (!s.open && !s.visible) {
		return
	}
	s.open = false
	s.closing = true
	s.visible = true
	if p := s.ensureMotion(); p != nil {
		p.Animate(0, motion.Scroll)
		// Under Reduce Motion the value settles in this call, and Settled was
		// already true from the open: the watch has no change to see, so the
		// pane finishes here.
		if p.Settled() {
			s.finishClose()
		}
	}
}

// finishClose hides the pane once the exit has landed, and is safe to call
// more than once.
func (s *workspaceState) finishClose() {
	if !s.closing {
		return
	}
	s.closing = false
	s.visible = false
	if s.visibleSig != nil {
		s.visibleSig.Set(false)
	}
}

// ensureMotion makes the surface's visibility value on first use and returns
// it, or nil outside a window, where tests drive the pane without motion.
// The value outlives the build that shows it; the watch clears the pane when
// the exit lands, which is what Close's caller cannot know itself.
func (s *workspaceState) ensureMotion() *ui.Animated {
	if s.p != nil {
		return s.p
	}
	if currentContext() == nil {
		return nil
	}
	p := ui.NewAnimated(0, motion.Reveal)
	s.p = p
	ui.Watch(p.Settled, func(rest, _ bool) {
		if rest {
			s.finishClose()
		}
	})
	return p
}

func (s workspaceState) isOpen() bool       { return s.open }
func (s workspaceState) queryValue() string { return s.query }
func (s workspaceState) modeValue() Mode    { return s.mode }
func (s workspaceState) selection() int     { return s.selected }
func (s workspaceState) scopeValue() string { return s.scope }
func (s workspaceState) sortValue() SortMode {
	return s.sort
}

// currentContext is ui.Current with a nil answer outside a window, where a
// package test may open the pane before a window exists.
func currentContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

func (s *workspaceState) setQuery(query string) {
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

func (s *workspaceState) setScope(scope string) {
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

func (s *workspaceState) toggleSort() {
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

func (s *workspaceState) focusInput() {
	if s != nil && s.inputFocus.Valid() {
		s.inputFocus.Focus()
	}
}

// visibleResults estimates the rows the list shows from its scroll offset:
// the list's row height is fixed (surface.rowH), and the pane holds
// surfaceRows when it has its settled height.
func (s workspaceState) visibleResults() (first, last int) {
	count := s.visibleCount
	if count <= 0 {
		return 0, -1
	}
	first = max(int(max(s.scroll.Y(), 0)/surface.rowH), 0)
	last = min(first+surfaceRows-1, count-1)
	return first, last
}

func (s *workspaceState) setMode(mode Mode) {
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
func (s *workspaceState) selectResult(index int, reveal bool) {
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
func (s *workspaceState) apply(action WorkspaceAction) {
	if s == nil {
		return
	}
	switch action.Kind {
	case WorkspaceQueryChanged:
		s.setQuery(action.Query)
	case WorkspaceModeChanged:
		s.setMode(action.Mode)
	case WorkspaceMoveSelection:
		s.selectResult(action.Index, true)
	case WorkspaceDismiss:
		s.close()
	}
}

// items projects the view to the row order the surface is showing: the
// active folder scope, then the chosen sort. It is the only filtering this
// panel does; the engine's hits and their relevance order are untouched.
func (s *workspaceState) items(view WorkspaceView) []int {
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
func (s *workspaceState) scopes(view WorkspaceView) []string {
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
func (s *workspaceState) reconcileScope(view WorkspaceView) {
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
func viewRows(view WorkspaceView, recent bool) (path func(int) string, title func(int) string, n int) {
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

// WorkspaceHandle owns one workspace-search panel state instance. The application may
// query the current intent and submit typed transitions, while the state and
// toolkit list/scroll internals remain private to this package.
type WorkspaceHandle struct{ state workspaceState }

func NewWorkspaceHandle() *WorkspaceHandle { return &WorkspaceHandle{state: newWorkspaceState()} }

func (h *WorkspaceHandle) Open() {
	if h != nil {
		h.state.show()
	}
}

func (h *WorkspaceHandle) Close() {
	if h != nil {
		h.state.close()
	}
}

func (h *WorkspaceHandle) IsOpen() bool { return h != nil && h.state.isOpen() }

// Visible reports that the surface is still on screen, which includes the
// 170 ms it spends leaving after IsOpen has gone false. The overlay pass
// keeps drawing while this is true; the logical open state stays false so
// queries, focus and modal ownership end on the dismissal, not the fade.
func (h *WorkspaceHandle) Visible() bool { return h != nil && h.state.visible }
func (h *WorkspaceHandle) Query() string {
	if h == nil {
		return ""
	}
	return h.state.queryValue()
}
func (h *WorkspaceHandle) Mode() Mode {
	if h == nil {
		return FullText
	}
	return h.state.modeValue()
}
func (h *WorkspaceHandle) Selection() int {
	if h == nil {
		return 0
	}
	return h.state.selection()
}

// Scope and Sort expose the surface's own projection state, which the
// application does not need for querying but tests and diagnostics read.
func (h *WorkspaceHandle) Scope() string {
	if h == nil {
		return ""
	}
	return h.state.scopeValue()
}

func (h *WorkspaceHandle) Sort() SortMode {
	if h == nil {
		return SortNatural
	}
	return h.state.sortValue()
}

// Apply lets the composition root request panel state transitions through the
// same typed action contract used by rendered controls.
func (h *WorkspaceHandle) Apply(action WorkspaceAction) {
	if h != nil {
		h.state.apply(action)
	}
}

// InputFocused reports whether the query field has the keyboard focus in the
// frame just committed. The pane opens with it set: the field is the dialog's
// first stop, and its caret is the first frame's sign that typing will land.
func (h *WorkspaceHandle) InputFocused() bool {
	if h == nil {
		return false
	}
	return h.state.inputFocus.Focused()
}

func (h *WorkspaceHandle) FocusInput() {
	if h != nil {
		h.state.focusInput()
	}
}

// VisibleResults returns the row range currently visible in the list. The
// toolkit's scroll state and list implementation remain private to this panel.
func (h *WorkspaceHandle) VisibleResults() (first, last int) {
	if h == nil {
		return 0, -1
	}
	return h.state.visibleResults()
}

func (h *WorkspaceHandle) Render(view WorkspaceView, dispatch func(WorkspaceAction)) {
	if h != nil {
		render(&h.state, view, dispatch)
	}
}

// InputSnapshot is the feature's complete query input. ActiveSource is only a
// transient query payload; Workflow stores ActiveRevision as its identity.
type InputSnapshot struct {
	Query          string
	Literal        bool
	ActivePath     string
	ActiveRevision string
	ActiveSource   string
}

func (s InputSnapshot) queryInput() domainsearch.QueryInput {
	return domainsearch.QueryInput{
		Text: s.Query, Literal: s.Literal, ActivePath: s.ActivePath,
		ActiveRevision: s.ActiveRevision, ActiveSource: s.ActiveSource,
	}
}

// SearchSnapshot is a detached, backend-neutral search result state supplied
// by the application port.
type SearchSnapshot struct {
	Token   uint64
	Query   string
	Literal bool
	Hits    []domainsearch.Hit
	Busy    bool
	Cost    time.Duration
}

// ResultSnapshot is the typed completion event consumed by this feature.
type ResultSnapshot struct {
	Completed bool
	Token     uint64
	Query     string
	Literal   bool
	Search    SearchSnapshot
}

type OutcomeKind uint8

const (
	OutcomeIgnored OutcomeKind = iota
	OutcomeResultsUpdated
	OutcomeNavigate
	OutcomeNoMatch
)

// Outcome is an intent for the root App/router to present or execute. The
// feature never captures App, opens a document, or changes editor focus.
type Outcome struct {
	Kind   OutcomeKind
	Search SearchSnapshot
	Hit    domainsearch.Hit
	Path   string
	Err    error
}

// WorkspaceController owns workspace-search workflow policy for one search surface.
type WorkspaceController struct {
	view     *WorkspaceHandle
	workflow *domainsearch.Workflow
}

func NewWorkspaceController(view *WorkspaceHandle) *WorkspaceController {
	if view == nil {
		view = NewWorkspaceHandle()
	}
	return &WorkspaceController{view: view, workflow: domainsearch.NewWorkflow()}
}

func (h *WorkspaceController) Open() {
	if h != nil {
		h.view.Open()
	}
}

func (h *WorkspaceController) ClosePanel() {
	if h != nil {
		h.view.Close()
	}
}

func (h *WorkspaceController) IsOpen() bool { return h != nil && h.view.IsOpen() }

// Visible includes the close's 170 ms; see Handle.Visible.
func (h *WorkspaceController) Visible() bool { return h != nil && h.view.Visible() }

func (h *WorkspaceController) Query() string {
	if h == nil {
		return ""
	}
	return h.view.Query()
}

func (h *WorkspaceController) Mode() Mode {
	if h == nil {
		return FullText
	}
	return h.view.Mode()
}

func (h *WorkspaceController) Selection() int {
	if h == nil {
		return 0
	}
	return h.view.Selection()
}

func (h *WorkspaceController) Apply(action WorkspaceAction) {
	if h != nil {
		h.view.Apply(action)
	}
}

// InputFocused reports whether the query field holds the keyboard focus; see
// Handle.InputFocused.
func (h *WorkspaceController) InputFocused() bool {
	if h == nil {
		return false
	}
	return h.view.InputFocused()
}

func (h *WorkspaceController) FocusInput() {
	if h != nil {
		h.view.FocusInput()
	}
}

func (h *WorkspaceController) VisibleResults() (int, int) {
	if h == nil {
		return 0, -1
	}
	return h.view.VisibleResults()
}

// Render delegates toolkit state and drawing to the feature-owned Handle and
// returns typed actions to the caller for application routing.
func (h *WorkspaceController) Render(view WorkspaceView, dispatch func(WorkspaceAction)) {
	if h != nil {
		h.view.Render(view, dispatch)
	}
}

func (h *WorkspaceController) ScheduleQuery(port domainsearch.Port, input InputSnapshot, now time.Time) (time.Duration, error) {
	if h == nil || h.workflow == nil {
		return 0, domainsearch.ErrWorkflowUnavailable
	}
	return h.workflow.ScheduleQuery(port, input.queryInput(), now)
}

func (h *WorkspaceController) ForceQuery(now time.Time, wait time.Duration) {
	if h != nil && h.workflow != nil {
		h.workflow.ForceQuery(now, wait)
	}
}

func (h *WorkspaceController) IndexChanged(now time.Time) {
	if h != nil && h.workflow != nil {
		h.workflow.IndexChanged(now)
	}
}

func (h *WorkspaceController) CloseSearch(port domainsearch.Port, input InputSnapshot) error {
	if h == nil || h.workflow == nil {
		return domainsearch.ErrWorkflowUnavailable
	}
	h.view.Close()
	return h.workflow.Close(port, input.queryInput())
}

func (h *WorkspaceController) Reset() {
	if h != nil && h.workflow != nil {
		h.workflow.Reset()
	}
}

func (h *WorkspaceController) PendingNavigationInput() (InputSnapshot, bool) {
	if h == nil || h.workflow == nil {
		return InputSnapshot{}, false
	}
	input, ok := h.workflow.PendingNavigationInput()
	return InputSnapshot{
		Query: input.Text, Literal: input.Literal, ActivePath: input.ActivePath,
		ActiveRevision: input.ActiveRevision,
	}, ok
}

func (h *WorkspaceController) Navigate(port domainsearch.Port, repository document.Repository, input InputSnapshot, hit domainsearch.Hit, currentPath string, currentRevision document.Revision, now time.Time) Outcome {
	if h == nil || h.workflow == nil {
		return Outcome{Err: domainsearch.ErrWorkflowUnavailable}
	}
	result := h.workflow.Navigate(port, repository, input.queryInput(), hit, currentPath, currentRevision, now)
	switch result.Kind {
	case domainsearch.NavigationAccepted:
		return Outcome{Kind: OutcomeNavigate, Hit: result.Hit, Path: result.Path}
	case domainsearch.NavigationRequery:
		return Outcome{Kind: OutcomeResultsUpdated, Path: result.Path}
	case domainsearch.NavigationNoMatch:
		return Outcome{Kind: OutcomeNoMatch, Path: result.Path}
	default:
		return Outcome{Err: result.Err, Path: result.Path}
	}
}

func (h *WorkspaceController) Complete(result ResultSnapshot) Outcome {
	if h == nil || h.workflow == nil {
		return Outcome{Kind: OutcomeIgnored}
	}
	queryResult := domainsearch.QueryResult{
		Completed: result.Completed, Token: result.Search.Token, Query: result.Search.Query, Literal: result.Search.Literal,
	}
	state := domainsearch.SearchState{
		Token: result.Search.Token, Query: result.Search.Query, Literal: result.Search.Literal,
		Hits: result.Search.Hits, Busy: result.Search.Busy, Cost: result.Search.Cost,
	}
	if !h.workflow.IsCurrentResult(queryResult, state) {
		return Outcome{Kind: OutcomeIgnored}
	}
	outcome := Outcome{Kind: OutcomeResultsUpdated, Search: result.Search}
	navigation := h.workflow.AcceptResult(queryResult, state)
	switch navigation.Kind {
	case domainsearch.NavigationAccepted:
		outcome.Kind, outcome.Hit = OutcomeNavigate, navigation.Hit
	case domainsearch.NavigationNoMatch:
		outcome.Kind, outcome.Path = OutcomeNoMatch, navigation.Path
	}
	return outcome
}

func ResultSnapshotFromVault(result applicationvault.Result) ResultSnapshot {
	state := result.Snapshot.Search
	return ResultSnapshot{
		Completed: result.Kind == applicationvault.QueryCompleted,
		Token:     state.Token, Query: state.Query, Literal: state.Literal,
		Search: SearchSnapshot{Token: state.Token, Query: state.Query, Literal: state.Literal, Hits: state.Hits, Busy: state.Busy, Cost: state.Cost},
	}
}

// surfaceMetrics is the search panel's frame, in DIP. The values are the
// AnyType reference's, measured at 2x and rounded to the even numbers this
// app's rows already use; docs/search-anytype-surface.md records each one
// beside the reference measurement.
type surfaceMetrics struct {
	paneW, paneH, paneRadius float32

	fieldH   float32
	stripH   float32
	sectionH float32
	rowH     float32
	footerH  float32

	rowInset  float32
	rowRadius float32
	rowPad    float32
	rowGap    float32

	slotSize   float32
	slotRadius float32
	glyphSize  float32

	chipH      float32
	chipRadius float32
	modeH      float32
	modeRadius float32
	vaultH     float32
	keycapH    float32
}

// SlotSize is a result row's media slot, in DIP. The host decodes a row's
// picture for this edge: the slot is the row's icon slot, not a card, so the
// thumbnail is cropped square to it rather than given a frame of its own.
const SlotSize float32 = 40

// maxScopeChips is how many folder scopes the strip shows. The reference's
// fixed seven fit; our labels are folder names, so the four with the most
// hits keep the strip inside the pane.
const maxScopeChips = 4

// surfaceRows is how many result rows the settled pane shows: its fixed
// frame holds eight 56 DIP rows.
const surfaceRows = 8

var surface = surfaceMetrics{
	paneW: 686, paneH: 640, paneRadius: 16,

	fieldH:   56,
	stripH:   44,
	sectionH: 36,
	rowH:     56,
	footerH:  40,

	rowInset:  10,
	rowRadius: 10,
	rowPad:    12,
	rowGap:    12,

	slotSize:   SlotSize,
	slotRadius: 10,
	glyphSize:  20,

	chipH:      28,
	chipRadius: 7,
	modeH:      22,
	modeRadius: 6,
	vaultH:     24,
	keycapH:    keycapui.Height,
}

const (
	// The pane arrives; it does not appear. The first frame is already a
	// visible surface, a fifth smaller than it will be, and the last frame is
	// the full pane. The close is the same route backwards, and its fade runs
	// to zero so the surface does not cut out at partial opacity. The
	// durations and easing are the shared motion tokens: Reveal opens and
	// Scroll closes.
	surfaceOpenScale     = 0.98
	surfaceOpenOpacity   = 0.72
	surfaceBackdropDark  = 0.14
	surfaceBackdropLight = 0.06
)

// surfacePose maps the pane's visibility, 0 for the near edge and 1 for its
// resting place, to the scale and opacity it is painted at. The open starts
// at a visible alpha and a 0.98 scale, never at zero: the surface is already
// there in the first frame, arriving. The close is the reverse route, but its
// opacity ends at zero so it can leave. The easing is the animated value's,
// so the mapping itself is linear in p.
func surfacePose(p float32, closing bool) (scale, opacity float32) {
	p = clamp01(p)
	scale = surfaceOpenScale + (1-surfaceOpenScale)*p
	if closing {
		return scale, p
	}
	return scale, surfaceOpenOpacity + (1-surfaceOpenOpacity)*p
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// paneFill is the surface the panel is cut from. The reference's panel reads
// as paper above the window, not as a second window, so it takes theme.Paper
// with the card's hairline and two shadows (§1 of the visual language).
func paneFill(dark bool) s.Color { return theme.Paper(dark) }

func paneBorder(dark bool) s.Color { return theme.PaperBorder(dark) }

// keycap draws one key through the shared component, so the picker family's
// small member can use the same mark without copying these numbers again.
func keycap(label string, fill, ink s.Color) {
	keycapui.Draw(label, fill, ink)
}

// footerKeys draws the app's real shortcuts, as keycaps followed by their
// label. The reference's own shortcuts (Tab/→ refine, ⇧⌥ filters, ⌘L copy
// link) are deliberately absent: this app does not have them.
func footerKeys(t *ui.Theme) {
	label := func(text string) {
		ui.Text(text).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true))
	}
	group := func(keys func(), text string) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(keys)
			label(text)
		})
	}
	group(func() {
		keycap("↑", t.Surface, t.TextMuted)
		keycap("↓", t.Surface, t.TextMuted)
	}, i18n.SearchKeyNavigate())
	group(func() {
		keycap("Ctrl N/P", t.Surface, t.TextMuted)
	}, i18n.SearchKeySelect())
	group(func() {
		keycap("↵", t.Surface, t.TextMuted)
	}, i18n.SearchKeyOpen())
	group(func() {
		keycap("Esc", t.Surface, t.TextMuted)
	}, i18n.SearchKeyClose())
}

// typeGlyph is the row's mark when no thumbnail is available: the file type
// the result actually is, as the document registry classifies it. Search only
// indexes Markdown today, so the note glyph is the common case; the image and
// file marks keep the slot honest if a wider corpus arrives.
func typeGlyph(path string) *ui.SVG {
	switch {
	case doctypes.IsImagePath(path):
		return componenticons.Image()
	case doctypes.IsMarkdownDocumentPath(path):
		return componenticons.Note()
	default:
		return componenticons.File()
	}
}

func typeCaption(path string) string {
	switch {
	case doctypes.IsImagePath(path):
		return i18n.SearchTypeImage()
	case doctypes.IsMarkdownDocumentPath(path):
		return "Markdown"
	default:
		return i18n.SearchTypeFile()
	}
}

// scopeOf is the first folder a result sits in, "" for the vault root. It is
// the only result dimension the surface owns: the engine ranks and returns
// Markdown notes, and the reference's object types are not in the hit model.
func scopeOf(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	path = strings.TrimPrefix(path, "./")
	if i := strings.IndexByte(path, '/'); i > 0 {
		return path[:i]
	}
	return ""
}

func scopeLabel(scope string) string {
	if scope == "" {
		return i18n.SearchFilterAll()
	}
	return scope
}

// VaultSearchPort adapts vault index/query capabilities to the search Host.
// It carries no application shell or presentation state.
type VaultSearchPort struct {
	Session *applicationvault.VaultSession
}

func NewVaultSearchPort(session *applicationvault.VaultSession) VaultSearchPort {
	return VaultSearchPort{Session: session}
}

func (p VaultSearchPort) SearchState() domainsearch.SearchState {
	if p.Session == nil {
		return domainsearch.SearchState{}
	}
	snapshot := p.Session.Snapshot().Search
	return domainsearch.SearchState{
		Token: snapshot.Token, Query: snapshot.Query, Literal: snapshot.Literal,
		Hits: snapshot.Hits, Busy: snapshot.Busy, Cost: snapshot.Cost,
	}
}

func (p VaultSearchPort) Query(input domainsearch.QueryInput) (uint64, error) {
	if p.Session == nil {
		return 0, applicationvault.ErrSessionClosed
	}
	return p.Session.Query(applicationvault.QueryRequest{Text: input.Text, Literal: input.Literal, ActivePath: input.ActivePath, ActiveSource: input.ActiveSource})
}

func (p VaultSearchPort) ResolveHitPath(path string) (string, error) {
	if p.Session == nil {
		return "", applicationvault.ErrSessionNotReady
	}
	return p.Session.ResolveSearchHitPath(path)
}

func (p VaultSearchPort) Refresh(path string) error {
	if p.Session == nil {
		return applicationvault.ErrSessionClosed
	}
	return p.Session.Refresh(path)
}

type Mode uint8

const (
	FullText Mode = iota
	Literal
)

type Availability uint8

const (
	Ready Availability = iota
	VaultRequired
	IndexBuilding
)

// SortMode is the order the surface shows its rows in. The engine's own
// order is relevance (or recency, for recent notes); Title is the surface's
// one alternative, and it never changes what the engine returned.
type SortMode uint8

const (
	SortNatural SortMode = iota
	SortTitle
)

type RecentItem struct {
	Path, Title, PathLabel string
	// Thumbnail is the row's picture when the host has one. A nil picture
	// draws the row's type glyph, so a loading or failed thumbnail does not
	// flicker the slot.
	Thumbnail *ui.Bitmap
}

type Result struct {
	Path, Title, PathLabel, Snippet string
	Offset                          int
	Revision                        string
	// Thumbnail is the row's picture when the host has one; nil keeps the
	// type glyph. The host fills it only for image paths and only while the
	// pane is visible.
	Thumbnail *ui.Bitmap
}

// WorkspaceView is a current, immutable snapshot supplied by the application. Results
// are already queried and ranked; this panel never scans or copies a vault.
type WorkspaceView struct {
	Availability  Availability
	Error         string
	Busy          bool
	CanChangeMode bool
	VaultName     string
	Recent        []RecentItem
	Results       []Result
	SearchIcon    *ui.SVG
	FileIcon      *ui.SVG
	IconTint      s.Color
}

type WorkspaceActionKind uint8

const (
	WorkspaceQueryChanged WorkspaceActionKind = iota + 1
	WorkspaceModeChanged
	WorkspaceMoveSelection
	WorkspaceOpenRecent
	WorkspaceOpenResult
	WorkspaceDismiss
)

type WorkspaceAction struct {
	Kind   WorkspaceActionKind
	Query  string
	Mode   Mode
	Index  int
	Recent RecentItem
	Result Result
}

func render(state *workspaceState, view WorkspaceView, dispatch func(WorkspaceAction)) {
	c := ui.Current()
	if state == nil {
		return
	}
	state.syncSignals()
	p := state.ensureMotion()
	if p == nil || !state.visible {
		return
	}
	// A pane opened before a window existed (a package test) starts its
	// entrance here, on the first build that can make animated values.
	if state.open && !state.closing && p.Target() != 1 {
		p.Set(1)
	}
	t := c.Theme()
	state.visibleSig.Set(true)

	// The dialog sets its signal false on Escape or a press outside. The
	// app's close runs then, and the layer is held back open for the exit
	// motion, which clears the signal when it lands.
	ui.Watch(state.visibleSig.Get, func(visible, was bool) {
		if visible || !was || !state.open || state.closing {
			return
		}
		state.close()
		state.visibleSig.Set(true)
		action := WorkspaceAction{Kind: WorkspaceDismiss}
		state.apply(action)
		dispatchAction(dispatch, action)
	})

	submit := func() { dispatchOpenSelection(state, view, state.items(view), dispatch) }
	ui.Shortcut(0, ui.KeyEnter, submit)
	ui.Shortcut(0, ui.KeyUp, func() {
		state.moveSelection(-1, len(state.items(view)), dispatch)
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		state.moveSelection(1, len(state.items(view)), dispatch)
	})

	var body ui.Element
	ui.DialogBase(state.visibleSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(func() s.Color {
			_, opacity := surfacePose(p.Get(), state.closing)
			return s.RGBA(0, 0, 0, backdropAlpha(t.Dark)*opacity)
		}))
		// The wheel scope below gives the backdrop layer root an OnScroll
		// handler, which makes MyGo's generic dialog outside-press test treat
		// every point on the scrim as inside the layer. Handle the scrim
		// click explicitly: a click on the scrim refuses the dismissal into
		// the exit motion above, and a blank click on the pane itself is
		// consumed by the pane so only the scrim cancels.
		backdrop.OnClick(func() { state.visibleSig.Set(false) })
		panel.OnClick(func() {})
		panel.Style(s.Width(surface.paneW), s.Height(surface.paneH),
			s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Padding(0), s.Gap(0), s.Radius(surface.paneRadius),
			s.Background(paneFill(t.Dark)), s.BorderWidth(1), s.BorderColor(paneBorder(t.Dark)),
			s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: s.RGBA(0, 0, 0, shadowClose(t.Dark))}),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: shadowSpread(t.Dark), Color: s.RGBA(0, 0, 0, shadowFar(t.Dark))}),
			s.Overflow(s.Clip),
			// The pane's pose is the one animated value: it opens on
			// Reveal and closes on Scroll, and the frame clock moves it with
			// no rebuild.
			s.Opacity(func() float32 {
				_, opacity := surfacePose(p.Get(), state.closing)
				return opacity
			}),
			s.Scale(func() float32 {
				scale, _ := surfacePose(p.Get(), state.closing)
				return scale
			}),
			s.Origin(0.5, 0.5))
		panel.Children(func() {
			renderHeader(state, view, dispatch, submit)
			// Every structural change bumps revSig: the strip, the rows
			// and the footer are made again from the new state.
			ui.Dynamic(func() {
				state.revSig.Get()
				items := state.items(view)
				state.visibleCount = len(items)
				state.selected = clampSelection(state.selectedNow(), len(items))
				if state.selSig != nil {
					state.selSig.Set(state.selected)
				}
				divider(t)
				renderFilterStrip(state, view, t)
				divider(t)
				body = renderBody(state, view, items, dispatch, t)
				divider(t)
				renderFooter(t)
			})
		})
		// The pane owns the wheel, dim included: the list scrolls, and at
		// its end the wheel stops instead of moving the page behind the
		// dialog.
		wheelscope.Claim(backdrop, body, state.scroll)
	})
}

// moveSelection moves the row selection by step, wrapping at either end,
// and reports it through the same typed action the host sees.
func (s *workspaceState) moveSelection(step, count int, dispatch func(WorkspaceAction)) {
	if s == nil || count <= 0 {
		return
	}
	next := (s.selectedNow() + step + count) % count
	action := WorkspaceAction{Kind: WorkspaceMoveSelection, Index: next}
	s.apply(action)
	dispatchAction(dispatch, action)
}

func divider(t *ui.Theme) {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.Divider(t.Dark)))
}

func backdropAlpha(dark bool) float32 {
	if dark {
		return surfaceBackdropDark
	}
	return surfaceBackdropLight
}

func shadowClose(dark bool) float32 {
	if dark {
		return 0.24
	}
	return 0.05
}

func shadowFar(dark bool) float32 {
	if dark {
		return 0.42
	}
	return 0.11
}

func shadowSpread(dark bool) float32 {
	if dark {
		return -8
	}
	return -6
}

func renderHeader(state *workspaceState, view WorkspaceView, dispatch func(WorkspaceAction), submit func()) {
	c := ui.Current()
	t := c.Theme()
	ui.Row().Style(s.Height(surface.fieldH), s.Padding(0, 24), s.Gap(12), s.Align(s.Center)).Children(func() {
		icon := view.SearchIcon
		if icon == nil {
			icon = componenticons.Search()
		}
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		if strings.TrimSpace(view.VaultName) != "" {
			renderVaultChip(state, view.VaultName, dispatch, t)
		}

		ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			input := ui.TextInputBase(state.querySig).
				Placeholder("").
				OnSubmit(submit).
				OnTextKey(func(k ui.TextKey) bool {
					count := len(state.items(view))
					if count == 0 {
						return false
					}
					// A single-line input claims the arrows for its caret, so
					// the list takes them here, before that default, and the
					// footer's ↑↓ keeps working while the field has focus.
					if k.Mods == 0 && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) {
						step := 1
						if k.Key == ui.KeyUp {
							step = -1
						}
						state.moveSelection(step, count, dispatch)
						return true
					}
					if k.Mods != ui.Ctrl || (k.Key != ui.KeyN && k.Key != ui.KeyP) {
						return false
					}
					step := 1
					if k.Key == ui.KeyP {
						step = -1
					}
					state.moveSelection(step, count, dispatch)
					return true
				}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.TextColor(s.Palette.
				Text)).Label(i18n.MenuSearchWorkspace()).AutoFocus()

			input.Ref(&state.inputFocus)
			// The field is the view's own signal: an edit reports the new
			// query once, and the state owns filtering from there.
			ui.Watch(state.querySig.Get, func(query, _ string) {
				if query == state.query {
					return
				}
				state.setQuery(query)
				dispatchAction(dispatch, WorkspaceAction{Kind: WorkspaceQueryChanged, Query: query})
			})
			ui.Show(func() bool {
				return state.querySig.Get() == "" && !state.inputFocus.Focused()
			}, func() {
				// The reference's field has two inks: the word Search and the
				// quieter "/ to filter" affordance. A text input has one
				// placeholder colour, so the hint is a paint layer, ignoring
				// the pointer, and the input stays the click target.
				//
				// It is drawn only while the field is empty and unfocused.
				// Focused() is already true in this build on the pane's
				// first frame: AutoFocus asks for the field as it is made.
				// The layer is a later sibling of the input, so it paints
				// over it: while the field has focus, its caret and an input
				// method's composition would be hidden beneath the hint and
				// the field would read as unfocused. A focused empty field
				// shows its caret alone, as one being typed into.
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Gap(0)).IgnoreInput(true).Children(func() {
					ui.Text(i18n.SearchFieldPlaceholder()).Style(s.FontSize(15), s.TextColor(s.Palette.Text), s.SingleLine(true))
					ui.Text(" · "+i18n.SearchFieldHint()).Style(s.FontSize(15), s.TextColor(theme.SectionLabel(t.Dark)), s.SingleLine(true))
				})
			})
		})
		ui.Show(func() bool { return state.querySig.Get() != "" }, func() {
			renderClear(state, dispatch, t)
		})
		if view.CanChangeMode {
			ui.Dynamic(func() {
				state.modeSig.Get()
				renderModeChips(state, dispatch, t)
			})
		}
	})
}

func renderVaultChip(state *workspaceState, name string, dispatch func(WorkspaceAction), t *ui.Theme) {
	chip := ui.Row().Style(s.Height(surface.vaultH), s.Radius(surface.vaultH/2), s.Background(t.Surface), s.Padding(0, 3), s.Gap(6), s.Align(s.Center), s.NoShrink(true))
	chip.Children(func() {
		ui.Box().Style(s.Width(18), s.Height(18), s.Radius(5), s.Background(theme.Slot(t.Dark)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(componenticons.Library()).Style(s.Width(11), s.Height(11), s.TextColor(t.TextMuted))
		})
		ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(t.Text), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(150))
		closeButton := ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Radius(9), s.Background(t.SurfacePressed), s.Hover(s.Background(t.SurfaceHover)), s.Justify(s.Center), s.Align(s.Center)).Label(i18n.SearchClose()).Tooltip(i18n.SearchClose())
		closeButton.OnClick(func() {
			state.close()
			action := WorkspaceAction{Kind: WorkspaceDismiss}
			state.apply(action)
			dispatchAction(dispatch, action)
		})
		closeButton.Children(func() {
			ui.Icon(componenticons.Close()).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
		})
	})
}

func renderClear(state *workspaceState, dispatch func(WorkspaceAction), t *ui.Theme) {
	clear := ui.ButtonBase().Style(s.Width(20), s.Height(20), s.Radius(10), s.Hover(s.Background(t.SurfaceHover)), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Label(i18n.SearchClear()).
		Tooltip(i18n.SearchClear())
	clear.OnClick(func() {
		state.setQuery("")
		dispatchAction(dispatch, WorkspaceAction{Kind: WorkspaceQueryChanged, Query: ""})
		state.focusInput()
	})
	clear.Children(func() {
		ui.Icon(componenticons.Close()).Style(s.Width(11), s.Height(11), s.TextColor(t.TextMuted))
	})
}

func renderModeChips(state *workspaceState, dispatch func(WorkspaceAction), t *ui.Theme) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		modeChip(state, dispatch, t, FullText, i18n.WorkspaceSearchFullText())
		modeChip(state, dispatch, t, Literal, i18n.WorkspaceSearchLiteral())
	})
}

func modeChip(state *workspaceState, dispatch func(WorkspaceAction), t *ui.Theme, mode Mode, label string) {
	active := state.mode == mode
	style := []s.Attr{s.Height(surface.modeH), s.Radius(surface.modeRadius), s.Padding(0, 7)}
	if active {
		style = append(style, s.Background(theme.RowSelected(t.Dark)))
	} else {
		style = append(style, s.Hover(s.Background(theme.RowHover(t.SurfaceHover))))
	}
	chip := ui.ButtonBase().Style(style...).Label(label)
	chip.OnClick(func() {
		if active {
			return
		}
		action := WorkspaceAction{Kind: WorkspaceModeChanged, Mode: mode}
		state.apply(action)
		dispatchAction(dispatch, action)
	})
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Weight(weight)), s.TextColor(ink), s.SingleLine(true))
	})
}

func renderFilterStrip(state *workspaceState, view WorkspaceView, t *ui.Theme) {
	ui.Row().Style(s.Height(surface.stripH), s.Padding(0, 24), s.Align(s.Center), s.Gap(18)).Children(func() {
		filterChip(state, t, "", i18n.SearchFilterAll())
		for _, scope := range state.scopes(view) {
			filterChip(state, t, scope, scopeLabel(scope))
		}
	})
}

func filterChip(state *workspaceState, t *ui.Theme, scope, label string) {
	active := state.scope == scope
	style := []s.Attr{s.Height(surface.chipH), s.Radius(surface.chipRadius), s.Padding(0, 8)}
	if !active {
		style = append(style, s.Hover(s.Background(theme.RowHover(t.SurfaceHover))))
	}
	chip := ui.ButtonBase().Style(style...).
		Label(i18n.SearchFilterScopeLabel() + ": " + label)
	chip.OnClick(func() { state.setScope(scope) })
	ink, weight := t.TextMuted, 500
	if active {
		ink, weight = t.Text, 600
	}
	chip.Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Weight(weight)), s.TextColor(ink), s.SingleLine(true))
	})
}

func renderBody(state *workspaceState, view WorkspaceView, items []int, dispatch func(WorkspaceAction), t *ui.Theme) ui.Element {
	body := ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0))
	var list ui.Element
	body.Children(func() {
		querying := strings.TrimSpace(state.query) != ""
		if !querying {
			renderSectionHeader(state, view, len(items), true, t)
			if len(view.Recent) == 0 {
				renderNotice(t, i18n.WorkspaceRecentEmpty(), i18n.SearchRecentEmptyHint())
				return
			}
			list = renderList(state, view, items, dispatch, t, true)
			return
		}
		switch view.Availability {
		case VaultRequired:
			renderNotice(t, "", i18n.WorkspaceSearchHint())
			return
		case IndexBuilding:
			title := i18n.VaultIndexBuilding()
			hint := ""
			if view.Error != "" {
				hint = i18n.WorkspaceSearchIndexUnavailable(view.Error)
			}
			renderNotice(t, title, hint)
			return
		}
		renderSectionHeader(state, view, len(items), false, t)
		if view.Error != "" {
			ui.Text(i18n.WorkspaceSearchFailed(view.Error)).Style(s.FontSize(11), s.TextColor(t.Danger), s.Padding(4, 24))
		}
		switch {
		case view.Busy && len(items) == 0:
			// The section header already says the search is running; a second
			// copy in the middle of the sheet would read as two states.
			return
		case len(items) == 0:
			renderNotice(t, i18n.SearchEmptyTitle(), i18n.SearchEmptyHint())
		default:
			list = renderList(state, view, items, dispatch, t, false)
		}
	})
	return list
}

func renderSectionHeader(state *workspaceState, view WorkspaceView, count int, recent bool, t *ui.Theme) {
	ui.Row().Style(s.Height(surface.sectionH), s.Padding(0, surface.rowInset+surface.rowPad), s.Align(s.Center)).Children(func() {
		left := i18n.SearchSectionResults(count)
		switch {
		case recent:
			left = i18n.SearchSectionRecent()
		case view.Busy:
			left = i18n.VaultSearching()
		}
		ui.Text(left).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(theme.SectionLabel(t.Dark)), s.SingleLine(true), s.Ellipsis("…"))
		ui.Spacer()
		renderSort(state, recent, t)
	})
}

func renderSort(state *workspaceState, recent bool, t *ui.Theme) {
	label := i18n.SearchSortRelevance()
	if recent {
		label = i18n.SearchSortNatural()
	}
	if state.sort == SortTitle {
		label = i18n.SearchSortTitle()
	}
	sort := ui.ButtonBase().Style(s.Height(24), s.Radius(6), s.Padding(0, 8), s.Hover(s.Background(theme.RowHover(t.SurfaceHover)))).
		Label(i18n.SearchSortTooltip()).Tooltip(i18n.SearchSortTooltip())
	sort.OnClick(func() { state.toggleSort() })
	sort.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text("→").Style(s.FontSize(12), s.TextColor(t.Text), s.SingleLine(true))
			ui.Text(label).Style(s.FontSize(11.5), s.TextColor(t.Text), s.SingleLine(true))
		})
	})
}

func renderList(state *workspaceState, view WorkspaceView, items []int, dispatch func(WorkspaceAction), t *ui.Theme, recent bool) ui.Element {
	type listRow struct {
		index int
		key   string
	}
	rows := make([]listRow, 0, len(items))
	for i := range items {
		original := items[i]
		key := fmt.Sprintf("stale-%d", i)
		if recent {
			if original >= 0 && original < len(view.Recent) {
				key = view.Recent[original].Path
			}
		} else if original >= 0 && original < len(view.Results) {
			key = view.Results[original].Path
		}
		rows = append(rows, listRow{index: i, key: key})
	}
	showScrollbar := scrollVisible(state)
	list := ui.List(rows, func(row listRow) string { return row.key }, func(row listRow, _ ui.ListRow) {
		i := row.index
		if i < 0 || i >= len(items) {
			return
		}
		original := items[i]
		var result Result
		if recent {
			if original < 0 || original >= len(view.Recent) {
				return
			}
			item := view.Recent[original]
			// The row draws the item's picture when the host supplied one;
			// dropping it here made a recent image ask for a thumbnail and
			// then show only its type glyph.
			result = Result{Path: item.Path, Title: item.Title, PathLabel: item.PathLabel, Thumbnail: item.Thumbnail}
		} else {
			if original < 0 || original >= len(view.Results) {
				return
			}
			result = view.Results[original]
		}
		renderResultRow(result, i, state.selSig, func() {
			state.selectResult(i, false)
			if recent {
				item := view.Recent[original]
				dispatchAction(dispatch, WorkspaceAction{Kind: WorkspaceOpenRecent, Index: original, Recent: item})
			} else {
				dispatchAction(dispatch, WorkspaceAction{Kind: WorkspaceOpenResult, Index: original, Result: result})
			}
		})
	}).RowHeight(surface.rowH)
	list.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(0, surface.rowInset))
	list.TrackScroll(state.scroll)
	list.Scrollbars(showScrollbar).KeepScrollbars(showScrollbar)
	if state.revealSelection && state.selected >= 0 && state.selected < len(items) {
		list.ScrollTo(state.selected, 0)
		state.revealSelection = false
	}
	return edgefade.Attach(list.Element, state.scroll, paneFill(t.Dark), edgefade.SmallReach)
}

func renderResultRow(result Result, index int, selected *ui.Signal[int], open func()) {
	c := ui.Current()
	t := c.Theme()
	pathLabel := result.PathLabel
	if pathLabel == "" {
		pathLabel = result.Path
	}
	// Selection and hover are two paints: the selected row takes the row token
	// and never the hover wash, so a reader can tell where the next Enter goes.
	// A hover is a state of the row element, and a style state's attributes
	// are constants: the row keeps the hover in its own signal instead.
	hovered := ui.NewSignal(false)
	row := ui.ButtonBase().Label(i18n.WorkspaceSearchResultLabel(pathLabel)).
		Style(s.Width(s.Fill), s.Height(surface.rowH), s.NoShrink(true), s.Radius(surface.rowRadius), s.Padding(0, surface.rowPad), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				switch {
				case selected.Get() == index:
					return theme.RowSelected(t.Dark)
				case hovered.Get():
					return theme.RowHover(s.Palette.SurfaceHover)
				}
				return s.Color{}
			}))
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.OnClick(open).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(surface.rowGap)).Children(func() {
			slot := ui.Box().Style(s.Width(surface.slotSize), s.Height(surface.slotSize), s.Radius(surface.slotRadius), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(func() s.Color {
					// The reference's tile is #222 on #171717, the same value
					// as its selected-row wash. On the selected row it is the
					// row itself and disappears, so only an unselected row
					// paints it.
					if selected.Get() == index {
						return s.Color{}
					}
					return theme.RowSelected(t.Dark)
				}))
			slot.Children(func() {
				// An image row shows its own picture in the slot once the
				// shared store has it. The picture covers the same 40 DIP
				// rounded square as the glyph's tile, cropped square by the
				// store, and takes the sidebar's half-pixel edge so a dark
				// photograph still has a boundary against the pane. Until it
				// is ready, the type glyph is exactly what the row drew
				// before; a Markdown or other file row never has a bitmap.
				if result.Thumbnail != nil {
					thumbnail.Draw(thumbnail.Request{
						Bitmap: result.Thumbnail, Size: surface.slotSize,
						Radius: surface.slotRadius, Edge: theme.PaperBorder(t.Dark),
					})
					return
				}
				ui.Icon(typeGlyph(result.Path)).Style(s.Width(surface.glyphSize), s.Height(surface.glyphSize), s.TextColor(theme.SidebarIconQuiet(t.Dark)))
			})
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Start), s.Gap(2)).Children(func() {
				ui.Text(result.Title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(typeCaption(result.Path)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			})
		})
	})
}

func renderNotice(t *ui.Theme, title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(0, 24)).Children(func() {
		ui.Icon(componenticons.Search()).Style(s.Width(22), s.Height(22), s.TextColor(theme.SectionLabel(t.Dark)))
		if title != "" {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(t.TextMuted), s.TextAlign(s.Center), s.SingleLine(true), s.Ellipsis("…"))
		}
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(11), s.TextColor(theme.SectionLabel(t.Dark)), s.TextAlign(s.Center), s.MaxWidth(380))
		}
	})
}

func renderFooter(t *ui.Theme) {
	ui.Row().Style(s.Height(surface.footerH), s.Padding(0, 24), s.Align(s.Center), s.Gap(18)).Children(func() {
		footerKeys(t)
	})
}

func scrollVisible(state *workspaceState) bool {
	c := ui.Current()
	return state.indicator.Visible(c.Now(), state.scroll.X(), state.scroll.Y())
}

func clampSelection(selected, count int) int {
	if count == 0 {
		return 0
	}
	return max(0, min(selected, count-1))
}

func dispatchOpenSelection(state *workspaceState, view WorkspaceView, items []int, dispatch func(WorkspaceAction)) {
	if len(items) == 0 || state.selected < 0 || state.selected >= len(items) {
		return
	}
	original := items[state.selected]
	if strings.TrimSpace(state.query) == "" {
		if original < 0 || original >= len(view.Recent) {
			return
		}
		dispatchAction(dispatch, WorkspaceAction{Kind: WorkspaceOpenRecent, Index: original, Recent: view.Recent[original]})
		return
	}
	if view.Availability == Ready && original >= 0 && original < len(view.Results) {
		dispatchAction(dispatch, WorkspaceAction{Kind: WorkspaceOpenResult, Index: original, Result: view.Results[original]})
	}
}

func dispatchAction(dispatch func(WorkspaceAction), action WorkspaceAction) {
	if dispatch != nil {
		dispatch(action)
	}
}
