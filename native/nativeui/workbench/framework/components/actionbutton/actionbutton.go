// Package actionbutton draws the small icon button that block chrome floats
// over a block: nearly round for a generic action, a circle for the one button
// a surface offers on its own, such as a plus or a close. It is drawing code
// only, so every block's overlay buttons look the same.
//
// The look is Craft's: a light, translucent squircle with a hairline border, a
// very soft shadow and a thin icon, flat on the page rather than a chip. On
// paper the button is the theme's paper at 72% over whatever the block paints,
// with the shadow supplying the rest of the separation. Where it floats over a
// photo or a dark backdrop, Frost swaps that fill for the glass material,
// which blurs and tones what is under it so the button keeps its legibility.
//
// Emphasis solid turns the button over: an opaque circle filled with the
// page's heading ink, the glyph cut out of the paper, and one soft shadow. It
// is the block action row's mark: a small object floating over the block
// rather than a chip laid on it, and it needs no border for its edge.
package actionbutton

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"muse/theme"
)

// Shape is the corner of a button: a squircle for a generic action, a circle
// for a round mark.
type Shape uint8

const (
	Squircle Shape = iota
	Circle
)

// Emphasis is how a button sits on its surface: the paper chip the app's
// toolbars wear, or the solid inverted mark a block's actions wear.
type Emphasis uint8

const (
	// Paper is the translucent paper chip, with its hairline and glass option.
	Paper Emphasis = iota
	// Solid is an opaque inverted disc: dark in the light appearance and
	// light in the dark one, with the page's paper showing through the glyph.
	Solid
)

// Frost is how a button's surface relates to what is under it: paper, or glass
// that blurs the page behind it.
type Frost uint8

const (
	// FrostNone is the paper fill every caller on flat paper keeps: the
	// toolkit's glass would be invisible there and cost a frame's blur.
	FrostNone Frost = iota
	// FrostRegular frosts and tones what is behind the button, for a row over
	// a table or the page.
	FrostRegular
	// FrostClear barely blurs or tones, for a row over a photograph or video
	// where the picture itself supplies the contrast.
	FrostClear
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
	// the button sit in the content instead of on it; it is also the base the
	// tint of a frosted button starts from.
	FillOpacity float32 = 0.72
	// HoverOpacity and PressedOpacity lift the fill rather than tint it: the
	// paper turns more solid, which reads as light on both appearances.
	HoverOpacity   float32 = 0.88
	PressedOpacity float32 = 0.96

	// FrostHoverLift and FrostPressedLift deepen a frosted button's tint a
	// little: glass has no opaque fill to raise, and Interactive grows the
	// pane on its own, so the tint only needs to say the pointer is there.
	FrostHoverLift   float32 = 0.04
	FrostPressedLift float32 = 0.08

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

	// SolidIconRatio is the glyph's side as a share of a solid button's
	// diameter: a little under half, so the disc has generous padding around
	// the mark and reads as one object. The 26 DIP block disc takes a 12.5
	// DIP glyph.
	SolidIconRatio float32 = 0.48
	// The solid disc's lift: down two, six of blur, shrunk a DIP so the
	// shadow hugs the circle instead of spreading into a second edge.
	SolidShadowOffset     float32 = 2
	SolidShadowBlur       float32 = 6
	SolidShadowSpread     float32 = -1
	SolidLightShadowAlpha float32 = 0.20
	SolidDarkShadowAlpha  float32 = 0.45
	// SolidHoverLift and SolidPressedLift mix the glyph's paper into the
	// disc, so hover reads as a little more light on the mark rather than as
	// a second fill or a border.
	SolidHoverLift   float32 = 0.07
	SolidPressedLift float32 = 0.13
)

