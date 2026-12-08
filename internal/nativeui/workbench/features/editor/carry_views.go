package editor

// This file holds the helpers of carryViews, which keeps the measurements a
// leaf took on one frame for the frame after an edit.

// carryLeafView gives l the measurements of o, the leaf of the previous
// parse that showed the same block: its view, its grid, the height it was
// last laid out at, and its horizontal origin. The caller establishes that
// the two leaves show the same thing (sameLeaf for an edit in place,
// sameMovedLeaf for one the edit moved); the view is only treated as the
// leaf's own by e.view while its parameters still match.
func carryLeafView(o, l *leaf) {
	l.horizontal = o.horizontal
	l.view, l.geom = o.view, o.geom
	// The height is an estimate until the leaf is shaped again: it is what
	// the leaf took where it was last laid out.
	l.h = o.h
	if l.tab == nil || o.tab == nil || !sameTableShape(o.tab, l.tab) {
		return
	}
	for r, row := range l.tab.rows {
		for c, cell := range row {
			cell.view = o.tab.rows[r][c].view
		}
	}
}

// sameTableShape reports whether two tables have the same rows and cells.
// A leaf matched across an edit has the same table source; the check keeps
// carryLeafView within the cells both tables have.
func sameTableShape(a, b *table) bool {
	if len(a.rows) != len(b.rows) {
		return false
	}
	for r, row := range a.rows {
		if len(row) != len(b.rows[r]) {
			return false
		}
	}
	return true
}

// sameMovedLeaf reports whether a leaf of the parse before an edit and one
// of the parse after it show the same block, moved by the edit: the same
// kind and presentation flags, the same span shape, the same container
// path, and the same bytes.
//
// It is sameLeaf relaxed twice, for the two things the parser renumbers
// when an edit adds or removes a block. A leaf's id is its block's index in
// the parse, so every block after the edit gets a new one; its containers'
// ids move the same way, and a container that started before the edit no
// longer starts at the same offset from a leaf the edit pushed down. Those
// fields identify a block, not what it shows, so they are left out here. The
// line start, which the caller checks against the byte length of the edit,
// is what places the block; the container path below is what surrounds it.
func sameMovedLeaf(oldSrc, src string, o, l *leaf) bool {
	if o.kind != l.kind || o.level != l.level ||
		o.fenced != l.fenced || o.pending != l.pending || o.setext != l.setext ||
		o.frontMatter != l.frontMatter || o.whole != l.whole {
		return false
	}
	// The editable span and the prefix before it keep their shape when the
	// block's own bytes do: an edit that changed either changed the text,
	// which is compared last.
	if o.end-o.start != l.end-l.start ||
		o.syntaxStart-o.lineStart != l.syntaxStart-l.lineStart ||
		len(o.codeLines()) != len(l.codeLines()) {
		return false
	}
	if (o.tab == nil) != (l.tab == nil) ||
		(o.tab != nil && !sameTableShape(o.tab, l.tab)) {
		return false
	}
	if len(o.conts) != len(l.conts) {
		return false
	}
	for i, a := range o.conts {
		b := l.conts[i]
		if a.kind != b.kind || a.alert != b.alert || a.title != b.title ||
			a.ordered != b.ordered || a.num != b.num || a.marker != b.marker ||
			a.tight != b.tight || a.depth != b.depth ||
			a.task != b.task || a.label != b.label {
			return false
		}
	}
	return sameText(oldSrc, src, o, l)
}
