// Package chrome owns the window's chrome bands: the 44 DIP rows the frame
// gives the sidebar's identity row, the document header, the tab strip and the
// window's title band.
//
// One constructor builds all four so a change to the band's height or to the
// window's optical correction moves them together. A band therefore carries no
// height and no window inset of its own: those are the frame's, and the frame
// is read from theme (see FrameInset).
package chrome

import (
	"github.com/egoist/mygo/ui"

	"muse/theme"
)

// Frame is the window frame's geometry as the chrome bands read it: the
// optical correction and the height of one band. Build it once per frame with
// Window; changing either number here moves every band, because no band keeps
// a copy.
type Frame struct {
	Inset float32
	Band  float32
}

// Window reads the frame's geometry from its one owner in theme.
func Window() Frame {
	return Frame{Inset: theme.FrameInset(), Band: theme.ChromeBand}
}

// Rim is the distance from the window's edge at which a band that is the first
// surface on that edge starts.
func (f Frame) Rim() float32 { return f.Inset }

// Spec is everything a band adds to the frame's geometry: the air it keeps
// inside itself and the surface it paints. It deliberately has no height and no
// window inset.
type Spec struct {
	// Top is the band's own distance above it, inside whatever placed it. A
	// band that stands on the window's rim passes Rim(); one that follows
	// another band — the identity row under the title band, the strip on the
	// card — passes 0, because the band above already supplied the distance.
	Top float32
	// Leading and Trailing are the band's own horizontal air: the traffic
	// lights, the window controls, the strip's first pill. They are not the
	// window's correction.
	Leading, Trailing float32
	// Background paints the band's own surface; the zero colour leaves the
	// window's base showing through.
	Background ui.Color
	// Drag makes the band the window's drag surface.
	Drag bool
	// Center puts the band's content on the band's vertical axis. The tab
	// strip and the identity row centre; the document header fills the band.
	Center bool
}

// Row builds one chrome band. Its height is the frame's band, its top offset is
// the frame's rim or the caller's placement, and its horizontal air is its own.
func (f Frame) Row(c *ui.Context, spec Spec) ui.Element {
	// No FillWidth here: a row in a column stretches to its parent already, and
	// forcing the width would take away a band's ability to bleed past its
	// padding with a negative margin (the sidebar's brand row does).
	row := ui.Row(c).Height(f.Band).Shrink(0).
		Margin(spec.Top, 0, 0, 0).
		Padding(0, spec.Trailing, 0, spec.Leading)
	if spec.Center {
		row = row.AlignItems(ui.Center)
	}
	if spec.Background != (ui.Color{}) {
		row = row.Background(spec.Background)
	}
	if spec.Drag {
		row = row.DragWindow()
	}
	return row
}
