// Package keymap provides reusable toolkit-neutral key bindings for text
// sessions. Key interpretation is separate from command execution.
package keymap

import "github.com/wheregrassdreams/tarn/editor/core/text"

type Stroke struct {
	Key       string
	Modifiers text.Modifiers
}

// Bindings resolves exact key/modifier pairs to semantic text intents.
type Bindings struct{ entries map[Stroke]text.Intent }

func New() *Bindings { return &Bindings{entries: make(map[Stroke]text.Intent)} }

func (b *Bindings) Bind(stroke Stroke, intent text.Intent) {
	if b.entries == nil {
		b.entries = make(map[Stroke]text.Intent)
	}
	b.entries[stroke] = intent
}

func (b *Bindings) Unbind(stroke Stroke) { delete(b.entries, stroke) }

func (b *Bindings) Handle(event text.KeyEvent, _ text.State) (text.Intent, bool) {
	intent, ok := b.entries[Stroke{Key: event.Key, Modifiers: event.Modifiers}]
	if ok {
		return intent, true
	}
	if event.Text != "" {
		intent, ok = b.entries[Stroke{Key: event.Text, Modifiers: event.Modifiers}]
	}
	return intent, ok
}
