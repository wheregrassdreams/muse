package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/markdown/render"
	"math"
	"strings"
	"testing"
)

func headingAtSource(t *testing.T, e *Editor, prefix string) *leaf {
	t.Helper()
	for _, l := range e.leaves {
		if l.kind == kHeading && l.lineStart < len(e.Source()) && len(e.Source()[l.lineStart:]) >= len(prefix) && e.Source()[l.lineStart:l.lineStart+len(prefix)] == prefix {
			return l
		}
	}
	t.Fatalf("heading %q not found in %q", prefix, e.Source())
	return nil
}

func foldTestSource() string {
	return "# Top\n\nA long first section paragraph with enough text to wrap in the test column.\n\n## Child\n\nChild paragraph.\n\n### Grandchild\n\nGrandchild paragraph.\n\n# Next\n\nVisible ending."
}

func clickFoldChevron(h *harness, heading *leaf) {
	h.t.Helper()
	x, y, size, ok := h.e.foldChevronRect(heading)
	if !ok {
		h.t.Fatalf("heading %q has no fold control", h.e.Source()[heading.lineStart:heading.end])
	}
	x += size / 2
	y += size/2 - h.e.scroll.Y()
	h.tt.ClickAt(ui.Point{X: x, Y: y})
	h.frame()
}

func TestFoldClickHidesNestedSectionWithoutChangingSource(t *testing.T) {
	h := newHarness(t, foldTestSource())
	h.e.opts.MaxWidth = 430
	h.e.invalidate()
	h.frame()
	child := headingAtSource(t, h.e, "## Child")
	next := headingAtSource(t, h.e, "# Next")
	childY, nextY := child.y, next.y
	beforeH, beforeSource := h.e.docH, h.e.Source()
	clickFoldChevron(h, headingAtSource(t, h.e, "# Top"))
	h.e.layoutIfNeeded()
	child = headingAtSource(t, h.e, "## Child")
	next = headingAtSource(t, h.e, "# Next")
	if child.y < next.y && child.y >= 0 {
		t.Fatalf("folded child remains in visible layout: child y=%v next y=%v (before child=%v next=%v)", child.y, next.y, childY, nextY)
	}
	if h.e.docH >= beforeH {
		t.Fatalf("fold did not reduce document height: before=%v after=%v", beforeH, h.e.docH)
	}
	if got := h.e.Source(); got != beforeSource {
		t.Fatalf("fold changed source: %q", got)
	}
	h.shot("folded-nested-section")
}

func TestFoldCanReopenAndAddsEllipsis(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	clickFoldChevron(h, top)
	if !h.e.isFoldedHeading(top) || !strings.Contains(top.view.disp.text, "…") {
		t.Fatalf("folded heading has no collapsed state/ellipsis: %q", top.view.disp.text)
	}
	h.shot("folded-heading-ellipsis")
	clickFoldChevron(h, top)
	if h.e.isFoldedHeading(top) || headingAtSource(t, h.e, "## Child").y < 0 {
		t.Fatal("clicking the open chevron did not restore the section")
	}
	h.shot("expanded-nested-section")
}

func TestExpandingHeadingFoldMovesCaretIntoTitleText(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	h.e.toggleFold(top)
	if !h.e.isFoldedHeading(top) {
		t.Fatal("heading setup did not fold the section")
	}
	other := strings.Index(h.e.Source(), "Visible ending")
	h.e.setSessionSelection(other, other)
	top = headingAtSource(t, h.e, "# Top")
	h.e.toggleFold(top)
	if h.e.isFoldedHeading(top) {
		t.Fatal("heading remained folded after expanding")
	}
	if got, want := h.e.Caret(), strings.Index(h.e.Source(), "Top"); got != want {
		t.Fatalf("caret after expanding = %d, want title text at %d", got, want)
	}
}

func TestFoldChevronTracksFirstDisplayedTitleLine(t *testing.T) {
	src := "# H1 title that wraps across multiple lines when the editor is narrow\n\nbody 1\n\n## H2\n\nbody 2\n\n### H3\n\nbody 3\n\n#### H4\n\nbody 4\n\n##### H5\n\nbody 5\n\n###### H6\n\nbody 6\n\nSetext title\n============\n\nbody 7\n\n# Raw source title\n\nbody 8"
	h := newHarness(t, src)
	h.e.opts.MaxWidth = 245
	h.e.invalidate()
	h.frame()

	for _, prefix := range []string{"# H1", "## H2", "### H3", "#### H4", "##### H5", "###### H6", "Setext title", "# Raw source"} {
		title := headingAtSource(t, h.e, prefix)
		if prefix == "# H1" {
			if len(title.view.layout.Lines()) < 2 {
				t.Fatal("test fixture's H1 did not wrap")
			}
		}
		if prefix == "# Raw source" {
			h.caretAt(title.start)
		}
		lines := title.view.layout.Lines()
		if len(lines) == 0 {
			t.Fatalf("heading %q has no laid out title lines", prefix)
		}
		_, y, size, ok := h.e.foldChevronRect(title)
		if !ok {
			t.Fatalf("heading %q has no fold control", prefix)
		}
		want := title.y + title.view.ty + lines[0].Rect.Y + (lines[0].Rect.H-size)/2
		if delta := y - want; delta < -0.05 || delta > 0.05 {
			t.Fatalf("heading %q chevron y=%v, want first displayed line center %v (delta %v; lines=%v)", prefix, y, want, delta, lines)
		}
	}
	if !headingAtSource(t, h.e, "Setext title").setext {
		t.Fatal("test fixture's underline heading is not Setext")
	}
}

