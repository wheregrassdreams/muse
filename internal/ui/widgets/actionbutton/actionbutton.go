// Package actionbutton draws the small control a block floats over its own
// face: one 24 DIP mark, or a text chip of the same height, with the plate
// that separates it from what is under it. It is drawing code only, so every
// block's actions look the same.
//
// The rank is the inspector's row action — 24 DIP square, a 6 DIP corner, a
// 14 DIP registered glyph at 2.0 stroke — one step under the page's 28 DIP
// chrome. A block action is the only control in that rank that floats over
// content, so it keeps a plate: the page's paper on the page and in a panel,
// and the over-media plate (black 62 %, white 92 % ink) over a picture, where
// the backdrop is not ours and a paper chip's shape would vanish on a bright
// photograph. There is no glass material here: the plate is a flat fill whose
// ink is a fixed value, so the glyph's contrast does not depend on the pixels
// behind it.
package actionbutton

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Shape is the corner of a button: a squircle for a generic action, a circle
// for the one button a surface offers on its own (a plus, a close).
type Shape uint8

const (
	Squircle Shape = iota
	Circle
)

// Plate is the surface a block action sits on. It is the separator that makes
// "over the block's face" legal: paper where the backdrop is the page, panel
// or grid; the over-media plate where the backdrop is a picture.
type Plate uint8

const (
	// PlatePaper is the paper plate: the fill §16 already specified for a
	// block action, now at the row-action's square. It is correct on the
	// page, inside a panel and over a table, because the backdrop there is
	// the app's own paper.
	PlatePaper Plate = iota
	// PlateMedia is the over-media plate: a fixed black fill and fixed white
	// ink, so the control keeps its contrast over a white sky as well as a
	// dark one. It is the lightbox's own dark surface at control size.
	PlateMedia
)

const (
	// DefaultSize is the side of a button whose Model.Size is left zero: the
	// row-action rank the inspector's row actions use, and the smallest
	// square that is also a legal pointer target (WCAG 2.2 SC 2.5.8).
	DefaultSize float32 = 24
	// IconSize is the side of the icon inside it. At 14 DIP a 1.5 stroke
	// would be 0.875 DIP — a hairline — so the glyph comes from the
	// registered set at 2.0, not from icons.Fine.
	IconSize float32 = 14
	// RadiusDivisor rounds a squircle's corner to a quarter of its side: 6 DIP
	// on the default 24.
	RadiusDivisor float32 = 4

	// FillOpacity is how much of the block shows through the paper plate.
	// Without a backdrop blur this translucency is what makes the button sit
	// in the content instead of on it.
	FillOpacity float32 = 0.72
	// HoverOpacity and PressedOpacity lift the fill rather than tint it: the
	// paper turns more solid, which reads as light on both appearances.
	HoverOpacity   float32 = 0.88
	PressedOpacity float32 = 0.96

	// MediaFillOpacity and MediaPressedFillOpacity are the over-media
	// plate's black fill; MediaInkOpacity is its white ink at rest and
	// MediaHoverInkOpacity under the pointer. The pair is fixed: composited
	// over a white photograph the fill is 97 and the ink 242 (5.56:1), over
	// mid grey 104/242 (4.55:1 at worst), over black 0/235 (17.9:1).
	MediaFillOpacity        float32 = 0.62
	MediaPressedFillOpacity float32 = 0.68
	MediaInkOpacity         float32 = 0.92
	MediaHoverInkOpacity    float32 = 1
	// MediaBorderOpacity is the hairline that holds the plate's shape on any
	// backdrop without reading as a second ring.
	MediaBorderOpacity float32 = 0.12

	// SelectedOpacity is the accent's share of a selected button's fill; the
	// hover and pressed values deepen it. A selected mark's ink is the accent
	// too; a selected text chip keeps text ink, which is the only value that
	// clears the 4.5:1 words floor on paper.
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

	// ChipTextSize and ChipTextWeight are the text chip's rank: the same
	// 24 DIP height and 6 DIP corner as a mark, with words instead of a glyph
	// where §24c calls for a noun (a language) or a named mode.
	ChipTextSize   float32 = 12
	ChipTextWeight int     = 500
	// ChipPaddingX is the room a text chip keeps beside its word. It is on the
	// 4 DIP grid and keeps the chip from reading as a squeezed mark.
	ChipPaddingX float32 = 8
)

