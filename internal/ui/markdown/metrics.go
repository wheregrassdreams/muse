package markdown

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PreviewMetrics is the one sizing model a note drawn as a preview respects:
// every block — body text, tables, images, display math and Mermaid
// diagrams — takes its width cap and its type scale from here, so a card's
// blocks cannot disagree about how big the card is.
//
// The host derives it from the width and height it can give the preview and
// hands it to Options.Preview. A zero ContentWidth falls back to a
// conservative card width; a zero Height means the preview is unbounded, as
// a preview that sizes itself is.
type PreviewMetrics struct {
	// ContentWidth is the box no block may exceed, in DIPs.
	ContentWidth float32
	// Height is the room the preview has for its content, in DIPs.
	Height float32
	// Scale is the typographic scale: 1 at PreviewReferenceWidth, smaller in
	// a narrower preview and larger in a wider one, bounded so a card never
	// turns into a page of its own.
	Scale float32
	// BodyLineHeight and ParagraphGap are the preview's density, as
	// multiples of the body size, so a card can tighten its leading without
	// moving the editor. Zero means the editor's 1.7 and 0.6.
	BodyLineHeight float32
	ParagraphGap   float32
	// ImageMaxHeight caps a standalone image's box, in DIPs, so a card can
	// keep a picture to a share of its own height. Zero leaves only the
	// media band's cap. The estimate and the drawing both use it.
	ImageMaxHeight float32
	// Headings, when set, replaces the page's heading ratios ({2.5, 1.7,
	// 1.35, ...}) with a card's own: a heading in a preview is part of the
	// note, not the page's masthead. Nil keeps the page's, which the grid's
	// miniature draws.
	Headings *[6]float32
	// MathRatio, when set, sizes a display formula as this multiple of the
	// body instead of the page's 18 DIP reference, so a card's maths follows
	// its ramp. MathDraw is then the factor the rasterised formula is painted
	// at (zero keeps the page's 1.4).
	MathRatio, MathDraw float32
	// CodeNoWrap says a fence is drawn as one row per source line, scrolling
	// sideways (Options.CodeNoWrap). The estimate then must not count a long
	// line as the rows it would wrap into, or the card reserves slack above a
	// fence it never fills.
	CodeNoWrap bool
}

// CardMathRatio and CardMathDraw are a card's display formula rule: the
// formula is typeset at 1.4x the body and painted at its own size, so it
// stands a little proud of the text instead of the page's 18 DIP headline.
const (
	CardMathRatio = 1.4
	CardMathDraw  = 1
	// CardMathBand is the room a card's display block takes, as a multiple of
	// the body's line pitch: enough for the formula, not a page's breather.
	CardMathBand = 1.45
)

// CardHeadings is the heading scale a preview card with the page's body uses:
// at a 14.4 DIP body an H1 is 25.9 and an H2 20.9 DIP, so a card's headings
// follow its body instead of the page's billboard ratios.
var CardHeadings = &[6]float32{1.8, 1.45, 1.25, 1.12, 1.03, 1}

// Leading is body text's line height as a multiple of its size.
func (m PreviewMetrics) Leading() float32 {
	if m.BodyLineHeight > 0 {
		return m.BodyLineHeight
	}
	return defBodyLineHeight
}

// BlockGap is the room between blocks as a multiple of the body size.
func (m PreviewMetrics) BlockGap() float32 {
	if m.ParagraphGap > 0 {
		return m.ParagraphGap
	}
	return defParagraphGap
}

const (
	// PreviewReferenceWidth is the content width at which Scale is 1. A
	// card's content box is narrower than its card (the padding is not
	// content), so the reference is a content width, not a card width.
	PreviewReferenceWidth = 180
	// PreviewMinScale and PreviewMaxScale bound the type scale: below the
	// smallest a line still reads as text, above it a card stops looking
	// like a sheet seen from above.
	PreviewMinScale = 0.62
	PreviewMaxScale = 1.05
	// PreviewFallbackWidth is the content width assumed while a host has not
	// measured one, as the first frame of an unmeasured masonry column. It
	// is the narrow side of the range cards have, so a block that size is
	// safe in any of them.
	PreviewFallbackWidth = 160
	// PreviewUnboundedScale is the type scale for a preview whose width is
	// not known yet: the miniature a card used before it knew its column.
	PreviewUnboundedScale = 0.8
	// PreviewBodySize is the body text size at Scale 1, in DIPs.
	PreviewBodySize = 10

	// The share of the content width a media band may take, and the band
	// type sizes. A band is the block's box: the media is fitted inside it
	// and centered, which is what lets the card's height estimate and the
	// drawn block agree instead of guessing at an intrinsic image size.
	previewImageBandRatio   = 0.78
	previewDiagramBandRatio = 0.78
	previewMathBandRatio    = 3.4
	// previewMediaMinHeight is the smallest a media block is worth drawing:
	// below it the block is skipped deliberately, not cropped.
	previewMediaMinHeight = 16
)

