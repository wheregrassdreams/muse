package search

import (
	"strings"
	"testing"
)

func TestSyncRebuildsDocumentMatchesAndClearsOutOfRangeSelection(t *testing.T) {
	state := NewFindReplaceHandle()
	state.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "muse"})
	if !state.Sync("Muse and muse", 0) {
		t.Fatal("first Sync should build matches")
	}
	if len(state.Snapshot().Matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(state.Snapshot().Matches))
	}
	state.Apply(FindReplaceAction{Kind: FindReplaceOpenMatch, Index: 1})
	if state.Snapshot().Selected != 1 {
		t.Fatalf("selected = %d, want 1", state.Snapshot().Selected)
	}
	if state.Sync("only Muse", 0) != true {
		t.Fatal("Sync should notice source change")
	}
	snapshot := state.Snapshot()
	if len(snapshot.Matches) != 1 || snapshot.Selected != -1 {
		t.Fatalf("after source change: matches=%d selected=%d", len(snapshot.Matches), snapshot.Selected)
	}
	if state.Sync("only Muse", 0) {
		t.Fatal("unchanged query and source should reuse the projection")
	}
}

func TestInvalidateRebuildsHighlightsForSameSource(t *testing.T) {
	state := NewFindReplaceHandle()
	state.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "note"})
	state.Sync("a note", 0)
	state.Invalidate()
	if !state.Sync("a note", 0) {
		t.Fatal("invalidated Sync should rebuild highlights")
	}
}

func TestSnapshotDoesNotExposeCachedMatches(t *testing.T) {
	handle := NewFindReplaceHandle()
	handle.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "note"})
	handle.Sync("a note", 0)

	snapshot := handle.Snapshot()
	if len(snapshot.Matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(snapshot.Matches))
	}
	snapshot.Matches[0].Start = 99
	if got := handle.Snapshot().Matches[0].Start; got == 99 {
		t.Fatal("snapshot exposed the panel-owned match slice")
	}
}

// The hidden frontmatter is not searchable: matches before bodyStart are
// dropped before any consumer sees the list, and the offsets after it keep the
// source they had.
func TestSyncDropsMatchesInsideTheHiddenFrontmatter(t *testing.T) {
	src := "---\naliases: atlas\n---\n# Body\n\natlas body\n"
	bodyStart := strings.Index(src, "# Body")
	handle := NewFindReplaceHandle()
	handle.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "atlas"})
	handle.Sync(src, bodyStart)
	matches := handle.Snapshot().Matches
	if len(matches) != 1 {
		t.Fatalf("matches = %+v, want only the body one", matches)
	}
	if matches[0].Start < bodyStart || src[matches[0].Start:matches[0].End] != "atlas" {
		t.Fatalf("match %+v is not the body's atlas", matches[0])
	}
	if strings.Index(src[matches[0].Start:], "atlas body") != 0 {
		t.Fatalf("match offset moved: %d", matches[0].Start)
	}
	// The same source with the frontmatter visible still matches both.
	handle.Invalidate()
	handle.Sync(src, 0)
	if len(handle.Snapshot().Matches) != 2 {
		t.Fatalf("visible frontmatter matches = %+v, want 2", handle.Snapshot().Matches)
	}
}
