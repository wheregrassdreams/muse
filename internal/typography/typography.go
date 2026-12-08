// Package typography owns the document's type scale, shared by the editor and
// the read-only Markdown views so a heading is the same size wherever it is
// drawn.
package typography

import "sync/atomic"

// HeadingStyle is a neutral typography recipe. The host can use it for any
// hierarchical block without importing a Markdown package.
type HeadingStyle struct {
	Size       float32
	Weight     int
	LineHeight float32
	TopMargin  float32
}

// The heading scale's weights, one for H1 and H2 and one for H3 to H6. A host
// that offers a type control, as the font lab does, sets them; 0 keeps the
// defaults so an absent override cannot silently flatten the hierarchy.
var (
	headingH12 atomic.Int32
	headingH36 atomic.Int32
)

// SetHeadingWeights overrides the two weights of the heading scale. It is safe
// to call while a window draws; the next frame reads the new values.
func SetHeadingWeights(h12, h36 int) {
	headingH12.Store(int32(h12))
	headingH36.Store(int32(h36))
}

func headingWeights() (int, int) {
	// Every level is set at the heading weight the face was chosen for: the
	// scale carries its hierarchy in size, and only the two largest steps
	// tighten their leading.
	h12, h36 := 700, 700
	if value := int(headingH12.Load()); value > 0 {
		h12 = value
	}
	if value := int(headingH36.Load()); value > 0 {
		h36 = value
	}
	return h12, h36
}

// Style resolves the heading scale at a body font size. The steps stay close
// to a 1.25 ratio so weight, not size alone, carries the hierarchy; the top
// margin opens a section a little wider at each level.
func Style(level int, body float32) HeadingStyle {
	level = min(max(level, 1), 6)
	scale := [...]float32{1.85, 1.42, 1.22, 1.11, 1.05, 1}
	space := [...]float32{2.4, 2.0, 1.65, 1.45, 1.3, 1.2}
	h12, h36 := headingWeights()
	weight, lineHeight := h36, float32(1.4)
	if level <= 2 {
		weight, lineHeight = h12, 1.3
	}
	return HeadingStyle{Size: body * scale[level-1], Weight: weight, LineHeight: lineHeight, TopMargin: body * space[level-1]}
}
