// Package typography owns the document's type scale, shared by the editor and
// the read-only Markdown views so a heading is the same size wherever it is
// drawn.
package typography

// HeadingStyle is a neutral typography recipe. The host can use it for any
// hierarchical block without importing a Markdown package.
type HeadingStyle struct {
	Size       float32
	Weight     int
	LineHeight float32
	TopMargin  float32
}

// Style resolves the heading scale at a body font size. The steps stay close
// to a 1.25 ratio so weight, not size alone, carries the hierarchy; the top
// margin opens a section a little wider at each level.
func Style(level int, body float32) HeadingStyle {
	level = min(max(level, 1), 6)
	scale := [...]float32{2.0, 1.5, 1.25, 1.12, 1.06, 1}
	space := [...]float32{2.6, 2.1, 1.7, 1.5, 1.35, 1.25}
	weight, lineHeight := 600, float32(1.4)
	if level <= 2 {
		weight, lineHeight = 700, 1.3
	}
	return HeadingStyle{Size: body * scale[level-1], Weight: weight, LineHeight: lineHeight, TopMargin: body * space[level-1]}
}
