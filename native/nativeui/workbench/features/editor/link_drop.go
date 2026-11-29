package editor

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/features/editor/render"
	"muse/nativeui/workbench/framework/components/grip"
	"muse/nativeui/workbench/framework/dnd"
	"muse/nativeui/workbench/framework/linkfmt"
)

// A dropped link goes through three states, the way a text caret does:
//
//  1. the pointer picks the place: a caret marks the exact source boundary,
//     which for a block of its own is the start of the line it would hold,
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
	// block says the link is a block of its own, marked by the insertion bar,
	// rather than an inline edit, marked by a caret at the character.
	block bool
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
// A table cell takes the link inline. Every other safe place takes it as a
// block of its own at a block boundary, never inside a line's text, so the
// write cannot cut a Markdown unit open; the rule is linkDropPlaceAt. A place
// that would do so refuses the drop and the pointer says so.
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
	place := linkDropPlace{offset: -1}
	link := ""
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
			written := e.linkDropText(carried.Item)
			if written == "" {
				return true
			}
			landed, legal := e.linkDropPlaceAt(ui.Point{X: x, Y: y + e.scroll.Y})
			if !legal {
				return true
			}
			place, link = landed, written
			return false
		},
		Drop: func(dnd.Carried) {
			e.insertLink(place, link)
			// The source moved under the pointer: a preview of the old text
			// cannot describe the document as it is now.
			e.linkPreview = linkDropPreview{offset: -1}
		},
	})
	if !over {
		e.linkPreview = linkDropPreview{offset: -1}
		// Takes reports only what the zone takes, so a refusal and a pointer
		// off the page look alike here. Ask the page itself: a drag it could
		// take, over a place it refuses, is the pointer's to refuse too.
		if _, carried := ui.DragOver[dnd.Carried](page); carried {
			text.Cursor(ui.CursorNotAllowed)
		}
		return
	}
	x, y, _ := page.PointerPosition()
	point := ui.Point{X: x, Y: y + e.scroll.Y}
	if e.linkPreview.offset != place.offset || moved(e.linkPreview.point, point) {
		preview := linkDropPreview{offset: place.offset, point: point, settled: now, block: place.block}
		if rect, ok := e.linkDropRect(place); ok {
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
		size = defaultBodySize
	}
	width, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Font: e.opts.Font})
	return width
}

// linkDropRect is the box the preview marks: the caret at an inline place, or
// the line the new block takes. A block's line sits one blank line below the
// block it follows, because that is where the edit puts it: a blank line takes
// no margin of its own, and the paragraph under a blank line takes no top
// margin, so the link starts exactly one line height under the block.
func (e *Editor) linkDropRect(place linkDropPlace) (ui.Rect, bool) {
	if !place.block {
		return e.caretRect(place.offset)
	}
	lineH := e.lk.size * e.lk.lh
	if lineH <= 0 {
		return ui.Rect{}, false
	}
	y := e.padTop
	if place.atStart {
		// The lines above the first block stay, and the link takes the line
		// after them; a document of nothing but lines starts with the link.
		blanks, block := 0, false
		for _, l := range e.leaves {
			if l.isLine() {
				blanks++
				continue
			}
			block = true
			break
		}
		if block {
			y = e.padTop + float32(blanks)*lineH
		}
	} else if l := e.blockLeafAt(place.offset); l != nil {
		y = l.y + l.h + lineH
	}
	return ui.Rect{X: e.colX, Y: y, W: 2, H: lineH}, true
}

// blockLeafAt returns the last block leaf at or above off: the bottom of the
// block a place at off follows.
func (e *Editor) blockLeafAt(off int) *leaf {
	for i := len(e.leaves) - 1; i >= 0; i-- {
		l := e.leaves[i]
		if l.isLine() || e.foldHidden(l) || l.lineStart > off {
			continue
		}
		return l
	}
	return nil
}

// paintLinkDrop draws the frame's preview: the caret, or the gap it opened
// into, or, for a block of its own, the insertion bar at the boundary it takes.
// It runs inside the editor's own paint pass, after the document, so the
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
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if preview.block {
		// A block of its own is a boundary, not a character: the bar grows out
		// of the column's middle as the pointer rests and fades in with its
		// width, so the text it would separate stays readable under it.
		if preview.open <= 0 {
			return
		}
		w := max(grip.BarThickness, e.colW*preview.open)
		e.paintBlockBar(p, ui.Rect{X: e.colX + (e.colW-w)/2, Y: preview.rect.Y - 1, W: w, H: grip.BarThickness + 2}, bounds, grip.Accent(p.Theme()).Alpha(preview.open))
		return
	}
	if preview.open > 0 {
		rect.W = 2 + (max(preview.width, 2)-2)*preview.open
	}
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
