// Package edgefade draws the one signal every scrolling surface uses:
// content continues past an edge, so the surface thins there and whatever sits
// under it fades out. It is the shared spelling of a rule the preview card,
// the header, the sidebar and the tab strip each used to hand-tune: a fade on
// an edge with more content in that direction, and nothing on a settled edge
// or on content that fits.
//
// A fade dissolves content; it never adds light. On a translucent surface that
// means a mask (ScrollEdge with Dissolve), because a painted tint adds its own
// colour to the material behind it. A tint (Fade) is left only for a surface
// that is provably opaque, where the tint can equal what is actually painted
// behind the band.
package edgefade

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// Fade is one opaque surface's overflow signal. The zero Reach and KeepOut
// take the shared defaults; Tint must be the colour actually painted behind
// the band, so the fade reads as that surface thinning rather than as a grey
// overlay. A translucent surface must use ScrollEdge instead: a tint there
// adds light.
type Fade struct {
	Edges   Edges
	Reach   float32
	Tint    style.Color
	KeepOut float32
	// Clip, when set, keeps every strip inside this rounded box: the surface
	// a block's content scrolls inside, inset by its border and rounded by
	// the rest of its radius. The container's own paint lies outside it, so a
	// fade never covers a corner the container draws. ClipRadius is that
	// inner radius; zero keeps square corners.
	Clip       ui.Rect
	ClipRadius float32
	// Top, Bottom, Left and Right, when set, receive the strip each edge
	// painted, so a host can measure or test what it drew.
	Top, Bottom, Left, Right *ui.Handle
}

// Treatment is how a cut edge tells the reader that content continues. It is
// the one decision a surface makes; reach and keep-out are numbers on top.
type Treatment uint8

const (
	// Dissolve gives up the content's own alpha across the band, so a row
	// thins into whatever is actually behind it: no colour is added, and a
	// translucent material shows through unchanged. It is the right treatment
	// for text on a surface whose colour the surface cannot name — the
	// sidebar over the window material, the tab strip's sides.
	Dissolve Treatment = iota

	// Blur keeps the content's colour and loses its focus, for a surface whose
	// material should stay put under it: the editor's page under its floating
	// header. Apply paints the graded blur strip over the top of the element
	// and never masks it, so the page keeps its own pixels.
	Blur

	// Shadow lays a soft shadow on the cut edge, for a bar of items that must
	// stay legible while it shows there is more: a tab strip's edge. Apply
	// leaves the content as it is until that treatment lands here.
	Shadow
)

// ScrollEdge is one scrolling surface's cut-edge signal: which sides the
// content continues past, how the edge treats them, how deep it goes and how
// much of the viewport's right edge belongs to the scrollbar.
type ScrollEdge struct {
	Edges     Edges
	Treatment Treatment
	// Reach is the band's depth in DIPs; zero takes DefaultReach, or
	// FadeReach for Blur.
	Reach float32
	// KeepOut, when set, keeps that much of the viewport's right edge at full
	// opacity, for a surface whose scrollbar paints inside the masked subtree.
	// A scroll container's own bar paints after its mask and needs none.
	KeepOut float32
	// Header, for Blur, is the floating bar's height in DIPs: the blur is
	// near-solid over it and reaches Reach below it. Blur trims the top edge
	// only; other edges stay as they are.
	Header float32
	// ScrollY, for Blur, is how far the surface has scrolled: the band
	// arrives over FadeRamp as Cover does, so the first DIP of scroll does
	// not pop it onto the header's edge.
	ScrollY float32
	// Cache, for Blur, holds the shader values between frames. Nil is allowed
	// but allocates their set on every paint.
	Cache *FadeCache
	// Radius, for PaintBand, rounds the band's top corners by that much, as
	// the page's own card does. Zero leaves them square.
	Radius float32
}

// Apply returns el with e's treatment applied, or el itself for a treatment
// this build does not own yet or for a viewport not measured yet. viewport is
// el's box as the last frame laid it, in its own coordinates: a mask reads
// real DIPs, so it cannot be a fraction guessed before layout.
//
// Dissolve masks the content itself with a linear gradient across one axis —
// vertical where both axes are cut, which is the reading direction. It is a
// mask, not a layer: every row gives up its own alpha, so the band shows what
// is behind it (paper, or the window material) rather than a colour painted
// over it. Blur paints a strip over the top edge instead, so the material
// keeps its pixels and only gives up its focus.
func (e ScrollEdge) Apply(el ui.Element, viewport ui.Rect) ui.Element {
	if viewport.W <= 0 || viewport.H <= 0 {
		return el
	}
	switch e.Treatment {
	case Dissolve:
		reach := e.Reach
		if reach <= 0 {
			reach = DefaultReach
		}
		if e.Edges.Top || e.Edges.Bottom {
			return maskVertical(el, e, reach, viewport)
		}
		if e.Edges.Left || e.Edges.Right {
			return maskHorizontal(el, e, reach, viewport)
		}
	case Blur:
		return blurEdge(el, e)
	}
	return el
}

