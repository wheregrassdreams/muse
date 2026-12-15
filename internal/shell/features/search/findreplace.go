package search

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	editfind "github.com/wheregrassdreams/tarn/editor/core/text/findreplace"
	"github.com/wheregrassdreams/tarn/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/noteeditor"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

// Find/replace owns the current-document find/replace panel state and
// presentation. Matching and source range planning live in editor/findreplace.

type FindReplaceActionKind uint8

const (
	FindReplaceQueryChanged FindReplaceActionKind = iota + 1
	FindReplaceReplacementChanged
	FindReplaceOpenMatch
	FindReplaceReplaceOne
	FindReplaceReplaceAll
)

type FindReplaceAction struct {
	Kind  FindReplaceActionKind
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

// findReplaceState belongs to the panel and is scoped to the active document view.
type findReplaceState struct {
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

// FindReplaceHandle is the only stateful capability exposed to the composition root.
// The panel's concrete state, its signals and its scroll state stay private.
type FindReplaceHandle struct{ state *findReplaceState }

func NewFindReplaceHandle() *FindReplaceHandle {
	return &FindReplaceHandle{state: newFindReplaceState()}
}

func newFindReplaceState() *findReplaceState {
	return &findReplaceState{
		selected:       -1,
		querySig:       ui.NewSignal(""),
		replacementSig: ui.NewSignal(""),
		matchesSig:     ui.NewSignalFunc[[]matchRow](nil, nil),
		selectedSig:    ui.NewSignal(-1),
		scroll:         ui.NewScrollState(),
	}
}

func (h *FindReplaceHandle) ensureState() *findReplaceState {
	if h == nil {
		return nil
	}
	if h.state == nil {
		h.state = newFindReplaceState()
	}
	h.state.ensure()
	return h.state
}

// ensure makes a zero state usable, as newState makes one. A Handle always
// goes through newState; this covers a state built as a literal.
func (s *findReplaceState) ensure() {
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

func (h *FindReplaceHandle) Snapshot() QuerySnapshot {
	s := h.ensureState()
	if s == nil {
		return QuerySnapshot{Selected: -1}
	}
	return QuerySnapshot{
		Query: s.query, Replacement: s.replacement,
		Matches: append([]editfind.Match(nil), s.matches...), Selected: s.selected,
	}
}

func (h *FindReplaceHandle) Sync(source string, bodyStart int) bool {
	s := h.ensureState()
	return s != nil && s.sync(source, bodyStart)
}

func (h *FindReplaceHandle) Apply(action FindReplaceAction) {
	if s := h.ensureState(); s != nil {
		s.apply(action)
	}
}

func (h *FindReplaceHandle) Invalidate() {
	if s := h.ensureState(); s != nil {
		s.invalidate()
	}
}

// Sync refreshes the cached match projection when the query or document
// source changes. The caller should synchronize editor highlights when true.
func (s *findReplaceState) sync(source string, bodyStart int) bool {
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

func (s *findReplaceState) setQuery(query string) {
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
func (s *findReplaceState) invalidate() {
	if s == nil {
		return
	}
	s.valid = false
	s.matchSource = ""
	s.matchBodyStart = -1
}

func (s *findReplaceState) setReplacement(text string) {
	if s == nil {
		return
	}
	s.replacement = text
	if s.replacementSig != nil {
		s.replacementSig.Set(text)
	}
}

func (s *findReplaceState) selectMatch(index int) {
	if s == nil || index < 0 || index >= len(s.matches) {
		return
	}
	s.selected = index
	s.publishSelection()
}

// publishMatches mirrors the cached projection into the signal the list
// follows. Rows carry the query, so a new query remakes their snippets.
func (s *findReplaceState) publishMatches() {
	if s == nil || s.matchesSig == nil {
		return
	}
	rows := make([]matchRow, len(s.matches))
	for i, match := range s.matches {
		rows[i] = matchRow{match: match, query: s.query}
	}
	s.matchesSig.Set(rows)
}

func (s *findReplaceState) publishSelection() {
	if s == nil || s.selectedSig == nil {
		return
	}
	s.selectedSig.Set(s.selected)
}

// resetScroll puts the match list back at its top and forgets the bar's
// decay window, as a freshly made list and scroll state did before 1.0.
func (s *findReplaceState) resetScroll() {
	if s == nil {
		return
	}
	s.indicator = scrollbar.Indicator{}
	if s.scroll != nil {
		s.scroll.ScrollTo(0, 0)
	}
}

func (s *findReplaceState) apply(action FindReplaceAction) {
	if s == nil {
		return
	}
	switch action.Kind {
	case FindReplaceQueryChanged:
		s.setQuery(action.Query)
	case FindReplaceReplacementChanged:
		s.setReplacement(action.Text)
	case FindReplaceOpenMatch:
		s.selectMatch(action.Index)
	}
}

// EditorPort is the narrow current-document capability required by
// find/replace. Matching and replacement range planning stay in
// editor/findreplace; the adapter supplies source and applies the resulting
// edits through the active editor session.
type EditorPort interface {
	Source() string
	// BodyStart is where the visible body begins when the frontmatter is
	// hidden (0 when it is not); matching and replacing stay at or after it.
	BodyStart() int
	SetHighlights(matches []editfind.Match, selected int)
	NavigateToRange(start, end int)
	Focus()
	Replace(start, end int, value string) error
	ReplaceAll(source string)
}

type Ports struct {
	Editor     EditorPort
	Invalidate func()
	Replaced   func(count int)
}

// FindReplaceController coordinates the find/replace panel with the current editor. It owns
// only feature state and action flow; document matching and edit ranges are
// supplied by editor/findreplace, and mutations go through EditorPort.
type FindReplaceController struct {
	handle *FindReplaceHandle
	ports  Ports
}

func NewFindReplaceController(options Options) *FindReplaceController {
	handle := options.Handle
	if handle == nil {
		handle = NewFindReplaceHandle()
	}
	return &FindReplaceController{handle: handle, ports: options.Ports}
}

type Options struct {
	Handle *FindReplaceHandle
	Ports  Ports
}

func (h *FindReplaceController) Snapshot() QuerySnapshot {
	if h == nil {
		return QuerySnapshot{Selected: -1}
	}
	return h.handle.Snapshot()
}

func (h *FindReplaceController) Apply(action FindReplaceAction) {
	if h == nil {
		return
	}
	h.handle.Apply(action)
	h.dispatch(action)
}

func (h *FindReplaceController) Invalidate() {
	if h != nil {
		h.handle.Invalidate()
	}
}

// Sync refreshes matches from the active editor source and projects current
// match highlights. The host calls it when the document changes, or after an
// invalidating edit; unchanged inputs do no search work. It writes the view's
// signals, so it runs from a handler, not from the view's body.
func (h *FindReplaceController) Sync() {
	if h == nil || h.ports.Editor == nil {
		return
	}
	if !h.handle.Sync(h.ports.Editor.Source(), h.ports.Editor.BodyStart()) {
		return
	}
	h.syncHighlights()
	h.invalidate()
}

// Render builds the panel's retained view. The view runs once: the host
// refreshes it through Sync when the document changes, and the panel's own
// controls dispatch through the typed action contract, which syncs in turn.
func (h *FindReplaceController) Render() {
	if h == nil {
		return
	}
	RenderFindReplace(h.handle, h.dispatch)
}

func (h *FindReplaceController) dispatch(action FindReplaceAction) {
	if h == nil {
		return
	}
	switch action.Kind {
	case FindReplaceQueryChanged:
		h.Sync()
		h.invalidate()
	case FindReplaceReplacementChanged:
		// Replacement text is feature state; edits occur only on replace actions.
	case FindReplaceOpenMatch:
		h.openMatch(action.Index)
	case FindReplaceReplaceOne:
		h.replaceOne()
	case FindReplaceReplaceAll:
		h.replaceAll()
	}
}

func (h *FindReplaceController) openMatch(index int) {
	if h.ports.Editor == nil {
		return
	}
	snapshot := h.handle.Snapshot()
	if index < 0 || index >= len(snapshot.Matches) {
		return
	}
	h.handle.Apply(FindReplaceAction{Kind: FindReplaceOpenMatch, Index: index})
	h.syncHighlights()
	match := snapshot.Matches[index]
	h.ports.Editor.NavigateToRange(match.Start, match.End)
	h.ports.Editor.Focus()
	h.invalidate()
}

func (h *FindReplaceController) replaceOne() {
	if h.ports.Editor == nil {
		return
	}
	snapshot := h.handle.Snapshot()
	index := max(snapshot.Selected, 0)
	if index >= len(snapshot.Matches) {
		return
	}
	match := snapshot.Matches[index]
	_ = h.ports.Editor.Replace(match.Start, match.End, snapshot.Replacement)
	h.Sync()
	if remaining := len(h.handle.Snapshot().Matches); remaining > 0 {
		h.openMatch(min(index, remaining-1))
	}
}

func (h *FindReplaceController) replaceAll() {
	if h.ports.Editor == nil {
		return
	}
	snapshot := h.handle.Snapshot()
	if len(snapshot.Matches) == 0 {
		return
	}
	source := h.ports.Editor.Source()
	replaced, count := editfind.ReplaceAll(source, snapshot.Matches, snapshot.Replacement)
	if count == 0 {
		return
	}
	h.ports.Editor.ReplaceAll(replaced)
	h.Sync()
	if h.ports.Replaced != nil {
		h.ports.Replaced(count)
	}
	h.invalidate()
}

func (h *FindReplaceController) syncHighlights() {
	if h == nil || h.ports.Editor == nil {
		return
	}
	snapshot := h.handle.Snapshot()
	h.ports.Editor.SetHighlights(snapshot.Matches, snapshot.Selected)
}

func (h *FindReplaceController) invalidate() {
	if h != nil && h.ports.Invalidate != nil {
		h.ports.Invalidate()
	}
}

// NewEditorAdapter binds find/replace to whichever editor is active when an
// action runs. The feature stays independent of the root App and editor view.
func NewEditorAdapter(resolve func() noteeditor.Commands, onError func(error)) EditorPort {
	return editorAdapter{resolve: resolve, onError: onError}
}

type editorAdapter struct {
	resolve func() noteeditor.Commands
	onError func(error)
}

func (a editorAdapter) commands() noteeditor.Commands {
	if a.resolve == nil {
		return nil
	}
	return a.resolve()
}

func (a editorAdapter) Source() string {
	if commands := a.commands(); commands != nil {
		return commands.Source()
	}
	return ""
}

func (a editorAdapter) BodyStart() int {
	if commands := a.commands(); commands != nil && commands.NavigationCommands() != nil {
		return commands.NavigationCommands().BodyStart()
	}
	return 0
}

func (a editorAdapter) SetHighlights(matches []editfind.Match, selected int) {
	commands := a.commands()
	if commands == nil || commands.SearchCommands() == nil {
		return
	}
	ranges := make([]noteeditor.TextRange, len(matches))
	for i, match := range matches {
		ranges[i] = noteeditor.TextRange{Start: match.Start, End: match.End}
	}
	commands.SearchCommands().SetHighlights(ranges, selected)
}

func (a editorAdapter) NavigateToRange(start, end int) {
	if commands := a.commands(); commands != nil && commands.NavigationCommands() != nil {
		commands.NavigationCommands().NavigateToRange(start, end)
	}
}

func (a editorAdapter) Focus() {
	if commands := a.commands(); commands != nil && commands.FocusCommands() != nil {
		commands.FocusCommands().Focus()
	}
}

func (a editorAdapter) Replace(start, end int, value string) error {
	if commands := a.commands(); commands != nil {
		return commands.Replace(start, end, value)
	}
	return nil
}

func (a editorAdapter) ReplaceAll(source string) {
	if commands := a.commands(); commands != nil {
		if err := commands.ReplaceUser(source); err != nil && a.onError != nil {
			a.onError(err)
		}
	}
}

func RenderFindReplace(handle *FindReplaceHandle, dispatch func(FindReplaceAction)) {
	c := ui.Current()
	state := handle.ensureState()
	if state == nil {
		return
	}
	emit := func(action FindReplaceAction) {
		if dispatch != nil {
			dispatch(action)
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
		// The field writes its own signal; the feature state stays the one
		// source the host reads, so an edit is copied into it once and
		// reported once, as the per-frame comparison did before 1.0.
		ui.TextInput(state.querySig).Placeholder(i18n.DocumentFindPlaceholder()).Label(i18n.DocumentFind())
		ui.Watch(state.querySig.Get, func(query, _ string) {
			if query == state.query {
				return
			}
			action := FindReplaceAction{Kind: FindReplaceQueryChanged, Query: query}
			state.apply(action)
			emit(action)
		})
		ui.Watch(state.replacementSig.Get, func(text, _ string) {
			if text == state.replacement {
				return
			}
			action := FindReplaceAction{Kind: FindReplaceReplacementChanged, Text: text}
			state.apply(action)
			emit(action)
		})

		// The bar shows while the offset moves and through the indicator's
		// decay window, then the timer hides it again.
		showScrollbar := ui.NewSignal(false)
		var scrollTimer uint64
		ui.Watch(func() ui.Point {
			return ui.Point{X: state.scroll.X(), Y: state.scroll.Y()}
		}, func(p, _ ui.Point) {
			now := c.Now()
			visible := state.indicator.Visible(now, p.X, p.Y)
			showScrollbar.Set(visible)
			if visible {
				scrollTimer++
				timer := scrollTimer
				c.After(state.indicator.Remaining(now), func() {
					if timer == scrollTimer {
						showScrollbar.Set(false)
					}
				})
			}
		})

		ui.Show(func() bool { return state.querySig.Get() == "" }, func() {
			ui.Text(i18n.DocumentFindHint()).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool {
			return state.querySig.Get() != "" && len(state.matchesSig.Get()) == 0
		}, func() {
			ui.Text(i18n.SearchNoMatches()).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(func() bool {
			return state.querySig.Get() != "" && len(state.matchesSig.Get()) != 0
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.TextInput(state.replacementSig).Placeholder(i18n.DocumentReplace()).Label(i18n.DocumentReplace()).Style(s.Grow(1), s.MinWidth(0))
				ui.Button(i18n.DocumentReplaceOne()).OnClick(func() {
					emit(FindReplaceAction{Kind: FindReplaceReplaceOne})
				})
				ui.Button(i18n.CommonAll()).Tooltip(i18n.DocumentReplaceAll()).OnClick(func() {
					emit(FindReplaceAction{Kind: FindReplaceReplaceAll})
				})
			})
			ui.Text(func() string {
				return i18n.SearchMatchCount(len(state.matchesSig.Get()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

			selected := state.selectedSig
			list := ui.List(state.matchesSig, func(row matchRow) matchKey {
				return matchKey{start: row.match.Start, query: row.query}
			}, func(row matchRow, r ui.ListRow) {
				// A hover is a state of the row, and a style state's attributes
				// are constants: the row keeps the hover in its own signal, as
				// the search pane does, so the chosen row never takes it.
				hovered := ui.NewSignal(false)
				line := ui.Row().Style(
					s.Height(28), s.Radius(6), s.Padding(0, 8), s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						switch {
						case selected.Get() == r.Index():
							if c.Theme().Dark {
								return s.Background(s.RGBA(255, 255, 255, 0.08))
							}
							return s.Of(
								s.Background(s.Palette.Background),
								s.Shadow(s.BoxShadow{Y: 0.5, Blur: 2, Color: s.RGBA(0, 0, 0, 0.06)}),
							)
						case hovered.Get():
							return s.Background(s.Palette.SurfaceHover)
						}
						return s.Attr{}
					}),
				)
				line.OnHover(func(in bool) { hovered.Set(in) })
				line.Children(func() {
					before, hit, after := editfind.SnippetParts(row.match.Snippet, row.query)
					ui.Text(before).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text))
					// The hit is fixed for the row's life: a new query gives
					// the row a new key, and so a new snippet.
					if hit != "" {
						ui.Text(hit).Style(s.FontSize(11.5), s.FontWeight(620), s.TextColor(s.Palette.Accent))
					}
					ui.Text(after).Style(s.FontSize(11.5), s.TextColor(s.Palette.Text))
				})
				line.OnClick(func() { emit(FindReplaceAction{Kind: FindReplaceOpenMatch, Index: r.Index()}) })
			}).Style(s.Grow(1), s.Gap(1)).TrackScroll(state.scroll)
			ui.Effect(func() { list.Scrollbars(showScrollbar.Get()) })
			// The list is a sidebar surface: the panel behind it is the window
			// material when the shell is translucent, so the matches dissolve.
			edgefade.AttachEdge(list, state.scroll, edgefade.ScrollEdge{
				Treatment: edgefade.Dissolve,
				Reach:     edgefade.SmallReach,
			})
		})
	})
}
