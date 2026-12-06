// Package dnd gives the app one vocabulary for dragging things between its
// surfaces. A source says what it carries; a zone says which kinds it takes
// and what it asks its host to do with them. Nothing here knows about notes,
// tabs or folders beyond the Kind of an item, so a new surface — a trash, a
// calendar, another window's list — joins by naming the kinds it takes and
// the intent it emits, without the sources changing.
package dnd

import "github.com/egoist/mygo/ui"

// Kind names what an item is. Sources and zones speak in kinds, so a zone
// never has to know which surface a drag started from.
type Kind uint8

const (
	// Note is a Markdown note, named by its vault-relative path.
	Note Kind = iota + 1
	// File is any other vault file, named by its vault-relative path.
	File
	// Folder is a vault directory, named by its vault-relative path.
	Folder
	// Tab is an open tab, named by its tab id.
	Tab
)

// String names the kind for logs and tests.
func (k Kind) String() string {
	switch k {
	case Note:
		return "note"
	case File:
		return "file"
	case Folder:
		return "folder"
	case Tab:
		return "tab"
	}
	return "unknown"
}

// Item is one thing a drag carries between surfaces. ID is whatever the
// surface that owns it calls it: a vault-relative path for notes, files and
// folders, a tab id for tabs.
type Item struct {
	Kind  Kind
	ID    string
	Label string
	// Tab is the tab an item is shown in, when it comes from the tab strip.
	// Only the strip reads it: the ID already names the note, so a folder can
	// move the document while the strip reorders its pill.
	Tab string
	// Count is how many things the item stands for, as a multi-row drag:
	// zero means one.
	Count int
}

// Carried is the value a drag hands to a zone: the item, and the surface it
// left. Origin lets a surface refuse its own rows (a folder cannot move into
// itself, the tab strip cannot re-open the tab it is showing).
type Carried struct {
	Item
	From string
}

// Zone is one drop area. It never performs the change itself: Drop is the
// intent the surface hands to its host, which is where a drop becomes a file
// move, a tab, or a delete.
type Zone struct {
	// Accepts lists the kinds that land here; empty takes every kind.
	Accepts []Kind
	// Refuse rejects an item the zone would otherwise take, as a folder that
	// may not move into its own subtree.
	Refuse func(Carried) bool
	// Drop receives the item once, in the frame the pointer is released.
	Drop func(Carried)
}

// Takes reports whether z would take the carried item.
func (z Zone) Takes(c Carried) bool {
	if z.Drop == nil {
		return false
	}
	if z.Refuse != nil && z.Refuse(c) {
		return false
	}
	if len(z.Accepts) == 0 {
		return true
	}
	for _, k := range z.Accepts {
		if k == c.Kind {
			return true
		}
	}
	return false
}

// Carries makes el the source of item: a press on el that moves starts a copy
// of it following the pointer, and the zone under the pointer takes the item
// when it is released. from names the surface, for zones that refuse their own
// rows.
//
// A press that becomes a drag is not a click, so a source keeps its ordinary
// OnClick for the plain press.
func Carries(el ui.Element, item Item, from string) ui.Element {
	return el.Drag(Carried{Item: item, From: from})
}

// Takes makes el a zone for the kinds z accepts, and reports whether an item
// is over it this frame, so the surface can show where it would land. A drop
// calls z.Drop once.
//
// The toolkit matches the innermost element that asks for a value, by type.
// Every zone asks for the same Carried type, so a zone nested inside another
// zone is the one that takes the drop; a zone that refuses an item must be
// the only one under the pointer, or the drop has nowhere to land. Surfaces
// therefore nest zones only where the inner one is the more specific target,
// as a folder row is inside nothing but the tree.
func Takes(el ui.Element, z Zone) (over bool) {
	if z.Drop == nil {
		return false
	}
	if c, ok := ui.Drop[Carried](el); ok && z.Takes(c) {
		z.Drop(c)
	}
	if c, ok := ui.DragOver[Carried](el); ok && z.Takes(c) {
		return true
	}
	return false
}

// Dropped reports whether el is taking a drop this frame without taking it,
// so a zone can decide where the item lands before it asks. The value is
// still there for Takes: reading it is a peek, not the drop.
//
// A surface whose preview is a promise uses this on the frame the pointer
// lets go, to keep the place it already showed instead of reading the
// release point a second time. The toolkit reports the drop to the build
// after the release, which is the same frame the strip would otherwise
// recompute the place in.
func Dropped(el ui.Element) bool {
	_, ok := ui.Drop[Carried](el)
	return ok
}

// Over peeks at the item a drag is carrying over el this frame, whether or
// not z would take it, so a surface can tell where the carry came from
// before it decides to announce itself. Reading it draws nothing; it is the
// same value Takes would hand to Drop.
func Over(el ui.Element) (Carried, bool) {
	return ui.DragOver[Carried](el)
}
