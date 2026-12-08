package editor

import (
	"hash/fnv"

	"github.com/wheregrassdreams/tarn/internal/cache"
)

// A block's height, once measured at a width, is remembered. The layout still
// estimates the blocks it never shaped, but an estimate that a later layout
// replaces with a measurement moves the whole document under the reader, which
// is what the page's own jumps were: the height it was showing had never been
// measured, and every relayout settled it a little further.
//
// The key is the block's own text with the width and type it was set in, so a
// rewritten block is measured again and an unchanged one is never estimated
// twice.
type heightCache struct {
	entries *cache.LRU[heightKey, float32]
}

type heightKey struct {
	text  uint64
	width float32
	size  float32
	lh    float32
	kind  leafKind
}

// heightCacheLimit bounds the map: a very long editing session should not grow
// it without end. The bound now evicts the least recently measured block, which
// costs only the estimate that block would have saved, instead of dropping
// every height the session had.
const heightCacheLimit = 1 << 15

func (e *Editor) heightKey(l *leaf) heightKey {
	h := fnv.New64a()
	if src := e.Source(); l.start >= 0 && l.end <= len(src) && l.start <= l.end {
		h.Write([]byte(src[l.start:l.end]))
	}
	return heightKey{text: h.Sum64(), width: l.w, size: e.lk.size, lh: e.lk.lh, kind: l.kind}
}

// measuredHeight is the height a block took the last time it was shaped.
func (e *Editor) measuredHeight(l *leaf) (float32, bool) {
	if e == nil || l == nil || e.heights.entries == nil {
		return 0, false
	}
	return e.heights.entries.Get(e.heightKey(l))
}

// rememberHeight records what a shaped block measured.
func (e *Editor) rememberHeight(l *leaf, h float32) {
	if e == nil || l == nil || h <= 0 {
		return
	}
	if e.heights.entries == nil {
		e.heights.entries = cache.New[heightKey, float32](heightCacheLimit)
	}
	e.heights.entries.Put(e.heightKey(l), h)
}
