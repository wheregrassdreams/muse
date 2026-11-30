// Package previewcard renders the one note-preview card the collection grid,
// the wiki-link hover and the backlink excerpts share. It owns the card's two
// layers — a small card padding around a clipping content viewport, and the
// reading padding inside it — so the scrollbar and the scroll edge sit in the
// card's own gutter on every surface. It is a pure renderer: the host owns
// the scroll position, the geometry it is measured with, and every action.
package previewcard

import (
	"github.com/egoist/mygo/ui"
	markdownui "muse/nativeui/workbench/framework/markdown"
)

// Density is a card's body leading and its paragraph gap, as multiples of
// the body font size. Zero fields mean the shared renderer's own 1.7 and
// 0.6, so a caller that does not ask for a density keeps today's leading.
type Density struct {
	LineHeight   float32
	ParagraphGap float32
}

var (
	// DefaultDensity is the renderer's own: a page's leading and block gap.
	DefaultDensity = Density{LineHeight: 1.7, ParagraphGap: 0.6}
	// CardDensity is the overview card's tighter bundle. At a card's body
	// size (about 10.5 DIP) 1.7 reads airy; 1.4 brings the lines of a
	// miniature page together, and the 0.4em gap keeps two paragraphs from
	// drifting apart without making them a block.
	CardDensity = Density{LineHeight: 1.4, ParagraphGap: 0.4}
)

const (
	// DefaultCardPadding is the band between the card's edge and its
	// content viewport: the scrollbar and the scroll edge live here. It is
	// the tight gutter Obsidian gives its preview, no wider than the
	// scrollbar's own inset from the card's edge.
	DefaultCardPadding = 3
	// DefaultContentPadding is the reading padding inside the viewport.
	DefaultContentPadding = 18

	// paperInset is the hairline theme.DressCard draws inside a card's
	// edge: the content viewport starts after it as well as the padding.
	paperInset   = 1
	bodyFontSize = 10
	contentPad   = 0.01
	// metaSize is the chrome's quiet size, the eyebrow's and the footer's,
	// before the card's scale (and MetaMax). titleSize is the title's.
	metaSize   = 9.5
	eyebrowGap = 5
	titleSize  = 22
	titleGap   = 7
	footerGap  = 6
)

// ImageMode is how a card's pictures are sized.
type ImageMode uint8

const (
	// ImageNatural leaves pictures to the renderer: source size, capped by
	// the content width and the media band. It is the zero value.
	ImageNatural ImageMode = iota
	// ImageFit is the shared card rule: a picture takes min(its source
	// width, the content width) and centres in a media box capped by a
	// share of MaxHeight, so two cards' pictures follow one rule.
	ImageFit
	// ImageBox fits a picture inside a fixed BoxWidth by BoxHeight box.
	ImageBox
)

// ImagePolicy is a card's picture rule.
type ImagePolicy struct {
	Mode ImageMode
	// MaxHeightShare caps a picture's box at this share of the card's
	// MaxHeight. Zero leaves only the media band's cap.
	MaxHeightShare float32
	// BoxWidth and BoxHeight are the fixed box ImageBox fits into.
	BoxWidth, BoxHeight float32
	// Radius clips the picture's corners.
	Radius float32
}

var (
	// CardImages is the rule every card shares: fit the content width,
	// never upscale, cap the box at 40% of the card's height, round the
	// corners.
	CardImages = ImagePolicy{Mode: ImageFit, MaxHeightShare: 0.4, Radius: 6}
)

// Surface is a card's paper. The zero value draws no chrome, for a card the
// host already wrapped (the hover popover, a backlink excerpt).
type Surface struct {
	Paper  bool
	Radius float32
}

// GridSurface is the collection card's paper.
var GridSurface = Surface{Paper: true, Radius: 14}

// Align is where a scroll target lands in the viewport.
type Align uint8

const (
	AlignTop Align = iota
	AlignCenter
	AlignBottom
)

// ScrollTarget asks the card to show a passage: a top-level block, or a rect
// in the content's own coordinates (Block -1). The host clears it once the
// card has reported the move.
type ScrollTarget struct {
	Block int
	Rect  ui.Rect
	Align Align
}

