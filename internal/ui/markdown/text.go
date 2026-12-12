package markdown

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/wheregrassdreams/muse-editor/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	markdowncore "github.com/wheregrassdreams/tarn/markdown/render"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"github.com/wheregrassdreams/tarn/typography"
	"image/color"
	"strings"
	"unicode"
)

// adaptStateDiagram attaches the backend-neutral state graph to the native
// flowchart drawing/layout adapter.
func adaptStateDiagram(source string) (*mermaidGraph, bool) {
	model, ok := diagrams.ParseState(source, diagrams.StateOptions{StartLabel: i18n.DiagramStart(), EndLabel: i18n.DiagramEnd()})
	if !ok {
		return nil, false
	}
	return adaptStateModel(model), true
}

func adaptStateModel(model *diagrams.StateDiagram) *mermaidGraph {
	return adaptFlowchart(model.Flowchart())
}

// Package markdown adapts neutral Markdown models and media to the MyGo UI.

type (
	Doc       = markdowncore.Doc
	Kind      = markdowncore.Kind
	Span      = markdowncore.Span
	Cell      = markdowncore.Cell
	Item      = markdowncore.Item
	Block     = markdowncore.Block
	Align     = markdowncore.Align
	InlineRun = markdowncore.InlineRun
)

const (
	Paragraph = markdowncore.Paragraph
	Heading   = markdowncore.Heading
	Code      = markdowncore.Code
	Quote     = markdowncore.Quote
	List      = markdowncore.List
	Rule      = markdowncore.Rule
	HTML      = markdowncore.HTML
	Table     = markdowncore.Table
	Image     = markdowncore.Image
	Math      = markdowncore.Math

	AlignNone   = markdowncore.AlignNone
	AlignLeft   = markdowncore.AlignLeft
	AlignCenter = markdowncore.AlignCenter
	AlignRight  = markdowncore.AlignRight
)

func Parse(source string) *Doc          { return markdowncore.Parse(source) }
func TeXToUnicode(source string) string { return markdowncore.TeXToUnicode(source) }

// HeadingSize is the native heading scale, shared with the block editor.
func HeadingSize(level int, body float32) float32 {
	return typography.Style(level, body).Size
}

// HeadingWeight lets the page's H1 carry the title without a separate title UI.
func HeadingWeight(level int) int {
	return typography.Style(level, 16).Weight
}

func HeadingLineHeight(level int) float32 {
	return typography.Style(level, 16).LineHeight
}

func HeadingTextColor(dark bool) style.Color {
	return uiColor(theme.MarkdownColors(dark).Heading)
}

// BodyTextColor keeps document prose independent of the surrounding UI theme.
func BodyTextColor(dark bool) style.Color {
	return uiColor(theme.MarkdownColors(dark).Body)
}

// HeadingTopMargin is decorative space; source blank lines keep their own
// full line height in the editor and count toward this minimum section gap.
func HeadingTopMargin(level int, body float32) float32 {
	return typography.Style(level, body).TopMargin
}

// InlineCodeColors pair neutral ink with a quiet, neutral background.
func InlineCodeColors(dark bool) (background, ink style.Color) {
	return InlineCodeColorsFor(style.Color{}, dark)
}

// InlineCodeColorsFor keeps code visually separate from accent-colored links.
// accent is retained for callers that resolve all inline colors together.
func InlineCodeColorsFor(_ style.Color, dark bool) (background, ink style.Color) {
	colors := theme.MarkdownColors(dark)
	return uiColor(colors.InlineCodeBackground), uiColor(colors.InlineCodeText)
}

// MarkdownMarkerColor mutes revealed Markdown syntax without making it look
// disabled. Marker glyphs keep the body font and use a semibold weight.
func MarkdownMarkerColor(dark bool) style.Color {
	return uiColor(theme.MarkdownColors(dark).Marker)
}

// InlineLinkColor preserves the default red for callers without a context accent.
func InlineLinkColor(dark bool) style.Color { return InlineLinkColorFor(style.Color{}, dark) }

func InlineLinkColorFor(accent style.Color, dark bool) style.Color {
	return theme.From(accent, dark).Link
}

