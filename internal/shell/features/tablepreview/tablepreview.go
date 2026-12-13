// Package tablepreview hosts the table feature's preview. It renders one
// Markdown table through the generic full-window shell in
// internal/ui/preview/viewer: an opaque paper plate under the transparent
// table, a read-only grid whose cells keep their inline Markdown styling, and
// text selection whose copy is the displayed plain text as tab-separated cells
// and newline-separated rows.
//
// It owns no editor state. The editor hands it a detached Snapshot through
// Options.OnTablePreview; the app hosts it behind hosting.ModalOverlay, and
// internal/ui/preview/viewer supplies the scrim, chrome, gestures and selection.
package tablepreview

import (
	"fmt"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"

	"github.com/wheregrassdreams/tarn/i18n"
	hosting "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	"github.com/wheregrassdreams/tarn/internal/ui/preview/viewer"
	"github.com/wheregrassdreams/tarn/internal/ui/scroll/viewport"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/render"
)

// ---------------------------------------------------------------------------
// Snapshot
// ---------------------------------------------------------------------------

// TableSnapshot is the detached table a preview draws. Cells are the raw source
// cell text including inline Markdown (layout parses each cell once and paints
// its styled spans), row-major and including the header row; ragged source
// rows are padded with empty cells by the editor's snapshot. Alignments is
// indexed by column and may be shorter than a row. HeaderRows is the number
// of leading rows drawn with the header weight (one for a GFM table).
//
// The preview copies the snapshot again when it is opened, so later edits to
// the document (or to the caller's slices) cannot change what it shows.
type TableSnapshot struct {
	Cells      [][]string
	Alignments []tablemodel.Alignment
	HeaderRows int
}

// Rows returns the number of body and header rows.
func (s TableSnapshot) Rows() int { return len(s.Cells) }

// Columns returns the widest row's cell count.
func (s TableSnapshot) Columns() int {
	cols := 0
	for _, row := range s.Cells {
		cols = max(cols, len(row))
	}
	return cols
}

// clone detaches every slice in the snapshot.
func (s TableSnapshot) clone() TableSnapshot {
	cells := make([][]string, len(s.Cells))
	for i, row := range s.Cells {
		cells[i] = append([]string(nil), row...)
	}
	return TableSnapshot{
		Cells:      cells,
		Alignments: append([]tablemodel.Alignment(nil), s.Alignments...),
		HeaderRows: s.HeaderRows,
	}
}

// ---------------------------------------------------------------------------
// Controller and host lifecycle
// ---------------------------------------------------------------------------

// ControllerOptions are the application capabilities used by the preview.
// The composition root owns the window manager, the body type and the
// invalidation seam; the feature owns the snapshot, its layout and its view
// state.
type ControllerOptions struct {
	Windows   *hosting.Manager
	Placement hosting.Placement

	// Font reports the document body type at the moment the preview opens,
	// so a settings change applies to the next open, not to the last one.
	Font func() Font
	// Invalidate asks the shell for a frame.
	Invalidate func()
	OnError    func(error)
}

// Controller owns the lifecycle of the table preview hosted in the generic
// workbench hosting. All methods must be called on the UI-owner thread.
type Controller struct {
	options ControllerOptions
	handle  hosting.Handle
}

// Host is the shell-facing lifecycle contract for the table preview.
type Host interface {
	Open(snapshot TableSnapshot) error
	Close()
	IsOpen() bool
}

var _ Host = (*Controller)(nil)

func NewController(options ControllerOptions) *Controller {
	if options.Placement.Host == "" {
		options.Placement = hosting.Placement{Host: "main", Layer: hosting.ModalOverlay}
	}
	return &Controller{options: options}
}

// Open replaces the current preview and opens snapshot in the configured
// host. The preview copies the snapshot, so the caller may edit the source
// table immediately after this returns.
func (c *Controller) Open(snapshot TableSnapshot) error {
	if c == nil || c.options.Windows == nil {
		return hosting.ErrInvalidContent
	}
	if snapshot.Rows() == 0 || snapshot.Columns() == 0 {
		return nil
	}
	c.Close()

	font := Font{}
	if c.options.Font != nil {
		font = c.options.Font()
	}
	content := NewContent(snapshot, font, nil)

	var handle hosting.Handle
	content.onClose = func() {
		if c.handle == handle {
			c.handle = hosting.Handle{}
		}
		if c.options.Invalidate != nil {
			c.options.Invalidate()
		}
	}
	opened, err := c.options.Windows.Open(content, c.options.Placement)
	if err != nil {
		content.Close()
		if c.options.OnError != nil {
			c.options.OnError(err)
		}
		return err
	}
	handle = opened
	c.handle = opened
	if c.options.Invalidate != nil {
		c.options.Invalidate()
	}
	return nil
}

// Close dismisses the hosted preview if it is still present.
func (c *Controller) Close() {
	if c == nil {
		return
	}
	handle := c.handle
	c.handle = hosting.Handle{}
	if c.options.Windows != nil && !handle.IsZero() {
		_ = c.options.Windows.Close(handle)
	}
	if c.options.Invalidate != nil {
		c.options.Invalidate()
	}
}

// IsOpen reports whether the controller's hosted preview is still live.
func (c *Controller) IsOpen() bool {
	return c != nil && c.options.Windows != nil && c.options.Windows.Contains(c.handle)
}

// Handle returns the generic host handle while the preview is open.
func (c *Controller) Handle() hosting.Handle {
	if c == nil {
		return hosting.Handle{}
	}
	return c.handle
}

// ---------------------------------------------------------------------------
// Content
// ---------------------------------------------------------------------------

