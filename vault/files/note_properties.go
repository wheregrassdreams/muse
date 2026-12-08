package files

import (
	"errors"
	"fmt"

	documentapp "github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

// SessionSource is the reconcile port: the live metadata mutators of editing
// sessions that own a note, when any do. An empty answer means no session
// holds the note; more than one means the ownership itself is ambiguous and
// the caller is refused rather than silently picking a winner. A note no
// session owns is mutated through the store instead. The UI never chooses
// between the two — this use case does.
type SessionSource interface {
	MetadataEditors(absPath string) []documentapp.MetadataSource
}

// NoteStore is the persistence half of the reconcile: read a note's source,
// write it back. It is deliberately two methods — the mutation itself is
// frontmatter's, and the routing is the session half's.
type NoteStore interface {
	Read(path string) ([]byte, error)
	Write(path string, content []byte) error
}

// NoteProperties reconciles a note-property mutation with whatever owns the
// note. A note an editing session holds is mutated through that session's own
// source — the session's revision guards stay in charge, its autosave still
// commits, and the edit rides the editor's undo stack. An unopened note is
// read, rewritten by the frontmatter's own rules, and stored back.
//
// Two entry points keep that honest. The path entry resolves ownership by
// path and refuses to guess: an ambiguous or unresolvable note errors instead
// of silently writing the file behind a session. The pinned entry takes the
// session's source itself and is for callers that already know which session
// owns the note — the property panel editing the document it sits beside.
type NoteProperties struct {
	store    NoteStore
	sessions SessionSource
}

func NewNoteProperties(store NoteStore, sessions SessionSource) *NoteProperties {
	return &NoteProperties{store: store, sessions: sessions}
}

// SetProperty writes one frontmatter property of the note at path. The path
// must sit inside the vault; if exactly one editing session holds the note
// the mutation goes through that session (never the file behind its back),
// if none does it goes through the store, and if ownership is ambiguous the
// call errors rather than picking a session. The error names the first
// failure; earlier notes in the same call stay written.
func (n *NoteProperties) SetProperty(root, path, key, value string) error {
	return n.mutateByPath(root, path, func(editor *documentapp.MetadataEditor) error {
		return editor.SetProperty(key, value)
	}, func(source string) (string, error) {
		return frontmatter.SetProperty(source, key, value, "")
	})
}

// AddProperty adds one frontmatter property of the note at path, authoring
// the value in the shape kind selects. Routing follows SetProperty.
func (n *NoteProperties) AddProperty(root, path, key, value string, kind documentapp.PropertyValueKind) error {
	kindName, err := documentapp.PropertyKindName(kind)
	if err != nil {
		return err
	}
	return n.mutateByPath(root, path, func(editor *documentapp.MetadataEditor) error {
		return editor.AddProperty(key, value, kind)
	}, func(source string) (string, error) {
		return frontmatter.SetProperty(source, key, value, kindName)
	})
}

// DeleteProperty removes one frontmatter property of the note at path.
// Routing follows SetProperty.
func (n *NoteProperties) DeleteProperty(root, path, key string) error {
	return n.mutateByPath(root, path, func(editor *documentapp.MetadataEditor) error {
		return editor.DeleteProperty(key)
	}, func(source string) (string, error) {
		return frontmatter.DeleteProperty(source, key)
	})
}

// SetPropertyIn pins the mutation to the session that owns the note: the
// caller asserts this session is the note's live editor, so the change must
// ride the session's transaction — its revision guards, its autosave, its
// undo stack — and never the file on disk. Store routing belongs to the path
// entry alone. A call without a live session is refused, not rerouted.
func (n *NoteProperties) SetPropertyIn(session documentapp.MetadataSource, key, value string) error {
	if session == nil {
		return documentapp.ErrMetadataSourceUnavailable
	}
	return documentapp.NewMetadataEditor(session).SetProperty(key, value)
}

// AddPropertyIn adds one property through the pinned session, authoring the
// value in the shape kind selects.
func (n *NoteProperties) AddPropertyIn(session documentapp.MetadataSource, key, value string, kind documentapp.PropertyValueKind) error {
	if session == nil {
		return documentapp.ErrMetadataSourceUnavailable
	}
	return documentapp.NewMetadataEditor(session).AddProperty(key, value, kind)
}

// DeletePropertyIn removes one property through the pinned session.
func (n *NoteProperties) DeletePropertyIn(session documentapp.MetadataSource, key string) error {
	if session == nil {
		return documentapp.ErrMetadataSourceUnavailable
	}
	return documentapp.NewMetadataEditor(session).DeleteProperty(key)
}

// mutateByPath resolves ownership for the path entry, then applies one
// mutation through whichever route owns the note. A missing session falls to
// the store only when the path is plainly unowned; ambiguity is an error.
func (n *NoteProperties) mutateByPath(root, path string, viaSession func(*documentapp.MetadataEditor) error, viaStore func(string) (string, error)) error {
	if n == nil {
		return errors.New("vault note store is not configured")
	}
	editor, owned, err := n.resolve(root, path)
	if err != nil {
		return err
	}
	if owned {
		return viaSession(documentapp.NewMetadataEditor(editor))
	}
	source, err := n.store.Read(path)
	if err != nil {
		return err
	}
	next, err := viaStore(string(source))
	if err != nil {
		return err
	}
	return n.store.Write(path, []byte(next))
}

// resolve answers who owns the note at path: one session, or the store. A
// note held by more than one session is refused — writing any one of them and
// not the others would leave the vault disagreeing with itself.
func (n *NoteProperties) resolve(root, path string) (documentapp.MetadataSource, bool, error) {
	root, err := absolute(root)
	if err != nil {
		return nil, false, err
	}
	path, err = absolute(path)
	if err != nil {
		return nil, false, err
	}
	if !withinRoot(root, path) {
		return nil, false, errors.New("path is outside the vault")
	}
	var owners []documentapp.MetadataSource
	if n.sessions != nil {
		for _, owner := range n.sessions.MetadataEditors(path) {
			if owner != nil {
				owners = append(owners, owner)
			}
		}
	}
	switch len(owners) {
	case 0:
		if n.store == nil {
			return nil, false, errors.New("vault note store is not configured")
		}
		return nil, false, nil
	case 1:
		return owners[0], true, nil
	default:
		return nil, false, fmt.Errorf("note is held by more than one editing session: %s", path)
	}
}
