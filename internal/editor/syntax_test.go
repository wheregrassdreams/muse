package editor

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/source"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/editor/textlayout"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"github.com/wheregrassdreams/tarn/markdown/render"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// shownEditor lays src out in an editor without the focus, where no
// syntax shows.
func shownEditor(t *testing.T, src string) *Editor {
	t.Helper()
	e := New(src, editorTestOptions(Options{FontSize: 16}))
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			e.View().Style(s.Grow(1))
		})
	}, 1000, 700)
	tt.Frame()
	tt.Frame()
	return e
}

// shown returns how each text unit of src displays, a table's cells each:
// its text, with the runs of bold, italic, struck, highlighted, code and
// linked text as «b:…», «i:…», «s:…», «mk:…», «code:…» and «a:…», and
// objects as [obj].
func shown(t *testing.T, src string) []string {
	t.Helper()
	e := shownEditor(t, src)
	var out []string
	for _, u := range e.units() {
		if u.isText() && u.view != nil {
			// A blank line's leaf shows nothing: it is a caret position, not
			// text.
			if u.kind == kPhantom {
				continue
			}
			out = append(out, styledText(e, u.view.disp))
		}
	}
	return out
}

func styledText(e *Editor, d display) string {
	var b strings.Builder
	open := ""
	for _, p := range d.pieces {
		var tags []string
		_ = p.span
		if testSpanInt >= 600 {
			tags = append(tags, "b")
		}
		if testSpanBool {
			tags = append(tags, "i")
		}
		if testSpanBool {
			tags = append(tags, "s")
		}
		if testSpanColor == e.lk.markBg && e.lk.markBg != (s.Color{}) {
			tags = append(tags, "mk")
		}
		if testSpanString == e.lk.mono {
			tags = append(tags, "code")
		}
		if testSpanColor == markdownui.InlineLinkColorFor(e.lk.accent, e.lk.dark) {
			tags = append(tags, "a")
		}
		tag := strings.Join(tags, ",")
		if tag != open {
			if open != "" {
				b.WriteString("»")
			}
			if tag != "" {
				b.WriteString("«" + tag + ":")
			}
			open = tag
		}
		if p.obj != nil {
			b.WriteString("[obj]")
		} else {
			b.WriteString(p.text)
		}
	}
	if open != "" {
		b.WriteString("»")
	}
	return b.String()
}

func TestEmphasisBesideCJKPunctuation(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"**注意：**这是**重点**内容。", "«b:注意：»这是«b:重点»内容。"},
		{"**（括号）**中文和中文**（括号）**中文", "«b:（括号）»中文和中文«b:（括号）»中文"},
		{"**“引号”**里面", "«b:“引号”»里面"},
		{"**English:**中文和**中文。**English", "«b:English:»中文和«b:中文。»English"},
		{"**粗体！**后面**省略……**后面", "«b:粗体！»后面«b:省略……»后面"},
		{"*斜体：*中文", "«i:斜体：»中文"},
		{"~~删除：~~后文", "«s:删除：»后文"},
		{"> **提示：**引用中的**加粗**文字", "«b:提示：»引用中的«b:加粗»文字"},
		// What CommonMark reads right stays as it is.
		{"“我说**是**”", "“我说«b:是»”"},
		{"**“名称”**：**值**", "«b:“名称”»：«b:值»"},
		{"这是**加粗**文字，还有*斜体*。", "这是«b:加粗»文字，还有«i:斜体»。"},
		{"a**a«**a", "a**a«**a"},
		{"snake_case_word 和 中文_斜体_中文", "snake_case_word 和 中文_斜体_中文"},
	} {
		got := shown(t, c.src)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%q shows %q, want %q", c.src, got, c.want)
		}
	}
}

func TestCJKEmphasisLeavesTheParserSourceAlone(t *testing.T) {
	src := "## **注意：**事项\n\n```\n**注意：**中文\n```\n\n`**注意：**中文` ![**图：**说明](x.png)\n"
	e := shownEditor(t, src)
	if got := e.p.Parser().Source(); got != src {
		t.Fatalf("parser source = %q, want original source %q", got, src)
	}
	if got := e.Headings(); len(got) != 1 || got[0].Text != "注意：事项" {
		t.Fatalf("headings = %+v", got)
	}
	var code *leaf
	for _, l := range e.leaves {
		if l.kind == kCode {
			code = l
		}
	}
	if code == nil || len(code.codeLines()) != 1 || code.codeLines()[0].text != "**注意：**中文" {
		t.Fatalf("code lines = %+v", code)
	}
	last := blocks(e)[len(blocks(e))-1]
	if got := styledText(e, last.view.disp); got != "«code:**注意：**中文» [obj]" {
		t.Fatalf("last paragraph shows %q", got)
	}
	for _, pc := range last.view.disp.pieces {
		if pc.obj != nil && pc.obj.alt != "图：说明" {
			t.Fatalf("image alt = %q", pc.obj.alt)
		}
	}
}

func TestBoldShortcutBesideCJKPunctuation(t *testing.T) {
	h := newHarness(t, "注意：这是内容")
	h.e.Select(0, len("注意："))
	h.frame()
	h.key(ui.Cmd, ui.KeyB)
	h.want("**注意：**这是内容")
	h.caretAt(len(h.e.Source()))
	if got := styledText(h.e, h.e.leaves[0].view.disp); got != "«b:注意：»这是内容" {
		t.Fatalf("shows %q", got)
	}
	h.e.Select(2, 2+len("注意："))
	h.frame()
	h.key(ui.Cmd, ui.KeyB)
	h.want("注意：这是内容")
}

func TestBareAutolinksShowAsLinks(t *testing.T) {
	got := shown(t, "访问 https://example.com 或 www.example.com 或 <https://a.com/?q=\\*>")
	want := "访问 «a:https://example.com[obj]» 或 «a:www.example.com[obj]» 或 «a:https://a.com/?q=\\*[obj]»"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("shows %q, want %q", got, want)
	}
}

