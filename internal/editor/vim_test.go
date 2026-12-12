package editor

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	inputadapter "github.com/wheregrassdreams/tarn/internal/editor/inputadapter"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"image"
	"os"
	"strings"
	"testing"
	"time"
)

func TestVimEAdvancesPastCurrentWordAtRevealedHeadingEnd(t *testing.T) {
	const src = "#### 三级标题"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	caret := strings.Index(src, "级")
	h.caretAt(caret)
	if l := h.e.leafAt(caret); l == nil || l.view == nil || !strings.Contains(l.view.disp.text, "####") {
		t.Fatal("fixture did not reveal the heading source markers")
	}

	wordStart, wordEnd := h.e.wordRangeAt(caret)
	if src[wordStart:wordEnd] != "三级" {
		t.Fatalf("fixture no longer puts caret at the last character of `三级`: word=%q range=[%d,%d)", src[wordStart:wordEnd], wordStart, wordEnd)
	}

	sendVim(h, "e")
	if h.e.Caret() != strings.Index(src, "题") {
		t.Fatalf("e from last character of a heading word landed at %d (%q), want end of next word at %d", h.e.Caret(), src[h.e.Caret():], strings.Index(src, "题"))
	}

	// At the end of the final word, `e` must stay put instead of falling back
	// to the previous grapheme when there is no next token.
	const tail = "#### 末尾"
	h2 := newHarness(t, tail)
	h2.e.SetKeymap("vim")
	last := strings.Index(tail, "尾")
	h2.caretAt(last)
	sendVim(h2, "e")
	if h2.e.Caret() != last {
		t.Fatalf("e at final word moved backward/away: got %d want %d", h2.e.Caret(), last)
	}
}

func TestVimDeAtCurrentWordEndKeepsInclusiveCurrentWordSemantics(t *testing.T) {
	const src = "#### 三级标题"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.caretAt(strings.Index(src, "级"))
	sendVim(h, "de")
	if got, want := h.e.Source(), "#### 三标题"; got != want {
		t.Fatalf("de at current word end changed source to %q, want %q", got, want)
	}
}

func TestVimHorizontalMotionStaysOnEmptyLine(t *testing.T) {
	h := newHarness(t, "alpha\n\nbeta")
	h.e.SetKeymap("vim")
	h.caretAt(6)

	for _, key := range []string{"l", "h"} {
		sendVim(h, key)
		if h.e.Caret() != 6 {
			t.Fatalf("%s moved out of the empty line to offset %d", key, h.e.Caret())
		}
	}
	for _, key := range []ui.Key{ui.KeyRight, ui.KeyLeft} {
		h.key(0, key)
		if h.e.Caret() != 6 {
			t.Fatalf("arrow key %v moved out of the empty line to offset %d", key, h.e.Caret())
		}
	}
	if got := h.e.Source(); got != "alpha\n\nbeta" {
		t.Fatalf("horizontal motion changed source to %q", got)
	}
}

func TestTypingSpaceOnEmptySourceLineKeepsCaretOnThatLine(t *testing.T) {
	for _, tc := range []struct {
		name string
		vim  bool
	}{
		{name: "regular typing"},
		{name: "Vim insert mode", vim: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "alpha\n\nbeta")
			if tc.vim {
				h.e.SetKeymap("vim")
				sendVim(h, "a")
			}
			h.caretAt(6)
			h.typ(" ")
			if got := h.e.Source(); got != "alpha\n \nbeta" {
				t.Fatalf("space on blank line produced %q", got)
			}
			if h.e.Caret() != 7 {
				t.Fatalf("space advanced caret to %d, want 7 on the same line", h.e.Caret())
			}
			h.key(0, ui.KeyBackspace)
			if got := h.e.Source(); got != "alpha\n\nbeta" {
				t.Fatalf("Backspace after typing on blank line produced %q, want the blank line preserved", got)
			}
			if h.e.Caret() != 6 {
				t.Fatalf("Backspace left caret at %d, want 6", h.e.Caret())
			}
		})
	}
}

func TestSpaceOnBlankLineSurvivesMovingAwayAndBack(t *testing.T) {
	h := newHarness(t, "alpha\n\nbeta")
	h.caretAt(6)
	h.typ(" ")
	if got := h.e.Source(); got != "alpha\n \nbeta" {
		t.Fatalf("source after typing space = %q", got)
	}
	// Move through another source line and return through the editor's public
	// caret path, allowing layout and source/display mapping to run each time.
	h.caretAt(9)
	h.caretAt(7)
	h.e.layoutIfNeeded()
	if got := h.e.Source(); got != "alpha\n \nbeta" {
		t.Fatalf("moving the caret changed source to %q", got)
	}
	blank := h.e.leafAt(h.e.Caret())
	if blank == nil || blank.kind != kBlank || blank.view == nil {
		t.Fatalf("blank line view after returning: leaf=%+v", blank)
	}
	if got := blank.view.disp.text; got != " " {
		t.Fatalf("blank line display = %q, want one visible source space", got)
	}
}

func TestLeadingSpaceAtParagraphStartIsVisibleWhileEditing(t *testing.T) {
	for _, tc := range []struct {
		name, source, prefix string
	}{
		{name: "continuation line", source: "alpha\nbeta", prefix: "alpha\n"},
		{name: "new paragraph", source: "alpha\n\nbeta", prefix: "alpha\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.source)
			h.caretAt(len(tc.prefix))
			h.typ(" ")
			wantSource := tc.prefix + " beta"
			if got := h.e.Source(); got != wantSource {
				t.Fatalf("source after leading space = %q, want %q", got, wantSource)
			}
			h.e.layoutIfNeeded()
			line := h.e.leafAt(h.e.Caret())
			if line == nil || line.kind != kPara || line.view == nil {
				t.Fatalf("paragraph view after leading space: leaf=%+v", line)
			}
			if got := line.view.disp.text; !strings.Contains(got, " beta") {
				t.Fatalf("paragraph display = %q, want leading space visible", got)
			}
			h.caretAt(0)
			h.e.layoutIfNeeded()
			line = h.e.leafAt(len(tc.prefix) + 1)
			if line == nil || line.kind != kPara || line.view == nil {
				t.Fatalf("paragraph view after moving caret away: leaf=%+v", line)
			}
			if got := line.view.disp.text; !strings.Contains(got, " beta") {
				t.Fatalf("paragraph display after moving caret away = %q, want source indentation preserved", got)
			}
		})
	}
}

func TestBackspaceAfterLeadingParagraphSpaceRemovesOnlyThatSpace(t *testing.T) {
	for _, tc := range []struct {
		name, source, prefix string
	}{
		{name: "continuation line", source: "alpha\nbeta", prefix: "alpha\n"},
		{name: "new paragraph", source: "alpha\n\nbeta", prefix: "alpha\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.source)
			h.caretAt(len(tc.prefix))
			h.typ(" ")
			if got := h.e.Source(); got != tc.prefix+" beta" {
				t.Fatalf("source after leading space = %q", got)
			}
			h.key(0, ui.KeyBackspace)
			if got := h.e.Source(); got != tc.source {
				t.Fatalf("Backspace after leading space produced %q, want %q", got, tc.source)
			}
			if got := h.e.Caret(); got != len(tc.prefix) {
				t.Fatalf("caret after Backspace = %d, want %d", got, len(tc.prefix))
			}
		})
	}
}

func TestVimEscapeAfterLeadingSpaceStaysOnInsertedLine(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		start  int
	}{
		{name: "first line", source: "alpha", start: 0},
		{name: "following line", source: "alpha\nbeta", start: len("alpha\n")},
		{name: "paragraph after blank", source: "alpha\n\nbeta", start: len("alpha\n\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.source)
			h.e.SetKeymap("vim")
			h.caretAt(tc.start)
			sendVim(h, "i")
			h.typ(" ")
			h.key(0, ui.KeyEscape)
			if got, want := lineStartAt(h.e.Source(), h.e.Caret()), tc.start; got != want {
				t.Fatalf("Vim Escape moved cursor to line starting at %d, want %d (caret=%d source=%q)", got, want, h.e.Caret(), h.e.Source())
			}
			sendVim(h, "l")
			if got, want := h.e.Caret(), tc.start+1; got != want {
				t.Fatalf("Vim l skipped leading space: caret=%d, want %d", got, want)
			}
			sendVim(h, "h")
			if got, want := h.e.Caret(), tc.start; got != want {
				t.Fatalf("Vim h could not return to leading space: caret=%d, want %d", got, want)
			}
		})
	}
}

func TestDeletingWhitespaceInsideBlankLinePreservesLineUntilCharactersAreGone(t *testing.T) {
	t.Run("backspace removes source characters first", func(t *testing.T) {
		h := newHarness(t, "alpha\n\nbeta")
		h.caretAt(6)
		h.typ("  ")
		h.key(0, ui.KeyBackspace)
		h.want("alpha\n \nbeta")
		if h.e.Caret() != 7 {
			t.Fatalf("caret after removing one space = %d, want 7", h.e.Caret())
		}
		h.key(0, ui.KeyBackspace)
		h.want("alpha\n\nbeta")
	})
	t.Run("delete removes source characters first", func(t *testing.T) {
		h := newHarness(t, "alpha\n \nbeta")
		h.caretAt(6)
		h.key(0, ui.KeyDelete)
		h.want("alpha\n\nbeta")
		if h.e.Caret() != 6 {
			t.Fatalf("caret after Delete = %d, want 6", h.e.Caret())
		}
	})
}

func TestVimLinewiseVisualOnEmptyLineDoesNotWrapHorizontally(t *testing.T) {
	h := newHarness(t, "alpha\n\nbeta")
	h.e.SetKeymap("vim")
	h.caretAt(6)
	sendVim(h, "V")
	if got := h.e.SelectedText(); got != "\n" {
		t.Fatalf("V selected %q, want the empty source line", got)
	}
	sendVim(h, "l")
	if got := h.e.SelectedText(); got != "\n" || h.e.Caret() != 6 {
		t.Fatalf("Vl changed empty-line selection to %q with caret %d", got, h.e.Caret())
	}
}

