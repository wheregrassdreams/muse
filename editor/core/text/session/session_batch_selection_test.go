package session

import "testing"

func TestEditBatchOwnsIntermediateSelectionUntilCommit(t *testing.T) {
	session := NewSession("abc")
	batch, err := session.BeginTransaction(TransactionOptions{Group: HistoryGroupExplicit})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.ApplyEdit(batch, TextEdit{Range: TextRange{Start: 1, End: 2}, Text: "XYZ"}); err != nil {
		t.Fatal(err)
	}
	selection := Selection{Anchor: 3, Head: 3}
	if err := session.UpdateTransactionSelection(batch, selection); err != nil {
		t.Fatal(err)
	}
	if got := session.Selection(); got != selection {
		t.Fatalf("intermediate selection=%+v, want %+v", got, selection)
	}
	if _, err := session.CommitTransaction(batch, selection); err != nil {
		t.Fatal(err)
	}
	if got := session.Source(); got != "aXYZc" {
		t.Fatalf("committed source=%q, want %q", got, "aXYZc")
	}
	if !session.CanUndo() {
		t.Fatal("committed batch was not undoable")
	}
}

func TestApplyEditMapsCaretBeforeValidatingResultLength(t *testing.T) {
	session := NewSession("prefix-object")
	if err := session.SetSelection(Selection{Anchor: len("prefix-object"), Head: len("prefix-object")}); err != nil {
		t.Fatal(err)
	}
	batch, err := session.BeginTransaction(TransactionOptions{Group: HistoryGroupDelete})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := session.ApplyEdit(batch, TextEdit{
		Range: TextRange{Start: len("prefix-"), End: len("prefix-object")},
		Text:  "",
	}); err != nil {
		t.Fatalf("delete suffix at end of source: %v", err)
	}

	after := Selection{Anchor: len("prefix-"), Head: len("prefix-")}
	if _, err := session.CommitTransaction(batch, after); err != nil {
		t.Fatalf("commit delete: %v", err)
	}
	if got := session.Source(); got != "prefix-" {
		t.Fatalf("source = %q, want %q", got, "prefix-")
	}
	if got := session.Selection(); got != after {
		t.Fatalf("selection = %+v, want %+v", got, after)
	}
}
