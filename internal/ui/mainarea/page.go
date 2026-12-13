// Package mainarea is the frame the main content area mounts: its top, its
// metadata line, its content and the side-sheet slot. It exists because a
// picture body and a note body must measure the same, not because their
// content is the same. The content stays with its owner (the editor's scroll
// view, the media body's fitted picture); the frame is the part they share.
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
// main area with no header: both TopInset and HeaderHeight are zero.
type MainFrame struct {
	// TopInset is where the page's first line starts under the chrome: the
	// document header's band, or a taller native title bar, one grid step
	// trimmed. Both pages read it from App.pageTopInset.
	TopInset float32
	// HeaderHeight is the band an in-flow header spends. A floating header
	// spends nothing here because it paints over the page.
	HeaderHeight float32
	// HeaderFloats says the header is an overlay, so the content does not
	// subtract its band.
	HeaderFloats bool
	// MetadataHeight is the metadata row's height, or zero for a main area with
	// no row. It is the properties feature's MetadataRowHeight; the frame takes
	// it as a value so this package does not import a feature.
	MetadataHeight float32
}

// MainTop is where the main area's first line starts. A caller that supplies no
// inset is assumed to start a full header band under the top, the
// conservative reading.
func (f MainFrame) MainTop() float32 {
	if f.TopInset > 0 {
		return f.TopInset
	}
	if f.HeaderHeight > 0 {
		return f.HeaderHeight
	}
	return 0
}

// ContentTop is where the content starts: the main-area top, then the metadata row
// and its gap, less the band an in-flow header has already spent. A floating
// header has spent nothing, so the content starts a full row below the top.
func (f MainFrame) ContentTop() float32 {
	top := f.MainTop()
	if f.MetadataHeight > 0 {
		top += f.MetadataHeight + MetadataGap
	}
	if !f.HeaderFloats {
		top -= f.HeaderHeight
	}
	if top < 0 {
		return 0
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

// RenderMain draws the shared main-area frame: paper, header, top, body, and
// the metadata line pinned at the main-area top on the centred column.
//
// The sheet is deliberately not drawn here. The window shell owns the pane
// seam, the main area's trailing inset and the inspector's animation, and
// it places the sheet on the band's floor beside the canvas; a sheet drawn by
// the main area would be a second seam and a second top. The slot is vocabulary, not a
// second renderer.
func RenderMain(frame MainFrame, slots MainSlots) {
	c := ui.Current()
	// TODO(mygo 1.0): .Background(appearance.Paper(c.Theme().Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(appearance.Paper(c.Theme().Dark))).Children(func() {
		if slots.Header != nil {
			slots.Header()
		}
		if top := frame.ContentTop(); top > 0 {
			// TODO(mygo 1.0): .Height(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Height(top), s.NoShrink(true)).Key("page-top")
		}
		if slots.Body != nil {
			slots.Body()
		}
		if slots.Metadata != nil {
			// TODO(mygo 1.0): .Top(frame.MainTop()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(frame.MetadataHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("page-metadata").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(frame.MainTop()), s.Height(frame.MetadataHeight), s.Align(s.Center)).Children(func() {
				MainMetadata(0, 0, func(column ui.Element) {
					column.Children(slots.Metadata)
				})
			})
		}
	})
}

// MainMetadata draws one row on the main area's centred column: the gutter on
// each side, the column's widest span, and the caller's own content. A caller
// that owns a different column (the editor's measured one) passes it; a caller
// that shares the app's main area passes zero for the theme's values.
//
// mount receives the inner column before its children are built, so a caller
// that measures the row (the editor binds its header handle to it) can attach
// before the row commits.
func MainMetadata(column, gutter float32, mount func(ui.Element)) ui.Element {
	if column <= 0 {
		column = appearance.PageColumn
	}
	if gutter <= 0 {
		gutter = appearance.PageGutter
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