// PaintBand paints the Blur treatment as a band over page, in the parent
// being built: wrap the call in zlayers.Build(c, zlayers.PageScrollEdge, ...) to put it above
// the document's blocks. Apply paints the band on the scrolling surface
// itself, which leaves it under every overlay the document builds; a surface
// whose edge is the outermost layer of the document paints it here instead.
// The band keeps its own clip on page (Radius its top corners), so moving it
// out of the scroll container does not change its box or its treatment.
func (e ScrollEdge) PaintBand(page ui.Rect) {
	c := ui.Current()
	if c == nil || e.Treatment != Blur || !e.Edges.Top || page.W <= 0 || page.H <= 0 {
		return
	}
	reach := e.Reach
	if reach <= 0 {
		reach = FadeReach
	}
	keep := e.KeepOut
	if keep <= 0 {
		keep = BarKeepOut
	}
	width := max(page.W-keep, 0)
	height := min(e.Header+reach, page.H)
	if width <= 0 || height <= 0 {
		return
	}
	// TODO(mygo 1.0): .Left(page.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(page.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	band := ui.Box().Style(style.Position(style.Absolute), style.Left(page.X), style.Top(page.Y), style.Width(width), style.Height(height)).IgnoreInput(true)
	if e.Radius > 0 {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		band = band.Clip().Radius(e.Radius, e.Radius, 0, 0)
	}
	band.Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			paintBlur(p, e.Cache, r, e.Header, e.ScrollY)
		})
	})
}

// opaque is the mask's "show all": a mask reads only its alpha.
var opaque = style.RGB(0, 0, 0)

// maskVertical fades the element's top and bottom edges. KeepOut keeps the
// scrollbar's own band out of the mask by unioning it back in, since one
// linear gradient cannot leave a column alone; that path costs a mask image,
// so only a surface whose bar paints inside the element pays it.
func maskVertical(el ui.Element, e ScrollEdge, reach float32, vp ui.Rect) ui.Element {
	fade := ui.LinearGradient{Angle: 180, Stops: edgeStops(e.Edges.Top, e.Edges.Bottom, reach, vp.H)}
	if e.KeepOut <= 0 || vp.W <= e.KeepOut {
		// TODO(mygo 1.0): masks are el.Mask(ui.Mask{Image: ui.LinearGradient{…}}) in 1.0
		return el.MaskLinearGradient(fade)
	}
	// TODO(mygo 1.0): Masks is Mask in 1.0: el.Mask(layers…), a Mask's Image a ui.Gradient (ui.LinearGradient{…})
	return el.Masks(
		ui.Mask{Image: fade},
		ui.Mask{Image: keepOutBand(vp.W, e.KeepOut)},
	)
}

// maskHorizontal fades the element's left and right edges, for a strip that
// scrolls sideways.
func maskHorizontal(el ui.Element, e ScrollEdge, reach float32, vp ui.Rect) ui.Element {
	// TODO(mygo 1.0): masks are el.Mask(ui.Mask{Image: ui.LinearGradient{…}}) in 1.0
	return el.MaskLinearGradient(ui.LinearGradient{
		Angle: 90,
		Stops: edgeStops(e.Edges.Left, e.Edges.Right, reach, vp.W),
	})
}

// keepOutBand is solid over the viewport's right KeepOut DIPs and clear
// before them: the band a vertical dissolve puts back at full opacity.
func keepOutBand(w, keep float32) ui.LinearGradient {
	at := max((w-keep)/w, 0)
	return ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: style.Transparent, At: at},
		{Color: opaque, At: at},
		{Color: opaque, At: 1},
	}}
}

// edgeStops is clear at a cut edge and full a reach in, as fractions of the
// extent the mask spans. A band deeper than the extent would leave nothing
// whole, so it is clamped: to half for both edges, to the whole box for one.
func edgeStops(start, end bool, reach, extent float32) []ui.GradientStop {
	if extent <= 0 {
		return nil
	}
	d := reach / extent
	switch {
	case start && end:
		d = min(d, 0.5)
		return []ui.GradientStop{
			{Color: style.Transparent, At: 0},
			{Color: opaque, At: d},
			{Color: opaque, At: 1 - d},
			{Color: style.Transparent, At: 1},
		}
	case start:
		d = min(d, 1)
		return []ui.GradientStop{{Color: style.Transparent, At: 0}, {Color: opaque, At: d}}
	default:
		d = min(d, 1)
		return []ui.GradientStop{{Color: opaque, At: 1 - d}, {Color: style.Transparent, At: 1}}
	}
}