func TestFoldChevronOnlyAppearsAndHitsWhileTitleIsHovered(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	beforeCaret, beforeAnchor, beforeScroll := h.e.Caret(), h.e.Session.Selection().Anchor, h.e.scroll
	iconX, iconY, size, ok := h.e.foldChevronRect(top)
	if !ok {
		t.Fatal("fold control setup failed")
	}
	if h.e.foldChevronAt(iconX+size/2, iconY+size/2) != nil {
		t.Fatal("unhovered fold control retained a hit target")
	}
	line := top.view.layout.Lines()[0]
	titleX := top.x + top.view.tx + line.Rect.X + line.Rect.W/2
	titleY := top.y + top.view.ty + line.Rect.Y + line.Rect.H/2
	h.e.hover(titleX, titleY)
	if h.e.foldHover != top.lineStart {
		t.Fatal("hovering the title did not reveal its fold control")
	}
	h.shot("fold-hover-title")
	// Moving from the title to the adjacent left-side arrow corridor must
	// retain the same heading as the hover target.
	h.e.hover(iconX+size/2, iconY+size/2)
	if h.e.foldHover != top.lineStart || h.e.foldChevronAt(iconX+size/2, iconY+size/2) != top {
		t.Fatal("moving into the arrow corridor hid or disconnected the fold control")
	}
	if h.e.Caret() != beforeCaret || h.e.Session.Selection().Anchor != beforeAnchor || h.e.scroll.Y() != beforeScroll.Y() {
		t.Fatal("fold hover changed caret, selection, or scroll")
	}
	h.e.toggleFold(top)
	h.e.hover(titleX, titleY)
	if h.e.foldHover != top.lineStart || !strings.Contains(top.view.disp.text, "…") {
		t.Fatal("folded heading did not retain hover visibility and its ellipsis")
	}
	lines := top.view.layout.Lines()
	_, foldedY, foldedSize, ok := h.e.foldChevronRect(top)
	if !ok || len(lines) == 0 {
		t.Fatal("folded heading lost its fold control or title layout")
	}
	wantFoldedY := top.y + top.view.ty + lines[0].Rect.Y + (lines[0].Rect.H-foldedSize)/2
	if delta := foldedY - wantFoldedY; delta < -0.05 || delta > 0.05 {
		t.Fatalf("folded chevron y=%v, want title line center %v", foldedY, wantFoldedY)
	}
	h.shot("fold-hover-folded")
	h.e.hover(980, 680)
	if h.e.foldHover != -1 || h.e.foldChevronAt(iconX+size/2, iconY+size/2) != nil {
		t.Fatal("fold control remained visible or hit-testable after leaving the title")
	}
	h.shot("fold-hover-left")
}

func TestFoldHoverAndClickUseDocumentCoordinatesAfterScroll(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 16; i++ {
		src.WriteString("# Filler\n\nparagraph text\n\n")
	}
	src.WriteString("# Scrolled heading\n\nbody\n\n# End\n\nend")
	h := newHarness(t, src.String())
	target := headingAtSource(t, h.e, "# Scrolled heading")
	h.e.scroll.ScrollTo(h.e.scroll.X(), target.y-120)
	h.frame()
	target = headingAtSource(t, h.e, "# Scrolled heading")
	line := target.view.layout.Lines()[0]
	titleX := target.x + target.view.tx + line.Rect.X + line.Rect.W/2
	titleScreenY := target.y - h.e.scroll.Y() + target.view.ty + line.Rect.Y + line.Rect.H/2
	h.tt.MoveTo(ui.Point{X: titleX, Y: titleScreenY})
	h.frame()
	if h.e.foldHover != target.lineStart {
		t.Fatalf("hovering scrolled title set foldHover=%d, want %d", h.e.foldHover, target.lineStart)
	}
	iconX, iconY, size, ok := h.e.foldChevronRect(target)
	if !ok {
		t.Fatal("scrolled heading lost fold geometry")
	}
	iconScreenY := iconY - h.e.scroll.Y() + size/2
	h.tt.MoveTo(ui.Point{X: iconX + size/2, Y: iconScreenY})
	h.frame()
	if h.e.foldHover != target.lineStart {
		t.Fatal("moving to the scrolled arrow corridor cleared the heading hover")
	}
	h.tt.ClickAt(ui.Point{X: iconX + size/2, Y: iconScreenY})
	h.frame()
	if !h.e.isFoldedHeading(target) {
		t.Fatal("clicking the scrolled arrow did not fold its heading")
	}
}

func TestNestedFoldStateSurvivesParentFold(t *testing.T) {
	h := newHarness(t, foldTestSource())
	child := headingAtSource(t, h.e, "## Child")
	top := headingAtSource(t, h.e, "# Top")
	clickFoldChevron(h, child)
	if !h.e.isFoldedHeading(child) {
		t.Fatal("child fold did not activate")
	}
	clickFoldChevron(h, top)
	clickFoldChevron(h, top)
	if !h.e.isFoldedHeading(child) || !h.e.foldHidden(headingAtSource(t, h.e, "### Grandchild")) {
		t.Fatal("unfolding the parent discarded the nested child fold")
	}
}

func TestFoldRangeSupportsSetextAndNoContentHeadings(t *testing.T) {
	h := newHarness(t, "Setext title\n============\n\nbody\n\nNext\n----\n\nlast\n\n# Empty\n\n# End")
	setext := headingAtSource(t, h.e, "Setext title")
	if !setext.setext {
		t.Fatal("fixture's first heading is not Setext")
	}
	if section, ok := h.e.foldSectionAtHeading(setext); !ok || !section.model.HasContent {
		t.Fatalf("Setext section not foldable: %+v content=%v", section, ok)
	}
	empty := headingAtSource(t, h.e, "# Empty")
	if _, ok := h.e.foldSectionAtHeading(empty); ok {
		t.Fatal("heading without content exposed a fold control")
	}
}

