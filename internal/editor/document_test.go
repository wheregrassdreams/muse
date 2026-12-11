package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/source"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDocumentHeaderScrollsWithPage(t *testing.T) {
	e := New(strings.Repeat("body paragraph\n\n", 80), Options{HeaderHeight: 60})
	var h ui.Handle
	var headerY float32
	opts := e.Options()
	opts.Header = func(c *ui.Context) { ui.Text(c, "Page title").Bind(&h); headerY = h.Bounds(c).Y }
	e.SetOptions(opts)
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { e.View(c).Grow(1) }) }, 800, 600)
	tt.Frame()
	tt.Frame()
	before := headerY
	tt.Wheel(500, 400, 0, 180)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if e.scroll.Y <= 0 || headerY >= before-20 {
		t.Fatalf("header fixed: before=%v after=%v scroll=%v", before, headerY, e.scroll.Y)
	}
}

// TestRandomKeysKeepTheDocumentSound presses keys at random and checks what
// must hold after every one of them: the caret is a byte of the source, the
// leaves are whole, they come in order, no two lines share an offset, and
// what the view shows is text.
//
// It is the shape of the model, not the behaviour of a key, so it holds for
// every edit — which is what a bug in the model breaks.
func TestRandomKeysKeepTheDocumentSound(t *testing.T) {
	seeds := []string{
		"",
		"\n",
		"\n\n\n",
		"   \n",
		"a",
		"a\n\nb",
		"%%注释%% 正文",
		"正文前 %%这是注释%% 正文后",
		"> quote\n>\n> more",
		"- item\n\n- two",
		"# head\n\npara",
		"```\ncode\n```",
		"%%a%%\n%%b%%",
		"%%\n块注释\n%%\n后文",
		"| a | b |\n| --- | --- |\n| %%c%% x | y |",
		"---\ntitle: x\n---\n\n正文",
		"- %%c%% x\n\n  y",
		"正文\r\n第二行\r\n",
		"> > %%c%% 引用\n> >\n> > 更多",
	}
	rng := rand.New(rand.NewPCG(11, 12))
	for _, src := range seeds {
		h := newHarness(t, src)
		for step := 0; step < 120; step++ {
			switch rng.IntN(11) {
			case 0:
				h.key(0, ui.KeyEnter)
			case 1:
				h.key(0, ui.KeyBackspace)
			case 2:
				h.key(0, ui.KeyDelete)
			case 3:
				h.key(0, ui.KeyLeft)
			case 4:
				h.key(0, ui.KeyRight)
			case 5:
				h.key(0, ui.KeyUp)
			case 6:
				h.key(0, ui.KeyDown)
			case 7:
				h.key(ui.Cmd, ui.KeyZ)
			case 8:
				h.typ("中")
			case 9:
				h.typ("%")
			default:
				h.typ("x")
			}
			checkSound(t, seedName(src), step, h.e)
		}
	}
}

// seedName names a seed by its first line, for the failure message.
func seedName(src string) string {
	if src == "" {
		return "(empty)"
	}
	if len(src) > 16 {
		return src[:16] + "…"
	}
	return src
}

// checkSound checks the invariants of the document as it stands.
func checkSound(t *testing.T, name string, step int, e *Editor) {
	t.Helper()
	if e.Caret() < 0 || e.Caret() > len(e.Source()) || e.Session.Selection().Anchor < 0 || e.Session.Selection().Anchor > len(e.Source()) {
		t.Fatalf("%s step %d: caret %d .. anchor %d of %d bytes", name, step, e.Caret(), e.Session.Selection().Anchor, len(e.Source()))
	}
	// The empty document is the one line the source does not hold.
	if e.Source() == "" && e.phantom == nil {
		t.Fatalf("%s step %d: an empty document with no line for the caret", name, step)
	}
	// What the parser reads, the comments and the parse itself are derived
	// from the source: the fast path an edit takes has to keep them equal to
	// what reading the whole source again gives.
	if e.p.Source() != e.Source() {
		t.Fatalf("%s step %d: the parser holds another source", name, step)
	}
	if got, want := e.p.Comments(), source.CommentsFor(e.Source()); !slices.Equal(got, want) {
		t.Fatalf("%s step %d: comments %v, want %v", name, step, got, want)
	}
	want := source.New(exts, source.ParserText)
	fmEnd := source.FrontmatterEnd(e.Source())
	var imageOnly []syntax.IncrementalInline
	if fmEnd == 0 {
		imageOnly, _ = syntax.LargeDataImageOnlySource(e.Source())
	}
	want.Set(e.Source(), fmEnd, imageOnly)
	if got, wantMask := e.p.MaskedSource(), want.MaskedSource(); got != wantMask {
		t.Fatalf("%s step %d: the parser's source is %q, want %q", name, step, got, wantMask)
	}
	prev := -1
	seen := map[int]bool{}
	for i, l := range e.leaves {
		if l.start < 0 || l.end < l.start || l.end > len(e.Source()) {
			t.Fatalf("%s step %d: leaf %d is %d..%d of %d", name, step, i, l.start, l.end, len(e.Source()))
		}
		if !onRuneStart(e.Source(), l.start) || !onRuneStart(e.Source(), l.end) {
			t.Fatalf("%s step %d: leaf %d %d..%d splits a character", name, step, i, l.start, l.end)
		}
		if l.start < prev {
			t.Fatalf("%s step %d: leaf %d starts at %d, before the leaf above it (%d)", name, step, i, l.start, prev)
		}
		prev = l.start
		if l.isLine() {
			if seen[l.start] {
				t.Fatalf("%s step %d: two lines at %d", name, step, l.start)
			}
			seen[l.start] = true
		}
		if l.view != nil && !utf8.ValidString(l.view.disp.text) {
			t.Fatalf("%s step %d: leaf %d shows broken text: %q", name, step, i, l.view.disp.text)
		}
	}
}

// onRuneStart reports whether b is the start of a character, or the end of
// the source.
func onRuneStart(src string, b int) bool {
	return b == 0 || b == len(src) || b > 0 && b < len(src) && utf8.RuneStart(src[b])
}