// Scroll is a card's viewport behaviour.
type Scroll struct {
	// Enabled lets the wheel scroll the content and shows the scrollbar on
	// hover. Disabled, the card clips (or measures) instead, as the grid's
	// picture of a note does.
	Enabled bool
	// Offset is where the viewport shows its content. The card applies it
	// and reports user moves back through Scrolled.
	Offset float32
	// Scrollbar shows the overlay bar while the pointer is over the card.
	Scrollbar bool
	// EdgeFade is the height of the paper fade drawn where content is
	// clipped at the viewport's top or bottom. Zero draws none.
	EdgeFade float32
	// To asks for a passage to be brought into view.
	To *ScrollTarget
	// State is the host's scroll state, which keeps the offset between
	// frames. A scrollable card needs one to report its moves.
	State *ui.ScrollState
}

// MarkKind is what a mark means, which picks its default tone.
type MarkKind uint8

const (
	MarkMatch MarkKind = iota + 1
	MarkSource
	MarkProgress
	MarkCursor
	MarkSelection
)

// Mark tints a passage of the note.
type Mark struct {
	Block int
	// Start and End are rune offsets into the block's own text.
	Start, End int
	Kind       MarkKind
	Tone       ui.Color
	Label      string
}

// Selection is a read-only selection the card paints.
type Selection struct {
	Block      int
	Start, End int
}

// Placeholder is what a card shows instead of a note that is not ready.
type Placeholder struct {
	// Loading is shown while the note is being read.
	Loading string
	// Empty is shown when the note has nothing to preview.
	Empty string
	// Error is shown when the note could not be read.
	Error string
}

func (p Placeholder) text() (string, bool) {
	switch {
	case p.Error != "":
		return p.Error, true
	case p.Loading != "":
		return p.Loading, true
	case p.Empty != "":
		return p.Empty, true
	}
	return "", false
}

// ActionKind is what a card asks its host to do.
type ActionKind uint8

const (
	// Scrolled reports a viewport move: Offset, Max and Progress.
	Scrolled ActionKind = iota + 1
	// Visible reports the top-level blocks the viewport shows and how far
	// through the note it is.
	Visible
	// NextMark and PrevMark ask the host to move its current mark.
	NextMark
	PrevMark
	// PageDown and PageUp report a page move the card made.
	PageDown
	PageUp
	// Escape reports the card's dismiss key.
	Escape
)

// Action is a typed message from a card to its host.
type Action struct {
	Kind     ActionKind
	Offset   float32
	Max      float32
	Progress float32
	Blocks   []int
}

// Geometry keeps what a card measured between frames. The host owns it; the
// card binds into it and reads it, so a card's rects and a block's place are
// available a frame after they are drawn.
type Geometry struct {
	Card, Viewport, Content, Body ui.Handle
	FadeTop, FadeBottom           ui.Handle
	Blocks                        []ui.Handle

	// applied is the offset the card last applied or reported, and
	// lastOffset the Scroll.Offset the host last asked for, so a pointer
	// move is told apart from an offset the host asked for.
	applied       float32
	appliedSet    bool
	lastOffset    float32
	lastOffsetSet bool
}

// Layout is where a card's parts landed in the last frame.
type Layout struct {
	Card       ui.Rect
	Viewport   ui.Rect
	Content    ui.Rect
	Body       ui.Rect
	Blocks     []ui.Rect
	FadeTop    ui.Rect
	FadeBottom ui.Rect
	// ContentHeight is the whole content's height, clipped or not.
	ContentHeight float32
	Offset        float32
	Max           float32
	Progress      float32
	Scrolls       bool
}

