package editor

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	inlineblock "github.com/wheregrassdreams/muse-editor/markdown/inline"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	"github.com/wheregrassdreams/muse-editor/text/input"
	inline "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/blocks/inline"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/blockcaps"
	"github.com/wheregrassdreams/tarn/search/quickopen"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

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
	items := make([]inline.Suggestion, 0, min(len(matches), inline.SuggestionLimit))
	catalogue := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		catalogue = append(catalogue, candidate.Path)
	}
	linkTexts := vaultlinks.LinkTexts(catalogue)
	for i := 0; i < len(matches) && i < inline.SuggestionLimit; i++ {
		detail := details[matches[i].Path]
		var picture *ui.Bitmap
		if e.opts.WikiLinkSuggestionThumbnail != nil {
			picture = e.opts.WikiLinkSuggestionThumbnail(matches[i].Path, inline.SuggestionIndicatorSize)
		}
		items = append(items, inline.Suggestion{
			Target: matches[i].Path, Insert: linkTexts[matches[i].Path],
			Title: detail.Title, Thumbnail: picture,
		})
	}
	e.wikiPopup.Replace(query, start, end, items)
	e.wikiRevision = e.Session.Revision()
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
			for _, w := range inlineblock.ParseWikiLinks(e.Source(), in.Start, in.End) {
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
			for _, w := range inlineblock.ParseWikiLinks(e.Source(), in.Start, in.End) {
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

func (e *Editor) applyWikiSuggestionAction(action inline.Action) {
	e.wikiPopup.ApplyAction(action)
	switch action.Kind {
	case inline.ActionSelectionChanged:
		e.invalidate()
	case inline.ActionAccept:
		e.acceptWikiSuggestion(action.Index)
	case inline.ActionCreate:
		e.createWikiSuggestion()
	case inline.ActionDismiss:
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
func (e *Editor) wikiInsertionRange(frame inline.Frame) (start, end int, ok bool) {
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
	if e.Session.Revision() != e.wikiRevision {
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
		for _, w := range inlineblock.ParseWikiLinks(e.Source(), in.Start, in.End) {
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

func (e *Editor) wikiSuggestionsView(c *ui.Context, viewport ui.Rect) {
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
		anchor = inline.Anchor{Token: caret, Line: caret}
	}
	// The panel is a window layer (§24j): clamp it against the window, not
	// the page card, so it may spill onto the canvas or the sidebar. The
	// anchor is still in the editor's content space; lift it by the page's
	// origin, and Bounds subtracts the scroll.
	width, height := c.Size()
	window := ui.Rect{W: width, H: height}
	lift := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: viewport.X + r.X, Y: viewport.Y + r.Y, W: r.W, H: r.H}
	}
	anchor = inline.Anchor{Token: lift(anchor.Token), Line: lift(anchor.Line)}
	e.wikiPopup.SetBounds(inline.Bounds(window, anchor, e.scroll.Y, frame.RowCount()))
	frame = e.wikiPopup.Frame()
	inline.Render(c, frame, e.applyWikiSuggestionAction)
}

// wikiSuggestionAnchor is the pair of boxes the picker is placed against, in
// content coordinates: the token around "[[query", which the panel aligns its
// leading edge to, and the line box the token sits on, which the panel must
// keep visible. The query cannot contain a newline, but a wrapped token can
// occupy more than one line, so the union of both ends is the honest token.
func (e *Editor) wikiSuggestionAnchor(start, end int) (inline.Anchor, bool) {
	from := max(0, start-2)
	a, ok := e.caretRect(from)
	if !ok {
		return inline.Anchor{}, false
	}
	b, ok := e.caretRect(end)
	if !ok {
		return inline.Anchor{}, false
	}
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)
	token := ui.Rect{X: x0, Y: y0, W: max(x1-x0, 1), H: max(y1-y0, 1)}
	return inline.Anchor{Token: token, Line: e.wikiSuggestionLine(token)}, true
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
