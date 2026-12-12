package editor

import (
	"fmt"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/text/navigation"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestNavigationAcceptanceBlockCopyDelete(t *testing.T) {
	const src = "abcde\nabcde\nabcde"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	h.e.imeClient.ReplaceText(nil, "l")
	h.e.imeClient.ReplaceText(nil, "j")
	h.frame()
	if got := h.e.SelectedText(); got != "bc\nbc" {
		t.Fatalf("Ctrl+V selected a source envelope instead of two rows: %q", got)
	}
	if !h.e.Copy() {
		t.Fatal("native block copy failed")
	}
	if b, _ := h.clip.Read(transfer.Text); string(b) != "bc\nbc" {
		t.Fatalf("native Copy differs from painted block: %q", b)
	}
	h.e.imeClient.ReplaceText(nil, "d")
	if got := h.e.Source(); got != "ade\nade\nabcde" {
		t.Fatalf("block delete crossed unselected text/newlines: %q", got)
	}
	h.e.imeClient.ReplaceText(nil, "u")
	if h.e.Source() != src {
		t.Fatalf("block deletion was not one undo step: %q", h.e.Source())
	}
}

func TestNavigationAcceptanceChineseWordConsumers(t *testing.T) {
	const src = "今天我们学习中文分词。"
	for _, tc := range []struct {
		keys     string
		at, want int
	}{
		{"w", 0, len("今天")},
		{"e", 0, len("今")},
		{"2e", 0, len("今天我")},
		{"b", len("今天"), 0},
	} {
		h := newHarness(t, src)
		h.e.SetKeymap("vim")
		h.e.Select(tc.at, tc.at)
		for _, r := range tc.keys {
			h.e.imeClient.ReplaceText(nil, string(r))
		}
		if h.e.Caret() != tc.want {
			t.Fatalf("Chinese %s from byte %d landed at %d, want token boundary %d", tc.keys, tc.at, h.e.Caret(), tc.want)
		}
	}
	h := newHarness(t, src)
	a, z := h.e.wordRangeAt(strings.Index(src, "天"))
	if src[a:z] != "今天" {
		t.Fatalf("native word selection disagrees with Chinese navigation: %q", src[a:z])
	}
	h.e.SetKeymap("vim")
	h.e.Select(0, 0)
	h.e.imeClient.ReplaceText(nil, "d")
	h.e.imeClient.ReplaceText(nil, "e")
	if h.e.Source() != strings.TrimPrefix(src, "今天") {
		t.Fatalf("Chinese de used a different word endpoint: %q", h.e.Source())
	}
}

func TestNavigationAcceptanceWordMotionKeepsPunctuationAfterLinkDecoration(t *testing.T) {
	const src = "before [label](https://example.com),after"
	e := New(src, Options{})
	e.layoutIfNeeded()
	if got, want := e.step(strings.Index(src, "label"), 1, true), strings.Index(src, ","); got != want {
		t.Fatalf("skipping a zero-source link icon also skipped real punctuation: got=%d want=%d", got, want)
	}
	if got, want := e.nextWordEndAt(strings.Index(src, "label")), strings.Index(src, ",")+1; got != want {
		t.Fatalf("word-end motion skipped punctuation after a zero-source icon: got=%d want=%d", got, want)
	}
}

func TestChineseWordOperatorsShareDictionaryBoundaries(t *testing.T) {
	const src = "今天我们学习中文分词。"
	for _, tc := range []struct {
		keys string
		want string
	}{
		{"dw", strings.TrimPrefix(src, "今天")},
		{"de", strings.TrimPrefix(src, "今天")},
		{"ce", strings.TrimPrefix(src, "今天")},
		{"2dw", strings.TrimPrefix(src, "今天我们")},
	} {
		e := New(src, Options{})
		e.SetKeymap("vim")
		e.Select(0, 0)
		for _, r := range tc.keys {
			e.modalText(string(r))
		}
		if e.Source() != tc.want {
			t.Errorf("%s source = %q, want %q", tc.keys, e.Source(), tc.want)
		}
		if tc.keys == "ce" && e.vimController().Mode() != "Insert" {
			t.Errorf("ce should enter Insert mode, got %s", e.ModeLabel())
		}
	}
}

