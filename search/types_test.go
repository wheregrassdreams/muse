package search

import "testing"

func TestDocumentIDForPathIsStableAndTrimmed(t *testing.T) {
	if DocumentIDForPath(" notes/a.md ") != DocumentIDForPath("notes/a.md") {
		t.Fatal("DocumentIDForPath should ignore surrounding whitespace")
	}
	if DocumentIDForPath("notes/a.md") == DocumentIDForPath("notes/b.md") {
		t.Fatal("different paths should not share a document id")
	}
	if DocumentIDForPath("notes/a.md") == "" {
		t.Fatal("DocumentIDForPath returned an empty id")
	}
}
