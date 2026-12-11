package editor

import "testing"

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