func TestVimHorizontalOperatorDoesNotCrossEmptyLine(t *testing.T) {
	h := newHarness(t, "alpha\n\nbeta")
	h.e.SetKeymap("vim")
	h.caretAt(6)
	sendVim(h, "dl")
	if got := h.e.Source(); got != "alpha\n\nbeta" {
		t.Fatalf("dl on an empty line changed source to %q", got)
	}
	if h.e.Caret() != 6 {
		t.Fatalf("dl moved caret out of the empty line to %d", h.e.Caret())
	}
}

func TestVimEContinuesAcrossEmptySourceUnits(t *testing.T) {
	t.Run("normal motion from blank line", func(t *testing.T) {
		h := newHarness(t, "alpha\n\nbeta")
		h.e.SetKeymap("vim")
		h.caretAt(6)
		sendVim(h, "e")
		if h.e.Caret() != 10 {
			t.Fatalf("e from empty line landed at %d, want last grapheme of beta at 10", h.e.Caret())
		}
	})

	t.Run("operator motion from blank line", func(t *testing.T) {
		h := newHarness(t, "alpha\n\nbeta")
		h.e.SetKeymap("vim")
		h.caretAt(6)
		sendVim(h, "de")
		if got := h.e.Source(); got != "alpha\n" {
			t.Fatalf("de from empty line produced %q, want %q", got, "alpha\n")
		}
	})
}

func TestVimAppendOnEmptyLineDoesNotJumpToNextLine(t *testing.T) {
	h := newHarness(t, "alpha\n\nbeta")
	h.e.SetKeymap("vim")
	h.caretAt(6)
	sendVim(h, "a")
	if h.e.vimController().Mode() != "Insert" || h.e.Caret() != 6 {
		t.Fatalf("a on empty line entered insert at mode=%q offset=%d", h.e.vimController().Mode(), h.e.Caret())
	}
	sendVim(h, "X")
	h.key(0, ui.KeyEscape)
	if got := h.e.Source(); got != "alpha\nX\nbeta" {
		t.Fatalf("aX on empty line produced %q", got)
	}
}

func TestVimCharacterPutOnEmptyLineAndAfterGrapheme(t *testing.T) {
	t.Run("empty line", func(t *testing.T) {
		h := newHarness(t, "alpha\n\nbeta")
		h.e.SetKeymap("vim")
		h.caretAt(6)
		h.e.vimController().SetTextRegister("X", false)
		sendVim(h, "p")
		if got := h.e.Source(); got != "alpha\nX\nbeta" {
			t.Fatalf("p on empty line produced %q", got)
		}
	})

	t.Run("extended grapheme", func(t *testing.T) {
		h := newHarness(t, "éx")
		h.e.SetKeymap("vim")
		h.caretAt(0)
		h.e.vimController().SetTextRegister("!", false)
		sendVim(h, "p")
		if got := h.e.Source(); got != "é!x" {
			t.Fatalf("p split an extended grapheme: %q", got)
		}
	})
}

func TestVimLinewiseYankAndPutPreservesEmptyLines(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
	}{
		{name: "trailing empty line", source: "alpha\n", want: "alpha\n\n"},
		{name: "empty document", source: "", want: "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.source)
			h.e.SetKeymap("vim")
			h.caretAt(len(tc.source))
			sendVim(h, "yy")
			register := h.e.vimController().View()
			if register.Register != "" || !register.RegisterValid || !register.RegisterLine {
				t.Fatalf("empty line register = %q valid=%v linewise=%v", register.Register, register.RegisterValid, register.RegisterLine)
			}
			sendVim(h, "p")
			if got := h.e.Source(); got != tc.want {
				t.Fatalf("yy p produced %q, want %q", got, tc.want)
			}
		})
	}
}

func TestVimLinewisePutSeparatesUnterminatedRegisterLines(t *testing.T) {
	for _, tc := range []struct {
		name, key, want string
	}{
		{name: "before current line", key: "P", want: "beta\nalpha\nbeta"},
		{name: "after current line", key: "p", want: "alpha\nbeta\nbeta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "alpha\nbeta")
			h.e.SetKeymap("vim")
			h.caretAt(6)
			sendVim(h, "yy")
			h.caretAt(0)
			sendVim(h, tc.key)
			if got := h.e.Source(); got != tc.want {
				t.Fatalf("yy %s produced %q, want %q", tc.key, got, tc.want)
			}
		})
	}
}

func TestVimDownFromFirstTwoCharactersOfFoldedInlineParagraph(t *testing.T) {
	const src = "这是一段普通正文，用来检查行内语法的展开与收起：**粗体**、*斜体*、~~删除线~~、`行内代码`、\n[链接](https://example.com)、[[双链]]、[[双链|带标签]]、#标签 #回归/编辑器，以及行内公式 $a^2+b^2=c^2$。"
	for _, width := range []float32{420, 440, 460, 480, 500, 520, 540, 560, 580, 600, 620, 640, 680, 720, 760, 800} {
		for _, off := range []int{0, len("这")} {
			t.Run(fmt.Sprintf("width=%.0f/byte=%d", width, off), func(t *testing.T) {
				h := newHarness(t, src)
				opts := h.e.Options()
				opts.MaxWidth = width
				opts.SoftBreaksAsSpaces = true
				h.e.SetOptions(opts)
				h.e.SetKeymap("vim")
				h.e.Select(off, off)
				h.frame()
				u := h.e.unitAt(off)
				if strings.Contains(u.view.disp.text, "**粗体**") || len(u.view.layout.Lines()) < 2 {
					t.Fatal("fixture must have folded inline syntax and multiple display lines")
				}
				before, ok := h.e.caretRect(off)
				if !ok {
					t.Fatal("initial character has no native caret geometry")
				}
				h.e.imeClient.ReplaceText(nil, "j")
				h.frame()
				after, ok := h.e.caretRect(h.e.Caret())
				if !ok || after.Y <= before.Y+before.H/2 {
					t.Fatalf("j remained on its original display row after source reveal: byte=%d before=%+v after=%+v", h.e.Caret(), before, after)
				}
				if !h.e.hasGoal || h.e.goalX != before.X {
					t.Fatalf("source reveal lost the geometric column: goal=%v want=%v", h.e.goalX, before.X)
				}
				h.e.imeClient.ReplaceText(nil, "k")
				h.frame()
				back, ok := h.e.caretRect(h.e.Caret())
				if !ok || back.Y >= after.Y-after.H/2 {
					t.Fatalf("k failed to return to the preceding display row: before=%+v after=%+v", after, back)
				}
				if h.e.Source() != src {
					t.Fatal("vertical navigation changed source")
				}
			})
		}
	}
}

func TestVimVerticalNavigationAcrossStructuralRows(t *testing.T) {
	t.Run("callout blank quote line belongs to its own row", func(t *testing.T) {
		const src = "> [!TIP] 提示\n> callout 的第一段。\n>\n> callout 的第二段。\n\n后续正文。"
		h := newHarness(t, src)
		h.e.SetKeymap("vim")
		start := strings.Index(src, "callout 的第一段") + len("callo")
		h.e.Select(start, start)
		var seen []int
		for range 4 {
			before := h.e.Caret()
			h.e.imeClient.ReplaceText(nil, "j")
			if h.e.Caret() == before {
				t.Fatalf("j stalled at source byte %d", before)
			}
			seen = append(seen, h.e.Caret())
		}
		if seen[0] != strings.Index(src, "\n>\n")+2 {
			t.Fatalf("first j should land on the blank quote row, got %d (%q)", seen[0], src[seen[0]:])
		}
		second := strings.Index(src, "callout 的第二段")
		if seen[1] < second || seen[1] >= second+len("callout 的第二段") {
			t.Fatalf("second j did not reach the next callout paragraph: %d", seen[1])
		}
		later := strings.Index(src, "后续正文")
		if seen[3] < later || seen[3] > later+len("后续正文") {
			t.Fatalf("vertical navigation did not leave the callout: caret=%d source=%q", seen[3], src[seen[3]:])
		}
		h.shot("vim-nav-callout-blank-line")
		if h.e.Source() != src {
			t.Fatal("vertical navigation changed source")
		}
	})

	t.Run("fenced code closing fence is caretable source", func(t *testing.T) {
		const src = "```go\nfunc main() {\n    println(\"hello, muse\")\n}\n```\n\n后续正文。"
		h := newHarness(t, src)
		h.e.SetKeymap("vim")
		code := h.e.leaves[0]
		at := strings.Index(src, "}")
		h.e.setCaret(at, false)
		h.e.sourceOK, h.e.sourceAt = true, code.lineStart // reveal source and decoration rows
		h.e.invalidate()
		h.frame()
		v := h.e.unitView(code, at)
		closeStart := strings.LastIndex(src, "```")
		if _, ok := v.disp.srcToDisp(closeStart - code.lineStart); !ok {
			t.Fatal("closing fence has no source-backed display stop")
		}
		before := h.e.Caret()
		h.e.imeClient.ReplaceText(nil, "j")
		if h.e.Caret() == before || h.e.Caret() < closeStart || h.e.Caret() >= blockEnd(src, code) {
			t.Fatalf("j failed to reach the closing fence row: from=%d to=%d closing=%d", before, h.e.Caret(), closeStart)
		}
		closeRect, ok := h.e.caretRect(h.e.Caret())
		if !ok {
			t.Fatal("closing fence caret has no geometry")
		}
		h.e.imeClient.ReplaceText(nil, "k")
		bodyRect, ok := h.e.caretRect(h.e.Caret())
		if !ok || bodyRect.Y >= closeRect.Y {
			t.Fatalf("k did not move from the closing fence to the code body: close=%+v body=%+v", closeRect, bodyRect)
		}
		h.e.imeClient.ReplaceText(nil, "j")
		backRect, ok := h.e.caretRect(h.e.Caret())
		if !ok || backRect.Y != closeRect.Y {
			t.Fatalf("j did not return to the closing fence row: close=%+v back=%+v", closeRect, backRect)
		}
		h.shot("vim-nav-fence-caret")
		h.e.modalText("v")
		h.e.modalText("l")
		if !strings.Contains(h.e.SelectedText(), "`") {
			t.Fatalf("Visual selection does not include the closing fence: %q", h.e.SelectedText())
		}
		h.shot("vim-nav-fence-caret-and-selection")
		if h.e.Source() != src {
			t.Fatal("vertical navigation changed source")
		}
	})
}