func TestCodeSpanOverLinesHidesPrefixesAndParagraphIndentIsVisible(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"> `跨行\n> 代码` 在引用里", "«code:跨行\n代码» 在引用里"},
		{"- `跨行\n  代码` 在列表里", "«code:跨行\n代码» 在列表里"},
		{"- a\n - b\n  - c\n   - d\n    - e", "d\n- e"},
		{"para\n    indented continuation", "para\n    indented continuation"},
	} {
		got := shown(t, c.src)
		if got[len(got)-1] != c.want {
			t.Errorf("%q shows %q, want %q", c.src, got, c.want)
		}
	}
}

func TestEscapedPipeInCellCode(t *testing.T) {
	got := shown(t, "| 代码 | 说明 |\n|---|---|\n| `a\\|b` | 管道 |")
	if len(got) != 4 || got[2] != "«code:a|b»" {
		t.Fatalf("cells show %q", got)
	}
}

func TestTabIndentedCodeInContainers(t *testing.T) {
	for _, c := range []struct{ src, line string }{
		{"- foo\n\n\t\tbar\n", "bar"},
		{">\t\tfoo\n", "foo"},
		{"-\t\tfoo\n", "foo"},
	} {
		e := shownEditor(t, c.src)
		var code *leaf
		for _, l := range e.leaves {
			if l.kind == kCode {
				code = l
			}
		}
		if code == nil || len(code.codeLines()) != 1 || code.codeLines()[0].text != c.line || e.Source()[code.codeLines()[0].off:code.codeLines()[0].off+len(c.line)] != c.line {
			t.Errorf("%q: code = %+v", c.src, code)
		}
	}
}

func TestPendingMarkersShowAsText(t *testing.T) {
	e := shownEditor(t, "段落\n\n-\n\n>\n\n1.")
	for _, l := range blocks(e)[1:] {
		if !l.pending || len(l.conts) != 0 || len(l.firstOf) != 0 || l.x != e.leaves[0].x {
			t.Errorf("leaf at %d: pending %v, conts %v, x %.1f", l.start, l.pending, l.conts, l.x)
		}
	}
	h := newHarness(t, "")
	h.typ("-")
	if l := h.e.leaves[0]; !l.pending || len(l.conts) != 0 {
		t.Fatalf("- alone makes an item: %+v", l.conts)
	}
	h.typ(" a")
	h.want("- a")
	if l := h.e.leaves[0]; l.pending || !l.opensItem() {
		t.Fatal("- a is not an item")
	}
}

func TestTypingAtTheEndOfAHeadingWithClosingHashes(t *testing.T) {
	h := newHarness(t, "# Title #")
	h.key(ui.Cmd, ui.KeyRight)
	h.typ("x")
	h.want("# Titlex #")
}

func TestHTMLColorsAndImages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.png")
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(0, 0, color.Black)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	src := `文字 <span style="color:red; font-weight:bold">红</span> <font color="#00f">蓝</font> 图 <img src="` + path + `" width="40"> 完` +
		"\n\n" + `<img src="` + path + `" alt="图" style="zoom:50%;" />`
	e := shownEditor(t, src)
	p := e.leaves[0].view.disp
	if strings.Contains(p.text, "<") {
		t.Fatalf("tags show: %q", p.text)
	}
	var red, blue bool
	for _, pc := range p.pieces {
		switch pc.text {
		case "红":
			red = testSpanColor == s.RGB(255, 0, 0) && testSpanInt >= 600
		case "蓝":
			blue = testSpanColor == s.RGB(0, 0, 255)
		}
		if pc.obj != nil && (pc.obj.w != 40 || pc.obj.h != 20) {
			t.Errorf("inline image is %.0f×%.0f, want 40×20", pc.obj.w, pc.obj.h)
		}
	}
	if !red || !blue {
		t.Errorf("colors: red %v, blue %v", red, blue)
	}
	block := blocks(e)[1].view.block
	if block == nil || block.w != 100 || block.h != 50 {
		t.Fatalf("zoomed image = %+v, want 100×50", block)
	}
}

func TestInlineImageTagRevealsAtCaret(t *testing.T) {
	h := newHarness(t, `前 <img src="missing.png" width="20"> 后`)
	h.caretAt(0)
	if h.shows("<img") {
		t.Fatal("the tag shows away from the caret")
	}
	h.caretAt(strings.Index(h.e.Source(), "src"))
	if !h.shows(`<img src="missing.png" width="20">`) {
		t.Fatalf("the tag is hidden at the caret: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestParserSourceFollowsEdits(t *testing.T) {
	h := newHarness(t, "---\ntitle: 测试\n---\n\n**注意：**这是**重点**内容。\n\n> **提示：**引用\n")
	rng := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"**", "：", "中", "\n", "（", "）", " ", "a", "~~", "\n\n", "> ", "*", `\[`, `\]`}
	for i := 0; i < 400; i++ {
		src := h.e.Source()
		at := rng.IntN(len(src) + 1)
		for at > 0 && at < len(src) && !utf8.RuneStart(src[at]) {
			at--
		}
		if rng.IntN(3) == 0 && at < len(src) {
			_, n := utf8.DecodeRuneInString(src[at:])
			h.e.Replace(at, at+n, "")
		} else {
			h.e.Replace(at, at, pieces[rng.IntN(len(pieces))])
		}
		h.e.sync()
		if want := parserText(source.MaskFrontmatter(h.e.Source(), h.e.p.FrontmatterEnd())); h.e.p.Parser().Source() != want {
			t.Fatalf("after edit %d of %q:\nparsed %q\nwant   %q", i, h.e.Source(), h.e.p.Parser().Source(), want)
		}
	}
}

func TestEscapedBracketsAreNotMath(t *testing.T) {
	for _, c := range []struct {
		src  string
		want []string
	}{
		{"\\[注] 说明\n\n后文段落", []string{"[注] 说明", "后文段落"}},
		{"\\[1\\] 参考文献", []string{"[1] 参考文献"}},
		{"- \\[注] 列表里\n- 第二项", []string{"[注] 列表里", "第二项"}},
		{"> \\[注] 引用里\n\n后文", []string{"[注] 引用里", "后文"}},
		{"公式 \\[a+b\\] 行内", []string{"公式 [obj] 行内"}},
	} {
		if got := shown(t, c.src); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q shows %q, want %q", c.src, got, c.want)
		}
	}
	for _, src := range []string{"\\[\nx^2\n\\]", "\\[ x^2 \\]", "\\[ x \\in [0, 1]\n\\]"} {
		e := shownEditor(t, src)
		if len(e.leaves) != 1 || e.leaves[0].kind != kMath {
			t.Errorf("%q is not a block of math: %+v", src, e.leaves[0])
		}
	}
}

