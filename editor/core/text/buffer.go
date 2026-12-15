package text

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

// Buffer is a persistent piece tree over immutable UTF-8 chunks. Replace
// updates only the search path and retains the untouched chunks, so snapshots
// and ordinary edits do not copy the whole document. Do not copy a Buffer
// value after use because it contains synchronization state; use View to
// retain an immutable snapshot.
type Buffer struct {
	mu        sync.Mutex
	root      *pieceNode
	graphemes *graphemeMemo
}

type pieceNode struct {
	left, right *pieceNode
	chunk       string
	priority    uint64
	bytes       int
}

var nextPieceID atomic.Uint64

func newPiece(chunk string) *pieceNode {
	if chunk == "" {
		return nil
	}
	id := nextPieceID.Add(1)
	// SplitMix64 gives deterministic, well-distributed priorities without a
	// random source or initialization order dependency.
	x := id + 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	return &pieceNode{chunk: chunk, priority: x, bytes: len(chunk)}
}

func nodeBytes(n *pieceNode) int {
	if n == nil {
		return 0
	}
	return n.bytes
}

func updateNode(n *pieceNode) *pieceNode {
	if n != nil {
		n.bytes = nodeBytes(n.left) + len(n.chunk) + nodeBytes(n.right)
	}
	return n
}

func cloneNode(n *pieceNode) *pieceNode {
	if n == nil {
		return nil
	}
	c := *n
	return &c
}

func merge(a, b *pieceNode) *pieceNode {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a.priority < b.priority {
		n := cloneNode(a)
		n.right = merge(a.right, b)
		return updateNode(n)
	}
	n := cloneNode(b)
	n.left = merge(a, b.left)
	return updateNode(n)
}

// split returns the first at bytes and the remaining suffix. at must be a
// byte boundary; public callers validate UTF-8 rune boundaries first.
func split(n *pieceNode, at int) (*pieceNode, *pieceNode) {
	if n == nil {
		return nil, nil
	}
	leftBytes := nodeBytes(n.left)
	chunkEnd := leftBytes + len(n.chunk)
	if at < leftBytes {
		l, r := split(n.left, at)
		right := cloneNode(n)
		right.left = r
		return l, updateNode(right)
	}
	if at > chunkEnd {
		l, r := split(n.right, at-chunkEnd)
		left := cloneNode(n)
		left.right = l
		return updateNode(left), r
	}
	if at == leftBytes {
		right := cloneNode(n)
		right.left = nil
		return n.left, updateNode(right)
	}
	if at == chunkEnd {
		left := cloneNode(n)
		left.right = nil
		return updateNode(left), n.right
	}
	cut := at - leftBytes
	left := merge(n.left, newPiece(n.chunk[:cut]))
	right := merge(newPiece(n.chunk[cut:]), n.right)
	return left, right
}

func NewBuffer(src string) (*Buffer, error) {
	if !utf8.ValidString(src) {
		return nil, fmt.Errorf("text: source is not valid UTF-8")
	}
	return &Buffer{root: newPiece(src)}, nil
}

func MustBuffer(src string) *Buffer {
	b, err := NewBuffer(src)
	if err != nil {
		panic(err)
	}
	return b
}

func (b *Buffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return nodeBytes(b.root)
}
func (b *Buffer) Empty() bool { return b.Len() == 0 }

// View returns an immutable, zero-copy view retaining this buffer's root.
func (b *Buffer) View() View {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.graphemes == nil {
		b.graphemes = newGraphemeMemo(View{root: b.root})
	}
	return View{root: b.root, graphemes: b.graphemes}
}

// String materializes the complete document. It is intended for serialization
// and interchange boundaries; editing and navigation should use View instead.
func (b *Buffer) String() string { return b.View().String() }

// Replace replaces r with insert and returns the removed bytes. Untouched
// pieces are shared with prior snapshots.
func (b *Buffer) Replace(r Range, insert string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	view := View{root: b.root}
	if !utf8.ValidString(insert) {
		return "", fmt.Errorf("text: inserted content is not valid UTF-8")
	}
	if err := validateRange(view, r); err != nil {
		return "", err
	}
	removed := view.Slice(r)
	left, rest := split(b.root, int(r.From))
	_, right := split(rest, r.Len())
	b.root = merge(merge(left, newPiece(insert)), right)
	b.graphemes = nil
	return removed, nil
}

// View is a read-only immutable snapshot of a Buffer. Its range and rune
// operations copy at most the requested bytes, not the complete document.
type View struct {
	root      *pieceNode
	graphemes *graphemeMemo
}

func (v View) Len() int    { return nodeBytes(v.root) }
func (v View) Empty() bool { return v.Len() == 0 }

func (v View) String() string {
	if v.root == nil {
		return ""
	}
	var out strings.Builder
	out.Grow(nodeBytes(v.root))
	writePieces(&out, v.root)
	return out.String()
}

func writePieces(out *strings.Builder, n *pieceNode) {
	if n == nil {
		return
	}
	writePieces(out, n.left)
	out.WriteString(n.chunk)
	writePieces(out, n.right)
}

