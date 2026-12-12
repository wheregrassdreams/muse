package markdown

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	mdrender "github.com/wheregrassdreams/muse-editor/markdown/render"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	scrollui "github.com/wheregrassdreams/tarn/internal/ui/scroll"
	"github.com/wheregrassdreams/tarn/markdown/images"
)

const (
	defBodySize = 16
	defPadding  = 30
	defIndent   = 20
	// defBodyLineHeight and defParagraphGap are the editor's leading and
	// block gap, as multiples of the body size. A preview may tighten both
	// through Options or PreviewMetrics without moving the editor.
	defBodyLineHeight = 1.7
	defParagraphGap   = 0.6
)

// ImageFit is how a standalone image is sized inside a document.
type ImageFit uint8

const (
	// ImageNatural draws an image at its source size, capped by the content
	// width, the media band and ImageMaxWidth/ImageMaxHeight. It is the
	// editor's behaviour and the zero value.
	ImageNatural ImageFit = iota
	// ImageFitContent fits an image to the content width, never upscaling
	// it beyond its source size, inside a block as tall as the media band
	// (capped by ImageMaxHeight). The picture is centred in that block, so
	// a preview's height estimate and its drawing agree whatever the
	// picture's own size is.
	ImageFitContent
	// ImageFitBox fits an image inside an ImageMaxWidth by ImageMaxHeight
	// box, never upscaling it. It is for a host that owns the media slot.
	ImageFitBox
)

// Mark tints a passage of a document so a host can point at it without
// copying the text.
type Mark struct {
	// Block is the top-level block the passage is in.
	Block int
	// Start and End are rune offsets into the block's own text.
	Start, End int
	// Kind selects the default tone; Tone overrides it when not zero.
	Kind MarkKind
	Tone style.Color
	// Label names the mark for the host; the renderer does not paint it.
	Label string
}

// MarkKind is what a mark means, which picks its tone.
type MarkKind uint8

const (
	// MarkMatch is one hit of a search.
	MarkMatch MarkKind = iota + 1
	// MarkSource is the passage a preview was opened from.
	MarkSource
	// MarkProgress is the part of a note already read.
	MarkProgress
	// MarkCursor is the one mark a host currently points at.
	MarkCursor
	// MarkSelection is a read-only text selection.
	MarkSelection
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// Options controls how a document is drawn natively.
type Options struct {
	// RenderBlock may replace a neutral render block with a native element.
	// Returning false lets the Markdown component use its standard renderer.
	// The callback is a presentation seam; markdown/render remains toolkit-free.
	RenderBlock func(block mdrender.Block) bool
	// OnBlockClick is called when a paragraph or heading is clicked. It lets a
	// hosting editor activate source-backed editing without coupling Markdown
	// rendering to editor state.
	OnBlockClick func(block mdrender.Block)
	// SoftBreaksAsSpaces displays ordinary source newlines as Markdown spaces.
	// Explicit hard breaks and paragraph boundaries are unaffected.
	SoftBreaksAsSpaces bool
	// BodyFontSize is the size of body text in DIPs; 0 means 16.
	BodyFontSize float32
	// BodyLineHeight is the leading of body text as a multiple of the font
	// size; 0 means 1.7, the editor's own. A preview at a smaller body size
	// can tighten it without touching the editor. When Options.Preview is
	// set and this is 0, the preview metrics' leading wins.
	BodyLineHeight float32
	// ParagraphGap is the room between blocks as a multiple of the body
	// size; 0 means 0.6. A card wants a tighter gap than a page. When
	// Options.Preview is set and this is 0, the preview metrics' gap wins.
	ParagraphGap float32
	// Font is the body font family; "" means the system's.
	Font string
	// MonoFont is the code font family; "" means "monospace".
	MonoFont string
	// CodeNoWrap draws a fence's lines unwrapped and scrolls them sideways
	// instead of wrapping at the content width. It is the preview preference
	// for code; the zero value keeps the wrapping every preview had before it.
	CodeNoWrap bool
	// CodeScroll supplies the horizontal scroll state for the fence whose
	// source starts at start, so an unwrapped block keeps its place between
	// frames and can fade the edge it is cut on. Nil clips without a scroll or
	// a fade.
	CodeScroll func(start int) *ui.ScrollState
	// Padding is the content padding in DIPs; 0 means 30.
	Padding float32
	// IndentStep is the nesting step for lists and quotes; 0 means 20.
	IndentStep float32
	// ContentWidth caps the column at this many DIPs and centers it; 0
	// fills the window, as a native preview did before the editor existed.
	ContentWidth float32
	// ImageMaxWidth and ImageMaxHeight cap image size inside a preview while
	// preserving the source aspect ratio. Zero means no preview cap.
	ImageMaxWidth, ImageMaxHeight float32
	// ImageFit is how a standalone image takes its box; the zero value is
	// ImageNatural, which is what the editor and a plain preview draw.
	ImageFit ImageFit
	// ImageRadius clips a standalone image's corners, 0 for square ones.
	ImageRadius float32
	// ImageTargetWidth decodes a preview's pictures for a display box of this
	// many device pixels instead of the source resolution, which is what the
	// surface can actually draw. Zero keeps the source, as the editor needs for
	// zooming. ImageFit still decides how the picture takes its box; a natural
	// picture drawn at the page's width is simply decoded at display density.
	ImageTargetWidth int
	// AnimateImages plays an animated source in this view. Previews leave it
	// off: a card is a still picture of a note, and animating a frame the
	// reader cannot see would repaint the whole card at the animation's rate.
	AnimateImages bool
	// Marks are passages to tint behind their text, as a search hit, the
	// source of a preview or the part of a note already read.
	Marks []Mark
	// BlockHandles, when non-empty, binds each top-level block's element to
	// the matching handle (a nil entry leaves that block unbound), so a
	// host can measure where blocks landed. The handles belong to the host
	// and must outlive the frame.
	BlockHandles []*ui.Handle
	// CompactTables uses smaller table type and cell padding so a preview can
	// show a table without the equal columns squeezing every cell into a
	// vertical stack.
	CompactTables bool
	// Preview, when set, is the metrics model every block of a bounded
	// preview respects: tables fit their columns to ContentWidth, images and
	// display math fit their band, and diagrams scale to the card. A nil
	// Preview draws with the editor's own, fuller sizes.
	Preview *PreviewMetrics
	// PreviewBudgets is the room left above each top-level block, as
	// PlanPreview computes it. A media block caps itself to the budget at
	// its index, so a block at the preview's foot is scaled or skipped
	// rather than cropped. Nil means the whole Height is available.
	PreviewBudgets []float32
	// BaseDir resolves relative image paths; "" uses the working directory.
	BaseDir string
	// AssetRoot is an optional vault root used after BaseDir lookup fails.
	// Bare attachment names can then resolve to a file elsewhere in the vault.
	AssetRoot string
	// ImageCacheStore is supplied by application composition. Markdown owns
	// cache keys and validation; the store owns concrete persistence.
	ImageCacheStore images.CacheStore
	// LocalFiles is the platform adapter for local image source reads.
	LocalFiles images.LocalFiles
	// ResolveImage overrides path resolution when the application maintains a
	// shared vault file catalog. Nil uses the standalone resolver.
	ResolveImage func(src, base, root string) string
	// OnTask is called when a task-list checkbox is clicked, with the item's
	// index in the list and its new checked state. Nil leaves the boxes
	// read-only.
	OnTask func(item int, checked bool)
	// OnCell is called when a table cell is clicked, with its row and column.
	OnCell func(row, col int)
	// OnCellCommit is called when the edited cell is submitted or loses focus.
	OnCellCommit func(row, col int, value string)
	// OnAsync is called on a worker goroutine when a remote image has loaded,
	// so the view can repaint.
	OnAsync func()
	// OnImagePreview opens an image's preview when a missing-image fallback
	// is clicked. The path is resolved relative to BaseDir when possible.
	OnImagePreview func(path string)
	// OnCopyCode is called from a code block's context menu.
	OnCopyCode func(text string)
	// CellEdit marks the one table cell drawn as a text input instead of text.
	CellEdit *CellEditor
}

// CellEditor is the table cell currently being edited in place.
type CellEditor struct {
	Row, Col int
	Value    *string
	WasFocus *bool
}

func (o Options) withDefaults() Options {
	if o.BodyFontSize == 0 {
		o.BodyFontSize = defBodySize
	}
	if o.MonoFont == "" {
		o.MonoFont = "monospace"
	}
	if o.Padding == 0 {
		o.Padding = defPadding
	}
	if o.IndentStep == 0 {
		o.IndentStep = defIndent
	}
	if o.BodyLineHeight == 0 {
		if o.Preview != nil {
			o.BodyLineHeight = o.Preview.Leading()
		} else {
			o.BodyLineHeight = defBodyLineHeight
		}
	}
	if o.ParagraphGap == 0 {
		if o.Preview != nil {
			o.ParagraphGap = o.Preview.BlockGap()
		} else {
			o.ParagraphGap = defParagraphGap
		}
	}
	return o
}

// View draws the document natively: a scrollable column of blocks, built
// from the ui package with no webview and no frontend build. It draws no bar
// of its own: a host that lets it scroll as a page — the hover card — owns
// the one indicator, so a preview never shows two bars over the same note.
func View(d *Doc, opts Options) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d == nil {
		return ui.Column()
	}
	s := rstyle{o: opts.withDefaults()}
	document := d.RenderDocument()
	// TODO(mygo 1.0): .Gap(s.o.BodyFontSize * s.o.ParagraphGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(s.o.Padding) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	list := ui.List(nil, len(document.Blocks), func(i int) {
		bs := s
		bs.first = i == 0
		bs.afterHeading = i > 0 && document.Blocks[i-1].Kind == Heading && document.Blocks[i-1].Level != 1
		bs.budgetAt = i
		bs.blockAt = i
		bs.topBlock = true
		if h := s.o.blockHandle(i); h != nil {
			// A host measuring blocks gets one extra box per block, only
			// when it asked: the editor and a plain preview keep the tree
			// they had.
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			box := ui.Box().Bind(h)
			box.Children(func() { renderBlock(document.Blocks[i], 0, bs) })
			return
		}
		renderBlock(document.Blocks[i], 0, bs)
	}).Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(s.o.BodyFontSize*s.o.ParagraphGap), style.Padding(s.o.Padding)).Scrollbars(false)
	if s.o.ContentWidth > 0 {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		list.MaxWidth(s.o.ContentWidth).Margin(0, style.AutoMargin)
	}
	return list
}