// Content hosts one table viewer. It owns the detached snapshot, the
// laid-out table and the view transform; internal/ui/preview/viewer owns the overlay,
// the scrim, the chrome row, gestures, the plate, fades and clipping.
type Content struct {
	snapshot TableSnapshot
	layout   *tableLayout
	title    string
	subtitle string

	view      viewport.Transform
	baseZoom  float32
	selection viewer.Selection

	// pressX, pressY and pressOnContent persist the press the shared viewer
	// reports each frame, so a backdrop release can tell a click from a drag.
	pressX, pressY float32
	pressOnContent bool

	controls hosting.Controls
	onClose  func()
	closed   bool
	// version drives a ui.Dynamic rebuild after an action changes the plain
	// Go view state: v1 has no c.Invalidate, so the adapter tells its own
	// binding that the model it builds from moved.
	version *ui.Signal[int]
}

// NewContent copies snapshot and lays it out once in font. The preview is
// read-only: it never writes to the editor and outlives any edit that follows.
func NewContent(snapshot TableSnapshot, font Font, onClose func()) *Content {
	snapshot = snapshot.clone()
	return &Content{
		snapshot: snapshot,
		layout:   newTableLayout(snapshot, font),
		title:    i18n.TablePreviewTitle(),
		subtitle: fmt.Sprintf("%d × %d", snapshot.Rows(), snapshot.Columns()),
		view:     viewport.NewTransform(),
		onClose:  onClose,
		version:  ui.NewSignal(0),
	}
}

func (s *Content) Bind(controls hosting.Controls) { s.controls = controls }

// Render draws the preview through the shared full-window viewer. The
// adapter supplies the table and the actions' state; the shared component
// supplies the chrome and the interaction rules.
func (s *Content) Render() {
	c := ui.Current()
	if s == nil || s.closed || s.layout == nil {
		return
	}
	// The window size and the adapter's version are readers in v1: the
	// viewer is rebuilt when the window resizes or an action moves the
	// plain Go view state, in place of the removed c.Invalidate.
	size := c.Size()
	ui.Dynamic(func() {
		s.version.Get()
		if s.closed || s.layout == nil {
			return
		}
		winW, winH := size.Get().Width, size.Get().Height
		if winW <= 0 || winH <= 0 {
			winW, winH = 1200, 800
		}
		viewer.Render(s.previewModel(), func(action viewer.Action) {
			s.apply(action, winW, winH)
		})
	})
}

// touch asks the view to build again after an action changed the adapter's
// state.
func (s *Content) touch() {
	if s.version != nil {
		s.version.Update(func(n int) int { return n + 1 })
	}
}

// previewModel is the shared viewer's state for one frame. Tables fit the
// window like images, keep the image preview's wheel and backdrop rules, and
// ask for overflow fades because a wide table can still be panned past the
// canvas at 100 %.
func (s *Content) previewModel() viewer.Model {
	return viewer.Model{
		Open: true, Key: "table-preview", Title: s.title, Subtitle: s.subtitle,
		Content:  s,
		Zoom:     s.view.Zoom,
		BaseZoom: s.baseZoom,
		X:        s.view.X, Y: s.view.Y,
		Dragging: s.view.Dragging, DragX: s.view.DragX, DragY: s.view.DragY,
		PressX: s.pressX, PressY: s.pressY, PressOnContent: s.pressOnContent,
		Selection:  s.selection,
		Scrim:      viewer.DefaultScrim,
		CloseLabel: i18n.CommonClose(),
		Policy:     viewer.Policy{Fades: true},
	}
}

// Size is the laid-out table's intrinsic size in content-local DIPs.
func (s *Content) Size() (float32, float32) {
	if s == nil || s.closed || s.layout == nil {
		return 0, 0
	}
	return s.layout.width, s.layout.height
}

// Draw paints the grid and its text into the frame, scaled by zoom.
func (s *Content) Draw(frame viewer.Frame) {
	if s == nil || s.closed || s.layout == nil {
		return
	}
	s.layout.draw(frame.Painter, frame.Rect, frame.Scale, frame.Theme)
}

// Selectable is the table's displayed text: one run per wrapped line, ordered
// by row, then column. A line may hold several styled spans, but its run text
// is the marker-free text as painted, so Copy joins cells with a tab and rows
// with a newline without ever exposing Markdown source.
func (s *Content) Selectable() *viewer.TextLayer {
	if s == nil || s.closed || s.layout == nil {
		return nil
	}
	return s.layout.layer
}

// Plate asks the viewer for the opaque paper sheet the transparent table
// needs. Padding is content-local, so it zooms with the table; the radius is
// the shared card radius in window DIPs.
func (s *Content) Plate(ui.Rect) (viewer.Plate, bool) {
	return viewer.Plate{PadX: 16, PadY: 12, Radius: theme.CardRadius}, true
}

// apply maps the shared viewer's typed actions onto the adapter's state.
func (s *Content) apply(action viewer.Action, winW, winH float32) {
	if s == nil || s.closed {
		return
	}
	if s.selection.Apply(action) {
		if !s.selection.Dragging {
			s.touch()
		}
		return
	}
	switch action.Kind {
	case viewer.Close:
		if s.controls != nil {
			s.controls.CloseSelf()
		}
		return
	case viewer.Copy:
		if text := s.layout.layer.SelectedText(s.selection); text != "" {
			if c := ui.Current(); c != nil {
				c.WriteClipboard(text)
			}
		}
	case viewer.ZoomBy:
		s.zoomBy(action, winW, winH)
	case viewer.PanBy:
		s.view.PanBy(action.DX, action.DY)
	case viewer.BeginDrag:
		// A press starts a gesture; the BeginDrag a pan sends while dragging
		// only moves its origin and leaves the press alone.
		if !s.view.Dragging {
			s.pressX, s.pressY, s.pressOnContent = action.PointerX, action.PointerY, action.OnContent
		}
		s.view.BeginDrag(action.PointerX, action.PointerY)
	case viewer.EndDrag:
		s.view.EndDrag()
	case viewer.ResetView:
		s.view.Reset()
	case viewer.SetBaseZoom:
		s.baseZoom = action.Scale
	}
	// Rebuilding mid-gesture would drop the press's pointer capture. The
	// gesture's own moves already updated the view, so the card is remade
	// once, on release.
	if s.view.Dragging {
		return
	}
	s.touch()
}

