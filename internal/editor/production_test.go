package editor

import (
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	"github.com/wheregrassdreams/tarn/editor/ports"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/editor/navigationrail"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func renderEditorFrame(e *Editor) {
	e.View()
	e.DrawPageChrome()
}

func TestProductionEditorViewRendersAndDisposesOnce(t *testing.T) {
	closed := 0
	value := New("hello", Options{OnClose: func() { closed++ }})
	if err := value.Session.SetSelection(editormodel.Selection{Anchor: len(value.Source()), Head: len(value.Source())}); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { renderEditorFrame(value) })
	}, 1000, 700)
	tester.Frame()
	value.Focus()
	tester.Frame()
	tester.Type("!")
	tester.Frame()
	if got, want := value.Session.Source(), "hello!"; got != want {
		t.Fatalf("production editor source = %q, want %q", got, want)
	}
	value.Dispose()
	value.Dispose()
	tester.Frame()
	if closed != 1 {
		t.Fatalf("OnClose calls = %d, want 1", closed)
	}
}

func TestProductionEditorContentTranslatesVimInputThroughSession(t *testing.T) {
	value := New("abc", Options{})
	value.SetKeymap("vim")
	content := value
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { renderEditorFrame(content) })
	}, 1000, 700)
	tester.Frame()
	value.Focus()
	tester.Frame()
	tester.Type("l")
	tester.Type("i")
	tester.Type("X")
	tester.KeyPress(0, ui.KeyEscape)
	tester.Frame()
	if got, want := value.Session.Source(), "aXbc"; got != want {
		t.Fatalf("source after Vim input = %q, want %q", got, want)
	}
}

func TestProductionEditorContentPaintsNeutralDiagramModel(t *testing.T) {
	source := "```mermaid\ngraph LR\nA[one] --> B[two]\n```\n\nend"
	value := New(source, Options{})
	if err := value.Session.SetSelection(editormodel.Selection{Anchor: len(source), Head: len(source)}); err != nil {
		t.Fatal(err)
	}
	content := value
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { renderEditorFrame(content) })
	}, 1000, 700)
	tester.Frame()
	tester.Frame()
	if len(content.diagrams) == 0 {
		t.Fatal("production editor did not send its neutral diagram model to the component painter")
	}
}

func TestProductionEditorContentRendersNeutralMathRaster(t *testing.T) {
	source := "$$\n\\sum_{k=1}^{7} k^2\n$$\n\nend"
	if _, ok := texmath.TypesetCached("\\sum_{k=1}^{7} k^2", 19.2, true); !ok {
		t.Fatal("math fixture did not typeset")
	}
	value := New(source, Options{})
	if err := value.Session.SetSelection(editormodel.Selection{Anchor: len(source), Head: len(source)}); err != nil {
		t.Fatal(err)
	}
	content := value
	drawn := 0
	value.SetMathRenderer(func(p *ui.Painter, r ui.Rect, raster *texmath.Raster, dark bool, font string) {
		drawn++
		media.DrawMathRaster(p, r, raster, dark, font)
	})
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { renderEditorFrame(content) })
	}, 1000, 700)
	tester.Frame()
	tester.Frame()
	if drawn == 0 {
		t.Fatal("production editor did not send a neutral math raster to the component renderer")
	}
}

