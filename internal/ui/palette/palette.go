// Package palette draws the card Quick Open and the command palette share: the
// scrim, the 560 DIP centered sheet, its query input, a fixed-height row list
// and the count footer. A surface supplies the copy, the rows and the key
// semantics; the sheet itself is one owner so the two palettes cannot drift
// into two measurements.
package palette

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

const (
	// ScrimAlpha is the wash the card casts over the page behind it.
	ScrimAlpha float32 = 0.32
	// Width is the card's fixed width.
	Width float32 = 560
	// Limit is how many rows the card shows at once.
	Limit = 12

	// topMargin is the room above the card, the same in both palettes.
	topMargin float32 = 110
	// cardRadius is the sheet's corner.
	cardRadius float32 = 12
	// rowRadius is the corner of one row's selection.
	rowRadius float32 = 6
	// rowPadding is the inset of a row's content.
	rowPadding float32 = 10
	// footerHeight is the count line under the list.
	footerHeight float32 = 18
	// emptySize is the size of the empty-state line.
	emptySize float32 = 12
	// footerSize is the size of the count.
	footerSize float32 = 10
)

// Shell is one frame of a palette. It owns everything the two palettes share;
// the surface owns what a row draws (Row), what a click or a submit means
// (OnRowClick, OnSubmit), and which extra keys the input takes (OnTextKey).
//
// Selected may be outside the row range: the shell clamps it before painting,
// as both palettes do. RowCount zero draws EmptyText instead of rows and
// skips the footer.
type Shell struct {
	Query       string
	Placeholder string
	Label       string

	// CountText is the footer count, drawn only while there are rows.
	CountText string
	// EmptyText is the no-match line, drawn instead of the list and footer
	// when RowCount is zero.
	EmptyText string

	RowCount int
	// Limit caps the rows drawn; zero takes Limit.
	Limit int
	// Selected is the row the surface selected, clamped to the row range.
	Selected int
	// RowHeight and RowGap are the surface's own row rank: Quick Open is 42
	// with a 9 DIP gap, the command palette 30 with 8.
	RowHeight, RowGap float32

	// OnQuery is called when the input's text changes.
	OnQuery func(query string)
	// OnSubmit is called when Enter is pressed in the input.
	OnSubmit func()
	// OnTextKey sees keys before the input takes them, as TextInput's own
	// OnTextKey does. Nil leaves every key to the input.
	OnTextKey func(key ui.TextKey) bool
	// OnRowClick is called with the row's index when it is clicked.
	OnRowClick func(index int)
	// OnDismiss runs when the dimmed scrim outside the card is clicked. The
	// card itself consumes blank clicks so a press inside it never reaches
	// the scrim. Nil leaves the scrim inert.
	OnDismiss func()
	// Row draws one row's content. The shell has already painted its height,
	// radius, padding, gap, hover and selection.
	Row func(index int, selected bool)
}

// Render draws the scrim, the card, the input, the rows and the footer.
func Render(s Shell) {
	c := ui.Current()
	t := c.Theme()
	selected := NewList(s.RowCount, s.Selected).Selected()
	// The scrim fills the window above the page even when the palette is
	// composed as a sibling after the shell's root row; Position Absolute
	// keeps it out of that row's flow and anchored to the window origin.
	scrim := ui.Box().Style(
		style.Position(style.Absolute),
		style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
		style.Background(style.RGBA(0, 0, 0, ScrimAlpha)),
	)
	if s.OnDismiss != nil {
		scrim = scrim.OnClick(s.OnDismiss)
	}
	scrim.Children(func() {
		card := ui.Column().Style(style.Width(Width), style.Margin(topMargin, style.AutoMargin, 0, style.AutoMargin), style.Radius(cardRadius), style.Background(style.Palette.
			Background), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -6, Color: style.RGBA(0, 0, 0, 0.28)}), style.Padding(10), style.Gap(8))
		if s.OnDismiss != nil {
			// A blank press in the card must not fall through to the scrim's
			// dismiss handler: the card is a click target of its own.
			card = card.OnClick(func() {})
		}
		card.Children(func() {
			query := ui.NewSignal(s.Query)
			input := ui.TextInput(query).
				Placeholder(s.Placeholder).
				OnSubmit(func() {
					if s.OnSubmit != nil {
						s.OnSubmit()
					}
				})
			// OnTextKey is a method of the text input, while Label and
			// AutoFocus return the plain Element: call it before those.
			if s.OnTextKey != nil {
				input = input.OnTextKey(s.OnTextKey)
			}
			input.Label(s.Label).AutoFocus()
			if s.OnQuery != nil {
				// The input owns its text now; report edits, not the initial
				// value the surface handed in.
				ui.Watch(query.Get, func(v, _ string) {
					if v != s.Query {
						s.OnQuery(v)
					}
				})
			}
			if s.RowCount == 0 {
				ui.Text(s.EmptyText).Style(style.FontSize(emptySize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				return
			}
			limit := s.Limit
			if limit <= 0 {
				limit = Limit
			}
			for index := 0; index < min(s.RowCount, limit); index++ {
				index := index
				rowStyle := []style.Attr{style.Height(s.RowHeight), style.Radius(rowRadius), style.Padding(0, rowPadding), style.Gap(s.RowGap), style.Align(style.Center), style.Cursor(style.CursorPointer)}
				if index == selected {
					rowStyle = append(rowStyle, style.Background(theme.RowSelected(t.Dark)))
				} else {
					rowStyle = append(rowStyle, style.Hover(style.Background(theme.RowHover(style.Palette.SurfaceHover))))
				}
				item := ui.Row().Style(rowStyle...)
				item.Children(func() {
					if s.Row != nil {
						s.Row(index, index == selected)
					}
				})
				if s.OnRowClick != nil {
					item.OnClick(func() { s.OnRowClick(index) })
				}
			}
			ui.Row().Style(style.Height(footerHeight), style.Padding(0, 2)).Children(func() {
				ui.Text(s.CountText).Style(style.FontSize(footerSize), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
}
