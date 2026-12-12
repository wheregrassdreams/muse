package render

import (
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"html"
	"strconv"
	"strings"
)

// ExternalLinkUnderlineAlpha is the resting hairline's share of the link ink:
// visible as an edge without becoming a second colour.
const ExternalLinkUnderlineAlpha = 0.38

// LinkUnderlineOffset is where our underline sits below the baseline, as a
// share of the type's size: 1.5 DIP at the shipped 15 DIP body.
func LinkUnderlineOffset(size float32) float32 { return size * .1 }

func clamp01(v float32) float32 { return max(0, min(v, 1)) }

// ResolveInlineStyle turns detached Markdown/HTML inline semantics into the
// concrete MyGo text span used by a visible frame. Theme resolution remains
// with the host; style precedence and typography rules live here.
func ResolveInlineStyle(base Style, st InlineStyle, size float32) ui.Span {
	// A heading's weight comes from the heading scale; body text follows the
	// lab's document weight, with emphasis never falling below its bold step.
	weight := 0
	if !st.Heading && base.BodyWeight > 0 {
		weight = base.BodyWeight
	}
	color := base.Text
	font := ""
	spanSize := float32(0)
	italic, strike, underline, dotted := false, false, false, false
	background := mygostyle.Transparent
	decorationColor := mygostyle.Transparent
	decorationThickness, underlineOffset, baselineShift := float32(0), float32(0), float32(0)
	radius := float32(0)
	paddingX, paddingY := float32(0), float32(0)
	if st.Heading {
		color = base.Heading
		if base.HeadingFont != "" {
			font = base.HeadingFont
		}
	}
	if st.Muted {
		color = base.Text.Mix(base.Muted, .25)
		if st.Strike {
			color = base.Muted
		}
	}
	if st.Bold {
		weight = max(weight, 600)
	}
	if st.Italic {
		italic = true
	}
	if st.Strike {
		strike = true
		color = base.Text.Mix(base.Muted, .4)
	}
	if st.Under {
		underline = true
	}
	if st.Link {
		glow := clamp01(st.LinkGlow)
		if st.LinkHover {
			glow = 1
		}
		color = base.Link.Mix(base.LinkHover, glow)
		// A link is underlined by us, not by the face: the rest state is
		// either quiet (internal) or a hairline (external), and hover is the
		// full link ink. The offset and weight are fixed for the page's type.
		underlineOffset = LinkUnderlineOffset(size)
		decorationThickness = 1
		if st.LinkInvalid {
			if glow < 1 {
				color = color.Mix(base.Muted, .45)
			}
			dotted = true
			underline = true
			decorationColor = color
		} else {
			decoAlpha := glow
			if st.LinkExternal {
				// A quiet hairline says "this leaves the app" before the
				// pointer arrives; hover takes it to the full ink.
				decoAlpha = ExternalLinkUnderlineAlpha + (1-ExternalLinkUnderlineAlpha)*glow
			}
			underline = st.LinkExternal || glow > 0
			decorationColor = color.Alpha(decoAlpha)
		}
	}
	if st.Mark {
		background = base.MarkBackground
	}
	if st.Code {
		font = base.Mono
		spanSize = size * .875
		if st.CodeJoined {
			background = mygostyle.Transparent
		} else {
			background = base.InlineCodeBackground
			radius = max(3, size/5)
			paddingX = size * .2
			paddingY = size * .1
		}
		if !st.Link {
			color = base.InlineCodeText
		}
	}
	if st.Kbd {
		font = base.Mono
		spanSize = size * .85
		background = base.InlineCodeBackground
		radius = 3
	}
	if st.Mono {
		font = base.Mono
		spanSize = size * .9
	}
	if (st.Code || st.Mono) && base.MonoWeight > 0 {
		weight = base.MonoWeight
	}
	if st.Color.A != 0 {
		color = st.Color
	}
	if st.Background.A != 0 {
		background = st.Background
	}
	if st.Sup || st.Sub {
		spanSize = size * .75
		baselineShift = size * .35
		if st.Sub {
			baselineShift = -size * .2
		}
	}
	if st.Marker {
		if !st.CodeJoined {
			font = base.Font
			background = mygostyle.Transparent
			radius = 0
			paddingX, paddingY = 0, 0
		}
		italic = false
		color = base.Marker
		underline, strike = false, false
	}
	return ui.Span{Style: mygostyle.Of(
		mygostyle.TextColor(color),
		mygostyle.FontWeight(weight),
		mygostyle.Font(font),
		mygostyle.FontSize(spanSize),
		mygostyle.Italic(italic),
		mygostyle.Underline(underline),
		mygostyle.DottedUnderline(dotted),
		mygostyle.Strikethrough(strike),
		mygostyle.DecorationColor(decorationColor),
		mygostyle.DecorationThickness(decorationThickness),
		mygostyle.UnderlineOffset(underlineOffset),
		mygostyle.Background(background),
		mygostyle.Radius(radius),
		mygostyle.Padding(paddingY, paddingX),
		mygostyle.BaselineShift(baselineShift),
	)}
}