func TestProductionEditorContentPaintsInlineMathPreviewFromNeutralFrame(t *testing.T) {
	const source = "当 $A=\\frac{1}{2}$ 时\n\n> 函数要求 domain 中的每一个元素都映射到 codomain。\n> 第二行引用文字。\n"
	theme := ui.DarkTheme()
	value := New(source, Options{FontSize: 16})
	if err := value.Session.SetSelection(editormodel.Selection{Anchor: len("当 $A"), Head: len("当 $A")}); err != nil {
		t.Fatal(err)
	}
	content := value
	tester := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { renderEditorFrame(content) })
	}, 1000, 700)
	tester.Frame()
	value.Focus()
	tester.Frame()
	frame, ok := value.InlineMathPreview()
	if !ok || frame.Raster == nil || frame.Failed {
		t.Fatalf("production inline math snapshot = %+v, ok=%v", frame, ok)
	}
	viewport := ui.Rect{X: frame.Viewport.X, Y: frame.Viewport.Y, W: frame.Viewport.W, H: frame.Viewport.H}
	anchor := ui.Rect{X: frame.Anchor.X, Y: frame.Anchor.Y, W: frame.Anchor.W, H: frame.Anchor.H}
	card, ok := media.MathPreviewBounds(viewport, anchor, frame.Width+24, frame.Height+24)
	if !ok {
		t.Fatal("production inline math card is outside the visible viewport")
	}
	img := tester.Image()
	matched, total := 0, 0
	for y := int(card.Y) + 4; y < int(card.Y+card.H)-4; y++ {
		for x := int(card.X) + 4; x < int(card.X+card.W)-4; x++ {
			total++
			pixel := img.RGBAAt(x, y)
			if pixel.R == theme.Background.R && pixel.G == theme.Background.G && pixel.B == theme.Background.B {
				matched++
			}
		}
	}
	if matched*100 < total*70 {
		t.Fatalf("production preview surface is translucent/occluded: %d of %d opaque surface pixels", matched, total)
	}
}

func TestMathPreviewBounds(t *testing.T) {
	view := ui.Rect{X: 100, Y: 50, W: 400, H: 300}
	for _, tc := range []struct {
		name           string
		anchor         ui.Rect
		w, h           float32
		visible, above bool
	}{
		{"below", ui.Rect{X: 120, Y: 80, W: 2, H: 20}, 200, 60, true, false},
		{"flip", ui.Rect{X: 480, Y: 300, W: 2, H: 20}, 200, 60, true, true},
		{"oversize", ui.Rect{X: 120, Y: 100, W: 2, H: 20}, 900, 900, true, false},
		{"scrolled out", ui.Rect{X: 120, Y: 10, W: 2, H: 20}, 200, 60, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, ok := media.MathPreviewBounds(view, tc.anchor, tc.w, tc.h)
			if ok != tc.visible {
				t.Fatalf("visible=%v", ok)
			}
			if !ok {
				return
			}
			if r.X < view.X || r.Y < view.Y || r.X+r.W > view.X+view.W || r.Y+r.H > view.Y+view.H {
				t.Fatalf("outside viewport: %+v", r)
			}
			if tc.above && r.Y+r.H > tc.anchor.Y {
				t.Fatalf("did not flip: %+v", r)
			}
		})
	}
}

func TestProductionHeadingRailOwnsHoverScrollAndJump(t *testing.T) {
	var source strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&source, "## Heading %d\n\n", i)
		for j := 0; j < 12; j++ {
			fmt.Fprintf(&source, "Paragraph %d.%d keeps the document tall enough to scroll.\n\n", i, j)
		}
	}
	text := source.String()
	value := New(text, Options{})
	if err := value.Session.SetSelection(editormodel.Selection{Anchor: 0, Head: 0}); err != nil {
		t.Fatal(err)
	}
	content := value
	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { renderEditorFrame(content) })
	}, 900, 420)
	tester.Frame()
	rail := content.rail.Snapshot()
	if rail.Rect.W == 0 || rail.Rect.H == 0 {
		t.Fatal("heading rail was not rendered for a scrollable document")
	}
	if rail.Active != 0 {
		t.Fatalf("initial rail selection = %d, want first heading", rail.Active)
	}
	var pitch float32
	ys := navigationrail.Positions(nil, 8, rail.Rect.H, &pitch)
	point := 3
	x := rail.Rect.X + rail.Rect.W/2
	y := rail.Rect.Y + ys[point]
	caretBefore := value.Caret()
	tester.MoveTo(ui.Point{X: x, Y: y})
	tester.Frame()
	if got := content.rail.Snapshot().Hover; got != point {
		t.Fatalf("hovered heading index = %d, want %d", got, point)
	}
	preview := value.HeadingRailPreview(point)
	if preview.Title != "Heading 3" || !strings.Contains(preview.Excerpt, "Paragraph 3.0") {
		t.Fatalf("rail preview = %+v, want hovered heading and section excerpt", preview)
	}
	if value.Caret() != caretBefore {
		t.Fatal("hovering the rail changed the editor caret")
	}
	tester.ClickAt(ui.Point{X: x, Y: y})
	for i := 0; i < 3; i++ {
		tester.Frame()
	}
	wantCaret := strings.Index(text, "## Heading 3") + len("## ")
	if got := value.Caret(); got != wantCaret {
		t.Fatalf("rail click caret = %d, want heading offset %d", got, wantCaret)
	}
	if got := content.rail.Snapshot().Active; got != point {
		t.Fatalf("rail active heading after jump = %d, want %d", got, point)
	}

	narrow := New(text, Options{})
	narrowContent := narrow
	narrowTester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { renderEditorFrame(narrowContent) })
	}, 48, 180)
	narrowTester.Frame()
	if rail := narrowContent.rail.Snapshot(); rail.Rect.W != 0 {
		t.Fatalf("narrow window still shows heading rail: %+v", rail.Rect)
	}
}