// Model is one button: its icon, its accessible name, and how it reads.
type Model struct {
	Key      string // stable across frames
	Icon     *ui.SVG
	Label    string // accessible name and tooltip
	Shape    Shape
	Size     float32 // 0 = DefaultSize
	Plate    Plate
	Selected bool
	Danger   bool
	OnClick  func()
}

// Chip is one text control: the same family and plate as a mark, with a word
// instead of a glyph. It is the code fence's language and a mode toggle.
type Chip struct {
	Key      string
	Text     string // the word the chip shows
	Label    string // accessible name; falls back to Text
	Tooltip  string // defaults to Label
	Plate    Plate
	Selected bool
	Size     float32 // height; 0 = DefaultSize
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

// ChipWidth is the room a text chip needs: its word at the chip's text rank,
// plus the padding on either side.
func ChipWidth(text string) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	w, _ := c.MeasureText(0, chipSpan(text))
	return w + 2*ChipPaddingX
}

// Width is the room one action needs in a row: a mark's square, or a text
// chip's measured word.
func Width(text string, size float32) float32 {
	if text != "" {
		return ChipWidth(text)
	}
	return Size(size)
}

// chipSpan is the text style every text chip measures and draws with, so the
// width a row reserves and the word it paints cannot drift.
func chipSpan(text string) ui.Span {
	return ui.Span{Text: text, Style: style.Of(style.FontSize(ChipTextSize), style.FontWeight(style.Weight(ChipTextWeight)))}
}

// Render draws the button. It keeps no state of its own: colours and hover
// come from the toolkit's button under the caller's theme, and OnClick runs as
// the frame that saw the click builds the button, so a caller composing
// buttons can react in the same pass. The returned element is the button
// itself: position it (Absolute, Top) or put it in a row.
func Render(m Model) ui.Element {
	c := ui.Current()
	size := Size(m.Size)
	t := c.Theme()
	dark := t.Dark

	fill, ink, border := plate(t, m.Plate, m.Selected)

	// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(m.Shape.radius(size)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(shadow(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Style(style.Width(size), style.Height(size), style.Padding(0), style.Justify(style.Center), style.Align(style.Center), style.Radius(m.Shape.radius(size)), style.Shadow(style.BoxShadow{X: 0, Y: ShadowOffset, Blur: ShadowBlur, Spread: 0, Color: shadow(dark)}), style.Cursor(style.CursorPointer)).Focusable().FocusRing(false).
		Role(ui.RoleButton).
		AccessSelected(m.Selected).
		Label(m.Label)
	if m.Key != "" {
		b = b.Key(m.Key)
	}
	if m.Label != "" {
		b = b.Tooltip(m.Label)
	}

	switch {
	case m.Plate == PlateMedia:
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if b.Pressed() {
			fill = style.RGBA(0, 0, 0, MediaPressedFillOpacity)
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = style.RGBA(255, 255, 255, MediaHoverInkOpacity)
		}
	case m.Selected:
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case b.Pressed():
			fill, border = style.Palette.Accent.Alpha(SelectedPressedOpacity), style.Palette.Accent.Alpha(SelectedBorderOpacity)
		case b.Hovered():
			fill, border = style.Palette.Accent.Alpha(SelectedHoverOpacity), style.Palette.Accent.Alpha(SelectedBorderOpacity)
		}
	case m.Danger:
		paper := surface(dark)
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case b.Pressed():
			fill, border = paper.Mix(t.Danger, DangerPressedTint).Alpha(PressedOpacity), style.Palette.Danger.Alpha(DangerBorderTint)
		case b.Hovered():
			fill, border = paper.Mix(t.Danger, DangerHoverTint).Alpha(HoverOpacity), style.Palette.Danger.Alpha(DangerBorderTint)
		}
	default:
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case b.Pressed():
			fill = surface(dark).Alpha(PressedOpacity)
		case b.Hovered():
			fill = surface(dark).Alpha(HoverOpacity)
		}
	}
	if m.Danger {
		// Danger owns the ink even when selected: the red must never hide.
		ink = style.Palette.Danger
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(fill).Border(BorderWidth, border)

	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(m.Icon).Style(style.Width(IconSize), style.Height(IconSize), style.TextColor(ink))
	})

	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() && m.OnClick != nil {
		m.OnClick()
	}
	return b
}