// ViewModel is one card.
type ViewModel struct {
	// Eyebrow is the quiet meta line above the title; Title is the fallback
	// title for a note that does not open with its own H1.
	Eyebrow, Title string
	// Body is the note. Markdown is the renderer's environment (BaseDir,
	// ResolveImage, caches); the card owns the layout options.
	Body     *markdownui.Doc
	Markdown markdownui.Options
	// Footer is drawn under the body when set.
	Footer string

	Dark  bool
	Scale float32
	// FontSize pins the note's body size, in DIPs, so a preview can
	// continue the page's own type scale instead of a card's miniature.
	// A set size takes precedence over Scale; zero takes the card's
	// width-derived scale.
	FontSize float32
	// TitleMax and MetaMax cap the card's chrome type, in DIPs: the title,
	// and the eyebrow, footer and meta line. The note itself keeps the
	// body size it was asked for. A cap only ever lowers a size and never
	// raises it, so a card whose body is small keeps its own proportions;
	// zero means no cap, which is the grid's width-derived miniature.
	TitleMax float32
	MetaMax  float32
	// Width is the card's outer width. The content width is what is left
	// after both paddings.
	Width float32
	// Height pins the card's outer height; AspectRatio sizes it when Height
	// is zero; neither sizes it to its content.
	Height      float32
	AspectRatio float32
	// MaxHeight is the tallest the content viewport may be. The estimate
	// stops there and an image is capped by a share of it.
	MaxHeight float32

	Density Density
	Images  ImagePolicy
	Surface Surface
	// CardPadding and ContentPadding default to the paper card's 5 and 18;
	// a bare card lays out with none unless it sets them.
	CardPadding    float32
	ContentPadding float32

	Scroll    Scroll
	Marks     []Mark
	Selection *Selection
	State     Placeholder

	// Focused makes the card a keyboard target for its page and mark keys.
	Focused bool
	// Label is the card's accessible name; Title is used when empty.
	Label string

	// OnClick opens the note; OnDismiss closes a floating card.
	OnClick   func()
	OnDismiss func()
	// OnExpand asks the host to open the note in its own pane. Nil draws
	// no affordance.
	OnExpand func()
	// ExpandLabel is the affordance's accessible name.
	ExpandLabel string
	// OnImagePreview makes pictures clickable; nil leaves clicks to the host.
	OnImagePreview func(path string)

	// Dispatch receives the card's actions; it may be nil.
	Dispatch func(Action)
	// Measure receives the card's last measured layout; it may be nil.
	Measure func(Layout)
	// Geometry keeps the card's handles between frames; it may be nil.
	Geometry *Geometry
}

func (m ViewModel) scale() float32 {
	if m.Scale > 0 {
		return m.Scale
	}
	return 1
}

// pads returns the card padding and the reading padding. A paper card has
// the shared defaults; a bare one has none unless it says otherwise.
func (m ViewModel) pads() (card, content float32) {
	card, content = m.CardPadding, m.ContentPadding
	if m.Surface.Paper {
		if card <= 0 {
			card = DefaultCardPadding
		}
		if content <= 0 {
			content = DefaultContentPadding
		}
	}
	return card, content
}

// Inset is how far a card's content viewport sits inside its edge: the card
// padding, plus the paper's hairline when the surface draws one.
func Inset(surface Surface) float32 {
	pad, _ := ViewModel{Surface: surface}.pads()
	if surface.Paper {
		return pad + paperInset
	}
	return pad
}

// viewportInset is Inset for this card: the padding, the paper hairline and
// any explicit padding the host set on a bare card.
func (m ViewModel) viewportInset() float32 {
	if m.Surface.Paper {
		return Inset(m.Surface)
	}
	card, _ := m.pads()
	return card
}

// contentWidth is the width the text may use: the card, less the viewport's
// inset and the reading padding on both sides.
func (m ViewModel) contentWidth() float32 {
	if m.Width <= 0 {
		return 0
	}
	_, content := m.pads()
	return max(m.Width-2*(m.viewportInset()+content), 1)
}

// imageCap is the tallest an image's box may be.
func (m ViewModel) imageCap() float32 {
	if m.Images.MaxHeightShare <= 0 || m.MaxHeight <= 0 {
		return 0
	}
	return m.MaxHeight * m.Images.MaxHeightShare
}

func (m ViewModel) density() Density {
	d := m.Density
	if d.LineHeight <= 0 {
		d.LineHeight = DefaultDensity.LineHeight
	}
	if d.ParagraphGap <= 0 {
		d.ParagraphGap = DefaultDensity.ParagraphGap
	}
	return d
}

// metrics builds the preview model the estimate and the drawing share.
func (m ViewModel) metrics(height float32) markdownui.PreviewMetrics {
	metrics := markdownui.PreviewMetricsFor(m.contentWidth(), height, m.scale())
	if m.FontSize > 0 {
		// A host that knows the page's type asks for its size, not the
		// width-derived miniature: the preview continues the document.
		metrics.Scale = m.FontSize / markdownui.PreviewBodySize
	}
	d := m.density()
	metrics.BodyLineHeight = d.LineHeight
	metrics.ParagraphGap = d.ParagraphGap
	metrics.ImageMaxHeight = m.imageCap()
	return metrics
}