// PreviewMetricsFor derives the preview model from the content width and
// height a host can give a note. base multiplies the type scale for a host
// that wants the same proportions at a smaller type size (a backlink excerpt
// beside a list, for instance); zero means 1.
func PreviewMetricsFor(contentWidth, height, base float32) PreviewMetrics {
	if base <= 0 {
		base = 1
	}
	m := PreviewMetrics{ContentWidth: contentWidth, Height: max(height, 0)}
	if contentWidth > 0 {
		m.Scale = clampFloat(contentWidth/PreviewReferenceWidth, PreviewMinScale, PreviewMaxScale) * base
	} else {
		m.ContentWidth = PreviewFallbackWidth
		m.Scale = PreviewUnboundedScale * base
	}
	return m
}

// BodySize is the body text size, in DIPs.
func (m PreviewMetrics) BodySize() float32 { return PreviewBodySize * m.Scale }

// HeadingSize is the size a heading at level takes in the preview: the
// preview's own ratios when it has them, else the page's.
func (m PreviewMetrics) HeadingSize(level int, body float32) float32 {
	if m.Headings == nil {
		return HeadingSize(level, body)
	}
	return body * m.Headings[min(max(level, 1), 6)-1]
}

// MathSize is the type size display math is typeset at, in DIPs. A preview
// with its own math ratio follows its body; the page keeps the 18 DIP
// reference (1.8x a 10 DIP body) the editor's formulas have.
func (m PreviewMetrics) MathSize() float32 {
	if m.MathRatio > 0 {
		return m.BodySize() * m.MathRatio
	}
	return 18 * m.Scale
}

// MathBand is the box a display formula may occupy. It is derived only from
// the type scale, so the card's height estimate and the drawn block agree. A
// card gives it 1.45 line pitches; a page keeps its generous 3.4x box.
func (m PreviewMetrics) MathBand() float32 {
	if m.MathRatio > 0 {
		return max(CardMathBand*m.BodySize()*m.Leading(), 20)
	}
	return max(previewMathBandRatio*m.MathSize(), 20)
}

// ImageBand is the box a standalone image may occupy. The image is fitted
// inside it, preserving its aspect ratio.
func (m PreviewMetrics) ImageBand() float32 { return max(m.ContentWidth*previewImageBandRatio, 32) }

// ImageBox is the media block an image is drawn in when it has a policy:
// the media band, capped by the preview's own image height. The estimate and
// the drawing agree on this box, so a small picture centres in it instead of
// leaving the card's height unaccounted for.
func (m PreviewMetrics) ImageBox() float32 {
	box := m.ImageBand()
	if m.ImageMaxHeight > 0 {
		box = min(box, m.ImageMaxHeight)
	}
	return box
}

// DiagramBand is the tallest box a Mermaid diagram may occupy.
func (m PreviewMetrics) DiagramBand() float32 {
	return max(m.ContentWidth*previewDiagramBandRatio, 48)
}

// MinMedia is the smallest media box worth drawing.
func (m PreviewMetrics) MinMedia() float32 { return previewMediaMinHeight * m.Scale }

// tableSizing is the table typography derived from the body size. A preview
// table is always compact; the editor keeps its own, larger table.
type tableSizing struct {
	Font, PadX, PadY, MinRow, MinCol float32
	MaxLines                         int
}

func previewTableSizing(body float32) tableSizing {
	font := max(body*0.74, 5.8)
	padX := max(font*0.5, 2)
	padY := max(font*0.24, 1.5)
	return tableSizing{
		Font: font, PadX: padX, PadY: padY,
		MinRow: font * 2.2, MinCol: max(font*2.4, 2*padX+font*1.4),
		MaxLines: 4,
	}
}