// InlineStyle is the editor-independent inline presentation state produced
// from Markdown and HTML semantics.
type InlineStyle struct {
	Bold, Italic, Strike, Code, Mono, Link, Tag, Under, Mark, Sup, Sub, Kbd  bool
	LinkHover, LinkExternal, LinkInvalid, CodeJoined, Marker, Muted, Heading bool
	// LinkGlow is how far a link has risen from its resting ink to its hover
	// ink, 0 to 1. It is the editor's 150 ms transition, not a hover flag.
	LinkGlow          float32
	Color, Background mygostyle.Color
}

// ImageSize is the DIP size and zoom requested by an HTML image tag.
type ImageSize struct{ Width, Height, Zoom float32 }

// HTMLAttributes reads lower-case attribute names and unescapes values.
func HTMLAttributes(tag string) map[string]string {
	out := map[string]string{}
	s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(tag), "<"), ">")
	i := strings.IndexAny(s, " \t\r\n/")
	if i < 0 {
		return out
	}
	s = s[i:]
	for {
		s = strings.TrimLeft(s, " \t\r\n/")
		if s == "" {
			return out
		}
		j := strings.IndexAny(s, " \t\r\n=/")
		if j < 0 {
			j = len(s)
		}
		if j == 0 {
			s = s[1:]
			continue
		}
		name := strings.ToLower(s[:j])
		s = strings.TrimLeft(s[j:], " \t\r\n")
		if !strings.HasPrefix(s, "=") {
			out[name] = ""
			continue
		}
		s = strings.TrimLeft(s[1:], " \t\r\n")
		var value string
		if s != "" && (s[0] == '"' || s[0] == '\'') {
			if k := strings.IndexByte(s[1:], s[0]); k >= 0 {
				value, s = s[1:1+k], s[2+k:]
			} else {
				value, s = s[1:], ""
			}
		} else {
			k := strings.IndexAny(s, " \t\r\n")
			if k < 0 {
				k = len(s)
			}
			value, s = s[:k], s[k:]
		}
		out[name] = html.UnescapeString(value)
	}
}

// StyleProperty returns one CSS declaration value, ignoring !important.
func StyleProperty(style, name string) string {
	for _, declaration := range strings.Split(style, ";") {
		if key, value, ok := strings.Cut(declaration, ":"); ok && strings.EqualFold(strings.TrimSpace(key), name) {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important"))
		}
	}
	return ""
}

// HTMLTagStyle applies supported HTML formatting and CSS declarations to a
// detached inline style value.
func HTMLTagStyle(name, tag string, style InlineStyle) InlineStyle {
	switch name {
	case "b", "strong", "summary", "h1", "h2", "h3", "h4", "h5", "h6":
		style.Bold = true
	case "i", "em", "cite", "dfn", "var":
		style.Italic = true
	case "u", "ins":
		style.Under = true
	case "s", "del", "strike":
		style.Strike = true
	case "mark":
		style.Mark = true
	case "sup":
		style.Sup = true
	case "sub":
		style.Sub = true
	case "a":
		style.Link = true
	case "kbd":
		style.Kbd = true
	case "code":
		style.Code = true
	case "tt", "samp", "pre":
		style.Mono = true
	case "blockquote":
		style.Muted = true
	}
	attrs := HTMLAttributes(tag)
	css := attrs["style"]
	color := attrs["color"]
	if value := StyleProperty(css, "color"); value != "" {
		color = value
	}
	if value, ok := CSSColor(color); ok {
		style.Color = value
	}
	background := StyleProperty(css, "background-color")
	if background == "" {
		background = StyleProperty(css, "background")
	}
	if value, ok := CSSColor(background); ok {
		style.Background = value
	}
	switch weight := StyleProperty(css, "font-weight"); weight {
	case "bold", "bolder", "600", "700", "800", "900":
		style.Bold = true
	}
	if StyleProperty(css, "font-style") == "italic" {
		style.Italic = true
	}
	decoration := StyleProperty(css, "text-decoration")
	if strings.Contains(decoration, "underline") {
		style.Under = true
	}
	if strings.Contains(decoration, "line-through") {
		style.Strike = true
	}
	return style
}

