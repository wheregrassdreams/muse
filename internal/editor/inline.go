package editor

import (
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	"github.com/wheregrassdreams/muse-editor/markdown/inline"
	"github.com/wheregrassdreams/muse-editor/markdown/paragraph"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/muse-editor/text/input"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	"github.com/wheregrassdreams/tarn/search/quickopen"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
	"path/filepath"
	"sort"
	"strings"
)

// Inline formats: a command on a selection wraps it in the format's
// markers, or takes them away when the selection is in that format; on a
// caret, it formats the word at it, or types the markers with the caret
// between them.

// inlineAround returns the innermost inline of kind around [a, z] in the
// text unit holding the caret.
func (e *Editor) inlineAround(kind syntax.IncrementalInlineKind, a, z int) (syntax.IncrementalInline, bool) {
	u := e.unitAt(e.Caret())
	if u == nil || u.id < 0 || !(u.kind == kPara || u.kind == kHeading) {
		return syntax.IncrementalInline{}, false
	}
	var best syntax.IncrementalInline
	found := false
	for _, in := range e.p.Parser().Inlines(u.id) {
		if in.Kind == kind && in.Start <= a && z <= in.End {
			if !found || in.End-in.Start < best.End-best.Start {
				best, found = in, true
			}
		}
	}
	return best, found
}

// ToggleInline formats the selection with marker (as "**"), or takes the
// format of kind away from it.
func (e *Editor) ToggleInline(kind syntax.IncrementalInlineKind, open, close string) {
	e.layoutIfNeeded()
	a, z := e.selection()
	if in, ok := e.inlineAround(kind, a, z); ok && e.phantom == nil {
		// The inline model plans delimiter removal and selection mapping; the
		// host applies only the resulting source transaction.
		markerKind := inline.MarkerGeneric
		switch in.Kind {
		case syntax.IncrementalCode:
			markerKind = inline.MarkerCode
		case syntax.IncrementalEmphasis:
			markerKind = inline.MarkerEmphasis
		case syntax.IncrementalStrong:
			markerKind = inline.MarkerStrong
		case syntax.IncrementalStrikethrough:
			markerKind = inline.MarkerStrikethrough
		}
		plan, valid := inline.UnwrapSelection(
			e.Source(), inline.Range{Start: a, End: z}, inline.Range{Start: in.Start, End: in.End}, markerKind, open, close,
		)
		if !valid {
			return
		}
		e.applyInlinePlan(plan)
		return
	}
	e.wrapInline(open, close)
}

// wrapInline puts the selection between the markers of a format, or on a
// caret, the word at it, or else types them with the caret between them.
func (e *Editor) wrapInline(open, close string) {
	e.layoutIfNeeded()
	if e.phantom != nil {
		e.typeText(open + close)
		e.setCaret(e.Caret()-len(close), false)
		return
	}
	a, z := e.selection()
	word := inline.Range{}
	if a == z {
		wa, wz := e.wordRangeAt(a)
		word = inline.Range{Start: wa, End: wz}
	}
	plan, ok := inline.WrapAtCaret(e.Source(), inline.Range{Start: a, End: z}, word, open, close)
	if !ok {
		return
	}
	e.applyInlinePlan(plan)
}

func (e *Editor) applyInlinePlan(plan inline.FormatPlan) {
	e.begin(stepEdit)
	for index := len(plan.Edits) - 1; index >= 0; index-- {
		edit := plan.Edits[index]
		e.replace(edit.Range.Start, edit.Range.End, edit.Text)
	}
	e.commit(plan.After.Anchor, plan.After.Head)
}

// ToggleBold, ToggleItalic, ToggleStrike, ToggleCode and ToggleUnderline
// format the selection.
func (e *Editor) ToggleBold()   { e.ToggleInline(syntax.IncrementalStrong, "**", "**") }
func (e *Editor) ToggleItalic() { e.ToggleInline(syntax.IncrementalEmphasis, "*", "*") }
func (e *Editor) ToggleStrike() { e.ToggleInline(syntax.IncrementalStrikethrough, "~~", "~~") }
func (e *Editor) ToggleCode()   { e.ToggleInline(syntax.IncrementalCode, "`", "`") }

// ToggleUnderline wraps the selection in <u>, or takes it away.
func (e *Editor) ToggleUnderline() {
	e.ToggleInline(syntax.IncrementalHTML, "<u>", "</u>")
}

// InsertLink makes the selection a link, with the caret in its
// destination, or edits the link at the caret.
func (e *Editor) InsertLink() {
	e.layoutIfNeeded()
	a, z := e.selection()
	if in, ok := e.inlineAround(syntax.IncrementalLink, a, z); ok && !in.Auto {
		// Select the link's destination.
		if destination, valid := inline.LinkDestination(e.Source(), inline.Range{Start: in.Start, End: in.End}); valid {
			e.Select(destination.Start, destination.End)
			return
		}
	}
	if e.phantom != nil {
		e.typeText("[]()")
		e.setCaret(e.Caret()-3, false)
		return
	}
	plan, valid := inline.PlanLink(e.Source(), inline.Range{Start: a, End: z})
	if valid {
		e.applyInlinePlan(plan)
	}
}

