package floattoolbar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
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
func barButton(b Button, th provider.Theme) ui.Element {
	ctx := ui.Current()
	label := b.Label
	if label == "" {
		// A chip's word is already the control's name, as
		// actionbutton.Chip.Label falls back to Text. An icon-only button
		// still needs its caller's Label: a glyph is not a word.
		label = b.Text
	}
	// Hover and press are style states in v1: the same ladder barPaint
	// already chose per frame, resolved by the toolkit as the pointer
	// arrives, without a poll the view would have to re-run to see.
	restFill, restInk := barPaint(ctx.Theme(), th, b, false, false)
	hoverFill, hoverInk := barPaint(ctx.Theme(), th, b, true, false)
	pressFill, pressInk := barPaint(ctx.Theme(), th, b, true, true)

	attrs := []s.Attr{
		s.Width(ButtonWidth(b)), s.Height(ChipSize), s.Padding(0),
		s.Justify(s.Center), s.Align(s.Center), s.Radius(ChipRadius),
		s.Cursor(s.CursorPointer), s.Background(restFill),
	}
	if hoverFill != restFill {
		attrs = append(attrs, s.Hover(s.Background(hoverFill)))
	}
	if pressFill != restFill {
		attrs = append(attrs, s.Pressed(s.Background(pressFill)))
	}

	el := ui.ButtonBase().Key(b.ID).Style(attrs...).Focusable().FocusRing(false).Group().
		Role(ui.RoleButton).
		AccessSelected(b.Active).
		Label(label)
	if label != "" {
		// On a text chip the word is visible, so the tooltip is the
		// accessible name rather than a second label; on a mark it is where
		// the word lives for a transient control.
		el = el.Tooltip(label)
	}
	if b.Run != nil {
		el = el.OnClick(b.Run)
	}

	// The word or glyph takes the state's ink through the button's group,
	// so the chip's wash and its ink always change together.
	inkStyle := func(ink s.Color) []s.Attr {
		out := []s.Attr{s.TextColor(ink)}
		if hoverInk != ink {
			out = append(out, s.GroupHover(s.TextColor(hoverInk)))
		}
		if pressInk != ink {
			out = append(out, s.GroupPressed(s.TextColor(pressInk)))
		}
		return out
	}
	el.Children(func() {
		if b.Text != "" {
			// The measured span and the painted span are one style, so the
			// box BarSize reserved and the word drawn inside it cannot drift.
			ui.Text(b.Text).Style(append(inkStyle(restInk), s.FontSize(actionbutton.ChipTextSize), s.FontWeight(s.Weight(
				actionbutton.ChipTextWeight)), s.SingleLine(true))...)
			return
		}
		ui.Icon(b.Icon).Style(append(inkStyle(restInk), s.Width(IconSize), s.Height(IconSize))...)
	})
	return el
}

// barPaint is the shared state ladder for both shapes. A mark reads the glyph
// inks (SidebarIcon, stepping to SidebarIconActive under the pointer); a text
// chip reads SidebarText at rest too, because a word needs the text rank's
// contrast rather than a glyph's quieter one. Selection, hover, press and
// danger are otherwise one ladder for both.
func barPaint(t *ui.Theme, th provider.Theme, b Button, hovered, pressed bool) (fill, ink s.Color) {
	words := b.Text != ""
	fill = s.Transparent
	ink = th.SidebarIcon(true)
	if words {
		ink = th.SidebarText(true)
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
		fill = th.SidebarSelected(true)
		ink = th.SidebarText(true)
	case hovered:
		fill = th.RowSelected(true)
		if !words {
			ink = th.SidebarIconActive(true)
		}
	}
	if pressed && !b.Active {
		// A press deepens the hover's own wash rather than inventing a third
		// one: the bar has two states, and the press is the second one held.
		fill = th.SidebarSelected(true)
	}
	return fill, ink
}
