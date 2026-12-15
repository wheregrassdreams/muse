package table

import (
	"sort"

	"github.com/wheregrassdreams/tarn/editor/core/markdown/edit"
	"github.com/wheregrassdreams/tarn/editor/core/text/session"
)

// TransactionFromPlan converts a Markdown table source plan into the session
// transaction applied by its host. A planner-supplied caret wins; otherwise
// the prior selection is mapped through the ordered edits.
func TransactionFromPlan(plan edit.Plan, before session.Selection) session.Transaction {
	tx := session.Transaction{Before: before}
	tx.Edits = make([]session.TextEdit, 0, len(plan.Edits))
	for _, sourceEdit := range plan.Edits {
		tx.Edits = append(tx.Edits, session.TextEdit{
			Range: session.TextRange{Start: int(sourceEdit.Range.From), End: int(sourceEdit.Range.To)},
			Text:  sourceEdit.Insert,
		})
	}
	sort.SliceStable(tx.Edits, func(i, j int) bool {
		if tx.Edits[i].Range.Start == tx.Edits[j].Range.Start {
			return tx.Edits[i].Range.End < tx.Edits[j].Range.End
		}
		return tx.Edits[i].Range.Start < tx.Edits[j].Range.Start
	})
	tx.After = tx.MapSelection(before)
	if plan.Selection != nil {
		tx.After = session.Selection{Anchor: int(plan.Selection.Anchor), Head: int(plan.Selection.Head)}
	}
	return tx
}
