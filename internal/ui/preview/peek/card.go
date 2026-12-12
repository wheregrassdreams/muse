// Package previewcard renders the one note-preview card the collection grid,
// the wiki-link hover and the backlink excerpts share. It owns the card's two
// layers — a small card padding around a clipping content viewport, and the
// reading padding inside it — so the scrollbar and the scroll edge sit in the
// card's own gutter on every surface. It is a pure renderer: the host owns
// the scroll position, the geometry it is measured with, and every action.
package peek

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/image/imagebitmap"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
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
	// DefaultContentPadding is the reading padding inside the viewport at
	// the widest card, on both axes. A narrower card spends less: see
	// ContentPaddingFor.
	DefaultContentPadding = 18
	// minContentPadding is the least reading padding a small card keeps, so
	// the text never touches the card's gutter.
	minContentPadding = 10
	// contentPadRatio is the share of the card's width the reading padding
	// may take before it is capped at the page-like maximum.
	contentPadRatio = 0.07

	// paperInset is the hairline theme.DressCard draws inside a card's
	// edge: the content viewport starts after it as well as the padding.
	paperInset   = 1
	bodyFontSize = 10
	contentPad   = 0.01
	// metaSize is the width-derived miniature's quiet size, the eyebrow's
	// and the footer's; titleSize is its title's. They only build the grid
	// card's ramp, never a host's chrome.
	metaSize   = 9.5
	eyebrowGap = 5
	titleSize  = 22
	titleGap   = 7
	footerGap  = 6
	// fadeBarBand is the strip at the viewport's right edge the edge fades
	// leave to the scrollbar. The bar is 6 DIP wide and painted 3 DIP inside
	// the card's edge, after the fades; a fade over that band would wash the
	// thumb's ends into the paper.
	fadeBarBand = 8
)

// TypeRamp is a card's own type scale, named rather than multiplied. A card
// that shows a note at page size is not a big card: deriving its chrome from
// one factor makes every adjustment cascade into the others.
type TypeRamp struct {
	Body, Title, Meta, Footer float32 // DIP
}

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
	// Lift gives the card the page card's pose: it rests on the page step of
	// the shadow ladder (theme.DressPageCard), and when the pointer is over
	// it the card rises (LiftScale, LiftRise) into the floating stack
	// (theme.DressCard) the window cards wear; a held press squeezes it by
	// PressDepth instead of washing the paper. A card without OnClick has
	// nothing to press, so it never lifts.
	Lift bool
}