// CodePanelColor is the neutral background of fenced code.
func CodePanelColor(dark bool) style.Color {
	return uiColor(theme.MarkdownColors(dark).CodePanel)
}

// MarkdownRuleColor separates quotes and table cells without framing the page.
func MarkdownRuleColor(dark bool) style.Color {
	return uiColor(theme.MarkdownColors(dark).Rule)
}

// TableRuleColor gives an idle table a quieter grid than document separators.
func TableRuleColor(dark bool) style.Color {
	return uiColor(theme.MarkdownColors(dark).TableRule)
}

func TableControlColors(dark bool) (background, ink style.Color) {
	colors := theme.MarkdownColors(dark)
	return uiColor(colors.TableControlBackground), uiColor(colors.TableControlInk)
}

func uiColor(c color.RGBA) style.Color { return style.RGBA(c.R, c.G, c.B, float32(c.A)/255) }

// codePalette keeps static Markdown code blocks in the app's existing palette.
// Tokenization itself is shared with MyGo's editor language registry.
type codePalette struct {
	keyword  style.Color
	str      style.Color
	comment  style.Color
	number   style.Color
	function style.Color
	tag      style.Color
	attr     style.Color
}

func paletteFor(dark bool) codePalette {
	if dark {
		return codePalette{
			keyword:  style.Hex("#ff7b72"),
			str:      style.Hex("#a5d6ff"),
			comment:  style.Hex("#8b949e"),
			number:   style.Hex("#79c0ff"),
			function: style.Hex("#d2a8ff"),
			tag:      style.Hex("#7ee787"),
			attr:     style.Hex("#d2a8ff"),
		}
	}
	return codePalette{
		keyword:  style.Hex("#d73a49"),
		str:      style.Hex("#032f62"),
		comment:  style.Hex("#6a737d"),
		number:   style.Hex("#005cc5"),
		function: style.Hex("#6f42c1"),
		tag:      style.Hex("#22863a"),
		attr:     style.Hex("#6f42c1"),
	}
}

// CodeHighlighter carries tokenizer state across lines in one fenced block and
// reuses MyGo's token buffer. Each returned span owns only the line substring
// headers; the source bytes remain unchanged.
type CodeHighlighter struct {
	tokenizer mygoeditor.Tokenizer
	state     uint64
	tokens    []mygoeditor.Token
	palette   codePalette
	fallback  bool
}

// NewCodeHighlighter creates a highlighter for a Markdown fence language.
// JSX and TSX use the same markup presentation as before this adapter; other
// known language names resolve through MyGo's public language registry.
func NewCodeHighlighter(lang string, dark bool) *CodeHighlighter {
	name := strings.ToLower(strings.TrimSpace(lang))
	if name == "jsx" || name == "tsx" {
		name = "html"
	}
	var tokenizer mygoeditor.Tokenizer
	if language := mygoeditor.LanguageNamed(name); language != nil {
		tokenizer = language.Tokenizer
	}
	fallback := tokenizer == nil
	if fallback {
		// The legacy highlighter still colored strings, numbers, function calls,
		// comments, and the common literal words for unknown fence names. Use
		// MyGo's shared lexer for those tokens, but suppress language-specific
		// Go keywords so unknown names keep their generic appearance.
		if language := mygoeditor.LanguageNamed("go"); language != nil {
			tokenizer = language.Tokenizer
		}
	}
	return &CodeHighlighter{tokenizer: tokenizer, palette: paletteFor(dark), fallback: fallback}
}

// Line highlights one source line and returns spans whose concatenated text is
// byte-for-byte equal to line. Unknown languages keep the legacy generic token
// colors without applying Go-specific keyword colors.
func (h *CodeHighlighter) Line(line string) []ui.Span {
	if line == "" {
		return []ui.Span{{Text: " "}}
	}
	if h == nil || h.tokenizer == nil {
		return []ui.Span{{Text: line}}
	}
	h.tokens, h.state = h.tokenizer.Tokenize(line, h.state, h.tokens[:0])
	spans := make([]ui.Span, 0, len(h.tokens))
	start := 0
	for _, token := range h.tokens {
		end := min(max(token.End, start), len(line))
		if end == start {
			continue
		}
		text := line[start:end]
		spans = append(spans, ui.Span{Text: text, Style: style.TextColor(h.tokenColor(token.Kind, text))})
		start = end
	}
	if start < len(line) {
		spans = append(spans, ui.Span{Text: line[start:]})
	}
	if len(spans) == 0 {
		return []ui.Span{{Text: line}}
	}
	return spans
}

