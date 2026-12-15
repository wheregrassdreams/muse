// Package edit contains source-preserving Markdown edit planners. It has no
// document, parser, or history of its own: callers provide parser facts and
// commit the returned transactions through text.Session.
package edit

import (
	"fmt"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

// Plan is one atomic group of source edits in the coordinates of the State
// from which it was planned. Selection, when set, is in post-edit coordinates.
type Plan struct {
	Edits     []text.Edit
	Selection *text.Selection
}

func transactionForState(state text.State, plan Plan) (text.Transaction, error) {
	tx := state.Transaction()
	for _, edit := range plan.Edits {
		tx.Replace(edit.Range, edit.Insert)
	}
	if plan.Selection != nil {
		tx.SetSelection(*plan.Selection)
	}
	return tx, nil
}

func validRange(source string, from, to int) bool {
	return from >= 0 && from <= to && to <= len(source) && boundary(source, from) && boundary(source, to)
}

func boundary(source string, at int) bool {
	return at >= 0 && at <= len(source) && (at == len(source) || at == 0 || utf8.RuneStart(source[at]))
}

func validatePlan(source string, plan Plan) error {
	copyEdits := append([]text.Edit(nil), plan.Edits...)
	for _, e := range copyEdits {
		if !validRange(source, int(e.Range.From), int(e.Range.To)) || !utf8.ValidString(e.Insert) {
			return fmt.Errorf("markdown edit: invalid source edit %d..%d", e.Range.From, e.Range.To)
		}
	}
	// text.Transaction performs the authoritative overlap check. This helper
	// is used by planners that need to fail before returning malformed edits.
	for i := 1; i < len(copyEdits); i++ {
		for j := i; j > 0 && copyEdits[j].Range.From < copyEdits[j-1].Range.From; j-- {
			copyEdits[j], copyEdits[j-1] = copyEdits[j-1], copyEdits[j]
		}
	}
	for i := 1; i < len(copyEdits); i++ {
		if copyEdits[i-1].Range.To > copyEdits[i].Range.From || copyEdits[i-1].Range.From == copyEdits[i].Range.From {
			return fmt.Errorf("markdown edit: overlapping source edits")
		}
	}
	return nil
}