// BlocksView draws blocks natively as a column, without the scroll view and
// padding View adds. The editor uses it to render one block at a time, so a
// click can turn just that block into an input.
func BlocksView(blocks []Block, opts Options) ui.Element {
	s := rstyle{o: opts.withDefaults()}
	// TODO(mygo 1.0): .Gap(s.o.BodyFontSize * s.o.ParagraphGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Column().Style(style.Width(style.Fill), style.Gap(s.o.BodyFontSize*s.o.ParagraphGap)).Children(func() {
		renderBlocks(mdrender.ProjectBlocks(blocks), 0, s)
	})
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// blockHandle returns the host's handle for top-level block i, if any.
func (o Options) blockHandle(i int) *ui.Handle {
	if i < 0 || i >= len(o.BlockHandles) {
		return nil
	}
	return o.BlockHandles[i]
}

// rstyle carries the resolved options plus the context a block renders in,
// so a quote's contents draw gently subdued without a second options type.
type rstyle struct {
	o                  Options
	muted              bool
	preserveSoftBreaks bool
	first              bool
	afterHeading       bool
	heading            bool
	width              float32
	// budgetAt is the top-level block being drawn, used to look up the room
	// PlanPreview left it. budgetSet carries a nested block's inherited
	// budget, or a top-level block's planned one.
	budgetAt  int
	budget    float32
	budgetSet bool
	// blockAt is the top-level block being drawn and topBlock whether the
	// style is that block's own (not a quote's or list's contents), which is
	// what lets a mark name one block by index.
	blockAt  int
	topBlock bool
	markTop  bool
}

// headingSize is the size a heading is drawn at: the page's, or the card's
// own ratios when the host asked the preview for them.
func (s rstyle) headingSize(level int) float32 {
	if m := s.o.Preview; m != nil {
		return m.HeadingSize(level, s.o.BodyFontSize)
	}
	return HeadingSize(level, s.o.BodyFontSize)
}

func (s rstyle) inlineWidth() float32 {
	if s.width > 0 {
		return s.width
	}
	if s.o.ContentWidth > 0 {
		return s.o.ContentWidth
	}
	return 760
}

// contentWidth is the box every block must fit: the preview's measured
// content width when it has one, else the document column's own cap.
func (s rstyle) contentWidth() float32 {
	if s.o.Preview != nil && s.o.Preview.ContentWidth > 0 {
		return s.o.Preview.ContentWidth
	}
	return s.inlineWidth()
}

