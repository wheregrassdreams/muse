package search

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/i18n"
)

// The retained view is made once: the query signal shows the list, a click
// opens the row's match through the host, and nothing reads or writes a
// signal outside a binding.
func TestRenderShowsMatchesAndOpensTheClickedOne(t *testing.T) {
	editor := &fakeEditor{source: "cat and cat"}
	host := NewFindReplaceController(Options{Ports: Ports{Editor: editor}})
	host.Apply(FindReplaceAction{Kind: FindReplaceQueryChanged, Query: "cat"})
	tester := ui.NewTester(func() { host.Render() }, 400, 300)
	tester.Frame()
	if !tester.HasText("cat") {
		t.Fatalf("the match rows did not show: %v", tester.Texts())
	}
	if err := tester.Click("cat"); err != nil {
		t.Fatal(err)
	}
	if editor.navigated != [2]int{0, 3} || editor.focused != 1 {
		t.Fatalf("navigation = %v, focus = %d", editor.navigated, editor.focused)
	}
	checkRetainedView(t, tester)
}

// A typed query is copied into the feature state once and reported as the
// typed action, whose dispatch syncs the matches and the editor highlights.
func TestRenderQueryFieldDrivesTheMatchList(t *testing.T) {
	editor := &fakeEditor{source: "cat and cat"}
	host := NewFindReplaceController(Options{Ports: Ports{Editor: editor}})
	tester := ui.NewTester(func() { host.Render() }, 400, 300)
	tester.Frame()
	if !tester.HasText(i18n.DocumentFindHint()) {
		t.Fatalf("the empty query hint did not show: %v", tester.Texts())
	}
	if err := tester.Focus(i18n.DocumentFind()); err != nil {
		t.Fatal(err)
	}
	tester.Type("cat")
	if got := host.Snapshot().Query; got != "cat" {
		t.Fatalf("query = %q, want %q", got, "cat")
	}
	if got := len(host.Snapshot().Matches); got != 2 {
		t.Fatalf("matches = %d, want 2", got)
	}
	if len(editor.highlights) != 2 {
		t.Fatalf("highlights = %+v, want 2", editor.highlights)
	}
	checkRetainedView(t, tester)
}

func checkRetainedView(t *testing.T, tester *ui.Tester) {
	t.Helper()
	if got := tester.Untracked(); len(got) != 0 {
		t.Fatalf("untracked reads: %v", got)
	}
	if got := tester.OwnedWrites(); len(got) != 0 {
		t.Fatalf("writes outside handlers: %v", got)
	}
	if got := tester.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects: %v", got)
	}
}