// zoomBy scales the view. A pointer-anchored zoom (a pinch or a modified
// wheel) keeps the table point under the pointer still; a toolbar or key zoom
// anchors at the canvas centre, as the image preview's does.
func (s *Content) zoomBy(action viewer.Action, winW, winH float32) {
	if action.Scale <= 0 || s.layout.width <= 0 || s.layout.height <= 0 {
		return
	}
	model := s.previewModel()
	next := model.ClampZoom(s.view.Zoom * action.Scale)
	if next == s.view.Zoom {
		return
	}
	frame := model.Frame(winW, winH)
	if frame.Rect.W <= 0 || frame.Rect.H <= 0 {
		s.view.Zoom = next
		return
	}
	pointerX, pointerY := action.PointerX, action.PointerY
	if !action.AtPointer {
		pointerX = frame.Canvas.X + frame.Canvas.W/2
		pointerY = frame.Canvas.Y + frame.Canvas.H/2
	}
	anchorX, anchorY := frame.ContentPoint(pointerX, pointerY)
	centred := viewer.FittedRect(s.layout.width, s.layout.height, next,
		model.BaseScale(winW, winH), 0, 0, frame.Canvas)
	nextScale := centred.W / s.layout.width
	s.view.Zoom = next
	s.view.X = pointerX - centred.X - anchorX*nextScale
	s.view.Y = pointerY - centred.Y - anchorY*nextScale
}

// Close releases the snapshot and reports the close once.
func (s *Content) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	s.snapshot = TableSnapshot{}
	s.layout = nil
	s.touch()
	s.view.EndDrag()
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Content) Focused() {}
func (s *Content) Blurred() {}

// IsClosed reports whether the preview has released its snapshot. The host
// manager asks it before it paints a closing surface.
func (s *Content) IsClosed() bool { return s == nil || s.closed }

var _ hosting.Content = (*Content)(nil)
var _ hosting.Bindable = (*Content)(nil)
var _ hosting.FocusLifecycle = (*Content)(nil)
var _ viewer.Content = (*Content)(nil)

// ---------------------------------------------------------------------------
// Inline parsing
// ---------------------------------------------------------------------------

// The preview's inline vocabulary reuses the editor's document parser rather
// than growing a second parser: muse/markdown.Parse (native/markdown/doc.go:
// Parse) returns the editor's syntax.Span model (a facade alias of
// muse-editor/markdown/syntax.Span), the exact model the page renderer
// consumes. The lighter markdown.InlineRuns projection was considered, but it
// keeps backslash escapes and does not apply CommonMark delimiter rules
// (intraword underscores, arithmetic asterisks, multi-backtick code), so cell
// copy would diverge from the page. This file therefore only adapts the
// parser's spans for the preview (flags, image alt, math fallback) and parses
// each cell once in layout; drawing only shapes the stored spans.
const (
	// monoFamily matches the editor's default inline-code family (View's
	// MonoFont defaults to "monospace").
	monoFamily = "monospace"
	// mathFamily is the editor's inline-math fallback family.
	mathFamily = "Georgia"
	// codeScale is the editor's inline-code size relative to body text.
	codeScale float32 = 0.875
	// boldWeight is the editor's inline bold weight. A header cell already
	// draws at 600, so bold in a header keeps that weight.
	boldWeight = 600
	// imageMarker is what the editor's parser substitutes for an inline
	// image; the preview is read-only and shows the alt text alone.
	imageMarker = "🖼 "
	// inlineProbePrefix shields a cell line from block syntax: a cell is
	// inline content, so "# heading", "- item" and "---" must stay literal
	// text. The prefix is stripped from the first parsed span.
	inlineProbePrefix = "x "
)

// inlineStyle is the visual style of one span inside a table cell. It is the
// subset the preview paints; the editor's Mark covers and math typesetting
// are deliberately not modelled.
type inlineStyle struct {
	bold   bool
	italic bool
	code   bool
	strike bool
	math   bool
	link   string
}

// inlineSpan is a styled run of a cell's display text. It is both the unit of
// wrapping and the unit the renderer shapes, so the copied text and the
// painted glyphs come from the same spans.
type inlineSpan struct {
	text  string
	style inlineStyle
}

// parseInlineCell splits one cell's source into paragraphs of styled spans.
// A Markdown table cell is one source line, but a literal newline (which the
// snapshot never produces for GFM) is kept as a paragraph break, matching the
// previous layout's handling.
func parseInlineCell(source string) [][]inlineSpan {
	lines := strings.Split(source, "\n")
	paragraphs := make([][]inlineSpan, len(lines))
	for i, line := range lines {
		paragraphs[i] = parseInlineLine(line)
	}
	return paragraphs
}