// mediaBudget is the room left above this block: the preview's whole height
// at a top-level block with no plan, the plan's budget for the block, and
// the parent's budget for a nested one. The bool says whether the room was
// planned, which is what tells an exhausted budget from an unbounded one.
func (s rstyle) mediaBudget() (float32, bool) {
	if s.budgetSet {
		return s.budget, true
	}
	if s.o.Preview == nil {
		return 0, false
	}
	if s.budgetAt >= 0 && s.budgetAt < len(s.o.PreviewBudgets) {
		return s.o.PreviewBudgets[s.budgetAt], true
	}
	return s.o.Preview.Height, false
}

// fitMedia caps a media band to the room left for it. The bool is false when
// the room is too small to draw the block deliberately.
func (s rstyle) fitMedia(band float32) (float32, bool) {
	if s.o.Preview == nil {
		return band, true
	}
	room, planned := s.mediaBudget()
	if planned {
		if room <= 0 {
			return 0, false
		}
		if band > room {
			band = room
		}
	} else if room > 0 && band > room {
		band = room
	}
	if band < s.o.Preview.MinMedia() {
		return 0, false
	}
	return band, true
}

func (s rstyle) body() style.Color {
	c := ui.Current()
	return BodyTextColor(c.Theme().Dark)
}

func renderBlocks(blocks []mdrender.Block, depth int, s rstyle) {
	for i, b := range blocks {
		bs := s
		bs.first = i == 0
		bs.afterHeading = i > 0 && blocks[i-1].Kind == Heading && blocks[i-1].Level != 1
		bs.topBlock = false
		bs.markTop = false
		renderBlock(b, depth, bs)
	}
}

func renderBlock(b mdrender.Block, depth int, s rstyle) {
	c := ui.Current()
	if s.o.RenderBlock != nil {
		if s.o.RenderBlock(b) {
			return
		}
	}
	t := c.Theme()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch b.Kind {
	case Heading:
		s.heading = true
		s.markTop = s.topBlock
		// The column supplies the ordinary block gap; headings add only the
		// remaining room so short sections do not acquire oversized gaps.
		pad := max(HeadingTopMargin(b.Level, s.o.BodyFontSize)-s.o.BodyFontSize*s.o.ParagraphGap, 0)
		if s.first || s.afterHeading {
			pad = 0
		}
		if b.HasMath {
			// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Padding(pad, 0, 0, 0)).Children(func() {
				renderInlineMath(b.Inlines, s, s.headingSize(b.Level), HeadingWeight(b.Level), HeadingLineHeight(b.Level))
			})
			return
		}
		// TODO(mygo 1.0): .FontSize(s.headingSize(b.Level)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(HeadingWeight(b.Level)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LineHeight(HeadingLineHeight(b.Level)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		el := ui.Spans(uiSpans(b.Inlines, s)).
			Style(style.FontSize(s.headingSize(b.Level)), style.FontWeight(style.Weight(
				HeadingWeight(b.Level))), style.Wrap(true), style.LineHeight(HeadingLineHeight(b.Level)), style.Padding(pad, 0, 0, 0))
		if s.o.OnBlockClick != nil {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			el.OnClick(func() { s.o.OnBlockClick(b) }).Cursor(style.CursorText)
		}
	case Paragraph:
		s.markTop = s.topBlock
		// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LineHeight(s.o.BodyLineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		el := ui.Spans(uiSpans(b.Inlines, s)).
			Style(style.FontSize(s.o.BodyFontSize), style.Wrap(true), style.LineHeight(s.o.BodyLineHeight))
		if s.o.OnBlockClick != nil {
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			el.OnClick(func() { s.o.OnBlockClick(b) }).Cursor(style.CursorText)
		}
	case Code:
		renderCode(b, s)
	case Quote:
		ui.Column().Style(style.Gap(6), style.Padding(0, 0, 0, 16), style.BorderColor(MarkdownRuleColor(t.Dark)), style.BorderWidth(0, 0, 0, 2)).
			Children(func() {
				child := rstyle{o: s.o, muted: true, preserveSoftBreaks: true, width: s.inlineWidth() - 18}
				child.budget, child.budgetSet = s.mediaBudget()
				renderBlocks(b.Children, depth+1, child)
			})
	case List:
		renderList(b, depth, s)
	case Rule:
		ui.Box().Style(style.Width(style.Fill), style.Height(2), style.Background(style.Palette.Border))
	case HTML:
		if txt := syntax.HTMLText(b.Text); strings.TrimSpace(txt) != "" {
			// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .LineHeight(s.o.BodyLineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(txt).Style(style.FontSize(s.o.BodyFontSize), style.TextColor(BodyTextColor(t.Dark)), style.LineHeight(s.o.BodyLineHeight))
		}
	case Table:
		renderTable(b, s)
	case Image:
		renderImage(b, s)
	case Math:
		size := float64(18)
		if m := s.o.Preview; m != nil {
			size = float64(m.MathSize())
		}
		if visual := RenderMathVisual(b.Text, size, t.Dark, true, s.o.Font); visual != nil && visual.Bitmap() != nil {
			drawMathBlock(visual, s)
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(8, 0)).Children(func() {
			// TODO(mygo 1.0): .LineHeight(s.o.BodyLineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.RichText(func() {
				ui.Text(
					TeXToUnicode(b.Text)).Style(style.Font("Georgia"),
					style.Italic(true),
					style.FontSize(s.o.BodyFontSize+1))
			}).Style(style.TextColor(BodyTextColor(t.Dark)), style.TextAlign(style.Center), style.Wrap(true), style.LineHeight(s.o.BodyLineHeight))
		})
	}
}

