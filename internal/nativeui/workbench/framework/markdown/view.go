package markdown

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	mdrender "github.com/wheregrassdreams/muse-editor/markdown/render"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/markdown/images"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/imagebitmap"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/overflowfade"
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
	Tone ui.Color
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

// Options controls how a document is drawn natively.
type Options struct {
	// RenderBlock may replace a neutral render block with a native element.
	// Returning false lets the Markdown component use its standard renderer.
	// The callback is a presentation seam; markdown/render remains toolkit-free.
	RenderBlock func(c *ui.Context, block mdrender.Block) bool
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
func View(c *ui.Context, d *Doc, opts Options) ui.Element {
	if d == nil {
		return ui.Column(c)
	}
	s := rstyle{o: opts.withDefaults()}
	document := d.RenderDocument()
	list := ui.List(c, nil, len(document.Blocks), func(i int) {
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
			box := ui.Box(c).Bind(h)
			box.Children(func() { renderBlock(c, document.Blocks[i], 0, bs) })
			return
		}
		renderBlock(c, document.Blocks[i], 0, bs)
	}).Fill().Scrollbars(false).Gap(s.o.BodyFontSize * s.o.ParagraphGap).Padding(s.o.Padding)
	if s.o.ContentWidth > 0 {
		list.MaxWidth(s.o.ContentWidth).Margin(0, ui.Auto)
	}
	return list
}

// BlocksView draws blocks natively as a column, without the scroll view and
// padding View adds. The editor uses it to render one block at a time, so a
// click can turn just that block into an input.
func BlocksView(c *ui.Context, blocks []Block, opts Options) ui.Element {
	s := rstyle{o: opts.withDefaults()}
	return ui.Column(c).FillWidth().Gap(s.o.BodyFontSize * s.o.ParagraphGap).Children(func() {
		renderBlocks(c, mdrender.ProjectBlocks(blocks), 0, s)
	})
}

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

func (s rstyle) body(c *ui.Context) ui.Color {
	return BodyTextColor(c.Theme().Dark)
}

func renderBlocks(c *ui.Context, blocks []mdrender.Block, depth int, s rstyle) {
	for i, b := range blocks {
		bs := s
		bs.first = i == 0
		bs.afterHeading = i > 0 && blocks[i-1].Kind == Heading && blocks[i-1].Level != 1
		bs.topBlock = false
		bs.markTop = false
		renderBlock(c, b, depth, bs)
	}
}

func renderBlock(c *ui.Context, b mdrender.Block, depth int, s rstyle) {
	if s.o.RenderBlock != nil {
		if s.o.RenderBlock(c, b) {
			return
		}
	}
	t := c.Theme()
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
			ui.Column(c).Padding(pad, 0, 0, 0).Children(func() {
				renderInlineMath(c, b.Inlines, s, s.headingSize(b.Level), HeadingWeight(b.Level), HeadingLineHeight(b.Level))
			})
			return
		}
		el := ui.RichText(c, uiSpans(c, b.Inlines, s)...).
			FontSize(s.headingSize(b.Level)).
			FontWeight(HeadingWeight(b.Level)).Wrap().LineHeight(HeadingLineHeight(b.Level)).
			Padding(pad, 0, 0, 0)
		if s.o.OnBlockClick != nil {
			el.OnClick(func() { s.o.OnBlockClick(b) }).Cursor(ui.CursorText)
		}
	case Paragraph:
		s.markTop = s.topBlock
		el := ui.RichText(c, uiSpans(c, b.Inlines, s)...).
			FontSize(s.o.BodyFontSize).Wrap().LineHeight(s.o.BodyLineHeight)
		if s.o.OnBlockClick != nil {
			el.OnClick(func() { s.o.OnBlockClick(b) }).Cursor(ui.CursorText)
		}
	case Code:
		renderCode(c, b, s)
	case Quote:
		ui.Column(c).Gap(6).Padding(0, 0, 0, 16).
			BorderWidth(0, 0, 0, 2).BorderColor(MarkdownRuleColor(t.Dark)).
			Children(func() {
				child := rstyle{o: s.o, muted: true, preserveSoftBreaks: true, width: s.inlineWidth() - 18}
				child.budget, child.budgetSet = s.mediaBudget()
				renderBlocks(c, b.Children, depth+1, child)
			})
	case List:
		renderList(c, b, depth, s)
	case Rule:
		ui.Box(c).FillWidth().Height(2).Background(t.Border)
	case HTML:
		if txt := syntax.HTMLText(b.Text); strings.TrimSpace(txt) != "" {
			ui.Text(c, txt).FontSize(s.o.BodyFontSize).TextColor(BodyTextColor(t.Dark)).Wrap().LineHeight(s.o.BodyLineHeight)
		}
	case Table:
		renderTable(c, b, s)
	case Image:
		renderImage(c, b, s)
	case Math:
		size := float64(18)
		if m := s.o.Preview; m != nil {
			size = float64(m.MathSize())
		}
		if visual := RenderMathVisual(b.Text, size, t.Dark, true, s.o.Font); visual != nil && visual.Bitmap() != nil {
			drawMathBlock(c, visual, s)
			return
		}
		ui.Row(c).FillWidth().Justify(ui.Center).Padding(8, 0).Children(func() {
			ui.RichText(c, ui.Span{
				Text:   TeXToUnicode(b.Text),
				Font:   "Georgia",
				Italic: true,
				Size:   s.o.BodyFontSize + 1,
			}).TextColor(BodyTextColor(t.Dark)).TextAlign(ui.Center).Wrap().LineHeight(s.o.BodyLineHeight)
		})
	}
}

