package picker

import (
	"time"

	"github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// The shell's frame, in DIP. docs/picker-preview-design.md §尺寸 is the
// source of the widths; docs/picker-family.md §共同解剖 is the source of the
// row and tile ranks. Every value that the design doc listed as a missing
// token is named here, and the doc records what this implementation settled
// on (including the values that changed).
const (
	// WidthWithPreview is the card with a preview column: list 400 +
	// hairline 1 + preview 320 + the two sides' padding, rounded to the
	// design's 760.
	WidthWithPreview float32 = 760
	// Width is the card without a preview column: the search pane's 686,
	// unchanged, so the family keeps one no-preview width.
	Width float32 = 686
	// PreviewWidth is the preview column. It is one step under the property
	// pane's 340 and fits two lines of a quote.
	PreviewWidth float32 = 320
	// NarrowWindow is where the preview column stops fitting: a window
	// narrower than 720 drops it and the rows carry the context instead.
	NarrowWindow float32 = 720

	// DefaultHeight is the card's height when Frame.Height is zero. It is
	// the backlinks popup's own 480, kept so the rebuilt surface does not
	// change size while its columns change shape.
	DefaultHeight float32 = 480

	// PanelRadius is the card's corner (theme.CardRadius).
	PanelRadius float32 = theme.CardRadius
	// PanelBorder is the card's hairline (theme.CardBorderWidth).
	PanelBorder float32 = theme.CardBorderWidth
	// PanelPadding is the list's inner padding. The row's radius is
	// concentric with the card's over it (see RowRadius below).
	PanelPadding float32 = 6

	// HeaderHeight is the eyebrow band: the window's own 44, so the picker's
	// first row reads as the same band as the surfaces behind it.
	HeaderHeight float32 = theme.ChromeBand
	// HeaderPadding is the band's horizontal inset.
	HeaderPadding float32 = 12
	// CloseSize and CloseRadius are the close control in the band.
	CloseSize   float32 = 28
	CloseRadius float32 = 7
	// CloseIcon is the close glyph's edge.
	CloseIcon float32 = 16

	// SectionHeight is the eyebrow row above a group of candidates.
	SectionHeight float32 = 28
	// SectionGap is the air between two groups.
	SectionGap float32 = 8
	// SectionLabelSize and SectionLabelWeight are the group eyebrow's rank.
	SectionLabelSize   float32 = 10.5
	SectionLabelWeight int     = 650

	// RowHeight is a candidate row: the family's 40, which is also the
	// small member's row, not the search pane's two-line 56.
	RowHeight float32 = 40
	// RowPadX is a row's horizontal inset.
	RowPadX float32 = 8
	// IndicatorSize and IndicatorRadius are the leading tile: the family's
	// 24 / r6, the same rank as a block action.
	IndicatorSize   float32 = 24
	IndicatorRadius float32 = 6
	// IndicatorGap is the explicit gap between the tile and the text
	// column, so the text starts at RowPadX + IndicatorSize + IndicatorGap.
	IndicatorGap float32 = 8
	// IconSize is the mark inside the tile.
	IconSize float32 = 14

	// TitleSize and TitleWeight are a row's primary label.
	TitleSize   float32 = 13
	TitleWeight int     = 500
	// CaptionSize is a row's secondary line and the section count.
	CaptionSize float32 = 11
	// CountWeight is the trailing count's weight.
	CountWeight int = 400

	// FooterHeight is the keycap row. The keycap is 20, with 6 above and
	// below: 32, one step over the small member's 28 and under the search
	// pane's 40.
	FooterHeight float32 = 32
	// FooterPadding is the keycap row's horizontal inset, on the header's
	// line so the band and the hints share one left edge.
	FooterPadding float32 = 12
	// HintSize and HintGap are a footer hint's label and the space between
	// its keycaps and its verb.
	HintSize float32 = 10.5
	HintGap  float32 = 8

	// ActionRowHeight is the preview's action row: 44 DIP above a hairline,
	// the family's action-row rank.
	ActionRowHeight float32 = 44
	// ActionHeight, ActionRadius and ActionPadX are the text action itself.
	ActionHeight float32 = 28
	ActionRadius float32 = 6
	ActionPadX   float32 = 8
	// ActionSize is the action's word, one step under a row's title.
	ActionSize   float32 = 13
	ActionWeight int     = 500

	// PreviewPadding is the preview column's inner inset.
	PreviewPadding float32 = 12
	// PreviewTitleSize and PreviewTitleWeight are the document name at the
	// top of the column (13 / 600, the design's 文档名).
	PreviewTitleSize   float32 = 13
	PreviewTitleWeight int     = 600
	// PreviewCaptionSize is the type/path line under it.
	PreviewCaptionSize float32 = 11
	// PreviewTitleGap is the air between the title pair and the quote.
	PreviewTitleGap float32 = 10

	// QuoteSize and QuoteLineHeight are the quote block's body: the note's
	// own 13 DIP at a 1.55 line, which keeps six context lines readable
	// inside the column.
	QuoteSize       float32 = 13
	QuoteLineHeight float32 = 1.55
	// QuoteRadius and QuotePadX shape the wash around the matched words.
	// The fill itself is theme.RowSelected, never the accent.
	QuoteRadius float32 = 3
	QuotePadX   float32 = 2

	// Hairline is the column divider and every rule inside the card.
	Hairline float32 = 1

	// Debounce is how long the shared selection rests before the preview
	// follows it. Arrows held down therefore paint one preview, not one per
	// key repeat.
	Debounce = 60 * time.Millisecond

	// ShadowOffsetY, ShadowBlur and ShadowSpread are the floating panel's
	// lift (the picker family's shadow ladder). The alpha differs by
	// appearance because the same black is weaker on paper.
	ShadowOffsetY    float32 = 10
	ShadowBlur       float32 = 28
	ShadowSpread     float32 = -5
	ShadowAlphaDark  float32 = 0.40
	ShadowAlphaLight float32 = 0.12
)

// RowRadius is the selected row's corner, concentric with the card's corner
// over the panel's padding: theme.ConcentricRadius, not a second independent
// number.
var RowRadius = theme.ConcentricRadius(PanelRadius, PanelPadding)

// Layout is the card's width and whether the preview column fits.
type Layout struct {
	Width   float32
	Preview bool
	// PreviewWidth is zero when Preview is false.
	PreviewWidth float32
}

// windowInset is the room a floating surface keeps from the window's edge:
// the window's own optical correction plus the canvas inset.
func windowInset() float32 { return theme.FrameInsets().EdgeInset() + 4 }

// Geometry resolves the card for a window of windowWidth DIPs. A surface
// that has a preview asks for one; the shell drops it below NarrowWindow, and
// clamps the card to the window's inset when the window is narrower still.
// The card never grows to fill a wide window: it is a floating surface, not a
// pane.
func Geometry(windowWidth float32, wantsPreview bool) Layout {
	layout := Layout{Width: Width}
	if wantsPreview && windowWidth >= NarrowWindow {
		layout = Layout{Width: WidthWithPreview, Preview: true, PreviewWidth: PreviewWidth}
	}
	if windowWidth > 0 {
		if limit := windowWidth - 2*windowInset(); limit > 0 && layout.Width > limit {
			layout.Width = limit
		}
	}
	return layout
}

// PreviewContentWidth is the preview column's text box: the column less its
// two insets.
func PreviewContentWidth() float32 { return PreviewWidth - 2*PreviewPadding }