func (v View) ByteAt(at Offset) (byte, bool) {
	if at < 0 || int(at) >= v.Len() {
		return 0, false
	}
	n := v.root
	i := int(at)
	for n != nil {
		leftLen := nodeBytes(n.left)
		if i < leftLen {
			n = n.left
			continue
		}
		i -= leftLen
		if i < len(n.chunk) {
			return n.chunk[i], true
		}
		i -= len(n.chunk)
		n = n.right
	}
	return 0, false
}

func (v View) RuneAt(at Offset) (rune, int, bool) {
	if err := validateOffset(v, at); err != nil || int(at) == v.Len() {
		return 0, 0, false
	}
	var buf [utf8.UTFMax]byte
	n := 0
	for n < utf8.UTFMax && int(at)+n < v.Len() {
		b, ok := v.ByteAt(at + Offset(n))
		if !ok {
			return 0, 0, false
		}
		buf[n] = b
		n++
		if utf8.FullRune(buf[:n]) {
			r, size := utf8.DecodeRune(buf[:n])
			return r, size, true
		}
	}
	return 0, 0, false
}

func (v View) Slice(r Range) string {
	if r.Empty() {
		return ""
	}
	var out strings.Builder
	out.Grow(r.Len())
	writeRange(&out, v.root, 0, int(r.From), int(r.To))
	return out.String()
}

func writeRange(out *strings.Builder, n *pieceNode, base, from, to int) {
	if n == nil || from >= to {
		return
	}
	leftLen := nodeBytes(n.left)
	chunkStart := base + leftLen
	chunkEnd := chunkStart + len(n.chunk)
	if from < chunkStart {
		writeRange(out, n.left, base, from, min(to, chunkStart))
	}
	lo, hi := max(from, chunkStart), min(to, chunkEnd)
	if lo < hi {
		out.WriteString(n.chunk[lo-chunkStart : hi-chunkStart])
	}
	if to > chunkEnd {
		writeRange(out, n.right, chunkEnd, max(from, chunkEnd), to)
	}
}

func (v View) IndexByte(c byte, from Offset) Offset {
	from = clampViewOffset(v, from)
	if at, ok := indexByte(v.root, 0, int(from), c); ok {
		return Offset(at)
	}
	return -1
}

func (v View) LastIndexByte(c byte, before Offset) Offset {
	before = clampViewOffset(v, before)
	if at, ok := lastIndexByte(v.root, 0, int(before), c); ok {
		return Offset(at)
	}
	return -1
}

func indexByte(n *pieceNode, base, from int, c byte) (int, bool) {
	if n == nil {
		return 0, false
	}
	leftEnd := base + nodeBytes(n.left)
	if from < leftEnd {
		if at, ok := indexByte(n.left, base, from, c); ok {
			return at, true
		}
	}
	chunkEnd := leftEnd + len(n.chunk)
	if from < chunkEnd {
		start := max(from, leftEnd) - leftEnd
		if i := strings.IndexByte(n.chunk[start:], c); i >= 0 {
			return leftEnd + start + i, true
		}
	}
	if from < chunkEnd {
		from = chunkEnd
	}
	return indexByte(n.right, chunkEnd, from, c)
}

func lastIndexByte(n *pieceNode, base, before int, c byte) (int, bool) {
	if n == nil || before <= base {
		return 0, false
	}
	leftEnd := base + nodeBytes(n.left)
	chunkEnd := leftEnd + len(n.chunk)
	if before > chunkEnd {
		if at, ok := lastIndexByte(n.right, chunkEnd, before, c); ok {
			return at, true
		}
	}
	if before > leftEnd {
		end := min(before, chunkEnd) - leftEnd
		if i := strings.LastIndexByte(n.chunk[:end], c); i >= 0 {
			return leftEnd + i, true
		}
	}
	return lastIndexByte(n.left, base, min(before, leftEnd), c)
}

func clampViewOffset(v View, pos Offset) Offset {
	if pos < 0 {
		return 0
	}
	if pos > Offset(v.Len()) {
		return Offset(v.Len())
	}
	return pos
}

func (v View) RuneCount(r Range) int {
	return runeCountRange(v.root, 0, int(r.From), int(r.To))
}

func runeCountRange(n *pieceNode, base, from, to int) int {
	if n == nil || from >= to {
		return 0
	}
	leftEnd := base + nodeBytes(n.left)
	chunkEnd := leftEnd + len(n.chunk)
	count := 0
	if from < leftEnd {
		count += runeCountRange(n.left, base, from, min(to, leftEnd))
	}
	lo, hi := max(from, leftEnd), min(to, chunkEnd)
	if lo < hi {
		count += utf8.RuneCountInString(n.chunk[lo-leftEnd : hi-leftEnd])
	}
	if to > chunkEnd {
		count += runeCountRange(n.right, chunkEnd, max(from, chunkEnd), to)
	}
	return count
}