func TestVimPhysicalArrowUpMovesOneRow(t *testing.T) {
	const src = "alpha\nbeta\ngamma\ndelta"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	start := strings.Index(src, "gamma") + 2
	h.e.Select(start, start)
	h.frame()
	before, ok := h.e.caretRect(h.e.Caret())
	if !ok {
		t.Fatal("starting caret has no geometry")
	}
	h.key(0, ui.KeyUp)
	after, ok := h.e.caretRect(h.e.Caret())
	if !ok || after.Y >= before.Y {
		t.Fatalf("ArrowUp did not move upward: before=%+v after=%+v", before, after)
	}
	if got, want := h.e.Caret(), strings.Index(src, "beta")+2; got != want {
		t.Fatalf("one physical ArrowUp moved caret to %d, want one row up at %d (%q)", got, want, src[got:])
	}
}

func TestVimPhysicalArrowUpAcrossMultipleBlankRows(t *testing.T) {
	const src = "alpha\n\n\n\nbeta\ngamma"
	for _, tc := range []struct {
		name, key string
		column    int
		physical  bool
	}{
		{name: "arrow at column 2", key: "Up", column: 2, physical: true},
		{name: "arrow at column 4", key: "Up", column: 4, physical: true},
		{name: "k at column 2", key: "k", column: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, src)
			h.e.SetKeymap("vim")
			h.e.Select(strings.Index(src, "beta")+tc.column, strings.Index(src, "beta")+tc.column)
			h.frame()
			if tc.physical {
				h.key(0, ui.KeyUp)
			} else {
				h.e.modalText(tc.key)
			}
			if got, want := h.e.Caret(), strings.Index(src, "beta")-1; got != want {
				t.Fatalf("one %s skipped or missed the adjacent blank row: caret=%d want=%d", tc.key, got, want)
			}
		})
	}
}

func TestVimRightNavigationCrossesCollapsedInlineSyntax(t *testing.T) {
	const src = "前文 **粗体**、`行内代码`、[链接](https://example.com) 以及 $a^2+b^2=c^2$。后文"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.Select(strings.Index(src, "前文"), strings.Index(src, "前文"))
	last := h.e.Caret()
	for n := 0; n < 100 && h.e.Caret() < len(src)-len("后文"); n++ {
		h.e.imeClient.ReplaceText(nil, "l")
		if h.e.Caret() <= last {
			t.Fatalf("l stalled or moved backward at byte %d (step %d)", last, n)
		}
		last = h.e.Caret()
	}
	if !strings.HasPrefix(src[h.e.Caret():], "文") && h.e.Caret() < strings.Index(src, "后文") {
		t.Fatalf("l did not cross the projected inline constructs: byte %d", h.e.Caret())
	}
	if h.e.Source() != src {
		t.Fatal("horizontal navigation changed source")
	}
}

func TestVimRightNavigationSkipsZeroSourceLinkDecoration(t *testing.T) {
	const src = "`行内代码`、[链接](https://example.com)后文"
	for _, width := range []float32{240, 320, 420, 820} {
		for _, start := range []int{0, strings.Index(src, "`行内代码`"), strings.Index(src, "、"), strings.Index(src, "链接")} {
			h := newHarness(t, src)
			opts := h.e.Options()
			opts.MaxWidth = width
			h.e.SetOptions(opts)
			h.e.SetKeymap("vim")
			h.caretAt(start)
			last := h.e.Caret()
			for n := 0; n < 100 && h.e.Caret() < len(src)-len("后文"); n++ {
				h.e.imeClient.ReplaceText(nil, "l")
				if h.e.Caret() <= last {
					t.Fatalf("l stalled or moved backward at width %.0f from %d at byte %d (step %d); suffix=%q", width, start, last, n, src[last:])
				}
				last = h.e.Caret()
			}
			if h.e.Caret() < strings.Index(src, "后文") {
				t.Fatalf("l did not cross the external-link decoration at width %.0f from %d: byte %d, suffix=%q", width, start, h.e.Caret(), src[h.e.Caret():])
			}
			if h.e.Source() != src {
				t.Fatal("horizontal navigation changed source")
			}
		}
	}
}

func TestVimRightNavigationThroughFullSyntaxFixture(t *testing.T) {
	const src = "这是一段普通正文，用来检查行内语法的展开与收起：**粗体**、*斜体*、~~删除线~~、`行内代码`、\n[链接](https://example.com)、[[双链]]、[[双链|带标签]]、#标签 #回归/编辑器，以及行内公式 $a^2+b^2=c^2$。"
	code := strings.Index(src, "`行内代码`")
	// Vim's normal caret sits on the leading byte of the final code rune.
	codeEndCaret := code + len("`行内代码") - len("码")
	for _, width := range []float32{420, 520, 680, 820} {
		for _, start := range []int{codeEndCaret, code + len("`行内代码`"), strings.Index(src, "[链接")} {
			h := newHarness(t, src)
			opts := h.e.Options()
			opts.MaxWidth, opts.SoftBreaksAsSpaces = width, true
			h.e.SetOptions(opts)
			h.e.SetKeymap("vim")
			h.caretAt(start)
			if width == 420 && start == code+len("`行内代码")-1 {
				for range 3 {
					h.e.imeClient.ReplaceText(nil, "l")
				}
				if h.e.Caret() < strings.Index(src, "\n[链接]") {
					t.Fatalf("l did not cross the folded soft break from the inline-code ending: caret=%d", h.e.Caret())
				}
				h.shot("vim-right-folded-softbreak")
				h.caretAt(start)
			}
			last := h.e.Caret()
			for n := 0; n < 150 && h.e.Caret() < len(src)-len("。"); n++ {
				h.e.imeClient.ReplaceText(nil, "l")
				if h.e.Caret() <= last {
					t.Fatalf("l stalled in full syntax fixture at width %.0f from %d, byte %d (step %d): %q", width, start, last, n, src[last:])
				}
				last = h.e.Caret()
			}
			if h.e.Caret() < len(src)-len("。") {
				t.Fatalf("l did not progress through the full syntax fixture at width %.0f: byte %d, suffix=%q", width, h.e.Caret(), src[h.e.Caret():])
			}
		}
	}
}

// nearCaretAccent tells the caret's accent stroke from everything else in the
// window: a selection tint of the same accent is far paler, so the channel
// slack is small.
func nearCaretAccent(c, accent s.Color) bool {
	const slack = 8
	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return diff(c.R, accent.R) <= slack && diff(c.G, accent.G) <= slack && diff(c.B, accent.B) <= slack
}

// accentInColumn returns the first y in [y0,y1) whose pixel is the caret
// accent at x.
func accentInColumn(img *image.RGBA, accent s.Color, x, y0, y1 int) (int, bool) {
	for y := y0; y < y1; y++ {
		if nearCaretAccent(rgbaAt(img, x, y), accent) {
			return y, true
		}
	}
	return 0, false
}

// gutterInk is the pixel at the middle of a marker in the window, and the
// background just left of it.
func gutterInk(h *harness, marker ui.Rect) (ink, bg s.Color) {
	x := int(h.e.elemRect.X + marker.X)
	y := int(h.e.elemRect.Y + marker.Y + marker.H/2)
	return rgbaAt(h.tt.Image(), x+1, y), rgbaAt(h.tt.Image(), x-3, y)
}

