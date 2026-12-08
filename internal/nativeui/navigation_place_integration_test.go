package nativeui

import (
	"strings"
	"testing"

	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
)

func TestHistoryRestoresSelectionNotCollapsed(t *testing.T) {
	source := longNoteSource(120)
	a, tt, noteLong := runtimeFixtureWithNotes(t, map[string]string{"note.md": source, "B.md": longNoteSource(60)})
	noteB := siblingNote(t, noteLong, "B.md")
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	placeEditor(t, a, tt, a.noteEditor, 50, 300)

	selection := a.noteEditor().NavigationCommands()
	selection.Select(80, 180)
	tt.Frame()
	want := selection.SelectionRange()

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	waitEditorPlace(t, tt, a.noteEditor, noteLong, func(place noteeditor.Place) bool {
		return place.Selection.Start == want.Start && place.Selection.End == want.End
	})
	got := a.noteEditor().NavigationCommands().SelectionRange()
	if got.Start != want.Start || got.End != want.End {
		t.Fatalf("selection restored as %+v, want %+v", got, want)
	}
	if got.Start == got.End {
		t.Fatal("the selection came back collapsed")
	}
}

func TestHistoryRestoresVisualSelectionAndMode(t *testing.T) {
	source := longNoteSource(80)
	a, tt, noteLong := runtimeFixtureWithNotes(t, map[string]string{"note.md": source, "B.md": longNoteSource(60)})
	noteB := siblingNote(t, noteLong, "B.md")
	a.setEditorKeymap("vim")
	tt.Frame()
	placeEditor(t, a, tt, a.noteEditor, 50, 300)
	a.noteEditor().FocusCommands().Focus()
	focus := a.noteEditor().NavigationCommands()
	focus.Select(60, 60)
	tt.Frame()
	tt.Type("v")
	tt.Frame()
	tt.Type("llll")
	tt.Frame()
	if label := a.noteEditor().ModalCommands().ModeLabel(); !strings.Contains(strings.ToLower(label), "visual") {
		t.Fatalf("fixture is not in visual mode: %q", label)
	}
	want := a.noteEditor().NavigationCommands().SelectionRange()
	if want.Start == want.End {
		t.Fatal("visual fixture has no selection")
	}

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteLong })
	waitEditorPlace(t, tt, a.noteEditor, noteLong, func(place noteeditor.Place) bool {
		return place.Mode == "visual" && place.Selection.Start == want.Start && place.Selection.End == want.End
	})
	if label := a.noteEditor().ModalCommands().ModeLabel(); !strings.Contains(strings.ToLower(label), "visual") {
		t.Fatalf("visual mode did not come back: %q", label)
	}
	if got := a.noteEditor().NavigationCommands().SelectionRange(); got.Start != want.Start || got.End != want.End {
		t.Fatalf("visual selection = %+v, want %+v", got, want)
	}
}

func TestHistoryRestoresHorizontalScrollAndFolds(t *testing.T) {
	source := "# Title\n\n```go\n" + strings.Repeat("wide ", 90) + "\n```\n\n" +
		"## Fold\n\nhidden paragraph\n\n### Deep\n\ndeep paragraph\n\n" +
		longNoteSource(40)
	a, tt, note := runtimeFixtureWithNotes(t, map[string]string{"note.md": source, "B.md": longNoteSource(60)})
	noteB := siblingNote(t, note, "B.md")
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	a.noteEditor().ModalCommands().SetKeymap("vim")
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()

	fold := strings.Index(source, "## Fold")
	commands := a.noteEditor().NavigationCommands()
	commands.Select(fold, fold)
	tt.Frame()
	tt.Type("z")
	tt.Frame()
	tt.Type("c")
	tt.Frame()
	if folds := editorPlace(t, a).Folds; len(folds) == 0 {
		t.Fatalf("vim zc did not fold a section: %+v", a.noteEditor().Snapshot())
	}

	code := strings.Index(source, "wide ")
	x, y, ok := commands.WindowPoint(code)
	if !ok {
		t.Fatal("the code block has no place in the window")
	}
	tt.Scroll(x, y, 70, 0)
	tt.Frame()
	want := editorPlace(t, a)
	if len(want.Horizontal) == 0 || want.Horizontal[0].X <= 0 {
		t.Fatalf("horizontal scroll was not captured: %+v", want.Horizontal)
	}

	a.openNoteInTab(noteB)
	waitDocument(t, tt, func() bool { return a.documentPath() == noteB })
	a.navigateDocumentHistory(-1)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	waitEditorPlace(t, tt, a.noteEditor, note, func(place noteeditor.Place) bool {
		return len(place.Folds) == len(want.Folds) && len(place.Horizontal) == len(want.Horizontal)
	})
	got := editorPlace(t, a)
	if len(got.Folds) != 1 || got.Folds[0].Start != want.Folds[0].Start {
		t.Fatalf("restored folds = %+v, want %+v", got.Folds, want.Folds)
	}
	if len(got.Horizontal) != 1 || got.Horizontal[0].Offset != want.Horizontal[0].Offset || got.Horizontal[0].X != want.Horizontal[0].X {
		t.Fatalf("restored horizontal = %+v, want %+v", got.Horizontal, want.Horizontal)
	}
}