func parseInlineLine(line string) []inlineSpan {
	if line == "" {
		return nil
	}
	// Whitespace-only cells keep their exact text: the parser trims trailing
	// spaces, and copy should preserve what the source cell held.
	if strings.TrimSpace(line) == "" {
		return []inlineSpan{{text: line}}
	}

	probe := inlineProbePrefix + line + "\n"
	doc := markdown.Parse(probe)
	var spans []inlineSpan
	first := true
	converted := false
	for _, block := range doc.Blocks {
		for _, sp := range block.Inlines {
			converted = true
			text := sp.Text
			if first {
				switch {
				case strings.HasPrefix(text, inlineProbePrefix):
					text = text[len(inlineProbePrefix):]
				case text == inlineProbePrefix[:1]:
					text = ""
				default:
					// The parser folded the prefix into styled text, which
					// it never does for the plain prefix; leave the span
					// alone rather than cutting a real character.
				}
				first = false
			}

			style := inlineStyle{
				bold: sp.Bold, italic: sp.Italic, code: sp.Code, strike: sp.Strike,
			}
			if sp.Link != "" {
				style.link = sp.Link
			}
			// The parser projects an inline image as "🖼 alt" carrying the
			// image source as a link. Images are deferred: show the alt text
			// without link styling, never the source markers.
			if raw := sourceAt(probe, sp.SourceStart, sp.SourceEnd); strings.HasPrefix(raw, "![") {
				text = strings.TrimPrefix(text, imageMarker)
				style.italic = false
				style.link = ""
			}
			// Inline math is deferred to its readable Unicode fallback, the
			// same projection the editor uses when it has no typesetter.
			if sp.Math {
				text = markdown.TeXToUnicode(sp.Text)
				style.math = true
				style.italic = false
			}
			if text == "" {
				continue
			}
			spans = appendSpan(spans, inlineSpan{text: text, style: style})
		}
	}
	if !converted {
		// Inline HTML with no text (e.g. a lone tag) leaves the parser with
		// no spans. Fall back to the source text rather than dropping it.
		return []inlineSpan{{text: line}}
	}
	return stripHighlightMarkers(spans)
}

func sourceAt(source string, start, end int) string {
	if start < 0 || end < start || end > len(source) {
		return ""
	}
	return source[start:end]
}

// plainText is the marker-free projection the layout tests compare against
// and the reference for what Copy puts on the clipboard: paragraphs joined
// with newlines, no Markdown markers.
func plainText(source string) string {
	paragraphs := parseInlineCell(source)
	lines := make([]string, len(paragraphs))
	for i, paragraph := range paragraphs {
		lines[i] = spanText(paragraph)
	}
	return strings.Join(lines, "\n")
}

func spanText(spans []inlineSpan) string {
	var b strings.Builder
	size := 0
	for _, span := range spans {
		size += len(span.text)
	}
	b.Grow(size)
	for _, span := range spans {
		b.WriteString(span.text)
	}
	return b.String()
}

// stripHighlightMarkers hides paired ==highlight== delimiters. Highlight
// styling is deferred, but the delimiters must not reach the glyphs or the
// clipboard. Pairing skips code, links and math, so "==" inside a URL or a
// code span survives; an unmatched pair stays literal and is harmless.
//
// The editor's highlight extension (muse-editor/markdown/inline.HighlightRanges)
// pairs the same delimiters, but it consumes []syntax.IncrementalInline, while
// this layout holds []syntax.Span from the document parser. Reusing it would
// require a second, incremental parse model for every cell; the marker pass
// below is the small bridge kept instead.
func stripHighlightMarkers(spans []inlineSpan) []inlineSpan {
	hasMarker := false
	for _, span := range spans {
		if strings.Contains(span.text, "==") {
			hasMarker = true
			break
		}
	}
	if !hasMarker {
		return spans
	}

	type styledRune struct {
		r     rune
		style inlineStyle
	}
	var flat []styledRune
	for _, span := range spans {
		for _, r := range span.text {
			flat = append(flat, styledRune{r: r, style: span.style})
		}
	}
	eligible := func(s styledRune) bool {
		return s.r == '=' && !s.style.code && s.style.link == "" && !s.style.math
	}
	remove := make([]bool, len(flat))
	pending := -1
	for i := 0; i+1 < len(flat); i++ {
		if !eligible(flat[i]) || !eligible(flat[i+1]) {
			continue
		}
		// Only an exactly-two run participates; longer runs stay literal.
		if i > 0 && eligible(flat[i-1]) {
			continue
		}
		if i+2 < len(flat) && eligible(flat[i+2]) {
			i++
			continue
		}
		before, after := rune(' '), rune(' ')
		if i > 0 {
			before = flat[i-1].r
		}
		if i+2 < len(flat) {
			after = flat[i+2].r
		}
		canOpen := !unicode.IsSpace(after) && !isLatinAlnum(before)
		canClose := !unicode.IsSpace(before) && !isLatinAlnum(after)
		switch {
		case pending >= 0 && canClose:
			remove[pending], remove[pending+1] = true, true
			remove[i], remove[i+1] = true, true
			pending = -1
		case canOpen:
			pending = i
		}
		i++
	}

	// Rebuild in style runs: one string per run keeps the pass linear even
	// when a cell holds thousands of runes.
	out := make([]inlineSpan, 0, len(spans))
	var run []rune
	var runStyle inlineStyle
	haveRun := false
	for i, sr := range flat {
		if remove[i] {
			continue
		}
		if haveRun && sr.style != runStyle {
			out = appendSpan(out, inlineSpan{text: string(run), style: runStyle})
			run = run[:0]
		}
		run = append(run, sr.r)
		runStyle = sr.style
		haveRun = true
	}
	if haveRun {
		out = appendSpan(out, inlineSpan{text: string(run), style: runStyle})
	}
	return out
}

// appendSpan appends text, merging it into the previous span when the style
// is the same. It keeps the span list short for wrapping and drawing.
func appendSpan(spans []inlineSpan, span inlineSpan) []inlineSpan {
	if span.text == "" {
		return spans
	}
	if n := len(spans); n > 0 && spans[n-1].style == span.style {
		spans[n-1].text += span.text
		return spans
	}
	return append(spans, span)
}

func isLatinAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// runeWidth is the per-rune width used when a token must break (a long code
// span, a CJK run, an unbroken URL). It measures one rune at a time so the
// break point respects the same font as the span.
func (m *measurer) runeWidth(r rune, weight int, style inlineStyle) float32 {
	var buf [utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], r)
	return m.widthStyled(string(buf[:n]), weight, style)
}

// ---------------------------------------------------------------------------
// Layout
// ---------------------------------------------------------------------------

// Layout constants mirror the editor's block table: the same cell padding as
// a fraction of the body size, a six-em floor on a column, a hairline grid and
// the block table's corner radius. MaxContentWidth is the intrinsic ceiling;
// a wider table wraps its cells instead of running past the window.
const (
	MaxContentWidth float32 = 900

	cellPadXEm   float32 = 0.6
	cellPadYEm   float32 = 0.32
	minColumnEm  float32 = 6
	cellBorder   float32 = 1
	tableRadius  float32 = 4
	defaultLine  float32 = 1.5
	headerWeight int     = 600
)

// Font is the document body type the table is measured and drawn in. A zero
// Size takes 15 DIP and a zero LineHeight takes 1.5, the editor's shipped
// defaults.
type Font struct {
	Family     string
	Size       float32
	LineHeight float32
}

func (f Font) normalized() Font {
	if f.Size <= 0 {
		f.Size = 15
	}
	if f.LineHeight <= 0 {
		f.LineHeight = defaultLine
	}
	return f
}

// spanFont is the type of one inline span: the family, size, weight and
// slant the layout measures and the renderer paints with. Bold reaches the
// editor's inline weight, italic asks the shaper for an italic (or synthetic
// oblique) face, code takes the editor's mono family at 0.875 em, and math
// takes the editor's Georgia fallback.
type spanFont struct {
	Family string
	Size   float32
	Weight int
	Italic bool
}

// attr spells the font as the style attributes ui.ShapeRichText takes.
func (f spanFont) attr() mygostyle.Attr {
	return mygostyle.Of(
		mygostyle.Font(f.Family),
		mygostyle.FontSize(f.Size),
		mygostyle.FontWeight(f.Weight),
		mygostyle.Italic(f.Italic),
	)
}

// attrs is the font of a cell at one weight.
func (f Font) attrs(weight int) mygostyle.Attr {
	return spanFont{Family: f.Family, Size: f.Size, Weight: weight}.attr()
}

func (f Font) spanFont(weight int, style inlineStyle) spanFont {
	font := spanFont{Family: f.Family, Size: f.Size, Weight: weight}
	if style.bold {
		font.Weight = max(weight, boldWeight)
	}
	if style.italic || style.math {
		font.Italic = true
	}
	switch {
	case style.code:
		font.Family = monoFamily
		font.Size = f.Size * codeScale
	case style.math:
		font.Family = mathFamily
	}
	return font
}

// tableLayout is the read-only laid-out table in content-local DIPs. It is
// built once from a Snapshot and a Font; neither the theme nor the zoom
// reaches it, so Size stays stable while the viewer scales and pans.
type tableLayout struct {
	width, height float32
	font          Font
	padX, padY    float32
	lineHeight    float32

	columns []float32 // column widths, including padding and the cell border
	colX    []float32 // leading edges, len(columns)+1
	rows    []float32 // row heights
	rowY    []float32 // leading edges, len(rows)+1
	cells   []tableCell
	layer   *viewer.TextLayer

	// paintLine, when set, observes each line the renderer emits and the
	// window box it paints it in. Tests use it to prove a cell is drawn once
	// at its own origin; production leaves it nil.
	paintLine func(cell tableCell, line cellLine, painted ui.Rect)
}

type tableCell struct {
	row, col int
	header   bool
	weight   int
	text     string
	textX    float32
	textY    float32
	textRect ui.Rect // content-local cell text box, the clip of its glyphs
	lines    []cellLine
}

// cellLine is one wrapped line. text is what copy sees (including the space
// that ended the previous line), draw is the visible text, and spans are the
// styled pieces the renderer shapes and paints.
type cellLine struct {
	text  string
	draw  string
	rect  ui.Rect
	spans []inlineSpan
}