// CSSColor parses supported CSS hexadecimal, RGB and named color values.
func CSSColor(value string) (mygostyle.Color, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return mygostyle.Color{}, false
	}
	if h, ok := strings.CutPrefix(value, "#"); ok {
		switch len(h) {
		case 3, 4, 6, 8:
		default:
			return mygostyle.Color{}, false
		}
		for _, c := range h {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return mygostyle.Color{}, false
			}
		}
		return mygostyle.Hex(h), true
	}
	if strings.HasPrefix(value, "rgb") {
		open, end := strings.IndexByte(value, '('), strings.LastIndexByte(value, ')')
		if open < 0 || end < open {
			return mygostyle.Color{}, false
		}
		parts := strings.FieldsFunc(value[open+1:end], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(parts) < 3 {
			return mygostyle.Color{}, false
		}
		var channels [4]float64
		channels[3] = 1
		for i := 0; i < len(parts) && i < 4; i++ {
			part := parts[i]
			f, err := strconv.ParseFloat(strings.TrimSuffix(part, "%"), 64)
			if err != nil {
				return mygostyle.Color{}, false
			}
			switch {
			case strings.HasSuffix(part, "%") && i < 3:
				f = f * 255 / 100
			case strings.HasSuffix(part, "%"):
				f /= 100
			}
			channels[i] = f
		}
		channel := func(f float64) uint8 { return uint8(min(max(f, 0), 255)) }
		return mygostyle.RGBA(channel(channels[0]), channel(channels[1]), channel(channels[2]), float32(min(max(channels[3], 0), 1))), true
	}
	if hex, ok := namedColors[value]; ok {
		return mygostyle.Hex(hex), true
	}
	return mygostyle.Color{}, false
}

// HTMLImageTag reads an <img> source, alt text, and requested sizing.
func HTMLImageTag(tag string) (src, alt string, size ImageSize, ok bool) {
	t := strings.TrimSpace(tag)
	if len(t) < 5 || !strings.EqualFold(t[:4], "<img") || !strings.ContainsAny(t[4:5], " \t\r\n/>") {
		return "", "", size, false
	}
	attrs := HTMLAttributes(t)
	if attrs["src"] == "" {
		return "", "", size, false
	}
	style := attrs["style"]
	size.Width, size.Height = CSSLength(attrs["width"]), CSSLength(attrs["height"])
	if width := CSSLength(StyleProperty(style, "width")); width > 0 {
		size.Width = width
	}
	if height := CSSLength(StyleProperty(style, "height")); height > 0 {
		size.Height = height
	}
	if zoom := StyleProperty(style, "zoom"); zoom != "" {
		percent := strings.HasSuffix(zoom, "%")
		if factor, err := strconv.ParseFloat(strings.TrimSuffix(zoom, "%"), 32); err == nil && factor > 0 {
			if percent {
				factor /= 100
			}
			size.Zoom = float32(factor)
		}
	}
	return attrs["src"], attrs["alt"], size, true
}

// CSSLength reads a positive pixel dimension, with or without a px suffix.
func CSSLength(value string) float32 {
	value = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), "px"))
	factor, err := strconv.ParseFloat(value, 32)
	if err != nil || factor <= 0 {
		return 0
	}
	return float32(factor)
}

