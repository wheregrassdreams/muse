package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/markdown/render"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestSmartTypographyToggleAndEditingGeometry(t *testing.T) {
	src := strings.Repeat("Text with varied words should retain accurate native caret geometry while its paragraph is optimized. ", 6)
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 720
	h.e.SetOptions(opts)
	h.frame()
	l := h.e.leaves[0]
	if reflect.DeepEqual(l.view.layout.Lines(), l.view.layout.TextLayout.Lines()) {
		t.Fatal("default editor did not optimize paragraph")
	}
	h.shot("smart-typography-on")
	// Hit testing and caret placement must agree on the optimized second line.
	line := l.view.layout.Lines()[1]
	display := line.Start + 3
	off := l.lineStart + l.view.disp.dispToSrc(display, false)
	h.caretAt(off)
	r, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("no caret in optimized line")
	}
	if got := h.e.hitTest(r.X, r.Y+r.H/2); got != off {
		t.Fatalf("caret/hit disagree: %d != %d", got, off)
	}
	h.typ("Z")
	h.want(src[:off] + "Z" + src[off:])
	if !h.e.Undo() {
		t.Fatal("typing undo failed")
	}
	h.frame()
	h.want(src)
	opts.DisableSmartTypography = true
	h.e.SetOptions(opts)
	h.frame()
	l = h.e.leaves[0]
	if !reflect.DeepEqual(l.view.layout.Lines(), l.view.layout.TextLayout.Lines()) {
		t.Fatal("setting off retained optimized geometry")
	}
	h.shot("smart-typography-off")
	h.want(src)
	// Re-enabling invalidates all layout levels and preserves the source/caret.
	caret := h.e.Caret()
	opts.DisableSmartTypography = false
	h.e.SetOptions(opts)
	h.frame()
	if h.e.Caret() != caret || reflect.DeepEqual(h.e.leaves[0].view.layout.Lines(), h.e.leaves[0].view.layout.TextLayout.Lines()) {
		t.Fatal("re-enabling failed or moved the caret")
	}
	h.key(0, ui.KeyDown)
	if h.e.Caret() <= caret {
		t.Fatal("Down did not navigate to next optimized line")
	}
}

func TestMarkdownLinkCodeAndMarkColorsFollowAccent(t *testing.T) {
	if headingWeight(1) <= headingWeight(6) || headingWeight(6) < 600 {
		t.Fatalf("page title should be heavier than small headings: %d/%d", headingWeight(1), headingWeight(6))
	}
	for _, dark := range []bool{false, true} {
		var links, inks, codeBGs, marks = map[s.Color]bool{}, map[s.Color]bool{}, map[s.Color]bool{}, map[s.Color]bool{}
		for _, accent := range []s.Color{s.Hex("#c99a18"), s.Hex("#3979d1")} {
			palette := appearance.From(accent, dark)
			codeBG, codeInk := markdownui.InlineCodeColorsFor(accent, dark)
			lk := look{
				dark: dark, accent: accent, text: markdownui.BodyTextColor(dark),
				link: palette.Link, linkHover: palette.LinkHover,
				muted: s.Hex("#777777"), codeBg: codeBG, codeText: codeInk,
				markBg: palette.Soft.Alpha(2.1), mono: "monospace",
			}
			if regular := lk.span(istyle{}, 16); regular.Weight != 0 || regular.Color != markdownui.BodyTextColor(dark) {
				t.Fatalf("dark=%v accent=%v regular body span=%+v", dark, accent, regular)
			}
			if bold := lk.span(istyle{bold: true}, 16); bold.Weight != 600 {
				t.Fatalf("bold weight=%d, want 600", bold.Weight)
			}
			if strike := lk.span(istyle{strike: true}, 16); strike.Color == markdownui.BodyTextColor(dark) {
				t.Fatalf("dark=%v strike span is not subdued: %+v", dark, strike)
			}
			link := lk.span(istyle{link: true}, 16)
			code := lk.span(istyle{code: true}, 16)
			if link.Color != markdownui.InlineLinkColorFor(accent, dark) || link.Underline {
				t.Fatalf("dark=%v accent=%v link span=%+v, want link ink with no rest underline", dark, accent, link)
			}
			wantBG, wantInk := markdownui.InlineCodeColorsFor(accent, dark)
			if code.Color != wantInk || code.Background != wantBG || code.Font != lk.mono {
				t.Fatalf("dark=%v accent=%v code style=%+v, want neutral ink=%v bg=%v mono=%q", dark, accent, code, wantInk, wantBG, lk.mono)
			}
			links[link.Color], inks[code.Color], codeBGs[code.Background], marks[lk.markBg] = true, true, true, true
		}
		if len(links) != 2 || len(inks) != 1 || len(codeBGs) != 1 || len(marks) != 2 {
			t.Fatalf("dark=%v: accent colors or neutral code colors unexpected: links=%v code=%v code bg=%v marks=%v", dark, links, inks, codeBGs, marks)
		}
	}
}

