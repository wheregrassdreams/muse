package search

import (
	"strings"
	"testing"

	editfind "github.com/wheregrassdreams/tarn/editor/core/text/findreplace"
)

type fakeEditor struct {
	source       string
	bodyStart    int
	highlights   []editfind.Match
	selected     int
	navigated    [2]int
	focused      int
	replaceCalls int
	allCalls     int
}

func (e *fakeEditor) Source() string { return e.source }
func (e *fakeEditor) BodyStart() int { return e.bodyStart }
func (e *fakeEditor) SetHighlights(matches []editfind.Match, selected int) {
	e.highlights = append([]editfind.Match(nil), matches...)
	e.selected = selected
}
func (e *fakeEditor) NavigateToRange(start, end int) { e.navigated = [2]int{start, end} }
func (e *fakeEditor) Focus()                         { e.focused++ }
func (e *fakeEditor) Replace(start, end int, value string) error {
	e.replaceCalls++
	e.source = e.source[:start] + value + e.source[end:]
	return nil
}
func (e *fakeEditor) ReplaceAll(source string) {
	e.allCalls++
	e.source = source
}

func TestHostSyncsMatchesAndRoutesMatchNavigation(t *testing.T) {
	editor := &fakeEditor{source: "cat and cat"}
	host := NewFindReplaceController(Options{Ports: Ports{Editor: editor}})
	host.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "cat"})
	if got := host.Snapshot(); len(got.Matches) != 2 || len(editor.highlights) != 2 {
		t.Fatalf("match projection = %+v, highlights=%+v", got.Matches, editor.highlights)
	}
	host.Apply(FindReplaceAction{Kind: FindReplaceOpenMatch, Index: 1})
	if got := host.Snapshot().Selected; got != 1 || editor.selected != 1 {
		t.Fatalf("selected = %d, editor selected = %d", got, editor.selected)
	}
	if editor.navigated != [2]int{8, 11} || editor.focused != 1 {
		t.Fatalf("navigation = %v, focus count = %d", editor.navigated, editor.focused)
	}
}

func TestHostAppliesSingleAndAllReplacementsThroughEditorPort(t *testing.T) {
	editor := &fakeEditor{source: "cat and cat and Cat"}
	replacedCount := 0
	host := NewFindReplaceController(Options{Ports: Ports{
		Editor:   editor,
		Replaced: func(count int) { replacedCount = count },
	}})
	host.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "cat"})
	host.Apply(FindReplaceAction{Kind: FindReplaceReplacementChanged, Text: "dog"})
	host.Apply(FindReplaceAction{Kind: FindReplaceOpenMatch, Index: 1})
	host.Apply(FindReplaceAction{Kind: FindReplaceReplaceOne})
	if editor.source != "cat and dog and Cat" || editor.replaceCalls != 1 {
		t.Fatalf("single replacement = %q, calls=%d", editor.source, editor.replaceCalls)
	}
	host.Apply(FindReplaceAction{Kind: FindReplaceReplaceAll})
	if editor.source != "dog and dog and dog" || editor.allCalls != 1 || replacedCount != 2 {
		t.Fatalf("replace all = %q, calls=%d, reported=%d", editor.source, editor.allCalls, replacedCount)
	}
}

func TestHostInvalidationRecomputesMatchesForSameSource(t *testing.T) {
	editor := &fakeEditor{source: "same source"}
	host := NewFindReplaceController(Options{Ports: Ports{Editor: editor}})
	host.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "same"})
	if len(host.Snapshot().Matches) != 1 {
		t.Fatal("initial match missing")
	}
	host.Invalidate()
	host.Sync()
	if len(editor.highlights) != 1 {
		t.Fatalf("highlights after invalidation = %+v", editor.highlights)
	}
}

// Replace-all must never rewrite the hidden frontmatter: the match list is
// filtered at the body, and the replacement is applied to those ranges only.
func TestHostReplaceAllLeavesTheHiddenFrontmatterAlone(t *testing.T) {
	const block = "---\naliases: atlas\nstatus: atlas\n---\n"
	source := block + "# Body\n\natlas body\n"
	editor := &fakeEditor{source: source, bodyStart: len(block)}
	host := NewFindReplaceController(Options{Ports: Ports{Editor: editor}})
	host.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "atlas"})
	if got := host.Snapshot().Matches; len(got) != 1 {
		t.Fatalf("matches = %+v, want only the body's", got)
	}
	host.Apply(FindReplaceAction{Kind: FindReplaceReplacementChanged, Text: "x"})
	host.Apply(FindReplaceAction{Kind: FindReplaceReplaceAll})
	if editor.allCalls != 1 {
		t.Fatalf("replace-all calls = %d", editor.allCalls)
	}
	if !strings.HasPrefix(editor.source, block) {
		t.Fatalf("the frontmatter was rewritten: %q", editor.source)
	}
	if !strings.HasSuffix(editor.source, "x body\n") {
		t.Fatalf("the body was not replaced: %q", editor.source)
	}
}
