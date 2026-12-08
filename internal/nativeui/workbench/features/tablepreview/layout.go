package tablepreview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/preview"
)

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

func (f Font) ui(weight int) ui.Font {
	return ui.Font{Family: f.Family, Size: f.Size, Weight: weight, LineHeight: f.LineHeight}
}

// spanFont is the font of one inline span: bold reaches the editor's inline
// weight, italic asks the shaper for an italic (or synthetic oblique) face,
// code takes the editor's mono family at 0.875 em, and math takes the
// editor's Georgia fallback.
func (f Font) spanFont(weight int, style inlineStyle) ui.Font {
	font := f.ui(weight)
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
	layer   *preview.TextLayer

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

func newTableLayout(snapshot Snapshot, font Font) *tableLayout {
	font = font.normalized()
	lay := &tableLayout{font: font}
	rows, cols := len(snapshot.Cells), snapshot.Columns()
	lay.colX = []float32{0}
	lay.rowY = []float32{0}
	lay.layer = &preview.TextLayer{Separator: "\t"}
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
				lay.layer.Runs = append(lay.layer.Runs, preview.Run{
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
	w, _ := ui.ShapeRichText([]ui.Span{{Text: text}}, font, 0).Size()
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
func layoutCell(paragraphs [][]inlineSpan, m *measurer, weight int, innerWidth, lineHeight float32, align ui.Align) ([]cellLine, float32) {
	parts := m.wrap(paragraphs, weight, innerWidth)
	lines := make([]cellLine, len(parts))
	for i, part := range parts {
		visible := visibleSpans(part)
		draw := spanText(visible)
		w := min(m.spansWidth(visible, weight), innerWidth)
		x := float32(0)
		switch align {
		case ui.Center:
			x = (innerWidth - w) / 2
		case ui.End:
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

func alignmentAt(values []tablemodel.Alignment, col int) ui.Align {
	if col >= len(values) {
		return ui.Start
	}
	switch values[col] {
	case tablemodel.AlignmentCenter:
		return ui.Center
	case tablemodel.AlignmentRight:
		return ui.End
	default:
		return ui.Start
	}
}
