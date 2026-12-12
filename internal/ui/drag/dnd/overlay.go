package dnd

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// The drop-zone overlay is the drag design's rule for "a drag is over here",
// and dnd.DropOverlay is its one body. The rule: the overlay's box is the
// zone's own FULL box, its padding included — the zone's padding is the
// overlay's inner air, never something the overlay eats. A band drawn at the
// content edge runs its stroke along the first pill's or the row label's
// edge, which is their breathing room; from the zone's box the content stands
// inside the band, and the stroke lands in the whitespace. The radius is the
// rounding the zone's content already uses, so the band hugs the shape the
// reader knows. The material — fill, dashed line, widths — is the theme's
// (theme.DropZone*), monochrome, so it sits on any surface without spending
// the accent, which selection and the drag indicator own.
//
// Painted from the zone's DrawOver, over its children: the fill lifts the
// zone, the dashes name where it ends, and the surface's own affordances (the
// strip's hover wash, the tree's insertion line) keep their jobs alongside
// it.
func DropOverlay(p *ui.Painter, r ui.Rect, radius float32, dark bool) {
	ink := s.RGB(0, 0, 0)
	if dark {
		ink = s.RGB(255, 255, 255)
	}
	p.Fill(r, ink.Alpha(theme.DropZoneFillAlpha), radius)
	p.StrokeDashed(r, ink.Alpha(theme.DropZoneLineAlpha), radius, theme.DropZoneLineWidth)
}