// GridSurface is the collection card's paper. Its corner is the app's card
// radius, the same value the window card and the picker panel carry — a card
// here is one more card of the family, not a rounder sheet.
var GridSurface = Surface{Paper: true, Radius: theme.CardRadius, Lift: true}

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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Scroll is a card's viewport behaviour.
type Scroll struct {
	// Enabled lets the wheel scroll the content. Disabled, the card clips (or
	// measures) instead, as the grid's picture of a note does.
	Enabled bool
	// Offset is where the viewport shows its content. The card applies it
	// and reports user moves back through Scrolled.
	Offset float32
	// Scrollbar lets the card draw the overlay bar in its gutter, as the
	// link preview does. The bar is shown by Indicator, never by hover.
	Scrollbar bool
	// Indicator is the host's scroll-only bar state, shared across the
	// frames the card is rebuilt in. A nil Indicator draws no bar.
	Indicator *scrollbar.Indicator
	// EdgeFade is the height of the paper fade drawn where content is
	// clipped at the viewport's top or bottom. Zero draws none.
	EdgeFade float32
	// To asks for a passage to be brought into view.
	To *ScrollTarget
	// State is the host's scroll state, which keeps the offset between
	// frames. A scrollable card needs one to report its moves.
	State *ui.ScrollState
	// Floating says the card sits over the page, as a hover preview's does,
	// rather than in the page's flow. A floating card owns the wheel
	// wherever the pointer is on it, padding included, and even when it has
	// nothing to scroll: the page behind it never moves. A card in the flow
	// owns the wheel only when it has content to scroll; with nothing to
	// scroll, a wheel over it is the page's (§24k).
	Floating bool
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
	Tone       style.Color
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

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Geometry keeps what a card measured between frames. The host owns it; the
// card binds into it and reads it, so a card's rects and a block's place are
// available a frame after they are drawn.
type Geometry struct {
	Card, Viewport, Content, Body ui.Handle
	// Expand is the open-in-a-pane glyph inside the affordance's button.
	Expand ui.Handle
	Blocks []ui.Handle
	// CodeScrolls keeps one horizontal scroll state per unwrapped fence, keyed
	// by the fence's source offset, so a code block keeps its place between
	// frames and fades the edge it is cut on.
	CodeScrolls map[int]*ui.ScrollState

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
	// Expand is the affordance's glyph, zero when it is not drawn.
	Expand ui.Rect
	// ContentHeight is the whole content's height, clipped or not.
	ContentHeight float32
	Offset        float32
	Max           float32
	Progress      float32
	Scrolls       bool
}

// ViewModel is one card.
type ViewModel struct {
	// SectionLabel is the quiet meta line above the title; Title is the fallback
	// title for a note that does not open with its own H1.
	SectionLabel, Title string
	// Body is the note. Markdown is the renderer's environment (BaseDir,
	// ResolveImage, caches); the card owns the layout options.
	Body     *markdownui.Doc
	Markdown markdownui.Options
	// Footer is drawn under the body when set.
	Footer string

	Dark  bool
	Scale float32
	// TypeRamp names the card's four type sizes. A set Body makes the card
	// draw at that ramp, chrome included; zero keeps the width-derived
	// miniature the grid card is built on, so a host that hands over a
	// note at page size (the hover popover) says so once, in Body.
	TypeRamp TypeRamp
	// Width is the card's outer width. The content width is what is left
	// after both paddings.
	Width float32
	// DecodeWidth, when set, is the device-pixel width this card's pictures
	// decode for, whatever its live Width is. A card family whose Width
	// changes with a reflow (the overview's cards between 186 and 209 DIP)
	// pins it to the widest content box the family can draw, so the block a
	// column reflow produces never changes the decoder's key. Zero keeps the
	// live content width, the right answer for a card that is alone on a
	// page. It is a canonical width (imagebitmap.TargetWidth), never narrower
	// than any box the card draws, so drawing never upscales.
	DecodeWidth int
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
	// CardPadding is the window padding: the gutter between the card's edge
	// and its content viewport, where the scrollbar and the scroll edge sit.
	// It is not a reading margin: widening it would move the scrollbar.
	CardPadding float32
	// ContentPaddingX and ContentPaddingY are the reading padding inside the
	// viewport, split so a card can breathe at its sides without changing
	// its vertical rhythm. They exist apart from CardPadding because the
	// scrollbar's place follows the window padding, never this one. A paper
	// card defaults both to ContentPaddingFor(width); a bare card has none
	// unless it sets them.
	ContentPaddingX float32
	ContentPaddingY float32

	Scroll    Scroll
	Marks     []Mark
	Selection *Selection
	State     Placeholder

	// Preparing says the host is still reading or parsing the note. The
	// card then draws its text as a skeleton of rounded lines rather than
	// the note's body, so a preview's first frames already hold the shape
	// they are about to fill.
	Preparing bool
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
	// CodeNoWrap draws a fence's lines unwrapped and scrolls them sideways,
	// with the shared fade on the side more code continues. It is the card's
	// half of the preview's code-wrap preference.
	CodeNoWrap bool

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

// ContentPaddingFor is the reading padding a card of this width affords. A
// small card cannot spend a page's margins: 7% of its width, kept between the
// small card's minimum and the page-like maximum (185 -> 13, 300 -> 18).
func ContentPaddingFor(width float32) float32 {
	if width <= 0 {
		return DefaultContentPadding
	}
	return min(max(contentPadRatio*width, minContentPadding), DefaultContentPadding)
}

// pads returns the card padding and the reading padding on each axis. A paper
// card has the shared defaults and a reading padding that follows its width;
// a bare one has none unless it says otherwise, so a host that wraps the card
// itself keeps its own margins. The estimate and the drawing read this one
// rule.
func (m ViewModel) pads() (card, padX, padY float32) {
	card, padX, padY = m.CardPadding, m.ContentPaddingX, m.ContentPaddingY
	if m.Surface.Paper {
		if card <= 0 {
			card = DefaultCardPadding
		}
		reading := ContentPaddingFor(m.Width)
		if padX <= 0 {
			padX = reading
		}
		if padY <= 0 {
			padY = reading
		}
	}
	return card, padX, padY
}

// Inset is how far a card's content viewport sits inside its edge: the card
// padding, plus the paper's hairline when the surface draws one.
func Inset(surface Surface) float32 {
	pad, _, _ := ViewModel{Surface: surface}.pads()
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
	card, _, _ := m.pads()
	return card
}

// preparing reports whether the note's body is still on its way: the host
// said so, or it is showing the loading placeholder without a parsed note.
// Either way the card draws its text skeleton instead of status words.
func (m ViewModel) preparing() bool {
	if m.Preparing {
		return true
	}
	return m.Body == nil && m.State.Loading != "" && m.State.Error == ""
}

// imageTargetWidth is the device-pixel width a preview's pictures are decoded
// for: the content box at the display's scale, never upscaled by the decoder.
// A card family that pins DecodeWidth keeps one key across its reflows. Zero
// leaves the source resolution (the card does not fit pictures).
func (m ViewModel) imageTargetWidth() int {
	if m.Images.Mode == ImageNatural {
		return 0
	}
	if m.DecodeWidth > 0 {
		return m.DecodeWidth
	}
	if w := m.contentWidth(); w > 0 {
		return imagebitmap.TargetWidth(w)
	}
	return 0
}

// contentWidth is the width the text may use: the card, less the viewport's
// inset and the reading padding on both sides.
func (m ViewModel) contentWidth() float32 {
	if m.Width <= 0 {
		return 0
	}
	_, padX, _ := m.pads()
	return contentWidthFor(m.Width, m.viewportInset(), padX)
}

// ContentWidthAt is the content width a card of outerWidth draws with surface,
// on the card's own padding rule. A host that decodes one picture size for a
// whole card family asks for the family's widest card, so the width a reflow
// lands on never asks the decoder for different pixels.
func ContentWidthAt(outerWidth float32, surface Surface) float32 {
	if outerWidth <= 0 {
		return 0
	}
	m := ViewModel{Width: outerWidth, Surface: surface}
	_, padX, _ := m.pads()
	return contentWidthFor(outerWidth, m.viewportInset(), padX)
}

// contentWidthFor is the content box inside a card: its outer width less the
// viewport inset and the reading padding on both sides, at least one pixel so
// a hairline of room still lays text out.
func contentWidthFor(width, inset, padX float32) float32 {
	return max(width-2*(inset+padX), 1)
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

// metrics builds the preview model the estimate and the drawing share. The
// renderer still sizes every block from one body scale; the ramp names the
// body, and the scale is only how the renderer spells it.
func (m ViewModel) metrics(height float32) markdownui.PreviewMetrics {
	metrics := markdownui.PreviewMetricsFor(m.contentWidth(), height, m.scale())
	if m.TypeRamp.Body > 0 {
		metrics.Scale = m.TypeRamp.Body / markdownui.PreviewBodySize
		// A card that shows a page at page size also takes the card's
		// heading ratios, so an H1 on it is not a masthead over its body.
		metrics.Headings = markdownui.CardHeadings
		// The card's display formula follows the same ramp rather than the
		// page's 18 DIP reference.
		metrics.MathRatio = markdownui.CardMathRatio
		metrics.MathDraw = markdownui.CardMathDraw
	}
	d := m.density()
	metrics.BodyLineHeight = d.LineHeight
	metrics.ParagraphGap = d.ParagraphGap
	metrics.ImageMaxHeight = m.imageCap()
	// The estimate follows the fence layout the card draws: bodyOptions
	// hands CodeNoWrap to the renderer, so the metrics must carry the same
	// rule or a code card would reserve rows the fence does not draw.
	metrics.CodeNoWrap = m.CodeNoWrap
	return metrics
}

// ramp is the card's type scale: the host's if it named one, else the grid's
// miniature, computed once from the width. A ramp that names only a body
// keeps the card's own chrome proportions, so a host that knows the page's
// size does not have to restate the title and the meta.
func (m ViewModel) ramp(metrics markdownui.PreviewMetrics) TypeRamp {
	r := m.TypeRamp
	if r.Body > 0 {
		if r.Title <= 0 {
			r.Title = min(r.Body*1.4, 24)
		}
		if r.Meta <= 0 {
			r.Meta = r.Body * 0.72
		}
		if r.Footer <= 0 {
			r.Footer = r.Meta
		}
		return r
	}
	s := metrics.Scale
	return TypeRamp{Body: bodyFontSize * s, Title: titleSize * s, Meta: metaSize * s, Footer: metaSize * s}
}

// BodySize is the body text size the card draws, in DIPs. A test or a host
// can hold it against the document's own size.
func (m ViewModel) BodySize() float32 {
	return m.ramp(m.metrics(0)).Body
}

// TitleSize is the title's text size the card draws, in DIPs.
func (m ViewModel) TitleSize() float32 {
	return m.ramp(m.metrics(0)).Title
}

// MetaSize is the eyebrow's text size, in DIPs.
func (m ViewModel) MetaSize() float32 {
	return m.ramp(m.metrics(0)).Meta
}

// FooterSize is the footer's text size, in DIPs.
func (m ViewModel) FooterSize() float32 {
	return m.ramp(m.metrics(0)).Footer
}

// MathSize is the size a display formula is typeset at, in DIPs.
func (m ViewModel) MathSize() float32 { return m.metrics(0).MathSize() }

// HeadingSize is the size the note's heading at level is drawn at, in DIPs.
func (m ViewModel) HeadingSize(level int) float32 {
	metrics := m.metrics(0)
	return metrics.HeadingSize(level, m.ramp(metrics).Body)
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
// and below the note's blocks. It reads the same ramp Render draws, so the
// estimate and the card cannot disagree about the chrome.
func chromeHeight(m ViewModel, metrics markdownui.PreviewMetrics) float32 {
	r := m.ramp(metrics)
	h := float32(0)
	if m.SectionLabel != "" {
		h += r.Meta*1.2 + eyebrowGap
	}
	if !HasLeadingH1(m.Body) && m.Title != "" {
		lines := markdownui.EstimateLines(m.Title, r.Title, metrics.ContentWidth)
		h += float32(lines)*r.Title*1.3 + titleGap
	}
	if m.Footer != "" {
		h += footerGap + r.Footer*1.2
	}
	return h
}

// viewportMax is the tallest the content viewport may be, zero unbounded.
func (m ViewModel) viewportMax() float32 {
	if m.MaxHeight > 0 {
		return m.MaxHeight
	}
	if m.Height > 0 {
		card, _, _ := m.pads()
		return max(m.Height-2*card, 0)
	}
	return 0
}

// EstimateHeight is the outer height the card needs: both paddings, its
// chrome and its blocks, stopped at MaxHeight. A scrollable card is pinned
// by Height or MaxHeight, so its estimate is that room.
func EstimateHeight(m ViewModel) float32 {
	_, _, padY := m.pads()
	outerPads := 2 * (m.viewportInset() + padY)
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
		limit = max(viewportMax-2*padY, 0)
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
