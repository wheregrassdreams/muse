// Package thumbnail draws a picture as a row's icon: a very small square
// thumbnail, cover-cropped into the same slot the row's glyph uses, with that
// glyph kept as the fallback until the pixels are ready.
//
// The package owns both halves of that policy. Render draws one slot at any
// size, so the sidebar's 14 DIP icon and a larger search result use the same
// code rather than a second implementation. Store decodes off the UI thread,
// crops to a square on the worker, and keeps a small LRU of finished pictures
// keyed by file identity. A row that asks for a picture the store has not
// finished draws its ordinary icon; the store asks for a redraw when the
// picture arrives, and the next frame swaps the picture into the same slot.
package thumbnail

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// SlotSize is the icon slot a sidebar row and a tab reserve today. It is
	// also the size Store's device-pixel budget is stated for.
	SlotSize float32 = 14
	// RadiusDivisor gives a 14 DIP icon slot a 3 DIP corner: a small chip
	// inside the row's 7 DIP pill, not a second pill of its own. It scales
	// with the slot, so a larger caller gets the same optical corner.
	RadiusDivisor float32 = 14.0 / 3.0
)

// Radius returns the icon-slot corner for a slot of the given side. A caller
// that owns its own shape can pass Radius as Request.Radius instead.
func Radius(size float32) float32 {
	if size <= 0 {
		return 0
	}
	return size / RadiusDivisor
}

// Request is one thumbnail slot's presentation.
type Request struct {
	// Bitmap is the ready thumbnail, or nil while it is loading or when the
	// file cannot be decoded. Nil draws Fallback in the same slot.
	Bitmap *ui.Bitmap
	// Size is the slot's side in DIP. Zero means SlotSize.
	Size float32
	// Fallback is the icon the row shows today. It is drawn unchanged, so a
	// row without a thumbnail looks exactly as it did before.
	Fallback *ui.SVG
	// Tint is the fallback's ink; the thumbnail paints itself.
	Tint s.Color
	// Radius overrides the slot's corner in DIP. Zero uses Radius(Size).
	Radius float32
	// Edge, when set, is a hairline drawn on the picture's edge. A dark
	// photograph on a dark row would otherwise have no boundary of its own;
	// the fallback icon never takes it, because it is drawn exactly as before.
	Edge s.Color
}

// Draw renders one icon slot. A ready bitmap is clipped to the slot's rounded
// square; otherwise the caller's fallback icon is drawn in the same box, so
// the row never shifts when the picture arrives and never shows a placeholder
// that has to be replaced.
func Draw(req Request) ui.Element {
	size := req.Size
	if size <= 0 {
		size = SlotSize
	}
	radius := req.Radius
	if radius <= 0 {
		radius = Radius(size)
	}
	// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	slot := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center))
	if req.Bitmap == nil {
		slot.Children(func() {
			if req.Fallback != nil {
				// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(req.Tint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(req.Fallback).Style(s.Width(size), s.Height(size), s.TextColor(req.Tint))
			}
		})
		return slot
	}
	// The bitmap is already square and cover-cropped, so the slot only rounds
	// its corners. ClipInset, not Clip, because the radius is the point: a
	// square picture in a rounded row would otherwise wear four hard corners.
	// TODO(mygo 1.0): ClipInset is an attribute now: s.ClipInset(s.Inset{Top, Right, Bottom, Left})
	slot = slot.ClipInset(0, 0, 0, 0, radius)
	slot.Children(func() {
		// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Image(req.Bitmap).Style(s.Width(size), s.Height(size))
		if req.Edge != (s.Color{}) {
			// Half a DIP: at 2x it is one device pixel, enough to say where a
			// picture ends without eating the 14 DIP slot. It is a child after
			// the picture, not the slot's own border: the image fills the slot
			// and would cover a border painted underneath it.
			// TODO(mygo 1.0): .Radius(radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(req.Edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(radius), s.BorderWidth(0.5), s.BorderColor(req.Edge)).IgnoreInput(true)
		}
	})
	return slot
}
