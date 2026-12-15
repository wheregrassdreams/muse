package text

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// State is an immutable snapshot returned by Session. Text is a detached
// string and can be retained by callers without holding a lock or buffer.
type State struct {
	view      View
	selection Selection
	revision  uint64
	owner     uint64
}

func (s State) Text() string         { return s.view.String() }
func (s State) View() View           { return s.view }
func (s State) Selection() Selection { return s.selection }
func (s State) Revision() uint64     { return s.revision }
func (s State) Len() int             { return s.view.Len() }
func (s State) Empty() bool          { return s.view.Empty() }
func (s State) Validate() error      { return validateSelection(s.view, s.selection) }
func (s State) Transaction() Transaction {
	return Transaction{BaseRevision: s.revision, owner: s.owner}
}

// ApplyResult describes one committed transaction.
type ApplyResult struct {
	State   State
	Mapping Mapping
}

// Session is the independently usable mutable lifecycle around a text
// document. Its lock serializes edits, selection changes, and history actions.
type Session struct {
	mu               sync.RWMutex
	buffer           *Buffer
	selection        Selection
	revision         uint64
	history          History
	identity         uint64
	graphemes        *graphemeMemo
	participants     map[string]historyParticipant
	participantOrder []string
}

var nextSessionID atomic.Uint64

func NewSession(source string) (*Session, error) {
	b, err := NewBuffer(source)
	if err != nil {
		return nil, err
	}
	return &Session{buffer: b, history: NewHistory(256), identity: nextSessionID.Add(1), graphemes: newGraphemeMemo(b.View())}, nil
}

func MustSession(source string) *Session {
	s, err := NewSession(source)
	if err != nil {
		panic(err)
	}
	return s
}

func (s *Session) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stateLocked()
}

// ResetSource atomically installs a new source baseline, resets the selection,
// clears undo/redo, and advances the document revision. Existing snapshots
// remain valid and transactions created before the reset become stale.
func (s *Session) ResetSource(source string) (State, error) {
	b, err := NewBuffer(source)
	if err != nil {
		return State{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buffer = b
	s.selection = Cursor(0)
	s.revision++
	s.history.Clear()
	s.graphemes = newGraphemeMemo(b.View())
	return s.stateLocked(), nil
}

func (s *Session) stateLocked() State {
	view := s.buffer.View()
	view.graphemes = s.graphemes
	return State{view: view, selection: s.selection, revision: s.revision, owner: s.identity}
}

func (s *Session) Transaction() Transaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Transaction{BaseRevision: s.revision, owner: s.identity}
}

// SetSelection updates transient caret state without adding a content history
// entry or changing the document revision.
func (s *Session) SetSelection(sel Selection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateSelection(s.buffer.View(), sel); err != nil {
		return err
	}
	if s.selection != sel {
		s.history.CloseGroup()
	}
	s.selection = sel
	return nil
}

// CloseHistoryGroup prevents the next typing or deletion transaction from
// joining the current coalesced undo group.
func (s *Session) CloseHistoryGroup() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.history.CloseGroup()
	s.mu.Unlock()
}

func (s *Session) Apply(tx Transaction) (ApplyResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.applyLocked(tx, systemPatchNone)
}

type systemPatchMode uint8

const (
	systemPatchNone systemPatchMode = iota
	systemPatchFold
	systemPatchReset
)

