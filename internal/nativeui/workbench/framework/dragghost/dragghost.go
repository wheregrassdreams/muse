// Package dragghost is the one place a drag's ghost is measured, placed and
// rastered. The editor's whole-block ghost and the table's band ghost both
// ride it, so the rules that used to be patched per call site — where the
// scroll comes off, how large the ghost may show, what the window may do to
// it, and what the bitmap may inherit from the frame it was cut from — stand
// in one file.
//
// The invariants are written down in docs/ghost-invariants.md:
//
//   - a document point becomes a window point only through ToWin;
//   - Carried.Place is the only code that adds the grab, scales, clamps or
//     lets a ghost overflow;
//   - Snap is the only raster factory, and its bitmap carries no clip;
//   - PolicyFor is the whole policy table; callers do not branch on kind.
package dragghost

import (
	"math"

	"github.com/egoist/mygo/ui"

	render "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
)

// DocPoint is a point in a document's own coordinates: y grows down the
// content, independent of how far the view has scrolled.
type DocPoint struct{ X, Y float32 }

// WinPoint is a point in window coordinates: what the overlay places a ghost
// by, and what the pointer is judged against.
type WinPoint struct{ X, Y float32 }

// ToWin maps a document point into window space. The scroll is applied here
// and nowhere else: every ghost that reads a document pointer calls this, so
// a second subtraction cannot creep in and move the ghost twice.
func ToWin(p DocPoint, scroll float32) WinPoint {
	return WinPoint{X: p.X, Y: p.Y - scroll}
}

// Point is a two-axis offset, in DIP: the grab a press took inside what it
// carries, or the gap a ghost keeps from the pointer.
type Point struct{ X, Y float32 }

// Carried is what a drag carries: its box in document coordinates, whole and
// uncropped, and the pixels of it taken once. Raster may be nil while the
// first frame has not painted the bitmap yet; Place measures from Box, never
// from Raster, so a ghost is placed before its pixels exist.
type Carried struct {
	Box    ui.Rect
	Raster *ui.Canvas
}

// Policy is what the window may do to one kind of ghost. The table is a
// different kind of object from a paragraph: its rows and columns are what a
// reader judges the drop by, so it keeps its own size whatever the window,
// while a paragraph, a picture or a code block is capped by a share of the
// window and kept inside its margin.
type Policy struct {
	// Scale caps the carried box by a share of the window, proportionally and
	// never above 1. A ghost that is not scaled shows at the box's own size.
	Scale bool
	// Clamp keeps the placed rect inside view, inset by Inset DIP.
	Clamp bool
	// Inset is the room Clamp keeps from the window's edge.
	Inset float32
	// Overhang documents that the ghost may leave view and the page: it is
	// what Scale and Clamp are both false for. Place enforces it only through
	// those two, so a policy cannot claim to overflow and be clamped anyway.
	Overhang bool
}

// BlockKind names what a drag carries in the terms the policy table speaks.
// The editor maps its own leaf kinds onto these; every non-table block is one
// of the capped kinds, whether or not it has a name here.
type BlockKind uint8

const (
	// ParagraphBlock is a block of text: the default, and the one kind that
	// needs no special reading.
	ParagraphBlock BlockKind = iota
	// ImageBlock is a picture: the same policy as a paragraph, named so the
	// matrix test can carry it as its own case.
	ImageBlock
	// CodeBlock is a fence of code: the same policy as a paragraph, named for
	// the same reason.
	CodeBlock
	// TableBlock is a whole table: the one block whose ghost is the grid.
	TableBlock
	// TableBand is a carried row or column of a table: the block's exception
	// at the table's own scale.
	TableBand
)

// The ghost's cap and raster guard, in DIP and pixels. They are the only
// numbers the policy table needs: a ghost is capped by what the window can
// show, not by a constant, and no bitmap outgrows RasterCap on its longer
// axis.
const (
	// ShareW and ShareH are how much of the window a scaled ghost may take.
	ShareW float32 = 0.9
	ShareH float32 = 0.85
	// ClampInset is the least room a clamped ghost keeps from the window's
	// edge.
	ClampInset float32 = 8
	// RasterCap is the most a bitmap's larger axis may be, in pixels: a
	// thumbnail loses nothing below it, and a huge table would otherwise cost
	// a texture of tens of megabytes.
	RasterCap float32 = 1600
)