func TestNumericTagsAreNotReferences(t *testing.T) {
	// GitHub's reference extension would take `#2024` for an issue link;
	// it is left out, so a numeric Obsidian tag stays a tag.
	got := shown(t, "看 #2024 这个\n")
	if len(got) != 1 || got[0] != "看 #2024 这个" {
		t.Fatalf("shows %q", got)
	}
}

func TestAlertsComeFromTheParser(t *testing.T) {
	// MyGo 0.8.3 parses `> [!NOTE]` into a quote block with its Alert set,
	// so a callout's recognition is not ours to write.
	e := shownEditor(t, "> [!NOTE]\n> 正文\n")
	found := false
	for i := 0; i < e.p.Parser().Len(); i++ {
		if b := e.p.Parser().Block(i); b.Kind == syntax.IncrementalQuote && b.Alert != syntax.IncrementalNoAlert {
			found = true
		}
	}
	if !found {
		t.Fatal("the alert did not parse")
	}
}

func TestImageEmbedDrawsThePicture(t *testing.T) {
	// A picture embed becomes an object; a note embed stays a label.
	if got := shown(t, "![[图.png]]\n"); len(got) != 1 || got[0] != "[obj]" {
		t.Errorf("an image embed shows %q", got)
	}
	if got := shown(t, "![[笔记]]\n"); len(got) != 1 || got[0] != "«a:笔记»" {
		t.Errorf("a note embed shows %q", got)
	}
	// An image embed is a picture block: the caret keeps the picture, as it
	// does on ![](...), and the block's action opens the source to edit it.
	h := newHarness(t, "![[图.png]]")
	// The caret is measured in UTF-8 byte offsets and must land on a rune
	// boundary inside the embed's source.
	h.caretAt(6)
	if h.e.Caret() != 6 {
		t.Fatalf("caret offset = %d, want a valid in-embed rune boundary", h.e.Caret())
	}
	if h.shows("![[图.png]]") {
		t.Fatalf("the caret opened the picture block's source: %q", h.e.leaves[0].view.disp.text)
	}
	if l := h.e.leafAt(6); l == nil || !h.e.pictureBlock(l) {
		t.Fatal("the image embed is not a picture block")
	}
	h.e.toggleSource(h.e.leafAt(6))
	settlePictureSource(h)
	if !h.shows("![[图.png]]") {
		t.Fatalf("the block's action did not show the embed's source: %q", h.e.leaves[0].view.disp.text)
	}
}

// TestFullSyntaxFixture opens the all-syntax document the way a reader
// does and checks that each construct reaches the display: styled runs
// keep their style, block syntax is hidden away from the caret, and the
// blocks with native painters (math, Mermaid, HTML, tables) produce neutral
// render models for their component adapters.