func newTableLayout(snapshot TableSnapshot, font Font) *tableLayout {
	font = font.normalized()
	lay := &tableLayout{font: font}
	rows, cols := len(snapshot.Cells), snapshot.Columns()
	lay.colX = []float32{0}
	lay.rowY = []float32{0}
	lay.layer = &viewer.TextLayer{Separator: "\t"}
	if rows == 0 || cols == 0 {
		return lay
	}
	lay.padX = font.Size * cellPadXEm
	lay.padY = font.Size * cellPadYEm
	lay.lineHeight = font.Size * font.LineHeight
	headerRows := min(max(snapshot.HeaderRows, 0), rows)
	m := &measurer{font: font, cache: map[measureKey]float32{}}

	// Parse every cell once. A cell is a list of paragraphs (one for a GFM
	// table cell) of styled spans; wrapping and drawing only consume these.
	texts := make([][][][]inlineSpan, rows)
	natural := make([]float32, cols)
	for r := 0; r < rows; r++ {
		texts[r] = make([][][]inlineSpan, cols)
		header := r < headerRows
		weight := 0
		if header {
			weight = headerWeight
		}
		for c := 0; c < cols; c++ {
			raw := ""
			if c < len(snapshot.Cells[r]) {
				raw = snapshot.Cells[r][c]
			}
			texts[r][c] = parseInlineCell(raw)
			w := m.paragraphsWidth(texts[r][c], weight)
			natural[c] = max(natural[c], w+2*lay.padX+2*cellBorder)
		}
	}

	minColumn := font.Size * minColumnEm
	naturalTotal := float32(0)
	for c := range natural {
		natural[c] = max(natural[c], minColumn)
		naturalTotal += natural[c]
	}
	widths := natural
	total := naturalTotal
	if naturalTotal > MaxContentWidth {
		widths = make([]float32, cols)
		total = 0
		for c := range natural {
			widths[c] = max(natural[c]*MaxContentWidth/naturalTotal, minColumn)
			total += widths[c]
		}
	}
	lay.width = total
	lay.columns = widths
	for c, w := range widths {
		lay.colX = append(lay.colX, lay.colX[c]+w)
	}

	lay.rows = make([]float32, rows)
	for r := 0; r < rows; r++ {
		header := r < headerRows
		weight := 0
		if header {
			weight = headerWeight
		}
		height := lay.lineHeight
		shaped := make([][]cellLine, cols)
		for c := 0; c < cols; c++ {
			inner := max(widths[c]-2*lay.padX, 10)
			lines, textHeight := layoutCell(texts[r][c], m, weight, inner, lay.lineHeight, alignmentAt(snapshot.Alignments, c))
			shaped[c] = lines
			height = max(height, textHeight)
		}
		lay.rows[r] = height + 2*lay.padY
		lay.rowY = append(lay.rowY, lay.rowY[len(lay.rowY)-1]+lay.rows[r])
		for c := 0; c < cols; c++ {
			textX := lay.colX[c] + lay.padX
			textY := lay.rowY[r] + lay.padY
			// Lines are laid out relative to the cell's text origin; move
			// them to content-local space once, so the runs, the clamp and
			// the painted glyphs all read the same rectangles.
			lines := make([]cellLine, len(shaped[c]))
			for i, line := range shaped[c] {
				rect := line.rect
				rect.X += textX
				rect.Y += textY
				lines[i] = cellLine{text: line.text, draw: line.draw, rect: rect, spans: line.spans}
			}
			innerWidth := max(widths[c]-2*lay.padX, 10)
			cell := tableCell{
				row: r, col: c, header: header, weight: weight,
				text: paragraphsText(texts[r][c]), textX: textX, textY: textY,
				textRect: ui.Rect{X: textX, Y: textY, W: innerWidth, H: lay.rows[r] - 2*lay.padY},
				lines:    lines,
			}
			lay.cells = append(lay.cells, cell)
			for _, line := range cell.lines {
				lay.layer.Runs = append(lay.layer.Runs, viewer.Run{
					Rect: line.rect, Text: line.text, Row: r + 1, Cell: c + 1,
				})
			}
		}
	}
	lay.height = lay.rowY[len(lay.rowY)-1]
	return lay
}

func paragraphsText(paragraphs [][]inlineSpan) string {
	if len(paragraphs) == 0 {
		return ""
	}
	lines := make([]string, len(paragraphs))
	for i, paragraph := range paragraphs {
		lines[i] = spanText(paragraph)
	}
	return strings.Join(lines, "\n")
}

// measurer caches the width of one styled string at one weight. A table
// measures its cells and the pieces of a wrapped line many times, and the
// shaped result of one piece never changes.
type measurer struct {
	font  Font
	cache map[measureKey]float32
}

type measureKey struct {
	family string
	size   float32
	weight int
	italic bool
	text   string
}

// widthStyled measures text in one inline style. It is the only shaping the
// layout does; every wrap decision and every column width comes through it.
func (m *measurer) widthStyled(text string, weight int, style inlineStyle) float32 {
	if text == "" {
		return 0
	}
	font := m.font.spanFont(weight, style)
	key := measureKey{family: font.Family, size: font.Size, weight: font.Weight, italic: font.Italic, text: text}
	if w, ok := m.cache[key]; ok {
		return w
	}
	// The v1 shaper returns a layout whose width and height replace the old
	// Size(); measurement reads the width alone.
	w := ui.ShapeRichText([]ui.Span{{Text: text}}, font.attr(), 0).Width
	m.cache[key] = w
	return w
}

func (m *measurer) spansWidth(spans []inlineSpan, weight int) float32 {
	total := float32(0)
	for _, span := range spans {
		total += m.widthStyled(span.text, weight, span.style)
	}
	return total
}

func (m *measurer) paragraphsWidth(paragraphs [][]inlineSpan, weight int) float32 {
	width := float32(0)
	for _, paragraph := range paragraphs {
		width = max(width, m.spansWidth(paragraph, weight))
	}
	return width
}

// layoutCell wraps one cell's paragraphs at innerWidth and aligns each line
// in it. Wrapping is greedy by word, with spaces hanging at the end of the
// line they end, and an over-wide word broken between runes so CJK, an
// unbroken URL and a long code span still fit. The returned lines are
// relative to the cell's text origin.
func layoutCell(paragraphs [][]inlineSpan, m *measurer, weight int, innerWidth, lineHeight float32, align mygostyle.Alignment) ([]cellLine, float32) {
	parts := m.wrap(paragraphs, weight, innerWidth)
	lines := make([]cellLine, len(parts))
	for i, part := range parts {
		visible := visibleSpans(part)
		draw := spanText(visible)
		w := min(m.spansWidth(visible, weight), innerWidth)
		x := float32(0)
		switch align {
		case mygostyle.Center:
			x = (innerWidth - w) / 2
		case mygostyle.End:
			x = innerWidth - w
		}
		lines[i] = cellLine{
			text: spanText(part), draw: draw, spans: visible,
			rect: ui.Rect{X: x, Y: float32(i) * lineHeight, W: w, H: lineHeight},
		}
	}
	return lines, float32(len(parts)) * lineHeight
}