// PolicyFor is the one policy table. Every ghost asks it, and no caller
// branches on a block kind to decide its own sizing, clamping or overflow:
// a table block and a table band keep their own size and may leave the
// window, while every other kind is capped by the window's share and kept
// inside its inset.
func PolicyFor(kind BlockKind) Policy {
	switch kind {
	case TableBlock, TableBand:
		return Policy{Scale: false, Clamp: false, Inset: 0, Overhang: true}
	default:
		return Policy{Scale: true, Clamp: true, Inset: ClampInset, Overhang: false}
	}
}

// Size is what Fit decided: the size the ghost shows at, the scale the
// carried box was multiplied by, and whether the window is too small for the
// capped ghost and had to cut it. Scale is 1 for a ghost that is not scaled.
type Size struct {
	W, H  float32
	Scale float32
	Cut   bool
}

// Fit returns the size the carried box shows at under pol in view.
//
// A scaled ghost is capped by ShareW/ShareH of the window, proportionally and
// never enlarged. When the window is too small even for that cap, the ghost is
// cut to the room the inset leaves and Cut says so: its bitmap is then taken
// at the shown size from the box's corner, as it always was, and its end fades
// (the caller paints that). A ghost that is not scaled ignores both the share
// and the cut: it is its own size, however far past the window it runs.
func (c Carried) Fit(view ui.Rect, pol Policy) Size {
	w, h := c.Box.W, c.Box.H
	if w <= 0 || h <= 0 {
		return Size{}
	}
	if !pol.Scale {
		return Size{W: w, H: h, Scale: 1}
	}
	maxW, maxH := ShareW*view.W, ShareH*view.H
	if maxW <= 0 || maxH <= 0 {
		return Size{}
	}
	scale := min(1, min(maxW/w, maxH/h))
	out := Size{W: w * scale, H: h * scale, Scale: scale}
	inset := max(pol.Inset, 0)
	// The share leaves the window's margin on its own; only a window too
	// small for the cap itself has to cut what it shows.
	fitW, fitH := view.W-2*inset, view.H-2*inset
	if out.W > fitW || out.H > fitH {
		out.W, out.H = max(min(out.W, fitW), 0), max(min(out.H, fitH), 0)
		out.Cut = true
	}
	return out
}

// Place returns where the carried ghost stands, in window space. It is the
// only place that adds the grab, scales the box, clamps the result or lets it
// overflow: a caller passes the pointer and the grab, and gets the rect.
//
// p is the pointer in window space (through ToWin for a document pointer);
// grab is what the hand took with it, positive down and right — a block drag's
// +12/+8 gap, or the press's place inside a band, negated so the band stays
// under the hand. view is the window the policy clamps against.
func (c Carried) Place(p WinPoint, grab Point, view ui.Rect, pol Policy) ui.Rect {
	size := c.Fit(view, pol)
	if size.W <= 0 || size.H <= 0 {
		return ui.Rect{}
	}
	x, y := p.X+grab.X, p.Y+grab.Y
	if pol.Clamp {
		inset := max(pol.Inset, 0)
		x = max(min(x, view.W-size.W-inset), inset)
		y = max(min(y, view.H-size.H-inset), inset)
	}
	return ui.Rect{X: x, Y: y, W: size.W, H: size.H}
}

// Snap paints the part of frame that lies in box into a new scratch canvas of
// rasterW×rasterH pixels. It is the one raster factory: it copies only what
// the box covers, moves it to the bitmap's own origin, and clears every clip
// the frame carried, so a table or a band painted inside the slot that scrolls
// it is not cropped by that slot in the ghost. A raster smaller than the box is
// the whole box drawn at that scale, not a crop of it.
//
// frame and box are in the painter's own coordinates, as the pass that built
// them painted them. frame.Viewport is replaced by the box: the bitmap's edge
// is the only clip its contents see.
func Snap(p *ui.Painter, frame render.Frame, resources render.Resources, box ui.Rect, rasterW, rasterH float32) *ui.Canvas {
	if p == nil || box.W <= 0 || box.H <= 0 || rasterW <= 0 || rasterH <= 0 {
		return nil
	}
	frame.Viewport = ui.Rect{W: box.W, H: box.H}
	frame.Behind = snapOverlays(frame.Behind, box)
	frame.Blocks = snapBlocks(frame.Blocks, box)
	frame.InFront = snapOverlays(frame.InFront, box)
	cv := ui.NewCanvas(int(math.Ceil(float64(rasterW))), int(math.Ceil(float64(rasterH))))
	scale := rasterW / box.W
	cv.Draw(p, func(cp *ui.Painter) {
		if math.Abs(float64(scale-1)) < 1e-4 {
			render.Paint(cp, frame, resources)
			return
		}
		// The block is laid out at its own size, so a bitmap capped for
		// memory is painted through a scale that fits the whole of it.
		cp.Transform(ui.Scaling(scale, scale), 0, 0, func() {
			render.Paint(cp, frame, resources)
		})
	})
	return cv
}

