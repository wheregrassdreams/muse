package findreplace

import (
	editfind "github.com/wheregrassdreams/muse-editor/text/findreplace"
)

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

// Controller coordinates the find/replace panel with the current editor. It owns
// only feature state and action flow; document matching and edit ranges are
// supplied by editor/findreplace, and mutations go through EditorPort.
type Controller struct {
	handle *Handle
	ports  Ports
}

func NewController(options Options) *Controller {
	handle := options.Handle
	if handle == nil {
		handle = NewHandle()
	}
	return &Controller{handle: handle, ports: options.Ports}
}

type Options struct {
	Handle *Handle
	Ports  Ports
}

func (h *Controller) Snapshot() QuerySnapshot {
	if h == nil {
		return QuerySnapshot{Selected: -1}
	}
	return h.handle.Snapshot()
}

func (h *Controller) Apply(action Action) {
	if h == nil {
		return
	}
	h.handle.Apply(action)
	h.dispatch(action)
}

func (h *Controller) Invalidate() {
	if h != nil {
		h.handle.Invalidate()
	}
}

// Sync refreshes matches from the active editor source and projects current
// match highlights. The host calls it when the document changes, or after an
// invalidating edit; unchanged inputs do no search work. It writes the view's
// signals, so it runs from a handler, not from the view's body.
func (h *Controller) Sync() {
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
func (h *Controller) Render() {
	if h == nil {
		return
	}
	Render(h.handle, h.dispatch)
}

func (h *Controller) dispatch(action Action) {
	if h == nil {
		return
	}
	switch action.Kind {
	case QueryChanged:
		h.Sync()
		h.invalidate()
	case ReplacementChanged:
		// Replacement text is feature state; edits occur only on replace actions.
	case OpenMatch:
		h.openMatch(action.Index)
	case ReplaceOne:
		h.replaceOne()
	case ReplaceAll:
		h.replaceAll()
	}
}

func (h *Controller) openMatch(index int) {
	if h.ports.Editor == nil {
		return
	}
	snapshot := h.handle.Snapshot()
	if index < 0 || index >= len(snapshot.Matches) {
		return
	}
	h.handle.Apply(Action{Kind: OpenMatch, Index: index})
	h.syncHighlights()
	match := snapshot.Matches[index]
	h.ports.Editor.NavigateToRange(match.Start, match.End)
	h.ports.Editor.Focus()
	h.invalidate()
}

func (h *Controller) replaceOne() {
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

func (h *Controller) replaceAll() {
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

func (h *Controller) syncHighlights() {
	if h == nil || h.ports.Editor == nil {
		return
	}
	snapshot := h.handle.Snapshot()
	h.ports.Editor.SetHighlights(snapshot.Matches, snapshot.Selected)
}

func (h *Controller) invalidate() {
	if h != nil && h.ports.Invalidate != nil {
		h.ports.Invalidate()
	}
}