func (s *Session) applyLocked(tx Transaction, patchMode systemPatchMode) (ApplyResult, error) {
	src := s.buffer.View()
	if err := tx.validate(src, s.revision, s.identity); err != nil {
		return ApplyResult{}, err
	}
	if err := s.validateParticipantMetadata(tx.HistoryAfter); err != nil {
		return ApplyResult{}, err
	}
	if len(tx.Edits) == 0 {
		if tx.Selection != nil {
			if err := validateSelection(src, *tx.Selection); err != nil {
				return ApplyResult{}, err
			}
			if s.selection != *tx.Selection {
				s.history.CloseGroup()
			}
			s.selection = *tx.Selection
		}
		return ApplyResult{State: s.stateLocked(), Mapping: identityMapping()}, nil
	}

	before := s.selection
	beforeParts, err := s.captureParticipantValues(tx.HistoryBefore)
	if err != nil {
		return ApplyResult{}, err
	}
	ordered := append([]Edit(nil), tx.Edits...)
	sortEdits(ordered)
	mapResult := mappingFor(ordered)
	newSelection := mapResult.MapSelection(s.selection)
	if tx.Selection != nil {
		newSelection = *tx.Selection
	}
	inverse := make([]Edit, 0, len(ordered))
	delta := 0
	for _, e := range ordered {
		removed := src.Slice(e.Range)
		newFrom := e.Range.From + Offset(delta)
		inverse = append(inverse, Edit{
			Range:  Range{From: newFrom, To: newFrom + Offset(len(e.Insert))},
			Insert: removed,
		})
		delta += len(e.Insert) - e.Range.Len()
	}
	// Apply to a new persistent root. If validation fails, the session's live
	// root remains untouched and all existing snapshots stay valid.
	next := &Buffer{root: s.buffer.root}
	for i := len(ordered) - 1; i >= 0; i-- {
		if _, err := next.Replace(ordered[i].Range, ordered[i].Insert); err != nil {
			return ApplyResult{}, fmt.Errorf("text: apply transaction: %w", err)
		}
	}
	postView := next.View()
	if tx.Selection == nil {
		newSelection = postView.NormalizeSelection(newSelection)
	}
	if err := validateSelection(postView, newSelection); err != nil {
		return ApplyResult{}, fmt.Errorf("text: transaction selection is invalid after edits: %w", err)
	}
	s.buffer = next
	s.selection = newSelection
	s.revision++
	s.graphemes = newGraphemeMemo(s.buffer.View())
	oldRevision := s.revision - 1
	entry := historyEntry{
		forward:         Transaction{BaseRevision: oldRevision, Edits: ordered},
		inverse:         Transaction{BaseRevision: s.revision, Edits: inverse},
		beforeSelection: before,
		afterSelection:  s.selection,
		beforeParts:     beforeParts,
		afterParts:      s.captureParticipantValuesUnchecked(tx.HistoryAfter),
	}
	if patchMode == systemPatchNone {
		s.history.push(entry, tx.Group, tx.Origin, tx.Timestamp, tx.MergePrevious)
	} else if patchMode == systemPatchReset {
		s.history.Clear()
	} else {
		s.history.redo = nil
		if len(s.history.undo) == 0 {
			s.history.Clear()
		} else {
			index := len(s.history.undo) - 1
			s.history.undo[index] = append(s.history.undo[index], entry)
			s.history.CloseGroup()
		}
	}
	return ApplyResult{
		State:   s.stateLocked(),
		Mapping: mapResult,
	}, nil
}

func (s *Session) captureParticipantValues(override HistoryMetadata) (map[string]any, error) {
	if err := s.validateParticipantMetadata(override); err != nil {
		return nil, err
	}
	return s.captureParticipantValuesUnchecked(override), nil
}

func (s *Session) validateParticipantMetadata(metadata HistoryMetadata) error {
	for key, value := range metadata.values {
		participant, exists := s.participants[key]
		if !exists {
			return fmt.Errorf("text: history metadata references unbound participant %q", key)
		}
		if !participant.accepts(value) {
			return fmt.Errorf("text: history metadata type does not match participant %q", key)
		}
	}
	return nil
}

func (s *Session) captureParticipantValuesUnchecked(override HistoryMetadata) map[string]any {
	values := make(map[string]any, len(s.participants))
	for _, key := range s.participantOrder {
		// Explicit transaction metadata is an already detached snapshot. Do not
		// call back into the participant while the session lock is held merely
		// to overwrite that value a few lines later.
		if _, provided := override.values[key]; provided {
			continue
		}
		if participant, ok := s.participants[key]; ok {
			values[key] = participant.capture()
		}
	}
	for key, value := range override.values {
		values[key] = value
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func (s *Session) restoreParticipantValues(values map[string]any) {
	for _, key := range s.participantOrder {
		value, hasValue := values[key]
		participant, isBound := s.participants[key]
		if hasValue && isBound {
			participant.restore(value)
		}
	}
}

func (s *Session) Undo() (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group, ok := s.history.takeUndo()
	if !ok {
		return s.stateLocked(), false
	}
	for i := len(group) - 1; i >= 0; i-- {
		entry := group[i]
		applyEditsUnchecked(s.buffer, entry.inverse.Edits)
		s.selection = entry.beforeSelection
		s.restoreParticipantValues(entry.beforeParts)
	}
	s.revision++
	s.graphemes = newGraphemeMemo(s.buffer.View())
	s.history.putRedo(group)
	return s.stateLocked(), true
}

func (s *Session) Redo() (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group, ok := s.history.takeRedo()
	if !ok {
		return s.stateLocked(), false
	}
	for _, entry := range group {
		applyEditsUnchecked(s.buffer, entry.forward.Edits)
		s.selection = entry.afterSelection
		s.restoreParticipantValues(entry.afterParts)
	}
	s.revision++
	s.graphemes = newGraphemeMemo(s.buffer.View())
	s.history.putUndo(group)
	return s.stateLocked(), true
}

func applyEditsUnchecked(b *Buffer, edits []Edit) {
	ordered := append([]Edit(nil), edits...)
	sortEdits(ordered)
	for i := len(ordered) - 1; i >= 0; i-- {
		_, _ = b.Replace(ordered[i].Range, ordered[i].Insert)
	}
}

func (s *Session) CanUndo() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.history.CanUndo()
}

func (s *Session) CanRedo() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.history.CanRedo()
}
