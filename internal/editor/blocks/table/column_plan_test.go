package tableui

import (
	"testing"

	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
)

func editRange(start, end int) editormodel.TextRange {
	return editormodel.TextRange{Start: start, End: end}
}

func TestPlanAddColumnRightKeepsRaggedLineShape(t *testing.T) {
	view := tablemodel.DocumentView{
		Source: "A | B\n--- | ---\na | b | x\n",
		Lines: []tablemodel.LineView{
			{Range: editRange(0, 5), Pipes: []int{2}},
			{Range: editRange(6, 15), Pipes: []int{10}},
			{Range: editRange(16, 25), Pipes: []int{18, 20}},
		},
	}
	edits, ok := PlanAddColumnRight(view)
	if !ok || len(edits) != 3 {
		t.Fatalf("plan = %+v, %v", edits, ok)
	}
	if edits[0].Text != " |   |" || edits[1].Text != " | --- |" {
		t.Fatalf("header/delimiter text = %q, %q", edits[0].Text, edits[1].Text)
	}
	if edits[2].Text != " |   |" {
		t.Fatalf("trailing-content line text = %q, want %q", edits[2].Text, " |   |")
	}
	for _, edit := range edits {
		if edit.Range.Start != edit.Range.End {
			t.Fatalf("add-column edit is not an insertion: %+v", edit)
		}
	}
}