// renderCode uses a quiet neutral panel, comfortable
// padding, and no always-visible language badge.
func renderCode(b mdrender.Block, s rstyle) {
	c := ui.Current()
	if strings.EqualFold(strings.TrimSpace(b.Lang), "mermaid") {
		if d, ok := diagramFromCode(b.Text); ok {
			renderDiagram(d, s)
			return
		}
	}
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(s.o.BodyFontSize * 0.875) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	code := ui.Column().Style(style.Width(style.Fill), style.Gap(0), style.Padding(s.o.BodyFontSize*0.875, s.o.BodyFontSize), style.Radius(6), style.Background(CodePanelColor(t.Dark)))
	if s.o.OnCopyCode != nil {
		code.ContextMenu(func(m *ui.Menu) {
			m.Item(i18n.DocumentCopyCode()).OnClick(func() {
				s.o.OnCopyCode(b.Text)
			})
		})
	}
	code.Children(func() {
		text := strings.TrimRight(b.Text, "\n")
		if text == "" {
			text = " "
		}
		highlighter := NewCodeHighlighter(b.Lang, t.Dark)
		if s.o.CodeNoWrap {
			renderUnwrappedCode(b, s, highlighter, t)
			return
		}
		for _, line := range strings.Split(text, "\n") {
			// TODO(mygo 1.0): .Font(s.o.MonoFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize * 0.875) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Spans(highlighter.Line(line)).
				Style(style.Font(s.o.MonoFont), style.FontSize(s.o.BodyFontSize*0.875), style.LineHeight(1.6), style.Wrap(true))
		}
	})
}

// renderUnwrappedCode scrolls a fence's lines sideways instead of wrapping
// them, so a long line keeps its shape. The shared fade marks the side more
// code continues on; with no host state there is nowhere to scroll from, and
// the block clips silently as a fence in a fitted preview always did.
func renderUnwrappedCode(b mdrender.Block, s rstyle, highlighter *CodeHighlighter, t *ui.Theme) {
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	state := (*ui.ScrollState)(nil)
	if s.o.CodeScroll != nil {
		state = s.o.CodeScroll(b.SourceStart)
	}
	scroller := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Scrollbars(false)
	if state != nil {
		scroller = scroller.TrackScroll(state)
		// A preview draws the fence inside a card whose viewport takes the
		// wheel for the note as a whole: that card owns the notch, and a
		// handler of the fence's would be offered it first, being nearer the
		// pointer. Only a page's own fence claims the wheel, then; a card's
		// keeps Shift and the trackpad's own horizontal delta, which the
		// toolkit maps to the scroller anyway.
		if s.o.Preview == nil {
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			scroller = scroller.HandleInput(func(ev ui.InputEvent) bool { return scrollFence(ev, state) })
		}
	}
	scroller.Children(func() {
		text := strings.TrimRight(b.Text, "\n")
		if text == "" {
			text = " "
		}
		// The viewport is a row, so the lines go in a column: laid directly
		// in it they would sit side by side, one line tall, and MaxX would
		// be their sum instead of the widest one.
		ui.Column().Style(style.Align(style.Start)).Children(func() {
			for _, line := range strings.Split(text, "\n") {
				// TODO(mygo 1.0): .Font(s.o.MonoFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize * 0.875) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Spans(highlighter.Line(line)).
					Style(style.Font(s.o.MonoFont), style.FontSize(s.o.BodyFontSize*0.875), style.LineHeight(1.6))
			}
		})
	})
	if state == nil {
		return
	}
	// DrawOver runs after the lines, so the fade covers them; there is no bar
	// to keep clear (an unwrapped fence hides it).
	scroller.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
		edgefade.Paint(p, bounds, edgefade.Fade{
			Edges: codeEdges(state),
			Reach: codeFadeReach,
			// The panel is a translucent wash over the page; the fade wants
			// the page its ink actually sits on, or it would thin nothing.
			Tint: CodePanelColor(t.Dark).Over(t.Background),
		})
	})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// scrollFence turns the wheel over an unwrapped fence into sideways scrolling,
// as the tab strip does with its own: the fence has no vertical room to give,
// and a mouse wheel has only DY, so a plain notch moves the lines the way they
// can move. A trackpad's vertical gesture already reads as the page's, and so
// does a notch the fence cannot follow: at its end, the wheel belongs to the
// page again rather than to a fence with nowhere to go. The rule the two share
// is scroll.HorizontalWheelTarget; only the end differs, and the fence lets go.
func scrollFence(ev ui.InputEvent, scroll *ui.ScrollState) bool {
	// With nowhere to go the wheel stays the page's: a fence whose lines fit
	// must not swallow the gesture that scrolls the note around it.
	x, ok := scrollui.HorizontalWheelTarget(ev, scroll)
	if !ok {
		return false
	}
	if x == scroll.X {
		// At the end: pass the notch on, or the page would stand still.
		return false
	}
	scroll.X = x
	return true
}

// codeFadeReach is a shallow band: a code line's own edge is close to the ink
// it cuts.
const codeFadeReach float32 = 16

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// codeEdges is the fence's overflow signal from its scroll state: both sides
// while the lines run past, neither once the reader reaches an end.
func codeEdges(state *ui.ScrollState) edgefade.Edges {
	if state == nil {
		return edgefade.Edges{}
	}
	left, right := edgefade.Cut(state.X, state.MaxX, state.MaxX > 0.5)
	top, bottom := edgefade.Cut(state.Y, state.MaxY, state.MaxY > 0.5)
	return edgefade.Edges{Top: top, Bottom: bottom, Left: left, Right: right}
}

func renderList(b mdrender.Block, depth int, s rstyle) {
	c := ui.Current()
	t := c.Theme()
	indent := float32(depth) * s.o.IndentStep
	// TODO(mygo 1.0): .Gap(s.o.BodyFontSize * 0.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(indent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Gap(s.o.BodyFontSize*0.2), style.Padding(0, 0, 0, indent)).Children(func() {
		for idx, it := range b.Items {
			item := it
			ui.Row().Style(style.Gap(7), style.Align(style.Start)).Children(func() {
				if item.Task {
					checked := item.Checked
					box := taskBox(checked, t)
					if s.o.OnTask != nil {
						// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
						box.OnClick(func() { s.o.OnTask(idx, !checked) }).Cursor(style.CursorPointer)
					}
				} else {
					// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(item.Marker).Style(style.FontSize(s.o.BodyFontSize), style.TextColor(style.Palette.
						TextMuted), style.MinWidth(20), style.TextAlign(style.End))
				}
				// TODO(mygo 1.0): .Gap(s.o.BodyFontSize * 0.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.Gap(s.o.BodyFontSize*0.2)).Children(func() {
					if len(item.Inlines) > 0 {
						if item.HasMath {
							renderInlineMath(item.Inlines, rstyle{o: s.o, muted: s.muted, preserveSoftBreaks: s.preserveSoftBreaks, width: s.inlineWidth() - indent - 30}, s.o.BodyFontSize, 0, s.o.BodyLineHeight)
						} else {
							// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .LineHeight(s.o.BodyLineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Spans(uiSpans(item.Inlines, s)).
								Style(style.FontSize(s.o.BodyFontSize), style.TextColor(BodyTextColor(t.Dark)), style.Wrap(true), style.LineHeight(s.o.BodyLineHeight))
						}
					}
					if len(item.Children) > 0 {
						child := s
						child.budget, child.budgetSet = s.mediaBudget()
						child.budgetAt = -1
						renderBlocks(item.Children, depth+1, child)
					}
				})
			})
		}
	})
}