// renderCode uses a quiet neutral panel, comfortable
// padding, and no always-visible language badge.
func renderCode(c *ui.Context, b mdrender.Block, s rstyle) {
	if strings.EqualFold(strings.TrimSpace(b.Lang), "mermaid") {
		if d, ok := diagramFromCode(b.Text); ok {
			renderDiagram(c, d, s)
			return
		}
	}
	t := c.Theme()
	code := ui.Column(c).FillWidth().Gap(0).Padding(s.o.BodyFontSize*0.875, s.o.BodyFontSize).Radius(6).
		Background(CodePanelColor(t.Dark))
	if s.o.OnCopyCode != nil {
		code.ContextMenu(func(m *ui.Menu) {
			if m.Item(i18n.DocumentCopyCode()).Chosen() {
				s.o.OnCopyCode(b.Text)
			}
		})
	}
	code.Children(func() {
		text := strings.TrimRight(b.Text, "\n")
		if text == "" {
			text = " "
		}
		highlighter := NewCodeHighlighter(b.Lang, t.Dark)
		if s.o.CodeNoWrap {
			renderUnwrappedCode(c, b, s, highlighter, t)
			return
		}
		for _, line := range strings.Split(text, "\n") {
			ui.RichText(c, highlighter.Line(line)...).
				Font(s.o.MonoFont).FontSize(s.o.BodyFontSize * 0.875).
				LineHeight(1.6).Wrap()
		}
	})
}

// renderUnwrappedCode scrolls a fence's lines sideways instead of wrapping
// them, so a long line keeps its shape. The shared fade marks the side more
// code continues on; with no host state there is nowhere to scroll from, and
// the block clips silently as a fence in a fitted preview always did.
func renderUnwrappedCode(c *ui.Context, b mdrender.Block, s rstyle, highlighter *CodeHighlighter, t *ui.Theme) {
	state := (*ui.ScrollState)(nil)
	if s.o.CodeScroll != nil {
		state = s.o.CodeScroll(b.SourceStart)
	}
	scroller := ui.ScrollHorizontal(c).FillWidth().Scrollbars(false)
	if state != nil {
		scroller = scroller.TrackScroll(state)
		// A preview draws the fence inside a card whose viewport takes the
		// wheel for the note as a whole: that card owns the notch, and a
		// handler of the fence's would be offered it first, being nearer the
		// pointer. Only a page's own fence claims the wheel, then; a card's
		// keeps Shift and the trackpad's own horizontal delta, which the
		// toolkit maps to the scroller anyway.
		if s.o.Preview == nil {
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
		ui.Column(c).AlignItems(ui.Start).Children(func() {
			for _, line := range strings.Split(text, "\n") {
				ui.RichText(c, highlighter.Line(line)...).
					Font(s.o.MonoFont).FontSize(s.o.BodyFontSize * 0.875).
					LineHeight(1.6)
			}
		})
	})
	if state == nil {
		return
	}
	// DrawOver runs after the lines, so the fade covers them; there is no bar
	// to keep clear (an unwrapped fence hides it).
	scroller.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
		overflowfade.Paint(p, bounds, overflowfade.Fade{
			Edges: codeEdges(state),
			Reach: codeFadeReach,
			// The panel is a translucent wash over the page; the fade wants
			// the page its ink actually sits on, or it would thin nothing.
			Tint: CodePanelColor(t.Dark).Over(t.Background),
		})
	})
}

