package text

import (
	"fmt"
	"time"
	"unicode/utf8"
)

// Edit replaces Range with Insert. Coordinates in a Transaction are all
// relative to the transaction's starting state.
type Edit struct {
	Range  Range
	Insert string
}

// Transaction is an atomic group of non-overlapping text edits and an
// optional resulting selection. Build transactions with Session.Transaction
// so BaseRevision is bound to the snapshot they were created from.
type Transaction struct {
	BaseRevision  uint64
	Edits         []Edit
	Selection     *Selection
	Group         string
	Origin        string
	Timestamp     time.Time
	MergePrevious bool
	HistoryBefore HistoryMetadata
	HistoryAfter  HistoryMetadata
	owner         uint64
}

func (tx *Transaction) Replace(r Range, insert string) {
	tx.Edits = append(tx.Edits, Edit{Range: r, Insert: insert})
}

func (tx *Transaction) SetSelection(s Selection) { tx.Selection = &s }

func (tx Transaction) validate(src View, revision, owner uint64) error {
	if owner == 0 || tx.owner != owner {
		return fmt.Errorf("text: transaction belongs to another session")
	}
	if tx.BaseRevision != revision {
		return fmt.Errorf("text: stale transaction revision %d; current revision is %d", tx.BaseRevision, revision)
	}
	ordered := append([]Edit(nil), tx.Edits...)
	for _, e := range ordered {
		if err := validateRange(src, e.Range); err != nil {
			return err
		}
		if err := validateInsert(e.Insert); err != nil {
			return err
		}
	}
	// Sorting here makes transactions deterministic even when callers build
	// their edit list in a different order. Touching ranges are allowed;
	// overlapping ranges and ambiguous same-point insertions are not.
	sortEdits(ordered)
	for i := 1; i < len(ordered); i++ {
		prev, next := ordered[i-1].Range, ordered[i].Range
		if prev.To > next.From || prev.From == next.From {
			return fmt.Errorf("text: transaction contains overlapping edits %d..%d and %d..%d", prev.From, prev.To, next.From, next.To)
		}
	}
	if tx.Selection != nil {
		// The requested selection is in the post-transaction coordinate space;
		// range validation occurs after the edits have been applied.
		if tx.Selection.Anchor < 0 || tx.Selection.Head < 0 {
			return fmt.Errorf("text: selection has a negative offset")
		}
	}
	return nil
}

func sortEdits(edits []Edit) {
	// Insertion sort is adequate for the small edit sets typical of a command
	// and avoids an extra dependency in the core package.
	for i := 1; i < len(edits); i++ {
		for j := i; j > 0 && edits[j].Range.From < edits[j-1].Range.From; j-- {
			edits[j], edits[j-1] = edits[j-1], edits[j]
		}
	}
}

func validateInsert(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("text: inserted content is not valid UTF-8")
	}
	return nil
}