// TestAPictureRowMarkerIsQuietAndRowZeroHasNone pins what a walked picture
// draws: its first row is its Markdown line, where the text caret is the only
// signal, and the rows below it get one short quiet bar in the grip's gutter,
// never an accent strip on the picture's own edge.
func TestAPictureRowMarkerIsQuietAndRowZeroHasNone(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	// The entry shrinks the picture; the marker's rows are the settled ones.
	h.tt.Advance(400 * time.Millisecond)
	h.frame()

	leaf := h.e.leafAt(imageAt)
	_, slot, _, ok := h.e.pictureGeometry(leaf)
	if !ok {
		t.Fatal("the picture block has no slot")
	}
	screen := screenBox(h, slot)
	lineHeight := max(h.e.lk.size*h.e.lk.lh, 1)
	accent := h.e.lk.caret

	// Row 0 is the Markdown line: no marker of its own. Park the caret in the
	// line so the text caret cannot stand at the slot's edge and be mistaken
	// for one, then the edge must be free of accent down the whole slot.
	if _, marked := h.e.vimImageRowMarkerRect(leaf); marked {
		t.Fatal("row 0, the Markdown line, has a row marker of its own")
	}
	h.e.setSessionSelection(imageAt+3, imageAt+3)
	h.e.wantReveal = true
	h.frame()
	for _, x := range []int{int(screen.X) - 1, int(screen.X), int(screen.X) + 1} {
		if y, found := accentInColumn(h.tt.Image(), accent, x, int(screen.Y), int(screen.Y+screen.H)); found {
			t.Fatalf("row 0 paints accent ink at the slot's edge: x=%d y=%d", x, y)
		}
	}

	// Each row below the Markdown line puts one bar in the gutter, level with
	// the row and clear of the slot's edge.
	grip, ok := h.e.blockGripRect(leaf)
	if !ok {
		t.Fatal("the picture block has no grip gutter")
	}
	for row := 1; row <= 3; row++ {
		sendVim(h, "j")
		h.frame()
		state, active := h.e.vimImageRowState()
		if !active || state.Row != row {
			t.Fatalf("j left row %+v active=%v, want row %d", state, active, row)
		}
		marker, marked := h.e.vimImageRowMarkerRect(leaf)
		if !marked {
			t.Fatalf("row %d has no gutter marker", row)
		}
		if got, want := marker.W, float32(2); abs(got-want) > .01 {
			t.Fatalf("row %d marker is %.2f wide, want %.0f (a bar, not a caret)", row, got, want)
		}
		if got, want := marker.Y, slot.Y+float32(row)*lineHeight; abs(got-want) > .6 {
			t.Fatalf("row %d marker y = %.1f, want the row's %.1f", row, got, want)
		}
		if got, want := marker.H, lineHeight; abs(got-want) > .6 {
			t.Fatalf("row %d marker is %.1f tall, want one line %.1f", row, got, want)
		}
		if marker.X < grip.X || marker.X+marker.W > grip.X+grip.W {
			t.Fatalf("row %d marker %+v is not in the grip's gutter %+v", row, marker, grip)
		}
		if marker.X+marker.W > slot.X-1 {
			t.Fatalf("row %d marker %+v reaches the slot's edge %.1f", row, marker, slot.X)
		}
		// The picture's edge carries no accent, and the bar shows the quiet
		// gutter ink rather than the caret's.
		for _, x := range []int{int(screen.X), int(screen.X) + 1} {
			if y, found := accentInColumn(h.tt.Image(), accent, x, int(screen.Y+marker.Y), int(screen.Y+marker.Y+marker.H)); found {
				t.Fatalf("row %d paints accent ink on the slot's edge: x=%d y=%d", row, x, y)
			}
		}
		ink, bg := gutterInk(h, marker)
		if nearCaretAccent(ink, accent) {
			t.Fatalf("row %d marker ink %+v is the caret accent", row, ink)
		}
		quiet := theme.SidebarIconQuiet(h.e.lk.dark)
		wantInk := over(quiet, bg)
		if abs(float32(ink.R)-float32(wantInk.R)) > 2 ||
			abs(float32(ink.G)-float32(wantInk.G)) > 2 ||
			abs(float32(ink.B)-float32(wantInk.B)) > 2 {
			t.Fatalf("row %d marker ink %+v, want the quiet gutter ink %+v over %+v", row, ink, quiet, bg)
		}
	}

	// Walking back to the Markdown line puts the marker away.
	for row := 3; row > 0; row-- {
		sendVim(h, "k")
		h.frame()
	}
	if _, marked := h.e.vimImageRowMarkerRect(leaf); marked {
		t.Fatal("back on row 0, the row marker is still drawn")
	}
}

// TestAVimPictureRowWithoutGutterPaintsNoMarker: a window too narrow to hold
// the grip has no gutter either, so the walked row draws no bar rather than
// putting one over the text.
func TestAVimPictureRowWithoutGutterPaintsNoMarker(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	moveVimToImage(t, h, imageAt)
	h.tt.SetSize(128, 700)
	h.frame()
	h.frame()
	leaf := h.e.leafAt(imageAt)
	if _, ok := h.e.blockGripRect(leaf); ok {
		t.Skip("the fixture's narrow window still leaves a grip gutter")
	}
	sendVim(h, "j")
	h.frame()
	state, active := h.e.vimImageRowState()
	if !active || state.Row != 1 {
		t.Fatalf("the narrow window lost the row walk: %+v active=%v", state, active)
	}
	if marker, marked := h.e.vimImageRowMarkerRect(leaf); marked {
		t.Fatalf("a window with no gutter still paints a marker: %+v", marker)
	}
}

func TestModalNativeInputGuard(t *testing.T) {
	h := newHarness(t, "abc")
	h.e.SetKeymap("vim")
	h.e.Select(0, 0)
	for _, k := range []ui.Key{ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyTab} {
		h.key(0, k)
	}
	h.want("abc")
	h.e.imeClient.SetMarkedText(nil, "你好", ui.TextInputRange{Start: 2, End: 2})
	h.e.imeClient.UnmarkText()
	h.want("abc")
	h.e.imeClient.ReplaceText(nil, "i")
	h.e.imeClient.ReplaceText(nil, "你好")
	h.want("你好abc")
	h.key(0, ui.KeyEscape)
	h.e.imeClient.ReplaceText(nil, "d")
	h.e.imeClient.ReplaceText(nil, "w")
	if h.e.ModalAcceptsText() {
		t.Fatal("delete left insert active")
	}
}
func TestHelixSelectThenDelete(t *testing.T) {
	h := newHarness(t, "one two")
	h.e.SetKeymap("helix")
	h.e.Select(0, 0)
	h.e.imeClient.ReplaceText(nil, "w")
	if h.e.SelectedText() != "one " {
		t.Fatalf("selection=%q", h.e.SelectedText())
	}
	h.e.imeClient.ReplaceText(nil, "d")
	h.want("two")
	h.e.imeClient.ReplaceText(nil, "u")
	h.want("one two")
}

// modalKey preserves the older UI-oriented test helper while production modal
// behavior consumes backend-neutral key events.
func (e *Editor) modalKey(key ui.Key, modifiers ui.Modifiers) bool {
	event, ok := inputadapter.KeyEvent(ui.InputEvent{Kind: ui.InputKeyDown, Key: key, Mods: modifiers})
	return ok && e.modalKeyEvent(event)
}