// InsertImage types an image's Markdown at the caret: its alt text the
// selection, the caret in its destination.
func (e *Editor) InsertImage(path string) {
	text := "![](" + path + ")"
	e.typeText(text)
	if path == "" {
		e.setCaret(e.Caret()-1, false)
	}
}

// ---------------------------------------------------------------------------
// Paragraph formats

// lineLeaf returns the text leaf at the caret, which paragraph commands act
// on.
func (e *Editor) lineLeaf() *leaf {
	e.layoutIfNeeded()
	u := e.unitAt(e.Caret())
	if u == nil || e.isCell(u) {
		return nil
	}
	return u
}

// SetHeading makes the paragraph at the caret a heading of level, or a
// paragraph for level 0.
func (e *Editor) SetHeading(level int) {
	l := e.lineLeaf()
	if l == nil {
		return
	}
	if l.kind == kPhantom {
		if level > 0 {
			e.typeText(strings.Repeat("#", level) + " ")
		}
		return
	}
	if l.kind != kPara && l.kind != kHeading {
		return
	}
	input := paragraph.HeadingInput{Source: e.Source(), Caret: e.Caret(), Level: level}
	switch {
	case l.kind == kHeading && l.setext:
		input.Shape = paragraph.SetextHeading
		input.PrefixFrom = l.start
		input.SetextFrom = lineEndAt(e.Source(), l.end)
		input.SetextTo = blockEnd(e.Source(), l)
	case l.kind == kHeading && !l.pending:
		input.Shape = paragraph.ATXHeading
		input.PrefixFrom = l.syntaxStart
		input.PrefixTo = l.start
	default:
		// The line holding the caret becomes the heading.
		ls := max(lineStartAt(e.Source(), e.Caret()), l.start)
		if ls != l.start {
			ls = lineStartAt(e.Source(), e.Caret()) + len(e.contPrefix(l))
		}
		input.InsertAt = ls
	}
	plan, ok := paragraph.PlanHeading(input)
	if !ok || len(plan.Edits) == 0 {
		return
	}
	e.begin(stepEdit)
	for _, edit := range plan.Edits {
		e.replace(edit.Start, edit.End, edit.Text)
	}
	e.commit(plan.Caret, plan.Caret)
}

// headingLevel returns the level of the heading at the caret, 0 for a
// paragraph.
func (e *Editor) headingLevel() int {
	if l := e.lineLeaf(); l != nil && l.kind == kHeading && !l.pending {
		return l.level
	}
	return 0
}

// ShiftHeading raises (dir > 0) or lowers the heading level at the caret.
func (e *Editor) ShiftHeading(dir int) {
	level, changed := paragraph.ShiftHeadingLevel(e.headingLevel(), dir)
	if changed {
		e.SetHeading(level)
	}
}

// ToggleQuote puts the block at the caret in a quotation, or takes it out
// of one.
func (e *Editor) ToggleQuote() {
	l := e.lineLeaf()
	if l == nil {
		return
	}
	if n := len(l.conts); n > 0 && l.conts[n-1].kind == cQuote {
		e.unquote(l)
		return
	}
	if l.kind == kPhantom {
		e.typeText("> ")
		return
	}
	e.prefixLines(l, "> ")
}

// prefixLines puts p at the content start of every line of a leaf.
func (e *Editor) prefixLines(l *leaf, p string) {
	cont := len(e.contPrefix(l))
	start, end := l.lineStart, blockEnd(e.Source(), l)
	e.indentLines(start, end, p, cont)
}

// ToggleList makes the paragraph at the caret an item of a list of kind
// ("-", "1." or "- [ ]"), or takes it out of its list.
func (e *Editor) ToggleList(marker string) {
	l := e.lineLeaf()
	if l == nil {
		return
	}
	if l.kind == kPhantom {
		e.typeText(marker + " ")
		return
	}
	if l.opensItem() {
		it, _ := l.innerItem()
		task := it.task != syntax.IncrementalNoTask
		plan, ok := paragraph.PlanListToggle(paragraph.ListInput{
			Source: e.Source(), Caret: e.Caret(), Marker: marker, Item: true,
			Ordered: it.ordered, Task: task, MarkerStart: it.start, ContentStart: l.start,
		})
		if !ok {
			return
		}
		if plan.Action == paragraph.ListLeave {
			e.leaveItem(l)
			return
		}
		if plan.Action != paragraph.ListEdit {
			return
		}
		e.begin(stepEdit)
		e.replace(plan.Edit.Start, plan.Edit.End, plan.Edit.Text)
		e.commit(plan.Caret, plan.Caret)
		return
	}
	if l.kind != kPara && l.kind != kHeading {
		return
	}
	plan, ok := paragraph.PlanListToggle(paragraph.ListInput{
		Source: e.Source(), Caret: e.Caret(), Marker: marker,
		EligibleText: true, InsertAt: l.syntaxStart,
	})
	if !ok || plan.Action != paragraph.ListEdit {
		return
	}
	e.begin(stepEdit)
	e.replace(plan.Edit.Start, plan.Edit.End, plan.Edit.Text)
	e.commit(plan.Caret, plan.Caret)
}