// fitColumns assigns column widths that sum to avail. Natural widths come
// from the cells; when they overflow, the widest columns give up the most,
// but no column falls below minW unless the whole table is narrower than its
// floor, in which case the columns share the width equally.
func fitColumns(natural []float32, avail, minW float32) []float32 {
	n := len(natural)
	out := make([]float32, n)
	if n == 0 {
		return out
	}
	if avail <= 0 {
		copy(out, natural)
		return out
	}
	sum := float32(0)
	for _, w := range natural {
		sum += w
	}
	if sum <= avail {
		extra := avail - sum
		if sum <= 0 {
			for i := range out {
				out[i] = avail / float32(n)
			}
			return out
		}
		for i, w := range natural {
			out[i] = w + extra*w/sum
		}
		return out
	}
	if avail <= minW*float32(n) {
		for i := range out {
			out[i] = avail / float32(n)
		}
		return out
	}
	remaining := avail - minW*float32(n)
	weights := make([]float32, n)
	total := float32(0)
	for i, w := range natural {
		weights[i] = max(w-minW, 0)
		total += weights[i]
	}
	for i := range out {
		if total > 0 {
			out[i] = minW + remaining*weights[i]/total
		} else {
			out[i] = minW + remaining/float32(n)
		}
	}
	// Make the columns sum exactly, so a hairline cannot cross the content
	// box at the right edge.
	sum = 0
	for _, w := range out {
		sum += w
	}
	out[n-1] += avail - sum
	if out[n-1] < 1 {
		out[n-1] = 1
	}
	return out
}

// tableColumnCount is the widest row's column count.
func tableColumnCount(b Block) int {
	cols := 0
	for _, row := range b.Rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	return cols
}

// EstimateBlocks returns the height the document's blocks need in a preview
// with metrics m, in DIPs, excluding any host chrome above them. When limit
// is positive the walk stops once that much height is exceeded, so a long
// note costs its opening, not its whole source.
func EstimateBlocks(doc *Doc, m PreviewMetrics, limit float32) float32 {
	if doc == nil || len(doc.Blocks) == 0 {
		return 0
	}
	body := m.BodySize()
	gap := body * m.BlockGap()
	h := float32(0)
	for i, b := range doc.Blocks {
		if i > 0 {
			h += gap
		}
		if b.Kind == Heading && i > 0 {
			// A heading adds the section space the block column leaves
			// above it, except the first block and the block right under
			// a heading (View's own rule).
			prev := doc.Blocks[i-1]
			if prev.Kind != Heading || prev.Level == 1 {
				h += max(HeadingTopMargin(b.Level, body)-gap, 0)
			}
		}
		h += estimateBlock(b, m, 0)
		if limit > 0 && h >= limit {
			return h
		}
	}
	return h
}

// PlanPreview returns the height left above each top-level block when the
// preview has Height minus chrome room. A block that draws media caps itself
// to the value at its index, so a media block near the preview's foot is
// scaled down or skipped deliberately instead of being cropped by the card.
// The slice is empty for an unbounded preview.
func PlanPreview(doc *Doc, m PreviewMetrics, chrome float32) []float32 {
	if doc == nil || m.Height <= 0 || len(doc.Blocks) == 0 {
		return nil
	}
	budgets := make([]float32, len(doc.Blocks))
	remaining := m.Height - chrome
	body := m.BodySize()
	gap := body * m.BlockGap()
	for i, b := range doc.Blocks {
		if i > 0 {
			remaining -= gap
		}
		budgets[i] = max(remaining, 0)
		remaining -= estimateBlock(b, m, 0)
	}
	return budgets
}