func TestProductionViewRoutesVimInputThroughSession(t *testing.T) {
	e := New("abc", Options{})
	e.SetKeymap("vim")
	tester := ui.NewTester(func() { e.View().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 640, 480)
	tester.Frame()
	tester.Frame()
	e.Focus()
	tester.Frame()
	tester.Frame()
	tester.TypeKey(0, ui.KeyL, "l")
	tester.TypeKey(0, ui.KeyI, "i")
	if got := e.vimController().Mode(); got != helix.ModeInsert {
		t.Fatalf("mode after entering Vim insert = %q, want insert", got)
	}
	tester.TypeKey(0, ui.KeyX, "X")
	if got := e.vimController().Mode(); got != helix.ModeInsert {
		t.Fatalf("mode after inserting one character = %q, want insert", got)
	}
	tester.KeyDown(ui.KeyEscape)
	tester.Frame()
	if got, want := e.Session.Source(), "aXbc"; got != want {
		t.Fatalf("Session source = %q, want %q", got, want)
	}
	if got := e.Session.Selection().Head; got != 1 {
		t.Fatalf("Session selection head = %d, want Vim's inserted-character offset 1", got)
	}
}

func TestVimAppendEscapeLeavesCursorOnInsertedCharacter(t *testing.T) {
	e := New("abc", Options{})
	e.SetKeymap("vim")
	e.Select(1, 1)
	e.modalText("a")
	e.typeText("X")
	e.modalKey(ui.KeyEscape, 0)
	if got, want := e.Source(), "abXc"; got != want {
		t.Fatalf("source = %q, want %q", got, want)
	}
	if got := e.Session.Selection().Head; got != 2 {
		t.Fatalf("normal-mode cursor = %d, want inserted character at offset 2", got)
	}
}

func TestVimLeadingSpaceEscapeKeepsFocusAndCaretVisible(t *testing.T) {
	e := New("alpha\n\nbeta", Options{})
	e.SetKeymap("vim")
	tester := ui.NewTester(func() { e.View().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 640, 480)
	tester.Frame()
	tester.Frame()
	e.Focus()
	tester.Frame()
	e.Select(len("alpha\n\n"), len("alpha\n\n"))
	tester.Type("i")
	tester.Type(" ")
	tester.KeyDown(ui.KeyEscape)
	tester.Frame()

	if got, want := e.Source(), "alpha\n\n beta"; got != want {
		t.Fatalf("source after Vim insert and Escape = %q, want %q", got, want)
	}
	if !e.Focused() {
		t.Fatal("Vim Escape after leading space dropped editor focus")
	}
	if _, ok := e.caretRect(e.Caret()); !ok {
		t.Fatalf("Vim caret after Escape has no visible geometry: offset=%d", e.Caret())
	}
}

func TestModalEditingSequence(t *testing.T) {
	e := New("alpha beta\n中文", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	e.modalText("d")
	e.modalText("w")
	if e.Source() != "beta\n中文" {
		t.Fatal(e.Source())
	}
	e.modalText("u")
	if e.Source() != "alpha beta\n中文" {
		t.Fatal(e.Source())
	}
	e.modalText("c")
	e.modalText("c")
	if e.vimController().Mode() != "Insert" {
		t.Fatal(e.ModeLabel())
	}
	if e.modalText("你好") {
		t.Fatal("insert text intercepted")
	}
	e.typeText("你好")
	if e.Source() != "你好\n中文" {
		t.Fatal(e.Source())
	}
}
func TestModalRejectsCompositionPayload(t *testing.T) {
	e := New("中文", Options{})
	e.SetKeymap("helix")
	if e.ModalAcceptsText() {
		t.Fatal("normal accepts IME")
	}
	e.modalText("你好")
	if e.Source() != "中文" {
		t.Fatal(e.Source())
	}
}

func TestModalNativeSequences(t *testing.T) {
	for _, tc := range []struct{ keys, want string }{{"dw", "two\nthree\n"}, {"dd", "three\n"}, {"yyp", "one two\none two\nthree\n"}, {"2dd", ""}, {"vld", "e two\nthree\n"}} {
		e := New("one two\nthree\n", Options{})
		e.SetKeymap("vim")
		e.Select(0, 0)
		for _, r := range tc.keys {
			e.imeClient.ReplaceText(nil, string(r))
		}
		if e.Source() != tc.want {
			t.Fatalf("%s: %q want %q", tc.keys, e.Source(), tc.want)
		}
	}
}

func modalKeys(e *Editor, keys string) {
	for _, r := range keys {
		e.imeClient.ReplaceText(nil, string(r))
	}
}

func TestModalFindAndRepeatGraphemeAware(t *testing.T) {
	e := New("áb界ćd界\nnext界", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	e.modalText("f")
	e.modalText("界")
	if e.Caret() != len("áb") {
		t.Fatalf("f caret=%d source offset %q", e.Caret(), e.Source()[:e.Caret()])
	}
	e.modalText(";")
	if e.Caret() != len("áb界ćd") {
		t.Fatalf("; caret=%d", e.Caret())
	}
	e.modalText(",")
	if e.Caret() != len("áb") {
		t.Fatalf(", caret=%d", e.Caret())
	}
	// Counted f searches the requested grapheme occurrence and stays in this line.
	e.Select(0, 0)
	e.modalText("2")
	e.modalText("f")
	e.modalText("界")
	if e.Caret() != len("áb界ćd") {
		t.Fatalf("2f crossed line or missed match: %d", e.Caret())
	}
}

func TestModalTillAndOperatorFind(t *testing.T) {
	e := New("abcXdefX", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	modalKeys(e, "tX")
	if e.Caret() != 2 {
		t.Fatalf("tX caret=%d", e.Caret())
	}
	e.Select(0, 0)
	modalKeys(e, "dfX")
	if e.Source() != "defX" {
		t.Fatalf("dfX source=%q", e.Source())
	}
	e.Undo()
	e.Select(len("abcXdefX"), len("abcXdefX"))
	modalKeys(e, "FX")
	if e.Caret() != 7 {
		t.Fatalf("FX caret=%d", e.Caret())
	}

	e = New("abcXdefX", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	modalKeys(e, "yfX")
	if e.Source() != "abcXdefX" || e.vimController().View().Register != "abcX" || e.vimController().Mode() != "Normal" {
		t.Fatalf("yfX source/register/mode=%q/%q/%v", e.Source(), e.vimController().View().Register, e.vimController().Mode())
	}
}

func TestModalReplaceUsesGraphemesAndPreservesTableSeparators(t *testing.T) {
	e := New("ábc", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	modalKeys(e, "2r")
	e.modalText("é")
	if e.Source() != "ééc" {
		t.Fatalf("grapheme replace=%q", e.Source())
	}
	if e.Caret() != len("é") {
		t.Fatalf("replace caret=%d", e.Caret())
	}

	table := "|a|b|\n|---|---|\n|c|d|\n"
	e = New(table, Options{})
	e.SetKeymap("vim")
	e.Select(1, 1)
	modalKeys(e, "rx")
	if e.Source() != "|x|b|\n|---|---|\n|c|d|\n" {
		t.Fatalf("table cell replace=%q", e.Source())
	}
	e.Select(2, 2) // source pipe; replacing it would corrupt the table structure
	modalKeys(e, "rz")
	if e.Source() != "|x|b|\n|---|---|\n|c|d|\n" {
		t.Fatalf("replaced table delimiter: %q", e.Source())
	}
}

func TestModalReplaceVisualSelection(t *testing.T) {
	e := New("abcdef", Options{})
	e.SetKeymap("vim")
	e.Select(1, 1)
	modalKeys(e, "vllr")
	e.modalText("x")
	if e.Source() != "axxxxf" {
		t.Fatalf("visual r source=%q", e.Source())
	}
	if e.vimController().Mode() != "Normal" || e.Session.Selection().Inclusive {
		t.Fatalf("visual r left selection active: mode=%q inclusive=%v", e.vimController().Mode(), e.Session.Selection().Inclusive)
	}
}

func TestModalFindStaysOnFoldedSourceLine(t *testing.T) {
	h := newHarness(t, foldTestSource())
	h.e.SetKeymap("vim")
	top := headingAtSource(t, h.e, "# Top")
	clickFoldChevron(h, top)
	if !h.e.isFoldedHeading(top) {
		t.Fatal("fixture section was not folded")
	}
	h.e.Select(0, 0)
	// The folded child paragraph contains C, but `fC` must remain on the
	// heading's logical source line even though its descendants are hidden.
	h.e.modalText("f")
	h.e.modalText("C")
	if h.e.Caret() != 0 {
		t.Fatalf("find crossed into folded source: caret=%d", h.e.Caret())
	}
}

func TestModalSearchSubmitRepeatReverseAndWrap(t *testing.T) {
	e := New("one alpha two alpha", Options{})
	e.SetKeymap("vim")
	e.Select(1, 1)
	e.modalText("/")
	e.modalText("alpha")
	if got := e.ModeLabel(); got != "vim Normal" || !e.vimController().View().Searching {
		t.Fatalf("mode/searching=%q/%v", got, e.vimController().View().Searching)
	}
	if len(e.vimHighlights) != 2 || e.vimCurrent != 0 {
		t.Fatalf("vim search matches/current=%d/%d", len(e.vimHighlights), e.vimCurrent)
	}
	e.modalText(" ") // query contains spaces as ordinary text
	if e.Source() != "one alpha two alpha" {
		t.Fatalf("query inserted into source: %q", e.Source())
	}
	e.modalKey(ui.KeyBackspace, 0)
	e.modalKey(ui.KeyEnter, 0)
	if e.Caret() != 4 || e.vimController().View().LastSearch != "alpha" || e.Source() != "one alpha two alpha" {
		t.Fatalf("submit caret=%d last=%q source=%q", e.Caret(), e.vimController().View().LastSearch, e.Source())
	}
	e.modalText("n")
	if e.Caret() != 14 || e.vimCurrent != 1 {
		t.Fatalf("n caret/current=%d/%d", e.Caret(), e.vimCurrent)
	}
	e.modalText("N")
	if e.Caret() != 4 || e.vimCurrent != 0 {
		t.Fatalf("N caret/current=%d/%d", e.Caret(), e.vimCurrent)
	}
	e.modalText("2")
	e.modalText("n")
	if e.Caret() != 4 {
		t.Fatalf("counted wrapped n caret=%d", e.Caret())
	}
	e.modalText("?")
	e.modalText("alpha")
	e.modalKey(ui.KeyEnter, 0)
	if e.Caret() != 14 {
		t.Fatalf("backward search caret=%d", e.Caret())
	}
}

func TestModalSearchCancelRestoresSelectionAndBackspaceGrapheme(t *testing.T) {
	e := New("áx target", Options{})
	e.SetKeymap("vim")
	e.Select(0, len("á"))
	origCaret, origAnchor := e.Caret(), e.Session.Selection().Anchor
	origInclusive := e.Session.Selection().Inclusive
	e.modalText("/")
	e.modalText("t")
	e.modalText("á")
	e.modalKey(ui.KeyBackspace, 0)
	if e.vimController().View().SearchQuery != "t" {
		t.Fatalf("backspace query=%q, want one grapheme removed", e.vimController().View().SearchQuery)
	}
	e.modalText("arget")
	e.modalKey(ui.KeyEscape, 0)
	if e.Caret() != origCaret || e.Session.Selection().Anchor != origAnchor || e.Session.Selection().Inclusive != origInclusive || e.vimController().View().Searching {
		t.Fatalf("cancel caret/anchor/selection=%d/%d/%v searching=%v", e.Caret(), e.Session.Selection().Anchor, e.Session.Selection().Inclusive, e.vimController().View().Searching)
	}
	if e.Source() != "áx target" {
		t.Fatalf("cancel changed source: %q", e.Source())
	}
}

func TestModalSearchUnicodeAndMarkdownSourceBoundaries(t *testing.T) {
	src := "# 标题\n\n[你好](note.md) | 世界\n"
	e := New(src, Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	e.modalText("/")
	e.modalText("世界")
	if got := e.ModeLabel(); got != "vim Normal" || !e.vimController().View().Searching {
		t.Fatalf("mode/searching=%q/%v", got, e.vimController().View().Searching)
	}
	e.modalKey(ui.KeyEnter, 0)
	want := len("# 标题\n\n[你好](note.md) | ")
	if e.Caret() != want {
		t.Fatalf("unicode source offset=%d want=%d source=%q", e.Caret(), want, src[:e.Caret()])
	}
	e.modalText("n")
	if e.Caret() != want {
		t.Fatalf("single occurrence wrapped to itself at %d", e.Caret())
	}
}

func TestModalSearchCommandLineOwnsKeyboardInput(t *testing.T) {
	h := newHarness(t, "one target two")
	h.e.SetKeymap("vim")
	h.caretAt(1)
	h.typ("/")
	h.frame()
	if !h.e.vimController().View().Searching || !h.e.modal.searchInputFocused {
		t.Fatalf("command line did not autofocus: searching=%v focused=%v", h.e.vimController().View().Searching, h.e.modal.searchInputFocused)
	}
	h.typ("target")
	h.key(0, ui.KeyBackspace)
	if h.e.vimController().View().SearchQuery != "targe" {
		t.Fatalf("input backspace query=%q", h.e.vimController().View().SearchQuery)
	}
	h.typ("t")
	if h.e.vimController().View().SearchQuery != "target" || h.e.Source() != "one target two" {
		t.Fatalf("query/source=%q/%q", h.e.vimController().View().SearchQuery, h.e.Source())
	}
	if len(h.e.vimHighlights) != 1 || h.e.vimCurrent != 0 {
		t.Fatalf("live command-line highlights/current=%d/%d", len(h.e.vimHighlights), h.e.vimCurrent)
	}
	h.shot("vim-search-commandline")
	h.key(0, ui.KeyEnter)
	h.frame()
	if h.e.vimController().View().Searching || h.e.Caret() != 4 || h.e.Source() != "one target two" || !h.e.Focused() {
		t.Fatalf("submit state searching=%v caret=%d source=%q editorFocused=%v", h.e.vimController().View().Searching, h.e.Caret(), h.e.Source(), h.e.Focused())
	}
}

func TestModalSearchCommandLineCancelRestoresEditorSelection(t *testing.T) {
	h := newHarness(t, "alpha beta")
	h.e.SetKeymap("vim")
	h.e.Select(1, 4)
	h.e.SetHighlights([]Range{{Start: 0, End: 5}}, 0)
	origCaret, origAnchor := h.e.Caret(), h.e.Session.Selection().Anchor
	h.typ("?")
	h.frame()
	h.typ("beta")
	if h.e.Source() != "alpha beta" {
		t.Fatalf("query changed source: %q", h.e.Source())
	}
	h.key(0, ui.KeyEscape)
	h.frame()
	if h.e.vimController().View().Searching || h.e.Caret() != origCaret || h.e.Session.Selection().Anchor != origAnchor || h.e.Source() != "alpha beta" || !h.e.Focused() {
		t.Fatalf("cancel searching=%v caret/anchor=%d/%d source=%q editorFocused=%v", h.e.vimController().View().Searching, h.e.Caret(), h.e.Session.Selection().Anchor, h.e.Source(), h.e.Focused())
	}
	if len(h.e.vimHighlights) != 0 || len(h.e.highlights) != 1 || h.e.current != 0 {
		t.Fatalf("cancel changed Cmd+F or retained Vim highlights: vim=%d cmdf=%d/%d", len(h.e.vimHighlights), len(h.e.highlights), h.e.current)
	}
}

func TestModalSearchCommandLineAcceptsIMEComposition(t *testing.T) {
	h := newHarness(t, "start 世界 end")
	h.e.SetKeymap("vim")
	h.caretAt(0)
	h.typ("/")
	h.frame()
	h.tt.Compose("世", 1)
	h.frame()
	h.tt.Compose("世界", 2)
	h.frame()
	h.tt.Type("世界")
	h.frame()
	if h.e.vimController().View().SearchQuery != "世界" || h.e.Source() != "start 世界 end" {
		active, noInput := h.tt.TextInputActive()
		t.Fatalf("IME query/source=%q/%q focused=%v editor=%v inputActive=%v noInput=%v", h.e.vimController().View().SearchQuery, h.e.Source(), h.e.modal.searchInputFocused, h.e.Focused(), active, noInput)
	}
	h.key(0, ui.KeyEnter)
	if h.e.Caret() != len("start ") || h.e.Source() != "start 世界 end" {
		t.Fatalf("IME search caret/source=%d/%q", h.e.Caret(), h.e.Source())
	}
}

func TestModalSearchCancelClearsTemporaryHighlights(t *testing.T) {
	e := New("alpha alpha", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	e.modalText("/")
	e.modalText("alpha")
	if len(e.vimHighlights) != 2 {
		t.Fatalf("temporary matches=%d", len(e.vimHighlights))
	}
	e.modalKey(ui.KeyEscape, 0)
	if len(e.vimHighlights) != 0 || e.vimHighlightsActive {
		t.Fatalf("cancel retained Vim highlights: %d active=%v", len(e.vimHighlights), e.vimHighlightsActive)
	}
}

func TestModalSearchEscapeClearsCommittedHighlights(t *testing.T) {
	e := New("alpha alpha", Options{})
	e.SetKeymap("vim")
	e.Select(0, 0)
	e.modalText("/")
	e.modalText("alpha")
	e.modalKey(ui.KeyEnter, 0)
	if len(e.vimHighlights) != 2 || !e.vimHighlightsActive {
		t.Fatalf("submitted highlights=%d active=%v", len(e.vimHighlights), e.vimHighlightsActive)
	}
	e.modalKey(ui.KeyEscape, 0)
	if len(e.vimHighlights) != 0 || e.vimHighlightsActive {
		t.Fatalf("Escape did not clear submitted Vim highlights: %d/%v", len(e.vimHighlights), e.vimHighlightsActive)
	}
}

func TestModalSearchSmartCaseUsesGraphemeStableRanges(t *testing.T) {
	e := New("Alpha alpha Älpha älpha K k K", Options{})
	if got := len(e.modalSearchRanges("alpha")); got != 2 {
		t.Fatalf("case-insensitive ASCII hits=%d", got)
	}
	if got := len(e.modalSearchRanges("Alpha")); got != 1 {
		t.Fatalf("smartcase uppercase hits=%d", got)
	}
	if got := e.modalSearchRanges("k"); len(got) != 3 || e.Source()[got[0].Start:got[0].End] != "K" {
		t.Fatalf("Unicode case-fold ranges=%+v", got)
	}
	if got := e.modalSearchRanges("K"); len(got) != 1 || e.Source()[got[0].Start:got[0].End] != "K" {
		t.Fatalf("smartcase Unicode ranges=%+v", got)
	}
	if at, ok := e.modalSearch("Alpha", 1, 1, 0); !ok || at != 0 {
		t.Fatalf("smartcase wrapped match=%d/%v", at, ok)
	}
}

func sendVim(h *harness, keys string) {
	h.t.Helper()
	for _, r := range keys {
		h.e.imeClient.ReplaceText(nil, string(r))
	}
	h.frame()
}

func TestVimLinewiseSelectionIsNativeAndMoves(t *testing.T) {
	h := newHarness(t, "alpha\nbeta\ngamma")
	h.e.SetKeymap("vim")
	h.caretAt(1)
	before, ok := h.e.caretRect(h.e.Caret())
	if !ok {
		t.Fatal("missing caret geometry before V")
	}
	sendVim(h, "V")
	current, ok := h.e.caretRect(h.e.Caret())
	if !ok || current.Y != before.Y {
		t.Fatalf("V moved caret off its source line: before=%+v after=%+v", before, current)
	}
	if got := h.e.SelectedText(); got != "alpha\n" {
		t.Fatalf("V selection = %q, want entire first source line", got)
	}
	if os.Getenv("MDEDIT_SHOTS") != "" {
		if err := os.MkdirAll(os.Getenv("MDEDIT_SHOTS"), 0o755); err != nil {
			t.Fatal(err)
		}
		h.shot("vim-linewise")
	}
	sendVim(h, "j")
	current, ok = h.e.caretRect(h.e.Caret())
	if !ok || current.Y <= before.Y {
		t.Fatalf("Vj did not put caret on the second selected line: before=%+v after=%+v", before, current)
	}
	if got := h.e.SelectedText(); got != "alpha\nbeta\n" {
		t.Fatalf("Vj selection = %q, want first two source lines", got)
	}
	sendVim(h, "k")
	if got := h.e.SelectedText(); got != "alpha\n" {
		t.Fatalf("Vk selection = %q, want first source line", got)
	}
}

func TestVimNewNativeCommandsAndUndo(t *testing.T) {
	for _, tc := range []struct{ keys, want string }{
		{"^x", "bc\ndef"},
		{"I!", "!abc\ndef"},
		{"A!", "abc!\ndef"},
		{"O!", "!\nabc\ndef"},
		{"o!", "abc\n!\ndef"},
		{"x", "ac\ndef"},
		{"X", "bc\ndef"},
		{"D", "a\ndef"},
		{"C!", "a!\ndef"},
	} {
		h := newHarness(t, "abc\ndef")
		h.e.SetKeymap("vim")
		h.caretAt(1)
		sendVim(h, tc.keys)
		if got := h.e.Source(); got != tc.want {
			t.Errorf("%s source = %q, want %q", tc.keys, got, tc.want)
		}
	}
}

func TestVimVerticalGoalResetsAfterHorizontalMotion(t *testing.T) {
	src := "0123456789 abcdefghijklmnopqrstuvwxyz 0123456789 abcdefghijklmnopqrstuvwxyz 中文混排。" +
		"0123456789 abcdefghijklmnopqrstuvwxyz 0123456789 abcdefghijklmnopqrstuvwxyz 中文混排。" +
		"0123456789 abcdefghijklmnopqrstuvwxyz 0123456789 abcdefghijklmnopqrstuvwxyz 中文混排。"
	h := newHarness(t, src)
	h.e.opts.MaxWidth = 450
	h.e.invalidate()
	h.frame()
	h.e.SetKeymap("vim")
	h.caretAt(38)
	h.e.layoutIfNeeded()
	initial, ok := h.e.caretRect(h.e.Caret())
	if !ok || initial.Y < 0 {
		t.Fatal("caret has no visible layout geometry")
	}
	sendVim(h, "j")
	h.e.layoutIfNeeded()
	afterJ, _ := h.e.caretRect(h.e.Caret())
	if afterJ.Y <= initial.Y {
		t.Fatalf("j did not move to a lower display row: before=%v after=%v", initial.Y, afterJ.Y)
	}
	sendVim(h, "h")
	h.e.layoutIfNeeded()
	current, _ := h.e.caretRect(h.e.Caret())
	if current.X >= afterJ.X {
		t.Fatalf("h did not move caret left: before=%v current=%v", afterJ.X, current.X)
	}
	wantX := current.X
	sendVim(h, "j")
	h.e.layoutIfNeeded()
	got, _ := h.e.caretRect(h.e.Caret())
	if diff := got.X - wantX; diff < -10 || diff > 10 {
		t.Fatalf("after h then j x=%v, want preserved current x=%v", got.X, wantX)
	}
	if os.Getenv("MDEDIT_SHOTS") != "" {
		if err := os.MkdirAll(os.Getenv("MDEDIT_SHOTS"), 0o755); err != nil {
			t.Fatal(err)
		}
		h.shot("vim-geometric-jk")
	}
}

func TestVimLinewiseCountReverseAndLastLine(t *testing.T) {
	t.Run("count", func(t *testing.T) {
		h := newHarness(t, "alpha\nbeta\ngamma\ndelta")
		h.e.SetKeymap("vim")
		h.caretAt(1)
		sendVim(h, "V2j")
		if got := h.e.SelectedText(); got != "alpha\nbeta\ngamma\n" {
			t.Fatalf("V2j selection = %q", got)
		}
	})
	t.Run("reverse across anchor", func(t *testing.T) {
		h := newHarness(t, "alpha\nbeta\ngamma\ndelta")
		h.e.SetKeymap("vim")
		h.caretAt(7)
		sendVim(h, "V2k")
		if got := h.e.SelectedText(); got != "alpha\nbeta\n" {
			t.Fatalf("V2k selection = %q", got)
		}
	})
	t.Run("last line without newline", func(t *testing.T) {
		h := newHarness(t, "alpha\nbeta\ngamma")
		h.e.SetKeymap("vim")
		h.caretAt(12)
		sendVim(h, "V")
		if got := h.e.SelectedText(); got != "gamma" {
			t.Fatalf("V selection = %q", got)
		}
	})
}

func TestVimCountBeforeLinewiseVisualSelectsRows(t *testing.T) {
	h := newHarness(t, "one\ntwo\nthree\nfour")
	h.e.SetKeymap("vim")
	h.caretAt(1)
	sendVim(h, "3V")
	if got := h.e.SelectedText(); got != "one\ntwo\nthree\n" {
		t.Fatalf("3V selection = %q, want three complete source lines", got)
	}
}

func TestVimInsertCommandsUseTableSelectionFocus(t *testing.T) {
	for _, command := range []string{"I", "A", "o", "O"} {
		t.Run(command, func(t *testing.T) {
			src := "before\n| a | b |\n| - | - |\n| c | d |\nafter"
			h := newHarness(t, src)
			h.e.SetKeymap("vim")
			h.e.layoutIfNeeded()
			var table *leaf
			for _, l := range h.e.leaves {
				if l.kind == kTable {
					table = l
					break
				}
			}
			if table == nil {
				t.Fatal("table did not parse")
			}
			h.e.selectTableAxis(table, tableRows, 1, 1, false)
			focus := h.e.selectionFocus()
			lineStart, lineEnd := h.e.sourceLineRange(focus)
			want := lineStart
			switch command {
			case "I":
				want = h.e.nativeLineStart(focus, true)
			case "A":
				want = lineEnd
			case "o":
				want = lineEnd + 1
			case "O":
				want = lineStart
			}
			h.e.setSessionSelection(len(src), len(src))
			h.e.modalText(command)
			if h.e.Caret() != want {
				t.Fatalf("caret=%d, want structural selection focus-derived offset %d", h.e.Caret(), want)
			}
			if h.e.tableSelection != nil || h.e.tableBridge != nil {
				t.Fatalf("%s left structural table state active", command)
			}
			if h.e.vimController().Mode() != "Insert" {
				t.Fatalf("%s mode=%q, want Insert", command, h.e.vimController().Mode())
			}
		})
	}
}

func TestVimLinewiseEditClipboardAndHistory(t *testing.T) {
	h := newHarness(t, "alpha\nbeta\ngamma")
	h.e.SetKeymap("vim")
	h.caretAt(7)
	sendVim(h, "Vd")
	h.want("alpha\ngamma")
	sendVim(h, "u")
	h.want("alpha\nbeta\ngamma")
	// Copy uses the harness-local clipboard; no system clipboard is read or written.
	h.caretAt(1)
	sendVim(h, "Vy")
	sendVim(h, "p")
	h.want("alpha\nalpha\nbeta\ngamma")
	sendVim(h, "u")
	h.want("alpha\nbeta\ngamma")

	h.caretAt(1)
	sendVim(h, "Vc")
	h.want("beta\ngamma")
	sendVim(h, "x")
	h.key(0, ui.KeyEscape)
	h.want("xbeta\ngamma")
	sendVim(h, "u")
	h.want("beta\ngamma")
	sendVim(h, "u")
	h.want("alpha\nbeta\ngamma")
}

func TestVimEditingCommandsUndoAndRedo(t *testing.T) {
	h := newHarness(t, "abc\ndef")
	h.e.SetKeymap("vim")
	h.caretAt(0)
	sendVim(h, "x")
	h.want("bc\ndef")
	sendVim(h, "u")
	h.want("abc\ndef")
	h.key(ui.Ctrl, ui.KeyR)
	h.want("bc\ndef")
}

func TestVimLinewiseModeToggleEscapeAndEmptyLine(t *testing.T) {
	h := newHarness(t, "alpha\n\nbeta")
	h.e.SetKeymap("vim")
	h.caretAt(6)
	sendVim(h, "V")
	if got := h.e.SelectedText(); got != "\n" {
		t.Fatalf("empty-line selection = %q", got)
	}
	sendVim(h, "v")
	if h.e.vimController().Sequence().Linewise || h.e.vimController().Mode() != "Visual" {
		t.Fatalf("V to v did not leave linewise mode: %#v", h.e.modal)
	}
	h.key(0, ui.KeyEscape)
	if h.e.vimController().Sequence().Linewise || h.e.vimController().Mode() != "Normal" {
		t.Fatalf("Escape left visual state: %#v", h.e.modal)
	}
	sendVim(h, "V")
	h.key(0, ui.KeyEscape)
	if h.e.vimController().Sequence().Linewise || h.e.vimController().Mode() != "Normal" {
		t.Fatalf("Escape left linewise state: %#v", h.e.modal)
	}
}

func TestVimCommandsDoNotConsumeIMECommit(t *testing.T) {
	h := newHarness(t, "中文")
	h.e.SetKeymap("vim")
	h.caretAt(0)
	h.e.imeClient.ReplaceText(nil, "你好")
	h.want("中文")
}

// TestEnterPictureLandsInTheAltText: Vim entering a picture puts its Markdown
// on the slot's first line, and the caret lands at the first column of the alt
// text rather than on the `!` at the slot's edge. The block is entered, the
// mode is still Normal, and the landing is a convenience, not a new mode.
func TestEnterPictureLandsInTheAltText(t *testing.T) {
	for _, tc := range []struct {
		name string
		walk VimBlockWalk
	}{
		{"lines", VimWalkLines},
		{"one stop", VimWalkOneStop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
			opts := h.e.Options()
			opts.VimBlockWalk = tc.walk
			h.e.SetOptions(opts)
			h.e.SetKeymap("vim")
			h.frame()
			moveVimIntoPicture(t, h, imageAt, tc.walk)
			settlePictureSource(h)

			if got, want := h.e.Caret(), imageAt+2; got != want {
				t.Fatalf("Vim's entry caret = %d, want %d, the first column of the alt text", got, want)
			}
			if src := h.e.Source(); src[h.e.Caret()-2:h.e.Caret()] != "![" {
				t.Fatalf("the entry caret %d does not sit after `![` in %q", h.e.Caret(), src[imageAt:])
			}
			if !h.e.pictureEntered(h.e.leafAt(imageAt)) {
				t.Fatal("the entry did not leave the picture's Markdown line in place")
			}
			if got := h.e.VimViewState().Mode; got != helix.ModeNormal {
				t.Fatalf("Vim entered the picture in mode %v, want normal", got)
			}
		})
	}
}

// TestEnterPictureLeavesTheSlotEdgeClean: the caret's accent must not stand on
// the slot's left edge when Vim enters. Sample a column just inside that edge
// across the caret's row and the lines above and below it: the old landing at
// column 0 painted the caret's bar there for the whole row.
func TestEnterPictureLeavesTheSlotEdgeClean(t *testing.T) {
	for _, tc := range []struct {
		name string
		walk VimBlockWalk
	}{
		{"lines", VimWalkLines},
		{"one stop", VimWalkOneStop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
			opts := h.e.Options()
			opts.VimBlockWalk = tc.walk
			h.e.SetOptions(opts)
			h.e.SetKeymap("vim")
			h.frame()
			moveVimIntoPicture(t, h, imageAt, tc.walk)
			settlePictureSource(h)

			leaf := h.e.leafAt(imageAt)
			_, slot, _, ok := h.e.pictureGeometry(leaf)
			if !ok {
				t.Fatal("the entered picture has no slot")
			}
			row, ok := h.e.caretRect(h.e.Caret())
			if !ok {
				t.Fatal("the entry caret has no geometry")
			}
			screenSlot, screenRow := screenBox(h, slot), screenBox(h, row)
			lineHeight := int(max(h.e.lk.size*h.e.lk.lh, 1))
			// The caret bar at column 0 is drawn from just below its x across
			// one line height. Sample the row itself and a line above and below
			// it, clamped to the slot.
			bands := [][2]int{
				{int(screenRow.Y) - lineHeight, int(screenRow.Y)},
				{int(screenRow.Y), int(screenRow.Y + screenRow.H)},
				{int(screenRow.Y + screenRow.H), int(screenRow.Y+screenRow.H) + lineHeight},
			}
			for _, x := range []int{int(screenSlot.X), int(screenSlot.X) + 1, int(screenSlot.X) + 2} {
				for _, band := range bands {
					y0, y1 := max(band[0], int(screenSlot.Y)), min(band[1], int(screenSlot.Y+screenSlot.H))
					if y0 >= y1 {
						continue
					}
					if y, found := accentInColumn(h.tt.Image(), h.e.lk.caret, x, y0, y1); found {
						t.Fatalf("the entered picture paints the caret's accent on the slot's left edge: x=%d y=%d (caret %d at %+v)",
							x, y, h.e.Caret(), screenRow)
					}
				}
			}
		})
	}
}

// TestEnterPictureMotionsFromTheAltText: the landing is only where the caret
// starts. Vim's own motions still work from it: 0 and ^ go to the line's
// first column, and $ to the line's last.
func TestEnterPictureMotionsFromTheAltText(t *testing.T) {
	h, imageAt := pictureSourceHarness(t, 300, 300, "sample")
	h.e.SetKeymap("vim")
	h.frame()
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	settlePictureSource(h)
	lineStart := lineStartAt(h.e.Source(), imageAt)
	lineEnd := h.e.nativeLineEndAt(imageAt)

	for _, key := range []string{"0", "^"} {
		sendVim(h, key)
		if got := h.e.Caret(); got != lineStart {
			t.Fatalf("%s from the picture's alt text put the caret at %d, want the line's first column %d", key, got, lineStart)
		}
	}
	// Back into the alt text, then to the line's last column.
	h.e.nativeSetCaret(imageAt+2, false)
	h.frame()
	sendVim(h, "$")
	if got, want := h.e.Caret(), lineEnd-1; got != want {
		t.Fatalf("$ from the picture's alt text put the caret at %d, want the line's last column %d", got, want)
	}
}

// TestEnterPictureLandsAfterTheBracketWithoutAlt: an empty alt still has the
// position after `![`, and the entry lands there: the caret is inside the
// node, past the `!` that stands on the slot's edge.
func TestEnterPictureLandsAfterTheBracketWithoutAlt(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 300, 300, VimWalkLines)
	moveVimIntoPicture(t, h, imageAt, VimWalkLines)
	if got, want := h.e.Caret(), imageAt+2; got != want {
		t.Fatalf("the empty-alt entry caret = %d, want the position after `![` %d", got, want)
	}
	if src := h.e.Source(); src[imageAt:imageAt+2] != "![" {
		t.Fatalf("the picture's source does not begin with `![`: %q", src[imageAt:])
	}
}

// TestEnterPictureOffsetFallsBackToTheFirstColumn: a source too short to hold
// the two characters after its start falls back to that start, so the offset
// never runs past the node.
func TestEnterPictureOffsetFallsBackToTheFirstColumn(t *testing.T) {
	if got := pictureEntryOffset(&leaf{start: 7, end: 8}); got != 7 {
		t.Fatalf("a one-byte source landed at %d, want its first column 7", got)
	}
	if got := pictureEntryOffset(&leaf{start: 7, end: 9}); got != 9 {
		t.Fatalf("a two-byte source landed at %d, want the position after `![` 9", got)
	}
	if got := pictureEntryOffset(nil); got != 0 {
		t.Fatalf("a nil leaf landed at %d, want 0", got)
	}
}

func pointerCell(t *testing.T, e *Editor, off int, fraction float32) (float32, float32) {
	t.Helper()
	a, ok := e.caretRect(off)
	if !ok {
		t.Fatalf("no caret geometry at %d", off)
	}
	b, ok := e.caretRect(e.nextGraphemeBoundary(off))
	if !ok || b.X <= a.X {
		t.Fatalf("no forward character geometry from %d: before=%+v after=%+v", off, a, b)
	}
	return a.X + (b.X-a.X)*fraction, a.Y + a.H/2
}

func TestVimMouseDragUsesVisualSelectionModel(t *testing.T) {
	const src = "abcd"
	for _, tc := range []struct {
		name          string
		start, target int
		motion        string
	}{
		{"forward", 1, 2, "l"},
		{"reverse", 2, 1, "h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mouse := newHarness(t, src)
			mouse.e.SetKeymap("vim")
			x, y := pointerCell(t, mouse.e, tc.start, .75)
			mouse.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y})
			if mouse.e.Caret() != tc.start {
				t.Fatalf("Vim click landed at %d, want the start of character %d", mouse.e.Caret(), tc.start)
			}
			targetX, targetY := pointerCell(t, mouse.e, tc.target, .75)
			mouse.e.dragTo(targetX, targetY)
			if mouse.e.vimController().Mode() != "Visual" || !mouse.e.Session.Selection().Inclusive {
				t.Fatalf("mouse drag mode=%q inclusive=%v, want Vim Visual inclusive selection", mouse.e.vimController().Mode(), mouse.e.Session.Selection().Inclusive)
			}

			keys := newHarness(t, src)
			keys.e.SetKeymap("vim")
			keys.e.setCaret(tc.start, false)
			sendVim(keys, "v"+tc.motion)
			if got, want := mouse.e.SelectedText(), keys.e.SelectedText(); got != want || got != "bc" {
				t.Fatalf("mouse selection=%q, Vim v-%s selection=%q; want shared selection %q", got, tc.motion, want, "bc")
			}
			if mouse.e.Session.Selection().Anchor != keys.e.Session.Selection().Anchor || mouse.e.Caret() != keys.e.Caret() {
				t.Fatalf("mouse endpoints=(%d,%d), Vim endpoints=(%d,%d)", mouse.e.Session.Selection().Anchor, mouse.e.Caret(), keys.e.Session.Selection().Anchor, keys.e.Caret())
			}
			mouse.shot("vim-mouse-visual-selection-" + tc.name)
		})
	}
}

func TestVimNormalClickAndCaretStayOnCharacter(t *testing.T) {
	const src = "abcd"
	leftHalf := newHarness(t, src)
	leftHalf.e.SetKeymap("vim")
	x, y := pointerCell(t, leftHalf.e, 2, .25) // Left half of “c”.
	leftHalf.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y})
	if leftHalf.e.Caret() != 2 {
		t.Fatalf("left-half click selected character at %d, want c at 2", leftHalf.e.Caret())
	}

	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	x, y = pointerCell(t, h.e, 3, .9) // Empty space after the last glyph.
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x + 20, Y: y})
	if h.e.Caret() != 3 {
		t.Fatalf("click after last glyph left Vim caret at %d, want last character at 3", h.e.Caret())
	}
	if got := h.e.vimNormalOffset(len(src)); got != 3 {
		t.Fatalf("normal-mode end offset=%d, want last character at 3", got)
	}
	h.e.setCaret(len(src), false)
	if h.e.Caret() != 3 {
		t.Fatalf("normal-mode caret reached empty end position %d, want 3", h.e.Caret())
	}
	h.shot("vim-normal-caret-at-end")
}