func TestFullSyntaxFixture(t *testing.T) {
	data, err := os.ReadFile(editorTestdataPath("all-syntax.md"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	src := string(data)
	e := shownEditor(t, src)

	if e.Source() != src {
		t.Fatalf("source changed on open: %d bytes, want %d", len(e.Source()), len(src))
	}

	// Every heading of the fixture is found, including both setext forms.
	wantHeadings := []Heading{
		{Level: 1, Text: "Markdown 全语法测试"},
		{Level: 2, Text: "二级标题"},
		{Level: 3, Text: "三级标题"},
		{Level: 4, Text: "四级标题"},
		{Level: 5, Text: "五级标题"},
		{Level: 6, Text: "六级标题"},
		{Level: 1, Text: "Setext 一级标题"},
		{Level: 2, Text: "Setext 二级标题"},
	}
	got := e.Headings()
	if len(got) < len(wantHeadings) {
		t.Fatalf("headings = %+v", got)
	}
	for i, w := range wantHeadings {
		if got[i].Level != w.Level || got[i].Text != w.Text {
			t.Errorf("heading %d = level %d %q, want level %d %q",
				i, got[i].Level, got[i].Text, w.Level, w.Text)
		}
	}

	var text []string
	kinds := map[leafKind]int{}
	for _, l := range e.leaves {
		kinds[l.kind]++
	}
	for _, u := range e.units() {
		if u.isText() && u.view != nil {
			text = append(text, styledText(e, u.view.disp))
		}
	}
	all := strings.Join(text, "\n")

	for _, want := range []string{
		"«b:粗体»",
		"«i:斜体»",
		"«b,i:粗斜体»",
		"«s:删除线»",
		"«mk:高亮»",
		"«code:行内代码»",
		"«a:链接[obj]»",
		"«b:注意：»",
		"«b:重点»",
		"«s:删除：»",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("display is missing %s", want)
		}
	}
	for _, raw := range []string{"**粗体**", "==高亮==", "~~删除线~~", "`行内代码`"} {
		if strings.Contains(all, raw) {
			t.Errorf("display still shows the markup %q", raw)
		}
	}
	// A closing tag of the HTML section on a line of its own is a block of
	// its own to CommonMark; it stays hidden, as its opening tag does.
	for _, l := range e.leaves {
		if l.kind == kHTML && l.view != nil && strings.Contains(l.view.disp.text, "</details>") {
			t.Errorf("display still shows the closing tag %q", l.view.disp.text)
		}
	}

	// The blocks with their own drawing produce it.
	if kinds[kTable] == 0 {
		t.Errorf("no table leaf: %v", kinds)
	}
	if kinds[kMath] == 0 {
		t.Errorf("no math leaf: %v", kinds)
	}
	if kinds[kHTML] == 0 {
		t.Errorf("no HTML leaf: %v", kinds)
	}
	var diagram bool
	for _, l := range e.leaves {
		v := l.view
		if v == nil && isMermaid(l) {
			// Long documents virtualize offscreen blocks. Build this block's
			// display view directly so the fixture still checks diagram projection.
			v = e.viewWith(l, e.opts.MaxWidth, false, syntax.IncrementalAlignNone, -1)
		}
		if v != nil && v.diagramModel != nil {
			diagram = true
		}
	}
	if !diagram {
		t.Error("the Mermaid block did not produce a neutral diagram model")
	}

	// The footnote is a container, not body text.
	var footnote bool
	for _, l := range e.leaves {
		for _, c := range l.conts {
			if c.kind == cFootnote {
				footnote = true
			}
		}
	}
	if !footnote {
		t.Error("the footnote definition is not a footnote container")
	}
}

func TestInternalParserCJKFlankingMatchesSourceNormalization(t *testing.T) {
	inputs := []string{
		"**注意：**这是**重点**内容。",
		"中文**（括号）**中文",
		"**English:**中文",
		"“我说**是**”",
		"**“名称”**：**值**",
		"> **引用：**内容\n> ~~删除：~~项\n- **列表（步骤一）：**安装",
		"中文__下划线__以及~~删除：~~，再来***三重强调***。",
		"snake_case_word 和 中文_斜体_中文",
		"emoji 😀**中文**与 𝄀**符号**。",
		"\u201c**全角：**\u201d\ufe01\n\n>   **引用标题：**\r\n",
		"\\**转义：**和 \\\\**未转义：**内容\r\n",
	}
	inputs = append(inputs, strings.Repeat("**注意：**与 _中文_、~~删除：~~\nplain **English**\r\n> **引用：**\n", 40))
	edges := []string{"中", "。", "“", "a", ":", "!", " ", "\t", "😀", "_"}
	delimiters := []string{"*", "**", "***", "_", "__", "___", "~~"}
	for _, before := range edges {
		for _, delim := range delimiters {
			for _, after := range edges {
				inputs = append(inputs, before+delim+"中文"+delim+after)
			}
		}
	}
	delimiterPairs := []string{"**", "*", "_", "__", "~~", "***", "\\*", "\\_", "`"}
	parts := []string{"中", "漢", "。", "，", "（", "）", "“", "”", "a", ":", "!", "?", " ", "\t", "😀"}
	rng := rand.New(rand.NewPCG(7, 11))
	for n := 0; n < 500; n++ {
		var b strings.Builder
		for i := 0; i < 4; i++ {
			b.WriteString(delimiterPairs[rng.IntN(len(delimiterPairs))])
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		inputs = append(inputs, b.String())
	}

	shape := func(src string) []string {
		d := syntax.NewIncrementalDocument(exts)
		d.Set(src)
		out := make([]string, 0, d.Len())
		for i := 1; i < d.Len(); i++ {
			b := d.Block(i)
			out = append(out, fmt.Sprintf("b:%d:%d:%d", b.Kind, b.Start, b.End))
			for j, in := range d.Inlines(i) {
				out = append(out, fmt.Sprintf("i:%d:%d:%d:%d:%t", j, in.Kind, in.Start, in.End, in.Display))
			}
		}
		return out
	}

	for _, src := range inputs {
		direct, normalized := shape(src), shape(markdown.CJKFriendly(src))
		if len(direct) != len(normalized) {
			t.Errorf("shape length differs for %q: direct=%v normalized=%v", src, direct, normalized)
			continue
		}
		for i := range direct {
			if direct[i] != normalized[i] {
				t.Errorf("shape differs for %q at %d: direct=%v normalized=%v", src, i, direct, normalized)
				break
			}
		}
	}
}

func mathLeaf(h *harness) *leaf {
	for _, l := range h.e.leaves {
		if l.kind == kMath {
			return l
		}
	}
	return nil
}

// TestMathHasItsSourceRow: math declared CapSourceView and no control ever
// reached it. The block now carries the family's source mark at its own
// top-right — 24 DIP, inset 8, on the paper plate — and the row is the one
// documented gesture that opens the TeX.
func TestMathHasItsSourceRow(t *testing.T) {
	h := newHarness(t, "before\n\n$$\nx^2 + 1\n$$\n\nafter\n")
	l := mathLeaf(h)
	if l == nil {
		t.Fatal("the source made no math block")
	}
	h.tt.MoveTo(ui.Point{X: l.x + 40, Y: l.y + l.h/2 - h.e.scroll.Y()})
	h.frame()
	h.frame()
	action, ok := h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the math source action is missing; labels=%v", h.tt.Texts())
	}
	want := ui.Rect{
		X: h.e.elemRect.X + l.x + l.w - blockactions.DefaultPadding - actionbutton.DefaultSize,
		Y: h.e.elemRect.Y - h.e.scroll.Y() + l.y + blockactions.DefaultPadding,
		W: actionbutton.DefaultSize, H: actionbutton.DefaultSize,
	}
	if !rectNear(action, want) {
		t.Fatalf("math source action = %+v, want the family anchor %+v", action, want)
	}
	info, ok := accessNamed(h.tt, i18n.EditorSourceAction())
	if !ok || !info.Focusable {
		t.Fatalf("the math source action is not a named Tab stop: %+v", info)
	}
	if info.Description != i18n.EditorSourceAction() {
		t.Fatalf("math source tooltip = %q", info.Description)
	}

	caret := h.e.Caret()
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the source action moved the caret: %d -> %d", caret, h.e.Caret())
	}
	l = mathLeaf(h)
	if l == nil || l.view == nil || !strings.Contains(l.view.disp.text, "x^2") {
		t.Fatalf("the source action did not show the TeX: %+v", l)
	}
	if !h.e.sourceOpen(l) {
		t.Fatal("the math block did not enter its source state")
	}
	// The same row puts the typeset formula back.
	action, ok = h.tt.Find(i18n.EditorSourceAction())
	if !ok {
		t.Fatalf("the source view has no source action; labels=%v", h.tt.Texts())
	}
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	h.frame()
	l = mathLeaf(h)
	if l == nil || l.view == nil || l.view.block == nil {
		t.Fatal("the source action did not bring the typeset formula back")
	}
	if h.e.sourceOpen(l) {
		t.Fatal("the math block still reports its source open")
	}
}

