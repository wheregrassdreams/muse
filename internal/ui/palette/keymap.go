package palette

import "github.com/egoist/mygo/ui"

// Verb is one action the shared palette keys resolve to. The command palette
// and Quick Open bind different keys to the same verbs, so the dispatch shape
// stays one.
type Verb uint8

const (
	VerbNone Verb = iota
	VerbUp
	VerbDown
	VerbConfirm
	VerbDismiss
)

// Step is the row delta of a movement verb; the other verbs move no rows.
func (v Verb) Step() int {
	switch v {
	case VerbUp:
		return -1
	case VerbDown:
		return 1
	}
	return 0
}

// Binding is one key and the modifiers it needs. The zero Binding is unbound.
type Binding struct {
	Mods ui.Modifiers
	Key  ui.Key
}

// Keymap is one surface's bindings for the shared verbs: the keys that move
// its list, the key that confirms and the key that dismisses. A surface
// supplies only its own bindings; the verbs and dispatch are shared.
type Keymap struct {
	Up      Binding
	Down    Binding
	Confirm Binding
	Dismiss Binding
}

// Resolve reports the verb bound to key pressed with mods, or VerbNone.
func (k Keymap) Resolve(mods ui.Modifiers, key ui.Key) Verb {
	if key == ui.KeyUnknown {
		return VerbNone
	}
	switch (Binding{Mods: mods, Key: key}) {
	case k.Up:
		return VerbUp
	case k.Down:
		return VerbDown
	case k.Confirm:
		return VerbConfirm
	case k.Dismiss:
		return VerbDismiss
	}
	return VerbNone
}

// ResolveText reports the verb bound to a key seen by the input.
func (k Keymap) ResolveText(key ui.TextKey) Verb { return k.Resolve(key.Mods, key.Key) }

// Bind installs the named verbs as window shortcuts, routing each to dispatch.
// A surface names only the verbs it reads outside its input: Confirm is
// normally left out because the input's submit owns Enter, and Quick Open
// reads its navigation through ResolveText instead.
func (k Keymap) Bind(dispatch func(Verb), verbs ...Verb) {
	if dispatch == nil {
		return
	}
	for _, verb := range verbs {
		var binding Binding
		switch verb {
		case VerbUp:
			binding = k.Up
		case VerbDown:
			binding = k.Down
		case VerbConfirm:
			binding = k.Confirm
		case VerbDismiss:
			binding = k.Dismiss
		default:
			continue
		}
		if binding.Key == ui.KeyUnknown {
			continue
		}
		ui.Shortcut(binding.Mods, binding.Key, func() { dispatch(verb) })
	}
}
