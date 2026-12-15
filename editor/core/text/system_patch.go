package text

import "fmt"

// SystemPatchPolicy controls how a non-user source correction participates in
// user undo history.
type SystemPatchPolicy uint8

const (
	// SystemPatchFoldIntoPrevious adds the patch after the latest undo entry, so
	// undo applies the system inverse first and then the user's inverse. If there
	// is no prior entry, the resulting state becomes a fresh baseline.
	SystemPatchFoldIntoPrevious SystemPatchPolicy = iota + 1
	// SystemPatchResetBaseline clears undo/redo after applying the patch.
	SystemPatchResetBaseline
)

// SystemPatch is an atomic engine-owned source correction with normal byte
// ranges and mapping semantics.
type SystemPatch struct {
	Edits         []Edit
	Selection     *Selection
	Policy        SystemPatchPolicy
	HistoryBefore HistoryMetadata
	HistoryAfter  HistoryMetadata
}

// ApplySystemPatch applies a system correction without exposing it as a
// separate user undo step. Its ApplyResult includes the source mapping.
func (s *Session) ApplySystemPatch(patch SystemPatch) (ApplyResult, error) {
	if patch.Policy != SystemPatchFoldIntoPrevious && patch.Policy != SystemPatchResetBaseline {
		return ApplyResult{}, fmt.Errorf("text: invalid system patch policy %d", patch.Policy)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := Transaction{
		BaseRevision:  s.revision,
		Edits:         append([]Edit(nil), patch.Edits...),
		Selection:     patch.Selection,
		HistoryBefore: patch.HistoryBefore,
		HistoryAfter:  patch.HistoryAfter,
		owner:         s.identity,
	}
	mode := systemPatchFold
	if patch.Policy == SystemPatchResetBaseline {
		mode = systemPatchReset
	}
	return s.applyLocked(tx, mode)
}