// scrollFence turns the wheel over an unwrapped fence into sideways scrolling,
// as the tab strip does with its own: the fence has no vertical room to give,
// and a mouse wheel has only DY, so a plain notch moves the lines the way they
// can move. A trackpad's vertical gesture already reads as the page's, and so
// does a notch the fence cannot follow: at its end, the wheel belongs to the
// page again rather than to a fence with nowhere to go.
func scrollFence(ev ui.InputEvent, scroll *ui.ScrollState) bool {
	// With nowhere to go the wheel stays the page's: a fence whose lines fit
	// must not swallow the gesture that scrolls the note around it.
	if ev.Kind != ui.InputScroll || scroll == nil || scroll.MaxX <= 0 {
		return false
	}
	dx := ev.DX
	switch {
	case ev.Precise && dx == 0:
		// A trackpad's vertical gesture is the page's, not the fence's.
		return false
	case dx == 0:
		dx = ev.DY
	}
	if dx == 0 {
		return false
	}
	x := max(0, min(scroll.X+dx, scroll.MaxX))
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

// codeEdges is the fence's overflow signal from its scroll state: both sides
// while the lines run past, neither once the reader reaches an end.
func codeEdges(state *ui.ScrollState) overflowfade.Edges {
	if state == nil {
		return overflowfade.Edges{}
	}
	left, right := overflowfade.Cut(state.X, state.MaxX, state.MaxX > 0.5)
	top, bottom := overflowfade.Cut(state.Y, state.MaxY, state.MaxY > 0.5)
	return overflowfade.Edges{Top: top, Bottom: bottom, Left: left, Right: right}
}

func renderList(c *ui.Context, b mdrender.Block, depth int, s rstyle) {
	t := c.Theme()
	indent := float32(depth) * s.o.IndentStep
	ui.Column(c).Gap(s.o.BodyFontSize*0.2).Padding(0, 0, 0, indent).Children(func() {
		for idx, it := range b.Items {
			item := it
			ui.Row(c).Gap(7).AlignItems(ui.Start).Children(func() {
				if item.Task {
					checked := item.Checked
					box := taskBox(c, checked, t)
					if s.o.OnTask != nil {
						box.OnClick(func() { s.o.OnTask(idx, !checked) }).Cursor(ui.CursorPointer)
					}
				} else {
					ui.Text(c, item.Marker).FontSize(s.o.BodyFontSize).
						TextColor(t.TextMuted).MinWidth(20).TextAlign(ui.End)
				}
				ui.Column(c).Grow(1).Gap(s.o.BodyFontSize * 0.2).Children(func() {
					if len(item.Inlines) > 0 {
						if item.HasMath {
							renderInlineMath(c, item.Inlines, rstyle{o: s.o, muted: s.muted, preserveSoftBreaks: s.preserveSoftBreaks, width: s.inlineWidth() - indent - 30}, s.o.BodyFontSize, 0, s.o.BodyLineHeight)
						} else {
							ui.RichText(c, uiSpans(c, item.Inlines, s)...).
								FontSize(s.o.BodyFontSize).TextColor(BodyTextColor(t.Dark)).Wrap().LineHeight(s.o.BodyLineHeight)
						}
					}
					if len(item.Children) > 0 {
						child := s
						child.budget, child.budgetSet = s.mediaBudget()
						child.budgetAt = -1
						renderBlocks(c, item.Children, depth+1, child)
					}
				})
			})
		}
	})
}

func taskBox(c *ui.Context, checked bool, t *ui.Theme) ui.Element {
	box := ui.Column(c).Width(16).Height(16).Shrink(0).Radius(3).
		Border(1, t.Border).Justify(ui.Center).AlignItems(ui.Center)
	if checked {
		box.Background(t.Accent).BorderColor(t.Accent)
		box.Children(func() {
			ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(t.AccentText)
		})
	}
	return box
}

// renderTable is a real grid, as Typora's tables are: hairline borders,
// a tinted header, equal columns and per-column alignment. In a preview the
// columns are sized from their cells and fitted to the content width, so a
// wide table reads as a narrower one instead of running past the card.
func renderTable(c *ui.Context, b mdrender.Block, s rstyle) {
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
		widths = previewTableWidths(c, b, s, cols, ts)
	} else if s.o.CompactTables {
		font = max(s.o.BodyFontSize-2, 8)
		padY, padX, minH = 3, 5, 20
	}
	table := ui.Column(c).FillWidth().Border(1, TableRuleColor(t.Dark)).Radius(5).Clip()
	if len(widths) > 0 {
		table = table.MaxWidth(s.contentWidth()).AlignItems(ui.Start)
	}
	table.Children(func() {
		for ri, row := range b.Rows {
			head := ri == 0
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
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
					box := ui.Column(c).Grow(1).MinHeight(minH).
						Padding(padY, padX).BorderWidth(0, right, bottom, 0).
						BorderColor(TableRuleColor(t.Dark))
					if len(widths) > 0 {
						box = box.Width(widths[ci]).Shrink(0)
					}
					if e := s.o.CellEdit; e != nil && e.Row == ri && e.Col == ci {
						box.Children(func() {
							inp := ui.TextInputBase(c, e.Value).AutoFocus().FillWidth().
								FontSize(s.o.BodyFontSize - 1).TextColor(t.Text).Label(i18n.DiagramCellLabel())
							if inp.Focused() && e.WasFocus != nil {
								*e.WasFocus = true
							}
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
								renderInlineMath(c, cell.Inlines, rstyle{o: s.o, muted: s.muted, preserveSoftBreaks: s.preserveSoftBreaks, width: w}, font, weight, 1.7)
								if s.o.OnCell != nil {
									box.OnClick(func() { s.o.OnCell(ri, ci) }).Cursor(ui.CursorText)
								}
								return
							}
							el := ui.RichText(c, uiSpans(c, cell.Inlines, s)...).
								FontSize(font).Wrap().LineHeight(1.6).
								TextAlign(cellAlign(b.Align, ci))
							if maxLines > 0 {
								el = el.MaxLines(maxLines).Ellipsis("…")
							}
							if head {
								el.FontWeight(600)
							}
							if s.o.OnCell != nil {
								el.OnClick(func() { s.o.OnCell(ri, ci) }).Cursor(ui.CursorText)
							}
						})
						if s.o.OnCell != nil {
							box.OnClick(func() { s.o.OnCell(ri, ci) }).Cursor(ui.CursorText)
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
func previewTableWidths(c *ui.Context, b mdrender.Block, s rstyle, cols int, ts tableSizing) []float32 {
	natural := make([]float32, cols)
	for _, row := range b.Rows {
		for ci := 0; ci < cols; ci++ {
			if ci >= len(row) {
				continue
			}
			w := measureCellText(c, row[ci], ts.Font, s.o.MonoFont) + 2*ts.PadX
			natural[ci] = max(natural[ci], w)
		}
	}
	return fitColumns(natural, s.contentWidth()-2, ts.MinCol)
}

// measureCellText is the width of a table cell's text at font.
func measureCellText(c *ui.Context, cell mdrender.Cell, font float32, mono string) float32 {
	spans := make([]ui.Span, 0, len(cell.Inlines))
	for _, sp := range cell.Inlines {
		u := ui.Span{Text: sp.Text, Size: font}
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
	w, _ := c.MeasureText(0, spans...)
	return w
}

func cellAlign(a []Align, i int) ui.Align {
	if i >= len(a) {
		return ui.Start
	}
	switch a[i] {
	case AlignCenter:
		return ui.Center
	case AlignRight:
		return ui.End
	}
	return ui.Start
}

// renderImage draws a standalone image from the document's folder or URL.
// File and network reads happen in ImageAsset loaders, outside this draw.
func renderImage(c *ui.Context, b mdrender.Block, s rstyle) {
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
		imagePlaceholder(c, b.Src, b.Src, t, s.o.OnImagePreview)
		return
	}
	var bmp *ui.Bitmap
	if s.o.AnimateImages {
		next, _ := asset.Advance(c.Now())
		if next > 0 {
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
			imageTooLargePlaceholder(c, b.Src, path, t, s.o.OnImagePreview)
			return
		}
		// A preview that is re-decoding at a new width or density keeps drawing
		// the last pixels it showed, stretched into the new box, instead of
		// flashing its skeleton. Only a picture that has never painted has no
		// fallback.
		if last := imagebitmap.Fallback(path); last != nil {
			drawImage(c, last, s, b.Src, b.ImgWidth, b.ImgHeight)
			return
		}
		// The pixels are still decoding. A preview reserves the picture's box
		// and draws a skeleton in it: the old fallback read as a missing file
		// and collapsed the box until the bitmap landed.
		if s.drawImageSkeleton(c, asset, b.ImgWidth, b.ImgHeight) {
			return
		}
		if path == "" {
			path = b.Src
		}
		imagePlaceholder(c, b.Src, path, t, s.o.OnImagePreview)
		return
	}
	// Record the pixels a later pending frame can draw. Recording the same
	// bitmap again is one map lookup and a list move.
	imagebitmap.RememberFallback(path, bmp)
	drawImage(c, bmp, s, b.Src, b.ImgWidth, b.ImgHeight)
}

// drawImageSkeleton draws the box a preview's picture will take before its
// pixels exist, as a low-contrast rounded bar. It reports whether it handled
// the block: false leaves a natural-size image (the editor's rule) and a
// failed source to the missing-image fallback.
func (s rstyle) drawImageSkeleton(c *ui.Context, asset *ImageAsset, wantW, wantH float32) bool {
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
	ui.Row(c).FillWidth().Height(boxH).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		// A third of the hairline over the paper: visible on the popover's
		// off-white sheet, quiet enough to read as an empty slot, and it
		// lifts above the dark paper instead of sinking into it.
		bar := ui.Box(c).Width(fw).Height(fh).Background(c.Theme().Border.Alpha(0.35))
		if s.o.ImageRadius > 0 {
			bar = bar.Radius(s.o.ImageRadius)
		}
	})
	return true
}

// drawImage sizes and centres a standalone image. imgFit returns the source
// size when the editor's natural rule is in force, and a fitted box when a
// preview asked for one: the box is the block the image sits in, so the
// card's height estimate and what it draws cannot disagree.
func drawImage(c *ui.Context, bmp *ui.Bitmap, s rstyle, src string, wantW, wantH float32) {
	if s.o.ImageFit == ImageFitContent || s.o.ImageFit == ImageFitBox {
		drawFittedImage(c, bmp, s, src, wantW, wantH)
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
	row := ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center)
	if band > 0 {
		// The band is the block's room, but a picture smaller than it keeps
		// its own height: an icon should not float in 130 DIPs of air. The
		// card's height estimate still reserves the band, so the difference
		// is blank paper at the card's foot, not a moved block.
		row = row.Height(min(band, fh))
	}
	row.Children(func() {
		imageElement(c, bmp, s, src, fw, fh)
	})
}

// drawFittedImage is the policy a preview card uses: the picture takes
// min(its source width, the content width), fits the media box's height, and
// is centred in that box, so every card's picture follows one rule.
func drawFittedImage(c *ui.Context, bmp *ui.Bitmap, s rstyle, src string, wantW, wantH float32) {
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
	ui.Row(c).FillWidth().Height(boxH).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		imageElement(c, bmp, s, src, fw, fh)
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
func imageElement(c *ui.Context, bmp *ui.Bitmap, s rstyle, src string, w, h float32) ui.Element {
	img := ui.Image(c, bmp).Size(w, h)
	if s.o.ImageRadius > 0 {
		img = img.Radius(s.o.ImageRadius).Clip()
	}
	if s.o.OnImagePreview != nil {
		img.OnClick(func() { s.o.OnImagePreview(src) }).Cursor(ui.CursorPointer)
	}
	return img
}

func imagePlaceholder(c *ui.Context, source, resolved string, t *ui.Theme, onPreview func(string)) {
	imageMessagePlaceholder(c, MissingImageMessage(source), source, resolved, t, onPreview)
}

// imageTooLargePlaceholder is the missing-image row's sibling for a source the
// decode budget refused: the file is there and is an image, it is just too big.
func imageTooLargePlaceholder(c *ui.Context, source, resolved string, t *ui.Theme, onPreview func(string)) {
	imageMessagePlaceholder(c, i18n.ImageTooLarge(), source, resolved, t, onPreview)
}

func imageMessagePlaceholder(c *ui.Context, message, source, resolved string, t *ui.Theme, onPreview func(string)) {
	row := ui.Row(c).FillWidth().Padding(12).Radius(4).Background(t.Surface)
	if onPreview != nil {
		if resolved == "" {
			resolved = source
		}
		row.OnClick(func() { onPreview(resolved) }).Cursor(ui.CursorPointer)
	}
	row.Children(func() {
		ui.Text(c, message).FontSize(13).TextColor(t.TextMuted)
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
func uiSpans(c *ui.Context, spans []Span, s rstyle) []ui.Span {
	if s.markTop && len(s.o.Marks) > 0 {
		return markedSpans(c, spans, s)
	}
	out := make([]ui.Span, 0, len(spans))
	for _, sp := range spans {
		out = append(out, uiSpan(c, sp, s))
	}
	return out
}

// uiSpan converts one model span.
func uiSpan(c *ui.Context, sp Span, s rstyle) ui.Span {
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
		u.Color = s.body(c).Mix(t.TextMuted, 0.25)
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
		u.Background, u.Color = InlineCodeColorsFor(t.Accent, t.Dark)
		u.Radius = max(3, s.o.BodyFontSize/5)
		u.PaddingX = s.o.BodyFontSize * 0.2
		u.PaddingY = s.o.BodyFontSize * 0.1
	}
	if sp.Link != "" {
		u.Color = InlineLinkColorFor(t.Accent, t.Dark)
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
func markedSpans(c *ui.Context, spans []Span, s rstyle) []ui.Span {
	out := make([]ui.Span, 0, len(spans))
	off := 0
	for _, sp := range spans {
		base := uiSpan(c, sp, s)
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
			tone := markToneAt(c, s.o.Marks, s.blockAt, off+start)
			end := start + 1
			if tone != (ui.Color{}) {
				for end < len(text) && markToneAt(c, s.o.Marks, s.blockAt, off+end) == tone {
					end++
				}
			} else {
				for end < len(text) && markToneAt(c, s.o.Marks, s.blockAt, off+end) == (ui.Color{}) {
					end++
				}
			}
			part := base
			part.Text = string(text[start:end])
			if tone != (ui.Color{}) {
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
func markToneAt(c *ui.Context, marks []Mark, block, offset int) ui.Color {
	for i := len(marks) - 1; i >= 0; i-- {
		m := marks[i]
		if m.Block == block && offset >= m.Start && offset < m.End {
			return markTone(c, m)
		}
	}
	return ui.Color{}
}

// markTone is a mark's tint: its own, or the one its kind implies.
func markTone(c *ui.Context, m Mark) ui.Color {
	if m.Tone != (ui.Color{}) {
		return m.Tone
	}
	t := c.Theme()
	switch m.Kind {
	case MarkSource:
		return t.Accent.Alpha(0.10)
	case MarkProgress:
		return t.TextMuted.Alpha(0.08)
	case MarkCursor:
		return t.Accent.Alpha(0.26)
	case MarkSelection:
		return t.Accent.Alpha(0.18)
	}
	return t.Accent.Alpha(0.16)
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