// Model is one button: its icon, its accessible name, and how it reads.
type Model struct {
	Key      string // stable across frames
	Icon     *ui.SVG
	Label    string // accessible name and tooltip
	Shape    Shape
	Emphasis Emphasis
	Size     float32 // 0 = DefaultSize
	Frost    Frost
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
	solid := m.Emphasis == Solid
	if solid {
		fill, ink = solidFill(dark), solidInk(dark)
	}

	if !solid && m.Selected {
		// The selection is the state; the accent says it, as it does on a
		// selected row, with the icon on the accent to stay legible.
		fill, opacity, ink = t.Accent, SelectedOpacity, t.Accent
		border = t.Accent.Alpha(SelectedBorderOpacity)
	}
	if !solid && m.Danger {
		// Danger owns the ink even when selected: the red must never hide.
		ink = t.Danger
	}

	b := ui.ButtonBase(c).Size(size, size).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).
		Radius(m.Shape.radius(size)).
		Focusable().FocusRing(false).
		Role(ui.RoleButton).
		Cursor(ui.CursorPointer).
		Label(m.Label)
	if solid {
		b = b.Shadow(0, SolidShadowOffset, SolidShadowBlur, SolidShadowSpread, solidShadow(dark))
	} else {
		b = b.Shadow(0, ShadowOffset, ShadowBlur, 0, shadow(dark))
	}
	if m.Key != "" {
		b = b.Key(m.Key)
	}
	if m.Label != "" {
		b = b.Tooltip(m.Label)
	}

	switch {
	case solid:
		// The disc keeps its fill and only lets the glyph's paper in a
		// little: a second colour would read as a state chip on an object
		// that is meant to stay one object.
		switch {
		case b.Pressed():
			fill = fill.Mix(ink, SolidPressedLift)
		case b.Hovered():
			fill = fill.Mix(ink, SolidHoverLift)
		}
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
	if solid {
		b.Background(fill)
	} else if m.Frost == FrostNone {
		b.Background(fill.Alpha(opacity))
	} else {
		// Glass tints by its alpha, so the state lifts the tint where the
		// paper fill would turn more solid. The tint is the same colour as
		// the paper fill, accent or danger mix, which keeps a selected or
		// destructive button saying so over the glass.
		base := FillOpacity
		if m.Selected {
			base = SelectedOpacity
		}
		switch {
		case b.Pressed():
			base += FrostPressedLift
		case b.Hovered():
			base += FrostHoverLift
		}
		b.Material(glass.Glass{
			Style:       frostStyle(m.Frost),
			Tint:        fill.Alpha(min(base, 1)),
			Interactive: true,
		})
	}
	if !solid {
		b.Border(BorderWidth, border)
	}

	iconSize := IconSize
	if solid {
		iconSize = size * SolidIconRatio
	}
	b.Children(func() {
		ui.Icon(c, m.Icon).Size(iconSize, iconSize).TextColor(ink)
	})

	if b.Clicked() && m.OnClick != nil {
		m.OnClick()
	}
	return b
}

// frostStyle maps a button's Frost to the toolkit's glass material.
func frostStyle(f Frost) glass.Style {
	if f == FrostClear {
		return glass.Clear
	}
	return glass.Regular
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

// solidShadow is the one shadow under a solid disc. It is broader than the
// paper chip's because the disc is opaque and needs the lift to separate it
// from the block; the dark appearance needs more black for the same read.
func solidShadow(dark bool) ui.Color {
	if dark {
		return ui.RGBA(0, 0, 0, SolidDarkShadowAlpha)
	}
	return ui.RGBA(0, 0, 0, SolidLightShadowAlpha)
}

// solidFill is the disc's body: the content heading's ink, near-black on
// paper and near-white on the dark page. It is opaque, so the block never
// shows through the mark.
func solidFill(dark bool) ui.Color {
	c := theme.MarkdownColors(dark).Heading
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// solidInk is the glyph cut out of the disc: the page's paper, so the mark
// has the same contrast in both appearances.
func solidInk(dark bool) ui.Color {
	return theme.Paper(dark)
}