func taskBox(checked bool, t *ui.Theme) ui.Element {
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Column().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Radius(3), style.BorderWidth(1), style.BorderColor(t.Border), style.Justify(style.Center), style.Align(style.Center))
	if checked {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(t.Accent).BorderColor(t.Accent)
		box.Children(func() {
			// TODO(mygo 1.0): .TextColor(t.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("✓").Style(style.FontSize(10), style.FontWeight(700), style.TextColor(t.AccentText))
		})
	}
	return box
}

// renderTable is a real grid, as Typora's tables are: hairline borders,
// a tinted header, equal columns and per-column alignment. In a preview the
// columns are sized from their cells and fitted to the content width, so a
// wide table reads as a narrower one instead of running past the card.
func renderTable(b mdrender.Block, s rstyle) {
	c := ui.Current()
	t := c.Theme()
	cols := 0
	for _, row := range b.Rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		return
	}
	font := s.o.BodyFontSize - 1
	padY, padX, minH := float32(7), float32(13), float32(34)
	var widths []float32
	maxLines := 0
	if s.o.Preview != nil {
		ts := previewTableSizing(s.o.BodyFontSize)
		font, padY, padX, minH, maxLines = ts.Font, ts.PadY, ts.PadX, ts.MinRow, ts.MaxLines
		widths = previewTableWidths(b, s, cols, ts)
	} else if s.o.CompactTables {
		font = max(s.o.BodyFontSize-2, 8)
		padY, padX, minH = 3, 5, 20
	}
	table := ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(TableRuleColor(t.Dark)), style.Radius(5), style.Overflow(style.Clip))
	if len(widths) > 0 {
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		table = table.MaxWidth(s.contentWidth()).AlignItems(style.Start)
	}
	table.Children(func() {
		for ri, row := range b.Rows {
			head := ri == 0
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch)).Children(func() {
				for ci := 0; ci < cols; ci++ {
					var cell mdrender.Cell
					if ci < len(row) {
						cell = row[ci]
					}
					right := float32(0)
					if ci < cols-1 {
						right = 1
					}
					bottom := float32(0)
					if ri < len(b.Rows)-1 {
						bottom = 1
					}
					box := ui.Column().Style(style.Grow(1), style.MinHeight(minH), style.Padding(padY, padX), style.BorderColor(TableRuleColor(t.Dark)), style.BorderWidth(0, right, bottom, 0))
					if len(widths) > 0 {
						// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
						box = box.Width(widths[ci]).Shrink(0)
					}
					if e := s.o.CellEdit; e != nil && e.Row == ri && e.Col == ci {
						box.Children(func() {
							// TODO(mygo 1.0): .FontSize(s.o.BodyFontSize - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							inp := ui.TextInputBase(e.Value).AutoFocus().Style(style.Width(style.Fill), style.FontSize(s.o.BodyFontSize-1), style.TextColor(style.Palette.
								Text)).Label(i18n.DiagramCellLabel())
							if inp.Focused() && e.WasFocus != nil {
								*e.WasFocus = true
							}
							// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
							if inp.Submitted() || (e.WasFocus != nil && *e.WasFocus && !inp.Focused()) {
								if s.o.OnCellCommit != nil {
									s.o.OnCellCommit(ri, ci, *e.Value)
								}
							}
						})
					} else {
						box.Children(func() {
							if cell.HasMath {
								w := (s.inlineWidth()-2)/float32(cols) - 2*padX
								if len(widths) > 0 {
									w = max(widths[ci]-2*padX, 1)
								}
								weight := 0
								if head {
									weight = 600
								}
								renderInlineMath(cell.Inlines, rstyle{o: s.o, muted: s.muted, preserveSoftBreaks: s.preserveSoftBreaks, width: w}, font, weight, 1.7)
								if s.o.OnCell != nil {
									// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
									box.OnClick(func() { s.o.OnCell(ri, ci) }).Cursor(style.CursorText)
								}
								return
							}
							// TODO(mygo 1.0): .FontSize(font) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextAlign(cellAlign(b.Align, ci)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextAlign(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							el := ui.Spans(uiSpans(cell.Inlines, s)).
								Style(style.FontSize(font), style.Wrap(true), style.LineHeight(1.6), style.TextAlign(cellAlign(b.Align, ci)))
							if maxLines > 0 {
								// TODO(mygo 1.0): .Ellipsis is an attribute now: put s.Ellipsis(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
								el = el.MaxLines(maxLines).Ellipsis("…")
							}
							if head {
								// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
								el.FontWeight(600)
							}
							if s.o.OnCell != nil {
								// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
								el.OnClick(func() { s.o.OnCell(ri, ci) }).Cursor(style.CursorText)
							}
						})
						if s.o.OnCell != nil {
							// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
							box.OnClick(func() { s.o.OnCell(ri, ci) }).Cursor(style.CursorText)
						}
					}
				}
			})
		}
	})
}

// previewTableWidths sizes a preview table's columns from the cells they
// hold, then fits them to the content width. The measured widths use the
// same font and padding the cells are drawn with, so the table ends exactly
// at the content box's right edge.
func previewTableWidths(b mdrender.Block, s rstyle, cols int, ts tableSizing) []float32 {
	natural := make([]float32, cols)
	for _, row := range b.Rows {
		for ci := 0; ci < cols; ci++ {
			if ci >= len(row) {
				continue
			}
			w := measureCellText(row[ci], ts.Font, s.o.MonoFont) + 2*ts.PadX
			natural[ci] = max(natural[ci], w)
		}
	}
	return fitColumns(natural, s.contentWidth()-2, ts.MinCol)
}

// measureCellText is the width of a table cell's text at font.
func measureCellText(cell mdrender.Cell, font float32, mono string) float32 {
	c := ui.Current()
	spans := make([]ui.Span, 0, len(cell.Inlines))
	for _, sp := range cell.Inlines {
		u := ui.Span{Text: sp.Text, Style: style.FontSize(font)}
		if sp.Code {
			u.Font = mono
			u.Size = font * 0.875
		}
		if sp.Bold {
			u.Weight = 600
		}
		if sp.Math {
			u.Text = TeXToUnicode(sp.Text)
			u.Font = "Georgia"
			u.Italic = true
		}
		spans = append(spans, u)
	}
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	w, _ := c.MeasureText(0, spans...)
	return w
}

