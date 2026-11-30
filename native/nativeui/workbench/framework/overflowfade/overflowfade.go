// Package overflowfade paints the one signal every scrolling surface uses:
// content continues past an edge, so the surface thins there and whatever sits
// under it fades out. It is the shared spelling of a rule the preview card,
// the header, the sidebar and the tab strip each used to hand-tune: a fade on
// an edge with more content in that direction, and nothing on a settled edge
// or on content that fits.
package overflowfade

import "github.com/egoist/mygo/ui"

const (
	// DefaultReach is how deep a fade goes when a surface does not say.
	DefaultReach float32 = 24
	// SmallReach suits a short list: a page-sized fade would eat a row.
	SmallReach float32 = 14
	// DefaultKeepOut is the band a vertical fade leaves at the viewport's
	// right for the overlay scrollbar: its 6 DIP thumb, its 3 DIP inset and
	// a DIP of air. A fade across that band washes the thumb's ends into the
	// surface, which is the bug the preview card and the header each fixed by
	// hand.
	DefaultKeepOut float32 = 10
	// BarKeepOut is the same band measured from a scroll container's own
	// right edge, where the floating header's strip ends.
	BarKeepOut float32 = 12
	// settled is the offset within which an edge counts as at rest. Scroll
	// offsets are measured, so an exact zero is not something to require.
	settled float32 = 0.5
)

// Edges tells which sides of a viewport the content is cut on.
type Edges struct{ Top, Bottom, Left, Right bool }

// Edge names one side of a viewport, for a host that paints its own strip.
type Edge uint8

const (
	EdgeTop Edge = iota + 1
	EdgeBottom
	EdgeLeft
	EdgeRight
)

// Cut reports whether a one-axis scroller is cut at its start and end. offset
// is how far it has scrolled, max how far it can (zero before the first
// layout), and overflows whether the content is longer than the viewport. An
// edge fades only where content continues beyond it: the start once the
// content has been scrolled past, the end until the scroller reaches its
// foot.
func Cut(offset, max float32, overflows bool) (start, end bool) {
	if !overflows && max <= settled {
		return false, false
	}
	start = offset > settled
	end = max <= settled || offset < max-settled
	return start, end
}

// Fade is one surface's overflow signal. The zero Reach and KeepOut take the
// shared defaults; Tint is the surface's own colour, so the fade reads as that
// surface thinning rather than as a grey overlay.
type Fade struct {
	Edges   Edges
	Reach   float32
	Tint    ui.Color
	KeepOut float32
	// Top, Bottom, Left and Right, when set, receive the strip each edge
	// painted, so a host can measure or test what it drew.
	Top, Bottom, Left, Right *ui.Handle
}

// Show paints the fades over the content it follows. The viewport is the box
// the content is clipped to, in the coordinates of the element being built; a
// zero box means the parent's own box, for a caller that is already inside its
// viewport. Wrap the call in ui.Overlay for window coordinates.
//
// The strips are absolute children, so a caller builds Show after the content
// it covers; they take no input. A vertical strip stops KeepOut short of the
// viewport's right edge, which the overlay scrollbar owns.
func Show(c *ui.Context, viewport ui.Rect, f Fade) {
	if c == nil {
		return
	}
	reach := f.Reach
	if reach <= 0 {
		reach = DefaultReach
	}
	keep := f.KeepOut
	if keep <= 0 {
		keep = DefaultKeepOut
	}
	fill := viewport.W <= 0 || viewport.H <= 0
	if f.Edges.Top {
		showEdge(c, strip(c, axisVertical, sideStart, viewport, fill, reach, keep), f.Tint, EdgeTop, f.Top)
	}
	if f.Edges.Bottom {
		showEdge(c, strip(c, axisVertical, sideEnd, viewport, fill, reach, keep), f.Tint, EdgeBottom, f.Bottom)
	}
	if f.Edges.Left {
		showEdge(c, strip(c, axisHorizontal, sideStart, viewport, fill, reach, 0), f.Tint, EdgeLeft, f.Left)
	}
	if f.Edges.Right {
		showEdge(c, strip(c, axisHorizontal, sideEnd, viewport, fill, reach, 0), f.Tint, EdgeRight, f.Right)
	}
}

// Cover is how much of an edge fade a scroll position asks for, from 0 to 1,
// over ramp DIPs. Surfaces that paint their own treatment (the header's blur)
// share the same ramp instead of restating it.
func Cover(offset, ramp float32) float32 {
	if offset <= 0 || ramp <= 0 {
		return 0
	}
	return min(offset/ramp, 1)
}