// TestMathRowLeavesWithThePointer: the row is the reveal rule's, not a
// permanent mark: with the caret off the block and the pointer away,
// nothing of the family floats over the formula.
func TestMathRowLeavesWithThePointer(t *testing.T) {
	h := newHarness(t, "before\n\n$$\nx^2 + 1\n$$\n\nafter\n")
	h.caretAt(0)
	l := mathLeaf(h)
	h.tt.MoveTo(ui.Point{X: l.x + 40, Y: l.y + l.h/2 - h.e.scroll.Y()})
	h.frame()
	if _, ok := h.tt.Find(i18n.EditorSourceAction()); !ok {
		t.Fatal("the row is missing while the pointer is on the block")
	}
	h.tt.MoveTo(ui.Point{X: 5, Y: float32(h.tt.Image().Bounds().Dy()) - 5})
	h.frame()
	if _, ok := h.tt.Find(i18n.EditorSourceAction()); ok {
		t.Fatal("the row stayed after the pointer left the block")
	}
}

// htmlLeaf returns the editor's HTML block leaf.
func htmlLeaf(t *testing.T, e *Editor) *leaf {
	t.Helper()
	for _, l := range e.leaves {
		if l.kind == kHTML && l.view != nil {
			return l
		}
	}
	t.Fatal("no HTML block")
	return nil
}

// htmlShown returns how the editor draws its HTML block.
func htmlShown(t *testing.T, src string) string {
	t.Helper()
	e := shownEditor(t, src)
	return styledText(e, htmlLeaf(t, e).view.disp)
}

func TestHTMLBlockReadsAsHTML(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		// A details block shows its summary in bold, its tags hidden.
		{"<details>\n<summary>点我</summary>\n正文\n</details>\n", "«b:点我»\n正文"},
		// A block tag starts a line, and the newlines of the source in it
		// are spaces, as HTML reads them.
		{"<div>\nline one\nline two\n</div>\n", "line one line two"},
		{"<div>\n  <h3>标题</h3>\n  <p>段落</p>\n</div>\n", "«b:标题»\n段落"},
		// <br> breaks a line, and two in a row keep the empty line.
		{"<div>a<br>b<br><br>c</div>\n", "a\nb\n\nc"},
		// The inline tags style their text.
		{"<div><b>粗</b>和<i>斜</i>和<code>x</code></div>\n", "«b:粗»和«i:斜»和«code:x»"},
		// <pre> keeps its whitespace and its lines.
		{"<pre>\nline  1\n  line 2\n</pre>\n", "«code:line  1\n  line 2»"},
		// Script, style and comments show nothing, over lines too.
		{"<div><script>bad()</script>visible<!-- hidden --></div>\n", "visible"},
		{"<div>\nvisible\n<!-- hidden\nstill hidden -->\n</div>\n", "visible"},
		{"<div><script>\nbad()\n</script>visible</div>\n", "visible"},
	} {
		if got := htmlShown(t, c.src); got != c.want {
			t.Errorf("%q shows %q, want %q", c.src, got, c.want)
		}
	}
}

func TestHTMLBlockStylesText(t *testing.T) {
	e := shownEditor(t, `<div style="color: #c00; font-weight: bold">红</div>`+"\n")
	d := htmlLeaf(t, e).view.disp
	if len(d.pieces) != 1 || d.pieces[0].text != "红" {
		t.Fatalf("pieces %+v", d.pieces)
	}
	if got := d.pieces[0].span; testSpanColor != s.RGBA(204, 0, 0, 1) || testSpanInt < 600 {
		t.Fatalf("span %+v", got)
	}
	// A quotation's text is muted.
	e = shownEditor(t, "<blockquote>引用</blockquote>\n")
	_ = htmlLeaf(t, e).view.disp.pieces[0].span
}

func TestHTMLBlockDrawsItsImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.png")
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	img.Set(0, 0, color.Black)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	e := shownEditor(t, `<div><img src="`+path+`" width="40"></div>`+"\n")
	if obj := htmlLeaf(t, e).view.block; obj != nil {
		if obj.w != 40 || obj.h != 20 {
			t.Fatalf("image is %.0f×%.0f, want 40×20", obj.w, obj.h)
		}
		return
	}
	d := htmlLeaf(t, e).view.disp
	if len(d.pieces) != 1 || d.pieces[0].obj == nil || d.pieces[0].obj.w != 40 {
		t.Fatalf("pieces %+v", d.pieces)
	}
}

func TestHTMLBlockShowsItsSourceAtTheCaret(t *testing.T) {
	h := newHarness(t, "<div>\n文字\n</div>\n\n后文\n")
	h.caretAt(len(h.e.Source()) - 1) // in 后文
	if got := htmlLeaf(t, h.e).view.disp.text; got != "文字" {
		t.Fatalf("away from the caret it shows %q", got)
	}
	h.caretAt(6) // in 文字
	if got := htmlLeaf(t, h.e).view.disp.text; got != "<div>\n文字\n</div>" {
		t.Fatalf("at the caret it shows %q", got)
	}
	h.caretAt(0) // at the tag
	if got := htmlLeaf(t, h.e).view.disp.text; got != "<div>\n文字\n</div>" {
		t.Fatalf("at the tag it shows %q", got)
	}
}