func TestSmartTypographyKeepsCodeWholeBeforeSourceNewline(t *testing.T) {
	const src = "这是一段普通正文，用来检查行内语法的展开与收起：**粗体**、*斜体*、~~删除线~~、`行内代码`、\n[链接](https://example.com)、[[双链]]、[[双链|带标签]]、#标签 #回归/编辑器，以及行内公式 $a^2+b^2=c^2$。"
	for width := float32(520); width <= 800; width += 20 {
		h := newHarness(t, src)
		opts := h.e.Options()
		opts.MaxWidth = width
		h.e.SetOptions(opts)
		h.frame()
		l := h.e.leaves[0]
		if strings.Count(l.view.disp.text, "\n") != 1 {
			t.Fatal("source newline changed")
		}
		found := false
		for _, piece := range l.view.disp.pieces {
			if piece.text != "行内代码" && piece.text != "删除线" {
				continue
			}
			if piece.text == "行内代码" {
				found = true
			}
			for _, line := range l.view.layout.Lines() {
				if line.End > piece.d0 && line.End < piece.d1 {
					t.Fatalf("width %.0f split short code at %d inside %d..%d", width, line.End, piece.d0, piece.d1)
				}
			}
		}
		if !found {
			t.Fatal("code span missing")
		}
		if width == 600 {
			h.shot("smart-typography-code-source-newline")
		}
		h.want(src)
	}
}

// One compact fixture exercises the hierarchy, prose, chrome and editable
// source together. MDEDIT_SHOTS exports both native renderers in both themes.
const markdownStyleFixture = "# A quiet document\n" +
	"Body **emphasis**, `inline code`, [a link](https://example.com), and #plain-tag.\n" +
	"## A smaller section\n" +
	"### Third level\n#### Fourth level\n##### Fifth level\n###### Sixth level\n\n" +
	"> Quoted words remain readable, with **emphasis** and `code`.\n\n" +
	"- First item\n- Second item\n  - A nested item\n\n" +
	"```go\nfunc quiet() string {\n    return \"Muse\"\n}\n```\n\n" +
	"| Element | Intent |\n| --- | --- |\n| Code | Identifiable |\n| Quote | Readable |\n\n" +
	"Final paragraph.\n"

func TestMarkdownStyleFixture(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(markdownStyleFixture, Options{FontSize: 16})}
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() { h.e.View().Style(s.Grow(1)) })
			}, 840, 1200)
			h.frame()
			h.caretAt(len(markdownStyleFixture))
			h.shot("markdown-editor-" + name)
			lastBottom := float32(0)
			for _, l := range h.e.leaves {
				if l.y < lastBottom-0.01 {
					t.Fatal("styled blocks overlap")
				}
				lastBottom = l.y + l.h
				if l.kind == kBlank && l.h < h.e.lk.size*h.e.lk.lh {
					t.Fatal("styling collapsed a source blank line")
				}
			}
			// Contrast is checked against readability, not exact palette values.
			quote := h.e.lk.span(istyle{muted: true}, 16).Color
			if contrastOn(quote, s.Transparent, theme.Background) < 4.5 {
				t.Fatal("quote body has insufficient contrast")
			}
			if contrastOn(h.e.lk.codeText, h.e.lk.codeBg, theme.Background) < 4.5 {
				t.Fatal("inline code has insufficient contrast")
			}
			h.focus()
			h.caretAt(strings.Index(markdownStyleFixture, "A quiet"))
			if !strings.HasPrefix(h.e.leaves[0].view.disp.text, "# ") {
				t.Fatal("heading source marker is no longer editable")
			}
			h.want(markdownStyleFixture)
			h.shot("markdown-editor-source-" + name)

			doc := markdown.Parse(markdownStyleFixture)
			h.tt = ui.NewTester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
					markdownui.View(doc, markdownui.Options{BodyFontSize: 16})
				})
			}, 840, 1200)
			h.frame()
			for _, text := range []string{"A quiet document", "Quoted words", "inline code", "#plain-tag", "Identifiable", "Final paragraph"} {
				if !h.tt.HasText(text) {
					t.Errorf("preview lost %q", text)
				}
			}
			h.shot("markdown-preview-" + name)
		})
	}
}

