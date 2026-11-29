// Package grip draws the block affordances shared by the editor's tables and,
// later, its document gutter: the six-dot grip that starts a block drag, and
// the bar that marks where the block will land. It is drawing code only, so
// every surface that offers the gesture looks the same.
package grip

import (
	"github.com/egoist/mygo/ui"
	"muse/theme"
)

// Axis is the direction a grip runs along: the dots of a vertical grip stack
// in two columns, the dots of a horizontal one in two rows.
type Axis uint8

const (
	Vertical   Axis = iota // rows of a table, blocks of a document
	Horizontal             // columns of a table
)

const (
	// DotSize is one dot's side. Dots stay small so that six of them read as
	// a texture rather than a button.
	DotSize float32 = 2
	// DotStep is the distance between dot centres, leaving 2 DIP of the
	// plate visible between neighbours.
	DotStep float32 = 4
	// BarThickness is the insertion bar's short side. One DIP reads as a
	// hairline; two stays visible beside table rules.
	BarThickness float32 = 2
)

// Grip paints the six dots centred in box: two columns of three for a
// vertical grip, three columns of two for a horizontal one. No plate is
// painted, because the caller owns the hover background and its bounds.
func Grip(p *ui.Painter, box ui.Rect, axis Axis, ink ui.Color) {
	cols, rows := 2, 3
	if axis == Horizontal {
		cols, rows = 3, 2
	}
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	// Six dots span 6×10 DIP at this step, so they fit the 10×24 plate of a
	// row handle and the 24×10 one of a column handle without moving either.
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			x := cx + (float32(col)-float32(cols-1)/2)*DotStep - DotSize/2
			y := cy + (float32(row)-float32(rows-1)/2)*DotStep - DotSize/2
			p.Fill(ui.Rect{X: x, Y: y, W: DotSize, H: DotSize}, ink, DotSize/2)
		}
	}
}

// Bar paints the insertion indicator filling box along its long axis: a
// horizontal bar when the box is wider than tall, a vertical one otherwise.
// The rounded ends match the dots' radius, so the bar belongs to the same
// family of shapes.
func Bar(p *ui.Painter, box ui.Rect, color ui.Color) {
	if box.W > box.H {
		p.Fill(ui.Rect{X: box.X, Y: box.Y + (box.H-BarThickness)/2, W: box.W, H: BarThickness}, color, BarThickness/2)
		return
	}
	p.Fill(ui.Rect{X: box.X + (box.W-BarThickness)/2, Y: box.Y, W: BarThickness, H: box.H}, color, BarThickness/2)
}

// Ink returns the grip's muted grey. It is the table's TableControlInk in
// both appearances, so a grip keeps one colour wherever it is borrowed. The
// theme's appearance wins when a painter has one; dark is the fallback for
// painters outside a Themed subtree.
func Ink(t *ui.Theme, dark bool) ui.Color {
	if t != nil {
		dark = t.Dark
	}
	c := theme.MarkdownColors(dark).TableControlInk
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// Accent returns the insertion bar's colour. The theme's accent already marks
// the table's edge and its keyboard actions, so the bar points with the same
// colour instead of inventing one.
func Accent(t *ui.Theme) ui.Color {
	if t == nil {
		return ui.LightTheme().Accent
	}
	return t.Accent
}