func TestNavigationAcceptanceTableVisualModes(t *testing.T) {
	const src = "| A | B | C |\n| --- | --- | --- |\n| one | two | three |\n| four | five | six |\n| seven | eight | nine |"
	for _, axis := range []tableAxis{tableRows, tableColumns} {
		h := newHarness(t, src)
		table := documentTestTable(t, h.e)
		h.e.SetKeymap("vim")
		at := table.tab.rows[1][1].start
		h.e.Select(at, at)
		if axis == tableRows {
			h.e.imeClient.ReplaceText(nil, "V")
		} else {
			h.key(ui.Ctrl, ui.KeyV)
		}
		if s := h.e.tableSelection; s == nil || axis == tableRows && (s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1) || axis == tableColumns && (s.axis != tableCells || s.anchorRow != 1 || s.anchorCol != 1 || s.focusRow != 1 || s.focusCol != 1) || h.e.block != nil {
			t.Fatalf("table visual mode has wrong active shape axis=%d: %s", axis, tableSelectionState(h.e))
		}
		h.e.imeClient.ReplaceText(nil, "j")
		if s := h.e.tableSelection; s == nil || axis == tableRows && (s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 2) || axis == tableColumns && (s.axis != tableCells || s.anchorRow != 1 || s.anchorCol != 1 || s.focusRow != 2 || s.focusCol != 1) {
			t.Fatalf("vertical table motion lost semantic range axis=%d: %s", axis, tableSelectionState(h.e))
		}
		if axis == tableRows {
			for _, step := range []struct {
				key  string
				last int
			}{{"j", 3}, {"k", 2}, {"k", 1}, {"j", 2}} {
				h.e.imeClient.ReplaceText(nil, step.key)
				if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != step.last {
					t.Fatalf("table row reversal after %s: %s", step.key, tableSelectionState(h.e))
				}
			}
		} else {
			h.e.imeClient.ReplaceText(nil, "l")
			if s := h.e.tableSelection; s == nil || s.axis != tableCells || s.anchorRow != 1 || s.anchorCol != 1 || s.focusRow != 2 || s.focusCol != 2 {
				t.Fatalf("cell region did not expand in both dimensions: %s", tableSelectionState(h.e))
			}
		}
		selected := h.e.SelectedText()
		if !h.e.Copy() {
			t.Fatal("table visual copy failed")
		}
		if html, _ := h.clip.Read(transfer.HTML); !strings.Contains(string(html), "<table>") {
			t.Fatalf("table visual copy produced a fragment axis=%d: %q", axis, selected)
		}
		h.e.imeClient.ReplaceText(nil, "d")
		table = documentTestTable(t, h.e)
		if axis == tableRows && len(table.tab.rows) != 2 || axis == tableColumns && (table.tab.cols() != 3 || len(table.tab.rows) != 4) {
			t.Fatalf("table visual delete damaged structure axis=%d: %q", axis, h.e.Source())
		}
		if !h.e.Undo() || h.e.Source() != src || h.e.tableSelection == nil || h.e.SelectedText() != selected {
			t.Fatalf("table visual undo lost shape/source axis=%d: %s", axis, tableSelectionState(h.e))
		}
		if axis == tableColumns && h.e.vimController().Mode() != "BlockVisual" || axis == tableRows && h.e.vimController().Mode() != "Visual" {
			t.Fatalf("table Undo restored a competing selection mode axis=%d: %s", axis, h.e.ModeLabel())
		}
	}
}