// contrastOn composites translucent document styles before computing WCAG
// relative luminance; it works with either a light or a dark page.
func contrastOn(ink, panel, page s.Color) float64 {
	composite := func(top, bottom s.Color) s.Color {
		return bottom.Mix(s.RGB(top.R, top.G, top.B), float32(top.A)/255)
	}
	luminance := func(c s.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	background := composite(panel, page)
	a, b := luminance(composite(ink, background)), luminance(background)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

func TestPunctuationSpacingScreenshotAndCaret(t *testing.T) {
	const src = "一个很长的段落，用来检查换行与滚动：在很长很长的文本里，排版应当把每一行都摆对，光标应当能落在任意两字之间，方向键上下移动应当尽量保持列的位置，而不该常常跳到行首行尾。再加一些标点，逗号、句号、顿号、括号（圆括号）、【方括号】、「引号」，以及英文单词 an occasional English sentence to check mixed script wrapping and the baseline alignment of latin letters beside CJK glyphs in the same line.\n\n> 普通引用。\n> 第二行。"
	h := paragraphEditingHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 560
	opts.FontSize = 20
	h.e.SetOptions(opts)
	h.frame()
	h.shot("punctuation-pairs-after")
	h.want(src)
	l := h.e.leaves[0]
	for _, piece := range l.view.disp.pieces {
		for _, stop := range []int{piece.s0, piece.s1} {
			off := l.lineStart + stop
			r, ok := h.e.caretRect(off)
			if !ok {
				t.Fatalf("missing caret at %d", off)
			}
			if got := h.e.hitTest(r.X, r.Y+r.H/2); got != off {
				t.Fatalf("caret/hit mismatch: %d != %d", got, off)
			}
		}
	}
	opts.DisableSmartTypography = true
	h.e.SetOptions(opts)
	h.frame()
	h.shot("punctuation-pairs-before")
}

func TestPunctuationPairCloseup(t *testing.T) {
	h := newHarness(t, "括号（圆括号）、【方括号】、「引号」，结束")
	o := h.e.Options()
	o.FontSize = 36
	o.MaxWidth = 900
	h.e.SetOptions(o)
	h.frame()
	h.shot("punctuation-closeup-after")
	o.DisableSmartTypography = true
	h.e.SetOptions(o)
	h.frame()
	h.shot("punctuation-closeup-before")
}

func TestCalloutCardsSourceAndHeader(t *testing.T) {
	for _, header := range []string{"[!NOTE]", "[!NOTE] 提示", "[!WARNING] 小心"} {
		t.Run(header, func(t *testing.T) {
			src := "> " + header + "\n> first **bold**\n>\n> second\n>\n> > nested quote\n\nafter\n"
			h := newHarness(t, src)
			h.caretAt(len(src) - 2)
			found, blank, nested := false, false, false
			for _, l := range h.e.leaves {
				if len(l.conts) > 1 {
					nested = true
				}
				if l.kind == kBlank && len(l.conts) > 0 {
					blank = true
				}
				if c, end, ok := h.e.calloutHeader(l); ok {
					found = true
					if c.alert == syntax.IncrementalNoAlert {
						t.Fatal("missing alert")
					}
					if l.view == nil {
						t.Fatal("missing header view")
					}
					if strings.Contains(l.view.disp.text, "[!") || strings.Contains(l.view.disp.text, "提示") {
						t.Fatalf("duplicate title: %q", l.view.disp.text)
					}
					for at := l.lineStart; at <= end; at++ {
						// Only UTF-8 boundaries are caret positions.
						if at < len(src) && src[at]&0xc0 == 0x80 {
							continue
						}
						h.caretAt(at)
						v := h.e.view(l, l.w, false, syntax.IncrementalAlignNone)
						if _, ok := v.disp.srcToDisp(at - l.lineStart); !ok {
							t.Fatalf("header byte %d inaccessible", at)
						}
					}
				}
			}
			if !found || !blank || !nested {
				t.Fatalf("header=%v blank=%v nested=%v", found, blank, nested)
			}
			h.want(src)
		})
	}
}

func TestCalloutThemeShots(t *testing.T) {
	src := "> [!NOTE] 提示\n> first **bold** paragraph\n>\n> second paragraph\n>\n> > ordinary nested quote\n\n> [!WARNING] Custom warning\n> Be careful.\n>\n> > 嵌套警告引用\n\n> [!TIP]\n> Helpful advice.\n\nordinary quote:\n\n> Still a bar.\n\nend\n"
	for _, dark := range []bool{false, true} {
		name := "callouts-light"
		theme := ui.LightTheme()
		if dark {
			name = "callouts-dark"
			theme = ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 16})}
			h.tt = ui.NewTester(func() {
				ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { h.e.View().Style(s.Grow(1)) })
			}, 1000, 900)
			h.frame()
			h.caretAt(len(src) - 2)
			h.frame()
			if h.e.lk.dark != dark {
				t.Fatal("theme not applied")
			}
			h.want(src)
			h.shot(name)
			// Each following card starts beyond the previous container's body.
			lastBottom := float32(-1)
			seen := map[int]bool{}
			for _, l := range h.e.leaves {
				for _, c := range l.conts {
					if !isCalloutContainer(c) {
						continue
					}
					if !seen[c.id] {
						if l.y-h.e.lk.size*.45 < lastBottom {
							t.Fatal("overlapping cards")
						}
						seen[c.id] = true
					}
					lastBottom = l.y + l.h + h.e.lk.size*.6
				}
			}
		})
	}
}

