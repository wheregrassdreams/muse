// Package actionbutton draws the small icon button that block chrome floats
// over a block: nearly round for a generic action, a circle for the one button
// a surface offers on its own, such as a plus or a close. It is drawing code
// only, so every block's overlay buttons look the same.
//
// The look is Craft's: a light, translucent squircle with a hairline border, a
// very soft shadow and a thin icon, flat on the page rather than a chip. Craft
// blurs what shows through the button, and the toolkit cannot: Blur(sigma)
// blurs an element's own content and Context.Vibrancy() is the window's
// material, with no backdrop blur in between. So the button is the theme's
// paper at 72% over whatever the block paints, and the shadow supplies the
// rest of the separation.
package actionbutton

import (
	"github.com/egoist/mygo/ui"
	"muse/theme"
)

// Shape is the corner of a button: a squircle for a generic action, a circle
// for the one button a surface offers on its own (a plus, a close).
type Shape uint8

const (
	Squircle Shape = iota
	Circle
)

const (
	// DefaultSize is the side of a button whose Model.Size is left zero.
	DefaultSize float32 = 30
	// IconSize is the side of the icon inside it: a 24-unit lucide asset at 16
	// DIPs, a thin one (icons.Fine), reads as a line rather than a shape.
	IconSize float32 = 16
	// RadiusDivisor rounds a squircle's corner to a third of its side: 10 DIP
	// on the default 30, as Craft's near-round buttons do.
	RadiusDivisor float32 = 3

	// FillOpacity is how much of the block shows through the paper. Without a
	// backdrop blur this translucency, not a frosted material, is what makes
	// the button sit in the content instead of on it.
	FillOpacity float32 = 0.72
	// HoverOpacity and PressedOpacity lift the fill rather than tint it: the
	// paper turns more solid, which reads as light on both appearances.
	HoverOpacity   float32 = 0.88
	PressedOpacity float32 = 0.96

	// SelectedOpacity is the accent's share of a selected button's fill; the
	// hover and pressed values deepen it. A selected button's ink is the
	// accent too, where a muted grey would disappear.
	SelectedOpacity        float32 = 0.12
	SelectedHoverOpacity   float32 = 0.18
	SelectedPressedOpacity float32 = 0.24
	SelectedBorderOpacity  float32 = 0.30

	// DangerHoverTint mixes the danger colour into the paper on hover and
	// press, so a destructive action says so before it is used.
	DangerHoverTint   float32 = 0.14
	DangerPressedTint float32 = 0.22
	DangerBorderTint  float32 = 0.35

	// BorderWidth is the hairline: enough to hold the shape on a photograph,
	// not enough to read as a chip.
	BorderWidth float32 = 1
	// ShadowOffset, ShadowBlur and the shadow colours keep the lift small and
	// soft; the dark appearance needs a stronger black to show at all.
	ShadowOffset     float32 = 1
	ShadowBlur       float32 = 2
	LightShadowAlpha float32 = 0.12
	DarkShadowAlpha  float32 = 0.35
	// DarkPaperLift brightens theme.Paper in the dark appearance until the
	// button reads as a raised surface on a #202020 block rather than a hole.
	DarkPaperLift float32 = 0.06
)

// Model is one button: its icon, its accessible name, and how it reads.
type Model struct {
	Key      string // stable across frames
	Icon     *ui.SVG
	Label    string // accessible name and tooltip
	Shape    Shape
	Size     float32 // 0 = DefaultSize
	Selected bool
	Danger   bool
	OnClick  func()
}

// Size returns the size a caller's layout should reserve for a button of dip
// DIPs, defaulting like Model.Size.
func Size(dip float32) float32 {
	if dip <= 0 {
		return DefaultSize
	}
	return dip
}

// Render draws the button. It keeps no state of its own: colours and hover
// come from the toolkit's button under the caller's theme, and OnClick runs as
// the frame that saw the click builds the button, so a caller composing
// buttons can react in the same pass. The returned element is the button
// itself: position it (Absolute, Top) or put it in a row.
func Render(c *ui.Context, m Model) ui.Element {
	size := Size(m.Size)
	t := c.Theme()
	dark := t.Dark

	paper := surface(dark)
	fill, opacity := paper, FillOpacity
	ink := theme.SidebarIcon(dark)
	border := theme.PaperBorder(dark)

	if m.Selected {
		// The selection is the state; the accent says it, as it does on a
		// selected row, with the icon on the accent to stay legible.
		fill, opacity, ink = t.Accent, SelectedOpacity, t.Accent
		border = t.Accent.Alpha(SelectedBorderOpacity)
	}
	if m.Danger {
		// Danger owns the ink even when selected: the red must never hide.
		ink = t.Danger
	}

	b := ui.ButtonBase(c).Size(size, size).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).
		Radius(m.Shape.radius(size)).
		Shadow(0, ShadowOffset, ShadowBlur, 0, shadow(dark)).
		Focusable().FocusRing(false).
		Role(ui.RoleButton).
		Cursor(ui.CursorPointer).
		Label(m.Label)
	if m.Key != "" {
		b = b.Key(m.Key)
	}
	if m.Label != "" {
		b = b.Tooltip(m.Label)
	}

	switch {
	case m.Selected:
		switch {
		case b.Pressed():
			opacity = SelectedPressedOpacity
		case b.Hovered():
			opacity = SelectedHoverOpacity
		}
	case m.Danger:
		switch {
		case b.Pressed():
			fill, opacity = paper.Mix(t.Danger, DangerPressedTint), PressedOpacity
			border = t.Danger.Alpha(DangerBorderTint)
		case b.Hovered():
			fill, opacity = paper.Mix(t.Danger, DangerHoverTint), HoverOpacity
			border = t.Danger.Alpha(DangerBorderTint)
		}
	default:
		switch {
		case b.Pressed():
			opacity = PressedOpacity
		case b.Hovered():
			opacity = HoverOpacity
		}
	}
	b.Background(fill.Alpha(opacity)).Border(BorderWidth, border)

	b.Children(func() {
		ui.Icon(c, m.Icon).Size(IconSize, IconSize).TextColor(ink)
	})

	if b.Clicked() && m.OnClick != nil {
		m.OnClick()
	}
	return b
}

// radius is the corner for a button of side size: half of it for a circle, a
// third for a squircle.
func (s Shape) radius(size float32) float32 {
	if s == Circle {
		return size / 2
	}
	return size / RadiusDivisor
}

// surface is the paper the button is made of. In the dark appearance Paper is
// the editor's own #202020, so the button lifts off it a little; in the light
// one Paper already sits just above the page.
func surface(dark bool) ui.Color {
	if dark {
		return theme.Paper(true).Mix(ui.RGB(255, 255, 255), DarkPaperLift)
	}
	return theme.Paper(false)
}

// shadow is the soft lift under the button: one DIP down, two of blur, never
// past what a hairline border can carry.
func shadow(dark bool) ui.Color {
	if dark {
		return ui.RGBA(0, 0, 0, DarkShadowAlpha)
	}
	return ui.RGBA(0, 0, 0, LightShadowAlpha)
}