func (h *CodeHighlighter) tokenColor(kind mygoeditor.TokenKind, text string) style.Color {
	if h.fallback {
		switch kind {
		case mygoeditor.TokenFunction, mygoeditor.TokenNumber, mygoeditor.TokenString,
			mygoeditor.TokenEscape, mygoeditor.TokenComment:
			return h.colorForKind(kind)
		case mygoeditor.TokenKeyword, mygoeditor.TokenConstant, mygoeditor.TokenText, mygoeditor.TokenVariable:
			switch text {
			case "true", "false", "null", "nil":
				return h.palette.keyword
			}
		}
		return style.Color{}
	}
	return h.colorForKind(kind)
}

func (h *CodeHighlighter) colorForKind(kind mygoeditor.TokenKind) style.Color {
	switch kind {
	case mygoeditor.TokenKeyword, mygoeditor.TokenConstant:
		return h.palette.keyword
	case mygoeditor.TokenFunction:
		return h.palette.function
	case mygoeditor.TokenNumber:
		return h.palette.number
	case mygoeditor.TokenString, mygoeditor.TokenEscape:
		return h.palette.str
	case mygoeditor.TokenComment:
		return h.palette.comment
	case mygoeditor.TokenTag:
		return h.palette.tag
	case mygoeditor.TokenAttribute, mygoeditor.TokenProperty:
		return h.palette.attr
	default:
		return style.Color{}
	}
}

// HighlightLine is the stateless single-line convenience used by callers and
// tests. Code block rendering should keep a CodeHighlighter for its full block
// so multiline comments and strings retain tokenizer state.
func HighlightLine(line, lang string, dark bool) []ui.Span {
	return NewCodeHighlighter(lang, dark).Line(line)
}

type classGraph struct {
	model     *diagrams.ClassDiagram
	classes   []*classNode
	relations []classRel
}

type classNode struct {
	name    string
	members []string
	rect    ui.Rect
}

type classRel struct {
	from, to *classNode
	kind     string
	label    string
}

func adaptClass(source string) (*classGraph, bool) {
	model, ok := diagrams.ParseClass(source)
	if !ok {
		return nil, false
	}
	return adaptClassModel(model), true
}

func adaptClassModel(model *diagrams.ClassDiagram) *classGraph {
	graph := &classGraph{model: model, classes: make([]*classNode, len(model.Classes))}
	for i, class := range model.Classes {
		graph.classes[i] = &classNode{name: class.Name, members: append([]string(nil), class.Members...)}
	}
	for _, relation := range model.Relations {
		if relation.From < 0 || relation.From >= len(graph.classes) || relation.To < 0 || relation.To >= len(graph.classes) {
			continue
		}
		graph.relations = append(graph.relations, classRel{from: graph.classes[relation.From], to: graph.classes[relation.To], kind: relation.Kind, label: relation.Label})
	}
	return graph
}

func (g *classGraph) width() float32  { return g.model.Width() }
func (g *classGraph) height() float32 { return g.model.Height() }

func renderClass(g *classGraph, _ rstyle) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Height(g.height()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(g.height())).Draw(func(p *ui.Painter, r ui.Rect) { g.draw(p, r, t) })
}