type axis uint8

const (
	axisVertical axis = iota
	axisHorizontal
)

type side uint8

const (
	sideStart side = iota
	sideEnd
)

// strip builds one edge's box. A filled strip spans the parent with a keep-out
// inset on the side the scrollbar runs along; a measured strip is placed in
// the viewport it fades.
func strip(c *ui.Context, a axis, s side, r ui.Rect, fill bool, reach, keep float32) ui.Element {
	el := ui.Box(c).Absolute().IgnoreInput(true)
	if fill {
		if a == axisVertical {
			el = el.Left(0).Right(keep).Height(reach)
			if s == sideEnd {
				return el.Bottom(0)
			}
			return el.Top(0)
		}
		el = el.Top(0).Bottom(0).Width(reach)
		if s == sideEnd {
			return el.Right(0)
		}
		return el.Left(0)
	}
	if a == axisVertical {
		y := r.Y
		if s == sideEnd {
			y = r.Y + r.H - reach
		}
		return el.Left(r.X).Top(y).Width(max(r.W-keep, 0)).Height(reach)
	}
	x := r.X
	if s == sideEnd {
		x = r.X + r.W - reach
	}
	return el.Left(x).Top(r.Y).Width(reach).Height(r.H)
}

// Attach returns el with the fades for its vertical scroll drawn over its own
// box, after its rows and the scrollbar. It is the shortest path for a list
// that already tracks its state; the tint is the panel's own surface.
func Attach(el ui.Element, state *ui.ScrollState, tint ui.Color, reach float32) ui.Element {
	if state == nil {
		return el
	}
	return el.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
		top, bottom := Cut(state.Y, state.MaxY, state.MaxY > 0.5)
		Paint(p, bounds, Fade{
			Edges: Edges{Top: top, Bottom: bottom},
			Reach: reach,
			Tint:  tint,
		})
	})
}

// Paint draws the fades straight onto a painter pass, for a surface that owns
// its own drawing (a scroll container's Draw) rather than a child element.
// viewport is in the painter's coordinates and must be real: a zero box has no
// parent to fill.
func Paint(p *ui.Painter, viewport ui.Rect, f Fade) {
	if p == nil || viewport.W <= 0 || viewport.H <= 0 {
		return
	}
	reach := f.Reach
	if reach <= 0 {
		reach = DefaultReach
	}
	keep := f.KeepOut
	if keep <= 0 {
		keep = DefaultKeepOut
	}
	w := max(viewport.W-keep, 0)
	if f.Edges.Top {
		paintEdge(p, ui.Rect{X: viewport.X, Y: viewport.Y, W: w, H: reach}, f.Tint, EdgeTop)
	}
	if f.Edges.Bottom {
		paintEdge(p, ui.Rect{X: viewport.X, Y: viewport.Y + viewport.H - reach, W: w, H: reach}, f.Tint, EdgeBottom)
	}
	if f.Edges.Left {
		paintEdge(p, ui.Rect{X: viewport.X, Y: viewport.Y, W: reach, H: viewport.H}, f.Tint, EdgeLeft)
	}
	if f.Edges.Right {
		paintEdge(p, ui.Rect{X: viewport.X + viewport.W - reach, Y: viewport.Y, W: reach, H: viewport.H}, f.Tint, EdgeRight)
	}
}

func showEdge(c *ui.Context, el ui.Element, tint ui.Color, edge Edge, bind *ui.Handle) {
	if bind != nil {
		el = el.Bind(bind)
	}
	el.Draw(func(p *ui.Painter, bounds ui.Rect) {
		paintEdge(p, bounds, tint, edge)
	})
}

func paintEdge(p *ui.Painter, r ui.Rect, tint ui.Color, edge Edge) {
	p.FillGradient(r, gradient(tint, edge), 0)
}

// gradient sends the tint from solid at the cut edge to transparent into the
// content, so the content dissolves into the surface rather than under a band.
func gradient(tint ui.Color, edge Edge) ui.LinearGradient {
	switch edge {
	case EdgeTop:
		return ui.LinearGradient{Angle: 180, From: tint, To: tint.Alpha(0)}
	case EdgeBottom:
		return ui.LinearGradient{Angle: 180, From: tint.Alpha(0), To: tint}
	case EdgeLeft:
		return ui.LinearGradient{Angle: 90, From: tint, To: tint.Alpha(0)}
	default:
		return ui.LinearGradient{Angle: 90, From: tint.Alpha(0), To: tint}
	}
}
