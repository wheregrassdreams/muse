// Package findreplace owns the current-document find/replace panel state and
// presentation. Matching and source range planning live in editor/findreplace.
package findreplace

import (
	"github.com/egoist/mygo/ui"
	editfind "github.com/wheregrassdreams/muse-editor/text/findreplace"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

type ActionKind uint8

const (
	QueryChanged ActionKind = iota + 1
	ReplacementChanged
	OpenMatch
	ReplaceOne
	ReplaceAll
)

type Action struct {
	Kind  ActionKind
	Query string
	Text  string
	Index int
}

// matchRow is one row of the match list. It carries the query it was found
// with so that a new query remakes the row and the snippet it highlights.
type matchRow struct {
	match editfind.Match
	query string
}

// matchKey keeps a row across syncs while it is the same occurrence of the
// same query; a new query gives the row a new key, and so a new highlight.
type matchKey struct {
	start int
	query string
}

// state belongs to the panel and is scoped to the active document view.
type state struct {
	query          string
	replacement    string
	matches        []editfind.Match
	matchSource    string
	matchQuery     string
	matchBodyStart int
	valid          bool
	selected       int
	// The signals the retained view follows. The fields above stay the one
	// source the host reads through Snapshot; these mirror them for the
	// elements, as the view is made once.
	querySig       *ui.Signal[string]
	replacementSig *ui.Signal[string]
	matchesSig     *ui.Signal[[]matchRow]
	selectedSig    *ui.Signal[int]
	scroll         *ui.ScrollState
	indicator      scrollbar.Indicator
}

// QuerySnapshot is a detached read-only view of the current match projection.
// Matches is copied so callers cannot mutate panel-owned cached ranges.
type QuerySnapshot struct {
	Query       string
	Replacement string
	Matches     []editfind.Match
	Selected    int
}

// Handle is the only stateful capability exposed to the composition root.
// The panel's concrete state, its signals and its scroll state stay private.
type Handle struct{ state *state }

func NewHandle() *Handle { return &Handle{state: newState()} }

func newState() *state {
	return &state{
		selected:       -1,
		querySig:       ui.NewSignal(""),
		replacementSig: ui.NewSignal(""),
		matchesSig:     ui.NewSignalFunc[[]matchRow](nil, nil),
		selectedSig:    ui.NewSignal(-1),
		scroll:         ui.NewScrollState(),
	}
}

func (h *Handle) ensureState() *state {
	if h == nil {
		return nil
	}
	if h.state == nil {
		h.state = newState()
	}
	h.state.ensure()
	return h.state
}

// ensure makes a zero state usable, as newState makes one. A Handle always
// goes through newState; this covers a state built as a literal.
func (s *state) ensure() {
	if s == nil {
		return
	}
	if s.querySig == nil {
		s.querySig = ui.NewSignal("")
	}
	if s.replacementSig == nil {
		s.replacementSig = ui.NewSignal("")
	}
	if s.matchesSig == nil {
		s.matchesSig = ui.NewSignalFunc[[]matchRow](nil, nil)
	}
	if s.selectedSig == nil {
		s.selectedSig = ui.NewSignal(s.selected)
	}
	if s.scroll == nil {
		s.scroll = ui.NewScrollState()
	}
}

func (h *Handle) Snapshot() QuerySnapshot {
	s := h.ensureState()
	if s == nil {
		return QuerySnapshot{Selected: -1}
	}
	return QuerySnapshot{
		Query: s.query, Replacement: s.replacement,
		Matches: append([]editfind.Match(nil), s.matches...), Selected: s.selected,
	}
}

func (h *Handle) Sync(source string, bodyStart int) bool {
	s := h.ensureState()
	return s != nil && s.sync(source, bodyStart)
}

func (h *Handle) Apply(action Action) {
	if s := h.ensureState(); s != nil {
		s.apply(action)
	}
}

func (h *Handle) Invalidate() {
	if s := h.ensureState(); s != nil {
		s.invalidate()
	}
}

// Sync refreshes the cached match projection when the query or document
// source changes. The caller should synchronize editor highlights when true.
func (s *state) sync(source string, bodyStart int) bool {
	if s == nil || (s.valid && s.matchQuery == s.query && s.matchSource == source && s.matchBodyStart == bodyStart) {
		return false
	}
	s.matchQuery, s.matchSource, s.matchBodyStart = s.query, source, bodyStart
	s.matches = editfind.Find(source, s.query)
	// A match inside the hidden frontmatter cannot be shown, opened or
	// replaced: drop it here, where every consumer of the list reads it.
	if bodyStart > 0 {
		visible := s.matches[:0]
		for _, match := range s.matches {
			if match.Start >= bodyStart {
				visible = append(visible, match)
			}
		}
		s.matches = visible
	}
	s.valid = true
	if s.selected >= len(s.matches) {
		s.selected = -1
	}
	s.publishMatches()
	s.publishSelection()
	// A rebuilt projection is a new list: it starts at its first match, as
	// the toolkit's list and scroll state did before 1.0.
	s.resetScroll()
	return true
}

func (s *state) setQuery(query string) {
	if s == nil || s.query == query {
		return
	}
	s.query = query
	if s.querySig != nil {
		s.querySig.Set(query)
	}
	s.selected = -1
	s.publishSelection()
	s.valid = false
	s.resetScroll()
}

// Invalidate forces the next Sync to refresh match ranges and editor
// highlights, such as after switching to another document with identical text.
func (s *state) invalidate() {
	if s == nil {
		return
	}
	s.valid = false
	s.matchSource = ""
	s.matchBodyStart = -1
}

func (s *state) setReplacement(text string) {
	if s == nil {
		return
	}
	s.replacement = text
	if s.replacementSig != nil {
		s.replacementSig.Set(text)
	}
}

func (s *state) selectMatch(index int) {
	if s == nil || index < 0 || index >= len(s.matches) {
		return
	}
	s.selected = index
	s.publishSelection()
}

// publishMatches mirrors the cached projection into the signal the list
// follows. Rows carry the query, so a new query remakes their snippets.
func (s *state) publishMatches() {
	if s == nil || s.matchesSig == nil {
		return
	}
	rows := make([]matchRow, len(s.matches))
	for i, match := range s.matches {
		rows[i] = matchRow{match: match, query: s.query}
	}
	s.matchesSig.Set(rows)
}

func (s *state) publishSelection() {
	if s == nil || s.selectedSig == nil {
		return
	}
	s.selectedSig.Set(s.selected)
}

// resetScroll puts the match list back at its top and forgets the bar's
// decay window, as a freshly made list and scroll state did before 1.0.
func (s *state) resetScroll() {
	if s == nil {
		return
	}
	s.indicator = scrollbar.Indicator{}
	if s.scroll != nil {
		s.scroll.ScrollTo(0, 0)
	}
}

func (s *state) apply(action Action) {
	if s == nil {
		return
	}
	switch action.Kind {
	case QueryChanged:
		s.setQuery(action.Query)
	case ReplacementChanged:
		s.setReplacement(action.Text)
	case OpenMatch:
		s.selectMatch(action.Index)
	}
}
