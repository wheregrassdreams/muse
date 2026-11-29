package editor

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/features/editor/render"
	"muse/nativeui/workbench/framework/dnd"
	"muse/nativeui/workbench/framework/linkfmt"
)

// A dropped link goes through three states, the way a text caret does:
//
//  1. the pointer picks the place: a caret marks the exact source boundary,
//  2. staying still opens a gap of the link's own width, so the preview shows
//     the room the link takes rather than the point it might take,
//  3. releasing writes it.
//
// Moving the pointer to a new place returns the preview to a caret, so the gap
// always describes the drop that would happen now.
const (
	// linkDropDwell is how long the pointer rests before the caret opens.
	linkDropDwell = 400 * time.Millisecond
	// linkDropOpenFor is how long the gap takes to open.
	linkDropOpenFor = 160 * time.Millisecond
	// linkDropJitter is the movement that still counts as standing still.
	linkDropJitter = 2.0
)

// linkDropPreview is the drop preview of the frame it is drawn in. offset is
// negative when no legal place is under the pointer.
type linkDropPreview struct {
	offset  int
	point   ui.Point
	settled time.Time
	// rect is the insertion point in document coordinates, as caretRect gives
	// it; width is the link's own width, open how far the gap has opened.
	rect  ui.Rect
	width float32
	open  float32
}

// linkDropFrame previews a link dropped into this document, and writes it when
// the pointer is released. A note or a file dragged from the tree, the tab
// strip or an overview card lands as a link; a folder has nothing to point at.
//
// Only a table cell takes a link. Every other place in the document is inside
// a Markdown unit — a heading line, a list item, a fence — where an inline
// write would cut the unit open, so the drop stays illegal there and the
// pointer says so.
//
// page is the viewport the drop lands on, and where the pointer is read: the
// document element inside it already answers the native file drag, and a
// toolkit element takes one dragged type at a time. text is the surface the
// pointer shape belongs to.
func (e *Editor) linkDropFrame(c *ui.Context, page, text ui.Element) {
	if e == nil {
		return
	}
	now := c.Now()
	offset, link := -1, ""
	over := dnd.Takes(page, dnd.Zone{
		Accepts: []dnd.Kind{dnd.Note, dnd.File},
		Refuse: func(carried dnd.Carried) bool {
			if carried.ID == "" {
				return true
			}
			x, y, inside := page.PointerPosition()
			if !inside {
				return true
			}
			landed, legal := e.CellInsertion(ui.Point{X: x, Y: y + e.scroll.Y})
			if !legal {
				return true
			}
			written := e.linkDropText(carried.Item)
			if written == "" {
				return true
			}
			offset, link = landed, written
			return false
		},
		Drop: func(dnd.Carried) {
			e.InsertInline(offset, link)
			// The source moved under the pointer: a preview of the old text
			// cannot describe the document as it is now.
			e.linkPreview = linkDropPreview{offset: -1}
		},
	})
	if !over {
		e.linkPreview = linkDropPreview{offset: -1}
		return
	}
	if offset < 0 {
		// A drag this document could take, but not here.
		text.Cursor(ui.CursorNotAllowed)
		e.linkPreview = linkDropPreview{offset: -1}
		return
	}
	x, y, _ := page.PointerPosition()
	point := ui.Point{X: x, Y: y + e.scroll.Y}
	if e.linkPreview.offset != offset || moved(e.linkPreview.point, point) {
		preview := linkDropPreview{offset: offset, point: point, settled: now}
		if rect, ok := e.caretRect(offset); ok {
			preview.rect = rect
			preview.width = e.linkDropWidth(c, link)
		}
		e.linkPreview = preview
		c.After(linkDropDwell)
		return
	}
	// Stillness opens the gap; the width is a function of when the pointer
	// stopped, so a dropped frame moves the animation on rather than losing it.
	rested := now.Sub(e.linkPreview.settled) - linkDropDwell
	if rested < 0 {
		c.After(-rested)
		return
	}
	open := min(1, float32(rested)/float32(linkDropOpenFor))
	e.linkPreview.open = 1 - (1-open)*(1-open)
	if open < 1 {
		c.After(16 * time.Millisecond)
	}
}

// linkDropText is what dropping item writes, in the vault's own link shape or
// in Markdown, as the preference says.
func (e *Editor) linkDropText(item dnd.Item) string {
	format := linkfmt.Markdown
	if e.opts.Wikilinks {
		format = linkfmt.Wiki
	}
	return linkfmt.Link(item, format, e.linkDropDir())
}

// linkDropDir is the directory of this note, vault-relative: a Markdown link
// is a path read from the note that holds it, so it must start here.
func (e *Editor) linkDropDir() string {
	root, path := e.opts.AssetRoot, e.opts.CurrentPath
	if root == "" || path == "" {
		return ""
	}
	dir, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || filepath.IsAbs(dir) || dir == "." || dir == ".." || strings.HasPrefix(dir, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(dir)
}

// linkDropWidth is how wide text would be in the body's own type, so the
// opened gap is the room the link takes and not an estimate of it.
func (e *Editor) linkDropWidth(c *ui.Context, text string) float32 {
	size := e.opts.FontSize
	if size <= 0 {
		size = 16
	}
	width, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Font: e.opts.Font})
	return width
}

// paintLinkDrop draws the frame's preview: the caret, or the gap it opened
// into. It runs inside the editor's own paint pass, after the document, so the
// preview sits above the text it would change.
func (e *Editor) paintLinkDrop(p *ui.Painter, bounds ui.Rect) {
	preview := e.linkPreview
	if preview.offset < 0 || preview.rect.W <= 0 || preview.rect.H <= 0 {
		return
	}
	rect := ui.Rect{
		X: bounds.X + preview.rect.X,
		Y: bounds.Y + preview.rect.Y,
		W: 2,
		H: max(preview.rect.H, 12),
	}
	if preview.open > 0 {
		rect.W = 2 + (max(preview.width, 2)-2)*preview.open
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if preview.open <= 0 {
		render.PaintOverlay(p, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: rect.X - 1, W: 2, Y: rect.Y, H: rect.H}, Color: e.lk.caret.Alpha(.86), Radius: 1})
		return
	}
	// A gap this wide is low-contrast on purpose: it describes a layout change
	// without competing with the text it is about.
	render.PaintOverlay(p, render.Overlay{Kind: render.FillOverlay, Bounds: rect, Color: e.lk.muted.Alpha(.18 * preview.open), Radius: 3})
}

// moved reports whether the pointer left the place it chose.
func moved(from, to ui.Point) bool {
	return abs(from.X-to.X) > linkDropJitter || abs(from.Y-to.Y) > linkDropJitter
}

func abs(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}