type editorTestLocalFiles struct{}

func (editorTestLocalFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }
func (editorTestLocalFiles) ReadFile(path string) ([]byte, error)  { return os.ReadFile(path) }
func (editorTestLocalFiles) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

func editorTestOptions(opts Options) Options {
	if opts.ImageLocalFiles == nil {
		opts.ImageLocalFiles = editorTestLocalFiles{}
	}
	return opts
}

// harness runs an editor in a headless workspaceui.
type harness struct {
	t    *testing.T
	e    *Editor
	tt   *ui.Tester
	clip transfer.Data
	rev  *ui.Signal[uint64]
}

func newHarness(t *testing.T, src string) *harness {
	t.Helper()
	h := &harness{t: t}
	h.e = New(src, editorTestOptions(Options{
		FontSize:    16,
		Placeholder: "开始写作…",
		ReadClipboard: func() transfer.Data {
			return h.clip
		},
		WriteClipboard: func(d transfer.Data) { h.clip = d },
	}))
	h.tt = h.tester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			h.e.View().Style(style.Grow(1))
		})
	}, 1000, 700)
	h.tt.Frame()
	h.tt.Frame()
	h.focus()
	return h
}

// focus clicks into the editor so that it takes the keyboard.
func (h *harness) focus() {
	h.e.Focus()
	h.tt.Frame()
	h.tt.Frame()
}

// tester mounts a view that rebuilds whenever frame bumps the harness revision.
func (h *harness) tester(view func(), width, height float32) *ui.Tester {
	if h.rev == nil {
		h.rev = ui.NewSignal(uint64(0))
	}
	return ui.NewTester(func() {
		ui.Dynamic(func() {
			h.rev.Get()
			view()
		})
	}, width, height)
}

// frame runs a frame.
func (h *harness) frame() {
	if h.rev == nil {
		h.tt.Frame()
		return
	}
	h.rev.Update(func(v uint64) uint64 { return v + 1 })
	h.tt.Frame()
}

// caretAt puts the caret at off, as a click would.
func (h *harness) caretAt(off int) {
	h.e.dropPhantom()
	h.e.setSessionSelection(off, off)
	h.e.wantReveal = true
	h.frame()
}

// typ types text.
func (h *harness) typ(s string) {
	h.tt.Type(s)
	h.frame()
	h.assertNoOpenEditBatch("type")
}

// key presses a key.
func (h *harness) key(mods ui.Modifiers, k ui.Key) {
	h.tt.Key(mods, k)
	h.frame()
	h.assertNoOpenEditBatch("key")
}

func (h *harness) assertNoOpenEditBatch(action string) {
	h.t.Helper()
	if h.e.editBatch != nil {
		h.t.Fatalf("%s left an editor transaction open across input events", action)
	}
}

// want checks the source.
func (h *harness) want(src string) {
	h.t.Helper()
	if got := h.e.Source(); got != src {
		h.t.Fatalf("source = %q, want %q", got, src)
	}
}

// shot writes the window to a PNG in the test's output directory, for a
// look at what it draws.
func (h *harness) shot(name string) {
	dir := os.Getenv("MDEDIT_SHOTS")
	if dir == "" {
		return
	}
	h.frame()
	img := h.tt.Image()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		h.t.Fatal(err)
	}
}