// InsertCodeBlock puts the selected lines in a fenced block of code, or
// opens an empty one below the block at the caret.
func (e *Editor) InsertCodeBlock() { e.insertFenced("```", "```") }

// InsertMathBlock opens a block of math.
func (e *Editor) InsertMathBlock() { e.insertFenced("$$", "$$") }

func (e *Editor) insertFenced(open, close string) {
	l := e.lineLeaf()
	if l == nil {
		return
	}
	if l.kind == kPhantom {
		p := e.phantom
		e.begin(stepEdit)
		e.phantom = nil
		cont := phantomPrefix(p.conts)
		text := open + "\n" + cont + "\n" + cont + close
		e.replace(p.at, p.at, p.pre+text+p.post)
		c := p.at + len(p.pre) + len(open)
		if open == "$$" {
			c += 1 + len(cont)
		}
		e.commit(c, c)
		return
	}
	cont := e.contPrefix(l)
	if l.kind == kPara && strings.TrimSpace(e.Source()[l.start:l.end]) != "" {
		// The paragraph's text goes in the block.
		body := e.Source()[l.start:l.end]
		e.begin(stepEdit)
		text := open + "\n" + cont + body + "\n" + cont + close
		e.replace(l.start, l.end, text)
		c := l.start + len(open)
		if open == "$$" {
			c += 1 + len(cont)
		}
		e.commit(c, c)
		return
	}
	end := blockEnd(e.Source(), l)
	blank := blankPrefix(cont)
	text := "\n" + blank + "\n" + cont + open + "\n" + cont + "\n" + cont + close
	e.begin(stepEdit)
	e.replace(end, end, text)
	c := end + len("\n"+blank+"\n"+cont+open)
	if open == "$$" {
		c += 1 + len(cont)
	}
	e.commit(c, c)
}

// InsertTable puts a table of rows and cols below the block at the caret,
// the caret in its first header cell.
func (e *Editor) InsertTable(rows, cols int) {
	l := e.lineLeaf()
	cont := ""
	at := len(e.Source())
	pre := "\n\n"
	if l != nil {
		cont = e.contPrefix(l)
		at = blockEnd(e.Source(), l)
		pre = "\n" + blankPrefix(cont) + "\n" + cont
	}
	if p := e.phantom; p != nil {
		at, pre = p.at, p.pre
		cont = phantomPrefix(p.conts)
	}
	var b strings.Builder
	b.WriteString("|")
	for c := 0; c < cols; c++ {
		b.WriteString("   |")
	}
	b.WriteString("\n" + cont + "|")
	for c := 0; c < cols; c++ {
		b.WriteString(" --- |")
	}
	for r := 1; r < rows; r++ {
		b.WriteString("\n" + cont + "|")
		for c := 0; c < cols; c++ {
			b.WriteString("   |")
		}
	}
	post := ""
	if p := e.phantom; p != nil {
		post = p.post
		e.phantom = nil
	}
	e.begin(stepEdit)
	e.replace(at, at, pre+b.String()+post)
	c := at + len(pre) + 2
	e.commit(c, c)
}

// InsertRule puts a thematic break below the block at the caret.
func (e *Editor) InsertRule() {
	l := e.lineLeaf()
	if l == nil {
		return
	}
	if p := e.phantom; p != nil {
		e.begin(stepEdit)
		e.phantom = nil
		e.replace(p.at, p.at, p.pre+"---"+p.post)
		e.commit(p.at+len(p.pre)+3, p.at+len(p.pre)+3)
		e.setPhantom(&phantom{at: e.Caret(), pre: "\n\n", conts: p.conts})
		return
	}
	cont := e.contPrefix(l)
	end := blockEnd(e.Source(), l)
	text := "\n" + blankPrefix(cont) + "\n" + cont + "---"
	e.begin(stepEdit)
	e.replace(end, end, text)
	e.commit(end+len(text), end+len(text))
	e.setPhantom(&phantom{at: e.Caret(), pre: "\n" + blankPrefix(cont) + "\n" + cont, conts: l.conts})
}

// ToggleTask checks or unchecks the task item the caret is in.
func (e *Editor) ToggleTask() {
	l := e.lineLeaf()
	if l == nil {
		return
	}
	if it, ok := l.innerItem(); ok && it.taskAt >= 0 {
		e.toggleTaskAt(it)
	}
}

// toggleTaskAt checks or unchecks an item's box.
func (e *Editor) toggleTaskAt(it cont) {
	at := it.taskAt
	if at < 0 || at+3 > len(e.Source()) {
		return
	}
	mark := "x"
	if it.task == syntax.IncrementalChecked {
		mark = " "
	}
	anchor, caret := e.Session.Selection().Anchor, e.Caret()
	e.actCaretStill(func() {
		e.begin(stepEdit)
		e.replace(at+1, at+2, mark)
		e.commit(anchor, caret)
	})
}

// ---------------------------------------------------------------------------
// Tables

