package text

import (
	"fmt"
	"unicode/utf8"
)

// Offset is a byte offset into valid UTF-8 text. Offsets must point to a rune
// boundary or to the end of the buffer.
type Offset int

// Range is a half-open source range [From, To). Constructors normalize the
// endpoints so callers can safely pass a reversed selection.
type Range struct {
	From Offset
	To   Offset
}

func NewRange(a, b Offset) Range {
	if a > b {
		a, b = b, a
	}
	return Range{From: a, To: b}
}

func (r Range) Len() int    { return int(r.To - r.From) }
func (r Range) Empty() bool { return r.From == r.To }

// Selection preserves anchor/head direction while exposing its ordered range.
type Selection struct {
	Anchor Offset
	Head   Offset
}

func Cursor(at Offset) Selection { return Selection{Anchor: at, Head: at} }
func NewSelection(anchor, head Offset) Selection {
	return Selection{Anchor: anchor, Head: head}
}
func (s Selection) Range() Range  { return NewRange(s.Anchor, s.Head) }
func (s Selection) Empty() bool   { return s.Anchor == s.Head }
func (s Selection) Forward() bool { return s.Head >= s.Anchor }

func validateOffset(src View, at Offset) error {
	if at < 0 || int(at) > src.Len() {
		return fmt.Errorf("text: offset %d outside 0..%d", at, src.Len())
	}
	if at != 0 && int(at) != src.Len() {
		b, ok := src.ByteAt(at)
		if !ok || !utf8.RuneStart(b) {
			return fmt.Errorf("text: offset %d splits a UTF-8 rune", at)
		}
	}
	return nil
}

func validateRange(src View, r Range) error {
	if r.From > r.To {
		return fmt.Errorf("text: reversed range %d..%d", r.From, r.To)
	}
	if err := validateOffset(src, r.From); err != nil {
		return err
	}
	return validateOffset(src, r.To)
}

func validateSelection(src View, s Selection) error {
	if err := validateOffset(src, s.Anchor); err != nil {
		return err
	}
	if err := validateOffset(src, s.Head); err != nil {
		return err
	}
	if !src.Graphemes().IsBoundary(s.Anchor) {
		return fmt.Errorf("text: selection anchor %d splits a grapheme cluster", s.Anchor)
	}
	if !src.Graphemes().IsBoundary(s.Head) {
		return fmt.Errorf("text: selection head %d splits a grapheme cluster", s.Head)
	}
	return nil
}

// NormalizeGraphemeOffset snaps an offset to a valid extended grapheme
// boundary. If it lies inside a cluster, the nearest edge is chosen; ties go
// to the preceding edge. Byte/rune range editing remains available through
// Transaction, while user-visible selections stay on whole grapheme edges.
func (v View) NormalizeGraphemeOffset(at Offset) Offset {
	if at <= 0 {
		return 0
	}
	if at >= Offset(v.Len()) {
		return Offset(v.Len())
	}
	index := v.Graphemes()
	if index.IsBoundary(at) {
		return at
	}
	before, after := index.Previous(at), index.Next(at)
	if at-before <= after-at {
		return before
	}
	return after
}

// NormalizeSelection expands a selection to grapheme boundaries while
// preserving its direction. A collapsed caret snaps forward, so typing before
// a combining suffix leaves the caret after the resulting cluster.
func (v View) NormalizeSelection(s Selection) Selection {
	index := v.Graphemes()
	if s.Empty() {
		at := s.Head
		if !index.IsBoundary(at) {
			at = index.Next(at)
		}
		return Cursor(at)
	}
	if s.Forward() {
		if !index.IsBoundary(s.Anchor) {
			s.Anchor = index.Previous(s.Anchor)
		}
		if !index.IsBoundary(s.Head) {
			s.Head = index.Next(s.Head)
		}
	} else {
		if !index.IsBoundary(s.Anchor) {
			s.Anchor = index.Next(s.Anchor)
		}
		if !index.IsBoundary(s.Head) {
			s.Head = index.Previous(s.Head)
		}
	}
	return s
}
