package render

import (
	"fmt"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	coordinates "github.com/wheregrassdreams/tarn/editor/core/text/coordinates"
	"github.com/wheregrassdreams/tarn/typography"
	"sort"
)

// HeadingStyle is a neutral typography recipe, shared with the Markdown views.
type HeadingStyle = typography.HeadingStyle

func StyleHeading(level int, body float32) HeadingStyle {
	return typography.Style(level, body)
}

func HeadingSize(level int, body float32) float32 { return StyleHeading(level, body).Size }

func HeadingWeight(level int) int { return StyleHeading(level, 16).Weight }

func HeadingLineHeight(level int) float32 { return StyleHeading(level, 16).LineHeight }

func HeadingTopMargin(level int, body float32) float32 {
	return StyleHeading(level, body).TopMargin
}

// VerticalBounds is the laid-out vertical extent of a block in document
// coordinates.
type VerticalBounds struct {
	Y float32
	H float32
}

// VisibleRange returns the half-open index range of ordered vertical blocks
// that intersects [top, bottom]. The callback lets the host provide cached or
// virtualized positions without exposing its block model to render.
func VisibleRange(count int, boundsAt func(int) VerticalBounds, top, bottom float32) (start, end int) {
	if count <= 0 || boundsAt == nil || bottom < top {
		return 0, 0
	}
	start = sort.Search(count, func(i int) bool {
		b := boundsAt(i)
		return b.Y+b.H >= top
	})
	end = sort.Search(count, func(i int) bool {
		return boundsAt(i).Y > bottom
	})
	if start > end {
		return end, end
	}
	return start, end
}

// The container paint shared by the editor's blocks: the radius of a code,
// math or HTML block's panel, and a table's own edge and border width. They
// are presentation constants, so the scroller's clip and the container's
// paint cannot drift apart.
const (
	PanelRadius float32 = 6
	TableRadius float32 = 4
	TableBorder float32 = 1
)

// ContentClip is the box a block's scrolling content is clipped to, and the
// radius of that clip.
//
// A block's container paints its own background, border and radius, and the
// scroller never clips that paint: the content is what moves, not the slot.
// So the content is clipped inside a box inset by the container's border, and
// its corners follow the container's radius less that border, as CSS clips
// the scrolling content of a rounded box. A border of zero leaves the box as
// it is; a border wider than the box leaves nothing to clip.
func ContentClip(box ui.Rect, radius, border float32) (ui.Rect, float32) {
	border = max(border, 0)
	w := box.W - 2*border
	h := box.H - 2*border
	if w <= 0 || h <= 0 {
		return ui.Rect{}, 0
	}
	return ui.Rect{X: box.X + border, Y: box.Y + border, W: w, H: h}, max(radius-border, 0)
}

// RenderSnapshot is the host's synchronous, read-only visible view for one editor
// revision. Blocks and overlays are borrowed through Build/Paint; Renderer
// never stores them.
type RenderSnapshot struct {
	Revision uint64
	Viewport ui.Rect
	Style    Style
	Behind   []Overlay
	Blocks   []Block
	InFront  []Overlay
}

// Renderer composes borrowed host facts into a detached frame. It has no
// mutable state and does not retain the snapshot or resource capabilities.
type Renderer struct{}

// Build forms the visible presentation frame from the editor host's typed
// block projection. Resources are borrowed by Paint and never retained.
func (Renderer) Build(snapshot RenderSnapshot, _ Resources) Frame {
	return Frame{
		Revision: snapshot.Revision,
		Viewport: snapshot.Viewport,
		Style:    snapshot.Style,
		Behind:   snapshot.Behind,
		Blocks:   snapshot.Blocks,
		InFront:  snapshot.InFront,
	}
}

type calloutCard struct {
	id                 int
	x, top, bottom     float32
	right, fontSize    float32
	title              string
	alert              AlertKind
	headerSourceReveal bool
}

// ProjectCallouts groups visible callout lines by parser-owned identity and
// projects each group into one immutable card block. Source parsing and the
// decision to reveal a header remain with the host.
func ProjectCallouts(lines []CalloutLine, viewportTop, viewportBottom float32) []Block {
	byID := make(map[int]int, len(lines))
	cards := make([]calloutCard, 0, len(lines))
	for _, line := range lines {
		index, ok := byID[line.ID]
		if !ok {
			index = len(cards)
			byID[line.ID] = index
			cards = append(cards, calloutCard{
				id: line.ID, x: line.X, top: line.Y - line.FontSize*.45,
				bottom: line.Y + line.Height, right: line.Right, fontSize: line.FontSize,
				title: line.Title, alert: line.Alert,
				headerSourceReveal: line.HeaderSourceRevealed,
			})
			continue
		}
		card := &cards[index]
		card.bottom = line.Y + line.Height
		card.headerSourceReveal = card.headerSourceReveal || line.HeaderSourceRevealed
	}
	blocks := make([]Block, 0, len(cards))
	for _, card := range cards {
		if card.bottom < viewportTop || card.top > viewportBottom {
			continue
		}
		title := card.title
		if card.headerSourceReveal {
			title = ""
		}
		blocks = append(blocks, Block{
			Kind:   CalloutBlock,
			Bounds: ui.Rect{X: card.x, Y: card.top, W: card.right - card.x, H: card.bottom - card.top + card.fontSize*.6},
			Title:  title,
			Alert:  card.alert,
		})
	}
	return blocks
}