func (g *classGraph) draw(p *ui.Painter, r ui.Rect, t *ui.Theme) {
	layout := g.model.Layout(r.W)
	for i, class := range g.classes {
		if i >= len(layout) {
			continue
		}
		box := layout[i].Rect
		class.rect = ui.Rect{X: r.X + box.X, Y: r.Y + box.Y, W: box.W, H: box.H}
	}
	for _, relation := range g.relations {
		drawClassRel(p, t, relation)
	}
	for _, class := range g.classes {
		box := class.rect
		p.Fill(box, t.Surface, 6)
		p.Border(box, t.Border, 1, 6)
		name := ui.Span{Text: class.name, Style: style.Of(style.FontSize(12.5), style.FontWeight(650), style.TextColor(t.Text))}
		// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
		nw, _ := p.MeasureText(box.W-16, name)
		p.RichText(box.X+(box.W-nw)/2, box.Y+7, box.W-16, name)
		if len(class.members) == 0 {
			continue
		}
		p.Line(box.X, box.Y+30, box.X+box.W, box.Y+30, 1, t.Border)
		y := box.Y + 35
		for _, member := range class.members {
			sp := ui.Span{Text: member, Style: style.Of(style.FontSize(10.5), style.TextColor(t.TextMuted))}
			p.RichText(box.X+9, y, box.W-18, sp)
			y += 17
		}
	}
}

func drawClassRel(p *ui.Painter, t *ui.Theme, rel classRel) {
	a, b := rel.from.rect, rel.to.rect
	x1, y1 := a.X+a.W/2, a.Y+a.H
	x2, y2 := b.X+b.W/2, b.Y
	// A child above its parent (cycle) is routed around the right side.
	if y2 < y1 {
		x1 = a.X + a.W
		y1 = a.Y + a.H/2
		x2 = b.X + b.W
		y2 = b.Y + b.H/2
		mid := maxF(x1, x2) + 26
		p.Line(x1, y1, mid, y1, 1.3, t.TextMuted)
		p.Line(mid, y1, mid, y2, 1.3, t.TextMuted)
		p.Line(mid, y2, x2, y2, 1.3, t.TextMuted)
		return
	}
	dashed := rel.kind == "depend" || rel.kind == "realize"
	if dashed {
		drawDashedLine(p, x1, y1, x2, y2, t.TextMuted)
	} else {
		p.Line(x1, y1, x2, y2, 1.3, t.TextMuted)
	}
	switch rel.kind {
	case "inherit", "realize":
		// Hollow triangle at the parent end.
		path := ui.Path{}
		path.MoveTo(x1, y1)
		path.LineTo(x1-6, y1+11)
		path.LineTo(x1+6, y1+11)
		path.Close()
		p.FillPath(&path, t.Background)
		p.StrokePath(&path, 1.2, t.TextMuted)
	case "compose", "aggregate":
		// Diamond at the owner end.
		path := ui.Path{}
		path.MoveTo(x1, y1)
		path.LineTo(x1-6, y1-11)
		path.LineTo(x1, y1-22)
		path.LineTo(x1+6, y1-11)
		path.Close()
		if rel.kind == "compose" {
			p.FillPath(&path, t.TextMuted)
		} else {
			p.FillPath(&path, t.Background)
			p.StrokePath(&path, 1.2, t.TextMuted)
		}
	default:
		p.Line(x2, y2, x2-5, y2+8, 1.2, t.TextMuted)
		p.Line(x2, y2, x2+5, y2+8, 1.2, t.TextMuted)
	}
	if rel.label != "" {
		sp := ui.Span{Text: rel.label, Style: style.Of(style.FontSize(10), style.TextColor(t.TextMuted))}
		// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
		tw, _ := p.MeasureText(0, sp)
		p.RichText((x1+x2)/2-tw/2, (y1+y2)/2-12, 0, sp)
	}
}