func TestVimLinewiseSelectsOneBlankLine(t *testing.T) {
	h := newHarness(t, "before\n\n\nnext")
	h.e.SetKeymap("vim")
	var blanks []*leaf
	for _, l := range h.e.leaves {
		if l.kind == kBlank {
			blanks = append(blanks, l)
		}
	}
	if len(blanks) != 2 {
		t.Fatalf("parsed %d blank lines, want two", len(blanks))
	}
	for i, blank := range blanks {
		h.e.setSessionSelection(blank.start, blank.start)
		sendVim(h, "V")
		if got := h.e.SelectedText(); got != "\n" {
			t.Fatalf("V on blank line %d selected %q, want one line break", i, got)
		}
		if h.e.vimController().Mode() != "Visual" || !h.e.Session.Selection().Linewise {
			t.Fatalf("blank-line V mode=%q linewise=%v", h.e.vimController().Mode(), h.e.Session.Selection().Linewise)
		}
		a, z := h.e.selection()
		for j, candidate := range blanks {
			if selected := h.e.selectionCoversBlankLine(candidate, a, z); selected != (i == j) {
				t.Fatalf("V on blank line %d visually selects blank line %d: range=[%d,%d)", i, j, a, z)
			}
		}
		if i == 0 {
			h.shot("vim-one-blank-line")
		}
		h.e.modalKey(ui.KeyEscape, 0)
	}
}