const (
	CodeLineBudgetBytes  = 4 << 10
	CodeBlockBudgetBytes = 16 << 10
)

// CodeLine is a source-backed code line. End is exclusive and ByteLength
// counts the line's content bytes, excluding any line break.
type CodeLine struct {
	Start      int
	End        int
	ByteLength int
}

// CodeRange is a half-open source interval selected for shaping.
type CodeRange struct {
	Start int
	End   int
}

// CodeWindowResult is a compact immutable value containing at most two source
// intervals. It avoids exposing a mutable slice across the render boundary.
type CodeWindowResult struct {
	first, second CodeRange
	count         int
	compact       bool
}

func (w CodeWindowResult) RangeCount() int { return w.count }

func (w CodeWindowResult) RangeAt(index int) (CodeRange, bool) {
	switch index {
	case 0:
		if w.count > 0 {
			return w.first, true
		}
	case 1:
		if w.count > 1 {
			return w.second, true
		}
	}
	return CodeRange{}, false
}

func (w CodeWindowResult) Compact() bool { return w.compact }

// CodeWindow chooses the source intervals to shape for a code block. A
// compact block is centered on a caret inside the block; without an in-block
// caret it retains equal budgets from both ends.
func CodeWindow(start, end, caret, maxBytes int) CodeWindowResult {
	if end <= start || maxBytes <= 0 || end-start <= maxBytes {
		return CodeWindowResult{first: CodeRange{Start: start, End: end}, count: 1}
	}
	half := maxBytes / 2
	if caret >= start && caret <= end {
		windowStart := max(start, caret-half)
		windowEnd := min(end, windowStart+maxBytes)
		windowStart = max(start, windowEnd-maxBytes)
		return CodeWindowResult{first: CodeRange{Start: windowStart, End: windowEnd}, count: 1, compact: true}
	}
	return CodeWindowResult{
		first:  CodeRange{Start: start, End: start + half},
		second: CodeRange{Start: end - half, End: end},
		count:  2, compact: true,
	}
}

// CodeLineInRanges reports whether a source line overlaps one of the shaping
// intervals. Empty lines are included when their source position is inside an
// interval, matching the editor's previous preview behavior.
func CodeLineInRanges(line CodeLine, window CodeWindowResult) bool {
	for i := 0; i < window.count; i++ {
		r, _ := window.RangeAt(i)
		if line.Start < r.End && line.End > r.Start ||
			line.ByteLength == 0 && line.Start >= r.Start && line.Start < r.End {
			return true
		}
	}
	return false
}

// CodeOmittedLabel formats the source-byte count represented by an omitted
// code interval.
func CodeOmittedLabel(byteCount int) string {
	return fmt.Sprintf("… %d source bytes omitted …", byteCount)
}

// SourceTokenKind is a small host-neutral syntax category. A parser or
// language adapter converts its token kinds to this presentation vocabulary.
type SourceTokenKind uint8

const (
	TokenText SourceTokenKind = iota
	TokenKeyword
	TokenType
	TokenFunction
	TokenVariable
	TokenNumber
	TokenString
	TokenEscape
	TokenComment
	TokenOperator
	TokenPunctuation
)

// SourceToken is a byte range and neutral syntax category, detached from any
// parser's syntax tree or token type.
type SourceToken struct {
	Start, End int
	Kind       SourceTokenKind
}

// SourceTokenSpan resolves a neutral token to the active MyGo palette.
func SourceTokenSpan(base ui.Span, kind SourceTokenKind, palette *uieditor.Theme) ui.Span {
	if palette == nil {
		return base
	}
	token := mygoTokenKind(kind)
	span := base
	attrs := []mygostyle.Attr{base.Style}
	if color := palette.TokenColor(token); color.A != 0 {
		attrs = append(attrs, mygostyle.TextColor(color))
	}
	style := palette.Tokens[token]
	attrs = append(attrs, mygostyle.Italic(style.Italic))
	if style.Bold {
		attrs = append(attrs, mygostyle.FontWeight(700))
	}
	span.Style = mygostyle.Of(attrs...)
	return span
}

// SourceTokenRun is a styled byte range within one code/source line.
type SourceTokenRun struct {
	Start, End int
	Style      ui.Span
}

