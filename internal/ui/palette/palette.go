// Package palette draws the card Quick Open and the command palette share: the
// scrim, the 560 DIP centered sheet, its query input, a fixed-height row list
// and the count footer. A surface supplies the copy, the rows and the key
// semantics; the sheet itself is one owner so the two palettes cannot drift
// into two measurements.
package palette

import (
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
	// Row draws one row's content. The shell has already painted its height,
	// radius, padding, gap, hover and selection.
	Row func(c *ui.Context, index int, selected bool)
}

// Render draws the scrim, the card, the input, the rows and the footer.
func Render(c *ui.Context, s Shell) {
	t := c.Theme()
	selected := clamp(s.Selected, s.RowCount)
	ui.Box(c).Fill().Background(ui.RGBA(0, 0, 0, ScrimAlpha)).Children(func() {
		ui.Column(c).Width(Width).Margin(topMargin, ui.Auto, 0, ui.Auto).Radius(cardRadius).
			Background(t.Background).Border(1, t.Border).
			Shadow(0, 12, 32, -6, ui.RGBA(0, 0, 0, 0.28)).
			Padding(10).Gap(8).Children(func() {
			query := s.Query
			input := ui.TextInput(c, &query).
				Placeholder(s.Placeholder).Label(s.Label).AutoFocus().
				OnSubmit(func() {
					if s.OnSubmit != nil {
						s.OnSubmit()
					}
				})
			if s.OnTextKey != nil {
				input = input.OnTextKey(s.OnTextKey)
			}
			if query != s.Query && s.OnQuery != nil {
				s.OnQuery(query)
			}
			if s.RowCount == 0 {
				ui.Text(c, s.EmptyText).FontSize(emptySize).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				return
			}
			limit := s.Limit
			if limit <= 0 {
				limit = Limit
			}
			for index := 0; index < min(s.RowCount, limit); index++ {
				index := index
				item := ui.Row(c).Height(s.RowHeight).Radius(rowRadius).Padding(0, rowPadding).
					Gap(s.RowGap).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				switch {
				case index == selected:
					item.Background(theme.RowSelected(t.Dark))
				case item.Hovered():
					item.Background(theme.RowHover(t.SurfaceHover))
				}
				item.Children(func() {
					if s.Row != nil {
						s.Row(c, index, index == selected)
					}
				})
				if s.OnRowClick != nil {
					item.OnClick(func() { s.OnRowClick(index) })
				}
			}
			ui.Row(c).Height(footerHeight).Padding(0, 2).Children(func() {
				ui.Text(c, s.CountText).FontSize(footerSize).TextColor(t.TextMuted)
			})
		})
	})
}

func clamp(index, count int) int {
	if count <= 0 {
		return 0
	}
	return max(0, min(index, count-1))
}
