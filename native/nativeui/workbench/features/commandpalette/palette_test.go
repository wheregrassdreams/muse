package commandpalette

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

func paletteCommands() []Command {
	return []Command{
		{ID: DocumentSave, Name: "Save Note", Hint: "⌘S"},
		{ID: DocumentNew, Name: "New Document", Hint: "⌘N"},
	}
}

func TestPaletteRunsTheChosenCommandAndCloses(t *testing.T) {
	host := NewHost()
	var ran []CommandID
	host.Open(paletteCommands())
	tester := ui.NewTester(func(c *ui.Context) {
		host.Render(c, func(id CommandID) { ran = append(ran, id) })
	}, 800, 600)
	tester.Frame()
	tester.Type("save")
	tester.Frame()
	if !tester.HasText("Save Note") {
		t.Fatalf("filtered palette shows %q, want Save Note", tester.Texts())
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if !reflect.DeepEqual(ran, []CommandID{DocumentSave}) {
		t.Fatalf("ran %v, want only Save Note", ran)
	}
	if host.IsOpen() {
		t.Fatal("the palette stayed open after choosing a command")
	}
}

func TestEscapeClosesWithoutRunningAndTheNextOpenStartsEmpty(t *testing.T) {
	host := NewHost()
	var ran []CommandID
	host.Open(paletteCommands())
	tester := ui.NewTester(func(c *ui.Context) {
		host.Render(c, func(id CommandID) { ran = append(ran, id) })
	}, 800, 600)
	tester.Frame()
	tester.Type("new")
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if host.IsOpen() {
		t.Fatal("Escape did not close the palette")
	}
	if len(ran) != 0 {
		t.Fatalf("Escape ran %v, want nothing", ran)
	}
	// The palette clears its query on the frame after it closes.
	tester.Frame()
	host.Open(paletteCommands())
	tester.Frame()
	if !tester.HasText("Save Note") || !tester.HasText("New Document") {
		t.Fatalf("reopened palette shows %q, want every command", tester.Texts())
	}
}

func TestHostOpenSetCommandsAndClose(t *testing.T) {
	host := NewHost()
	if host.IsOpen() {
		t.Fatal("a new host is open")
	}
	host.Open(paletteCommands())
	if !host.IsOpen() {
		t.Fatal("Open did not open the host")
	}
	host.SetCommands([]Command{{ID: DocumentNew, Name: "New Document"}})
	if !host.IsOpen() {
		t.Fatal("SetCommands closed the host")
	}
	host.Close()
	if host.IsOpen() {
		t.Fatal("Close left the host open")
	}
}

func TestShortcutOfReadsCatalogHints(t *testing.T) {
	for _, tc := range []struct {
		hint string
		want command.Shortcut
	}{
		{"⌘S", command.Shortcut{Mods: ui.Cmd, Key: ui.KeyS}},
		{"⇧⌘S", command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyS}},
		{"⇧⌘F", command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyF}},
		{"⌥⌘1", command.Shortcut{Mods: ui.Cmd | ui.Alt, Key: ui.Key1}},
		{"", command.Shortcut{}},
		{"⌘?", command.Shortcut{}},
	} {
		if got := shortcutOf(tc.hint); got != tc.want {
			t.Errorf("shortcutOf(%q) = %+v, want %+v", tc.hint, got, tc.want)
		}
	}
}