// tableLines returns the source ranges of a table's lines: the header, the
// delimiter row and the body rows.
func (e *Editor) tableLines(t *leaf) [][2]int {
	var out [][2]int
	end := blockEnd(e.Source(), t)
	for off := t.lineStart; off <= end; {
		le := lineEndAt(e.Source(), off)
		out = append(out, [2]int{off, le})
		if le >= end || le >= len(e.Source()) {
			break
		}
		off = le + 1
	}
	return out
}

// splitRow splits a table line into its prefix and the offsets of its
// pipes.
func splitRow(src string, ln [2]int) (pipes []int) {
	for i := ln[0]; i < ln[1]; i++ {
		switch src[i] {
		case '\\':
			i++
		case '|':
			pipes = append(pipes, i)
		}
	}
	return pipes
}

// ---------------------------------------------------------------------------
// The clipboard

// Cut copies the selection and deletes it.
func (e *Editor) Cut() bool {
	if !e.Copy() {
		return false
	}
	e.deleteSelection()
	return true
}

// Paste inserts the clipboard at the selection: Markdown as it is, an
// image saved next to the document, HTML turned into Markdown, or text;
// plain pastes text only.
func (e *Editor) Paste(plain bool) {
	var data transfer.Data
	if e.opts.ReadClipboard != nil {
		data = e.opts.ReadClipboard()
	} else {
		data = e.services.ReadClipboardData(transfer.Markdown, transfer.PNG, transfer.FileList, transfer.HTML, transfer.Text)
	}
	if !plain {
		if b, err := data.Read(rectangleClipboardFormat); err == nil {
			if rows, ok := decodeRectangleClipboard(b); ok {
				e.pasteRectangle(rows)
				return
			}
		}
		if b, err := data.Read(transfer.Markdown); err == nil && len(b) > 0 {
			e.insertText(string(b))
			return
		}
		if e.opts.SaveImage != nil {
			if b, err := data.Read(transfer.PNG); err == nil && len(b) > 0 {
				if path, err := e.opts.SaveImage(b, ".png"); err == nil {
					e.typeText("![](" + linkDest(path) + ")")
					return
				}
			}
			if files, err := data.Files(); err == nil && len(files) > 0 {
				var parts []string
				for _, f := range files {
					if !isImagePath(f) {
						continue
					}
					if e.opts.ImageLocalFiles == nil {
						continue
					}
					b, err := e.opts.ImageLocalFiles.ReadFile(f)
					if err != nil {
						continue
					}
					if path, err := e.opts.SaveImage(b, strings.ToLower(filepath.Ext(f))); err == nil {
						parts = append(parts, "!["+strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))+"]("+linkDest(path)+")")
					}
				}
				if len(parts) > 0 {
					e.insertText(strings.Join(parts, "\n\n"))
					return
				}
			}
		}
		if b, err := data.Read(transfer.HTML); err == nil && richHTML(string(b)) {
			if md := strings.TrimSpace(richtext.ParseHTML(string(b)).Markdown()); md != "" {
				e.insertText(md)
				return
			}
		}
	}
	if b, err := data.Read(transfer.Text); err == nil && len(b) > 0 {
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		if e.blockInput != nil {
			e.typeBlockInput(text)
		} else {
			e.insertText(text)
		}
	}
}

// richHTML reports whether HTML has formatting worth keeping, rather than
// the colored spans an editor of code copies.
func richHTML(html string) bool {
	low := strings.ToLower(html)
	for _, tag := range []string{"<h1", "<h2", "<h3", "<h4", "<ul", "<ol", "<table", "<a ", "<strong", "<b>", "<em>", "<i>", "<blockquote", "<img"} {
		if strings.Contains(low, tag) {
			return true
		}
	}
	return false
}

// dropFiles takes files dropped on the editor: images go in at the caret,
// saved next to the document, and the others go to the app.
func (e *Editor) dropFiles(paths []string) {
	var images, others []string
	for _, p := range paths {
		if isImagePath(p) {
			images = append(images, p)
		} else {
			others = append(others, p)
		}
	}
	var parts []string
	for _, f := range images {
		path := filepath.ToSlash(f)
		if e.opts.SaveImage != nil && e.opts.ImageLocalFiles != nil {
			if b, err := e.opts.ImageLocalFiles.ReadFile(f); err == nil {
				if p, err := e.opts.SaveImage(b, strings.ToLower(filepath.Ext(f))); err == nil {
					path = p
				}
			}
		}
		parts = append(parts, "!["+strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))+"]("+linkDest(path)+")")
	}
	if len(parts) > 0 {
		e.insertText(strings.Join(parts, "\n\n"))
	}
	if len(others) > 0 && e.opts.OnDropFiles != nil {
		e.opts.OnDropFiles(others)
	}
}

// linkDest writes a path as a link's destination: in angle brackets when
// it has spaces.
func linkDest(p string) string {
	if strings.ContainsAny(p, " ()") {
		return "<" + p + ">"
	}
	return p
}

// isImagePath reports whether a dropped or pasted path is a picture: the
// renderer's own list, so a drop embeds exactly what an embed draws.
func isImagePath(p string) bool { return doctypes.IsImagePath(p) }

