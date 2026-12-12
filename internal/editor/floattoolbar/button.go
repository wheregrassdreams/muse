package floattoolbar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
)

// A text chip carries danger in its wash rather than in its word. The theme's
// danger red is #dc2626 in the light appearance and #ef4444 in the dark one;
// over the bar's Slot(true) #262626 they measure 3.1:1 and 4.0:1, both under
// the 4.5:1 words floor. A 14 DIP glyph can lean on its shape, a 12 DIP word
// cannot, so the chip paints the mark's own danger tint from the first frame
// and keeps SidebarText words: white over rest, hover and press is above
// 10:1. Hover and press deepen the same wash, as a mark's danger does.
const (
	dangerTextRestTint    float32 = actionbutton.DangerHoverTint
	dangerTextHoverTint   float32 = actionbutton.DangerPressedTint
	dangerTextPressedTint float32 = 0.30
)

// barButton draws one control on the bar: a mark or a text chip. It is the
// family's own rank, not the block action's paper plate: the bar is already
// the surface, so a button is transparent until the pointer or the selection
// lifts it. The lift is a neutral white wash in both appearances — the same
// direction every selected surface in the app takes, just on a dark ground —
// and the accent stays out of it, because alignment is a state being checked
// while the accent already means selection and the insertion bar.
func barButton(b Button) ui.Element {
	ctx := ui.Current()
	label := b.Label
	if label == "" {
		// A chip's word is already the control's name, as
		// actionbutton.Chip.Label falls back to Text. An icon-only button
		// still needs its caller's Label: a glyph is not a word.
		label = b.Text
	}
	el := ui.ButtonBase().Key(b.ID).
		Style(s.Width(ButtonWidth(b)), s.Height(ChipSize), s.Padding(0), s.Justify(s.Center), s.Align(s.Center), s.Radius(ChipRadius), s.Cursor(s.CursorPointer)).Focusable().FocusRing(false).
		Role(ui.RoleButton).
		AccessSelected(b.Active).
		Label(label)
	if label != "" {
		// On a text chip the word is visible, so the tooltip is the
		// accessible name rather than a second label; on a mark it is where
		// the word lives for a transient control.
		el = el.Tooltip(label)
	}

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	fill, ink := barPaint(ctx.Theme(), b, el.Hovered(), el.Pressed())
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	el = el.Background(fill)
	el.Children(func() {
		if b.Text != "" {
			// The measured span and the painted span are one style, so the
			// box BarSize reserved and the word drawn inside it cannot drift.
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(b.Text).Style(s.FontSize(actionbutton.ChipTextSize), s.FontWeight(s.Weight(
				actionbutton.ChipTextWeight)), s.SingleLine(true), s.TextColor(ink))
			return
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(b.Icon).Style(s.Width(IconSize), s.Height(IconSize), s.TextColor(ink))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if el.Clicked() && b.Run != nil {
		b.Run()
	}
	return el
}

// barPaint is the shared state ladder for both shapes. A mark reads the glyph
// inks (SidebarIcon, stepping to SidebarIconActive under the pointer); a text
// chip reads SidebarText at rest too, because a word needs the text rank's
// contrast rather than a glyph's quieter one. Selection, hover, press and
// danger are otherwise one ladder for both.
func barPaint(t *ui.Theme, b Button, hovered, pressed bool) (fill, ink s.Color) {
	words := b.Text != ""
	fill = s.Transparent
	ink = theme.SidebarIcon(true)
	if words {
		ink = theme.SidebarText(true)
	}
	switch {
	case b.Danger && words:
		fill = t.Danger.Alpha(dangerTextRestTint)
		switch {
		case pressed:
			fill = t.Danger.Alpha(dangerTextPressedTint)
		case hovered:
			fill = t.Danger.Alpha(dangerTextHoverTint)
		}
		return fill, ink
	case b.Danger:
		// Danger owns the ink even while hovered: the red must never hide,
		// and the wash behind it says the press is the destructive one.
		ink = t.Danger
		if hovered || pressed {
			fill = t.Danger.Alpha(actionbutton.DangerHoverTint)
		}
	case b.Active:
		fill = theme.SidebarSelected(true)
		ink = theme.SidebarText(true)
	case hovered:
		fill = theme.RowSelected(true)
		if !words {
			ink = theme.SidebarIconActive(true)
		}
	}
	if pressed && !b.Active {
		// A press deepens the hover's own wash rather than inventing a third
		// one: the bar has two states, and the press is the second one held.
		fill = theme.SidebarSelected(true)
	}
	return fill, ink
}
