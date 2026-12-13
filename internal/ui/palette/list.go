package palette

// List is the selected-row model the two palettes share: how many rows there
// are, which one is selected, and the moves both key maps make. It owns no
// rows, painting or async source; a surface supplies the count and paints the
// row the list points at.
//
// The stored selection may sit outside the rows: Selected and Current clamp
// it for reading, Clamp writes the clamped row back, and Move adds the step
// before clamping, so a surface that has not clamped yet keeps the starting
// point its keys always used.
type List struct {
	count    int
	selected int
}

// NewList returns a list of count rows selected at selected.
func NewList(count, selected int) *List {
	return &List{count: count, selected: selected}
}

// Len is the number of rows.
func (l *List) Len() int { return l.count }

// Selected is the clamped selected row; an empty list selects row 0, which
// does not exist.
func (l *List) Selected() int { return clamp(l.selected, l.count) }

// Clamp writes the clamped selection back and reports it.
func (l *List) Clamp() int {
	l.selected = clamp(l.selected, l.count)
	return l.selected
}

// Current is the clamped selected row and whether the list has a row at all.
func (l *List) Current() (int, bool) {
	return l.Clamp(), l.count > 0
}

// Select selects index, clamped into the rows, and reports the row chosen.
func (l *List) Select(index int) int {
	l.selected = index
	return l.Clamp()
}

// Move adds delta rows to the stored selection, clamps, and reports the row
// chosen and whether it changed. A move past either end keeps that end.
func (l *List) Move(delta int) (int, bool) {
	before := l.Selected()
	l.selected += delta
	after := l.Clamp()
	return after, after != before
}

// Up and Down move one row and report the chosen row and whether it moved.
func (l *List) Up() (int, bool)   { return l.Move(-1) }
func (l *List) Down() (int, bool) { return l.Move(1) }

func clamp(index, count int) int {
	if count <= 0 {
		return 0
	}
	return max(0, min(index, count-1))
}