func cellAlign(a []Align, i int) style.Alignment {
	if i >= len(a) {
		return style.Start
	}
	switch a[i] {
	case AlignCenter:
		return style.Center
	case AlignRight:
		return style.End
	}
	return style.Start
}

// renderImage draws a standalone image from the document's folder or URL.
// File and network reads happen in ImageAsset loaders, outside this draw.
func renderImage(b mdrender.Block, s rstyle) {
	c := ui.Current()
	t := c.Theme()
	path := ""
	if s.o.ResolveImage != nil {
		path = s.o.ResolveImage(b.Src, s.o.BaseDir, s.o.AssetRoot)
	} else {
		path = ResolveImageSourceWithLocalFilesAndLookup(b.Src, s.o.BaseDir, s.o.AssetRoot, s.o.LocalFiles, nil)
	}
	var asset *ImageAsset
	if path != "" {
		switch {
		case s.o.AnimateImages && s.o.ImageTargetWidth > 0:
			asset = LoadImageAssetForDisplayAnimated(path, "", s.o.ImageTargetWidth, s.o.LocalFiles, s.o.ImageCacheStore, nil, s.o.OnAsync)
		case s.o.AnimateImages:
			asset = LoadImageAssetWithLocalFiles(path, "", s.o.LocalFiles, s.o.ImageCacheStore, nil, s.o.OnAsync)
		default:
			// A preview surface shows one frame. Width 0 is the source plane
			// for a renderer with no measured box; StillOnly still keeps an
			// animation's frames out of the cache.
			asset = LoadImageAssetForDisplay(path, "", s.o.ImageTargetWidth, s.o.LocalFiles, s.o.ImageCacheStore, nil, s.o.OnAsync)
		}
	}
	if asset == nil {
		imagePlaceholder(b.Src, b.Src, t, s.o.OnImagePreview)
		return
	}
	var bmp *ui.Bitmap
	if s.o.AnimateImages {
		next, _ := asset.Advance(c.Now())
		if next > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(next)
		}
		bmp = asset.Bitmap()
	} else {
		// A preview is a still picture of the note: show one frame, never
		// schedule its clock.
		bmp = asset.BitmapStill()
	}
	if bmp == nil {
		// A source the decode budget refused is not a missing file.
		if asset.TooLarge() {
			imageTooLargePlaceholder(b.Src, path, t, s.o.OnImagePreview)
			return
		}
		// A preview that is re-decoding at a new width or density keeps drawing
		// the last pixels it showed, stretched into the new box, instead of
		// flashing its skeleton. Only a picture that has never painted has no
		// fallback.
		if last := imagebitmap.Fallback(path); last != nil {
			drawImage(last, s, b.Src, b.ImgWidth, b.ImgHeight)
			return
		}
		// The pixels are still decoding. A preview reserves the picture's box
		// and draws a skeleton in it: the old fallback read as a missing file
		// and collapsed the box until the bitmap landed.
		if s.drawImageSkeleton(asset, b.ImgWidth, b.ImgHeight) {
			return
		}
		if path == "" {
			path = b.Src
		}
		imagePlaceholder(b.Src, path, t, s.o.OnImagePreview)
		return
	}
	// Record the pixels a later pending frame can draw. Recording the same
	// bitmap again is one map lookup and a list move.
	imagebitmap.RememberFallback(path, bmp)
	drawImage(bmp, s, b.Src, b.ImgWidth, b.ImgHeight)
}

// drawImageSkeleton draws the box a preview's picture will take before its
// pixels exist, as a low-contrast rounded bar. It reports whether it handled
// the block: false leaves a natural-size image (the editor's rule) and a
// failed source to the missing-image fallback.
func (s rstyle) drawImageSkeleton(asset *ImageAsset, wantW, wantH float32) bool {
	if s.o.ImageFit == ImageNatural || asset == nil || asset.Failed() {
		return false
	}
	boxW, boxH, ok := s.fittedImageBox()
	if !ok || boxH <= 0 {
		// No room to draw either state, as the drawn picture would also skip.
		return true
	}
	fw, fh := boxW, boxH
	// The header's own size is cheap and arrives before the pixels: the bar
	// takes the picture's shape, so the box does not move when it lands.
	if size, ok := asset.IntrinsicSize(); ok && size.X > 0 && size.Y > 0 {
		sw, sh := fittedSize(float32(size.X), float32(size.Y), wantW, wantH)
		fw, fh = fitInside(sw, sh, boxW, boxH)
	}
	// TODO(mygo 1.0): .Height(boxH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Height(boxH), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
		// A third of the hairline over the paper: visible on the popover's
		// off-white sheet, quiet enough to read as an empty slot, and it
		// lifts above the dark paper instead of sinking into it.
		// TODO(mygo 1.0): .Width(fw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(fh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(style.Palette.Border.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bar := ui.Box().Style(style.Width(fw), style.Height(fh), style.Background(style.Palette.Border.Alpha(0.35)))
		if s.o.ImageRadius > 0 {
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			bar = bar.Radius(s.o.ImageRadius)
		}
	})
	return true
}

// drawImage sizes and centres a standalone image. imgFit returns the source
// size when the editor's natural rule is in force, and a fitted box when a
// preview asked for one: the box is the block the image sits in, so the
// card's height estimate and what it draws cannot disagree.
func drawImage(bmp *ui.Bitmap, s rstyle, src string, wantW, wantH float32) {
	if s.o.ImageFit == ImageFitContent || s.o.ImageFit == ImageFitBox {
		drawFittedImage(bmp, s, src, wantW, wantH)
		return
	}
	w, h := bmp.Size()
	maxW := float32(720)
	if s.o.ContentWidth > 0 {
		maxW = s.o.ContentWidth
	}
	band := float32(0)
	if m := s.o.Preview; m != nil {
		maxW = m.ContentWidth
		fitted, ok := s.fitMedia(m.ImageBand())
		if !ok {
			return
		}
		band = fitted
	}
	fw, fh := fittedSize(float32(w), float32(h), wantW, wantH)
	if fw > maxW {
		fh = fh * maxW / fw
		fw = maxW
	}
	if s.o.ImageMaxWidth > 0 && fw > s.o.ImageMaxWidth {
		fh = fh * s.o.ImageMaxWidth / fw
		fw = s.o.ImageMaxWidth
	}
	if s.o.ImageMaxHeight > 0 && fh > s.o.ImageMaxHeight {
		fw = fw * s.o.ImageMaxHeight / fh
		fh = s.o.ImageMaxHeight
	}
	if band > 0 && fh > band {
		fw = fw * band / fh
		fh = band
	}
	row := ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center))
	if band > 0 {
		// The band is the block's room, but a picture smaller than it keeps
		// its own height: an icon should not float in 130 DIPs of air. The
		// card's height estimate still reserves the band, so the difference
		// is blank paper at the card's foot, not a moved block.
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		row = row.Height(min(band, fh))
	}
	row.Children(func() {
		imageElement(bmp, s, src, fw, fh)
	})
}

