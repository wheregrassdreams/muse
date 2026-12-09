// Package pageshell is the frame a document page mounts: the page's top, its
// metadata line, its content and the side-sheet slot. It exists because a
// picture page and a note page must measure the same, not because their
// content is the same. The content stays with its owner (the editor's scroll
// view, the media page's fitted picture); the frame is the part they share.
package pageshell

import (
	"github.com/egoist/mygo/ui"

	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// MetadataGap is the air between the metadata row's bottom and the first line
// of content. A note's title starts here; a picture's content starts here.
const MetadataGap float32 = 12

// Frame is the page geometry the window supplies. The zero value is a page
// with no chrome: both TopInset and HeaderHeight are zero.
type Frame struct {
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
	// MetadataHeight is the metadata row's height, or zero for a page with no
	// row. It is the properties feature's MetadataRowHeight; the frame takes
	// it as a value so this package does not import a feature.
	MetadataHeight float32
}

// PageTop is where the page's first line starts. A caller that supplies no
// inset is assumed to start a full header band under the top, the
// conservative reading.
func (f Frame) PageTop() float32 {
	if f.TopInset > 0 {
		return f.TopInset
	}
	if f.HeaderHeight > 0 {
		return f.HeaderHeight
	}
	return 0
}

// ContentTop is where the content starts: the page top, then the metadata row
// and its gap, less the band an in-flow header has already spent. A floating
// header has spent nothing, so the content starts a full row below the top.
func (f Frame) ContentTop() float32 {
	top := f.PageTop()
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

// Slots are the four things a page contributes. Chrome and Content are the
// page's own; Metadata is the shared line; Sheet is the right-hand surface the
// window shell mounts beside the page, named here so the frame has one
// vocabulary rather than a page that happens to know about a pane.
type Slots struct {
	Chrome   func()
	Metadata func()
	Content  func()
	Sheet    func()
}

// Render draws the shared page frame: paper, chrome, top, content, and the
// metadata line pinned at the page top on the centred page column.
//
// The sheet is deliberately not drawn here. The window shell owns the pane
// seam, the page's trailing inset and the inspector's animation, and it places
// the sheet on the band's floor beside the canvas; a sheet drawn by the page
// would be a second seam and a second top. The slot is vocabulary, not a
// second renderer.
func Render(c *ui.Context, frame Frame, slots Slots) {
	ui.Column(c).Fill().Background(appearance.Paper(c.Theme().Dark)).Children(func() {
		if slots.Chrome != nil {
			slots.Chrome()
		}
		if top := frame.ContentTop(); top > 0 {
			ui.Box(c).Height(top).Shrink(0).Key("page-top")
		}
		if slots.Content != nil {
			slots.Content()
		}
		if slots.Metadata != nil {
			ui.Row(c).Key("page-metadata").Absolute().Left(0).Right(0).Top(frame.PageTop()).
				Height(frame.MetadataHeight).AlignItems(ui.Center).Children(func() {
				MetadataRow(c, 0, 0, func(column ui.Element) {
					column.Children(slots.Metadata)
				})
			})
		}
	})
}

// MetadataRow draws one row on the page's centred column: the gutter on each
// side, the column's widest span, and the caller's own content. A caller that
// owns a different column (the editor's measured one) passes it; a caller that
// shares the app's page passes zero for the theme's values.
//
// mount receives the inner column before its children are built, so a caller
// that measures the row (the editor binds its header handle to it) can attach
// before the row commits.
func MetadataRow(c *ui.Context, column, gutter float32, mount func(ui.Element)) ui.Element {
	if column <= 0 {
		column = appearance.PageColumn
	}
	if gutter <= 0 {
		gutter = appearance.PageGutter
	}
	row := ui.Row(c).FillWidth().Shrink(0).Padding(0, gutter).Justify(ui.Center).AlignItems(ui.Center)
	row.Children(func() {
		inner := ui.Column(c).Grow(1).MaxWidth(column)
		if mount != nil {
			mount(inner)
		}
	})
	return row
}
