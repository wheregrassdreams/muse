package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestKeymapResolvesEachSurfacesBindings(t *testing.T) {
	arrows := Keymap{
		Up:      Binding{Key: ui.KeyUp},
		Down:    Binding{Key: ui.KeyDown},
		Confirm: Binding{Key: ui.KeyEnter},
		Dismiss: Binding{Key: ui.KeyEscape},
	}
	control := Keymap{
		Up:      Binding{Mods: ui.Ctrl, Key: ui.KeyP},
		Down:    Binding{Mods: ui.Ctrl, Key: ui.KeyN},
		Confirm: Binding{Key: ui.KeyEnter},
		Dismiss: Binding{Key: ui.KeyEscape},
	}

	for _, test := range []struct {
		name   string
		keymap Keymap
		mods   ui.Modifiers
		key    ui.Key
		want   Verb
	}{
		{"arrow up", arrows, 0, ui.KeyUp, VerbUp},
		{"arrow down", arrows, 0, ui.KeyDown, VerbDown},
		{"arrow enter", arrows, 0, ui.KeyEnter, VerbConfirm},
		{"arrow escape", arrows, 0, ui.KeyEscape, VerbDismiss},
		{"arrow map has no ctrl-n", arrows, ui.Ctrl, ui.KeyN, VerbNone},
		{"arrow map has no ctrl-p", arrows, ui.Ctrl, ui.KeyP, VerbNone},
		{"control up is ctrl-p", control, ui.Ctrl, ui.KeyP, VerbUp},
		{"control down is ctrl-n", control, ui.Ctrl, ui.KeyN, VerbDown},
		{"control map has no arrows", control, 0, ui.KeyDown, VerbNone},
		{"control map has no shift", control, ui.Ctrl | ui.Shift, ui.KeyN, VerbNone},
		{"unknown key", arrows, 0, ui.KeyUnknown, VerbNone},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.keymap.Resolve(test.mods, test.key); got != test.want {
				t.Fatalf("resolve(%v,%v) = %v, want %v", test.mods, test.key, got, test.want)
			}
		})
	}

	if got := control.ResolveText(ui.TextKey{Mods: ui.Ctrl, Key: ui.KeyN}); got != VerbDown {
		t.Fatalf("ctrl-n text resolve = %v, want down", got)
	}
	if got := arrows.ResolveText(ui.TextKey{Mods: ui.Ctrl, Key: ui.KeyN}); got != VerbNone {
		t.Fatalf("arrow map text resolve = %v, want none", got)
	}
}

func TestVerbStepIsOnlyMovement(t *testing.T) {
	for verb, want := range map[Verb]int{
		VerbNone: 0, VerbUp: -1, VerbDown: 1, VerbConfirm: 0, VerbDismiss: 0,
	} {
		if got := verb.Step(); got != want {
			t.Fatalf("verb %v step = %d, want %d", verb, got, want)
		}
	}
}

func TestBindInstallsOnlyTheNamedVerbs(t *testing.T) {
	var got []Verb
	tester := ui.NewTester(func() {
		keymap := Keymap{
			Up:      Binding{Key: ui.KeyUp},
			Down:    Binding{Key: ui.KeyDown},
			Confirm: Binding{Key: ui.KeyEnter},
			Dismiss: Binding{Key: ui.KeyEscape},
		}
		keymap.Bind(func(verb Verb) { got = append(got, verb) }, VerbUp, VerbDismiss)
	}, 400, 300)
	tester.Frame()

	tester.Key(0, ui.KeyDown)
	if len(got) != 0 {
		t.Fatalf("unbound down dispatched %v", got)
	}
	tester.Key(0, ui.KeyEnter)
	if len(got) != 0 {
		t.Fatalf("unbound enter dispatched %v", got)
	}
	tester.Key(0, ui.KeyUp)
	tester.Key(0, ui.KeyEscape)
	if len(got) != 2 || got[0] != VerbUp || got[1] != VerbDismiss {
		t.Fatalf("bound verbs = %v, want up then dismiss", got)
	}
}
