package editor

import (
	"strings"
	"testing"
)

// noteAroundTheCodeBlocks is the shape of the note where pressing Enter on the
// blank line after a short paragraph scrolled the page by about a screen: a
// fenced block, a paragraph, a blank line, a long paragraph.
const noteAroundTheCodeBlocks = "# 通过一个开关熟悉整个流程\n\n" +
	"这是我们要找的入口\n\n" +
	"在主页面下面的channel栏里点击一个item，它会弹出一个小窗口\n\n" +
	"我们可以通过搜索 `Channel Enable` 这个文本找到 \n" +
	"```text\n" +
	"business_software/src/dca/gui/dialog/channel_setup_dialog.cpp:220\n" +
	"```\n" +
	"这个位置\n\n" +
	"这里文件名中`channel_setup`和我们点开的小窗口的标题`Channel Setup`对上了，而`dialog`表明这个文件对应一个弹出窗口，就是我们看到的这个窗口\n\n" +
	"这个文件结构分为四块：\n"

// TestEnterOnTheBlankLineKeepsThePageStill: pressing Enter must reveal at most
// the line it added, never scroll to somewhere else in the note.
func TestEnterOnTheBlankLineKeepsThePageStill(t *testing.T) {
	h := newHarness(t, noteAroundTheCodeBlocks)
	blank := strings.Index(noteAroundTheCodeBlocks, "这个位置\n\n") + len("这个位置\n")
	h.caretAt(blank)
	h.frame()
	before := h.e.scroll.Y
	caretBefore := h.e.selectionFocus()
	h.e.enter(false)
	h.frame()
	h.frame()
	after := h.e.scroll.Y
	line := h.e.lk.size * h.e.lk.lh
	t.Logf("caret %d -> %d, scroll %.1f -> %.1f, line %.1f, docH %.1f",
		caretBefore, h.e.selectionFocus(), before, after, line, h.e.docH)
	if jump := after - before; jump > line*3 {
		t.Fatalf("the page jumped %.1f for a one-line insertion (line %.1f)", jump, line)
	}
}
