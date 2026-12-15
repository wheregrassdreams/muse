package text

import "time"

// History stores inverse/forward transaction pairs, not whole document
// snapshots. Typing and deletion groups merge only across adjacent edits by the
// same origin, within the default time window, and without whitespace.
type History struct {
	limit int
	undo  [][]historyEntry
	redo  [][]historyEntry
	open  historyGroupInfo
}

type historyEntry struct {
	forward         Transaction
	inverse         Transaction
	beforeSelection Selection
	afterSelection  Selection
	beforeParts     map[string]any
	afterParts      map[string]any
	group           string
	origin          string
	kind            historyEditKind
	lastEdit        Edit
	committedAt     time.Time
}

type historyEditKind uint8

const (
	historyOther historyEditKind = iota
	historyInsert
	historyBackspace
	historyDeleteForward
)

const defaultHistoryGroupWindow = 2 * time.Second

type historyGroupInfo struct {
	name      string
	origin    string
	kind      historyEditKind
	lastEdit  Edit
	committed time.Time
}

func NewHistory(limit int) History {
	if limit < 1 {
		limit = 1
	}
	return History{limit: limit}
}

func (h *History) push(entry historyEntry, group, origin string, now time.Time, mergePrevious bool) {
	h.redo = nil
	if now.IsZero() {
		now = time.Now()
	}
	entry.kind, entry.lastEdit = classifyHistoryEdit(entry.forward, entry.inverse, entry.beforeSelection)
	if group == "" {
		switch entry.kind {
		case historyInsert:
			group = "typing"
		case historyBackspace, historyDeleteForward:
			group = "delete"
		}
	}
	if origin == "" {
		origin = "user"
	}
	entry.forward.Group = group
	entry.group, entry.origin, entry.committedAt = group, origin, now
	if mergePrevious && len(h.undo) > 0 {
		index := len(h.undo) - 1
		h.undo[index] = append(h.undo[index], entry)
		h.redo = nil
		h.CloseGroup()
		return
	}
	open := h.open
	merge := entry.kind != historyOther && group != "" && group == open.name && origin == open.origin && entry.kind == open.kind && len(h.undo) > 0 && now.Sub(open.committed) >= 0 && now.Sub(open.committed) <= defaultHistoryGroupWindow
	if merge {
		switch entry.kind {
		case historyInsert:
			merge = entry.lastEdit.Range.From == open.lastEdit.Range.From+Offset(len(open.lastEdit.Insert))
		case historyBackspace:
			merge = entry.lastEdit.Range.To == open.lastEdit.Range.From
		case historyDeleteForward:
			merge = entry.lastEdit.Range.From == open.lastEdit.Range.From
		}
	}
	if merge {
		last := h.undo[len(h.undo)-1]
		last = append(last, entry)
		h.undo[len(h.undo)-1] = last
		h.open = historyGroupInfo{name: group, origin: origin, kind: entry.kind, lastEdit: entry.lastEdit, committed: now}
		return
	}
	h.undo = append(h.undo, []historyEntry{entry})
	if entry.kind != historyOther && group != "" {
		h.open = historyGroupInfo{name: group, origin: origin, kind: entry.kind, lastEdit: entry.lastEdit, committed: now}
	} else {
		h.CloseGroup()
	}
	if len(h.undo) > h.limit {
		copy(h.undo, h.undo[len(h.undo)-h.limit:])
		h.undo = h.undo[:h.limit]
	}
}

func classifyHistoryEdit(forward, inverse Transaction, before Selection) (historyEditKind, Edit) {
	if before.Anchor != before.Head || len(forward.Edits) != 1 || len(inverse.Edits) != 1 {
		return historyOther, Edit{}
	}
	e := forward.Edits[0]
	if e.Range.Empty() && e.Insert != "" {
		return historyInsert, e
	}
	if e.Insert == "" && e.Range.Len() > 0 {
		if e.Range.To == before.Head {
			return historyBackspace, e
		}
		if e.Range.From == before.Head {
			return historyDeleteForward, e
		}
	}
	return historyOther, Edit{}
}
func (h *History) CloseGroup() { h.open = historyGroupInfo{} }

func (h *History) Clear() {
	h.undo = nil
	h.redo = nil
	h.CloseGroup()
}

func (h *History) CanUndo() bool { return len(h.undo) != 0 }
func (h *History) CanRedo() bool { return len(h.redo) != 0 }

func (h *History) takeUndo() ([]historyEntry, bool) {
	if len(h.undo) == 0 {
		return nil, false
	}
	i := len(h.undo) - 1
	g := h.undo[i]
	h.undo = h.undo[:i]
	h.CloseGroup()
	return g, true
}

func (h *History) putRedo(group []historyEntry) { h.redo = append(h.redo, group) }

func (h *History) takeRedo() ([]historyEntry, bool) {
	if len(h.redo) == 0 {
		return nil, false
	}
	i := len(h.redo) - 1
	g := h.redo[i]
	h.redo = h.redo[:i]
	h.CloseGroup()
	return g, true
}

func (h *History) putUndo(group []historyEntry) { h.undo = append(h.undo, group); h.CloseGroup() }
