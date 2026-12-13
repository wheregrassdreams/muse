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
	// may not move into its own subtree. Refuse runs before the pointer's
	// place inside the element is known, so it holds only judgments that do
	// not depend on where in the element the hand is; a band that decides
	// its target from the release point belongs in DropAt, not here.
	Refuse func(Carried) bool
	// Drop receives the item once, in the frame the pointer is released.
	Drop func(Carried)
	// DropAt receives the item and where the pointer was released, for a
	// zone whose target depends on the point inside it — a tree row whose
	// middle means "into this folder" and whose edges mean "beside it".
	// Drop and DropAt are alternatives; DropAt is called when both are set.
	DropAt func(Carried, ui.Point)
}

// Takes reports whether z would take the carried item.
func (z Zone) Takes(c Carried) bool {
	if z.Drop == nil && z.DropAt == nil {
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

// Takes makes el a zone for the kinds z accepts, and returns whether an item
// the zone takes is over it, so the surface can show where it would land. A
// drop calls z.Drop once.
//
// The returned signal follows the drag as it moves: read it in a binding, a
// Show, or a style attribute. A view runs once in 1.0, so the boolean a
// pre-1.0 Takes returned is no longer read afresh on every frame.
//
// The toolkit matches the innermost element that asks for a value, by type.
// Every zone asks for the same Carried type, so a zone nested inside another
// zone is the one that takes the drop; a zone that refuses an item must be
// the only one under the pointer, or the drop has nowhere to land. Surfaces
// therefore nest zones only where the inner one is the more specific target,
// as a folder row is inside nothing but the tree.
func Takes(el ui.Element, z Zone) *ui.Signal[bool] {
	over := ui.NewSignal(false)
	if z.Drop == nil && z.DropAt == nil {
		return over
	}
	el.OnDragOver(func(c Carried, in bool) {
		over.Set(in && z.Takes(c))
	})
	el.OnDrop(func(c Carried, at ui.Point) {
		// The toolkit ends the hover before the drop, but an explicit reset
		// keeps a zone quiet if a future target reports them in another order.
		over.Set(false)
		if !z.Takes(c) {
			return
		}
		if z.DropAt != nil {
			z.DropAt(c, at)
			return
		}
		z.Drop(c)
	})
	return over
}

// Over returns the item a drag is carrying over el, whether or not a zone
// there would take it, so a surface can tell where the carry came from
// before it decides to announce itself. A zero Carried (Kind 0) means no
// drag is over the element.
//
// Read the signal in a binding or a Show; it follows the pointer as the drag
// moves over el.
func Over(el ui.Element) *ui.Signal[Carried] {
	carried := ui.NewSignal(Carried{})
	el.OnDragOver(func(c Carried, in bool) {
		if in {
			carried.Set(c)
			return
		}
		carried.Set(Carried{})
	})
	return carried
}