// Show paints the fades over the content it follows. The viewport is the box
// the content is clipped to, in the coordinates of the element being built; a
// zero box means the parent's own box, for a caller that is already inside its
// viewport. Wrap the call in ui.Overlay for window coordinates.
//
// The strips are absolute children, so a caller builds Show after the content
// it covers; they take no input. A vertical strip stops KeepOut short of the
// viewport's right edge, which the overlay scrollbar owns.
func Show(viewport ui.Rect, f Fade) {
	c := ui.Current()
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
	clip, radius := f.Clip, f.ClipRadius
	if f.Edges.Top {
		showEdge(strip(axisVertical, sideStart, viewport, fill, reach, keep), f.Tint, EdgeTop, f.Top, clip, radius)
	}
	if f.Edges.Bottom {
		showEdge(strip(axisVertical, sideEnd, viewport, fill, reach, keep), f.Tint, EdgeBottom, f.Bottom, clip, radius)
	}
	if f.Edges.Left {
		showEdge(strip(axisHorizontal, sideStart, viewport, fill, reach, 0), f.Tint, EdgeLeft, f.Left, clip, radius)
	}
	if f.Edges.Right {
		showEdge(strip(axisHorizontal, sideEnd, viewport, fill, reach, 0), f.Tint, EdgeRight, f.Right, clip, radius)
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
func strip(a axis, s side, r ui.Rect, fill bool, reach, keep float32) ui.Element {
	el := ui.Box().Style(style.Position(style.Absolute)).IgnoreInput(true)
	if fill {
		if a == axisVertical {
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			el = el.Left(0).Right(keep).Height(reach)
			if s == sideEnd {
				// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
				return el.Bottom(0)
			}
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			return el.Top(0)
		}
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		el = el.Top(0).Bottom(0).Width(reach)
		if s == sideEnd {
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			return el.Right(0)
		}
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		return el.Left(0)
	}
	if a == axisVertical {
		y := r.Y
		if s == sideEnd {
			y = r.Y + r.H - reach
		}
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		return el.Left(r.X).Top(y).Width(max(r.W-keep, 0)).Height(reach)
	}
	x := r.X
	if s == sideEnd {
		x = r.X + r.W - reach
	}
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
	return el.Left(x).Top(r.Y).Width(reach).Height(r.H)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Attach returns el with the fades for its vertical scroll drawn over its own
// box, after its rows and the scrollbar. It is the shortest path for a list
// that already tracks its state; the tint must be the panel's own surface, so
// a translucent panel uses AttachEdge instead.
func Attach(el ui.Element, state *ui.ScrollState, tint style.Color, reach float32) ui.Element {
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// AttachEdge is Attach for a list that dissolves: the edges come from the
// scroll state and the band is a mask on the list's own content, so whatever
// the panel is made of shows through. The viewport is the box the container
// committed last frame, and a frame is asked for while it is still zero.
func AttachEdge(el ui.Element, state *ui.ScrollState, edge ScrollEdge) ui.Element {
	c := ui.Current()
	if c == nil || state == nil {
		return el
	}
	edge.Edges.Top, edge.Edges.Bottom = Cut(state.Y, state.MaxY, state.MaxY > 0.5)
	viewport := state.Bounds()
	if viewport.H <= 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(16 * time.Millisecond)
	}
	return edge.Apply(el, viewport)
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
	paint := func(r ui.Rect, edge Edge) {
		if f.Clip.W > 0 && f.Clip.H > 0 {
			p.Clip(f.Clip, f.ClipRadius, func() { paintEdge(p, r, f.Tint, edge) })
			return
		}
		paintEdge(p, r, f.Tint, edge)
	}
	if f.Edges.Top {
		paint(ui.Rect{X: viewport.X, Y: viewport.Y, W: w, H: reach}, EdgeTop)
	}
	if f.Edges.Bottom {
		paint(ui.Rect{X: viewport.X, Y: viewport.Y + viewport.H - reach, W: w, H: reach}, EdgeBottom)
	}
	if f.Edges.Left {
		paint(ui.Rect{X: viewport.X, Y: viewport.Y, W: reach, H: viewport.H}, EdgeLeft)
	}
	if f.Edges.Right {
		paint(ui.Rect{X: viewport.X + viewport.W - reach, Y: viewport.Y, W: reach, H: viewport.H}, EdgeRight)
	}
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
func showEdge(el ui.Element, tint style.Color, edge Edge, bind *ui.Handle, clip ui.Rect, radius float32) {
	if bind != nil {
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		el = el.Bind(bind)
	}
	el.Draw(func(p *ui.Painter, bounds ui.Rect) {
		if clip.W > 0 && clip.H > 0 {
			// The band is content: it stays inside the rounded box the
			// content scrolls in, so it never covers the container's paint.
			p.Clip(clip, radius, func() { paintEdge(p, bounds, tint, edge) })
			return
		}
		paintEdge(p, bounds, tint, edge)
	})
}

func paintEdge(p *ui.Painter, r ui.Rect, tint style.Color, edge Edge) {
	p.FillGradient(r, gradient(tint, edge), 0)
}

// gradient sends the tint from solid at the cut edge to transparent into the
// content, so the content dissolves into the surface rather than under a band.
func gradient(tint style.Color, edge Edge) ui.LinearGradient {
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