func drawDashedLine(p *ui.Painter, x1, y1, x2, y2 float32, c style.Color) {
	dx, dy := x2-x1, y2-y1
	length := float32(1)
	if dx != 0 || dy != 0 {
		length = float32(1)
	}
	// Simple dash walk, good enough for the mostly vertical class edges.
	steps := int((absF(dx) + absF(dy)) / 8)
	if steps < 1 {
		steps = 1
	}
	for i := 0; i < steps; i += 2 {
		t0 := float32(i) / float32(steps)
		t1 := float32(i+1) / float32(steps)
		p.Line(x1+dx*t0, y1+dy*t0, x1+dx*t1, y1+dy*t1, 1.2, c)
	}
	_ = length
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// inlineRun is one laid-out word or inline formula.
type inlineRun struct {
	span  ui.Span
	bmp   *ui.Bitmap
	math  *MathVisual
	w, h  float32
	pad   float32
	space bool
}

type inlineLine struct {
	runs  []inlineRun
	width float32
	h     float32
}

// renderInlineMath lays out paragraphs that contain inline TeX with real
// typeset images, wrapping at the content width. Plain paragraphs keep using
// ui.RichText.
func renderInlineMath(spans []Span, s rstyle, size float32, weight int, lineHeight float32) {
	layout := layoutInlineMath(spans, s, size, weight, lineHeight)
	// TODO(mygo 1.0): .Height(layout.height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(layout.height)).Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y
		for _, line := range layout.lines {
			x := r.X
			for _, run := range line.runs {
				if run.math != nil {
					h := run.h
					run.math.Draw(p, ui.Rect{X: x + run.pad, Y: y + (line.h-h)/2, W: run.w - 2*run.pad, H: h})
				} else if run.bmp != nil {
					h := run.h
					p.Image(run.bmp, ui.Rect{X: x + run.pad, Y: y + (line.h-h)/2, W: run.w - 2*run.pad, H: h}, ui.Contain)
				} else {
					// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
					_, th := p.MeasureText(0, run.span)
					p.RichText(x, y+(line.h-th)/2, 0, run.span)
				}
				x += run.w
			}
			y += line.h
		}
	})
}

func layoutInlineMath(spans []Span, s rstyle, size float32, weight int, lineHeight float32) *inlineLayout {
	c := ui.Current()
	maxW := s.inlineWidth()
	body := size
	if body <= 0 {
		body = 16
	}
	if lineHeight <= 0 {
		lineHeight = 1.7
	}
	lineH := body * lineHeight
	var lines []inlineLine
	var cur inlineLine
	flush := func() {
		for len(cur.runs) > 0 && cur.runs[len(cur.runs)-1].space {
			cur.runs = cur.runs[:len(cur.runs)-1]
		}
		if len(cur.runs) > 0 {
			if cur.h < lineH {
				cur.h = lineH
			}
			lines = append(lines, cur)
		}
		cur = inlineLine{}
	}
	add := func(run inlineRun) {
		if run.space && len(cur.runs) == 0 {
			return
		}
		if cur.width+run.w > maxW && cur.width > 0 {
			flush()
		}
		cur.runs = append(cur.runs, run)
		cur.width += run.w
		if run.h > cur.h {
			cur.h = run.h
		}
	}
	for _, sp := range spans {
		if sp.Math {
			if visual := RenderMathVisual(sp.Text, float64(body), c.Theme().Dark, false, s.o.Font); visual != nil && visual.Bitmap() != nil {
				bmp := visual.Bitmap()
				w, h := bmp.Size()
				iw := float32(w) * 72 / texmath.MathDPI
				add(inlineRun{bmp: bmp, math: visual, w: iw + 3, h: float32(h) * 72 / texmath.MathDPI, pad: 1.5})
				continue
			}
			sp.Text = TeXToUnicode(sp.Text)
		}
		u := uiSpans([]Span{sp}, s)[0]
		if u.Size == 0 {
			u.Size = body
		}
		if weight > 0 && u.Weight == 0 {
			u.Weight = weight
		}
		for _, tok := range tokenizeInline(u.Text) {
			if tok == "\n" {
				if len(cur.runs) == 0 {
					cur.h = lineH
					lines = append(lines, cur)
				} else {
					flush()
				}
				continue
			}
			u.Text = tok
			// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
			w, _ := c.MeasureText(0, u)
			add(inlineRun{span: u, w: w, space: tok == " "})
		}
	}
	flush()

	height := float32(0)
	for _, line := range lines {
		height += line.h
	}
	return &inlineLayout{lines: lines, height: height}
}

type inlineLayout struct {
	lines  []inlineLine
	height float32
}

func tokenizeInline(text string) []string {
	var out []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for _, r := range text {
		switch {
		case r == '\n':
			flush()
			out = append(out, "\n")
		case unicode.IsSpace(r):
			flush()
			out = append(out, " ")
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			flush()
			out = append(out, string(r))
		default:
			word.WriteRune(r)
		}
	}
	flush()
	return out
}

func spansHaveMath(spans []Span) bool {
	for _, sp := range spans {
		if sp.Math {
			return true
		}
	}
	return false
}