// drawFittedImage is the policy a preview card uses: the picture takes
// min(its source width, the content width), fits the media box's height, and
// is centred in that box, so every card's picture follows one rule.
func drawFittedImage(bmp *ui.Bitmap, s rstyle, src string, wantW, wantH float32) {
	w, h := bmp.Size()
	boxW, boxH, ok := s.fittedImageBox()
	if !ok {
		return
	}
	fw, fh := fittedSize(float32(w), float32(h), wantW, wantH)
	if fw > boxW {
		fh = fh * boxW / fw
		fw = boxW
	}
	if boxH > 0 && fh > boxH {
		fw = fw * boxH / fh
		fh = boxH
	}
	if boxH <= 0 {
		boxH = fh
	}
	// TODO(mygo 1.0): .Height(boxH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Height(boxH), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
		imageElement(bmp, s, src, fw, fh)
	})
}

// fittedImageBox is the media box a fitted preview's picture occupies: the
// content width by the preview's image band, capped by its height budget. The
// drawn picture and the skeleton read it, so both occupy the same box.
func (s rstyle) fittedImageBox() (boxW, boxH float32, ok bool) {
	boxW = s.contentWidth()
	if s.o.ImageFit == ImageFitBox {
		if s.o.ImageMaxWidth > 0 {
			boxW = min(boxW, s.o.ImageMaxWidth)
		}
		boxH = s.o.ImageMaxHeight
	} else if m := s.o.Preview; m != nil {
		boxH = m.ImageBox()
	} else if s.o.ImageMaxHeight > 0 {
		boxH = s.o.ImageMaxHeight
	}
	if boxH > 0 {
		fitted, room := s.fitMedia(boxH)
		if !room {
			return boxW, 0, false
		}
		boxH = fitted
	}
	return boxW, boxH, true
}

// fitInside scales a source ratio down to fit w by h, preserving it. It is
// what a skeleton bar takes from the header's dimensions.
func fitInside(w, h, boxW, boxH float32) (float32, float32) {
	if w <= 0 || h <= 0 {
		return boxW, boxH
	}
	fw, fh := w, h
	if boxW > 0 && fw > boxW {
		fh = fh * boxW / fw
		fw = boxW
	}
	if boxH > 0 && fh > boxH {
		fw = fw * boxH / fh
		fh = boxH
	}
	return fw, fh
}

// fittedSize applies the markdown image's own width and height attributes to
// a source size, preserving the aspect ratio the source has.
func fittedSize(w, h, wantW, wantH float32) (float32, float32) {
	switch {
	case wantW > 0 && wantH > 0:
		return wantW, wantH
	case wantW > 0:
		return wantW, h * wantW / w
	case wantH > 0:
		return w * wantH / h, wantH
	}
	return w, h
}

// imageElement is the picture itself: clipped to the policy's radius and
// clickable when the host opened image previews.
func imageElement(bmp *ui.Bitmap, s rstyle, src string, w, h float32) ui.Element {
	img := ui.Image(bmp).Style(style.Width(w), style.Height(h))
	if s.o.ImageRadius > 0 {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		img = img.Radius(s.o.ImageRadius).Clip()
	}
	if s.o.OnImagePreview != nil {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		img.OnClick(func() { s.o.OnImagePreview(src) }).Cursor(style.CursorPointer)
	}
	return img
}

func imagePlaceholder(source, resolved string, t *ui.Theme, onPreview func(string)) {
	imageMessagePlaceholder(MissingImageMessage(source), source, resolved, t, onPreview)
}

// imageTooLargePlaceholder is the missing-image row's sibling for a source the
// decode budget refused: the file is there and is an image, it is just too big.
func imageTooLargePlaceholder(source, resolved string, t *ui.Theme, onPreview func(string)) {
	imageMessagePlaceholder(i18n.ImageTooLarge(), source, resolved, t, onPreview)
}

func imageMessagePlaceholder(message, source, resolved string, t *ui.Theme, onPreview func(string)) {
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Width(style.Fill), style.Padding(12), style.Radius(4), style.Background(t.Surface))
	if onPreview != nil {
		if resolved == "" {
			resolved = source
		}
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		row.OnClick(func() { onPreview(resolved) }).Cursor(style.CursorPointer)
	}
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(message).Style(style.FontSize(13), style.TextColor(t.TextMuted))
	})
}

func isRemoteImage(src string) bool {
	return strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://")
}

// remoteBitmap returns a fetched remote image, or nil while it loads. The
// first caller starts the fetch; OnAsync repaints the view when it lands.
func remoteBitmap(src string, done func()) *ui.Bitmap {
	return remoteBitmapWithCacheStore(src, nil, done)
}

func remoteBitmapWithCacheStore(src string, store images.CacheStore, done func()) *ui.Bitmap {
	// Use the same in-flight request and bounded decoded-image cache as the
	// Markdown renderer. A buffered handoff covers a fetch completing before
	// LoadImageAsset returns to this caller.
	ready := make(chan *ImageAsset, 1)
	asset := LoadImageAssetWithCacheStore(src, "", store, func() {
		loaded := <-ready
		loaded.Advance(time.Now())
		if done != nil {
			done()
		}
	})
	ready <- asset
	if asset.Loaded() {
		asset.Advance(time.Now())
		bmp := asset.Bitmap()
		if bmp == nil && done != nil {
			// A previously cached failure still completes each new viewer so it
			// can replace its loading state with the error placeholder.
			go done()
		}
		return bmp
	}
	return nil
}

func loadBitmap(path string, files images.LocalFiles) *ui.Bitmap {
	data, err := images.ReadLocalSource(path, images.SourceOptions{LocalFiles: files})
	if err != nil {
		return nil
	}
	decoded, err := images.DecodeDocument(data, nil)
	if err != nil {
		return nil
	}
	if len(decoded.Frames) == 0 {
		return nil
	}
	return ui.NewBitmap(decoded.Frames[0])
}