// insertText inserts pasted text at the selection, its lines continuing
// the containers the caret is in, as one step of undo.
func (e *Editor) insertText(text string) {
	if text == "" {
		return
	}
	e.layoutIfNeeded()
	if e.phantom != nil && e.Session.Selection().Anchor != e.Caret() {
		e.begin(stepEdit)
		e.dropPhantom()
	}
	e.trackBlankLineInput(text, stepEdit)
	if p := e.phantom; p != nil {
		cont := phantomPrefix(p.conts)
		text = strings.ReplaceAll(text, "\n", "\n"+cont)
		e.begin(stepEdit)
		e.phantom = nil
		e.replace(p.at, p.at, p.pre+text+p.post)
		e.rememberInsertedBreaks(p.at, p.pre+text+p.post)
		c := p.at + len(p.pre) + len(text)
		e.commit(c, c)
		return
	}
	a, z := e.selection()
	if u := e.unitAt(e.Caret()); u != nil && e.tableSelection == nil {
		if e.isCell(u) {
			text = strings.ReplaceAll(strings.ReplaceAll(text, "|", `\|`), "\n", " ")
		} else if cont := e.contPrefix(u); cont != "" {
			text = strings.ReplaceAll(text, "\n", "\n"+cont)
		}
	}
	e.begin(stepEdit)
	e.replace(a, z, text)
	e.commit(a+len(text), a+len(text))
}

// wikiTokenAt returns the "[[query" token under the caret: the range the
// popup completes, in the document's own source offsets, and the query it
// holds. It is the one definition of the token, so the popup's report, the
// accept and the assertion that they agree all read the same space.
//
// The token never spans a line, never stands inside code, math or raw HTML,
// never follows an escaping backslash and never closes itself with "]]".
func (e *Editor) wikiTokenAt(caret int) (start, end int, query string, ok bool) {
	src := e.Source()
	caret = max(0, min(caret, len(src)))
	e.layoutIfNeeded()
	if u := e.unitAt(caret); u != nil && (u.kind == kCode || u.kind == kMath || u.kind == kHTML || u.kind == kRaw) {
		return 0, 0, "", false
	}
	lineStart := lineStartAt(src, caret)
	prefix := src[lineStart:caret]
	open := strings.LastIndex(prefix, "[[")
	if open < 0 || open > 0 && prefix[open-1] == '\\' || strings.Contains(prefix[open+2:], "]]") {
		return 0, 0, "", false
	}
	if oddBacktickRun(prefix[:open]) {
		return 0, 0, "", false
	}
	query = prefix[open+2:]
	if strings.ContainsAny(query, "\r\n") {
		return 0, 0, "", false
	}
	return lineStart + open + 2, caret, query, true
}

// updateWikiSuggestions adapts editor source/caret state and vault-provided
// candidates to the detached inline suggestion view model.
func (e *Editor) updateWikiSuggestions() {
	close := func() { e.wikiPopup.Close() }
	if e.opts.WikiLinkSuggestions == nil && e.opts.WikiLinkSuggestionDetails == nil || e.opts.Code != "" ||
		e.Session.Selection().Anchor != e.Caret() || e.compositionText() != "" || e.phantom != nil || e.block != nil || e.tableSelection != nil {
		close()
		return
	}
	start, end, query, ok := e.wikiTokenAt(e.Caret())
	if !ok {
		close()
		return
	}
	if e.wikiPopup.DismissedFor(query, start) {
		e.wikiPopup.RefreshDismissedAnchor(query, start, end)
		return
	}

	var suggestions []vaultlinks.Suggestion
	if e.opts.WikiLinkSuggestionDetails != nil {
		suggestions = e.opts.WikiLinkSuggestionDetails(query)
	} else {
		for _, target := range e.opts.WikiLinkSuggestions(query) {
			suggestions = append(suggestions, vaultlinks.Suggestion{Target: target})
		}
	}
	seen := make(map[string]struct{}, len(suggestions))
	order := make(map[string]int, len(suggestions))
	candidates := make([]quickopen.Candidate, 0, len(suggestions))
	details := make(map[string]vaultlinks.Suggestion, len(suggestions))
	for _, suggestion := range suggestions {
		target := strings.TrimSpace(suggestion.Target)
		if target == "" {
			continue
		}
		if _, ok := seen[target]; ok {
			continue
		}
		seen[target] = struct{}{}
		order[target] = len(candidates)
		suggestion.Target = target
		details[target] = suggestion
		candidates = append(candidates, quickopen.Candidate{
			Path: target, PathText: target, Title: suggestion.Title, Aliases: suggestion.Aliases,
		})
	}
	matches := quickopen.Rank(query, candidates)
	// Quick Open uses path order to break score ties, and sorts an empty query
	// alphabetically. Wiki suggestions are already ordered by the vault's
	// catalogue; keep that order for ties so keyboard selection accepts the row
	// the user sees at that index.
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score < matches[j].Score
		}
		return order[matches[i].Path] < order[matches[j].Path]
	})
	items := make([]inlineui.Suggestion, 0, min(len(matches), inlineui.SuggestionLimit))
	catalogue := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		catalogue = append(catalogue, candidate.Path)
	}
	linkTexts := vaultlinks.LinkTexts(catalogue)
	for i := 0; i < len(matches) && i < inlineui.SuggestionLimit; i++ {
		detail := details[matches[i].Path]
		var picture *ui.Bitmap
		if e.opts.WikiLinkSuggestionThumbnail != nil {
			picture = e.opts.WikiLinkSuggestionThumbnail(matches[i].Path, inlineui.SuggestionIndicatorSize)
		}
		items = append(items, inlineui.Suggestion{
			Target: matches[i].Path, Insert: linkTexts[matches[i].Path],
			Title: detail.Title, Thumbnail: picture,
		})
	}
	e.wikiPopup.Replace(query, start, end, items)
	e.wikiStamp.set(e.Session.Revision())
}

