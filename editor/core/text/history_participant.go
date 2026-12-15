package text

import (
	"fmt"
	"sync"
)

// HistoryParticipant contributes one domain snapshot to the same undo group
// as text edits. CaptureHistory must return a detached immutable value;
// RestoreHistory must not call back into the Session.
type HistoryParticipant[T any] interface {
	CaptureHistory() T
	RestoreHistory(T)
}

type historyParticipant interface {
	capture() any
	restore(any)
	accepts(any) bool
}

type participantAdapter[T any] struct{ value HistoryParticipant[T] }

func (p participantAdapter[T]) capture() any  { return p.value.CaptureHistory() }
func (p participantAdapter[T]) restore(v any) { p.value.RestoreHistory(v.(T)) }
func (p participantAdapter[T]) accepts(v any) bool {
	_, ok := v.(T)
	return ok
}

// BindHistoryParticipant registers a domain state participant under a stable
// key. CaptureHistory and RestoreHistory run under the Session's exclusive
// lock and must not call back into it. Callers that need a snapshot from a
// reentrant host should capture it before applying and place it in transaction
// metadata. Binding establishes a new history baseline because older entries
// do not contain snapshots for the participant. The returned function unbinds
// it and resets history for the same reason.
func BindHistoryParticipant[T any](s *Session, key string, participant HistoryParticipant[T]) (func(), error) {
	if s == nil || participant == nil || key == "" {
		return nil, fmt.Errorf("text: session, participant and key are required")
	}
	s.mu.Lock()
	if s.participants == nil {
		s.participants = make(map[string]historyParticipant)
	}
	if _, exists := s.participants[key]; exists {
		s.mu.Unlock()
		return nil, fmt.Errorf("text: history participant %q already bound", key)
	}
	s.participants[key] = participantAdapter[T]{value: participant}
	s.participantOrder = append(s.participantOrder, key)
	s.history.Clear()
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.participants, key)
			for i, existing := range s.participantOrder {
				if existing == key {
					s.participantOrder = append(s.participantOrder[:i], s.participantOrder[i+1:]...)
					break
				}
			}
			s.history.Clear()
			s.mu.Unlock()
		})
	}, nil
}

// UpdateLastHistoryValue changes the after snapshot of the most recent undo
// entry without creating a content edit. It supports domain operations whose
// state transition is committed after their source transaction.
func UpdateLastHistoryValue[T any](s *Session, key string, value T) error {
	if s == nil || key == "" {
		return fmt.Errorf("text: session and participant key are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	participant, exists := s.participants[key]
	if !exists {
		return fmt.Errorf("text: history participant %q is not bound", key)
	}
	if !participant.accepts(value) {
		return fmt.Errorf("text: value type does not match history participant %q", key)
	}
	if len(s.history.undo) == 0 {
		return fmt.Errorf("text: no history entry to update")
	}
	group := s.history.undo[len(s.history.undo)-1]
	if len(group) == 0 {
		return fmt.Errorf("text: empty history group")
	}
	entry := &group[len(group)-1]
	if entry.afterParts == nil {
		entry.afterParts = make(map[string]any)
	}
	entry.afterParts[key] = value
	s.history.undo[len(s.history.undo)-1] = group
	return nil
}
