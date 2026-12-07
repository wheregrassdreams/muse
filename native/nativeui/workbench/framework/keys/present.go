package keys

import "github.com/egoist/mygo/ui"

// Hint returns the platform-correct display string for a binding, or "" for
// an unknown ID. An unknown ID is recorded: Missing makes a test fail, while
// the runtime renders nothing rather than a stale literal.
func Hint(id ID) string {
	return HintOn(id, Current().Platform())
}

// HintOn returns the display string for an explicit platform. Tests use it to
// check both projections without changing runtime.GOOS.
func HintOn(id ID, platform Platform) string {
	reg := Current()
	b, ok := reg.Binding(id)
	if !ok {
		reg.noteMissing(id)
		return ""
	}
	chord, ok := b.DisplayChord(platform)
	if !ok {
		return ""
	}
	return chord.Display(platform)
}

// Tooltip appends a binding's hint to a label: "Save · ⌘S". An unknown ID or a
// binding with no visible chord returns the label alone, never a dangling
// separator.
func Tooltip(label string, id ID) string {
	hint := Hint(id)
	if hint == "" {
		return label
	}
	if label == "" {
		return hint
	}
	return label + " · " + hint
}

// MenuAccelerator returns the toolkit accelerator for a native menu item, or
// "" when the binding must not take an OS-level key. Editor-owned bindings are
// display-only: giving one a native accelerator would move execution from the
// editor to the menu.
func MenuAccelerator(id ID) string {
	reg := Current()
	b, ok := reg.Binding(id)
	if !ok {
		reg.noteMissing(id)
		return ""
	}
	if b.Owner != OwnerExecutor || !b.Menu.ShowAccelerator {
		return ""
	}
	chord, ok := b.DisplayChord(reg.Platform())
	if !ok {
		return ""
	}
	return chord.Accelerator()
}

// UIChord returns the chord in toolkit form for in-app menus, whose
// MenuItem.Shortcut only writes display text and registers no key.
func UIChord(id ID) (ui.Modifiers, ui.Key, bool) {
	reg := Current()
	b, ok := reg.Binding(id)
	if !ok {
		reg.noteMissing(id)
		return 0, ui.KeyUnknown, false
	}
	chord, ok := b.DisplayChord(reg.Platform())
	if !ok {
		return 0, ui.KeyUnknown, false
	}
	mods, key := chord.UI()
	return mods, key, true
}

// AcceleratorFor finds the binding a menu accelerator came from. It is the
// menu invariant's reverse lookup: every non-empty menu accelerator must
// resolve to a binding, and back to the same string.
func AcceleratorFor(accelerator string) (ID, bool) {
	if accelerator == "" {
		return "", false
	}
	reg := Current()
	for _, b := range reg.Bindings() {
		if b.Owner != OwnerExecutor || !b.Menu.ShowAccelerator {
			continue
		}
		chord, ok := b.DisplayChord(reg.Platform())
		if !ok {
			continue
		}
		if chord.Accelerator() == accelerator {
			return b.ID, true
		}
	}
	return "", false
}

// DisplayID returns the label a binding presents, falling back to its ID. It
// keeps a cheat sheet honest when a binding has no localized name yet.
func DisplayID(id ID) string {
	reg := Current()
	b, ok := reg.Binding(id)
	if !ok {
		reg.noteMissing(id)
		return ""
	}
	if b.Label != nil {
		if label := b.Label(); label != "" {
			return label
		}
	}
	return string(b.ID)
}