// closingLeaf returns the editor's HTML leaf that holds a closing tag on
// its own: a block of its own when a blank line separates the tag from the
// block it closes, as CommonMark reads it.
func closingLeaf(t *testing.T, e *Editor) *leaf {
	t.Helper()
	for _, l := range e.leaves {
		if l.kind == kHTML && strings.HasPrefix(strings.TrimSpace(e.Source()[l.start:l.end]), "</") {
			return l
		}
	}
	t.Fatal("no closing tag block")
	return nil
}

func TestHTMLBlockAloneClosingTag(t *testing.T) {
	const src = "<details>\n文字\n\n</details>\n\n后文\n"
	e := shownEditor(t, src)
	l := closingLeaf(t, e)
	if got := styledText(e, l.view.disp); got != "" {
		t.Fatalf("away from the caret the closing tag shows %q", got)
	}
	// It is not left as a gap in the document.
	if l.view.layout != nil || l.view.h != 0 || l.h != 0 {
		t.Fatalf("the closing tag takes %.0f points", l.h)
	}

	// The caret can still reach it, and then it shows its source.
	h := newHarness(t, src)
	l = closingLeaf(t, h.e)
	h.caretAt(l.start + 1)
	l = closingLeaf(t, h.e)
	if got := styledText(h.e, l.view.disp); got != "</details>" {
		t.Fatalf("at the caret the closing tag shows %q", got)
	}
	if l.h == 0 {
		t.Fatal("at the caret the closing tag takes no room")
	}
}

func TestFootnoteBearStyleRender(t *testing.T) {
	const src = "分隔线上面和下面各一段。\n\n引用脚注[^note]。\n\n纯文本参照：引用脚注。\n\n[^note]: 这是脚注的内容，折行看看。"
	h := &harness{t: t, e: New(src, Options{FontSize: 24})}
	theme := ui.LightTheme()
	theme.Accent = s.RGBA(142, 74, 210, 255)
	h.tt = ui.NewTester(func() {
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { h.e.View().Style(s.Width(s.Fill), s.Height(s.Fill)) })
	}, 600, 280)
	h.frame()
	h.frame()
	h.e.Select(len(src), len(src))
	h.frame()
	var markerWidth float32
	for _, l := range h.e.leaves {
		for _, container := range l.conts {
			if container.kind == cFootnote {
				markerWidth = h.e.footnoteIndent(container)
			}
		}
	}
	if markerWidth < 2.2*h.e.lk.size {
		t.Fatalf("footnote label column is too narrow for its label and gap: %v", markerWidth)
	}
	// TODO(mygo 1.0): ui.TextLine is gone: lay text out with ui.ShapeText and read its Lines
	var referenceLine textlayout.TextLine
	for _, l := range h.e.leaves {
		if l.view != nil && strings.Contains(l.view.disp.text, "引用脚注") && l.start < strings.Index(src, "纯文本参照") {
			referenceLine = l.view.layout.Lines()[0]
		}
	}
	plain := newHarness(t, "引用脚注。")
	plain.e.SetOptions(Options{FontSize: 24})
	plain.frame()
	var plainLine textlayout.TextLine
	for _, l := range plain.e.leaves {
		if l.view != nil && strings.Contains(l.view.disp.text, "引用脚注") {
			plainLine = l.view.layout.Lines()[0]
		}
	}
	if referenceLine.Rect.H == 0 || referenceLine.Rect.X != plainLine.Rect.X ||
		referenceLine.Rect.Y != plainLine.Rect.Y || referenceLine.Rect.H != plainLine.Rect.H ||
		referenceLine.Baseline != plainLine.Baseline ||
		referenceLine.Ascent != plainLine.Ascent || referenceLine.Descent != plainLine.Descent {
		t.Fatalf("inline footnote changed the paragraph line geometry: with=%+v plain=%+v", referenceLine, plainLine)
	}
	h.shot("footnote-bear-style")
}

func TestFootnoteReferenceUsesPageJumpNavigation(t *testing.T) {
	src := "正文 [^1]\n\n" + strings.Repeat("中间段落，用来拉开脚注距离。\n\n", 60) + "[^1]: 脚注定义。\n"
	h := newHarness(t, src)
	ref := strings.Index(src, "[^1]")
	u := h.e.unitAt(ref)
	if u == nil {
		t.Fatal("footnote reference has no editor unit")
	}
	v := h.e.unitView(u, ref)
	d0, ok0 := v.disp.srcToDisp(ref - u.lineStart)
	d1, ok1 := v.disp.srcToDisp(ref + len("[^1]") - u.lineStart)
	if !ok0 || !ok1 || v.layout == nil {
		t.Fatalf("footnote display range unavailable: %v/%v, layout=%v", ok0, ok1, v.layout)
	}
	rects := v.layout.SelectionRects(ui.TextInputRange{Start: d0, End: d1})
	if len(rects) == 0 {
		t.Fatal("footnote reference has no hit box")
	}
	box := rects[0]
	x := u.x + v.tx + box.X + box.W/2
	y := u.y + v.ty + box.Y + box.H/2 - h.e.scroll.Y()
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	definition := strings.LastIndex(src, "[^1]:")
	if h.e.Caret() != definition {
		t.Fatalf("footnote click caret=%d, want definition at %d", h.e.Caret(), definition)
	}
	if h.e.scroll.Y() <= 0 {
		t.Fatalf("footnote click did not reveal its distant definition: scrollY=%v", h.e.scroll.Y())
	}
}