func estimateBlock(b Block, m PreviewMetrics, depth int) float32 {
	body := m.BodySize()
	width := m.ContentWidth
	switch b.Kind {
	case Heading:
		size := m.HeadingSize(b.Level, body)
		return float32(estimateLines(textWidth(b.Inlines, size), width)) *
			size * HeadingLineHeight(b.Level)
	case Paragraph:
		return float32(estimateLines(textWidth(b.Inlines, body), width)) * body * m.Leading()
	case Code:
		if strings.EqualFold(strings.TrimSpace(b.Lang), "mermaid") {
			if d, ok := diagramFromCode(b.Text); ok {
				return diagramHeight(d, m)
			}
		}
		font := body * 0.875
		if m.CodeNoWrap {
			// An unwrapped fence never wraps a line: view.go lays one row
			// per source line and pads the panel by the mono size on each
			// side, so that is what the block takes.
			return float32(fenceRows(b.Text))*font*1.6 + 2*font
		}
		lines := 0
		text := strings.TrimRight(b.Text, "\n")
		if text == "" {
			lines = 1
		}
		for _, line := range strings.Split(text, "\n") {
			lines += estimateLines(textWidthString(line, font, true), width)
		}
		// The wrapped branch keeps its historical padding term: existing
		// estimates are pinned, and its rows are counted as they always were.
		return float32(lines)*font*1.6 + 2*font*0.875
	case Quote:
		h := float32(0)
		for i, child := range b.Children {
			if i > 0 {
				h += 6
			}
			h += estimateBlock(child, m, depth+1)
		}
		return h
	case List:
		h := float32(0)
		for i, item := range b.Items {
			if i > 0 {
				h += body * 0.2
			}
			lead := float32(0)
			if len(item.Inlines) > 0 {
				lead = float32(estimateLines(textWidth(item.Inlines, body), width-body*2.7)) * body * m.Leading()
			}
			child := float32(0)
			for j, nested := range item.Children {
				if j > 0 {
					child += body * 0.2
				}
				child += estimateBlock(nested, m, depth+1)
			}
			h += lead
			if child > 0 {
				if lead > 0 {
					h += body * 0.2
				}
				h += child
			}
		}
		return h
	case Rule:
		return 2
	case HTML:
		text := strings.TrimSpace(stripHTMLTags(b.Text))
		if text == "" {
			return 0
		}
		return float32(estimateLines(textWidthString(text, body, false), width)) * body * m.Leading()
	case Table:
		return estimateTableHeight(b, m)
	case Image:
		return m.ImageBox()
	case Math:
		return m.MathBand()
	}
	return 0
}

func estimateTableHeight(b Block, m PreviewMetrics) float32 {
	cols := tableColumnCount(b)
	if cols == 0 {
		return 0
	}
	ts := previewTableSizing(m.BodySize())
	avail := m.ContentWidth - 2
	natural := make([]float32, cols)
	for _, row := range b.Rows {
		for ci := 0; ci < cols; ci++ {
			if ci >= len(row) {
				continue
			}
			w := textWidth(row[ci], ts.Font) + 2*ts.PadX + 1
			natural[ci] = max(natural[ci], w)
		}
	}
	widths := fitColumns(natural, avail, ts.MinCol)
	h := float32(2) // the outer border
	for _, row := range b.Rows {
		lines := 1
		for ci := 0; ci < cols; ci++ {
			if ci >= len(row) {
				continue
			}
			cellWidth := max(widths[ci]-2*ts.PadX, 1)
			// A table cell wraps more eagerly than a paragraph: the column
			// has to hold its border and its ellipsis too, and the measured
			// face is a little wider than the rune model. The margin keeps
			// the card from being a line short of its table.
			n := estimateLines(textWidth(row[ci], ts.Font), cellWidth*0.9)
			lines = max(lines, min(n, ts.MaxLines))
		}
		h += max(float32(lines)*ts.Font*1.6, ts.MinRow-2*ts.PadY) + 2*ts.PadY + 1
	}
	return h
}

// diagramHeight is the box height renderDiagram draws a diagram in, for the
// metrics. Both use this function, so the estimate and the block agree.
func diagramHeight(d Diagram, m PreviewMetrics) float32 {
	nw, nh := d.Width(), d.Height(d.Width())
	if nw <= 0 || nh <= 0 {
		return 0
	}
	scale := m.Scale
	if scale <= 0 {
		scale = 1
	}
	fit := min(1, m.ContentWidth/(nw*scale), m.DiagramBand()/(nh*scale))
	if fit <= 0 {
		return 0
	}
	return nh * scale * fit
}

// fenceRows is how many rows an unwrapped fence draws: one per source line,
// and one for an empty fence, which the renderer draws as a single space.
func fenceRows(text string) int {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return 1
	}
	return strings.Count(text, "\n") + 1
}

