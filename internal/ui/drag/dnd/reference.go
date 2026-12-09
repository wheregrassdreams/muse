package dnd

// This file holds the framework's seat for reference actions — the half of
// the reference model that acts on a reference's own form rather than on the
// thing it points at. The model itself is documented in
// docs/drag-and-drop.md ("References and referents"); read it before this.

// A reference action (closing a tab, unpinning a card) differs from a
// referent action (trashing, moving) in two ways: it only means anything for
// one reference form — "close" is a thing a tab has, a file row has not — and
// its drop point exists so that the model stays whole, not because a surface
// has drawn it yet. That is rule 4 of the model: the close-reference drop
// point exists here, at the framework level; no interface is wired to it
// today. A surface that grows one (a zone on the strip's edge, a "close"
// gutter) builds it with CloseReferenceZone and nothing else changes.

// CloseReferenceZone builds the drop point a reference action drops into.
// The caller supplies both halves: action, which turns the carried reference
// into the surface's own typed action (as its menus and clicks emit), and
// emit, which dispatches it. Dropping calls action once and hands what it
// built to emit — the zone still never performs anything itself, exactly
// like every other Zone.
//
// families names the reference forms the drop point takes, the same values
// Zone.SourceFamilies holds; a tab's close point takes FromTabs, so a drag
// that began anywhere else (a tree row, a search hit) is refused rather than
// closed. A referent action the drag carries — the item's ID still names a
// file — never reaches action: the constructor is for reference actions
// only, and the test in features/tabs holds that dropping a tab here emits
// the tab's own close and does not touch the document the tab shows.
//
// Nothing renders this yet (rule 4); it exists so a future surface joins
// with a declaration instead of a new vocabulary.
func CloseReferenceZone[A any](action func(Carried) A, emit func(A), families ...string) Zone {
	return Zone{
		SourceFamilies: families,
		Drop:           func(c Carried) { emit(action(c)) },
	}
}