func oddBacktickRun(s string) bool {
	count := 0
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && s[j] == '`' {
			j++
		}
		count++
		i = j
	}
	return count%2 == 1
}

func (e *Editor) wikiSuggestionKey(event input.KeyEvent) bool {
	action, handled := e.wikiPopup.HandleKey(event)
	if !handled {
		return false
	}
	e.applyWikiSuggestionAction(action)
	return true
}

func (e *Editor) linkRangeAt(off int) (Range, bool) {
	u := e.unitAt(off)
	if u == nil || u.id < 0 || u.kind != kPara && u.kind != kHeading {
		return Range{}, false
	}
	for _, in := range e.p.Parser().Inlines(u.id) {
		if in.Kind == syntax.IncrementalLink && in.Start <= off && off <= in.End {
			return Range{Start: in.Start, End: in.End}, true
		}
		if in.Kind == syntax.IncrementalText {
			for _, w := range inline.ParseWikiLinks(e.Source(), in.Start, in.End) {
				if !w.Embed && w.From <= off && off <= w.To {
					return Range{Start: w.From, End: w.To}, true
				}
			}
		}
	}
	return Range{}, false
}

// linkAt resolves a click target from the syntax snapshot without exposing
// parser nodes to app/workspace consumers.
func (e *Editor) linkAt(off int) string {
	u := e.unitAt(off)
	if u == nil || u.id < 0 || u.kind != kPara && u.kind != kHeading {
		return ""
	}
	for _, in := range e.p.Parser().Inlines(u.id) {
		switch in.Kind {
		case syntax.IncrementalLink, syntax.IncrementalImage:
			if in.Start <= off && off <= in.End {
				return in.Dest
			}
		case syntax.IncrementalText:
			for _, w := range inline.ParseWikiLinks(e.Source(), in.Start, in.End) {
				if w.From <= off && off <= w.To && !w.Embed {
					return "wiki:" + w.Target
				}
			}
		}
	}
	return ""
}

func (e *Editor) pointInLink(x, y float32, link Range) bool {
	_, ok := e.linkRectAt(x, y, link)
	return ok
}

func (e *Editor) linkRectAt(x, y float32, link Range) (ui.Rect, bool) {
	l := e.leafAtPoint(y)
	if l == nil || l.view == nil || l.view.layout == nil || link.Start >= l.end || link.End <= l.lineStart {
		return ui.Rect{}, false
	}
	v := l.view
	local := ui.Point{X: x - l.x - v.tx, Y: y - l.y - v.ty}
	for _, p := range v.disp.pieces {
		start, end := p.s0+l.lineStart, p.s1+l.lineStart
		isIcon := p.kind == pDeco && start == link.End && p.obj != nil && p.obj.linkMark
		if !isIcon && (p.kind == pDeco || end <= link.Start || start >= link.End) {
			continue
		}
		for _, r := range v.layout.SelectionRects(ui.TextInputRange{Start: p.d0, End: p.d1}) {
			if r.Contains(local.X, local.Y) {
				r.X += l.x + v.tx
				r.Y += l.y + v.ty
				return r, true
			}
		}
	}
	return ui.Rect{}, false
}

func (e *Editor) applyWikiSuggestionAction(action inlineui.Action) {
	e.wikiPopup.ApplyAction(action)
	switch action.Kind {
	case inlineui.ActionSelectionChanged:
		e.invalidate()
	case inlineui.ActionAccept:
		e.acceptWikiSuggestion(action.Index)
	case inlineui.ActionCreate:
		e.createWikiSuggestion()
	case inlineui.ActionDismiss:
		e.invalidate()
	}
}

func (e *Editor) wikiSuggestionIndexAt(x, y float32) (int, bool) {
	return e.wikiPopup.HitTest(x, y)
}

