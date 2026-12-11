package workspace

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	domainsearch "github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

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

// Controller owns workspace-search workflow policy for one search surface.
type Controller struct {
	view     *Handle
	workflow *domainsearch.Workflow
}

func NewController(view *Handle) *Controller {
	if view == nil {
		view = NewHandle()
	}
	return &Controller{view: view, workflow: domainsearch.NewWorkflow()}
}

func (h *Controller) Open() {
	if h != nil {
		h.view.Open()
	}
}

func (h *Controller) ClosePanel() {
	if h != nil {
		h.view.Close()
	}
}

func (h *Controller) IsOpen() bool { return h != nil && h.view.IsOpen() }

// Visible includes the close's 170 ms; see Handle.Visible.
func (h *Controller) Visible() bool { return h != nil && h.view.Visible() }

func (h *Controller) Query() string {
	if h == nil {
		return ""
	}
	return h.view.Query()
}

func (h *Controller) Mode() Mode {
	if h == nil {
		return FullText
	}
	return h.view.Mode()
}

func (h *Controller) Selection() int {
	if h == nil {
		return 0
	}
	return h.view.Selection()
}

func (h *Controller) Apply(action Action) {
	if h != nil {
		h.view.Apply(action)
	}
}

// InputFocused reports whether the query field holds the keyboard focus; see
// Handle.InputFocused.
func (h *Controller) InputFocused(c *ui.Context) bool {
	if h == nil {
		return false
	}
	return h.view.InputFocused(c)
}

func (h *Controller) FocusInput(c *ui.Context) {
	if h != nil {
		h.view.FocusInput(c)
	}
}

func (h *Controller) VisibleResults() (int, int) {
	if h == nil {
		return 0, -1
	}
	return h.view.VisibleResults()
}

// Render delegates toolkit state and drawing to the feature-owned Handle and
// returns typed actions to the caller for application routing.
func (h *Controller) Render(c *ui.Context, view View, dispatch func(Action)) {
	if h != nil {
		h.view.Render(c, view, dispatch)
	}
}

func (h *Controller) ScheduleQuery(port domainsearch.Port, input InputSnapshot, now time.Time) (time.Duration, error) {
	if h == nil || h.workflow == nil {
		return 0, domainsearch.ErrWorkflowUnavailable
	}
	return h.workflow.ScheduleQuery(port, input.queryInput(), now)
}

func (h *Controller) ForceQuery(now time.Time, wait time.Duration) {
	if h != nil && h.workflow != nil {
		h.workflow.ForceQuery(now, wait)
	}
}

func (h *Controller) IndexChanged(now time.Time) {
	if h != nil && h.workflow != nil {
		h.workflow.IndexChanged(now)
	}
}

func (h *Controller) CloseSearch(port domainsearch.Port, input InputSnapshot) error {
	if h == nil || h.workflow == nil {
		return domainsearch.ErrWorkflowUnavailable
	}
	h.view.Close()
	return h.workflow.Close(port, input.queryInput())
}

func (h *Controller) Reset() {
	if h != nil && h.workflow != nil {
		h.workflow.Reset()
	}
}

func (h *Controller) PendingNavigationInput() (InputSnapshot, bool) {
	if h == nil || h.workflow == nil {
		return InputSnapshot{}, false
	}
	input, ok := h.workflow.PendingNavigationInput()
	return InputSnapshot{
		Query: input.Text, Literal: input.Literal, ActivePath: input.ActivePath,
		ActiveRevision: input.ActiveRevision,
	}, ok
}

func (h *Controller) Navigate(port domainsearch.Port, repository document.Repository, input InputSnapshot, hit domainsearch.Hit, currentPath string, currentRevision document.Revision, now time.Time) Outcome {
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

func (h *Controller) Complete(result ResultSnapshot) Outcome {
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
