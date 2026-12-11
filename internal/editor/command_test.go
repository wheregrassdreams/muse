package editor

import (
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
	mygoinputadapter "github.com/wheregrassdreams/tarn/internal/editor/inputadapter"
	editormenu "github.com/wheregrassdreams/tarn/internal/editor/menu"
	"testing"
)

func TestCommandSpecsAreUniqueAndRunnable(t *testing.T) {
	seen := map[commandID]bool{}
	for _, spec := range commandSpecs {
		if seen[spec.id] {
			t.Fatalf("command %d is registered twice", spec.id)
		}
		seen[spec.id] = true
		if spec.run == nil {
			t.Fatalf("command %d has no run function", spec.id)
		}
	}
	seenMenu := map[editormenu.ID]bool{}
	for _, group := range [][]editormenu.Item{editormenu.Clipboard(), editormenu.Format(), editormenu.Paragraph()} {
		for _, item := range group {
			if item.Separator {
				continue
			}
			if item.Label == nil {
				t.Fatalf("menu item %q has no label", item.ID)
			}
			if seenMenu[item.ID] {
				t.Fatalf("menu item %q appears twice", item.ID)
			}
			seenMenu[item.ID] = true
			if _, ok := menuCommands[item.ID]; !ok {
				t.Fatalf("menu item %q has no editor command", item.ID)
			}
		}
	}
}

func TestNativeCommandTableCoversTheToolkitContract(t *testing.T) {
	want := []string{
		"copy", "cut", "paste", "pasteAndMatchStyle", "selectAll",
		"undo", "redo", "delete", "bold", "italic", "underline", "strikethrough",
	}
	for _, name := range want {
		id, ok := nativeCommands[name]
		if !ok {
			t.Fatalf("native command %q is missing", name)
		}
		if _, ok := commandSpecFor(id); !ok {
			t.Fatalf("native command %q maps to unregistered command %d", name, id)
		}
	}
	if len(nativeCommands) != len(want) {
		t.Fatalf("native command table has %d entries, want %d", len(nativeCommands), len(want))
	}
}

func TestEveryToolkitShortcutHasAHandler(t *testing.T) {
	all := []mygoinputadapter.ShortcutCommand{
		mygoinputadapter.ShortcutToggleTask, mygoinputadapter.ShortcutInsertCodeBlock,
		mygoinputadapter.ShortcutInsertTable, mygoinputadapter.ShortcutToggleStrike,
		mygoinputadapter.ShortcutUndo, mygoinputadapter.ShortcutRedo,
		mygoinputadapter.ShortcutSelectAll, mygoinputadapter.ShortcutCopy,
		mygoinputadapter.ShortcutCut, mygoinputadapter.ShortcutPaste,
		mygoinputadapter.ShortcutToggleBold, mygoinputadapter.ShortcutToggleItalic,
		mygoinputadapter.ShortcutToggleUnderline, mygoinputadapter.ShortcutToggleCode,
		mygoinputadapter.ShortcutToggleHighlight, mygoinputadapter.ShortcutInsertLink,
		mygoinputadapter.ShortcutSelectWord, mygoinputadapter.ShortcutSetHeading,
		mygoinputadapter.ShortcutShiftHeadingUp, mygoinputadapter.ShortcutShiftHeadingDown,
		mygoinputadapter.ShortcutToggleQuote, mygoinputadapter.ShortcutToggleOrderedList,
		mygoinputadapter.ShortcutToggleUnorderedList, mygoinputadapter.ShortcutInsertMathBlock,
		mygoinputadapter.ShortcutInsertTableRow,
	}
	for _, command := range all {
		if _, ok := shortcutHandlers[command]; !ok {
			t.Fatalf("shortcut %d has no handler", command)
		}
	}
	if _, ok := shortcutHandlers[mygoinputadapter.ShortcutNone]; ok {
		t.Fatal("ShortcutNone must not be a command")
	}
}

func TestClipboardCommandsFollowTheSelection(t *testing.T) {
	e := New("abc\n", Options{})
	if e.commandEnabled(commandCopy) || e.commandEnabled(commandCut) {
		t.Fatal("copy/cut must be disabled without a selection")
	}
	if !e.commandEnabled(commandPaste) || !e.commandEnabled(commandPastePlain) {
		t.Fatal("paste must stay available without a selection")
	}
	e.setSessionSelection(0, 2)
	if !e.commandEnabled(commandCopy) || !e.commandEnabled(commandCut) {
		t.Fatal("copy/cut must enable with a selection")
	}
}

// takeChanges returns the change records queued since the last call. Session
// is the only writer: every editor mutation must arrive here as one
// revision-tagged record, which is also the seam a CRDT update log would
// subscribe to.
func takeChanges(e *Editor) []editormodel.Change {
	e.changeMu.Lock()
	defer e.changeMu.Unlock()
	changes := e.pendingChanges
	e.pendingChanges = nil
	return changes
}

func TestEveryEditorEditIsOneRevisionTaggedChange(t *testing.T) {
	e := New("alpha\n", Options{})
	takeChanges(e)

	before := e.Session.Revision()
	e.Replace(0, 5, "beta")

	changes := takeChanges(e)
	if len(changes) != 1 {
		t.Fatalf("Replace emitted %d changes, want 1", len(changes))
	}
	change := changes[0]
	if change.Kind != editormodel.ChangeEdit {
		t.Fatalf("Replace change kind = %v, want edit", change.Kind)
	}
	if change.BeforeRevision != before || change.Revision != before+1 {
		t.Fatalf("Replace revision %d->%d, want %d->%d", change.BeforeRevision, change.Revision, before, before+1)
	}
	if len(change.Edits) == 0 {
		t.Fatal("Replace change carries no text edits")
	}
	if e.Source() != "beta\n" {
		t.Fatalf("source after Replace = %q", e.Source())
	}

	result, err := e.Session.Undo()
	if err != nil || !result.Changed {
		t.Fatalf("Undo = %+v, %v", result, err)
	}
	undo := takeChanges(e)
	if len(undo) != 1 || undo[0].Kind != editormodel.ChangeUndo {
		t.Fatalf("Undo emitted %+v, want one undo change", undo)
	}
	if e.Source() != "alpha\n" {
		t.Fatalf("source after Undo = %q", e.Source())
	}
}

func TestSelectionOnlyMutationIsNotAContentChange(t *testing.T) {
	e := New("alpha\n", Options{})
	takeChanges(e)
	before := e.Session.Revision()

	e.setSessionSelection(1, 3)
	changes := takeChanges(e)
	if len(changes) != 1 || changes[0].Kind != editormodel.ChangeSelection {
		t.Fatalf("selection emitted %+v, want one selection change", changes)
	}
	if e.Session.Revision() != before {
		t.Fatalf("selection changed content revision %d -> %d", before, e.Session.Revision())
	}
}
