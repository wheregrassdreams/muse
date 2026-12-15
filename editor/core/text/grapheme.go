package text

import (
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// GraphemeIndex provides UAX #29 extended grapheme navigation over an
// immutable source. It segments bounded windows around the requested offset;
// it never builds an O(document-size) boundary array after an edit.
type GraphemeIndex struct{ view View }

type graphemeMemo struct {
	once  sync.Once
	view  View
	index *GraphemeIndex
}

func newGraphemeMemo(view View) *graphemeMemo { return &graphemeMemo{view: View{root: view.root}} }

func (m *graphemeMemo) get() *GraphemeIndex {
	if m == nil {
		return nil
	}
	m.once.Do(func() { m.index = NewGraphemeIndex(m.view) })
	return m.index
}

// NewGraphemeIndex creates a reusable, constant-size navigator. Each query
// allocates and segments only its local context, expanding for unusually long
// clusters or context-sensitive runs.
func NewGraphemeIndex(view View) *GraphemeIndex {
	return &GraphemeIndex{view: View{root: view.root}}
}

func (g *GraphemeIndex) IsBoundary(at Offset) bool {
	if g == nil || at < 0 || int(at) > g.view.Len() {
		return false
	}
	if at == 0 || int(at) == g.view.Len() {
		return true
	}
	return g.Next(at-1) == at
}

// Next returns the first grapheme boundary strictly after at, or the source
// end. An offset inside a cluster snaps forward to its end.
func (g *GraphemeIndex) Next(at Offset) Offset {
	if g == nil {
		return 0
	}
	if at < 0 {
		return 0
	}
	if at >= Offset(g.view.Len()) {
		return Offset(g.view.Len())
	}
	return g.boundary(at, true)
}

// Previous returns the first grapheme boundary strictly before at, or zero.
// An offset inside a cluster snaps backward to that cluster's start.
func (g *GraphemeIndex) Previous(at Offset) Offset {
	if g == nil || at <= 0 {
		return 0
	}
	if int(at) > g.view.Len() {
		at = Offset(g.view.Len())
	}
	return g.previous(at)
}

func (g *GraphemeIndex) previous(at Offset) Offset { return g.boundary(at, false) }

func (g *GraphemeIndex) boundary(at Offset, forward bool) Offset {
	length := g.view.Len()
	leftRadius, rightRadius := 32, 32
	previousCandidate := Offset(-2)
	stable := 0
	for {
		from := max(0, int(at)-leftRadius)
		to := min(length, int(at)+rightRadius)
		from, to = runeAligned(g.view, from, to)
		if to < from {
			to = from
		}
		window := g.view.bytesRange(Range{From: Offset(from), To: Offset(to)})
		candidate, found := segmentBoundary(window, from, int(at), forward)
		leftContextOpen := from > 0 && needsLeftContext(g.view, from)
		atWindowEdge := found && ((forward && int(candidate) >= to) || (!forward && int(candidate) <= from))
		if found && candidate == previousCandidate && !leftContextOpen && !atWindowEdge {
			stable++
		} else {
			stable = 0
		}
		if found && stable >= 1 {
			return candidate
		}
		if from == 0 && to == length && found {
			return candidate
		}
		previousCandidate = candidate
		leftRadius = min(length+1, leftRadius*2)
		rightRadius = min(length+1, rightRadius*2)
	}
}

func segmentBoundary(source []byte, base, at int, forward bool) (Offset, bool) {
	var segment segmenter.Segmenter
	_ = segment.InitWithBytes(source)
	iterator := segment.GraphemeIterator()
	var candidate Offset
	found := false
	for iterator.Next() {
		cluster := iterator.Grapheme()
		start := base + cluster.OffsetInBytes
		end := start + cluster.LengthInBytes
		if forward {
			if end > at {
				return Offset(end), true
			}
		} else if start < at {
			candidate, found = Offset(start), true
		} else {
			break
		}
	}
	return candidate, found
}

func runeAligned(view View, from, to int) (int, int) {
	for from > 0 {
		b, _ := view.ByteAt(Offset(from))
		if utf8.RuneStart(b) {
			break
		}
		from--
	}
	for to < view.Len() {
		b, _ := view.ByteAt(Offset(to))
		if utf8.RuneStart(b) {
			break
		}
		to++
	}
	return from, to
}

func needsLeftContext(view View, from int) bool {
	if from >= view.Len() {
		return false
	}
	var bytes [utf8.UTFMax]byte
	n := 0
	for n < len(bytes) && from+n < view.Len() {
		b, _ := view.ByteAt(Offset(from + n))
		bytes[n] = b
		n++
		if utf8.FullRune(bytes[:n]) {
			break
		}
	}
	r, _ := utf8.DecodeRune(bytes[:n])
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Me, r) || r == 0x200D {
		return true
	}
	if r >= 0x1F1E6 && r <= 0x1F1FF { // Regional Indicator
		return true
	}
	if isGraphemePrepend(r) || isHangulVOrT(r) {
		return true
	}
	return false
}

func isGraphemePrepend(r rune) bool {
	return r >= 0x0600 && r <= 0x0605 || r == 0x06DD || r == 0x070F || r == 0x0890 || r == 0x0891 || r == 0x08E2 || r == 0x0D4E || r == 0x110BD || r == 0x110CD || r >= 0x111C2 && r <= 0x111C3 || r == 0x1193F || r == 0x11941 || r == 0x11A3A || r >= 0x11A84 && r <= 0x11A89 || r == 0x11D46 || r >= 0x13430 && r <= 0x1343F
}

func isHangulVOrT(r rune) bool {
	return r >= 0x1160 && r <= 0x11A7 || r >= 0x11A8 && r <= 0x11FF || r >= 0xD7B0 && r <= 0xD7C6 || r >= 0xD7CB && r <= 0xD7FB
}

func (g *GraphemeIndex) Count(r Range) int {
	if g == nil || r.From < 0 || r.To < r.From || int(r.To) > g.view.Len() {
		return 0
	}
	count := 0
	for pos := r.From; pos < r.To; {
		next := g.Next(pos)
		if next <= pos {
			break
		}
		pos = next
		count++
	}
	return count
}

func (v View) Graphemes() *GraphemeIndex {
	if v.graphemes != nil {
		return v.graphemes.get()
	}
	return NewGraphemeIndex(v)
}

func (v View) NextGrapheme(at Offset) Offset     { return v.Graphemes().Next(at) }
func (v View) PreviousGrapheme(at Offset) Offset { return v.Graphemes().Previous(at) }
func (v View) GraphemeCount(r Range) int         { return v.Graphemes().Count(r) }

func (v View) bytesRange(r Range) []byte {
	if r.Empty() {
		return []byte{}
	}
	result := make([]byte, r.Len())
	copyBytesRange(result, v.root, 0, int(r.From), int(r.To))
	return result
}

func copyBytesRange(dst []byte, node *pieceNode, base, from, to int) int {
	if node == nil || from >= to {
		return 0
	}
	leftLen := nodeBytes(node.left)
	chunkStart := base + leftLen
	chunkEnd := chunkStart + len(node.chunk)
	written := 0
	if from < chunkStart {
		written += copyBytesRange(dst[written:], node.left, base, from, min(to, chunkStart))
	}
	lo, hi := max(from, chunkStart), min(to, chunkEnd)
	if lo < hi {
		written += copy(dst[written:], node.chunk[lo-chunkStart:hi-chunkStart])
	}
	if to > chunkEnd {
		written += copyBytesRange(dst[written:], node.right, chunkEnd, max(from, chunkEnd), to)
	}
	return written
}