func TestNavigationAcceptanceBlockCodeDoesNotColorUnselectedCharacter(t *testing.T) {
	const src = "a `code` z\na `code` z"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.Select(3, 3) // c
	h.key(ui.Ctrl, ui.KeyV)
	h.e.imeClient.ReplaceText(nil, "l")
	h.e.imeClient.ReplaceText(nil, "j")
	h.frame()
	if got := h.e.SelectedText(); got != "co\nco" {
		t.Fatalf("unexpected code rectangle source range: %q", got)
	}
	if want := len("a `code` z\n") + 4; h.e.Caret() != want {
		t.Fatalf("code reveal moved the active block caret beyond o: caret=%d want=%d", h.e.Caret(), want)
	}
	baseline := newHarness(t, src)
	baseline.e.Select(3, 3)
	baseline.frame()
	r, ok := h.e.caretRect(5) // d in the first row, outside the block
	if !ok {
		t.Fatal("unselected character has no geometry")
	}
	for y := int(r.Y + 2); y < int(r.Y+r.H-2); y++ {
		for x := int(r.X + 1); x < int(r.X+3); x++ {
			p := h.tt.Image().RGBAAt(x, y)
			if want := baseline.tt.Image().RGBAAt(x, y); p != want {
				t.Fatalf("inline code padding paints the unselected d at %d,%d", x, y)
			}
		}
	}
}

func TestNavigationAcceptanceBlockBandCoversSelectedLineTop(t *testing.T) {
	h := newHarness(t, "a    z\na    z")
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	h.e.imeClient.ReplaceText(nil, "l")
	h.e.imeClient.ReplaceText(nil, "j")
	h.frame()
	r, ok := h.e.caretRect(1)
	if !ok {
		t.Fatal("selected space has no native geometry")
	}
	p := h.tt.Image().RGBAAt(int(r.X+2), int(r.Y+2))
	baseline := newHarness(t, "a    z\na    z")
	baseline.e.Select(1, 3)
	baseline.frame()
	want := baseline.tt.Image().RGBAAt(int(r.X+2), int(r.Y+2))
	if p != want {
		t.Fatalf("block background differs from native text selection at selected line top: pixel=%v want=%v rect=%+v", p, want, r)
	}
}

func TestNavigationAcceptanceBlockKeepsColumnAcrossSeparateShortLineMotions(t *testing.T) {
	h := newHarness(t, "abcdef\nx\nabcdef")
	h.e.SetKeymap("vim")
	h.e.Select(2, 2)
	h.key(ui.Ctrl, ui.KeyV)
	for _, key := range []string{"l", "j", "j"} {
		h.e.imeClient.ReplaceText(nil, key)
		h.frame()
	}
	if got := h.e.SelectedText(); got != "cd\n\ncd" {
		t.Fatalf("separate vertical motions lost the rectangle's geometric column: %q", got)
	}
	for _, key := range []string{"k", "k"} {
		h.e.imeClient.ReplaceText(nil, key)
		h.frame()
	}
	if got := h.e.SelectedText(); got != "cd" {
		t.Fatalf("reverse vertical motions did not restore the original block: %q", got)
	}
}

func TestOpeningChineseDocumentDoesNotLoadWordDictionary(t *testing.T) {
	const childEnv = "TARN_TEXTNAV_WARMUP_TEST_CHILD"
	if os.Getenv(childEnv) != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestOpeningChineseDocumentDoesNotLoadWordDictionary$")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated dictionary warmup check failed: %v\n%s", err, output)
		}
		return
	}
	if ready, err := navigation.DefaultStatus(); ready || err != nil {
		t.Fatalf("child test began with dictionary already loaded: ready=%v err=%v", ready, err)
	}
	e := New("", Options{})
	e.SetSource("这篇中文笔记只需要打开和阅读")
	time.Sleep(50 * time.Millisecond)
	if ready, err := navigation.DefaultStatus(); ready || err != nil {
		t.Fatalf("opening a Chinese document warmed the word dictionary: ready=%v err=%v", ready, err)
	}
}