type wrapToken struct {
	pieces []inlineSpan
	space  bool
}

func (m *measurer) wrap(paragraphs [][]inlineSpan, weight int, width float32) [][]inlineSpan {
	var lines [][]inlineSpan
	for _, paragraph := range paragraphs {
		lines = append(lines, m.wrapParagraph(paragraph, weight, width)...)
	}
	if len(lines) == 0 {
		lines = [][]inlineSpan{nil}
	}
	return lines
}

func (m *measurer) wrapParagraph(spans []inlineSpan, weight int, width float32) [][]inlineSpan {
	if len(spans) == 0 {
		return [][]inlineSpan{nil}
	}
	var lines [][]inlineSpan
	var current []inlineSpan
	currentWidth := float32(0)
	flush := func() {
		lines = append(lines, current)
		current = nil
		currentWidth = 0
	}
	for _, token := range tokenizeSpans(spans) {
		tokenWidth := m.tokenWidth(token, weight)
		if token.space {
			if currentWidth > 0 && currentWidth+tokenWidth > width {
				// Break before the token. A space therefore starts the next
				// line: copy keeps the character that separated the two
				// words, while the line's visible box trims it and stays
				// inside the column.
				flush()
			}
			current = append(current, token.pieces...)
			currentWidth += tokenWidth
			continue
		}
		if tokenWidth > width {
			// A word wider than the whole column breaks between runes. This
			// is what keeps a long code span or CJK run inside the cell
			// instead of letting it overflow.
			if currentWidth > 0 {
				flush()
			}
			chunks, widths := m.breakToken(token, weight, width)
			for i, chunk := range chunks {
				if i < len(chunks)-1 {
					lines = append(lines, chunk)
					continue
				}
				current, currentWidth = chunk, widths[i]
			}
			continue
		}
		if currentWidth > 0 && currentWidth+tokenWidth > width {
			flush()
		}
		current = append(current, token.pieces...)
		currentWidth += tokenWidth
	}
	if len(current) > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}

func tokenizeSpans(spans []inlineSpan) []wrapToken {
	var tokens []wrapToken
	var current wrapToken
	for _, span := range spans {
		for i := 0; i < len(span.text); {
			r, size := utf8.DecodeRuneInString(span.text[i:])
			space := unicode.IsSpace(r)
			j := i + size
			for j < len(span.text) {
				next, nextSize := utf8.DecodeRuneInString(span.text[j:])
				if unicode.IsSpace(next) != space {
					break
				}
				j += nextSize
			}
			piece := span.text[i:j]
			if len(current.pieces) > 0 && space != current.space {
				tokens = append(tokens, current)
				current = wrapToken{}
			}
			current.space = space
			current.pieces = appendSpan(current.pieces, inlineSpan{text: piece, style: span.style})
			i = j
		}
	}
	if len(current.pieces) > 0 {
		tokens = append(tokens, current)
	}
	return tokens
}

func (m *measurer) tokenWidth(token wrapToken, weight int) float32 {
	return m.spansWidth(token.pieces, weight)
}

// breakToken splits an over-wide word into line-sized chunks between runes.
// Span boundaries inside the word are preserved, so bold, code and link runs
// survive a break.
func (m *measurer) breakToken(token wrapToken, weight int, width float32) ([][]inlineSpan, []float32) {
	var chunks [][]inlineSpan
	var widths []float32
	var chunk []inlineSpan
	chunkWidth := float32(0)
	flush := func() {
		chunks = append(chunks, chunk)
		widths = append(widths, chunkWidth)
		chunk, chunkWidth = nil, 0
	}
	for _, piece := range token.pieces {
		// Append one slice per piece per chunk, not one rune at a time, so a
		// long code span breaks in O(text) rather than O(text²) copies.
		chunkStart := 0
		for i := 0; i < len(piece.text); {
			r, size := utf8.DecodeRuneInString(piece.text[i:])
			rw := m.runeWidth(r, weight, piece.style)
			if chunkWidth > 0 && chunkWidth+rw > width {
				if i > chunkStart {
					chunk = appendSpan(chunk, inlineSpan{text: piece.text[chunkStart:i], style: piece.style})
				}
				flush()
				chunkStart = i
			}
			chunkWidth += rw
			i += size
		}
		if chunkStart < len(piece.text) {
			chunk = appendSpan(chunk, inlineSpan{text: piece.text[chunkStart:], style: piece.style})
		}
	}
	if len(chunk) > 0 || len(chunks) == 0 {
		flush()
	}
	return chunks, widths
}

// visibleSpans trims the wrapping spaces at both ends of a line. Internal
// spaces stay, and the copied line text keeps the untrimmed boundary space.
func visibleSpans(pieces []inlineSpan) []inlineSpan {
	out := make([]inlineSpan, 0, len(pieces))
	leading := true
	for _, piece := range pieces {
		text := piece.text
		if leading {
			text = strings.TrimLeftFunc(text, unicode.IsSpace)
			if text == "" {
				continue
			}
			leading = false
		}
		out = appendSpan(out, inlineSpan{text: text, style: piece.style})
	}
	for i := len(out) - 1; i >= 0; i-- {
		out[i].text = strings.TrimRightFunc(out[i].text, unicode.IsSpace)
		if out[i].text != "" {
			return out[:i+1]
		}
		if i == 0 {
			return out[:0]
		}
	}
	return out
}

