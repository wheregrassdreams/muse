package tableui

import (
	"strings"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
)

// PlanAddColumnRight appends one blank trailing cell to every source line of
// a table. It is the host fallback for tables the engine planner cannot
// rebuild (no outer pipes or ragged rows): the planner only needs the parser's
// line and pipe projection, never a second table model.
func PlanAddColumnRight(view tablemodel.DocumentView) ([]editormodel.TextEdit, bool) {
	if len(view.Lines) < 2 {
		return nil, false
	}
	edits := make([]editormodel.TextEdit, 0, len(view.Lines))
	for row, line := range view.Lines {
		if len(line.Pipes) == 0 {
			return nil, false
		}
		at := line.Range.End
		text := "   |"
		if row == 1 {
			text = " --- |"
		}
		if strings.TrimSpace(view.Source[line.Pipes[len(line.Pipes)-1]+1:at]) != "" {
			text = " |" + text
		}
		edits = append(edits, editormodel.TextEdit{
			Range: editormodel.TextRange{Start: at, End: at}, Text: text,
		})
	}
	return edits, true
}