func TestVimMotionAcrossInlineMathKeepsItsDestination(t *testing.T) {
	const src = "before $x^2$ after\nnext"
	for _, mode := range []string{"Normal", "Visual", "Linewise Visual"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarness(t, src)
			h.e.SetKeymap("vim")
			h.e.setCaret(9, false) // Inside the collapsed math source.
			if h.e.Caret() != 9 {
				t.Fatalf("normal-mode caret normalized an interior offset to %d", h.e.Caret())
			}
			switch mode {
			case "Normal":
				sendVim(h, "l")
			case "Visual":
				sendVim(h, "vl")
			case "Linewise Visual":
				sendVim(h, "Vj")
			}
			want := 10
			if mode == "Linewise Visual" {
				want = len("before $x^2$ after\nnext") - len("next")
			}
			if h.e.Caret() != want {
				t.Fatalf("%s ended at %d, want %d", mode, h.e.Caret(), want)
			}
		})
	}
}

func TestVimBigWordMotions(t *testing.T) {
	const src = "foo,bar baz"
	for _, tc := range []struct {
		keys string
		at   int
		want int
	}{
		{"W", 0, 8},
		{"E", 0, 6},
		{"B", 10, 8},
		{"B", 8, 0},
		{"W", 4, 8},
	} {
		h := newHarness(t, src)
		h.e.SetKeymap("vim")
		h.caretAt(tc.at)
		sendVim(h, tc.keys)
		if h.e.Caret() != tc.want {
			t.Errorf("%s from %d landed at %d, want %d", tc.keys, tc.at, h.e.Caret(), tc.want)
		}
	}

	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.caretAt(0)
	sendVim(h, "w")
	if h.e.Caret() != 3 {
		t.Fatalf("lowercase w should stop at punctuation's word, got %d want 3", h.e.Caret())
	}
}

func TestVimBigWordEndSupportsOperatorAndVisualModes(t *testing.T) {
	const src = "foo,bar baz"
	for _, tc := range []struct {
		keys string
		want string
	}{
		{"dW", "baz"},
		{"dE", " baz"},
	} {
		h := newHarness(t, src)
		h.e.SetKeymap("vim")
		h.caretAt(0)
		sendVim(h, tc.keys)
		if got := h.e.Source(); got != tc.want {
			t.Errorf("%s produced %q, want %q", tc.keys, got, tc.want)
		}
	}

	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.caretAt(0)
	sendVim(h, "vE")
	if got := h.e.SelectedText(); got != "foo,bar" {
		t.Fatalf("vE selected %q, want the full WORD", got)
	}
	if !h.e.modalKey(ui.KeyEscape, 0) {
		t.Fatal("could not leave Vim visual mode")
	}
}
