package files

import (
	"errors"

	documentapp "muse/application/document"
	"muse/document/frontmatter"
)

// SessionSource is the reconcile port: the live metadata mutator of an
// editing session that owns a note, when one does. A note no session owns is
// mutated through the store instead. The UI never chooses between the two —
// this use case does.
type SessionSource interface {
	MetadataEditor(absPath string) (documentapp.MetadataSource, bool)
}

// NoteStore is the persistence half of the reconcile: read a note's source,
// write it back. It is deliberately two methods — the mutation itself is
// frontmatter's, and the routing is the session half's.
type NoteStore interface {
	Read(path string) ([]byte, error)
	Write(path string, content []byte) error
}

// NoteProperties reconciles a note-property mutation with whatever owns the
// note. A note an editing session holds is mutated through that session's
// own source — the session's revision guards stay in charge, its autosave
// still commits. An unopened note is read, rewritten by the frontmatter's
// own rules, and stored back. Either way the caller says only "this note's
// type is now X"; the file never reaches the caller's hands.
type NoteProperties struct {
	store    NoteStore
	sessions SessionSource
}

func NewNoteProperties(store NoteStore, sessions SessionSource) *NoteProperties {
	return &NoteProperties{store: store, sessions: sessions}
}

// SetProperty writes one frontmatter property of the note at path. The error
// names the first failure; earlier notes in the same call stay written.
func (n *NoteProperties) SetProperty(root, path, key, value string) error {
	if n == nil || n.store == nil {
		return errors.New("vault note store is not configured")
	}
	root, err := absolute(root)
	if err != nil {
		return err
	}
	path, err = absolute(path)
	if err != nil {
		return err
	}
	if !withinRoot(root, path) {
		return errors.New("path is outside the vault")
	}
	if n.sessions != nil {
		if editor, ok := n.sessions.MetadataEditor(path); ok && editor != nil {
			return documentapp.NewMetadataEditor(editor).SetProperty(key, value)
		}
	}
	source, err := n.store.Read(path)
	if err != nil {
		return err
	}
	next, err := frontmatter.SetProperty(string(source), key, value, "")
	if err != nil {
		return err
	}
	return n.store.Write(path, []byte(next))
}