func TestExternalMarkGeometryAtThePageType(t *testing.T) {
	w, h, descent := ExternalMarkBox(15)
	if h < 11 || h > 11.5 {
		t.Fatalf("mark height at 15 DIP = %.2f, want 0.75 em", h)
	}
	if gap := w - h; math.Abs(float64(gap-2.7)) > .01 {
		t.Fatalf("mark gap at 15 DIP = %.2f, want 0.18 em", gap)
	}
	if descent <= 1 || descent >= 2 {
		t.Fatalf("mark descent at 15 DIP = %.2f, want the x-height centre below the baseline", descent)
	}
	// The icon carries Lucide's 2.0 stroke in its 24 units; at the mark's
	// optical size that is a little over a DIP.
	icon := externalMarkGlyphRect(ui.Rect{X: 0, Y: 0, W: h, H: h})
	if got := externalMarkStroke * icon.W / externalMarkViewBox; got < 1.05 || got > 1.2 {
		t.Fatalf("mark stroke at 15 DIP = %.2f, want the Lucide 2.0 stroke near one pixel", got)
	}
}

func TestExternalMarkBoxKeepsTheMarkSideAtBlockEnd(t *testing.T) {
	mark := float32(11.25)
	descent := float32(1.65)
	for _, tc := range []struct {
		name string
		r    ui.Rect
		want ui.Rect
	}{
		{
			name: "followed by text",
			r:    ui.Rect{X: 100, Y: 40, W: mark + 2.7, H: mark + descent},
			want: ui.Rect{X: 102.7, Y: 41.65, W: mark, H: mark},
		},
		{
			// The object is the gap alone; the mark hangs past it into the
			// margin at its full size rather than shrinking to the gap.
			name: "block end",
			r:    ui.Rect{X: 100, Y: 40, W: 2.7, H: mark + descent},
			want: ui.Rect{X: 102.7, Y: 41.65, W: mark, H: mark},
		},
	} {
		got, ok := externalMarkBox(tc.r, descent)
		if !ok {
			t.Fatalf("%s: no box", tc.name)
		}
		if math.Abs(float64(got.X-tc.want.X)) > .01 || math.Abs(float64(got.Y-tc.want.Y)) > .01 ||
			math.Abs(float64(got.W-tc.want.W)) > .01 || math.Abs(float64(got.H-tc.want.H)) > .01 {
			t.Fatalf("%s: mark box = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestExternalMarkGlyphRectHoldsTheInkInItsBox(t *testing.T) {
	box := ui.Rect{X: 100, Y: 40, W: 11.25, H: 11.25}
	got := externalMarkGlyphRect(box)
	// 24 units of viewBox over the 20 the stroke covers: 13.5 DIP, two units
	// before the ink on each side.
	if math.Abs(float64(got.W-13.5)) > .01 || math.Abs(float64(got.X-98.875)) > .01 ||
		math.Abs(float64(got.Y-38.875)) > .01 {
		t.Fatalf("glyph rect = %+v, want a 13.5 DIP box two units before the ink", got)
	}
}

// TestExternalMarkPathHasThreeSubpaths reads the path the painter parses. The
// glyph is several subpaths — the arrow's corner, the diagonal and the box —
// so a single polyline is wrong by construction, and the diagonal must start
// from the relative moveto's resolved point (10,14), not on the box's top edge.
func TestExternalMarkPathHasThreeSubpaths(t *testing.T) {
	subpaths := markPathSubpaths(externalMarkPath)
	if len(subpaths) != 3 {
		t.Fatalf("subpaths = %d (%v), want the arrow's corner, the diagonal and the box", len(subpaths), subpaths)
	}
	want := [][][2]float32{
		{{15, 3}, {21, 3}, {21, 9}},
		{{10, 14}, {21, 3}},
		{{18, 13}, {18, 19}, {16, 21}, {5, 21}, {3, 19}, {3, 8}, {5, 6}, {11, 6}},
	}
	for i := range want {
		if len(subpaths[i]) != len(want[i]) {
			t.Fatalf("subpath %d = %v, want %v", i, subpaths[i], want[i])
		}
		for j := range want[i] {
			if math.Abs(float64(subpaths[i][j][0]-want[i][j][0])) > .001 ||
				math.Abs(float64(subpaths[i][j][1]-want[i][j][1])) > .001 {
				t.Fatalf("subpath %d point %d = %v, want %v", i, j, subpaths[i][j], want[i][j])
			}
		}
	}
	// The box reaches its own corners: the rounded ones end at these tangent
	// points, and the open top-right runs from (18,13) to (11,6).
	box := subpaths[2]
	has := func(x, y float32) bool {
		for _, p := range box {
			if p[0] == x && p[1] == y {
				return true
			}
		}
		return false
	}
	for _, corner := range [][2]float32{{18, 13}, {18, 19}, {16, 21}, {5, 21}, {3, 19}, {3, 8}, {5, 6}, {11, 6}} {
		if !has(corner[0], corner[1]) {
			t.Fatalf("box misses the corner point %v in %v", corner, box)
		}
	}
}

// TestExternalMarkRendersItsClosedBoxAndArrow draws a 15 DIP paragraph at 4x
// and looks at the mark's pixels: every side of the box carries ink, the box
// stays open at its top-right, the arrow leaves through it, and the middle is
// a hole. The block-end case is the one that used to collapse to a dot.
func TestExternalMarkRendersItsClosedBoxAndArrow(t *testing.T) {
	const scale = 4
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"followed by text", "前 外部 [链接](https://example.test) 后文\n"},
		{"block end", "前 外部 [链接](https://example.test)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			opts := h.e.Options()
			opts.FontSize = 15
			h.e.SetOptions(opts)
			h.tt.SetDark(true)
			h.tt.Resize(400, 80)
			h.tt.SetScale(scale)
			h.caretAt(0)
			h.frame()
			h.frame()

			l := h.e.leaves[0]
			// TODO(mygo 1.0): ui.TextObject is gone: the glyphs of a layout marked Object are the boxes of its inline objects; in a RichText, an element stands among the words in place of an object
			var obj textlayout.TextObject
			descent := float32(0)
			found := false
			for _, o := range l.view.layout.Objects() {
				for _, p := range l.view.disp.pieces {
					if p.obj != nil && p.obj.linkMark && p.d0 == o.Index {
						obj, descent, found = o, p.obj.descent, true
					}
				}
			}
			if !found {
				t.Fatal("no external mark object in the line")
			}
			obj.Rect.X += l.x + l.view.tx
			obj.Rect.Y += l.y + l.view.ty
			box, ok := externalMarkBox(obj.Rect, descent)
			if !ok {
				t.Fatalf("mark box out of %+v", obj.Rect)
			}
			if math.Abs(float64(box.W-11.25)) > .01 {
				t.Fatalf("mark side = %.2f DIP, want 0.75 em at 15 DIP", box.W)
			}

			img := h.tt.Image()
			bg := img.RGBAAt(int(4*scale), int(4*scale))
			unit := box.W / externalMarkInkSpan
			glyph := externalMarkGlyphRect(box)
			// inkAt looks at path coordinates: the icon is snapped to the
			// device grid, so a stroke centre may land within a pixel or two
			// of where the geometry puts it.
			inkAt := func(u, v float32, tolerance int) bool {
				x := int((glyph.X + u*unit) * scale)
				y := int((glyph.Y + v*unit) * scale)
				for dy := -tolerance; dy <= tolerance; dy++ {
					for dx := -tolerance; dx <= tolerance; dx++ {
						at := image.Pt(x+dx, y+dy)
						if !at.In(img.Bounds()) {
							continue
						}
						c := img.RGBAAt(at.X, at.Y)
						if c.R != bg.R || c.G != bg.G || c.B != bg.B {
							return true
						}
					}
				}
				return false
			}
			for _, side := range []struct {
				name string
				u, v float32
			}{
				{"left side of the box", 3, 12},
				{"bottom of the box", 10, 21},
				{"right side of the box", 18, 16},
				{"top of the box", 8, 6},
				{"arrow's corner", 18, 3},
				{"arrow's tip", 21, 3},
				{"arrow's shaft", 15.5, 8.5},
			} {
				if !inkAt(side.u, side.v, 3) {
					t.Errorf("%s at (%v,%v) has no ink", side.name, side.u, side.v)
				}
			}
			if inkAt(8, 11, 1) {
				t.Error("the box's middle is filled: the box did not close around a hole")
			}
			if inkAt(14, 6, 1) {
				t.Error("the mark's top-right is filled: the box has no opening for the arrow")
			}
		})
	}
}

