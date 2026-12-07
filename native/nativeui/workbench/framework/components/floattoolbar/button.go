package floattoolbar

import (
	"github.com/egoist/mygo/ui"
	"muse/nativeui/workbench/framework/components/actionbutton"
	"muse/theme"
)

// barButton draws one chip on the bar. It is the family's own rank, not the
// block action's paper plate: the bar is already the surface, so a button is
// transparent until the pointer or the selection lifts it. The lift is a
// neutral white wash in both appearances — the same direction every selected
// surface in the app takes, just on a dark ground — and the accent stays out
// of it, because alignment is a state being checked while the accent already
// means selection and the insertion bar.
func barButton(ctx *ui.Context, b Button) ui.Element {
	el := ui.ButtonBase(ctx).Key(b.ID).
		Size(ChipSize, ChipSize).Padding(0).
		Justify(ui.Center).AlignItems(ui.Center).
		Radius(ChipRadius).
		Focusable().FocusRing(false).
		Role(ui.RoleButton).
		Cursor(ui.CursorPointer).
		AccessSelected(b.Active).
		Label(b.Label)
	if b.Label != "" {
		// The bar is icon-only; the word lives in the tooltip and the
		// accessible name, which is where a transient control belongs.
		el = el.Tooltip(b.Label)
	}

	// The bar is dark in both appearances, so the glyph ladder and the washes
	// are the dark appearance's own: the quiet and active sidebar inks, the
	// selected row's tint for the chip that stays, and the hover wash a row
	// takes. Nothing here is a new colour.
	fill := ui.Transparent
	ink := theme.SidebarIcon(true)
	switch {
	case b.Danger:
		// Danger owns the ink even while hovered: the red must never hide,
		// and the wash behind it says the press is the destructive one.
		ink = ctx.Theme().Danger
		if el.Hovered() || el.Pressed() {
			fill = ctx.Theme().Danger.Alpha(actionbutton.DangerHoverTint)
		}
	case b.Active:
		fill = theme.SidebarSelected(true)
		ink = theme.SidebarText(true)
	case el.Hovered():
		fill = theme.RowSelected(true)
		ink = theme.SidebarIconActive(true)
	}
	if el.Pressed() && !b.Active {
		// A press deepens the hover's own wash rather than inventing a third
		// one: the bar has two states, and the press is the second one held.
		fill = theme.SidebarSelected(true)
	}

	el = el.Background(fill)
	el.Children(func() {
		ui.Icon(ctx, b.Icon).Size(IconSize, IconSize).TextColor(ink)
	})
	if el.Clicked() && b.Run != nil {
		b.Run()
	}
	return el
}