const sample = `# Muse 编辑器

这是一个 **所见即所得** 的 *Markdown* 编辑器，支持 ` + "`行内代码`" + `、[链接](https://example.com) 和 ~~删除线~~。

## 列表

- 第一项
- 第二项
  - 嵌套项
- [ ] 待办
- [x] 已完成

1. 有序一
2. 有序二

> 引用的文字
> 第二行

` + "```go\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```" + `

$$
E = mc^2
$$

| 名称 | 数量 |
| :-- | --: |
| 苹果 | 3 |
| 香蕉 | 12 |

---

行内公式 $a^2+b^2=c^2$ 结束。
`

func TestRenderSample(t *testing.T) {
	h := newHarness(t, sample)
	h.shot("sample")
	if len(h.e.leaves) < 10 {
		t.Fatalf("leaves = %d", len(h.e.leaves))
	}
	for _, l := range h.e.leaves {
		if l.h <= 0 && l.kind != kTable {
			t.Errorf("leaf %v at %d has no height", l.kind, l.start)
		}
	}
}

func TestTypeInEmptyDocument(t *testing.T) {
	h := newHarness(t, "")
	h.shot("empty")
	h.typ("# Hello")
	h.want("# Hello")
	h.key(0, ui.KeyEnter)
	h.typ("world")
	h.want("# Hello\nworld")
	h.shot("typed")
}

func TestTypingAtCaret(t *testing.T) {
	h := newHarness(t, "hello world")
	h.caretAt(5)
	h.typ(",")
	h.want("hello, world")
	h.key(0, ui.KeyBackspace)
	h.want("hello world")
}

func TestEnterSplitsParagraph(t *testing.T) {
	h := newHarness(t, "hello world")
	h.caretAt(5)
	h.key(0, ui.KeyEnter)
	h.want("hello\nworld")
	if !strings.HasPrefix(h.e.Source()[h.e.Caret():], "world") {
		t.Fatalf("caret at %d", h.e.Caret())
	}
}

func TestEnterAtTheEndOpensALine(t *testing.T) {
	// Enter is one line break, as it is in the file: the caret goes to the
	// line it opened, and typing writes it there.
	h := newHarness(t, "one\n\ntwo\n")
	h.caretAt(3)
	h.key(0, ui.KeyEnter)
	h.want("one\n\n\ntwo\n")
	if h.e.phantom != nil {
		t.Fatal("Enter at the end left a phantom paragraph")
	}
	if l := h.e.leafAt(h.e.Caret()); l == nil || l.kind != kBlank {
		t.Fatalf("the caret is not on the line Enter opened: %+v", l)
	}
	h.typ("x")
	// The caret is on the line Enter opened, right below "one".
	h.want("one\nx\n\ntwo\n")
}

func TestRepeatedEnterKeepsBlankLines(t *testing.T) {
	h := newHarness(t, "one\n\ntwo\n")
	h.caretAt(3)
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyEnter)
	h.want("one\n\n\n\n\ntwo\n")
	h.typ("x")
	h.want("one\n\n\nx\n\ntwo\n")
	// The text comes back first, then each line Enter opened.
	h.key(ui.Cmd, ui.KeyZ)
	h.want("one\n\n\n\n\ntwo\n")
	if h.e.Caret() != 6 {
		t.Fatalf("undo of the text: caret %d", h.e.Caret())
	}
	h.key(ui.Cmd, ui.KeyZ)
	h.want("one\n\n\n\ntwo\n")
	if h.e.Caret() != 5 {
		t.Fatalf("undo of a line Enter opened: caret %d", h.e.Caret())
	}
}

func TestRepeatedEnterAboveAParagraph(t *testing.T) {
	// Two Enters at the start of the first line leave two empty lines above
	// it, and the caret on the second.
	h := newHarness(t, "one\n")
	h.caretAt(0)
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyEnter)
	h.want("\n\none\n")
	h.typ("x")
	h.want("\nx\none\n")
}

func TestListEnter(t *testing.T) {
	h := newHarness(t, "- a")
	h.caretAt(3)
	h.key(0, ui.KeyEnter)
	h.want("- a\n- ")
	h.typ("b")
	h.want("- a\n- b")
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyEnter)
	h.typ("p")
	h.want("- a\n- b\n\np")
}

