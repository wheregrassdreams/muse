package editor

import (
	"testing"

	mygoinputadapter "github.com/wheregrassdreams/tarn/internal/editor/inputadapter"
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
	for _, id := range formatCommands {
		spec, ok := commandSpecFor(id)
		if !ok {
			t.Fatalf("format command %d is not registered", id)
		}
		if spec.label == nil || !spec.hasShortcut {
			t.Fatalf("format command %d has no label or accelerator", id)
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
