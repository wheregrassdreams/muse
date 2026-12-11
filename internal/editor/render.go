package editor

import (
	"github.com/egoist/mygo/ui"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
)

func (e *Editor) visibleRenderBlocks(resources *editorRenderResources) []render.Block {
	if e == nil || resources == nil {
		return nil
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.layoutIfNeeded()
	top := e.scroll.Y - 40
	bottom := e.scroll.Y + e.viewH + 40
	if e.viewH <= 0 {
		bottom = e.docH
	}
	visible := e.paintVisibleSpan(top, bottom)
	blocks := render.ProjectCallouts(e.calloutLines(visible), top, bottom)
	for _, leaf := range visible {
		if leaf.kind == kTable && leaf.tab != nil {
			for _, row := range leaf.tab.rows {
				for _, cell := range row {
					blocks = append(blocks, e.visibleRenderBlock(cell, resources)...)
				}
			}
			continue
		}
		blocks = append(blocks, e.visibleRenderBlock(leaf, resources)...)
	}
	return blocks
}

func (e *Editor) visibleRenderBlock(leaf *leaf, resources *editorRenderResources) []render.Block {
	if leaf == nil {
		return nil
	}
	var blocks []render.Block
	view := leaf.view
	if view == nil {
		return nil
	}
	if view.layout != nil && view.diagramModel == nil {
		w, h := view.layout.Size()
		blocks = append(blocks, render.Block{
			Kind:   render.TextBlock,
			Bounds: ui.Rect{X: leaf.x, Y: leaf.y, W: max(w, leaf.w), H: max(h, leaf.h)},
			Layout: view.layout, TextX: leaf.x - blockScrollOffset(leaf) + view.tx, TextY: leaf.y + view.ty,
		})
	}
	if view.block != nil {
		object := view.block
		object.refreshAssetBitmap()
		bounds := ui.Rect{X: leaf.x - blockScrollOffset(leaf) + view.bx, Y: leaf.y + view.by, W: object.w, H: object.h}
		switch {
		case object.embed != nil:
			children := object.embed.visibleRenderBlocks(resources)
			blocks = append(blocks, render.Block{Kind: render.EmbedBlock, Bounds: bounds, Children: children, Label: object.embedBlocked})
		case object.bmp != nil:
			blocks = append(blocks, render.Block{Kind: render.ImageBlock, Bounds: bounds, Resource: resources.addImage(object.bmp), Alt: object.alt})
		case object.math != nil:
			blocks = append(blocks, render.Block{Kind: render.MathBlock, Bounds: bounds, Resource: resources.addMath(object.math, e.lk.dark, e.lk.font, e.mathRenderer)})
		case object.embedBlocked != "":
			blocks = append(blocks, render.Block{Kind: render.EmbedBlock, Bounds: bounds, Label: object.embedBlocked})
		}
	}
	if view.diagramModel != nil {
		box, _ := e.diagramBox(leaf, view, 0, 0)
		blocks = append(blocks, render.Block{Kind: render.DiagramBlock, Bounds: box, Resource: resources.addDiagram(e.diagramVisual(view.diagramModel))})
	}
	return blocks
}

func (e *Editor) renderStyle() render.Style {
	return render.Style{
		Dark: e.lk.dark, Text: e.lk.text, Muted: e.lk.muted, Accent: e.lk.accent,
		Panel: e.lk.panel, Border: e.lk.border, Selection: e.lk.selection,
		Caret: e.lk.caret, QuoteBar: e.lk.quoteBar, Font: e.lk.font,
		Mono: e.lk.mono, HeadingFont: e.lk.headingFont,
		BodyWeight: e.lk.bodyWeight, MonoWeight: e.lk.monoWeight,
		FontSize: e.lk.size, LineHeight: e.lk.lh,
		Heading: e.lk.heading, Marker: e.lk.marker, Link: e.lk.link, LinkHover: e.lk.linkHover,
		InlineCodeText: e.lk.codeText, InlineCodeBackground: e.lk.codeBg, MarkBackground: e.lk.markBg,
	}
}

// editorRenderResources is a frame-scoped set of visible assets. It stores
// only decoded presentation values and is discarded as soon as Paint returns.
type editorRenderResources struct {
	next         render.ResourceID
	images       map[render.ResourceID]*ui.Bitmap
	maths        map[render.ResourceID]render.MathVisual
	mathSources  map[render.ResourceID]*texmath.Raster
	mathPainters map[render.ResourceID]MathRenderer
	diagrams     map[render.ResourceID]markdownui.Diagram
}

// editorRenderScratch owns reusable frame and resource buffers. The host
// resets it under paintMu and render borrows the slices only for Paint.
type editorRenderScratch struct {
	blocks     []render.Block
	behind     []render.Overlay
	inFront    []render.Overlay
	clip       ui.Rect
	clipRadius float32
	resources  editorRenderResources
}

func (s *editorRenderScratch) reset() {
	s.blocks = s.blocks[:0]
	s.behind = s.behind[:0]
	s.inFront = s.inFront[:0]
	s.clip = ui.Rect{}
	s.clipRadius = 0
	s.resources.reset()
}

func (s *editorRenderScratch) addBlock(block render.Block) {
	if s.clip.W > 0 && s.clip.H > 0 && block.Clip.W == 0 {
		block.Clip, block.ClipRadius = s.clip, s.clipRadius
	}
	s.blocks = append(s.blocks, block)
}

func (s *editorRenderScratch) addOverlay(overlay render.Overlay, front bool) {
	if s.clip.W > 0 && s.clip.H > 0 {
		if overlay.Clip.W > 0 && overlay.Clip.H > 0 {
			x1, y1 := max(s.clip.X, overlay.Clip.X), max(s.clip.Y, overlay.Clip.Y)
			x2, y2 := min(s.clip.X+s.clip.W, overlay.Clip.X+overlay.Clip.W), min(s.clip.Y+s.clip.H, overlay.Clip.Y+overlay.Clip.H)
			if x2 <= x1 || y2 <= y1 {
				return
			}
			overlay.Clip = ui.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
			overlay.ClipRadius = 0
		} else {
			overlay.Clip, overlay.ClipRadius = s.clip, s.clipRadius
		}
	}
	if front {
		s.inFront = append(s.inFront, overlay)
	} else {
		s.behind = append(s.behind, overlay)
	}
}

func (s *editorRenderScratch) snapshot(e *Editor, viewport ui.Rect, style render.Style) render.RenderSnapshot {
	return render.RenderSnapshot{
		Revision: e.Session.Revision(), Viewport: viewport, Style: style,
		Behind: s.behind, Blocks: s.blocks, InFront: s.inFront,
	}
}

func (e *Editor) addRenderOverlay(overlay render.Overlay, front bool) {
	e.renderScratch.addOverlay(overlay, front)
}

func (r *editorRenderResources) reset() {
	r.next = 0
	if r.images != nil {
		clear(r.images)
	} else {
		r.images = make(map[render.ResourceID]*ui.Bitmap)
	}
	if r.maths != nil {
		clear(r.maths)
	} else {
		r.maths = make(map[render.ResourceID]render.MathVisual)
	}
	if r.mathSources != nil {
		clear(r.mathSources)
	} else {
		r.mathSources = make(map[render.ResourceID]*texmath.Raster)
	}
	if r.mathPainters != nil {
		clear(r.mathPainters)
	} else {
		r.mathPainters = make(map[render.ResourceID]MathRenderer)
	}
	if r.diagrams != nil {
		clear(r.diagrams)
	} else {
		r.diagrams = make(map[render.ResourceID]markdownui.Diagram)
	}
}

func (r *editorRenderResources) id() render.ResourceID {
	r.next++
	return r.next
}

func (r *editorRenderResources) addImage(bitmap *ui.Bitmap) render.ResourceID {
	id := r.id()
	r.images[id] = bitmap
	return id
}

func (r *editorRenderResources) addMath(raster *texmath.Raster, dark bool, font string, painter MathRenderer) render.ResourceID {
	id := r.id()
	if painter == nil {
		r.maths[id] = media.MathVisualFor(raster, dark, font)
	}
	r.mathSources[id] = raster
	r.mathPainters[id] = painter
	return id
}

func (r *editorRenderResources) addDiagram(painter markdownui.Diagram) render.ResourceID {
	id := r.id()
	r.diagrams[id] = painter
	return id
}

func (r *editorRenderResources) Image(id render.ResourceID) (*ui.Bitmap, bool) {
	bitmap, ok := r.images[id]
	return bitmap, ok && bitmap != nil
}

func (r *editorRenderResources) Math(id render.ResourceID, _ bool, _ string) (render.MathVisual, bool) {
	visual, ok := r.maths[id]
	return visual, ok && visual != nil
}

func (r *editorRenderResources) DrawMath(p *ui.Painter, rect ui.Rect, id render.ResourceID, dark bool, font string) bool {
	if painter, source := r.mathPainters[id], r.mathSources[id]; painter != nil && source != nil {
		painter(p, rect, source, dark, font)
		return true
	}
	return false
}

func (r *editorRenderResources) Diagram(id render.ResourceID) (render.DiagramVisual, bool) {
	painter, ok := r.diagrams[id]
	return painter, ok
}

func (r *editorRenderResources) ports() render.Resources {
	return render.Resources{Images: r, Math: r, Diagrams: r}
}

// This file holds the helpers of carryViews, which keeps the measurements a
// leaf took on one frame for the frame after an edit.

// carryLeafView gives l the measurements of o, the leaf of the previous
// parse that showed the same block: its view, its grid, the height it was
// last laid out at, and its horizontal origin. The caller establishes that
// the two leaves show the same thing (sameLeaf for an edit in place,
// sameMovedLeaf for one the edit moved); the view is only treated as the
// leaf's own by e.view while its parameters still match.
func carryLeafView(o, l *leaf) {
	l.horizontal = o.horizontal
	l.view, l.geom = o.view, o.geom
	// The height is an estimate until the leaf is shaped again: it is what
	// the leaf took where it was last laid out.
	l.h = o.h
	if l.tab == nil || o.tab == nil || !sameTableShape(o.tab, l.tab) {
		return
	}
	for r, row := range l.tab.rows {
		for c, cell := range row {
			cell.view = o.tab.rows[r][c].view
		}
	}
}

// sameTableShape reports whether two tables have the same rows and cells.
// A leaf matched across an edit has the same table source; the check keeps
// carryLeafView within the cells both tables have.
func sameTableShape(a, b *table) bool {
	if len(a.rows) != len(b.rows) {
		return false
	}
	for r, row := range a.rows {
		if len(row) != len(b.rows[r]) {
			return false
		}
	}
	return true
}

// sameMovedLeaf reports whether a leaf of the parse before an edit and one
// of the parse after it show the same block, moved by the edit: the same
// kind and presentation flags, the same span shape, the same container
// path, and the same bytes.
//
// It is sameLeaf relaxed twice, for the two things the parser renumbers
// when an edit adds or removes a block. A leaf's id is its block's index in
// the parse, so every block after the edit gets a new one; its containers'
// ids move the same way, and a container that started before the edit no
// longer starts at the same offset from a leaf the edit pushed down. Those
// fields identify a block, not what it shows, so they are left out here. The
// line start, which the caller checks against the byte length of the edit,
// is what places the block; the container path below is what surrounds it.
func sameMovedLeaf(oldSrc, src string, o, l *leaf) bool {
	if o.kind != l.kind || o.level != l.level ||
		o.fenced != l.fenced || o.pending != l.pending || o.setext != l.setext ||
		o.frontMatter != l.frontMatter || o.whole != l.whole {
		return false
	}
	// The editable span and the prefix before it keep their shape when the
	// block's own bytes do: an edit that changed either changed the text,
	// which is compared last.
	if o.end-o.start != l.end-l.start ||
		o.syntaxStart-o.lineStart != l.syntaxStart-l.lineStart ||
		len(o.codeLines()) != len(l.codeLines()) {
		return false
	}
	if (o.tab == nil) != (l.tab == nil) ||
		(o.tab != nil && !sameTableShape(o.tab, l.tab)) {
		return false
	}
	if len(o.conts) != len(l.conts) {
		return false
	}
	for i, a := range o.conts {
		b := l.conts[i]
		if a.kind != b.kind || a.alert != b.alert || a.title != b.title ||
			a.ordered != b.ordered || a.num != b.num || a.marker != b.marker ||
			a.tight != b.tight || a.depth != b.depth ||
			a.task != b.task || a.label != b.label {
			return false
		}
	}
	return sameText(oldSrc, src, o, l)
}

// htmlBlockDisplay adapts the render package's detached HTML projection into
// editor-owned pieces and image objects. Source and object lifetimes remain
// owned by the editor host.
func htmlBlockDisplay(b *builder, l *leaf) {
	lines := l.codeLines()
	input := make([]render.HTMLLine, 0, len(lines))
	for _, line := range lines {
		input = append(input, render.HTMLLine{Offset: line.off, Text: line.text})
	}
	for _, segment := range render.ProjectHTMLBlock(input, b.e.lk.renderStyle(), b.fontSize) {
		switch segment.Kind {
		case render.HTMLText:
			b.spanRun(segment.SourceStart, segment.SourceEnd, segment.Style)
		case render.HTMLAtom:
			b.spanAtom(segment.SourceStart, segment.SourceEnd, segment.Text, segment.Style)
		case render.HTMLImage:
			obj := b.e.sizedImage(segment.ImageSource, segment.Alt, media.ImageSize{
				Width: segment.ImageWidth, Height: segment.ImageHeight, Zoom: segment.ImageZoom,
			}, b.width, false)
			if obj != nil {
				obj.imageSource = media.ImageSource{From: segment.SourceStart, To: segment.SourceEnd, Syntax: media.ImageSyntaxHTML}
				obj.width = obj.w
				b.e.applyImagePreview(obj, segment.SourceStart, segment.SourceEnd)
			}
			b.atomSpan(segment.SourceStart, segment.SourceEnd, "", segment.Style, obj)
		}
	}
}

// imgSize is the source-facing image size hint used by the editor's layout
// model. Parsing the HTML tag itself belongs to the render presentation API.
type imgSize struct{ w, h, zoom float32 }

func imgTag(tag string) (src, alt string, size imgSize, ok bool) {
	src, alt, requested, ok := render.HTMLImageTag(tag)
	if !ok {
		return "", "", imgSize{}, false
	}
	return src, alt, imgSize{w: requested.Width, h: requested.Height, zoom: requested.Zoom}, true
}

// htmlTagStyle adapts the editor's inline style flags to the neutral style
// value owned and interpreted by the render package.
func htmlTagStyle(name, tag string, style istyle) istyle {
	styled := render.HTMLTagStyle(name, tag, render.InlineStyle{
		Bold: style.bold, Italic: style.italic, Strike: style.strike, Code: style.code,
		Mono: style.mono, Link: style.link, Tag: style.tag, Under: style.under,
		Mark: style.mark, Sup: style.sup, Sub: style.sub, Kbd: style.kbd,
		LinkHover: style.linkHover, LinkInvalid: style.linkInvalid,
		CodeJoined: style.codeJoined, Marker: style.marker, Muted: style.muted,
		Heading: style.heading, Color: style.color, Background: style.bg,
	})
	style.bold, style.italic, style.strike, style.code = styled.Bold, styled.Italic, styled.Strike, styled.Code
	style.mono, style.link, style.tag, style.under = styled.Mono, styled.Link, styled.Tag, styled.Under
	style.mark, style.sup, style.sub, style.kbd = styled.Mark, styled.Sup, styled.Sub, styled.Kbd
	style.linkHover, style.linkInvalid = styled.LinkHover, styled.LinkInvalid
	style.codeJoined, style.marker, style.muted = styled.CodeJoined, styled.Marker, styled.Muted
	style.heading, style.color, style.bg = styled.Heading, styled.Color, styled.Background
	return style
}
