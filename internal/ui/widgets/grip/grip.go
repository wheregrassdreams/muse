// Package grip draws the block affordances shared by the editor's tables and,
// later, its document gutter: the six-dot grip that starts a block drag, and
// the bar that marks where the block will land. It is drawing code only, so
// every surface that offers the gesture looks the same.
package grip

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Axis is the direction a grip runs along: the dots of a vertical grip stack
// in two columns, the dots of a horizontal one in two rows.
type Axis uint8

const (
	Vertical   Axis = iota // rows of a table, blocks of a document
	Horizontal             // columns of a table
)

const (
	// DotSize is one drawn dot's side, and DotStep the distance between their
	// centres. Six of them span 6×10 DIP: the table's plates and hit regions
	// are sized for that, and they stay.
	DotSize float32 = 2
	DotStep float32 = 4
	// IconBox is the square a grip scaled past its drawn size draws lucide's
	// icon in, at scale one. Lucide's dots are centred at 5 and 19 of its
	// 24-unit box, and their 1.5 stroke reaches 1.75 either way, so the ink is
	// 73% of the box: 13 DIP keeps the ink where the drawn dots were, and a
	// scale grows it from there (13×1.35 → about 8×14, 7×13 DIP of ink).
	IconBox float32 = 13
	// BarThickness is the insertion bar's short side. One DIP reads as a
	// hairline; two stays visible beside table rules.
	BarThickness float32 = 2
)

// The motions of a grip, and the card's two. There is no shared motion token
// in the app, and the drawer handle reads this package's alpha ramp already,
// so its motions live here too: a small affordance answers at once, then
// settles.
var (
	// InkMotion is how fast the dots' opacity follows the pointer. It is
	// NonMotion because an opacity moves nothing on screen: the dots still
	// deepen for a desktop that asks for less motion.
	InkMotion = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	// BarMotion is how fast the insertion bar slides to a new boundary: long
	// enough to read as a move rather than a jump, short enough to follow the
	// hand.
	BarMotion = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	// LiftMotion is how fast a card rises to the pointer and settles back: a
	// plain ease, not a spring — every pose frame repaints the card and its
	// shadows, so the raise reads through a short glide, and a bounce would
	// only bill the renderer for frames the eye reads as wobble.
	LiftMotion = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	// PressMotion is the held press's squeeze: the tab pill's own 90 ms down,
	// so a press lands as one gesture everywhere.
	PressMotion = ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut}
)

// State is how much a grip is asked for: it rests quiet, it reads a little
// stronger under the pointer, and it comes forward in the hand.
type State uint8

const (
	Rest State = iota
	Hover
	Held
)

// Alpha returns the ink's opacity in a state: 0.28 at rest, 0.5 under the
// pointer, 0.85 in the hand. The drawer handle and a block's grip share these,
// so the two affordances cannot drift apart.
func Alpha(s State) float32 {
	switch s {
	case Hover:
		return 0.5
	case Held:
		return 0.85
	default:
		return 0.28
	}
}

// Grip paints the six dots centred in box: two columns of three for a vertical
// grip, three columns of two for a horizontal one. No plate is painted,
// because the caller owns the hover background and its bounds.
func Grip(p *ui.Painter, box ui.Rect, axis Axis, ink style.Color) {
	GripScaled(p, box, axis, ink, 1)
}

// GripScaled is Grip with its ink multiplied by scale, so a handle that grows
// keeps the same six dots. A scale of zero or less is one, letting callers pass
// a computed factor unguarded.
//
// At the size a table's plates hold, the dots are drawn: lucide's 1.5 stroke
// merges into three shapes below about 15 DIP, and the table's grip must stay
// exactly what it was. A grip scaled past that is lucide's icon, whose dots
// keep their proportions as they grow; 13×scale DIP of icon box is 10×scale DIP
// of ink.
func GripScaled(p *ui.Painter, box ui.Rect, axis Axis, ink style.Color, scale float32) {
	if scale <= 0 {
		scale = 1
	}
	if scale <= 1 {
		drawn(p, box, axis, ink, scale)
		return
	}
	id := "grip-vertical"
	if axis == Horizontal {
		id = "grip-horizontal"
	}
	side := IconBox * scale
	r := ui.Rect{X: box.X + (box.W-side)/2, Y: box.Y + (box.H-side)/2, W: side, H: side}
	p.Icon(icons.Fine(id), r, ink)
}

// drawn paints the six dots as fills: dot DIPs across, DotStep apart, centred
// in box.
func drawn(p *ui.Painter, box ui.Rect, axis Axis, ink style.Color, scale float32) {
	dot, step := DotSize*scale, DotStep*scale
	cols, rows := 2, 3
	if axis == Horizontal {
		cols, rows = 3, 2
	}
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			x := cx + (float32(col)-float32(cols-1)/2)*step - dot/2
			y := cy + (float32(row)-float32(rows-1)/2)*step - dot/2
			p.Fill(ui.Rect{X: x, Y: y, W: dot, H: dot}, ink, dot/2)
		}
	}
}

// Bar paints the insertion indicator filling box along its long axis: a
// horizontal bar when the box is wider than tall, a vertical one otherwise.
// The rounded ends match the dots' radius, so the bar belongs to the same
// family of shapes.
func Bar(p *ui.Painter, box ui.Rect, color style.Color) {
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
func Ink(t *ui.Theme, dark bool) style.Color {
	if t != nil {
		dark = t.Dark
	}
	c := theme.MarkdownColors(dark).TableControlInk
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// Accent returns the insertion bar's colour. The theme's accent already marks
// the table's edge and its keyboard actions, so the bar points with the same
// colour instead of inventing one.
func Accent(t *ui.Theme) style.Color {
	if t == nil {
		return ui.LightTheme().Accent
	}
	return t.Accent
}
