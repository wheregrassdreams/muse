package workspace

// MaxDocumentHistory caps a window's navigation history. A note is a cheap
// entry here, but an unbounded history would grow for the life of the window.
const MaxDocumentHistory = 100

// Entry is one document a window showed, and the place it was left at: the
// caret and selection, the vertical and horizontal scroll, the collapsed
// folds and the Vim mode. An image document has no editor place, so every
// field but Path stays zero for it.
type Entry = Position

// DocumentHistory is transient navigation history for one window's document
//
//	One entry is a document the window showed; a tab switch is not a
//
// navigation. A new Push truncates the forward branch, as browser history
// does, and the oldest entries fall off once the cap is reached.
type DocumentHistory struct {
	entries []Entry
	index   int
}

// NavigationTarget is a validated candidate movement. Commit rechecks it so
// an asynchronous dirty-document confirmation cannot apply a stale target.
type NavigationTarget struct {
	Entry
	index int
}

func NewDocumentHistory() *DocumentHistory { return &DocumentHistory{index: -1} }

// Push records a document shown at its start. The position is filled in when
// the window leaves the document, which is the only moment its caret and
// scroll are known to describe it.
func (h *DocumentHistory) Push(path string) {
	h.PushEntry(Entry{Path: path})
}

// PushEntry records a document that starts at the given position. A repeat of
// the current path is not a navigation and records nothing.
func (h *DocumentHistory) PushEntry(entry Entry) {
	if h == nil || entry.Path == "" {
		return
	}
	if h.index >= 0 && h.index < len(h.entries) && h.entries[h.index].Path == entry.Path {
		return
	}
	if h.index+1 < len(h.entries) {
		h.entries = h.entries[:h.index+1]
	}
	entry = entry.clone()
	h.entries = append(h.entries, entry)
	h.index = len(h.entries) - 1
	if len(h.entries) > MaxDocumentHistory {
		drop := len(h.entries) - MaxDocumentHistory
		h.entries = h.entries[drop:]
		h.index -= drop
	}
}

// SetCurrentPosition records where the current document is being left. It
// reports false when there is no current entry, so a caller can capture
// before a navigation without creating one. It keeps the current entry's
// path and only replaces the position fields.
func (h *DocumentHistory) SetCurrentPosition(caret int, scroll float32) bool {
	if h == nil || h.index < 0 || h.index >= len(h.entries) {
		return false
	}
	if caret < 0 {
		caret = 0
	}
	if scroll < 0 {
		scroll = 0
	}
	h.entries[h.index].Caret = caret
	h.entries[h.index].Scroll = scroll
	return true
}

// SetCurrentPlace records the whole place of the current document. The path
// stays the entry's own: a capture never changes which document an entry
// names. Negative positions clamp to zero, and slices are copied so a later
// capture cannot mutate history through its buffer.
func (h *DocumentHistory) SetCurrentPlace(place Position) bool {
	if h == nil || h.index < 0 || h.index >= len(h.entries) {
		return false
	}
	place = place.clone()
	place.Path = h.entries[h.index].Path
	if place.Caret < 0 {
		place.Caret = 0
	}
	if place.Scroll < 0 {
		place.Scroll = 0
	}
	h.entries[h.index] = place
	return true
}

// Remember updates the most recent entry for a document's path, if the
// history still has one. Closing a tab captures its place through this and
// keeps the entry, so reopening the note can return there. It reports whether
// an entry was found; a document that was never navigated to needs none.
func (h *DocumentHistory) Remember(place Position) bool {
	if h == nil || place.Path == "" {
		return false
	}
	for i := len(h.entries) - 1; i >= 0; i-- {
		if h.entries[i].Path != place.Path {
			continue
		}
		place = place.clone()
		place.Path = h.entries[i].Path
		if place.Caret < 0 {
			place.Caret = 0
		}
		if place.Scroll < 0 {
			place.Scroll = 0
		}
		h.entries[i] = place
		return true
	}
	return false
}

// EntryFor returns the most recent entry for a path. Opening a note consults
// it to bring back the place that note was last left at, whether the note is
// being opened for the first time this session or reopened after its tab was
// closed.
func (h *DocumentHistory) EntryFor(path string) (Entry, bool) {
	if h == nil || path == "" {
		return Entry{}, false
	}
	for i := len(h.entries) - 1; i >= 0; i-- {
		if h.entries[i].Path == path {
			return h.entries[i].clone(), true
		}
	}
	return Entry{}, false
}

func (h *DocumentHistory) Plan(delta int) (NavigationTarget, bool) {
	if h == nil || delta == 0 {
		return NavigationTarget{}, false
	}
	index := h.index + delta
	if index < 0 || index >= len(h.entries) {
		return NavigationTarget{}, false
	}
	return NavigationTarget{Entry: h.entries[index], index: index}, true
}

func (h *DocumentHistory) CanMove(delta int) bool {
	_, ok := h.Plan(delta)
	return ok
}

func (h *DocumentHistory) Commit(target NavigationTarget) bool {
	if h == nil || target.index < 0 || target.index >= len(h.entries) || h.entries[target.index].Path != target.Path {
		return false
	}
	h.index = target.index
	return true
}

func (h *DocumentHistory) Current() (string, bool) {
	entry, ok := h.CurrentEntry()
	return entry.Path, ok
}

// CurrentEntry returns the document the window shows and where it last left
// it, for a capture before the next navigation.
func (h *DocumentHistory) CurrentEntry() (Entry, bool) {
	if h == nil || h.index < 0 || h.index >= len(h.entries) {
		return Entry{}, false
	}
	return h.entries[h.index], true
}

// Paths returns a detached snapshot for diagnostics and presentation tests.
func (h *DocumentHistory) Paths() []string {
	if h == nil {
		return nil
	}
	paths := make([]string, len(h.entries))
	for i, entry := range h.entries {
		paths[i] = entry.Path
	}
	return paths
}

// Entries returns a detached snapshot, positions included, for diagnostics
// and tests that check what each window remembers.
func (h *DocumentHistory) Entries() []Entry {
	if h == nil {
		return nil
	}
	entries := make([]Entry, len(h.entries))
	for i, entry := range h.entries {
		entries[i] = entry.clone()
	}
	return entries
}
