// Package mainarea is the frame the main content area mounts: its header, its
// metadata line, its body and the side-sheet slot. It exists because a
// picture body, a note body and the collection overview must measure the same,
// not because their content is the same. The content stays with its owner (the
// editor's scroll view, the media body's fitted picture, the overview's grid);
// the frame is the part they share.
//
// The header is the frame's first child, in flow: it is inside the main card
// and the body starts below it. There is no second header path and no overlay
// header.
package mainarea

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// MetadataGap is the air between the metadata row's bottom and the first line
// of content. A note's title starts here; a picture's content starts here.
const MetadataGap float32 = 12

// MainFrame is the main-area geometry the window supplies. The zero value is a
// main area with no header: TopInset, HeaderHeight and MetadataHeight are zero.
type MainFrame struct {
	// TopInset is where the main area starts under window chrome the card did
	// not already supply: a taller native title bar, or a band the caller lays
	// the frame under. The shell's card path leaves it zero because the card
	// itself starts on the band's floor; the frame adds no second inset.
	TopInset float32
	// HeaderHeight is the in-flow header band. It is the shell's one document
	// header height, so the body starts below it.
	HeaderHeight float32
	// MetadataHeight is the metadata row's height, or zero for a main area with
	// no row. It is the properties feature's MetadataRowHeight; the frame takes
	// it as a value so this package does not import a feature.
	MetadataHeight float32
	// Canvas says the main area is the window's own overview canvas rather than
	// paper: the frame then paints no ground and the body owns the material.
	Canvas bool
}

// MainTop is where the main area's first line starts: the header's top.
func (f MainFrame) MainTop() float32 {
	return max(f.TopInset, 0)
}

// HeaderBottom is where the in-flow header ends and the metadata row (when
// there is one) starts.
func (f MainFrame) HeaderBottom() float32 {
	return f.MainTop() + max(f.HeaderHeight, 0)
}

// ContentTop is where the body starts: the header's bottom, then the metadata
// row and its gap. It is the frame's one top calculation; callers do not add a
// header band of their own.
func (f MainFrame) ContentTop() float32 {
	top := f.HeaderBottom()
	if f.MetadataHeight > 0 {
		top += f.MetadataHeight + MetadataGap
	}
	return top
}

// MainSlots are the four things the main area contributes. Header and Body are
// its own; Metadata is the shared line; Sheet is the right-hand surface the
// window shell mounts beside the main area, named here so the frame has one
// vocabulary rather than a main area that happens to know about a pane.
type MainSlots struct {
	Header   func()
	Metadata func()
	Body     func()
	Sheet    func()
}

// RenderMain draws the shared main-area frame: paper (or the overview's own
// canvas), the header as the first in-flow child, the metadata line on the
// centred column, and the body below both.
//
// The sheet is deliberately not drawn here. The window shell owns the pane
// seam, the main area's trailing inset and the inspector's animation, and
// it places the sheet on the band's floor beside the canvas; a sheet drawn by
// the main area would be a second seam and a second top. The slot is
// vocabulary, not a second renderer.
func RenderMain(frame MainFrame, slots MainSlots) {
	c := ui.Current()
	if c == nil {
		return
	}
	if slots.Header == nil {
		// No header means no band: the body is the whole top, not a page with
		// an empty strip above it.
		frame.HeaderHeight = 0
	}
	background := appearance.Paper(c.Theme().Dark)
	column := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	if !frame.Canvas {
		column.Style(s.Background(background))
	}
	column.Children(func() {
		if top := frame.MainTop(); top > 0 {
			ui.Box().Style(s.Height(top), s.NoShrink(true)).Key("main-top")
		}
		if slots.Header != nil {
			slots.Header()
		}
		if slots.Metadata != nil && frame.MetadataHeight > 0 {
			// The row is pinned to the header's bottom, so scrolling the body
			// never moves it and no second top is computed for it.
			ui.Row().Key("main-metadata").Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0),
				s.Top(frame.HeaderBottom()), s.Height(frame.MetadataHeight),
				s.Align(s.Center),
			).Children(func() {
				MainMetadata(0, 0, func(inner ui.Element) {
					inner.Children(slots.Metadata)
				})
			})
		}
		if gap := frame.ContentTop() - frame.HeaderBottom(); gap > 0 {
			ui.Box().Style(s.Height(gap), s.NoShrink(true)).Key("main-content-top")
		}
		if slots.Body != nil {
			slots.Body()
		}
	})
}

// MainMetadata draws one row on the main area's centred column: the gutter on
// each side, the column's widest span, and the caller's own content. A caller
// that owns a different column (the editor's measured one) passes it; a caller
// that shares the app's main area passes zero for the theme's values.
//
// mount receives the inner column before its children are built, so a caller
// that measures the row can attach before the row commits.
func MainMetadata(column, gutter float32, mount func(ui.Element)) ui.Element {
	if column <= 0 {
		column = appearance.MainColumn
	}
	if gutter <= 0 {
		gutter = appearance.MainGutter
	}
	row := ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(0, gutter), s.Justify(s.Center), s.Align(s.Center))
	row.Children(func() {
		inner := ui.Column().Style(s.Grow(1), s.MaxWidth(column))
		if mount != nil {
			mount(inner)
		}
	})
	return row
}