func TestHighlightShowsItsText(t *testing.T) {
	if got := shown(t, "前 ==重点== 后\n"); len(got) != 1 || got[0] != "前 «mk:重点» 后" {
		t.Fatalf("shows %q", got)
	}
	// Not inside a word of Latin letters and digits.
	for _, src := range []string{"a==b && c==d\n", "x==2==y\n"} {
		if got := shown(t, src); len(got) != 1 || got[0] != strings.TrimSuffix(src, "\n") {
			t.Errorf("%q shows %q", src, got)
		}
	}
}

func TestHighlightRevealsItsMarksAtTheCaret(t *testing.T) {
	h := newHarness(t, "one ==two== three")
	h.caretAt(0)
	if h.shows("==") {
		t.Fatal("the marks show away from the caret")
	}
	h.caretAt(7)
	if !h.shows("==two==") {
		t.Fatalf("the marks are hidden at the caret: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestToggleHighlightWrapsAndUnwraps(t *testing.T) {
	h := newHarness(t, "one two three")
	h.e.setSessionSelection(4, 7)
	h.frame()
	h.key(ui.Cmd|ui.Shift, ui.KeyH)
	h.want("one ==two== three")
	if h.e.Session.Selection().Anchor != 6 || h.e.Caret() != 9 {
		t.Fatalf("selection %d..%d, want 6..9", h.e.Session.Selection().Anchor, h.e.Caret())
	}
	h.key(ui.Cmd|ui.Shift, ui.KeyH)
	h.want("one two three")
	if h.e.Session.Selection().Anchor != 4 || h.e.Caret() != 7 {
		t.Fatalf("selection %d..%d, want 4..7", h.e.Session.Selection().Anchor, h.e.Caret())
	}

	// A caret in a word marks the word.
	h = newHarness(t, "one two three")
	h.caretAt(5)
	h.key(ui.Cmd|ui.Shift, ui.KeyH)
	h.want("one ==two== three")
}

func TestHighlightIsNotInThePlainText(t *testing.T) {
	e := shownEditor(t, "前 ==重点== 后\n")
	if got := e.plainText(e.p.Parser().Inlines(e.leaves[0].id)); got != "前 重点 后" {
		t.Fatalf("plain text %q", got)
	}
}