// uiSpans converts model spans to ui spans, resolving document link colors
// and the mono face. A marked block is split where its marks begin and end,
// so a passage can carry a tint without copying the text.
func uiSpans(spans []Span, s rstyle) []ui.Span {
	if s.markTop && len(s.o.Marks) > 0 {
		return markedSpans(spans, s)
	}
	out := make([]ui.Span, 0, len(spans))
	for _, sp := range spans {
		out = append(out, uiSpan(sp, s))
	}
	return out
}

// uiSpan converts one model span.
func uiSpan(sp Span, s rstyle) ui.Span {
	c := ui.Current()
	t := c.Theme()
	u := ui.Span{Text: sp.Text}
	if sp.SoftBreak && s.o.SoftBreaksAsSpaces && !s.preserveSoftBreaks {
		u.Text = " "
	}
	u.Color = BodyTextColor(t.Dark)
	if s.heading {
		u.Color = HeadingTextColor(t.Dark)
	}
	if s.muted {
		u.Color = s.body().Mix(t.TextMuted, 0.25)
	}
	if sp.Bold {
		u.Weight = 600
	}
	if sp.Italic {
		u.Italic = true
	}
	if sp.Strike {
		u.Strikethrough = true
	}
	if sp.Code {
		u.Font = s.o.MonoFont
		u.Size = s.o.BodyFontSize * 0.875
		u.Background, u.Color = InlineCodeColorsFor(style.Palette.Accent, t.Dark)
		u.Radius = max(3, s.o.BodyFontSize/5)
		u.PaddingX = s.o.BodyFontSize * 0.2
		u.PaddingY = s.o.BodyFontSize * 0.1
	}
	if sp.Link != "" {
		u.Color = InlineLinkColorFor(style.Palette.Accent, t.Dark)
		u.Underline = true
	}
	if sp.Math {
		u.Text = TeXToUnicode(sp.Text)
		u.Font = "Georgia"
		u.Italic = true
	}
	return u
}

// markedSpans splits a marked block's spans by rune offset and tints each
// run of runes the same mark covers. The latest mark in the list wins, so a
// host can put the current hit after the others.
func markedSpans(spans []Span, s rstyle) []ui.Span {
	out := make([]ui.Span, 0, len(spans))
	off := 0
	for _, sp := range spans {
		base := uiSpan(sp, s)
		text := []rune(base.Text)
		if sp.Math {
			// Math is typeset as one rune sequence by the fallback renderer;
			// its own offsets are not the block's, so it stays unmarked.
			out = append(out, base)
			off += len([]rune(sp.Text))
			continue
		}
		start := 0
		for start < len(text) {
			tone := markToneAt(s.o.Marks, s.blockAt, off+start)
			end := start + 1
			if tone != (style.Color{}) {
				for end < len(text) && markToneAt(s.o.Marks, s.blockAt, off+end) == tone {
					end++
				}
			} else {
				for end < len(text) && markToneAt(s.o.Marks, s.blockAt, off+end) == (style.Color{}) {
					end++
				}
			}
			part := base
			part.Text = string(text[start:end])
			if tone != (style.Color{}) {
				part.Background = tone
				part.Radius = 2
			}
			out = append(out, part)
			start = end
		}
		off += len([]rune(sp.Text))
	}
	return out
}

// markToneAt is the tint of the last mark covering offset at block, or the
// zero color when none does.
func markToneAt(marks []Mark, block, offset int) style.Color {
	for i := len(marks) - 1; i >= 0; i-- {
		m := marks[i]
		if m.Block == block && offset >= m.Start && offset < m.End {
			return markTone(m)
		}
	}
	return style.Color{}
}

// markTone is a mark's tint: its own, or the one its kind implies.
func markTone(m Mark) style.Color {
	if m.Tone != (style.Color{}) {
		return m.Tone
	}

	switch m.Kind {
	case MarkSource:
		return style.Palette.Accent.Alpha(0.10)
	case MarkProgress:
		return style.Palette.TextMuted.Alpha(0.08)
	case MarkCursor:
		return style.Palette.Accent.Alpha(0.26)
	case MarkSelection:
		return style.Palette.Accent.Alpha(0.18)
	}
	return style.Palette.Accent.Alpha(0.16)
}

// LoadImage returns the bitmap of an image a document links to: a file
// relative to baseDir, a data: URL, or a remote image, fetched once in the
// background (nil until then; onLoad runs on another goroutine when it
// lands). It returns nil for what cannot be read.
func LoadImage(src, baseDir string, onLoad func()) *ui.Bitmap {
	return LoadImageWithCacheStore(src, baseDir, nil, onLoad)
}

// LoadImageWithCacheStore is LoadImage with an application supplied store
// for remote image source bytes.
func LoadImageWithCacheStore(src, baseDir string, store images.CacheStore, onLoad func()) *ui.Bitmap {
	return LoadImageWithLocalFiles(src, baseDir, nil, store, onLoad)
}

// LoadImageWithLocalFiles loads a document image using the supplied local file
// capability and optional remote byte cache.
func LoadImageWithLocalFiles(src, baseDir string, files images.LocalFiles, store images.CacheStore, onLoad func()) *ui.Bitmap {
	src = strings.TrimSpace(src)
	switch {
	case src == "":
		return nil
	case isRemoteImage(src):
		return remoteBitmapWithCacheStore(src, store, onLoad)
	case strings.HasPrefix(src, "data:"):
		return dataBitmap(src)
	}
	path := images.ResolveSource(src, images.SourceOptions{BaseDir: baseDir, LocalFiles: files})
	if path == "" {
		return nil
	}
	return loadBitmap(path, files)
}

// dataBitmap decodes a base64 data: URL, as pasted images are kept.
func dataBitmap(src string) *ui.Bitmap {
	data, err := images.ValidateDataURL(src)
	if err != nil {
		return nil
	}
	decoded, err := images.DecodeDocument(data, nil)
	if err != nil || len(decoded.Frames) == 0 {
		return nil
	}
	return ui.NewBitmap(decoded.Frames[0])
}

// HTMLOnlyImage reports the image of an HTML block that holds nothing but
// one <img>, as READMEs center their logos, with its width and height.
func HTMLOnlyImage(html string) (src, alt, title string, w, h float32, ok bool) {
	return syntax.HTMLOnlyImage(html)
}