func TestWordIndexDisplayAdapterKeepsUTF16AndByteOffsetsDistinct(t *testing.T) {
	e := New("👩‍💻 e\u0301中文", Options{})
	display := "👩‍💻 e\u0301中文"
	w := e.wordsForDisplay(display)
	for _, u16 := range []int{0, 5, 6, 8, 10} {
		b := w.ByteAtUTF16(u16, false)
		if got := w.UTF16AtByte(b, false); got != u16 {
			t.Fatalf("UTF-16 %d mapped through byte %d back to %d", u16, b, got)
		}
	}
	if w.ByteAtUTF16(5, false) != len("👩‍💻") {
		t.Fatalf("emoji UTF-16 end mapped to byte %d", w.ByteAtUTF16(5, false))
	}
	at := strings.Index(e.Source(), "中文")
	a, z := e.wordRangeAt(at)
	if got := e.Source()[a:z]; got != "中文" {
		t.Fatalf("word range after astral/combining text = %q", got)
	}
}

func TestWordDisplayCacheReusesRecentParagraphsAndIsBounded(t *testing.T) {
	e := New("", Options{})
	first := e.wordsForDisplay("alpha")
	_ = e.wordsForDisplay("中文")
	if got := e.wordsForDisplay("alpha"); got != first {
		t.Fatal("recent display index was not reused")
	}
	for n := 0; n < 12; n++ {
		_ = e.wordsForDisplay(strings.Repeat("x", n+1))
	}
	if e.wordIndexCache.Len() != 8 {
		t.Fatalf("display cache length = %d, want bounded length 8", e.wordIndexCache.Len())
	}
	if e.wordIndexCache.Cost() > 256<<10 {
		t.Fatalf("display cache cost = %d, over %d byte budget", e.wordIndexCache.Cost(), 256<<10)
	}
}

func TestZeroSourceLinkDecorationIsNotAWordTarget(t *testing.T) {
	const src = "before [label](https://example.com) after"
	e := New(src, Options{})
	e.layoutIfNeeded()
	u := e.units()[0]
	v := e.unitView(u, 0)
	iconAt := -1
	for _, p := range v.disp.pieces {
		if p.kind == pDeco && p.obj != nil && p.obj.linkMark {
			iconAt = p.s0 + u.lineStart
			break
		}
	}
	if iconAt < 0 {
		t.Fatal("external-link decoration not found")
	}
	a, z := e.wordRangeAt(iconAt)
	if a != z {
		t.Fatalf("zero-source icon selected source range [%d,%d): %q", a, z, src[a:z])
	}
	labelAt := strings.Index(src, "label")
	if got, want := e.step(labelAt, 1, true), strings.Index(src, "after"); got != want {
		t.Fatalf("word motion stopped on decoration: got %d want source word %d", got, want)
	}
}

func TestModalBlockCaret(t *testing.T) {
	for _, mode := range []string{"vim", "helix"} {
		h := newHarness(t, "a中\n")
		h.e.SetKeymap(mode)
		if !h.e.blockCaret() {
			t.Fatal("no block in normal")
		}
		h.caretAt(0)
		r, _ := h.e.caretRect(0)
		latin := h.e.blockCaretRect(r)
		h.caretAt(1)
		r, _ = h.e.caretRect(1)
		cjk := h.e.blockCaretRect(r)
		if latin.W <= 1.75 || cjk.W <= latin.W {
			t.Fatalf("wrong glyph widths: %v %v", latin, cjk)
		}
		h.shot(mode + "-block-caret")
		h.e.modalText("v")
		h.e.modalText("l")
		h.shot(mode + "-selection-block-caret")
		h.e.modalKey(ui.KeyEscape, 0)
		h.e.modalText("i")
		if h.e.blockCaret() {
			t.Fatal("insert must have bar caret")
		}
	}
}

func TestBlockCaretAtEndAndEmptyLine(t *testing.T) {
	h := newHarness(t, "abc\n\n")
	h.e.SetKeymap("vim")
	for _, at := range []int{3, 4, 5} {
		h.caretAt(at)
		r, ok := h.e.caretRect(at)
		if !ok {
			t.Fatalf("no caret at %d", at)
		}
		r = h.e.blockCaretRect(r)
		if r.W <= 1.75 || r.H <= 0 {
			t.Fatalf("invalid block at %d: %+v", at, r)
		}
	}
}