func TestOrderedListEnterIncrements(t *testing.T) {
	h := newHarness(t, "1. a")
	h.caretAt(4)
	h.key(0, ui.KeyEnter)
	h.want("1. a\n2. ")
}

func TestBackspaceHeadingToParagraph(t *testing.T) {
	h := newHarness(t, "## Title")
	h.caretAt(3)
	h.key(0, ui.KeyBackspace)
	h.want("Title")
}

func TestBackspaceJoinsParagraphs(t *testing.T) {
	// The caret at the start of a paragraph takes the break before it, one
	// at a time: the blank line between them goes first.
	h := newHarness(t, "one\n\ntwo")
	h.caretAt(5)
	h.key(0, ui.KeyBackspace)
	h.want("one\ntwo")
	h.key(0, ui.KeyBackspace)
	h.want("onetwo")
}

func TestBoldShortcut(t *testing.T) {
	h := newHarness(t, "make this bold")
	h.e.Select(10, 14)
	h.frame()
	h.key(ui.Cmd, ui.KeyB)
	h.want("make this **bold**")
	h.key(ui.Cmd, ui.KeyB)
	h.want("make this bold")
}

func TestMarkersRevealAtCaret(t *testing.T) {
	h := newHarness(t, "a **b** c")
	h.caretAt(0)
	l := h.e.leaves[0]
	if strings.Contains(l.view.disp.text, "*") {
		t.Fatalf("markers show away from the caret: %q", l.view.disp.text)
	}
	h.caretAt(4)
	l = h.e.leaves[0]
	if !strings.Contains(l.view.disp.text, "**") {
		t.Fatalf("markers hidden at the caret: %q", l.view.disp.text)
	}
}

func TestArrowsWalkThroughMarkers(t *testing.T) {
	h := newHarness(t, "x**b**y")
	h.caretAt(0)
	var seen []int
	for i := 0; i < 7; i++ {
		h.key(0, ui.KeyRight)
		seen = append(seen, h.e.Caret())
	}
	want := []int{1, 2, 3, 4, 5, 6, 7}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("carets = %v, want %v", seen, want)
		}
	}
}

func TestArrowsCrossBlocks(t *testing.T) {
	// Right leaves the line for the next line of the document — the blank
	// one — and the paragraph comes after it.
	h := newHarness(t, "# One\n\ntwo")
	h.caretAt(5)
	h.key(0, ui.KeyRight)
	if h.e.Caret() != 6 {
		t.Fatalf("caret = %d, want the blank line at 6", h.e.Caret())
	}
	h.key(0, ui.KeyRight)
	if h.e.Caret() != 7 {
		t.Fatalf("caret = %d, want 7", h.e.Caret())
	}
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 6 {
		t.Fatalf("caret = %d, want the blank line at 6", h.e.Caret())
	}
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 5 {
		t.Fatalf("caret = %d, want 5", h.e.Caret())
	}
	h.key(0, ui.KeyDown)
	if h.e.Caret() != 6 {
		t.Fatalf("down: caret = %d, want the blank line at 6", h.e.Caret())
	}
	h.key(0, ui.KeyDown)
	if h.e.Caret() < 7 {
		t.Fatalf("down: caret = %d", h.e.Caret())
	}
	h.key(0, ui.KeyUp)
	if h.e.Caret() != 6 {
		t.Fatalf("up: caret = %d, want the blank line at 6", h.e.Caret())
	}
}

func TestCodeFenceAutoCloses(t *testing.T) {
	h := newHarness(t, "")
	h.typ("```")
	h.want("```\n\n```")
	h.typ("go")
	h.key(0, ui.KeyEnter)
	h.typ("x := 1")
	h.want("```go\nx := 1\n```")
	h.shot("code")
}

func TestMathBlockShortcut(t *testing.T) {
	h := newHarness(t, "")
	h.typ("$$")
	h.want("$$\n\n$$")
	h.typ("x^2")
	h.want("$$\nx^2\n$$")
}

func TestTableShortcutAndTab(t *testing.T) {
	h := newHarness(t, "")
	h.typ("| a | b |")
	h.key(0, ui.KeyEnter)
	h.want("| a | b |\n| --- | --- |\n|   |   |")
	h.typ("1")
	h.key(0, ui.KeyTab)
	h.typ("2")
	if got := h.e.Source(); !strings.Contains(got, "1") || !strings.Contains(got, "2") {
		t.Fatalf("source = %q", got)
	}
	h.shot("table")
}