func alignmentAt(values []tablemodel.Alignment, col int) mygostyle.Alignment {
	if col >= len(values) {
		return mygostyle.Start
	}
	switch values[col] {
	case tablemodel.AlignmentCenter:
		return mygostyle.Center
	case tablemodel.AlignmentRight:
		return mygostyle.End
	default:
		return mygostyle.Start
	}
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// draw paints the laid-out table into rect, which is the content box in
// window DIPs. Geometry and glyphs both scale by scale, and each wrapped line
// is shaped at its drawn size so zoomed text stays crisp instead of being
// resampled from a page-sized raster.
//
// Every cell draws inside its own text rectangle: the wrap already keeps a
// line within the column, and the clip makes a metric difference between
// measuring and painting unable to bleed one cell's glyphs into its
// neighbour. The table itself carries no background: the viewer draws the
// paper plate from Plate behind it, so the grid and text land on an opaque
// sheet.
func (l *tableLayout) draw(p *ui.Painter, rect ui.Rect, scale float32, pal *ui.Theme) {
	if l == nil || p == nil || scale <= 0 || rect.W <= 0 || rect.H <= 0 {
		return
	}
	dark := pal != nil && pal.Dark
	_, rule := tableInk(dark)
	border := max(cellBorder*scale, 0.75)
	p.Clip(rect, tableRadius*scale, func() {
		for i := 1; i < len(l.rowY)-1; i++ {
			y := rect.Y + l.rowY[i]*scale
			p.Fill(ui.Rect{X: rect.X, Y: y - border/2, W: rect.W, H: border}, rule, 0)
		}
		for c := 1; c < len(l.colX)-1; c++ {
			x := rect.X + l.colX[c]*scale
			p.Fill(ui.Rect{X: x - border/2, Y: rect.Y, W: border, H: rect.H}, rule, 0)
		}
		for _, cell := range l.cells {
			box := ui.Rect{
				X: rect.X + cell.textRect.X*scale,
				Y: rect.Y + cell.textRect.Y*scale,
				W: cell.textRect.W * scale,
				H: cell.textRect.H * scale,
			}
			p.Clip(box, 0, func() {
				for _, line := range cell.lines {
					painted := ui.Rect{
						X: rect.X + line.rect.X*scale,
						Y: rect.Y + line.rect.Y*scale,
						W: line.rect.W * scale,
						H: line.rect.H * scale,
					}
					if l.paintLine != nil {
						l.paintLine(cell, line, painted)
					}
					if line.draw == "" {
						continue
					}
					spans := l.lineSpans(cell, line, scale, pal, dark)
					if len(spans) == 0 {
						continue
					}
					// Painter.TextLayout is gone: RichText shapes the spans and
					// paints them with their own colors, backgrounds and
					// decorations, which is what TextLayout painted from the
					// old span fields.
					p.RichText(painted.X, painted.Y, 0, spans...)
				}
			})
		}
		p.Border(rect, rule, border, tableRadius*scale)
	})
}

func tableInk(dark bool) (body, rule mygostyle.Color) {
	palette := theme.MarkdownColors(dark)
	return uiColor(palette.Body), uiColor(palette.TableRule)
}

// lineSpans converts one laid-out line's styled spans into the rich-text
// spans the painter shapes. The layout owns wrapping and measurement; the
// renderer owns color, so the same spans can be measured without a theme and
// painted for the current one. Inline code keeps the editor's mono face and
// quiet wash but drops its padding: a table cell is too small for a code
// plate, so the background hugs the glyphs with only a small radius.
func (l *tableLayout) lineSpans(cell tableCell, line cellLine, scale float32, pal *ui.Theme, dark bool) []ui.Span {
	palette := theme.MarkdownColors(dark)
	body := uiColor(palette.Body)
	codeBackground := uiColor(palette.InlineCodeBackground)
	codeInk := uiColor(palette.InlineCodeText)
	radius := max(2*scale, 1)
	var linkInk mygostyle.Color
	linkResolved := false

	spans := make([]ui.Span, 0, len(line.spans))
	for _, part := range line.spans {
		style := part.style
		font := l.font.spanFont(cell.weight, style)
		look := mygostyle.Of(
			font.attr(),
			mygostyle.FontSize(font.Size*scale),
			mygostyle.TextColor(body),
		)
		if style.strike {
			look = mygostyle.Of(look, mygostyle.Strikethrough(true))
		}
		switch {
		case style.code:
			look = mygostyle.Of(look,
				mygostyle.Background(codeBackground),
				mygostyle.TextColor(codeInk),
				mygostyle.Radius(radius),
			)
		}
		if style.link != "" {
			if !linkResolved {
				accent := mygostyle.Color{}
				if pal != nil {
					accent = pal.Accent
				}
				linkInk = theme.From(accent, dark).Link
				linkResolved = true
			}
			look = mygostyle.Of(look, mygostyle.TextColor(linkInk), mygostyle.Underline(true))
		}
		spans = append(spans, ui.Span{Text: part.text, Style: look})
	}
	return spans
}

func uiColor(c color.RGBA) mygostyle.Color {
	return mygostyle.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// ---------------------------------------------------------------------------
// Native adapter
// ---------------------------------------------------------------------------

// NativePorts are the toolkit/workbench capabilities required by the table
// preview feature. The feature owns the content and controller construction;
// the caller supplies only the host, the body type and the frame seam.
type NativePorts struct {
	Windows    *hosting.Manager
	Font       func() Font
	Invalidate func()
	OnError    func(error)
}

func NewNativeHost(ports NativePorts) Host {
	return NewController(ControllerOptions{
		Windows: ports.Windows,
		Placement: hosting.Placement{
			Host: "main", Layer: hosting.ModalOverlay,
		},
		Font:       ports.Font,
		Invalidate: ports.Invalidate,
		OnError:    ports.OnError,
	})
}