func TestBlockCaretTextColorContrastsWithBackground(t *testing.T) {
	for _, tt := range []struct {
		bg   mygostyle.Color
		want mygostyle.Color
	}{
		{mygostyle.RGB(24, 32, 48), mygostyle.RGB(255, 255, 255)},
		{mygostyle.RGB(240, 210, 40), mygostyle.RGB(0, 0, 0)},
	} {
		got := blockCaretTextColor(tt.bg)
		if got != tt.want {
			t.Errorf("blockCaretTextColor(%v) = %v, want %v", tt.bg, got, tt.want)
		}
		if got.A != 255 {
			t.Errorf("text color is not opaque: %v", got)
		}
	}
}

func TestBlockCaretGlyphOverridesStyledSpanColor(t *testing.T) {
	style := ui.Span{Style: mygostyle.Of(mygostyle.Font("monospace"), mygostyle.FontSize(13), mygostyle.FontWeight(700), mygostyle.TextColor(mygostyle.RGB(220, 30, 70)), mygostyle.Background(mygostyle.RGB(230, 210, 20)), mygostyle.Underline(true))}
	d := display{pieces: []piece{{d0: 0, d1: 2, text: "中A", span: style}}}
	fg := mygostyle.RGB(255, 255, 255)
	got, ok := blockCaretGlyph(d, 0, fg)
	if !ok {
		t.Fatal("no glyph at display offset 0")
	}
	if got.Text != "中" || got.Color != fg || got.Background.A != 0 || got.Font != style.Font || got.Size != style.Size || got.Weight != style.Weight || !got.Underline {
		t.Fatalf("block glyph span = %+v", got)
	}
	if _, ok := blockCaretGlyph(d, 1, fg); !ok {
		t.Fatal("UTF-16 display offset did not advance past CJK glyph")
	}
}

func TestBlockCaretScreenshotsWithChineseHighlight(t *testing.T) {
	src := "正文 ==高亮中文== 尾部"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.caretAt(strings.Index(src, "高"))
	h.shot("block-caret-normal-chinese-highlight")
	h.e.modalText("v")
	h.e.modalText("l")
	h.shot("block-caret-selection-chinese-highlight")
}

func TestDownThroughABlockCommentMovesOn(t *testing.T) {
	h := newHarness(t, "%%\n注释\n%%\n后文")
	h.caretAt(0)
	var got []int
	for range 4 {
		h.key(0, ui.KeyDown)
		got = append(got, h.e.Caret())
	}
	// It moves down and never back to the top: the comment's lines are blank
	// lines in the file, so the caret walks them until it reaches the text.
	for i := 1; i < len(got); i++ {
		if got[i] < got[i-1] {
			t.Fatalf("Down visits %v: it went back up", got)
		}
	}
	if got[len(got)-1] < 13 {
		t.Fatalf("Down stops at %d, before the text at 13 (%v)", got[len(got)-1], got)
	}
	_ = fmt.Sprint
}

func TestEnterOnABlankLineAddsOne(t *testing.T) {
	for _, tc := range []struct {
		name      string
		src       string
		at        int
		want      string
		wantCaret int
	}{
		{"between blocks", "a\n\nb", 2, "a\n\n\nb", 3},
		{"at the end", "a\n", 2, "a\n\n", 3},
		{"empty note", "", 0, "\n", 1},
	} {
		h := newHarness(t, tc.src)
		h.caretAt(tc.at)
		h.key(0, ui.KeyEnter)
		if got := h.e.Source(); got != tc.want {
			t.Errorf("%s: Enter gives %q, want %q", tc.name, got, tc.want)
		}
		if h.e.Caret() != tc.wantCaret {
			t.Errorf("%s: caret at %d, want %d", tc.name, h.e.Caret(), tc.wantCaret)
		}
	}
}
