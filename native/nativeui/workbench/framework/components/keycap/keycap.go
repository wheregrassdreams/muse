// Package keycap draws one keyboard key for a surface's footer hints.
//
// The search pane grew the first keycap inline; the picker family's small
// member needs the same mark, so it is a component now. The numbers are the
// search pane's, unchanged: a 20 DIP box, radius 4, 6 DIP of horizontal pad,
// the control surface token as fill, and the footer's quiet ink at 10.5/600.
// There is no spacing token for it yet; Height is the value both members read.
package keycap

import (
	"github.com/egoist/mygo/ui"
)

// Height is a keycap's box, in DIP. A footer centres it in its own row.
const Height float32 = 20

// Radius is the key box's corner. It is the search pane's original 4; the
// picker's footer uses the same value so both read as one control.
const Radius float32 = 4

// Draw paints label as one key. fill is the control surface token and ink the
// footer's quiet label colour; the caller owns the surrounding row and gap.
func Draw(c *ui.Context, label string, fill, ink ui.Color) {
	ui.Row(c).Height(Height).MinWidth(Height).Radius(Radius).
		Background(fill).Padding(0, 6).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).
		Children(func() {
			ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(ink).SingleLine()
		})
}
