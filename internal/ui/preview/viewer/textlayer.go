package viewer

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Run is one selectable piece of text in content-local coordinates: a table
// cell, a line of an OCR overlay, a diagram label. Text is what Copy puts on
// the clipboard. Invisible runs carry text but no glyphs of their own; the
// content draws only their selection, which is how the future OCR layer and
// a transparent table can stay one contract.
type Run struct {
	Rect      ui.Rect
	Text      string
	Invisible bool
	// Row and Cell group a run of a table-shaped layer. Runs in one cell
	// join with nothing (a wrapped line continues the cell), two cells of
	// one row join with Separator, and two rows join with RowSeparator.
	// Both are one-based; a layer that leaves them zero is flat and joins
	// every selected run with Separator, as a line-oriented layer does.
	Row, Cell int
}

// TextLayer is the selectable text of a content, in content-local DIPs. It
// draws no glyphs: Content paints them, and the viewer paints the selection
// above them without reflowing anything.
type TextLayer struct {
	Runs []Run
	// Separator joins selected runs. It is "\n" when empty, which suits
	// lines; a table-shaped layer (Run.Row/Cell set) uses it between cells.
	Separator string
	// RowSeparator joins selected runs of different rows in a table-shaped
	// layer. It is "\n" when empty.
	RowSeparator string
}

// Caret is a position in a layer: a run and a rune offset inside it.
type Caret struct {
	Run    int
	Offset int
}

// Selection is the caller-owned selection state. Anchor is where the drag
// began, Focus where it is now.
type Selection struct {
	Active   bool
	Dragging bool
	Anchor   Caret
	Focus    Caret
}

// Empty reports whether the selection covers no text.
func (s Selection) Empty() bool { return !s.Active || s.Anchor == s.Focus }

// Ordered returns the two ends in content order.
func (s Selection) Ordered() (start, end Caret) {
	if caretLess(s.Focus, s.Anchor) {
		return s.Focus, s.Anchor
	}
	return s.Anchor, s.Focus
}

// Apply folds a Select action into the selection. It reports whether the
// action was a selection action.
func (s *Selection) Apply(action Action) bool {
	if s == nil {
		return false
	}
	switch action.Kind {
	case SelectBegin:
		if !action.HasCaret {
			return true
		}
		s.Active, s.Dragging = true, true
		s.Anchor, s.Focus = action.Caret, action.Caret
	case SelectTo:
		if !action.HasCaret || !s.Dragging {
			return true
		}
		s.Active = true
		s.Focus = action.Caret
	case SelectEnd:
		s.Dragging = false
		if s.Anchor == s.Focus {
			s.Active = false
		}
	default:
		return false
	}
	return true
}

func caretLess(a, b Caret) bool {
	if a.Run != b.Run {
		return a.Run < b.Run
	}
	return a.Offset < b.Offset
}

// CaretAt is the caret a press at content-local (x, y) lands on. A run under
// the point is used; otherwise the nearest run by its box, so a drag that
// leaves the content keeps extending to the closest end. Offsets inside a run
// follow its horizontal fraction, which is exact for the monospaced table and
// OCR runs the layer is built for and an approximation for proportional text.
func (l *TextLayer) CaretAt(x, y float32) Caret {
	if l == nil || len(l.Runs) == 0 {
		return Caret{}
	}
	best, bestDist := 0, float32(math.Inf(1))
	for i, run := range l.Runs {
		d := rectDistanceSq(run.Rect, x, y)
		if d == 0 {
			return l.caretInRun(i, x)
		}
		if d < bestDist {
			best, bestDist = i, d
		}
	}
	return l.caretInRun(best, x)
}

func (l *TextLayer) caretInRun(i int, x float32) Caret {
	run := l.Runs[i]
	n := runeLen(run.Text)
	if n == 0 || run.Rect.W <= 0 {
		return Caret{Run: i}
	}
	f := (x - run.Rect.X) / run.Rect.W
	offset := int(math.Round(float64(f) * float64(n)))
	return Caret{Run: i, Offset: min(max(offset, 0), n)}
}

func rectDistanceSq(r ui.Rect, x, y float32) float32 {
	var dx, dy float32
	if x < r.X {
		dx = r.X - x
	} else if x > r.X+r.W {
		dx = x - (r.X + r.W)
	}
	if y < r.Y {
		dy = r.Y - y
	} else if y > r.Y+r.H {
		dy = y - (r.Y + r.H)
	}
	return dx*dx + dy*dy
}