// estimateLines is how many wrapped lines text of width w takes in width.
// It adds a little room for the shaping a rune-width estimate cannot see.
func estimateLines(w, width float32) int {
	if w <= 0 {
		return 1
	}
	if width <= 0 {
		return 1
	}
	n := int(math.Ceil(float64(w / (width * 0.98))))
	return max(n, 1)
}

// EstimateLines returns how many lines plain text takes at size in width,
// for a host estimating chrome the block model does not own.
func EstimateLines(text string, size, width float32) int {
	return estimateLines(textWidthString(text, size, false), width)
}

// textWidth estimates the width of styled spans at size. It is deliberately
// cheap: the card height is laid out for every note in the vault, where
// shaping every paragraph with the real font would cost more than a frame.
func textWidth(spans []Span, size float32) float32 {
	w := float32(0)
	for _, sp := range spans {
		font := size
		if sp.Code {
			font *= 0.9
		}
		w += textWidthString(sp.Text, font, sp.Code)
	}
	return w
}

func textWidthString(text string, size float32, mono bool) float32 {
	w := float32(0)
	for i := 0; i < len(text); {
		// ASCII is the common case and the masonry walks every note of a
		// vault: a byte switch keeps that walk off the Unicode tables.
		if b := text[i]; b < utf8.RuneSelf {
			w += asciiEm(b, mono)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(text[i:])
		w += runeEm(r, mono)
		i += n
	}
	// A rune table sees glyph advances, not the tracking a real face adds;
	// 5% closes most of the gap without making every paragraph one line too
	// tall.
	return w * size * 1.05
}

func asciiEm(b byte, mono bool) float32 {
	switch b {
	case '\n':
		return 0
	case '\t':
		return 2
	case ' ':
		return 0.28
	}
	if mono {
		return 0.6
	}
	switch {
	case strings.IndexByte("iljtfrI.,:;'|!", b) >= 0:
		return 0.33
	case strings.IndexByte("mwMW@", b) >= 0:
		return 0.86
	case b >= 'A' && b <= 'Z':
		return 0.63
	case b >= '0' && b <= '9':
		return 0.56
	}
	return 0.52
}

// runeEm is a rune's advance in ems: close enough to a text face to estimate
// a paragraph, and exact for the tabular scripts where a line's height is
// decided by how many characters fit.
func runeEm(r rune, mono bool) float32 {
	switch {
	case r == '\n':
		return 0
	case r == '\t':
		return 2
	case r == ' ':
		return 0.28
	case unicode.Is(unicode.Han, r), unicode.Is(unicode.Hiragana, r),
		unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hangul, r),
		unicode.Is(unicode.Yi, r):
		return 1
	}
	if mono {
		return 0.6
	}
	switch {
	case strings.ContainsRune("iljtfrI.,:;'|!", r):
		return 0.33
	case strings.ContainsRune("mwMW@", r):
		return 0.86
	case r >= 'A' && r <= 'Z':
		return 0.63
	case r >= '0' && r <= '9':
		return 0.56
	case r < 0x80:
		return 0.52
	}
	return 0.58
}

// stripHTMLTags leaves the text of a small HTML block, which is all the
// height estimate needs.
func stripHTMLTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			b.WriteByte(' ')
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// BlockBox is where the height model puts one top-level block.
type BlockBox struct {
	// Top is the block's top, in DIPs from the block column's top.
	Top float32
	// Height is the room the block's own content takes.
	Height float32
}

// EstimateBlockBoxes returns where the estimate model puts every top-level
// block, gaps and heading margins included. A host uses it to ask for a
// passage before it has measured the drawn blocks, and to report what a
// viewport shows; the drawn blocks settle the exact places a frame later.
func EstimateBlockBoxes(doc *Doc, m PreviewMetrics) []BlockBox {
	if doc == nil || len(doc.Blocks) == 0 {
		return nil
	}
	out := make([]BlockBox, len(doc.Blocks))
	body := m.BodySize()
	gap := body * m.BlockGap()
	top := float32(0)
	for i, b := range doc.Blocks {
		if i > 0 {
			top += gap
			prev := doc.Blocks[i-1]
			if b.Kind == Heading && (prev.Kind != Heading || prev.Level == 1) {
				top += max(HeadingTopMargin(b.Level, body)-gap, 0)
			}
		}
		h := estimateBlock(b, m, 0)
		out[i] = BlockBox{Top: top, Height: h}
		top += h
	}
	return out
}