// wikiInsertionRange resolves the range one accepted row writes, and the text
// it writes. The popup reports a token range, but that range is a fact about
// the document at the revision the popup last saw. Any edit above the token
// moves it without the popup hearing — the managed frontmatter a save inserts
// is the usual one — and the stale range then names different text (or, once
// it falls before the body, the caret's clamp turns it into "the top of the
// page"). So the range is re-read from the caret the edit carried, and the
// token must still hold the query the reader chose the row from. When the
// revision has not moved, this returns exactly the range the popup reported.
func (e *Editor) wikiInsertionRange(frame inlineui.Frame) (start, end int, ok bool) {
	reportedStart, reportedEnd := frame.SourceRange()
	if reportedStart < 0 || reportedStart > reportedEnd || reportedEnd > len(e.Source()) {
		return 0, 0, false
	}
	liveStart, liveEnd, liveQuery, live := e.wikiTokenAt(e.Caret())
	if !live || liveQuery != frame.Query() {
		// The caret left the token, or the text under it became another
		// token: the rows no longer describe what Enter would write.
		return 0, 0, false
	}
	if !e.wikiStamp.is(e.Session.Revision()) {
		// The document moved under the popup. The live token is the same
		// query at its new offsets, so that is what the row writes.
		return liveStart, liveEnd, true
	}
	// Same revision: the popup's report and the live token must be the same
	// range. Anything else means the caret moved without the document (a
	// click inside the same revision), and the rows are for the old token.
	if liveStart != reportedStart || liveEnd != reportedEnd {
		return 0, 0, false
	}
	return reportedStart, reportedEnd, true
}

// wikiCatalogue returns the host's whole target catalogue. The picker ranks
// and shows a window of it, but the text a link writes is decided against the
// names the vault actually holds, so the create row asks for the same list the
// rows were ranked from. A host that filters for a query returns the catalogue
// for an empty one, as both callbacks document.
func (e *Editor) wikiCatalogue() []string {
	var targets []string
	if e.opts.WikiLinkSuggestionDetails != nil {
		for _, suggestion := range e.opts.WikiLinkSuggestionDetails("") {
			if target := strings.TrimSpace(suggestion.Target); target != "" {
				targets = append(targets, target)
			}
		}
		return targets
	}
	if e.opts.WikiLinkSuggestions != nil {
		for _, target := range e.opts.WikiLinkSuggestions("") {
			if target = strings.TrimSpace(target); target != "" {
				targets = append(targets, target)
			}
		}
	}
	return targets
}

func (e *Editor) acceptWikiSuggestion(index int) {
	frame := e.wikiPopup.Frame()
	items := frame.Items()
	if !frame.Open() || index < 0 || index >= len(items) {
		return
	}
	start, end, ok := e.wikiInsertionRange(frame)
	if !ok {
		e.updateWikiSuggestions()
		return
	}
	insert := items[index].Insert
	if insert == "" {
		insert = items[index].Target
	}
	typed := len(insert)
	if !strings.HasPrefix(e.Source()[end:], "]]") {
		insert += "]]"
	}
	e.begin(stepEdit)
	e.replace(start, end, insert)
	// The caret rests after the link's text and before its closer, whether the
	// closer was already in the source or is the one just written.
	caret := start + typed
	e.commit(caret, caret)
	e.breakCoalescing()
	e.wikiPopup.Reset()
	e.invalidate()
}

// createWikiSuggestion accepts the empty picker's create row. The host makes
// the note first and hands back the link target it actually created, which may
// carry a collision suffix; only then is the link inserted. With no callback
// the row stays inert, as it was before this was wired.
func (e *Editor) createWikiSuggestion() {
	frame := e.wikiPopup.Frame()
	target := frame.CreateTarget()
	if !frame.Open() || target == "" || e.opts.WikiLinkCreateNote == nil {
		return
	}
	start, end, ok := e.wikiInsertionRange(frame)
	if !ok {
		e.updateWikiSuggestions()
		return
	}
	link, err := e.opts.WikiLinkCreateNote(target)
	if err != nil {
		return
	}
	if strings.TrimSpace(link) != "" {
		target = link
	}
	// The created note is not in the catalogue yet, so the same rule is asked
	// of the vault's current targets plus the note just made: a stem that no
	// existing note answers to is the reading form, and a collision keeps the
	// path the host returned.
	catalogue := append(e.wikiCatalogue(), target)
	target = vaultlinks.LinkText(target, catalogue)
	insert := target
	if !strings.HasPrefix(e.Source()[end:], "]]") {
		insert += "]]"
	}
	e.begin(stepEdit)
	e.replace(start, end, insert)
	caret := start + len(target)
	e.commit(caret, caret)
	e.breakCoalescing()
	e.wikiPopup.Reset()
	e.invalidate()
}

// setWikiHover reports the link under the pointer, skipping a repeat at the
// same spot. The pointer is part of the comparison: a host that dismissed the
// preview while the pointer crossed it needs to hear that the pointer is back
// on the link, even though the link has not changed.
func (e *Editor) setWikiHover(target string, link Range, x, y float32) {
	if e.opts.OnWikiLinkHover == nil || target == e.wikiHover && link == e.wikiHoverRange && x == e.wikiHoverX && y == e.wikiHoverY {
		return
	}
	e.wikiHover, e.wikiHoverRange = target, link
	e.wikiHoverX, e.wikiHoverY = x, y
	e.opts.OnWikiLinkHover(target, link.Start, link.End)
}