func TestUndoRedo(t *testing.T) {
	h := newHarness(t, "abc")
	h.caretAt(3)
	h.typ("def")
	h.want("abcdef")
	h.key(ui.Cmd, ui.KeyZ)
	h.want("abc")
	h.key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.want("abcdef")
}

func TestCompose(t *testing.T) {
	h := newHarness(t, "前文")
	h.caretAt(len("前文"))
	h.tt.Compose("ni", 2)
	h.frame()
	h.want("前文")
	h.tt.Compose("", 0)
	h.tt.Type("你")
	h.frame()
	h.want("前文你")
}

func TestCopyPaste(t *testing.T) {
	h := newHarness(t, "one **two** three")
	h.e.Select(4, 11)
	h.frame()
	h.key(ui.Cmd, ui.KeyC)
	if b, _ := h.clip.Read(transfer.Text); string(b) != "**two**" {
		t.Fatalf("copied %q", b)
	}
	h.caretAt(len(h.e.Source()))
	h.key(ui.Cmd, ui.KeyV)
	h.want("one **two** three**two**")
}

func TestTaskToggleByClick(t *testing.T) {
	h := newHarness(t, "- [ ] todo")
	l := h.e.leaves[0]
	x := h.e.colX + h.e.lk.size*itemIndent - h.e.lk.size*0.9
	y := l.y + h.e.lk.size*0.8
	h.tt.ClickAt(ui.Point{X: x, Y: y + 0})
	h.frame()
	h.want("- [x] todo")
}

func TestQuoteEnterExits(t *testing.T) {
	h := newHarness(t, "> quoted")
	h.caretAt(len("> quoted"))
	h.key(0, ui.KeyEnter)
	h.typ("more")
	h.want("> quoted\n> more")
	// A second Enter on the empty line of the quotation leaves it.
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyEnter)
	h.typ("out")
	h.want("> quoted\n> more\n\nout")
}

func TestHeadingShortcuts(t *testing.T) {
	h := newHarness(t, "title")
	h.caretAt(2)
	h.key(ui.Cmd, ui.Key2)
	h.want("## title")
	h.key(ui.Cmd, ui.Key0)
	h.want("title")
}

func TestPendingHashShowsAsText(t *testing.T) {
	h := newHarness(t, "")
	h.typ("#")
	h.want("#")
	if l := h.e.leaves[0]; !l.pending {
		t.Fatalf("# alone is not pending: %+v", l.kind)
	}
	h.typ(" x")
	h.want("# x")
	if l := h.e.leaves[0]; l.kind != kHeading || l.pending {
		t.Fatal("# x is not a heading")
	}
}

func TestSelectAllDelete(t *testing.T) {
	h := newHarness(t, "# a\n\nb\n\n- c")
	h.key(ui.Cmd, ui.KeyA)
	h.key(0, ui.KeyBackspace)
	h.want("")
	h.typ("new")
	h.want("new")
}

// testText is the editor's self-contained default Text; tests that check
// labels use it instead of importing Tarn's i18n catalog.
var testText = provider.Text{}

// wikiProviderFunc adapts test callbacks to ports.WikiLinkProvider.
type wikiProviderFunc struct {
	suggestions func(query string) []ports.WikiSuggestion
	linkText    func(target string, catalogue []string) string
	linkTexts   func(catalogue []string) map[string]string
}

func (p wikiProviderFunc) Suggestions(query string) []ports.WikiSuggestion {
	if p.suggestions == nil {
		return nil
	}
	return p.suggestions(query)
}

func (p wikiProviderFunc) LinkText(target string, catalogue []string) string {
	if p.linkText != nil {
		return p.linkText(target, catalogue)
	}
	return defaultWikiLinkText(target, catalogue)
}

func (p wikiProviderFunc) LinkTexts(catalogue []string) map[string]string {
	if p.linkTexts != nil {
		return p.linkTexts(catalogue)
	}
	return defaultWikiLinkTexts(catalogue)
}
