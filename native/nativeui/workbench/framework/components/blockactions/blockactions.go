// Package blockactions draws the generic chrome every block type reuses: the
// row of small filled discs at a block's top-right corner, shown while the
// block is hovered or selected, and the scrim that lets the block recede
// behind them. It is drawing code only: the caller says what the actions are
// and runs them through Run, so no block type owns a private overlay look.
package blockactions

import (
	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/actionbutton"
)

const (
	// DefaultPadding is the inset from the block's top and right edges when
	// Model.Padding is left zero.
	DefaultPadding float32 = 8
	// Gap is the room between two buttons. Six DIPs keeps a row of three
	// compact while their circular edges stay apart.
	Gap float32 = 6
	// DefaultSize is the diameter of a block action disc. It is also the hit
	// target: 26 DIP is a comfortable pointer target and leaves the glyph
	// just under half of the disc.
	DefaultSize float32 = 26
	// ScrimLight and ScrimDark are how much black the block takes while its
	// controls show: the block recedes a step without going flat, and the
	// disc's shadow reads against a surface that has stepped back.
	ScrimLight float32 = 0.07
	ScrimDark  float32 = 0.20
)

// Action is one thing a block offers while it is hovered or selected.
type Action struct {
	ID     string // stable across frames, unique in the row
	Label  string
	Icon   *ui.SVG
	Danger bool
	Run    func()
}

// Model is a block's action row.
type Model struct {
	// Bounds is the block's box in the caller's coordinate space; the actions
	// sit at its top-right corner, inset by Padding. Render places them in an
	// Overlay, so that space is the window's DIPs: a caller that scrolls its
	// blocks converts their box before calling.
	Bounds  ui.Rect
	Actions []Action
	// Dark is the appearance the block is drawn on: the buttons take it even
	// when the theme around them has not caught up.
	Dark bool
	// Frost is the surface a paper button wears: paper on flat paper, glass
	// where the row floats over a picture or another backdrop. The solid
	// emphasis is opaque and ignores it.
	Frost actionbutton.Frost
	// Visible is the hover state the caller reads this frame. Opacity carries
	// the fade; a caller that keeps the row for the fade-out also sets Inert,
	// so the leaving buttons cannot take a press.
	Visible bool
	// Opacity fades the row and its scrim together. Zero means one, for a
	// caller that has no fade; a fading caller passes the value it computed.
	Opacity float32
	// Inert makes the row ignore the pointer while it fades out.
	Inert   bool
	Padding float32 // 0 = DefaultPadding
	Size    float32 // 0 = DefaultSize
	// Scrim paints a low-alpha wash over ScrimBounds before the row, so the
	// block recedes under its controls. ScrimBounds is the block's own box
	// when it differs from Bounds (a picture's row sits on the bitmap, but its
	// block is the column-wide slot); zero uses Bounds. ScrimRadius matches
	// the block's corner, and Clip limits the wash to the visible part of a
	// scrolled block, zero meaning no clip.
	Scrim       bool
	ScrimBounds ui.Rect
	ScrimRadius float32
	Clip        ui.Rect
}

// Render draws the block's actions in one row at the block's top-right corner,
// right to left as they are listed, and reports whether any was clicked.
// Opacity fades the row and the scrim together; a caller keeping the row for
// its fade-out passes the value it computed and sets Inert.
//
// It draws nothing when the block is not Visible or has no actions. Dark is
// the appearance the caller sees the block on: the buttons take it even when
// the surrounding theme has not caught up, while the caller's accent and
// danger colours still come from its theme.
func Render(c *ui.Context, m Model) bool {
	if !m.Visible || len(m.Actions) == 0 || m.Bounds.W <= 0 || m.Bounds.H <= 0 {
		return false
	}
	padding := m.Padding
	if padding <= 0 {
		padding = DefaultPadding
	}
	size := blockActionSize(m.Size)
	rowWidth := float32(len(m.Actions))*size + float32(len(m.Actions)-1)*Gap
	left := m.Bounds.X + m.Bounds.W - padding - rowWidth
	top := m.Bounds.Y + padding
	opacity := m.Opacity
	if opacity <= 0 {
		opacity = 1
	}
	opacity = min(opacity, 1)

	clicked := false
	ui.Overlay(c, func() {
		if m.Scrim {
			blockScrim(c, m, opacity)
		}
		// The buttons read their paper, ink and border from the theme. Turn
		// the caller's theme to the block's appearance for the row, and leave
		// the frame transparent: a Themed fills with the theme's background by
		// default, which would paint over the block it decorates.
		t := *c.Theme()
		t.Dark = m.Dark
		frame := ui.Themed(c, &t).Absolute().Left(left).Top(top).
			Width(rowWidth).Height(size).Background(ui.Transparent).Opacity(opacity)
		if m.Inert {
			frame = frame.IgnoreInput(true)
		}
		frame.Children(func() {
			// Reverse, so the first action listed is the rightmost: a block's
			// first action is its primary one, nearest the corner.
			row := ui.Row(c).Width(rowWidth).Height(size).Gap(Gap).
				AlignItems(ui.Center).Reverse()
			row.Children(func() {
				for _, action := range m.Actions {
					action := action
					button := actionbutton.Render(c, actionbutton.Model{
						Key:      action.ID,
						Icon:     action.Icon,
						Label:    action.Label,
						Shape:    actionbutton.Circle,
						Emphasis: actionbutton.Solid,
						Size:     size,
						Frost:    m.Frost,
						Danger:   action.Danger,
						OnClick: func() {
							clicked = true
							if action.Run != nil {
								action.Run()
							}
						},
					})
					button.Shrink(0)
				}
			})
		})
	})
	return clicked
}

// blockActionSize returns the diameter a caller's layout should reserve,
// defaulting like Model.Size.
func blockActionSize(dip float32) float32 {
	if dip <= 0 {
		return DefaultSize
	}
	return dip
}

// blockScrim paints the block's own wash: ScrimBounds (or Bounds) intersected
// with Clip, at the corner radius the block wears. A clip that cuts the
// block's edge drops the radius, because a corner drawn at the cut would
// round a corner the block does not have.
func blockScrim(c *ui.Context, m Model, opacity float32) {
	box := m.Bounds
	if m.ScrimBounds.W > 0 && m.ScrimBounds.H > 0 {
		box = m.ScrimBounds
	}
	radius := m.ScrimRadius
	if m.Clip.W > 0 && m.Clip.H > 0 {
		clipped := intersect(box, m.Clip)
		if clipped != box {
			radius = 0
		}
		box = clipped
	}
	if box.W <= 0 || box.H <= 0 {
		return
	}
	ui.Box(c).Absolute().Left(box.X).Top(box.Y).Width(box.W).Height(box.H).
		Radius(radius).
		Background(ui.RGBA(0, 0, 0, scrimAlpha(m.Dark)*opacity)).
		IgnoreInput(true)
}

// scrimAlpha is the wash's alpha at full reveal.
func scrimAlpha(dark bool) float32 {
	if dark {
		return ScrimDark
	}
	return ScrimLight
}

// intersect returns the overlap of a and b.
func intersect(a, b ui.Rect) ui.Rect {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: max(x1-x0, 0), H: max(y1-y0, 0)}
}