var namedColors = map[string]string{
	"black": "000000", "white": "ffffff", "gray": "808080", "grey": "808080",
	"silver": "c0c0c0", "red": "ff0000", "maroon": "800000", "orange": "ffa500",
	"yellow": "ffff00", "olive": "808000", "lime": "00ff00", "green": "008000",
	"aqua": "00ffff", "cyan": "00ffff", "teal": "008080", "blue": "0000ff",
	"navy": "000080", "fuchsia": "ff00ff", "magenta": "ff00ff", "purple": "800080",
	"pink": "ffc0cb", "hotpink": "ff69b4", "deeppink": "ff1493", "brown": "a52a2a",
	"gold": "ffd700", "violet": "ee82ee", "indigo": "4b0082", "crimson": "dc143c",
	"coral": "ff7f50", "tomato": "ff6347", "orangered": "ff4500", "salmon": "fa8072",
	"orchid": "da70d6", "plum": "dda0dd", "khaki": "f0e68c", "tan": "d2b48c",
	"chocolate": "d2691e", "firebrick": "b22222", "darkred": "8b0000",
	"darkorange": "ff8c00", "darkgreen": "006400", "forestgreen": "228b22",
	"seagreen": "2e8b57", "limegreen": "32cd32", "darkblue": "00008b",
	"royalblue": "4169e1", "steelblue": "4682b4", "dodgerblue": "1e90ff",
	"deepskyblue": "00bfff", "skyblue": "87ceeb", "lightblue": "add8e6",
	"lightgreen": "90ee90", "lightyellow": "ffffe0", "lightgray": "d3d3d3",
	"lightgrey": "d3d3d3", "darkgray": "a9a9a9", "darkgrey": "a9a9a9",
	"slategray": "708090", "turquoise": "40e0d0", "darkviolet": "9400d3",
}

// HTMLLine is one source line after the editor host has removed enclosing
// Markdown container prefixes. Offset is the byte offset of Text in source.
type HTMLLine struct {
	Offset int
	Text   string
}

// HTMLSegmentKind identifies one visible part of an HTML block projection.
type HTMLSegmentKind uint8

const (
	HTMLText HTMLSegmentKind = iota
	HTMLAtom
	HTMLImage
)

// HTMLSegment is a detached display instruction. Source positions are byte
// offsets in the host document; the renderer retains neither lines nor
// segments after projection.
type HTMLSegment struct {
	Kind             HTMLSegmentKind
	SourceStart      int
	SourceEnd        int
	Text             string
	Style            ui.Span
	ImageSource, Alt string
	ImageWidth       float32
	ImageHeight      float32
	ImageZoom        float32
}

type htmlOpenStyle struct {
	name string
	prev InlineStyle
}