// RenderChip draws one text control in the same family as a mark: the same
// height, corner, plate and focus behaviour, with a word where the glyph
// would be. A selected chip keeps text ink — accent ink on paper measures
// 3.93:1, under the 4.5:1 words floor — and says the state with the accent
// fill and border instead.
func RenderChip(m Chip) ui.Element {
	c := ui.Current()
	height := Size(m.Size)
	width := ChipWidth(m.Text)
	t := c.Theme()
	dark := t.Dark

	fill, ink, border := plate(t, m.Plate, m.Selected)
	if m.Plate == PlatePaper {
		ink = theme.TextMuted(dark)
		if m.Selected {
			ink = theme.SidebarText(dark)
		}
	}

	label := m.Label
	if label == "" {
		label = m.Text
	}
	tooltip := m.Tooltip
	if tooltip == "" {
		tooltip = label
	}

	// TODO(mygo 1.0): .Size(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(height / RadiusDivisor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(shadow(dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(m.Key).Style(style.Width(width), style.Height(height), style.Padding(0), style.Justify(style.Center), style.Align(style.Center), style.Radius(height/RadiusDivisor), style.Shadow(style.BoxShadow{X: 0, Y: ShadowOffset, Blur: ShadowBlur, Spread: 0, Color: shadow(dark)}), style.Cursor(style.CursorPointer)).Focusable().FocusRing(false).
		Role(ui.RoleButton).
		AccessSelected(m.Selected).
		Label(label).Tooltip(tooltip)

	switch {
	case m.Plate == PlateMedia:
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if b.Pressed() {
			fill = style.RGBA(0, 0, 0, MediaPressedFillOpacity)
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			ink = style.RGBA(255, 255, 255, MediaHoverInkOpacity)
		}
	case m.Selected:
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case b.Pressed():
			fill, border = style.Palette.Accent.Alpha(SelectedPressedOpacity), style.Palette.Accent.Alpha(SelectedBorderOpacity)
		case b.Hovered():
			fill, border = style.Palette.Accent.Alpha(SelectedHoverOpacity), style.Palette.Accent.Alpha(SelectedBorderOpacity)
		}
	default:
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case b.Pressed():
			fill = surface(dark).Alpha(PressedOpacity)
		case b.Hovered():
			fill = surface(dark).Alpha(HoverOpacity)
		}
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(fill).Border(BorderWidth, border)

	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(m.Text).Style(style.FontSize(ChipTextSize), style.FontWeight(style.Weight(ChipTextWeight)), style.SingleLine(true), style.TextColor(ink))
	})

	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() && m.OnClick != nil {
		m.OnClick()
	}
	return b
}

// plate returns a button's resting fill, ink and border for its plate and
// state. A selected mark takes the accent ink; a selected text chip overrides
// it with text ink in RenderChip.
func plate(t *ui.Theme, p Plate, selected bool) (fill, ink, border style.Color) {
	dark := t.Dark
	if p == PlateMedia {
		return style.RGBA(0, 0, 0, MediaFillOpacity),
			style.RGBA(255, 255, 255, MediaInkOpacity),
			style.RGBA(255, 255, 255, MediaBorderOpacity)
	}
	fill, ink, border = surface(dark).Alpha(FillOpacity), theme.SidebarIcon(dark), theme.PaperBorder(dark)
	if selected {
		fill, ink, border = t.Accent.Alpha(SelectedOpacity), t.Accent, t.Accent.Alpha(SelectedBorderOpacity)
	}
	return fill, ink, border
}

// radius is the corner for a button of side size: half of it for a circle, a
// quarter for a squircle.
func (s Shape) radius(size float32) float32 {
	if s == Circle {
		return size / 2
	}
	return size / RadiusDivisor
}

// surface is the paper the button is made of. In the dark appearance Paper is
// the editor's own #202020, so the button lifts off it a little; in the light
// one Paper already sits just above the page.
func surface(dark bool) style.Color {
	if dark {
		return theme.Paper(true).Mix(style.RGB(255, 255, 255), DarkPaperLift)
	}
	return theme.Paper(false)
}

// shadow is the soft lift under the button: one DIP down, two of blur, never
// past what a hairline border can carry.
func shadow(dark bool) style.Color {
	if dark {
		return style.RGBA(0, 0, 0, DarkShadowAlpha)
	}
	return style.RGBA(0, 0, 0, LightShadowAlpha)
}