func TestExplicitSelectAndScrollExpandFoldedBody(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	child := headingAtSource(t, h.e, "## Child")
	clickFoldChevron(h, top)
	if !h.e.foldHidden(child) {
		t.Fatal("test setup did not hide child heading")
	}
	h.e.Select(child.start, child.end)
	if h.e.foldHidden(child) {
		t.Fatal("explicit source selection did not expand its parent fold")
	}
	clickFoldChevron(h, top)
	paragraph := paragraphContaining(h.e, "Grandchild paragraph.")
	if paragraph == nil {
		t.Fatal("test paragraph not found")
	}
	clickFoldChevron(h, top)
	h.e.ScrollToOffset(paragraph.start)
	if h.e.foldHidden(paragraph) {
		t.Fatal("explicit scroll-to-offset did not expand its parent fold")
	}
}

func TestFoldNavigationAndHitTestingSkipHiddenLeaves(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	child := headingAtSource(t, h.e, "## Child")
	childY := child.y
	clickFoldChevron(h, top)
	if !h.e.foldHidden(child) || child.y > -1000 {
		t.Fatalf("child is not projected out of layout: hidden=%v y=%v", h.e.foldHidden(child), child.y)
	}
	hitLeaf := h.e.leafAtPoint(childY)
	if hitLeaf == child || h.e.isFoldedSourceOffset(h.e.hitTest(child.x+12, childY)) {
		t.Fatal("hit testing returned hidden folded content")
	}
	h.caretAt(top.end)
	h.key(0, ui.KeyDown)
	if h.e.isFoldedSourceOffset(h.e.Caret()) {
		t.Fatalf("vertical navigation landed in hidden source at %d", h.e.Caret())
	}
	if got := h.e.nextVisibleSourceOffset(child.start, 1); h.e.isFoldedSourceOffset(got) {
		t.Fatalf("next visible source helper returned hidden offset %d", got)
	}
}

func TestVimLinewiseSelectionKeepsFocusVisibleAndCopiesHiddenSource(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	child := headingAtSource(t, h.e, "## Child")
	clickFoldChevron(h, top)
	h.e.nativeSelectLine(top.lineStart)
	h.e.nativeMoveLineSelection(1, 1)
	if h.e.isFoldedSourceOffset(h.e.Caret()) {
		t.Fatalf("linewise selection focus is hidden at %d", h.e.Caret())
	}
	if got := h.e.SelectedText(); !strings.Contains(got, "Child paragraph") {
		t.Fatalf("linewise selection lost source inside the folded section: %q", got)
	}
	if !h.e.foldHidden(child) {
		t.Fatal("linewise selection opened the fold")
	}
}

func TestClickFoldWhileCaretIsInBodyMovesCaretToVisibleHeading(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	body := paragraphContaining(h.e, "A long first section paragraph")
	h.caretAt(body.start + 5)
	clickFoldChevron(h, top)
	if h.e.isFoldedSourceOffset(h.e.Caret()) || h.e.Caret() != top.end || h.e.Session.Selection().Anchor != h.e.Caret() {
		t.Fatalf("caret remained in hidden body after folding: anchor=%d caret=%d", h.e.Session.Selection().Anchor, h.e.Caret())
	}
	if h.e.tableSelection != nil || h.e.tableBridge != nil {
		t.Fatal("fold retained a hidden table structural selection")
	}
}

func TestFoldHidesTaskTableAndImageHitTargets(t *testing.T) {
	src := "# Top\n\n- [ ] task\n\n| cell |\n| --- |\n| value |\n\n![image](missing.png)\n\n# Next\n\nend"
	h := newHarness(t, src)
	top := headingAtSource(t, h.e, "# Top")
	var task, table, picture *leaf
	for _, l := range h.e.leaves {
		if l.opensItem() {
			task = l
		}
		if l.kind == kTable {
			table = l
		}
		if l.kind == kPara && strings.Contains(h.e.Source()[l.start:l.end], "image") {
			picture = l
		}
	}
	if task == nil || table == nil || picture == nil {
		t.Fatal("fixture did not produce the task, table and image leaves")
	}
	taskY := task.y + h.e.lk.size*.8 - h.e.scroll.Y()
	taskX := h.e.colX + h.e.lk.size*itemIndent - h.e.lk.size*.9
	clickFoldChevron(h, top)
	h.frame()
	if !h.e.foldHidden(task) || !h.e.foldHidden(table) || !h.e.foldHidden(picture) {
		t.Fatal("fold did not hide all nested controls")
	}
	if _, ok := h.e.taskBoxAt(taskX, taskY); ok {
		t.Fatal("folded task checkbox kept a hit target")
	}
	if hit := h.e.leafAtPoint(table.y); hit == table {
		t.Fatal("folded table kept a mouse hit target")
	}
	for _, hit := range h.e.imageHits {
		if hit.leaf == picture {
			t.Fatal("folded image kept an image control hit target")
		}
	}
}

func TestOrdinaryHeadingSelectionDoesNotExpandFold(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	child := headingAtSource(t, h.e, "## Child")
	clickFoldChevron(h, top)
	h.e.Select(top.lineStart, top.end)
	if !h.e.isFoldedHeading(top) || !h.e.foldHidden(child) {
		t.Fatal("selecting the folded heading opened its section")
	}
}

func TestSelectAllAndCopyKeepFoldedSourceWithoutOpening(t *testing.T) {
	h := newHarness(t, foldTestSource())
	src := h.e.Source()
	top := headingAtSource(t, h.e, "# Top")
	clickFoldChevron(h, top)
	h.e.SelectAll()
	if !h.e.isFoldedHeading(top) || !h.e.foldHidden(headingAtSource(t, h.e, "## Child")) {
		t.Fatal("ordinary SelectAll expanded explicit fold")
	}
	if got := h.e.SelectedText(); got != src {
		t.Fatalf("copy selection lost folded source: %q", got)
	}
}

