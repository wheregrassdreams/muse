package vim

import (
	"strings"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

const (
	IntentScrollLineTop    = "vim.scroll-caret-line.top"
	IntentScrollLineCenter = "vim.scroll-caret-line.center"
	IntentScrollLineBottom = "vim.scroll-caret-line.bottom"
	IntentFoldClose        = "vim.fold.close-at-caret"
	IntentFoldCloseNested  = "vim.fold.close-recursively-at-caret"
	IntentFoldOpen         = "vim.fold.open-at-caret"
	IntentFoldOpenNested   = "vim.fold.open-recursively-at-caret"
	IntentFoldToggle       = "vim.fold.toggle-at-caret"
	IntentFoldToggleNested = "vim.fold.toggle-recursively-at-caret"
	IntentFoldCloseAll     = "vim.fold.close-all"
	IntentFoldOpenAll      = "vim.fold.open-all"
	IntentRevealCaret      = "vim.reveal-caret"
	IntentPasteBlockBefore = "vim.paste-block-before"
	IntentPasteBlockAfter  = "vim.paste-block-after"
	IntentPasteTableBefore = "vim.paste-table-before"
	IntentPasteTableAfter  = "vim.paste-table-after"
	IntentMoveDisplayUp    = "vim.move-display-line-up"
	IntentMoveDisplayDown  = "vim.move-display-line-down"
)

// LinewiseOperatorRange returns the source range used by a doubled linewise
// operator. Delete/yank include the selected trailing LF when present. Delete
// of the final non-empty line consumes its preceding LF. Change leaves line
// separators intact so inserted text replaces only line contents.
func LinewiseOperatorRange(src text.View, caret text.Offset, count int, operator string) text.Range {
	line := lineStart(src, caret)
	start, end := line, lineBounds(src, line).contentEnd
	for i := 1; i < max(count, 1); i++ {
		if end < text.Offset(src.Len()) {
			end++
			end = lineBounds(src, end).contentEnd
		}
	}
	if operator == "c" {
		if end > start && byteAt(src, end-1) == '\n' {
			end--
		}
	} else if end < text.Offset(src.Len()) {
		end++
	} else if operator == "d" && start > 0 && start < text.Offset(src.Len()) {
		start--
	}
	return text.Range{From: start, To: end}
}

// FirstGrapheme returns the first extended grapheme cluster in a Vim
// character command's committed text.
func FirstGrapheme(value string) string {
	buffer, err := text.NewBuffer(value)
	if err != nil || buffer.Empty() {
		return ""
	}
	view := buffer.View()
	end := view.NextGrapheme(0)
	return view.Slice(text.Range{From: 0, To: end})
}

// TrimLastGrapheme removes the final extended grapheme cluster, as search
// prompt Backspace should.
func TrimLastGrapheme(value string) string {
	buffer, err := text.NewBuffer(value)
	if err != nil || buffer.Empty() {
		return ""
	}
	view := buffer.View()
	end := view.PreviousGrapheme(text.Offset(view.Len()))
	return view.Slice(text.Range{From: 0, To: end})
}

// LinewiseRegisterPayload repeats a linewise register without retaining a
// trailing newline from the stored register value.
func LinewiseRegisterPayload(value string, count int) string {
	lines := strings.Split(strings.TrimSuffix(value, "\n"), "\n")
	var repeated strings.Builder
	for i := 0; i < max(count, 1); i++ {
		if i > 0 {
			repeated.WriteByte('\n')
		}
		repeated.WriteString(strings.Join(lines, "\n"))
	}
	return repeated.String()
}

func interpretZCommand(key string, count int) (text.Intent, bool) {
	name := ""
	switch key {
	case "t":
		name = IntentScrollLineTop
	case "z":
		name = IntentScrollLineCenter
	case "b":
		name = IntentScrollLineBottom
	case "c":
		name = IntentFoldClose
	case "C":
		name = IntentFoldCloseNested
	case "o":
		name = IntentFoldOpen
	case "O":
		name = IntentFoldOpenNested
	case "a":
		name = IntentFoldToggle
	case "A":
		name = IntentFoldToggleNested
	case "v":
		name = IntentRevealCaret
	case "M":
		name = IntentFoldCloseAll
	case "R":
		name = IntentFoldOpenAll
	default:
		return text.Intent{}, true
	}
	return text.Intent{Name: name, Count: count}, true
}

func lineStartAtNumber(src text.View, lineNumber int) text.Offset {
	if lineNumber <= 0 {
		return 0
	}
	start := text.Offset(0)
	for i := 0; i < lineNumber; i++ {
		bounds := lineBounds(src, start)
		if bounds.nextStart == start {
			return text.Offset(src.Len())
		}
		start = bounds.nextStart
	}
	return start
}
