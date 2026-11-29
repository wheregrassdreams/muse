package workspace

// MaxDocumentHistory caps a window's navigation history. A note is a cheap
// entry here, but an unbounded history would grow for the life of the window.
const MaxDocumentHistory = 100

// Entry is one document a window showed, and the place it was left at. Caret
// is a byte offset into the note's source; Scroll is the page offset in DIPs.
// An image document has no caret, so both stay zero for it.
type Entry struct {
	Path   string
	Caret  int
	Scroll float32
}

// DocumentHistory is transient navigation history for one window's document
// workspace. One entry is a document the window showed; a tab switch is not a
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
// before a navigation without creating one.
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
	return append([]Entry(nil), h.entries...)
}