// snapBlocks copies the blocks of a painted frame that lie in box, moved so
// that the box's corner is the copy's origin, and clears the clips the frame
// imposed: what a scrolling slot cut away is exactly what a ghost has to show.
// A block's children keep their place inside it: an embed places them from its
// own box when it paints.
func snapBlocks(blocks []render.Block, box ui.Rect) []render.Block {
	var out []render.Block
	for _, b := range blocks {
		if !overlapsArea(b.Bounds, box) {
			continue
		}
		b.Bounds.X, b.Bounds.Y = b.Bounds.X-box.X, b.Bounds.Y-box.Y
		b.TextX, b.TextY = b.TextX-box.X, b.TextY-box.Y
		b.Clip, b.ClipRadius = ui.Rect{}, 0
		b.Children = clearChildClips(b.Children)
		out = append(out, b)
	}
	return out
}

// clearChildClips copies a block's children with their clips dropped: a
// block's children are placed from its own box when it paints, so only their
// clips need clearing, and their bounds are already relative to the parent and
// must not be shifted a second time. The children are copied so the frame the
// live pass still holds keeps its own clips.
func clearChildClips(children []render.Block) []render.Block {
	if len(children) == 0 {
		return children
	}
	out := make([]render.Block, len(children))
	copy(out, children)
	for i := range out {
		out[i].Clip, out[i].ClipRadius = ui.Rect{}, 0
		out[i].Children = clearChildClips(out[i].Children)
	}
	return out
}

// snapOverlays is snapBlocks for the overlays a frame paints: the quotation
// bars, the callout cards, the markers and the pictures' panels.
func snapOverlays(overlays []render.Overlay, box ui.Rect) []render.Overlay {
	var out []render.Overlay
	for _, o := range overlays {
		bounds := o.Bounds
		if o.Kind == render.PolylineOverlay && (bounds.W <= 0 || bounds.H <= 0) {
			// A stroke has its points, not a box: a task's tick is one.
			for _, pt := range o.Points {
				bounds = unionRect(bounds, ui.Rect{X: pt[0], Y: pt[1]})
			}
		}
		if o.Kind == render.LayoutOverlay {
			bounds = unionRect(bounds, ui.Rect{X: o.X, Y: o.Y, W: 1, H: 1})
		}
		if !overlapsArea(bounds, box) {
			continue
		}
		o.Bounds.X, o.Bounds.Y = o.Bounds.X-box.X, o.Bounds.Y-box.Y
		o.Clip, o.ClipRadius = ui.Rect{}, 0
		o.X, o.Y = o.X-box.X, o.Y-box.Y
		if len(o.Points) > 0 {
			pts := make([][2]float32, len(o.Points))
			for i, pt := range o.Points {
				pts[i] = [2]float32{pt[0] - box.X, pt[1] - box.Y}
			}
			o.Points = pts
		}
		out = append(out, o)
	}
	return out
}

// overlapsArea reports whether a painted box lies at all in area. A box with
// no extent is the point it is at.
func overlapsArea(r, area ui.Rect) bool {
	if r.W <= 0 || r.H <= 0 {
		return r.X >= area.X && r.X <= area.X+area.W && r.Y >= area.Y && r.Y <= area.Y+area.H
	}
	return r.X < area.X+area.W && r.X+r.W > area.X && r.Y < area.Y+area.H && r.Y+r.H > area.Y
}

// unionRect grows r to hold b.
func unionRect(r, b ui.Rect) ui.Rect {
	if b.W <= 0 || b.H <= 0 {
		return r
	}
	if r.W <= 0 || r.H <= 0 {
		return b
	}
	x0, y0 := min(r.X, b.X), min(r.Y, b.Y)
	x1, y1 := max(r.X+r.W, b.X+b.W), max(r.Y+r.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}