// BodySize is the body text size the card draws, in DIPs. A test or a host
// can hold it against the document's own size.
func (m ViewModel) BodySize() float32 {
	return m.metrics(0).BodySize()
}

// TitleSize is the title's text size the card draws, in DIPs, after TitleMax.
func (m ViewModel) TitleSize() float32 {
	return m.titleDIP(m.metrics(0))
}

// MetaSize is the eyebrow's and the footer's text size, in DIPs, after
// MetaMax.
func (m ViewModel) MetaSize() float32 {
	return m.metaDIP(m.metrics(0))
}

// titleDIP and metaDIP are the chrome sizes at a metrics scale. A cap is an
// upper bound only: a small preview keeps the proportion its scale gives it
// rather than being forced up to a larger card's chrome.
func (m ViewModel) titleDIP(metrics markdownui.PreviewMetrics) float32 {
	return capSize(titleSize*metrics.Scale, m.TitleMax)
}

func (m ViewModel) metaDIP(metrics markdownui.PreviewMetrics) float32 {
	return capSize(metaSize*metrics.Scale, m.MetaMax)
}

func capSize(size, limit float32) float32 {
	if limit > 0 && size > limit {
		return limit
	}
	return size
}

// HasLeadingH1 reports whether the note opens with its own top-level heading,
// which then becomes the card's title.
func HasLeadingH1(doc *markdownui.Doc) bool {
	if doc == nil || len(doc.Blocks) == 0 {
		return false
	}
	first := doc.Blocks[0]
	return first.Kind == markdownui.Heading && first.Level == 1
}

// chromeHeight is the room the eyebrow, the title and the footer take above
// and below the note's blocks. It is the same rule Render draws.
func chromeHeight(m ViewModel, metrics markdownui.PreviewMetrics) float32 {
	h := float32(0)
	if m.Eyebrow != "" {
		h += m.metaDIP(metrics)*1.2 + eyebrowGap
	}
	if !HasLeadingH1(m.Body) && m.Title != "" {
		size := m.titleDIP(metrics)
		lines := markdownui.EstimateLines(m.Title, size, metrics.ContentWidth)
		h += float32(lines)*size*1.3 + titleGap
	}
	if m.Footer != "" {
		h += footerGap + m.metaDIP(metrics)*1.2
	}
	return h
}

// viewportMax is the tallest the content viewport may be, zero unbounded.
func (m ViewModel) viewportMax() float32 {
	if m.MaxHeight > 0 {
		return m.MaxHeight
	}
	if m.Height > 0 {
		card, _ := m.pads()
		return max(m.Height-2*card, 0)
	}
	return 0
}

// EstimateHeight is the outer height the card needs: both paddings, its
// chrome and its blocks, stopped at MaxHeight. A scrollable card is pinned
// by Height or MaxHeight, so its estimate is that room.
func EstimateHeight(m ViewModel) float32 {
	_, content := m.pads()
	outerPads := 2 * (m.viewportInset() + content)
	viewportMax := m.viewportMax()
	if m.Scroll.Enabled {
		if m.Height > 0 {
			return m.Height
		}
		if viewportMax > 0 {
			return 2*m.viewportInset() + viewportMax
		}
		return outerPads
	}
	limit := float32(0)
	if viewportMax > 0 {
		limit = max(viewportMax-2*content, 0)
	}
	metrics := m.metrics(0)
	h := chromeHeight(m, metrics)
	if text, ok := m.State.text(); ok {
		h += float32(markdownui.EstimateLines(text, metrics.BodySize(), metrics.ContentWidth)) * metrics.BodySize() * metrics.Leading()
		return outerPads + clampTo(h, limit)
	}
	if limit > 0 && h >= limit {
		return 2*m.viewportInset() + viewportMax
	}
	h += markdownui.EstimateBlocks(m.Body, metrics, max(limit-h, 0))
	return outerPads + clampTo(h, limit)
}

func clampTo(v, limit float32) float32 {
	if limit > 0 && v > limit {
		return limit
	}
	return v
}