func TestSourceEditAndUndoClearFoldState(t *testing.T) {
	h := newHarness(t, foldTestSource())
	top := headingAtSource(t, h.e, "# Top")
	clickFoldChevron(h, top)
	if !h.e.isFoldedHeading(top) {
		t.Fatal("fold setup failed")
	}
	h.e.Replace(0, 0, "Intro\n\n")
	if len(h.e.folded) != 0 {
		t.Fatal("source edit left offset-based fold state alive")
	}
	h.e.Undo()
	if len(h.e.folded) != 0 {
		t.Fatal("undo restored stale fold state")
	}
	h.e.SetSource(foldTestSource())
	if len(h.e.folded) != 0 {
		t.Fatal("SetSource leaked fold state to the new document")
	}
}

func paragraphContaining(e *Editor, s string) *leaf {
	for _, l := range e.leaves {
		if l.kind == kPara && strings.Contains(e.Source()[l.start:l.end], s) {
			return l
		}
	}
	return nil
}

func TestBackspaceHeadingSourceOffsets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		src   string
		off   int
		want  string
		caret int
	}{
		{"before markers at document start", "## Title", 0, "## Title", 0},
		{"before markers after paragraph", "intro\n## Title", 6, "intro## Title", 5},
		{"before markers after blank line", "intro\n\n## Title", 7, "intro\n## Title", 6},
		{"before indented markers", "  ## Title", 2, " ## Title", 1},
		{"between hashes", "## Title", 1, "# Title", 0},
		{"after hashes before space", "## Title", 2, "# Title", 1},
		{"after markers", "## Title", 3, "Title", 0},
		{"after markers after paragraph", "intro\n\n## Title", 10, "intro\n\nTitle", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			h.caretAt(tc.off)
			if h.e.Caret() != tc.off {
				t.Fatalf("initial caret = %d, want source offset %d", h.e.Caret(), tc.off)
			}
			h.key(0, ui.KeyBackspace)
			h.want(tc.want)
			if h.e.Caret() != tc.caret || h.e.Session.Selection().Anchor != tc.caret {
				t.Fatalf("selection = %d..%d, want %d", h.e.Session.Selection().Anchor, h.e.Caret(), tc.caret)
			}
		})
	}
}

func TestBackspaceBeforeHeadingMarkersAfterHome(t *testing.T) {
	h := newHarness(t, "intro\n\n## Title")
	h.caretAt(10)
	h.key(0, ui.KeyLeft)
	h.key(0, ui.KeyHome)
	if h.e.Caret() != 7 {
		t.Fatalf("Home caret = %d, want 7 before ##", h.e.Caret())
	}
	h.key(0, ui.KeyBackspace)
	h.want("intro\n## Title")
}