// ProjectSourceTokens clips and orders parser-independent syntax token
// ranges, filling gaps with the base span.
func ProjectSourceTokens(textLength int, tokens []SourceToken, base ui.Span, palette *uieditor.Theme) []SourceTokenRun {
	if textLength <= 0 {
		return nil
	}
	runs := make([]SourceTokenRun, 0, len(tokens)*2+1)
	at := 0
	for _, token := range tokens {
		start, end := max(0, token.Start), min(textLength, token.End)
		if end <= start || start < at {
			continue
		}
		if start > at {
			runs = append(runs, SourceTokenRun{Start: at, End: start, Style: base})
		}
		runs = append(runs, SourceTokenRun{Start: start, End: end, Style: SourceTokenSpan(base, token.Kind, palette)})
		at = end
	}
	if at < textLength {
		runs = append(runs, SourceTokenRun{Start: at, End: textLength, Style: base})
	}
	return runs
}

func mygoTokenKind(kind SourceTokenKind) uieditor.TokenKind {
	switch kind {
	case TokenKeyword:
		return uieditor.TokenKeyword
	case TokenType:
		return uieditor.TokenType
	case TokenFunction:
		return uieditor.TokenFunction
	case TokenVariable:
		return uieditor.TokenVariable
	case TokenNumber:
		return uieditor.TokenNumber
	case TokenString:
		return uieditor.TokenString
	case TokenEscape:
		return uieditor.TokenEscape
	case TokenComment:
		return uieditor.TokenComment
	case TokenOperator:
		return uieditor.TokenOperator
	case TokenPunctuation:
		return uieditor.TokenPunctuation
	default:
		return uieditor.TokenText
	}
}

// MappingKind describes how one rendered piece relates to source positions.
type MappingKind uint8

const (
	MappingText MappingKind = iota
	MappingAtom
	MappingDecoration
)

// MappedPiece is a read-only value view of one display piece. Text is the
// displayed text for MappingText; other kinds map their range atomically.
type MappedPiece struct {
	Kind                     MappingKind
	SourceStart, SourceEnd   int
	DisplayStart, DisplayEnd int
	Text                     string
}

// PieceMapper exposes only position mapping metadata, not the editor's
// source model or mutable display builder.
type PieceMapper interface {
	MappedPieceCount() int
	MappedPieceAt(index int) MappedPiece
}

// displayProjection adapts the renderer's compact piece representation to the
// shared feature mapping policy without copying the piece list.
type displayProjection struct{ mapper PieceMapper }

func (p displayProjection) PieceCount() int {
	if p.mapper == nil {
		return 0
	}
	return p.mapper.MappedPieceCount()
}

func (p displayProjection) PieceAt(index int) coordinates.Piece {
	piece := p.mapper.MappedPieceAt(index)
	kind := coordinates.ProjectionText
	switch piece.Kind {
	case MappingAtom:
		kind = coordinates.ProjectionAtom
	case MappingDecoration:
		kind = coordinates.ProjectionDecoration
	}
	text := ""
	if piece.Kind == MappingText {
		text = piece.Text
	}
	return coordinates.Piece{
		Kind:       kind,
		Source:     coordinates.Offset{Start: piece.SourceStart, End: piece.SourceEnd},
		Visible:    coordinates.Offset{Start: piece.DisplayStart, End: piece.DisplayEnd},
		SourceText: text, VisibleText: text,
	}
}

func projectionOf(mapper PieceMapper) coordinates.Map {
	return coordinates.Map{Provider: displayProjection{mapper: mapper}}
}

// SourceToDisplay maps a source byte offset to UTF-16 display units. Text
// pieces preserve character mapping; object atoms expose their two edges;
// decorations are intentionally not source caret stops.
func SourceToDisplay(mapper PieceMapper, source int) (int, bool) {
	if mapper == nil {
		return 0, false
	}
	if mapper.MappedPieceCount() == 0 && source == 0 {
		return 0, true
	}
	return projectionOf(mapper).VisibleAt(source, coordinates.TowardStart)
}

// DisplayToSource maps UTF-16 display units to a source byte offset. When
// hidden syntax leaves multiple source candidates at one display edge, up
// chooses the smallest source offset and false chooses the largest. Offsets
// outside a non-empty display clamp to its nearest source edge.
func DisplayToSource(mapper PieceMapper, display int, up bool) int {
	if mapper == nil {
		return 0
	}
	count := mapper.MappedPieceCount()
	if source, ok := projectionOf(mapper).SourceAt(display, projectionBias(up)); ok {
		return source
	}
	if count > 0 {
		first, last := mapper.MappedPieceAt(0), mapper.MappedPieceAt(count-1)
		if display > last.DisplayEnd {
			return last.SourceEnd
		}
		return first.SourceStart
	}
	return 0
}

// CaretStops returns source offsets a caret may occupy, in source order.
func CaretStops(mapper PieceMapper) []int {
	return projectionOf(mapper).CaretStops()
}

func projectionBias(up bool) coordinates.Bias {
	if up {
		return coordinates.TowardStart
	}
	return coordinates.TowardEnd
}
