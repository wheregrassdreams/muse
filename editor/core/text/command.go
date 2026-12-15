package text

import (
	"errors"
	"fmt"

	"github.com/wheregrassdreams/tarn/editor/core/text/input"
)

// KeyEvent is a toolkit-neutral input event. Text is non-empty for committed
// text input; Key names are stable logical names such as "Escape", "ArrowUp",
// or "Backspace", never platform keycodes.
// Intent is a semantic result of key interpretation. A keymap may retain
// transient prefix/mode state, but document mutations are performed by a
// Command against a Session.
type Intent struct {
	Name     string
	Text     string
	Count    int
	Register rune
	Range    Range
	HasRange bool
}

// Command is a consumer-neutral operation on a text session.
type Command interface {
	Name() string
	Execute(*Session, Intent) error
}

type CommandFunc struct {
	ID string
	Do func(*Session, Intent) error
}

func (c CommandFunc) Name() string { return c.ID }
func (c CommandFunc) Execute(s *Session, in Intent) error {
	if c.Do == nil {
		return errors.New("text: command has no implementation")
	}
	return c.Do(s, in)
}

// Commands is an explicit command registry. It has no global singleton and
// can be assembled differently by independent consumers.
type Commands struct{ byName map[string]Command }

func NewCommands() *Commands { return &Commands{byName: make(map[string]Command)} }

func (r *Commands) Register(c Command) error {
	if c == nil || c.Name() == "" {
		return errors.New("text: command must have a name")
	}
	if r.byName == nil {
		r.byName = make(map[string]Command)
	}
	if _, exists := r.byName[c.Name()]; exists {
		return fmt.Errorf("text: command %q already registered", c.Name())
	}
	r.byName[c.Name()] = c
	return nil
}

func (r *Commands) Execute(s *Session, in Intent) (bool, error) {
	c, ok := r.byName[in.Name]
	if !ok {
		return false, nil
	}
	return true, c.Execute(s, in)
}

// Keymap resolves a physical/logical key event against the current state into
// a semantic intent. It does not edit the document itself.
type Keymap interface {
	Handle(input.KeyEvent, State) (Intent, bool)
}

// ModalKeymap is a stateful Keymap such as Vim. The mode value is descriptive
// UI state; it is not a document property or part of text history.
type ModalKeymap interface {
	Keymap
	Mode() string
	Reset()
}

// Dispatch interprets an event and invokes its matching command. A keymap may
// consume a prefix without producing a command by returning an empty Intent.
func Dispatch(keymap Keymap, commands *Commands, session *Session, event input.KeyEvent) (bool, error) {
	if keymap == nil || commands == nil || session == nil {
		return false, errors.New("text: dispatch requires a keymap, commands, and session")
	}
	intent, handled := keymap.Handle(event, session.Snapshot())
	if !handled {
		return false, nil
	}
	if intent.Name == "" {
		return true, nil
	}
	did, err := commands.Execute(session, intent)
	return did, err
}
