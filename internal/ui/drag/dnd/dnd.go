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
//
// Every item is a reference. ID is the thing it points at (the referent —
// for a note, the file in the vault); the rest of the item is the reference's
// own form: a file row, an overview card, a tab, a search hit are all the
// same note carried in different shapes. Actions split along that line into
// referent actions (trash, archive, retype, move, rename — defined once on
// the path, whatever form launched them) and reference actions (close a tab,
// unpin — they act on the form only). The full model, its test for what
// counts as a reference and the rules that follow from it live in
// docs/drag-and-drop.md ("References and referents").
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

// Source families name the family of surface a drag left. A family is one
// reference form a note or file can appear in; the strings below are what
// sources pass to Carries and zones list in Zone.SourceFamilies.
const (
	// FromTree is the sidebar's tree: a folder row, the place things land.
	FromTree = "tree"
	// FromOverview is a card on the vault's overview.
	FromOverview = "overview"
	// FromTabs is the tab strip: a tab is the reference's own form.
	FromTabs = "tabs"
	// FromSearch is a hit in a search's results, a projection of its query.
	FromSearch = "search"
)

// Carried is the value a drag hands to a zone: the item, and the surface it
// left. Origin lets a surface refuse its own rows (a folder cannot move into
// itself, the tab strip cannot re-open the tab it is showing); SourceFamilies
// reads it to judge which reference form a drop point accepts.
type Carried struct {
	Item
	// From is the source surface family, one of the From* constants.
	From string
}

// Zone is one drop area. It never performs the change itself: Drop is the
// intent the surface hands to its host, which is where a drop becomes a file
// move, a tab, or a delete.
type Zone struct {
	// Accepts lists the kinds that land here; empty takes every kind.
	Accepts []Kind
	// SourceFamilies lists the reference forms a zone takes, by the family
	// the drag left ("tree", "overview", "tabs", "search"); empty takes
	// every form. This is the mechanism behind the reference model's rule 2:
	// a destructive referent action (trash) declares the families it trusts —
	// its primary references, whose whole purpose is showing the referent
	// itself — and a secondary reference (a tab, a search hit) dragged onto
	// it is refused rather than reinterpreted. See docs/drag-and-drop.md,
	// "References and referents".
	SourceFamilies []string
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
	if !takesFamily(z.SourceFamilies, c.From) {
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

// takesFamily reports whether from is one of the families a zone names; no
// families named means every family.
func takesFamily(families []string, from string) bool {
	if len(families) == 0 {
		return true
	}
	for _, f := range families {
		if f == from {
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
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	if c, ok := ui.Drop[Carried](el); ok && z.Takes(c) {
		z.Drop(c)
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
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
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	_, ok := ui.Drop[Carried](el)
	return ok
}

// Over peeks at the item a drag is carrying over el this frame, whether or
// not z would take it, so a surface can tell where the carry came from
// before it decides to announce itself. Reading it draws nothing; it is the
// same value Takes would hand to Drop.
func Over(el ui.Element) (Carried, bool) {
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	return ui.DragOver[Carried](el)
}