func TestHeadingRevealsItsHashes(t *testing.T) {
	h := newHarness(t, "## 标题\n\n正文")
	h.caretAt(3) // in the heading
	if !h.shows("## 标题") {
		t.Fatalf("the heading shows %q", h.e.leaves[0].view.disp.text)
	}
	h.caretAt(10) // in the body paragraph
	if h.shows("##") {
		t.Fatalf("the heading keeps its hashes: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestHeadingMarkerRevealWaitsForPrefixSpacePosition(t *testing.T) {
	h := newHarness(t, "## 标题\n\n正文")
	opts := h.e.Options()
	opts.HeadingMarkerReveal = true
	h.e.SetOptions(opts)
	h.caretAt(3) // on the first heading character, after `## `
	if h.shows("## 标题") {
		t.Fatalf("heading markers revealed while the caret is on heading text: %q", h.e.leaves[0].view.disp.text)
	}
	h.caretAt(2) // on the separating space in the `## ` prefix
	if !h.shows("## 标题") {
		t.Fatalf("heading markers did not reveal on the prefix space: %q", h.e.leaves[0].view.disp.text)
	}
	for _, at := range []int{0, 1} { // remain navigable while moving through `##`
		h.caretAt(at)
		if !h.shows("## 标题") {
			t.Fatalf("heading prefix collapsed at source offset %d: %q", at, h.e.leaves[0].view.disp.text)
		}
		if !h.e.stopOK(h.e.leaves[0], at) {
			t.Fatalf("caret cannot enter heading prefix at source offset %d", at)
		}
	}
}

func TestHeadingMarkerRevealKeepsVimCaretOnWholeHeadingGlyph(t *testing.T) {
	h := newHarness(t, "# Home")
	opts := h.e.Options()
	opts.HeadingMarkerReveal = true
	h.e.SetOptions(opts)
	h.caretAt(2) // Vim's normal caret is on H; the prefix must stay hidden.
	if h.shows("# Home") {
		t.Fatalf("prefix revealed while caret was on H: %q", h.e.leaves[0].view.disp.text)
	}
	start, ok := h.e.caretRect(2)
	if !ok {
		t.Fatal("caret on H has no rendered position")
	}
	next, ok := h.e.caretRect(3)
	if !ok {
		t.Fatal("caret after H has no rendered position")
	}
	wantWidth := next.X - start.X
	got := h.e.blockCaretRect(start).W
	if wantWidth <= 0 || got != wantWidth {
		t.Fatalf("block caret width = %v, want full H glyph width %v", got, wantWidth)
	}
}

func TestHeadingMarkerRevealCanNavigateLeftIntoPrefix(t *testing.T) {
	h := newHarness(t, "# Home")
	h.e.SetKeymap("vim")
	opts := h.e.Options()
	opts.HeadingMarkerReveal = true
	h.e.SetOptions(opts)
	h.caretAt(2) // on H, with the marker hidden
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 1 {
		t.Fatalf("left from H landed at %d, want the separating space at 1", h.e.Caret())
	}
	if !h.shows("# Home") {
		t.Fatalf("moving left onto the prefix space did not reveal it: %q", h.e.leaves[0].view.disp.text)
	}
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 0 {
		t.Fatalf("left from the prefix space landed at %d, want # at 0", h.e.Caret())
	}
	if !h.shows("# Home") {
		t.Fatalf("heading prefix collapsed before the caret reached # : %q", h.e.leaves[0].view.disp.text)
	}
}

func TestEmptyHeadingShowsPrefixUntilTextIsTyped(t *testing.T) {
	h := newHarness(t, "## content")
	opts := h.e.Options()
	opts.HeadingMarkerReveal = true
	h.e.SetOptions(opts)
	h.caretAt(len(h.e.Source()))
	for range len("content") {
		h.key(0, ui.KeyBackspace)
	}
	if got := h.e.Source(); got != "## " {
		t.Fatalf("deleting heading text left %q, want the empty heading prefix", got)
	}
	if !h.shows("## ") {
		t.Fatalf("empty heading prefix is hidden: %q", h.e.leaves[0].view.disp.text)
	}
	h.typ("N")
	if got := h.e.Source(); got != "## N" {
		t.Fatalf("typing into the empty heading produced %q", got)
	}
	if h.shows("## ") {
		t.Fatalf("heading prefix stayed visible after text was typed: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestHeadingSectionGapCountsEditableBlankLines(t *testing.T) {
	for _, blankCount := range []int{0, 1, 2, 3} {
		src := "前一段。\n"
		for i := 0; i < blankCount; i++ {
			src += "\n"
		}
		src += "### 🎨 速绘你的想法\n标题后正文。"
		h := paragraphEditingHarness(t, src)
		var above, heading, below *leaf
		blankHeight := float32(0)
		for _, l := range h.e.leaves {
			if l.kind == kBlank {
				blankHeight += l.h
				continue
			}
			if above == nil {
				above = l
			} else if heading == nil {
				heading = l
			} else {
				below = l
			}
		}
		gap := heading.y - (above.y + above.h)
		want := max(blankHeight, markdown.HeadingTopMargin(heading.level, h.e.lk.size))
		if math.Abs(float64(gap-want)) > .1 {
			t.Fatalf("%d blanks: section gap=%v want=%v", blankCount, gap, want)
		}
		after := below.y - (heading.y + heading.h)
		if after >= gap {
			t.Fatalf("heading detached from following paragraph: above=%v below=%v", gap, after)
		}
		h.want(src)
		if blankCount == 1 {
			for _, l := range h.e.leaves {
				if l.kind == kBlank {
					h.caretAt(l.start)
					break
				}
			}
			h.shot("heading-section-spacing")
			h.want(src)
		}
	}
}

func TestHeadingSpacingKeepsDocumentStartAndSeparatesTitleFromSections(t *testing.T) {
	for _, src := range []string{"# 文档标题\n## 小标题\n正文", "\n\n# 文档标题\n## 小标题\n正文"} {
		h := paragraphEditingHarness(t, src)
		var headings []*leaf
		for _, l := range h.e.leaves {
			if l.kind == kHeading {
				headings = append(headings, l)
			}
		}
		leading := float32(0)
		if src[0] == '\n' {
			leading = 2 * h.e.lk.size * h.e.lk.lh
		}
		if math.Abs(float64(headings[0].y-h.e.padTop-leading)) > .1 {
			t.Fatal("section margin inflated document top")
		}
		gap := headings[1].y - (headings[0].y + headings[0].h)
		if gap < h.e.lk.size*2 || gap > h.e.lk.size*4 {
			t.Fatalf("page title and first section need a distinct section gap: %v", gap)
		}
		h.want(src)
	}
}

func TestQuoteContinuationPrefixRevealsOnItsOwnLine(t *testing.T) {
	const src = "> 第一行。\n> 第二行。\n> 第三行。"
	base := newHarness(t, src)
	base.caretAt(len(src))
	base.frame()
	firstText := strings.Index(src, "第一行")
	secondText := strings.Index(src, "第二行")
	thirdText := strings.Index(src, "第三行")
	baseFirst, ok := quoteViewCaret(base.e, base.e.leaves[0], firstText)
	if !ok {
		t.Fatal("normal first line has no caret geometry")
	}
	baseSecond, ok := quoteViewCaret(base.e, base.e.leaves[0], secondText)
	if !ok {
		t.Fatal("normal second line has no caret geometry")
	}
	baseThird, ok := quoteViewCaret(base.e, base.e.leaves[0], thirdText)
	if !ok {
		t.Fatal("normal third line has no caret geometry")
	}

	h := newHarness(t, src)
	secondMarker := lineStartAt(src, secondText) + 1
	h.caretAt(secondMarker)
	h.frame()
	l := h.e.leaves[0]
	if !strings.Contains(l.view.disp.text, "\n> 第二行") {
		t.Fatalf("caret in second-line quote prefix did not reveal it: %q", l.view.disp.text)
	}
	if strings.Contains(l.view.disp.text, "\n> 第三行") {
		t.Fatalf("unrelated third-line prefix was revealed: %q", l.view.disp.text)
	}
	var mapped bool
	for _, p := range l.view.disp.pieces {
		if p.kind == pText && p.marker && p.s0+l.lineStart <= secondMarker && p.s1+l.lineStart > secondMarker {
			mapped = true
		}
	}
	if !mapped {
		t.Fatalf("revealed `>` has no source-backed text piece: %+v", l.view.disp.pieces)
	}
	if _, ok := h.e.caretRect(secondMarker); !ok || !h.e.stopOK(l, secondMarker) {
		t.Fatal("caret in continuation marker has no visible stop")
	}
	first, ok := quoteViewCaret(h.e, l, firstText)
	if !ok {
		t.Fatal("revealing the second line hid first-line geometry")
	}
	second, ok := quoteViewCaret(h.e, l, secondText)
	if !ok {
		t.Fatal("revealed line content has no caret geometry")
	}
	third, ok := quoteViewCaret(h.e, l, thirdText)
	if !ok {
		t.Fatal("unrevealed third line has no caret geometry")
	}
	if math.Abs(float64(first.X-baseFirst.X)) > 1.5 {
		t.Fatalf("unrevealed first line shifted from x=%v to %v (leaf x=%v text=%q pieces=%+v)", baseFirst.X, first.X, l.x, l.view.disp.text, l.view.disp.pieces)
	}
	if math.Abs(float64(second.X-baseSecond.X)) > 8 {
		t.Fatalf("revealed second line moved too far from its content column: base=%v revealed=%v", baseSecond.X, second.X)
	}
	if math.Abs(float64(third.X-baseThird.X)) > 1.5 || third.Y != baseThird.Y {
		t.Fatalf("unrevealed third line shifted from (%v,%v) to (%v,%v)", baseThird.X, baseThird.Y, third.X, third.Y)
	}
	if first.Y != baseFirst.Y || second.Y != baseSecond.Y {
		t.Fatalf("source reveal changed line rows: first %v/%v second %v/%v", baseFirst.Y, first.Y, baseSecond.Y, second.Y)
	}
	h.shot("quote-continuation-prefix-reveal")
}

func TestNestedQuoteContinuationRevealsAllSourceMarkers(t *testing.T) {
	const src = "> 外层第一段。\n> > 内层第一段。\n> > 内层第二段。"
	h := newHarness(t, src)
	second := strings.Index(src, "内层第二段")
	line := lineStartAt(src, second)
	h.caretAt(line + 1)
	h.frame()
	l := h.e.leafAt(line + 1)
	if l == nil || l.view == nil {
		t.Fatal("nested quote marker did not resolve to a rendered leaf")
	}
	if quoteDepth(l) < 2 {
		t.Fatalf("nested quote lost its container depth: %d (%+v)", quoteDepth(l), l.conts)
	}
	if !strings.Contains(l.view.disp.text, "> > 内层第二段") {
		t.Fatalf("nested continuation prefixes were not exposed: %q", l.view.disp.text)
	}
	for _, at := range []int{line, line + 2} {
		if _, ok := h.e.caretRect(at); !ok || !h.e.stopOK(l, at) {
			t.Fatalf("nested marker at %d has no source-backed caret stop", at)
		}
	}
	h.shot("nested-quote-continuation-prefix-reveal")
}

func quoteViewCaret(e *Editor, l *leaf, source int) (ui.Rect, bool) {
	if l == nil || l.view == nil || l.view.layout == nil {
		return ui.Rect{}, false
	}
	d, ok := l.view.disp.srcToDisp(source - l.lineStart)
	if !ok {
		return ui.Rect{}, false
	}
	r := l.view.layout.Caret(d)
	r.X += unitTextX(l, l.view)
	r.Y += l.y + l.view.ty
	return r, true
}

func TestCalloutHeaderPreviewTracksExactSourceSelection(t *testing.T) {
	const src = "> [!NOTE] 提示\n> callout 正文第一行。\n> callout 正文第二行。"
	h := newHarness(t, src)
	var header *leaf
	for _, l := range h.e.leaves {
		if _, _, ok := h.e.calloutHeader(l); ok {
			header = l
		}
	}
	if header == nil {
		t.Fatal("fixture has no callout header leaf")
	}
	_, headerEnd, _ := h.e.calloutHeader(header)
	bodyText := strings.Index(src, "正文第一")
	bodySelectionEnd := bodyText + len("正文")

	// Selecting only body text leaves the semantic header projected.
	h.e.Select(bodyText, bodySelectionEnd)
	if h.e.Session.Selection().Anchor != bodyText || h.e.Session.Selection().Head != bodySelectionEnd {
		t.Fatalf("body-only source selection was rejected: %+v", h.e.Session.Selection())
	}
	h.frame()
	if h.e.calloutHeaderSourceOpen(header) {
		t.Fatal("body-only character selection opened the callout header")
	}
	if strings.Contains(header.view.disp.text, "[!NOTE]") {
		t.Fatalf("body-only selection revealed the header source: %q", header.view.disp.text)
	}
	h.shot("callout-body-only-selection")

	// A Visual-line range includes the full physical header, including `>`.
	h.e.setSessionSelection(header.lineStart, headerEnd)
	h.e.setSessionLinewise(true)
	h.e.wantReveal = true
	h.frame()
	if !h.e.calloutHeaderSourceOpen(header) {
		t.Fatal("linewise selection of the header did not open its source")
	}
	if !strings.Contains(header.view.disp.text, "> [!NOTE] 提示") {
		t.Fatalf("selected callout header source was not rendered: %q", header.view.disp.text)
	}
	h.shot("callout-header-line-selection-source")

	// Leaving the source selection restores the semantic title/icon view.
	h.e.setSessionLinewise(false)
	h.caretAt(bodyText)
	h.frame()
	if h.e.calloutHeaderSourceOpen(header) || strings.Contains(header.view.disp.text, "[!NOTE]") {
		t.Fatalf("callout header source stayed open after leaving it: %q", header.view.disp.text)
	}
	h.shot("callout-header-preview-restored")
}

func TestCalloutPrefixesRevealAcrossIndependentLeavesAndBlankQuote(t *testing.T) {
	const src = "> [!TIP] 提示\n> callout 第一段。\n>\n> callout 第二段。"
	h := newHarness(t, src)
	lines := []struct {
		name string
		text string
		want string
	}{
		{"header", "[!TIP]", "> [!TIP] 提示"},
		{"first-body", "callout 第一段", "\n> callout 第一段"},
		{"blank-quote", "", ">"},
		{"second-body", "callout 第二段", "> callout 第二段"},
	}
	for _, tc := range lines {
		t.Run(tc.name, func(t *testing.T) {
			var marker, stop int
			var l *leaf
			if tc.name == "blank-quote" {
				bodyEnd := strings.Index(src, "callout 第一段") + len("callout 第一段")
				gap := strings.Index(src[bodyEnd:], "\n>\n")
				if gap < 0 {
					t.Fatal("fixture has no standalone blank quote line after the first body paragraph")
				}
				marker = bodyEnd + gap + 1 // the `>` between the two newline bytes
				for _, candidate := range h.e.leaves {
					if candidate.kind == kBlank && candidate.lineStart == marker {
						l = candidate
						break
					}
				}
				if l == nil {
					t.Fatalf("source marker at %d did not parse as kBlank", marker)
				}
				// A blank quoted line's caret stop is after its `>`; select the
				// physical line so its one-byte source marker is visible too.
				stop = l.start
				h.e.setSessionSelection(l.lineStart, l.start)
				h.e.setSessionLinewise(true)
				h.e.wantReveal = true
				h.frame()
			} else {
				at := strings.Index(src, tc.text)
				if at < 0 {
					t.Fatalf("fixture line %q not found", tc.text)
				}
				at = lineStartAt(src, at)
				marker, stop = at+1, at+1
				h.caretAt(stop)
				h.frame()
				l = h.e.leafAt(stop)
			}
			if l == nil || l.view == nil {
				t.Fatalf("marker at %d did not resolve to a rendered leaf: leaf=%v", marker, l != nil)
			}
			if !strings.Contains(l.view.disp.text, tc.want) {
				t.Fatalf("%s marker did not reveal in its own row: %q want substring %q leaf=%+v ranges=%+v caret=%d pieces=%+v", tc.name, l.view.disp.text, tc.want, l, quoteSourcePrefixes(h.e, l), h.e.Caret(), l.view.disp.pieces)
			}
			foundStop := false
			for _, p := range l.view.disp.pieces {
				if p.kind == pText && p.marker && p.s0+l.lineStart <= marker && p.s1+l.lineStart > marker {
					foundStop = true
				}
			}
			if !foundStop || !h.e.stopOK(l, stop) {
				t.Fatalf("%s marker has no source-backed caret stop", tc.name)
			}
			h.shot("callout-prefix-step-" + tc.name)
		})
	}

	// A full linewise selection must show source prefixes without the
	// projected semantic title being painted over the selected header.
	headerLine := lineStartAt(src, strings.Index(src, "[!TIP]"))
	lastText := strings.Index(src, "callout 第二段")
	h.e.setSessionSelection(headerLine, lastText)
	h.e.setSessionLinewise(true)
	h.e.wantReveal = true
	h.frame()
	var header *leaf
	for _, l := range h.e.leaves {
		if _, _, ok := h.e.calloutHeader(l); ok {
			header = l
			break
		}
	}
	if header == nil || !h.e.calloutHeaderSourceOpen(header) {
		t.Fatal("whole-callout linewise selection did not enter header source mode")
	}
	if strings.Contains(header.view.disp.text, "提示") && strings.Count(header.view.disp.text, "提示") != 1 {
		t.Fatalf("selected header duplicates semantic title/source: %q", header.view.disp.text)
	}
	h.shot("callout-full-visual-source")
}

func TestQuoteEnterBeforeCallout(t *testing.T) {
	const src = "> 第一行\n\n> [!NOTE] 提示\n> callout body\n"
	h := paragraphEditingHarness(t, src)
	at := strings.Index(src, "\n")
	h.caretAt(at)
	h.shot("quote-before-enter")
	h.key(0, ui.KeyEnter)
	h.shot("quote-after-enter")
	h.want("> 第一行\n> \n\n> [!NOTE] 提示\n> callout body\n")
	u := h.e.unitAt(h.e.Caret())
	if u == nil || u.kind != kBlank {
		t.Fatalf("caret did not land on new blank quote line: %+v", u)
	}
	for _, c := range u.conts {
		if isCalloutContainer(c) {
			t.Fatal("new quote line incorrectly belongs to following callout")
		}
	}
	if h.e.Caret() != at+len("\n> ") {
		t.Fatalf("caret=%d want=%d", h.e.Caret(), at+len("\n> "))
	}
	r, ok := h.e.caretRect(h.e.Caret())
	for _, l := range h.e.leaves {
		if _, _, callout := h.e.calloutHeader(l); callout && (!ok || r.Y+r.H > l.y) {
			t.Fatalf("quote caret overlaps following callout: caret=%+v callout y=%v", r, l.y)
		}
	}
	h.typ("第二行")
	h.want("> 第一行\n> 第二行\n\n> [!NOTE] 提示\n> callout body\n")
}

func TestQuoteEnterAdjacentCallout(t *testing.T) {
	const src = "> 第一行\n> [!NOTE] 提示\n> callout body\n"
	h := paragraphEditingHarness(t, src)
	at := strings.Index(src, "\n")
	h.caretAt(at)
	h.key(0, ui.KeyEnter)
	h.want("> 第一行\n> \n> [!NOTE] 提示\n> callout body\n")
	h.typ("第二行")
	h.want("> 第一行\n> 第二行\n> [!NOTE] 提示\n> callout body\n")
}

func TestBlankQuoteBeforeCalloutKeepsItsOwnContainers(t *testing.T) {
	for _, prefix := range []string{"> ", "> > "} {
		src := prefix + "\n\n> [!NOTE] 提示\n> body"
		h := paragraphEditingHarness(t, src)
		h.caretAt(len(prefix))
		u := h.e.unitAt(h.e.Caret())
		if u == nil || len(u.conts) != strings.Count(prefix, ">") {
			t.Fatalf("standalone quote lost containers: %+v", u)
		}
		for _, c := range u.conts {
			if isCalloutContainer(c) {
				t.Fatal("standalone quote borrowed following callout")
			}
		}
		h.typ("text")
		h.want(prefix + "text\n\n> [!NOTE] 提示\n> body")
	}
}

func TestQuoteEnterAfterSoftContinuation(t *testing.T) {
	const quote = "> 普通引用。\n> 第二行。"
	const tail = "\n\n> [!NOTE] 提示\n> callout 的第一段。\n>\n> callout 的第二段。"
	h := paragraphEditingHarness(t, quote+tail)
	h.caretAt(len(quote))
	h.key(0, ui.KeyEnter)
	h.want(quote + "\n> " + tail)
	u := h.e.unitAt(h.e.Caret())
	if u == nil || len(u.conts) != 1 || isCalloutContainer(u.conts[0]) {
		t.Fatalf("continuation Enter moved into callout: %+v", u)
	}
	h.shot("quote-soft-continuation-enter")
	h.e.Undo()
	h.frame()
	h.want(quote + tail)
	h.e.Redo()
	h.frame()
	h.typ("第三行。")
	h.want(quote + "\n> 第三行。" + tail)
}

func softBreakHarness(t *testing.T, src string) *harness {
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.SoftBreaksAsSpaces = true
	h.e.SetOptions(opts)
	h.frame()
	return h
}

func TestMarkdownSoftAndHardBreakProjection(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"soft", "第一行\n下一行", "第一行 下一行"},
		{"spaces hard break", "第一行  \n下一行", "第一行  \n下一行"},
		{"slash hard break", "第一行\\\n下一行", "第一行\n下一行"},
		{"html hard break", "第一行<br>下一行", "第一行\n下一行"},
		{"quote continuation", "> 第一行\n> 下一行", "第一行\n下一行"},
		{"list continuation", "- 第一行\n  下一行", "第一行 下一行"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := softBreakHarness(t, tc.src)
			if got := h.e.leaves[0].view.disp.text; got != tc.want {
				t.Fatalf("display=%q want %q", got, tc.want)
			}
			if tc.name == "quote continuation" {
				v := h.e.leaves[0].view
				if got := len(v.layout.Lines()); got != 2 {
					t.Fatalf("quote layout lines=%d want 2", got)
				}
				if _, h := v.layout.Size(); h < v.font.Size*2 {
					t.Fatalf("quote layout height=%v does not contain two source lines", h)
				}
			}
			h.want(tc.src)
			h.e.Select(0, len(tc.src))
			if h.e.SelectedText() != tc.src {
				t.Fatal("copy changed source newlines")
			}
		})
	}
}

func TestSoftBreakSourceMappingEditingAndOptOut(t *testing.T) {
	const src = "first line\nsecond line"
	h := softBreakHarness(t, src)
	for _, off := range []int{len("first line"), len("first line\n"), len(src)} {
		h.caretAt(off)
		r, ok := h.e.caretRect(off)
		if !ok {
			t.Fatal("caret missing at soft break")
		}
		if got := h.e.hitTest(r.X, r.Y+r.H/2); got != off {
			t.Fatalf("source/visual roundtrip %d != %d", got, off)
		}
	}
	h.caretAt(len("first line\n"))
	h.typ("X")
	h.want("first line\nXsecond line")
	h.e.Undo()
	h.frame()
	h.want(src)
	h.caretAt(len("first line\n"))
	h.key(0, ui.KeyBackspace)
	h.want("first linesecond line")
	h.e.Undo()
	h.frame()
	h.want(src)
	opts := h.e.Options()
	opts.SoftBreaksAsSpaces = false
	h.e.SetOptions(opts)
	h.frame()
	if !strings.Contains(h.e.leaves[0].view.disp.text, "\n") {
		t.Fatal("source line mode did not restore newline")
	}
}

func TestSoftBreakParagraphAndCodeBoundariesRemain(t *testing.T) {
	const src = "first\ncontinued\n\nsecond\nparagraph\n\n```go\na := 1\nb := 2\n```"
	h := softBreakHarness(t, src)
	paras, codes := 0, 0
	for _, l := range h.e.leaves {
		if l.kind == kPara {
			paras++
			if strings.Contains(l.view.disp.text, "\n") {
				t.Fatal("soft newline remained in prose")
			}
		}
		if l.kind == kCode {
			codes++
			if !strings.Contains(l.view.disp.text, "\n") {
				t.Fatal("code newlines collapsed")
			}
		}
	}
	if paras != 2 || codes != 1 {
		t.Fatalf("paragraph/code boundaries=%d/%d", paras, codes)
	}
	h.want(src)
}

func TestSoftWrappedInlineCodeUsesWholeParagraph(t *testing.T) {
	const src = "这是一段普通正文，用来检查行内语法的展开与收起：**粗体**、*斜体*、~~删除线~~、`行内代码`、\n[链接](https://example.com)、[[双链]]、[[双链|带标签]]、#标签 #回归/编辑器，以及行内公式 $a^2+b^2=c^2$。"
	h := softBreakHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 520
	h.e.SetOptions(opts)
	h.frame()
	if strings.Contains(h.e.leaves[0].view.disp.text, "\n") {
		t.Fatal("source soft break still forced a visual line")
	}
	h.shot("markdown-soft-wrap-inline-code")
	h.want(src)
}

func TestSoftWrappedCalloutKeepsTitleRow(t *testing.T) {
	const src = "> [!NOTE] 提示\n> body\n> continuation\n\nafter"
	h := softBreakHarness(t, src)
	h.caretAt(len(src))
	l := h.e.leaves[0]
	if got := l.view.disp.text; !strings.HasPrefix(got, " \n") || strings.Count(got, "\n") != 2 || !strings.Contains(got, "body\ncontinuation") {
		t.Fatalf("callout title/body lost structural break: %q", got)
	}
	if got := len(l.view.layout.Lines()); got != 3 {
		t.Fatalf("callout layout lines=%d want title plus two body lines", got)
	}
	h.shot("markdown-soft-wrap-callout")
	h.want(src)
}