// HighlightRects is the selection's boxes in content-local order: the partial
// first run, the whole runs between, and the partial last. It is empty for an
// empty selection.
func (l *TextLayer) HighlightRects(sel Selection) []ui.Rect {
	if l == nil || sel.Empty() {
		return nil
	}
	start, end := sel.Ordered()
	start, end = l.Clamp(start), l.Clamp(end)
	if start == end {
		return nil
	}
	var rects []ui.Rect
	for i := start.Run; i <= end.Run && i < len(l.Runs); i++ {
		run := l.Runs[i]
		n := runeLen(run.Text)
		from, to := 0, n
		if i == start.Run {
			from = start.Offset
		}
		if i == end.Run {
			to = end.Offset
		}
		if to <= from || run.Rect.W <= 0 || run.Rect.H <= 0 {
			continue
		}
		x0 := run.Rect.X + run.Rect.W*float32(from)/float32(max(n, 1))
		x1 := run.Rect.X + run.Rect.W*float32(to)/float32(max(n, 1))
		rects = append(rects, ui.Rect{X: x0, Y: run.Rect.Y, W: x1 - x0, H: run.Rect.H})
	}
	return rects
}

// SelectedText is the text under the selection, with each selected run (or
// the selected part of one) joined by Separator.
func (l *TextLayer) SelectedText(sel Selection) string {
	if l == nil || sel.Empty() {
		return ""
	}
	start, end := sel.Ordered()
	start, end = l.Clamp(start), l.Clamp(end)
	sep := l.Separator
	if sep == "" {
		sep = "\n"
	}
	rowSep := l.RowSeparator
	if rowSep == "" {
		rowSep = "\n"
	}
	grouped := l.grouped()
	var b strings.Builder
	written := false
	previous := Run{}
	for i := start.Run; i <= end.Run && i < len(l.Runs); i++ {
		run := l.Runs[i]
		runes := []rune(run.Text)
		n := len(runes)
		from, to := 0, n
		if i == start.Run {
			from = start.Offset
		}
		if i == end.Run {
			to = end.Offset
		}
		from, to = min(max(from, 0), n), min(max(to, 0), n)
		// Runs with no text still hold a place: an empty table cell must
		// keep its separator. A boundary run that contributes no selected
		// characters is left out, except an empty run a selection starts in.
		include := false
		switch {
		case i == start.Run && i == end.Run:
			include = to > from
		case i == start.Run:
			include = to > from || (n == 0 && i < end.Run)
		case i == end.Run:
			include = to > 0
		default:
			include = true
		}
		if !include {
			continue
		}
		if written {
			if grouped {
				switch {
				case run.Row != previous.Row:
					b.WriteString(rowSep)
				case run.Cell != previous.Cell:
					b.WriteString(sep)
				}
			} else {
				b.WriteString(sep)
			}
		}
		b.WriteString(string(runes[from:to]))
		previous = run
		written = true
	}
	return b.String()
}

// grouped reports whether the layer carries table row and cell indices. The
// zero values of Run keep the flat line-oriented contract.
func (l *TextLayer) grouped() bool {
	if l == nil {
		return false
	}
	for _, run := range l.Runs {
		if run.Row > 0 || run.Cell > 0 {
			return true
		}
	}
	return false
}

// Copy puts the selected text on the clipboard, as the viewer's Copy command
// does, and reports whether there was text to copy.
func (l *TextLayer) Copy(sel Selection) bool {
	c := ui.Current()
	if c == nil || l == nil {
		return false
	}
	text := l.SelectedText(sel)
	if text == "" {
		return false
	}
	c.WriteClipboard(text)
	return true
}

// Clamp brings a caret inside the layer.
func (l *TextLayer) Clamp(c Caret) Caret {
	if l == nil || len(l.Runs) == 0 {
		return Caret{}
	}
	c.Run = min(max(c.Run, 0), len(l.Runs)-1)
	c.Offset = min(max(c.Offset, 0), runeLen(l.Runs[c.Run].Text))
	return c
}

func runeLen(s string) int { return len([]rune(s)) }
