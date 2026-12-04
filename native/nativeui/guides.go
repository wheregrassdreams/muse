//go:build stylelab

package nativeui

import (
	"math"

	"github.com/egoist/mygo/ui"

	"muse/stylelab"
	"muse/theme"
)

// The spacing grid is a development overlay: four-DIP lines, a stronger line
// every sixteen, and the chrome band's two edges drawn at full weight. It is
// meant to be switched on while auditing rhythm — it shows which numbers in a
// row sit off the grid, not what the row should be designed to.
const (
	guideStep  float32 = 4
	guideMajor float32 = 16
)

// renderGuides draws the grid over the whole window when the Style Lab asks
// for it. A production build takes guides_off.go instead, so neither this
// frame nor its strings reach a shipped binary.
func (a *App) renderGuides(c *ui.Context) {
	if c == nil || !stylelab.Guides() {
		return
	}
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	dark := c.Theme().Dark
	minor, major, content, band := ui.RGBA(0, 0, 0, 0.045), ui.RGBA(0, 0, 0, 0.10), ui.RGBA(0, 0, 0, 0.17), ui.RGBA(0, 0, 0, 0.26)
	if dark {
		minor, major, content, band = ui.RGBA(255, 255, 255, 0.05), ui.RGBA(255, 255, 255, 0.11), ui.RGBA(255, 255, 255, 0.18), ui.RGBA(255, 255, 255, 0.28)
	}
	layer := ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).ZIndex(70).IgnoreInput(true)
	layer.Children(func() {
		for x := float32(0); x <= w; x += guideStep {
			line := minor
			if math.Mod(float64(x), float64(guideMajor)) == 0 {
				line = major
			}
			ui.Box(c).Absolute().Left(x).Top(0).Width(1).Height(h).Background(line).IgnoreInput(true)
		}
		for y := float32(0); y <= h; y += guideStep {
			line := minor
			if math.Mod(float64(y), float64(guideMajor)) == 0 {
				line = major
			}
			ui.Box(c).Absolute().Left(0).Top(y).Width(w).Height(1).Background(line).IgnoreInput(true)
		}
		// The seam this app keeps: the title band's foot, and the chrome band
		// the two panels share under it.
		for _, top := range []float32{theme.ChromeBand, 2 * theme.ChromeBand} {
			ui.Box(c).Absolute().Left(0).Top(top).Width(w).Height(1).Background(band).IgnoreInput(true)
		}
		// The content's own top and bottom inside each band: the tab pill is 32
		// in a 44 band (6 above, 6 below), the vault pill and the header's
		// controls are 26 (9 and 9). They run the width of the window like the
		// band edges, in a step between the grid and the edges: the grid is
		// the lattice, these are the things measured against it, and the band
		// edges are where the rows themselves end.
		for _, top := range []float32{
			(theme.ChromeBand - 32) / 2, theme.ChromeBand - (theme.ChromeBand-32)/2,
			theme.ChromeBand + (theme.ChromeBand-28)/2, 2*theme.ChromeBand - (theme.ChromeBand-28)/2,
		} {
			ui.Box(c).Absolute().Left(0).Top(top).Width(w).Height(1).
				Background(content).IgnoreInput(true)
		}
		// The two bands' content columns, each measured from its own origin:
		// the sidebar's body padding plus a row's, the tab strip's own inset,
		// and the document header's inset inside the card. Drawing them is how
		// the drift between the three origins shows.
		// The dragged width, not the cached one: panelW is only refreshed when
		// the panel is toggled, so a resized sidebar left these lines at the
		// panel's default and they read as drift in the grid itself.
		panel := a.panelWidth
		if panel <= 0 {
			panel = a.panelW
		}
		if panel > 0 {
			columns := []float32{
				12 + 8,         // sidebar: body padding + row padding
				panel + 8 + 12, // tab strip: canvas inset + barPadding
				panel + 8 + 12, // header: canvas inset + chromeInset
			}
			for _, x := range columns {
				ui.Box(c).Absolute().Left(x).Top(0).Width(1).Height(2 * theme.ChromeBand).
					Background(band).IgnoreInput(true)
			}
			// The sidebar's own columns, over its whole height: the box a row
			// starts in, the glyph column inside it (the row's own 8), and the
			// label after the 16-DIP glyph and its 8-DIP gap. The row's 8 is
			// already part of the 20 — adding it again is what put the second
			// line eight too far right.
			for _, x := range []float32{12, 12 + 8, 12 + 8 + 16 + 8} {
				ui.Box(c).Absolute().Left(x).Top(0).Width(1).Height(h).
					Background(content).IgnoreInput(true)
			}
		}
	})
}
