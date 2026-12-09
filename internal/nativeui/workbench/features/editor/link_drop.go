package editor

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	inlineblock "github.com/wheregrassdreams/muse-editor/markdown/inline"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/grip"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dnd"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/linkfmt"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
)

// A dropped link goes through three states, the way a text caret does:
//
//  1. the pointer picks the place: a caret marks the exact source boundary,
//     which for a block of its own is the start of the line it would hold,
//  2. staying still opens a gap of the link's own width, so the preview shows
//     the room the link takes rather than the point it might take. Once it
//     opens, the gap is the link's label laid out in the line: the words
//     after it move and wrap as if the link were already written, and only
//     the tint that marks the room is painted,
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
	// text is how the link reads once written: the label its brackets and
	// destination hide. The settled gap lays this text out at offset, so the
	// words after it take the room the link takes. leaf is the line it is
	// laid out on, while the drop is inline: the paint marks the room the
	// layout gave the piece.
	text string
	leaf *leaf
}

// inlineDrop is the label a settled inline drop lays out as if it were
// already written, at a source offset of the document.
type inlineDrop struct {
	at   int
	text string
}

// dropInline is the placeholder the document's layout must include for the
// preview of this frame: none before the pointer rests, and none for a block
// drop, which marks a line instead of taking room in one.
func (e *Editor) dropInline() inlineDrop {
	p := e.linkPreview
	if p.offset < 0 || p.block || p.open <= 0 || p.text == "" {
		return inlineDrop{}
	}
	return inlineDrop{at: p.offset, text: p.text}
}

// forLeaf returns the placeholder as the leaf lays it out, or none when it
// belongs to another leaf. Its offset is relative to the leaf's first line,
// which is what the leaf's display pieces are measured from.
func (d inlineDrop) forLeaf(l *leaf) inlineDrop {
	if d.text == "" || l == nil || d.at < l.start || d.at > l.end {
		return inlineDrop{}
	}
	d.at -= l.lineStart
	return d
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
	// A settled placeholder is real layout, not paint: when this frame's
	// preview is not the one the frame was laid out for, ask for the next
	// frame to lay the document out around what the user now sees.
	before := e.dropInline()
	defer func() {
		if e.dropInline() != before {
			c.After(16 * time.Millisecond)
		}
	}()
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
	// A settled placeholder moves the text the pointer rests on, so the hit
	// test can land on another character without the pointer moving at all.
	// The place the pointer chose is the one to judge until it moves again;
	// following the reflow would withdraw the gap, restart the dwell and put
	// the text back, frame after frame.
	still := !moved(e.linkPreview.point, point)
	settled := e.dropInline() != (inlineDrop{})
	if !still || e.linkPreview.offset != place.offset && !settled {
		// The old placeholder is not the place the pointer is at now: take it
		// out before measuring the caret there, or the caret would be drawn
		// across a gap that is about to close.
		if e.dropInline() != (inlineDrop{}) {
			e.linkPreview = linkDropPreview{offset: -1}
			e.layoutIfNeeded()
		}
		preview := linkDropPreview{offset: place.offset, point: point, settled: now, block: place.block, text: linkDisplayText(link)}
		if rect, ok := e.linkDropRect(place); ok {
			preview.rect = rect
			if !place.block {
				preview.leaf = e.unitAt(place.offset)
			}
		}
		preview.width = e.linkDropWidth(c, preview.text)
		if preview.width <= 0 && !place.block {
			// An embed reads as an object, not as a label: its source is the
			// only hint of the room it takes, and it still marks a gap.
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
	motion.Frame(c, open < 1)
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

// linkDisplayText is how link reads once written: the label between its
// brackets and its destination. That is the text the line lays out, and the
// room the settled placeholder keeps. An embed reads as an object, not text,
// and so has no text width to keep.
func linkDisplayText(link string) string {
	switch {
	case strings.HasPrefix(link, "![["):
		return ""
	case strings.HasPrefix(link, "[["):
		for _, wiki := range inlineblock.ParseWikiLinks(link, 0, len(link)) {
			if wiki.LabelFrom >= 0 && wiki.LabelTo <= len(link) {
				return link[wiki.LabelFrom:wiki.LabelTo]
			}
		}
	case strings.HasPrefix(link, "["):
		open := strings.IndexByte(link, '[')
		close := strings.Index(link[open:], "](")
		if open >= 0 && close > open+1 {
			return link[open+1 : open+close]
		}
	}
	return ""
}

// linkDropWidth is how wide the link's label is in the body's own type, so
// the opened gap is the room the link takes and not an estimate of it.
func (e *Editor) linkDropWidth(c *ui.Context, text string) float32 {
	if text == "" {
		return 0
	}
	size := e.opts.FontSize
	if size <= 0 {
		size = defaultBodySize
	}
	font := e.opts.Font
	if font == "" {
		font = e.lk.font
	}
	width, _ := c.MeasureText(0, ui.Span{Text: text, Size: size, Font: font})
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
		// The settled gap is the piece's own room in the layout: the words
		// after it have moved. Paint that room, where the layout put it, and
		// fall back to the caret's box for the one frame its layout is still
		// the old one's.
		if rects, ok := e.linkDropBand(preview); ok {
			for _, r := range rects {
				render.PaintOverlay(p, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{
					X: bounds.X + r.X, Y: bounds.Y + r.Y, W: r.W, H: r.H,
				}, Color: e.lk.muted.Alpha(.18 * preview.open), Radius: 3})
			}
			return
		}
	}
	if preview.open <= 0 {
		render.PaintOverlay(p, render.Overlay{Kind: render.FillOverlay, Bounds: ui.Rect{X: rect.X - 1, W: 2, Y: rect.Y, H: rect.H}, Color: e.lk.caret.Alpha(.86), Radius: 1})
		return
	}
	rect.W = 2 + (max(preview.width, 2)-2)*preview.open
	// A gap this wide is low-contrast on purpose: it describes a layout change
	// without competing with the text it is about.
	render.PaintOverlay(p, render.Overlay{Kind: render.FillOverlay, Bounds: rect, Color: e.lk.muted.Alpha(.18 * preview.open), Radius: 3})
}

// linkDropBand returns where the layout laid the settled placeholder out, in
// document coordinates. ok is false while the frame's layout is still the
// one without it.
func (e *Editor) linkDropBand(preview linkDropPreview) ([]ui.Rect, bool) {
	u := preview.leaf
	if u == nil || u.view == nil || u.view.layout == nil || u.view.drop[1] <= u.view.drop[0] {
		return nil, false
	}
	rects := u.view.layout.SelectionRects(ui.TextInputRange{Start: u.view.drop[0], End: u.view.drop[1]})
	x := u.x + u.view.tx - blockScrollOffset(u)
	y := u.y + u.view.ty
	for i := range rects {
		rects[i].X += x
		rects[i].Y += y
	}
	return rects, len(rects) > 0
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
