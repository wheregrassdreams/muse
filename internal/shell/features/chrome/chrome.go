// Package chrome owns the window's chrome bands: the 44 DIP rows the frame
// gives the sidebar's identity row, the document header, the tab strip and the
// window's title band.
//
// One constructor builds all four so a change to the band's height or to the
// window's optical correction moves them together. A band therefore carries no
// height and no window inset of its own: those are the frame's, and the frame
// is read from theme (see FrameInsets).
package chrome

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// Frame is the window frame's geometry as the chrome bands read it: the
// optical correction and the height of one band. Build it once per frame with
// Window; changing either number here moves every band, because no band keeps
// a copy.
type Frame struct {
	// Top, Right, Bottom and Left are the window's corrections per edge: a
	// platform may trim any of them, and naming the edge is what keeps a call
	// site from guessing which correction it is standing on.
	Top, Right, Bottom, Left float32
	Band                     float32
}

// Window reads the frame's geometry from its one owner in theme.
func Window() Frame {
	ins := theme.FrameInsets()
	return Frame{
		Top: ins.Top, Right: ins.Right, Bottom: ins.Bottom, Left: ins.Left,
		Band: theme.ChromeBand,
	}
}

// CentreTop is the top of a control of height size centred on the band's
// vertical axis, measured from the window's top edge. Both window toggles sit
// on that axis, so the arithmetic is stated once: before this, three call sites
// and a test each recomposed rim + band/2 - size/2 and could drift apart.
func (f Frame) CentreTop(size float32) float32 {
	return f.Top + f.Band/2 - size/2
}

// Spec is everything a band adds to the frame's geometry: the air it keeps
// inside itself and the surface it paints. It deliberately has no height and no
// window inset.
type Spec struct {
	// Top is the band's own distance above it, inside whatever placed it. Rim
	// builds a band that stands on the window's edge and sets this itself; a
	// band that follows another — the identity row under the title band, the
	// strip on the card — leaves it 0, because the band above supplied the
	// distance.
	Top float32
	// Leading and Trailing are the band's own horizontal air: the traffic
	// lights, the window controls, the strip's first pill. They are not the
	// window's correction.
	Leading, Trailing float32
	// Background paints the band's own surface; the zero colour leaves the
	// window's base showing through.
	Background s.Color
	// Drag makes the band the window's drag surface.
	Drag bool
	// Center puts the band's content on the band's vertical axis. The tab
	// strip and the identity row centre; the document header fills the band.
	Center bool
}

// Rim builds the band that is the first surface on the window's top edge: it
// applies the top correction itself, so a call site says the band stands on the
// rim instead of repeating the number. A band that follows another passes Row.
func (f Frame) Rim(spec Spec) ui.Element {
	spec.Top = f.Top
	return f.Row(spec)
}

// Floor is the line the first band ends on: the top correction plus the band's
// height. A surface that starts under the band — the canvas, the sheet's
// content — reads it instead of recomposing Top + Band.
func (f Frame) Floor() float32 { return f.Top + f.Band }

// Row builds one chrome band. Its height is the frame's band, its top offset is
// the frame's rim or the caller's placement, and its horizontal air is its own.
func (f Frame) Row(spec Spec) ui.Element {
	// No FillWidth here: a row in a column stretches to its parent already, and
	// forcing the width would take away a band's ability to bleed past its
	// padding with a negative margin (the sidebar's brand row does).
	// TODO(mygo 1.0): .Height(f.Band) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin(spec.Top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(spec.Trailing) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(s.Height(f.Band), s.NoShrink(true), s.Margin(spec.Top, 0, 0, 0), s.Padding(0, spec.Trailing, 0, spec.Leading))
	if spec.Center {
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		row = row.AlignItems(s.Center)
	}
	if spec.Background != (s.Color{}) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row = row.Background(spec.Background)
	}
	if spec.Drag {
		row = row.DragWindow()
	}
	return row
}