// wikiLinkTargetAt returns a non-embedded wiki target only when the pointer
// is over its visible text. Parser link ranges can include hidden delimiters.
func (e *Editor) wikiLinkTargetAt(x, y float32, off int) string {
	r, ok := e.linkRangeAt(off)
	if !ok || !e.pointInLink(x, y, r) {
		return ""
	}
	u := e.unitAt(off)
	if u == nil || u.id < 0 {
		return ""
	}
	for _, in := range e.p.Parser().Inlines(u.id) {
		if in.Kind != syntax.IncrementalText {
			continue
		}
		for _, w := range inline.ParseWikiLinks(e.Source(), in.Start, in.End) {
			if w.From == r.Start && w.To == r.End && !w.Embed {
				return w.Target
			}
		}
	}
	return ""
}

// wikiLinkHoverAt reports the target under the pointer and the link's source
// range: the range is the document anchor a hover preview resolves per frame.
func (e *Editor) wikiLinkHoverAt(x, y float32, off int) (string, Range) {
	target := e.wikiLinkTargetAt(x, y, off)
	if target == "" {
		return "", Range{}
	}
	link, ok := e.linkRangeAt(off)
	if !ok {
		return target, Range{}
	}
	// The block owns the card rule: a note preview waits for the pointer. A
	// block that hosts no card never reports a hover target.
	spec, ok := e.hoverCardFor(link, blockcaps.TargetNoteLink)
	if !ok || !spec.Trigger.Holds(blockcaps.Triggers{Hover: true}) {
		return "", Range{}
	}
	return target, link
}

func (e *Editor) wikiSuggestionsView(viewport ui.Rect) {
	c := ui.Current()
	frame := e.wikiPopup.Frame()
	if frame.Open() {
		// The rows were built from the token at the revision the popup last
		// saw. A system edit above it — the managed frontmatter a save writes —
		// shifts it without the popup hearing, leaving the panel beside a range
		// that no longer holds its query. Rebuild here, before the anchor is
		// read, so the panel and the accept both follow the document.
		if _, _, query, ok := e.wikiTokenAt(e.Caret()); !ok || query != frame.Query() {
			e.updateWikiSuggestions()
			frame = e.wikiPopup.Frame()
		}
	}
	if !frame.Open() || frame.RowCount() == 0 || !e.focused {
		return
	}
	caret, ok := e.caretRect(e.Caret())
	if !ok {
		return
	}
	// The anchor is the token being completed: the two opening brackets plus
	// the query typed after them. The editor can give a caret box at either
	// end, so the anchor is their union; a range the layout cannot place falls
	// back to the caret. It is recomputed every frame, so scroll, wrapping and
	// caret movement all carry the panel with the token.
	anchor, ok := e.wikiSuggestionAnchor(frame.SourceRange())
	if !ok {
		anchor = inlineui.Anchor{Token: caret, Line: caret}
	}
	// The panel is a window layer (§24j): clamp it against the window, not
	// the page card, so it may spill onto the canvas or the sidebar. The
	// anchor is still in the editor's content space; lift it by the page's
	// origin, and Bounds subtracts the scroll.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, height := c.Size()
	window := ui.Rect{W: width, H: height}
	lift := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: viewport.X + r.X, Y: viewport.Y + r.Y, W: r.W, H: r.H}
	}
	anchor = inlineui.Anchor{Token: lift(anchor.Token), Line: lift(anchor.Line)}
	e.wikiPopup.SetBounds(inlineui.Bounds(window, anchor, e.scroll.Y(), frame.RowCount()))
	frame = e.wikiPopup.Frame()
	inlineui.Render(frame, e.applyWikiSuggestionAction)
}

// wikiSuggestionAnchor is the pair of boxes the picker is placed against, in
// content coordinates: the token around "[[query", which the panel aligns its
// leading edge to, and the line box the token sits on, which the panel must
// keep visible. The query cannot contain a newline, but a wrapped token can
// occupy more than one line, so the union of both ends is the honest token.
func (e *Editor) wikiSuggestionAnchor(start, end int) (inlineui.Anchor, bool) {
	from := max(0, start-2)
	a, ok := e.caretRect(from)
	if !ok {
		return inlineui.Anchor{}, false
	}
	b, ok := e.caretRect(end)
	if !ok {
		return inlineui.Anchor{}, false
	}
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)
	token := ui.Rect{X: x0, Y: y0, W: max(x1-x0, 1), H: max(y1-y0, 1)}
	return inlineui.Anchor{Token: token, Line: e.wikiSuggestionLine(token)}, true
}

// wikiSuggestionLine is the visible band of the line the token is on. A caret
// box is as tall as the text, not the line's leading, so the union of the two
// ends of the line is what a panel would hide when it lands too close. The
// token is unioned in as well: a caret the layout cannot place must not shrink
// the band the panel promises to clear.
func (e *Editor) wikiSuggestionLine(token ui.Rect) ui.Rect {
	start, end := e.lineEdges(e.Caret())
	line := token
	if a, ok := e.caretRect(start); ok {
		line = unionRect(line, a)
	}
	if b, ok := e.caretRect(end); ok {
		line = unionRect(line, b)
	}
	return line
}