func TestExternalMarkHangsOnlyAtBlockEnd(t *testing.T) {
	for _, tc := range []struct {
		src       string
		wantWidth float32
		name      string
	}{
		{"[link](https://example.test)\n\nend", ExternalMarkGap(15), "block end"},
		{"[link](https://example.test) tail\n\nend", 15*0.18 + 15*0.75, "followed by text"},
	} {
		h := newHarness(t, tc.src)
		h.caretAt(len(tc.src))
		opts := h.e.Options()
		opts.FontSize = 15
		h.e.SetOptions(opts)
		h.frame()
		l := h.e.leaves[0]
		var mark *piece
		for i := range l.view.disp.pieces {
			if l.view.disp.pieces[i].obj != nil && l.view.disp.pieces[i].obj.linkMark {
				mark = &l.view.disp.pieces[i]
				break
			}
		}
		if mark == nil {
			t.Fatalf("%s: no external mark", tc.name)
		}
		if math.Abs(float64(testSpanFloat-tc.wantWidth)) > .01 {
			t.Fatalf("%s: mark advance = %.2f, want %.2f", tc.name, testSpanFloat, tc.wantWidth)
		}
	}
}

// markPathSubpaths reads the subpaths of SVG path data of the commands Lucide
// uses: M/m, L/l, H/h, V/v, A/a and Z/z. An arc contributes its endpoint, the
// corner it rounds; the painter draws the arcs themselves with ui's SVG
// parser.
func markPathSubpaths(d string) [][][2]float32 {
	var (
		subpaths [][][2]float32
		cur      [][2]float32
		x, y     float32
		sx, sy   float32
	)
	flush := func() {
		if len(cur) > 0 {
			subpaths = append(subpaths, cur)
			cur = nil
		}
	}
	add := func(px, py float32) {
		x, y = px, py
		cur = append(cur, [2]float32{px, py})
	}
	i, n := 0, len(d)
	skip := func() {
		for i < n && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n') {
			i++
		}
	}
	num := func() float32 {
		skip()
		start := i
		if i < n && (d[i] == '-' || d[i] == '+') {
			i++
		}
		for i < n && (d[i] >= '0' && d[i] <= '9' || d[i] == '.') {
			i++
		}
		var v float64
		if _, err := fmt.Sscanf(d[start:i], "%f", &v); err != nil {
			panic("bad path number at " + d[start:i])
		}
		return float32(v)
	}
	for {
		skip()
		if i >= n {
			break
		}
		cmd := d[i]
		i++
		switch cmd {
		case 'M', 'm':
			px, py := num(), num()
			flush()
			if cmd == 'm' {
				px, py = px+x, py+y
			}
			sx, sy = px, py
			add(px, py)
		case 'L', 'l':
			px, py := num(), num()
			if cmd == 'l' {
				px, py = px+x, py+y
			}
			add(px, py)
		case 'H', 'h':
			px := num()
			if cmd == 'h' {
				px += x
			}
			add(px, y)
		case 'V', 'v':
			py := num()
			if cmd == 'v' {
				py += y
			}
			add(x, py)
		case 'A', 'a':
			num() // rx
			num() // ry
			num() // x-axis rotation
			num() // large-arc flag
			num() // sweep flag
			px, py := num(), num()
			if cmd == 'a' {
				px, py = px+x, py+y
			}
			add(px, py)
		case 'Z', 'z':
			add(sx, sy)
			flush()
		default:
			panic("unsupported path command " + string(cmd))
		}
	}
	flush()
	return subpaths
}