// ProjectHTMLBlock maps block HTML into styled display segments. The host
// supplies prefix-free source lines and performs image loading and object
// sizing; this renderer owns HTML whitespace, tag, and visual style rules.
func ProjectHTMLBlock(lines []HTMLLine, base Style, fontSize float32) []HTMLSegment {
	var (
		style   InlineStyle
		open    []htmlOpenStyle
		skip    string
		comment bool
		pre     int
		space   = -1
	)
	var segments []HTMLSegment
	emitted, atBreak := false, false
	wantBreaks := 0
	breakAt := [2]int{0, 0}
	span := func() ui.Span { return ResolveInlineStyle(base, style, fontSize) }
	appendBreaks := func() {
		if emitted {
			for i := 0; i < wantBreaks; i++ {
				segments = append(segments, HTMLSegment{Kind: HTMLAtom, SourceStart: breakAt[0], SourceEnd: breakAt[1], Text: "\n", Style: span()})
			}
			atBreak = true
		}
		wantBreaks = 0
		space = -1
	}
	flush := func(at int) {
		if wantBreaks > 0 {
			appendBreaks()
		}
		if space >= 0 {
			if emitted && !atBreak {
				segments = append(segments, HTMLSegment{Kind: HTMLAtom, SourceStart: space, SourceEnd: at, Text: " ", Style: span()})
			}
			space = -1
		}
	}
	text := func(s, e int, value string) {
		flush(s)
		if e > s {
			segments = append(segments, HTMLSegment{Kind: HTMLText, SourceStart: s, SourceEnd: e, Text: value, Style: span()})
			emitted, atBreak = true, false
		}
	}
	words := func(line string, off, s, e int) {
		if skip != "" || e <= s {
			return
		}
		if pre > 0 {
			text(off+s, off+e, line[s:e])
			return
		}
		for i := s; i < e; {
			if htmlSpace(line[i]) {
				if space < 0 {
					space = off + i
				}
				i++
				continue
			}
			j := i
			for j < e && !htmlSpace(line[j]) {
				j++
			}
			text(off+i, off+j, line[i:j])
			i = j
		}
	}
	boundary := func(s, e int) {
		if emitted {
			if wantBreaks < 1 {
				wantBreaks = 1
			}
			breakAt = [2]int{s, e}
		}
	}
	handle := func(tag string, s, e int) {
		name, closing, self := htmlTagParts(tag)
		if name == "" {
			return
		}
		if skip != "" {
			if closing && name == skip {
				skip = ""
			}
			return
		}
		if closing {
			if htmlBlockName(name) {
				boundary(s, e)
			}
			if name == "pre" && pre > 0 {
				pre--
			}
			for k := len(open) - 1; k >= 0; k-- {
				if open[k].name == name {
					style = open[k].prev
					open = open[:k]
					break
				}
			}
			return
		}
		switch name {
		case "br":
			if emitted {
				wantBreaks = max(wantBreaks+1, 1)
				breakAt = [2]int{s, e}
			}
			return
		case "hr":
			boundary(s, e)
			return
		case "img":
			if src, alt, size, ok := HTMLImageTag(tag); ok {
				flush(s)
				segments = append(segments, HTMLSegment{Kind: HTMLImage, SourceStart: s, SourceEnd: e, Style: span(), ImageSource: src, Alt: alt, ImageWidth: size.Width, ImageHeight: size.Height, ImageZoom: size.Zoom})
				emitted, atBreak = true, false
			}
			return
		case "script", "style", "template":
			if !self {
				skip = name
			}
			return
		}
		if htmlBlockName(name) {
			boundary(s, e)
		}
		if !self && !htmlVoid(name) {
			open = append(open, htmlOpenStyle{name: name, prev: style})
		}
		if name == "pre" && !self {
			pre++
		}
		style = HTMLTagStyle(name, tag, style)
	}
	scan := func(line string, off int) {
		i := 0
		if comment {
			k := strings.Index(line, "-->")
			if k < 0 {
				return
			}
			comment = false
			i = k + 3
		}
		for i < len(line) {
			lt := strings.IndexByte(line[i:], '<')
			if lt < 0 {
				words(line, off, i, len(line))
				return
			}
			lt += i
			if lt > i {
				words(line, off, i, lt)
			}
			if strings.HasPrefix(line[lt:], "<!--") {
				if k := strings.Index(line[lt+4:], "-->"); k >= 0 {
					i = lt + 4 + k + 3
				} else {
					comment = true
					return
				}
				continue
			}
			gt := htmlTagEnd(line, lt+1)
			if gt < 0 {
				words(line, off, lt, len(line))
				return
			}
			handle(line[lt:gt+1], off+lt, off+gt+1)
			i = gt + 1
		}
	}
	for i, line := range lines {
		if i > 0 && skip == "" {
			if pre > 0 {
				if emitted {
					wantBreaks = max(wantBreaks+1, 1)
					breakAt = [2]int{line.Offset - 1, line.Offset}
				}
			} else if wantBreaks == 0 && space < 0 {
				space = line.Offset - 1
			}
		}
		scan(line.Text, line.Offset)
	}
	return segments
}

func htmlVoid(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

func htmlBlockName(name string) bool {
	switch name {
	case "address", "article", "aside", "blockquote", "dd", "details", "dialog", "div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup", "li", "main", "nav", "ol", "p", "pre", "section", "summary", "table", "tbody", "td", "tfoot", "th", "thead", "tr", "ul":
		return true
	}
	return false
}

func htmlTagParts(tag string) (name string, closing, self bool) {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(tag), "<"), ">"))
	if strings.HasPrefix(t, "/") {
		closing = true
		t = t[1:]
	}
	if strings.HasSuffix(t, "/") {
		self = true
		t = strings.TrimSuffix(t, "/")
	}
	t = strings.TrimSpace(t)
	i := 0
	for i < len(t) {
		c := t[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == ':') {
			break
		}
		i++
	}
	return strings.ToLower(t[:i]), closing, self
}

func htmlTagEnd(s string, i int) int {
	var quote byte
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i
		}
	}
	return -1
}

func htmlSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }
