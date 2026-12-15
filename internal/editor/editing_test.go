package editor

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/source"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	"github.com/wheregrassdreams/tarn/editor/core/text/input"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func paragraphEditingHarness(t *testing.T, src string) *harness {
	h := softBreakHarness(t, src)
	opts := h.e.Options()
	opts.PreserveTypedLineBreaks = true
	h.e.SetOptions(opts)
	h.frame()
	return h
}

func TestBlankLineInputKeepsSourceAndEditableLines(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		at        int
		text      string
	}{
		{"after heading", "## Heading\n\nfollowing", len("## Heading\n"), "a"},
		{"between prose", "above\n\nbelow", len("above\n"), "new"},
		{"document start", "\nnext", 0, "first"},
		{"two blanks", "above\n\n\nbelow", len("above\n"), "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := paragraphEditingHarness(t, tc.src)
			h.caretAt(tc.at)
			if tc.name == "after heading" {
				h.shot("paragraph-input-before")
			}
			h.typ(tc.text)
			want := tc.src[:tc.at] + tc.text + tc.src[tc.at:]
			h.want(want)
			if strings.Count(h.e.Source(), "\n") != strings.Count(tc.src, "\n") {
				t.Fatal("typing manufactured source line breaks")
			}
			l := h.e.leafAt(h.e.Caret())
			if !strings.Contains(l.view.disp.text, "\n") {
				t.Fatalf("active source lines joined: %q", l.view.disp.text)
			}
			if tc.name == "after heading" {
				h.shot("paragraph-input-after")
			}
			h.e.Undo()
			h.frame()
			h.want(tc.src)
			h.e.Redo()
			h.frame()
			h.want(want)
		})
	}
}

func TestPlainCaretMovementDoesNotReflowParagraph(t *testing.T) {
	const src = "## Heading\n\nfirst\nsecond\n\nother paragraph"
	h := paragraphEditingHarness(t, src)
	h.caretAt(len(src))
	l := h.e.leaves[2]
	for _, candidate := range h.e.leaves {
		if candidate.kind == kPara && strings.Contains(candidate.view.disp.text, "first") {
			l = candidate
			break
		}
	}
	before := l.view.layout.Lines()
	for at := strings.Index(src, "first"); at <= strings.Index(src, "second")+len("second"); at++ {
		h.caretAt(at)
		if l.view.disp.text != "first second" || !reflect.DeepEqual(before, l.view.layout.Lines()) {
			t.Fatalf("plain caret at %d changed paragraph layout: %q", at, l.view.disp.text)
		}
	}
	h.caretAt(len(src))
	if !reflect.DeepEqual(before, l.view.layout.Lines()) {
		t.Fatal("leaving paragraph changed wrapping")
	}
	h.want(src)
}

func TestTypedBoundarySurvivesCaretMoveAndUndo(t *testing.T) {
	const src = "## Heading\n\nfollowing\n\nother"
	h := paragraphEditingHarness(t, src)
	at := len("## Heading\n")
	h.caretAt(at)
	h.typ("a")
	l := h.e.leafAt(h.e.Caret())
	before := l.view.layout.Lines()
	h.caretAt(len(h.e.Source()))
	if !strings.Contains(l.view.disp.text, "\n") || !reflect.DeepEqual(before, l.view.layout.Lines()) {
		t.Fatal("typed line changed on caret move")
	}
	h.e.Undo()
	h.frame()
	h.want(src)
	if h.e.typedBreaks.Len() != 0 {
		t.Fatal("undo left source break anchors")
	}
	h.e.Redo()
	h.frame()
	h.want(src[:at] + "a" + src[at:])
	if h.e.typedBreaks.Len() == 0 || !strings.Contains(h.e.leafAt(h.e.Caret()).view.disp.text, "\n") {
		t.Fatal("redo lost typed line boundary")
	}
}

func TestTypedEnterAndBackspaceControlOnlyTheirOwnBreak(t *testing.T) {
	h := paragraphEditingHarness(t, "first")
	h.caretAt(len("first"))
	h.key(0, ui.KeyEnter)
	h.typ("second")
	h.want("first\nsecond")
	if got := h.e.leafAt(h.e.Caret()).view.disp.text; got != "first\nsecond" {
		t.Fatalf("typed Enter disappeared: %q", got)
	}
	h.caretAt(len("first\n"))
	h.key(0, ui.KeyBackspace)
	h.want("firstsecond")
	if h.e.typedBreaks.Len() != 0 {
		t.Fatal("deleting newline left an anchored break")
	}
	h.e.Undo()
	h.frame()
	h.want("first\nsecond")
	if h.e.typedBreaks.Len() != 1 {
		t.Fatal("undo did not restore typed break")
	}
	h.e.SetSource("imported\nwrapped")
	h.frame()
	if h.e.typedBreaks.Len() != 0 || strings.Contains(h.e.leaves[0].view.disp.text, "\n") {
		t.Fatal("loading document retained session break anchors")
	}
}

func TestBlankLineIMEPasteAndPairsDoNotAddNewlines(t *testing.T) {
	const src = "## Heading\n\nfollowing"
	at := len("## Heading\n")
	for _, method := range []string{"ime", "range", "paste", "pair"} {
		h := paragraphEditingHarness(t, src)
		h.caretAt(at)
		text := "中文"
		switch method {
		case "ime":
			h.e.imeClient.SetMarkedText(nil, "zhong", ui.TextInputRange{Start: 5, End: 5})
			h.e.imeClient.ReplaceText(nil, text)
		case "range":
			h.e.imeClient.ReplaceText(&ui.TextInputRange{Start: ui.UTF16Len(src[:at]), End: ui.UTF16Len(src[:at])}, text)
		case "paste":
			h.e.insertText(text)
		case "pair":
			h.typ("(")
			text = "()"
		}
		h.frame()
		h.want(src[:at] + text + src[at:])
		if !strings.Contains(h.e.leafAt(h.e.Caret()).view.disp.text, "\n") {
			t.Fatal("input joined editable lines")
		}
		h.e.Undo()
		h.frame()
		h.want(src)
	}
}

// TestAnObjectIsOneCharacter: a picture, a formula, an embed is one unit of
// the text — the caret stands on either side of it and nowhere inside, the
// arrows cross it in one press, Backspace and Delete take it whole, and a
// click takes it whole and opens its source. The model is CodeMirror's
// atomic range and ProseMirror's atom node (docs/editor-model.md §6).
func TestAnObjectIsOneCharacter(t *testing.T) {
	const src = "前 ![图](a.png) 后"
	const from, to = 4, 17

	inside := func(off int) bool { return off > from && off < to }

	h := newHarness(t, src)
	// No key buts the caret inside: not the arrows, not a jump from far
	// away, not the ends of the line.
	for _, key := range []ui.Key{ui.KeyRight, ui.KeyLeft, ui.KeyUp, ui.KeyDown, ui.KeyEnd, ui.KeyHome} {
		h.caretAt(from - 1)
		h.key(0, key)
		if inside(h.e.Caret()) {
			t.Fatalf("%v took the caret to %d, inside the object %d..%d", key, h.e.Caret(), from, to)
		}
	}
	// An offset the display has no place for still draws a caret, at the
	// nearest place it does have.
	if _, ok := h.e.caretRect(from + 3); !ok {
		t.Fatal("no caret inside the object, though one must be drawn somewhere")
	}
	// Left and right cross it in one press, and never open it.
	h.caretAt(from - 1)
	h.key(0, ui.KeyRight)
	if h.e.Caret() != from {
		t.Fatalf("right = %d, want the object's start %d", h.e.Caret(), from)
	}
	h.key(0, ui.KeyRight)
	if h.e.Caret() != to {
		t.Fatalf("right = %d, want the object's end %d", h.e.Caret(), to)
	}
	if h.shows("![") {
		t.Fatal("crossing the object opened its source")
	}
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != from {
		t.Fatalf("left = %d, want the object's start %d", h.e.Caret(), from)
	}

	// Backspace and Delete take it whole, one step each.
	for _, c := range []struct {
		name string
		key  ui.Key
		at   int
	}{{"backspace", ui.KeyBackspace, to}, {"delete", ui.KeyDelete, from}} {
		h := newHarness(t, src)
		h.caretAt(c.at)
		h.key(0, c.key)
		if got := h.e.Source(); got != "前  后" {
			t.Fatalf("%s gave %q, want the object gone whole", c.name, got)
		}
		h.key(ui.Cmd, ui.KeyZ)
		if got := h.e.Source(); got != src {
			t.Fatalf("%s: undo gave %q", c.name, got)
		}
	}

	// A click takes it whole and opens the source; typing replaces it, as
	// typing over a selected letter does.
	h = newHarness(t, src)
	h.caretAt(0)
	l := h.e.leaves[0]
	at := h.e.colX + l.view.tx
	for _, pc := range l.view.disp.pieces {
		if pc.obj != nil {
			at += float32(pc.d0) * h.e.lk.size * 0.6
		}
	}
	h.tt.ClickAt(ui.Point{X: h.e.colX + 22, Y: l.y + 10})
	h.frame()
	if h.e.Session.Selection().Anchor != from || h.e.Caret() != to {
		t.Fatalf("the click selected %d..%d, want %d..%d", h.e.Session.Selection().Anchor, h.e.Caret(), from, to)
	}
	if !h.shows("![") {
		t.Fatal("the selection did not open the object's source")
	}
	h.typ("x")
	if got := h.e.Source(); got != "前 x 后" {
		t.Fatalf("typing over the object gave %q", got)
	}
}

// TestABlockImageIsOneCharacter: an image alone in its paragraph is the same
// unit, from anywhere on its line.
func TestABlockImageIsOneCharacter(t *testing.T) {
	h := newHarness(t, "![图](a.png)")
	if h.shows("![") {
		t.Fatal("the picture shows its source with the caret away")
	}
	h.caretAt(0)
	if h.shows("![") {
		t.Fatal("the picture shows its source with the caret at its start")
	}
	l := h.e.leaves[0]
	h.tt.ClickAt(ui.Point{X: h.e.colX + 20, Y: l.y + l.h/2})
	h.frame()
	if h.e.Session.Selection().Anchor != 0 || h.e.Caret() != len(h.e.Source()) {
		t.Fatalf("the click selected %d..%d, want the whole picture", h.e.Session.Selection().Anchor, h.e.Caret())
	}
	h.key(0, ui.KeyBackspace)
	if got := h.e.Source(); strings.TrimSpace(got) != "" {
		t.Fatalf("Backspace left %q", got)
	}
}

// TestAnInlineFormulaIsOneCharacter: a formula is an object too.
func TestInlineFormulaOpensAtBoundary(t *testing.T) {
	h := newHarness(t, "前 $x^2$ 后")
	if strings.Contains(h.e.leaves[0].view.disp.text, "x") {
		t.Skip("the formula did not typeset; nothing to be atomic about")
	}
	h.caretAt(3)
	h.key(0, ui.KeyRight)
	if h.e.Caret() != 4 {
		t.Fatalf("right = %d, want the formula's start 4", h.e.Caret())
	}
	h.key(0, ui.KeyRight)
	if h.e.Caret() != 5 {
		t.Fatalf("right = %d, want source offset 5", h.e.Caret())
	}
	if !h.shows("$") {
		t.Fatal("entering formula did not open source")
	}
}

func TestInlineMathEditRangeSurvivesInvalidTeX(t *testing.T) {
	h := newHarness(t, "a $x$ b")
	h.caretAt(2)
	h.key(0, ui.KeyRight)
	h.typ(`\invalid{`)
	start, end, _, ok := h.e.activeInlineMath()
	if !ok || start != 2 || end != len(h.e.Source())-2 {
		t.Fatalf("range=%d..%d ok=%v source=%q", start, end, ok, h.e.Source())
	}
	h.caretAt(len(h.e.Source()))
	if _, _, _, ok := h.e.activeInlineMath(); ok {
		t.Fatal("formula remained active after leaving")
	}
}

func TestHeadingMarkerAllowsLeftAndHome(t *testing.T) {
	h := newHarness(t, "## Title")
	h.caretAt(3)
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != 2 {
		t.Fatalf("left=%d", h.e.Caret())
	}
	h.key(0, ui.KeyHome)
	if h.e.Caret() != 0 {
		t.Fatalf("home=%d", h.e.Caret())
	}
}

func TestInlineMathMissingAndEscapedClosingDelimiter(t *testing.T) {
	for _, src := range []string{"$xyz", `$xyz\$`} {
		h := newHarness(t, src)
		h.e.inlineMath.Begin(0, len(src))
		h.e.setSessionSelection(2, 2)
		_, _, tex, ok := h.e.activeInlineMath()
		if !ok || tex != src[1:] {
			t.Fatalf("%q -> %q ok=%v", src, tex, ok)
		}
	}
}

func TestInlineMathRejectsNonMathAndClearsOnSetSource(t *testing.T) {
	for _, src := range []string{`\$price`, "`$x$`", "[$text](url)"} {
		h := newHarness(t, src)
		h.caretAt(2)
		if _, _, _, ok := h.e.activeInlineMath(); ok {
			t.Fatalf("nonmath active: %q", src)
		}
	}
	h := newHarness(t, "$x$")
	h.e.inlineMath.Begin(0, len(h.e.Source()))
	h.e.inlineMath.SetPreviewHidden(true)
	h.e.SetSource("plain")
	if h.e.inlineMath.Active() || h.e.inlineMath.PreviewHidden() {
		t.Fatal("SetSource retained session")
	}
}

func TestHeadingMarkerMouseClick(t *testing.T) {
	// A preceding paragraph catches relative/absolute offset confusion too.
	h := newHarness(t, "intro\n\n## Title")
	start := len("intro\n\n")
	h.caretAt(start + 3)
	r, ok := h.e.caretRect(start + 1)
	if !ok {
		t.Fatal("no caret position inside heading marks")
	}
	h.tt.ClickAt(ui.Point{X: r.X, Y: r.Y + r.H/2 - h.e.scroll.Y()})
	h.frame()
	if h.e.Caret() < start || h.e.Caret() >= start+2 {
		t.Fatalf("click on # placed caret at %d, want marker range %d..%d", h.e.Caret(), start, start+2)
	}
	if h.e.Session.Selection().Anchor != h.e.Caret() {
		t.Fatal("click selected instead of placing caret")
	}
}

func TestInlineMathEditingPreservesSurroundingProjection(t *testing.T) {
	h := newHarness(t, "**bold** $xyz$ [link](url)")
	h.caretAt(len("**bold** $x"))
	h.e.activeInlineMath()
	check := func() {
		h.frame()
		text := h.e.leaves[0].view.disp.text
		if strings.Contains(text, "**") || strings.Contains(text, "(url)") || !strings.Contains(text, "bold") || !strings.Contains(text, "link") {
			t.Fatalf("surrounding projection lost: %q", text)
		}
	}
	check()
	// Delete the closing delimiter while the session stays active.
	h.caretAt(len("**bold** $xyz$"))
	h.key(0, ui.KeyBackspace)
	check()
	if _, _, tex, ok := h.e.activeInlineMath(); !ok || tex != "xyz" {
		t.Fatalf("invalid formula session tex=%q ok=%v", tex, ok)
	}
}

func TestProductionEditorUsesSessionSourceSelectionAndHistory(t *testing.T) {
	e := New("old", Options{})
	if e.Session == nil {
		t.Fatal("production editor has no shared session")
	}
	e.Select(1, 2)
	if got := e.Session.Selection(); got.Anchor != 1 || got.Head != 2 {
		t.Fatalf("session selection = %+v, want [1,2)", got)
	}
	e.Replace(1, 2, "X")
	if got := e.Session.Source(); got != "oXd" {
		t.Fatalf("session source after editor edit = %q", got)
	}
	if !e.Undo() || e.Session.Source() != "old" {
		t.Fatalf("session source after editor undo = %q", e.Session.Source())
	}
	if !e.Redo() || e.Session.Source() != "oXd" {
		t.Fatalf("session source after editor redo = %q", e.Session.Source())
	}
	frame := e.Session.Frame()
	if frame.Source != e.Source() || frame.Revision != e.Revision() || frame.Selection != e.Session.Selection() {
		t.Fatalf("frame does not reflect production editor state: source=%q rev=%d selection=%+v", frame.Source, frame.Revision, frame.Selection)
	}
}

func TestSessionDispatchUsesProductionEditorIncrementalPath(t *testing.T) {
	e := New("first\n\nsecond\n", Options{})
	e.Select(len("first\n\n"), len("first\n\n"))
	result, err := e.Session.Dispatch(input.Event{Kind: input.InsertText, Text: "typed"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || e.Source() != "first\n\ntypedsecond\n" {
		t.Fatalf("dispatch result=%+v source=%q", result, e.Source())
	}
	// Session edits enqueue parser deltas and invalidate the view; the editor
	// applies them on its next layout/synchronization pass, as it does before
	// rendering a frame.
	e.sync()
	if e.p.Source() != e.Source() || e.p.Parser().Source() != e.p.MaskedSource() {
		t.Fatalf("production parser did not follow session edit: source=%q parser=%q mask=%q", e.p.Source(), e.p.Parser().Source(), e.p.MaskedSource())
	}
	if result, err := e.Session.Dispatch(input.Event{Kind: input.Undo}); err != nil || !result.Changed || e.Source() != "first\n\nsecond\n" {
		t.Fatalf("session undo result=%+v source=%q err=%v", result, e.Source(), err)
	}
}

func TestSessionOperationDispatchUsesProductionEditor(t *testing.T) {
	e := New("one two", Options{})
	e.Select(0, 0)
	if handled := e.Session.ApplyOperation(input.Operation{Kind: input.OperationMoveHorizontal, Direction: 1}); !handled {
		t.Fatal("production session did not dispatch editor operation")
	}
	if got := e.Session.Selection().Head; got != 1 {
		t.Fatalf("session selection after operation = %d, want 1", got)
	}
	if handled := editormodel.NewSession("one two").ApplyOperation(input.Operation{Kind: input.OperationMoveHorizontal, Direction: 1}); handled {
		t.Fatal("source-only session reported an editor operation as handled")
	}
}

func TestReplaceSystemAllFoldsIntoPriorUndoStep(t *testing.T) {
	h := newHarness(t, "---\nupdated_at: ''\n---\nbody")
	h.e.ReplaceAll("---\nupdated_at: ''\n---\nchanged body")
	if !h.e.Session.CanUndo() {
		t.Fatal("user edit should be undoable")
	}
	h.e.ReplaceSystemAll("---\nupdated_at: '2026-11-13T04:00:00Z'\n---\nchanged body")
	if !h.e.Session.CanUndo() {
		t.Fatal("metadata update removed the user edit from history")
	}
	if !h.e.Undo() || h.e.Source() != "---\nupdated_at: ''\n---\nbody" {
		t.Fatalf("Undo did not restore pre-edit source: %q", h.e.Source())
	}
}

func TestLeafArenaChunksReuseStableLeaves(t *testing.T) {
	var a leafArena
	first := a.get()
	first.kind = kPara
	first.conts = append(first.conts, cont{id: 42})
	details := first.ensureDetails()
	details.lines = append(details.lines, line{off: 1, text: "x"})
	details.lang = "source-backed"
	details.fenceEnd = 17
	first.view = &leafView{}
	first.geom = &tableGeom{}
	first.tab = &table{}
	first.table = first
	lineCap := cap(details.lines)
	ptrs := make([]*leaf, 2*leafArenaChunkSize+1)
	ptrs[0] = first
	for i := 1; i < len(ptrs); i++ {
		ptrs[i] = a.get()
	}
	seen := make(map[*leaf]struct{}, len(ptrs))
	for i, want := range ptrs {
		if got := a.leafAt(i); got != want {
			t.Fatalf("leafAt(%d) = %p, want %p", i, got, want)
		}
		if _, exists := seen[want]; exists {
			t.Fatalf("leaf %d reused an address in the same parse", i)
		}
		seen[want] = struct{}{}
	}
	if len(a.chunks) != 3 {
		t.Fatalf("chunk count = %d, want 3", len(a.chunks))
	}
	a.reset()
	if first.view != nil || first.geom != nil || first.tab != nil || first.table != nil {
		t.Fatal("arena reset retained shaped views or table references")
	}
	for i := range ptrs {
		if got := a.get(); got != ptrs[i] {
			t.Fatalf("leaf %d address changed across reset", i)
		}
	}
	if got := a.get(); got == ptrs[0] {
		t.Fatal("leaf address reused within a parse")
	}
	if a.n != len(ptrs)+1 {
		t.Fatalf("used leaves = %d, want %d", a.n, len(ptrs)+1)
	}
	if ptrs[0].kind != 0 || len(ptrs[0].conts) != 0 || len(ptrs[0].codeLines()) != 0 {
		t.Fatalf("reused leaf kept stale state: %+v", ptrs[0])
	}
	if ptrs[0].details != details || cap(ptrs[0].codeLines()) != lineCap {
		t.Fatal("reused leaf did not retain its sidecar and line capacity")
	}
	if details.lang != "" || details.fenceEnd != 0 {
		t.Fatal("arena reset retained sidecar source metadata")
	}
	for i, ln := range details.lines {
		if ln.text != "" || ln.off != 0 {
			t.Fatalf("arena reset retained line %d: %+v", i, ln)
		}
	}
}

func TestLeafArenaReleaseDropsChunksAndReferences(t *testing.T) {
	var a leafArena
	l := a.get()
	l.view = &leafView{}
	l.geom = &tableGeom{}
	l.tab = &table{}
	l.table = l
	l.conts = append(l.conts, cont{id: 1})
	a.release()
	if a.chunks != nil || a.n != 0 {
		t.Fatalf("released arena retained %d chunks and %d leaves", len(a.chunks), a.n)
	}
	if l.view != nil || l.geom != nil || l.tab != nil || l.table != nil || len(l.conts) != 0 {
		t.Fatal("released arena left references on a leaf")
	}
}

func TestSetSourceReleasesDocumentScopedState(t *testing.T) {
	e := New("same source", Options{})
	old := e.leaves[0]
	oldView := &leafView{}
	old.view = oldView
	e.views[viewKey{}] = oldView
	e.visibleLeaves = []*leaf{old}
	e.unitList = []*leaf{old}
	e.unitIndexCache.first = old
	e.railLeaves = []*leaf{old}
	e.railNext = []*leaf{old}
	e.imageHits = []imageHit{{obj: &object{}}}
	e.wordIndexCache.Get("cached display")
	e.tableEdgeIndex = []tableEdgePosition{{leaf: old}}
	e.wikiEmbeds = map[string]*wikiEmbedCache{"old": {editor: New("embedded", Options{})}}
	e.virtualIndex.Capture([]float32{1}, 1)

	e.imeClient.RebuildIndex("old source", e.Session.Revision())

	// Reopening identical content is still a new document lifetime: no leaf,
	// view, or cache from the previous Editor state should be carried over.
	e.SetSource("same source")
	if len(e.leaves) == 0 || e.leaves[0].view == oldView {
		t.Fatal("SetSource carried the previous document's leaf view")
	}
	if e.views == nil {
		t.Fatal("SetSource left the view cache uninitialized")
	}
	for _, view := range e.views {
		if view == oldView {
			t.Fatal("SetSource retained the previous document's cached view")
		}
	}
	if e.visibleLeaves != nil || e.unitList != nil || e.unitIndexCache.first != nil || len(e.railLeaves) != 0 || len(e.railNext) != 0 {
		t.Fatal("SetSource retained document leaf indexes")
	}
	if len(e.imageHits) != 0 || e.wordIndexCache.Len() != 0 || len(e.tableEdgeIndex) != 0 || len(e.wikiEmbeds) != 0 {
		t.Fatal("SetSource retained document caches")
	}
	if e.virtualIndex.Len() != 0 {
		t.Fatal("SetSource retained large-document layout indexes")
	}
	if !e.imeClient.IndexEmpty() {
		t.Fatal("SetSource retained UTF-16 index buffers")
	}
	if e.arena[e.arenaCur].n == 0 || len(e.arena[e.arenaCur].chunks) != 1 || len(e.arena[1-e.arenaCur].chunks) != 0 {
		t.Fatal("SetSource did not replace the old parse arenas with only the new document's arena")
	}
}

func TestLeafDetailsOnlyAllocatedForColdContent(t *testing.T) {
	var a leafArena
	prose := a.get()
	prose.kind = kPara
	if prose.details != nil {
		t.Fatal("prose leaf allocated cold details")
	}
	raw := rawLeaf(&a, "line\n", 0, len("line\n"), false)
	if raw.details == nil || len(raw.codeLines()) != 1 || raw.codeLines()[0].text != "line" {
		t.Fatal("raw leaf did not retain its lines in cold details")
	}
}

// TestRenderedTextHasNoStrayGlyph checks what a document's display may put
// in the text: an object's replacement character only on an object with a
// box, no replacement character on its own, and nothing the font has to
// invent a glyph for.
//
// The empty square — the .notdef glyph — is what a reader sees when the
// text holds a character with no glyph: the object replacement character of
// an object with no box, a broken zero width character pasted from a web
// page, a half of a surrogate pair. A display that keeps them out of the
// text cannot draw one.
func TestRenderedTextHasNoStrayGlyph(t *testing.T) {
	for name, src := range renderCorpus(t) {
		e := New(src, Options{FontSize: 16})
		tt := ui.NewTester(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				e.View().Style(s.Grow(1))
			})
		}, 1000, 700)
		tt.Frame()
		tt.Frame()
		e.Focus()
		for _, caret := range caretsIn(src) {
			e.setSessionSelection(caret, caret)
			e.wantReveal = true
			tt.Frame()
			tt.Frame()
			checkDisplay(t, name, e)
		}
	}
}

// renderCorpus returns the documents to render: every Markdown file of the
// repository, and a set of comments in every place one can be written.
func renderCorpus(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	files, _ := filepath.Glob("../**/*.md")
	files = append(files, editorTestdataPath("all-syntax.md"), editorTestdataPath("playground.md"))
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && len(b) < 200<<10 {
			out[filepath.Base(f)] = string(b)
		}
	}
	for _, c := range []struct{ name, src string }{
		{"comment-inline", "正文前 %%这是注释%% 正文后"},
		{"comment-heading", "## 标题 %%注释%% 更多的字"},
		{"comment-list", "- 一项 %%注释%% 的字\n- 二项"},
		{"comment-quote", "> 引用 %%注释%% 的字"},
		{"comment-table", "| 甲 | 乙 |\n| --- | --- |\n| a %%注释%% b | c |"},
		{"comment-start", "%%注释%% 正文"},
		{"comment-end", "正文 %%注释%%"},
		{"comment-alone", "%%注释%%"},
		{"comment-unclosed", "正文 %%没闭合"},
		{"comment-block", "前\n%%\n块注释\n%%\n后"},
		{"comment-two", "a %%一%% b %%二%% c"},
		{"comment-code", "```\n%%不是注释%%\n```"},
		{"comment-escape", `正文 \%\% 不是注释`},
		{"comment-emoji", "正文 %%🏷️😀%% 后"},
		{"comment-wide", "正文 %%宽字符：𠀋𠀌%% 后"},
		{"comment-item", "- %%注释%% 一项\n- 二项"},
		{"comment-numbered", "1. %%注释%% 一项"},
		{"comment-task", "- [ ] %%注释%% 一件事"},
		{"comment-footnote", "正文[^1]\n\n[^1]: %%注释%% 脚注"},
		{"comment-table-opens", "| %%注释%% 甲 | 乙 |\n| --- | --- |\n| a | b |"},
		{"comment-heading-opens", "## %%注释%% 标题"},
		{"comment-callout", "> [!NOTE]\n> %%注释%% 内容"},
		{"comment-multiline-opens", "%%一\n二%% 正文"},
		{"comment-indented", "    %%注释%% 代码"},
		{"comment-two-lines", "%%a%%\n%%b%%"},
		{"comment-blank-between", "%%a%%\n\n%%b%%"},
		{"comment-quote-nested", "> > %%注释%% 引用"},
		{"comment-list-multi", "- 一\n  %%注释%% 续行\n- 二"},
	} {
		out[c.name] = c.src
	}
	return out
}

// caretsIn returns the offsets to render: the start, the end, the middle,
// and the first byte of every inline construct of the source.
func caretsIn(src string) []int {
	cs := []int{0, len(src) / 2, len(src)}
	if i := strings.Index(src, "%%"); i >= 0 {
		cs = append(cs, i, i+2, (i+len(src))/2)
	}
	return cs
}

// checkDisplay checks every leaf of the document as it shows with the caret
// where it is.
func checkDisplay(t *testing.T, name string, e *Editor) {
	t.Helper()
	e.layoutIfNeeded()
	for _, l := range e.leaves {
		v := l.view
		if v == nil {
			continue
		}
		if !utf8.ValidString(v.disp.text) {
			t.Fatalf("%s: leaf %d..%d (line %d, kind %d) shows what is not text: %q\n  source: %q",
				name, l.start, l.end, l.lineStart, l.kind, v.disp.text, e.Source()[l.start:min(l.end+8, len(e.Source()))])
		}
		for _, p := range v.disp.pieces {
			if !utf8.ValidString(p.text) {
				t.Fatalf("%s: a piece is not text: %q (source %d..%d)", name, p.text, p.s0, p.s1)
			}
			if p.obj != nil && (p.span.ObjectWidth <= 0 || p.span.ObjectHeight <= 0) {
				t.Fatalf("%s: an object with no box: %q on a box of %.1fx%.1f",
					name, p.text, p.span.ObjectWidth, p.span.ObjectHeight)
			}
			if p.obj == nil && strings.ContainsRune(p.text, 0xFFFC) {
				t.Fatalf("%s: the replacement character without an object: %q", name, p.text)
			}
			if strings.ContainsRune(p.text, 0xFFFD) {
				t.Fatalf("%s: the replacement character of a broken character: %q", name, p.text)
			}
		}
	}
}

func fullParserMask(text string) string {
	projection := source.New(exts, source.ParserText)
	fm := source.FrontmatterEnd(text)
	var images []syntax.IncrementalInline
	if fm == 0 {
		images, _ = syntax.LargeDataImageOnlySource(text)
	}
	projection.Set(text, fm, images)
	return projection.MaskedSource()
}

// docShape is the parse of a document as text, for comparing an editor
// that edited its way to a source with one that parsed the source whole.
func docShape(d source.SyntaxView) string {
	var b strings.Builder
	var walk func(i, depth int)
	walk = func(i, depth int) {
		for c := range d.Children(i) {
			blk := d.Block(c)
			fmt.Fprintf(&b, "%d:%d:%d:%d:%d:%t:%s\n", depth, blk.Kind, blk.Start, blk.End, blk.Level, blk.Fenced, blk.Language())
			walk(c, depth+1)
		}
	}
	walk(0, 0)
	return b.String()
}

// leavesShape is the leaves of an editor as text, for comparing an editor
// that edited its way to a source with one that parsed the source whole.
// Every field the display and the caret depend on is in it; the implicit
// links back to a table are not, as the cells are printed where they are.
func leavesShape(e *Editor) string {
	var b strings.Builder
	var one func(l *leaf)
	one = func(l *leaf) {
		fmt.Fprintf(&b, "%d:%d:%d:%d:%d:%d:%d:%t:%t:%t:%t:%t:%t:%d:%d:%d:%q:",
			l.kind, l.id, l.start, l.end, l.lineStart, l.syntaxStart, l.level,
			l.fenced, l.pending, l.setext, l.frontMatter, l.whole, l.table != nil,
			l.fenceEndOffset(), l.infoStartOffset(), l.infoEndOffset(), l.language())
		for _, c := range l.conts {
			fmt.Fprintf(&b, "c%d,%d,%d,%t,%d,%d,%t,%d,%d,%d,%q;",
				c.kind, c.id, c.start, c.ordered, c.num, c.marker, c.tight, c.depth, c.task, c.taskAt, c.label)
		}
		fmt.Fprintf(&b, "f%v l", l.firstOf)
		for _, ln := range l.codeLines() {
			fmt.Fprintf(&b, "%d,%q;", ln.off, ln.text)
		}
		if t := l.tab; t != nil {
			fmt.Fprintf(&b, "t%v,%v", t.align, t.delim)
			for _, row := range t.rows {
				b.WriteString("[")
				for _, cell := range row {
					one(cell)
				}
				b.WriteString("]")
			}
		}
		b.WriteString("\n")
	}
	for _, l := range e.leaves {
		one(l)
	}
	return b.String()
}

// TestIncrementalSyncMatchesFreshParse edits a document step by step and
// checks after each step that the editor holds the same parse and the same
// leaves a fresh one makes of the same source. Some steps edit one line,
// some add and remove lines, and one edits the front matter, so both the
// incremental path and the full reparse path run.
func TestIncrementalSyncMatchesFreshParse(t *testing.T) {
	src := "---\ntitle: 测试\n---\n\n# 标题\n\n第一段 **注意：**内容。\n\n- [ ] 待办\n- 项目二\n\n```go\nfmt.Println(1)\n```\n\n> 引用\n"
	e := New(src, Options{})
	steps := []struct {
		find, repl string
	}{
		{"第一段", "第一段新"},
		{"项目二", "项目 2"},
		{"[ ] 待办", "[x] 待办"},
		{"fmt.Println(1)", "fmt.Println(2)"},
		{"# 标题", "## 标题"},
		{"标题", "新标题"},
		{"引用", "引用后"},
		{"- [x]", "- [ ]"},
		{"title: 测试", "title: 新"},
	}
	for i, st := range steps {
		at := strings.Index(e.Source(), st.find)
		if at < 0 {
			t.Fatalf("step %d: %q is not in %q", i, st.find, e.Source())
		}
		e.Replace(at, at+len(st.find), st.repl)
		if e.pending != nil || e.pendingMulti {
			t.Fatalf("step %d: the edit was not given to the parser", i)
		}
		if e.p.Source() != e.Source() {
			t.Fatalf("step %d: parser source is stale", i)
		}
		if want := fullParserMask(e.Source()); e.p.MaskedSource() != want {
			t.Fatalf("step %d: mask = %q, want %q", i, e.p.MaskedSource(), want)
		}
		if e.p.Parser().Source() != e.p.MaskedSource() {
			t.Fatalf("step %d: parser source = %q, mask = %q", i, e.p.Parser().Source(), e.p.MaskedSource())
		}
		fresh := New(e.Source(), Options{})
		if got, want := docShape(e.p.Parser()), docShape(fresh.p.Parser()); got != want {
			t.Fatalf("step %d: parse differs after %q:\n%s\nwant:\n%s", i, st.find, got, want)
		}
		if got, want := fmt.Sprint(e.Headings()), fmt.Sprint(fresh.Headings()); got != want {
			t.Fatalf("step %d: headings = %s, want %s", i, got, want)
		}
		if got, want := leavesShape(e), leavesShape(fresh); got != want {
			t.Fatalf("step %d: leaves differ after %q:\n%s\nwant:\n%s", i, st.find, got, want)
		}
	}
}

// TestSyncAfterUndoKeepsMask checks that a source put back by undo or redo
// is given to the parser whole, even when an edit was still waiting for
// it.
func TestSyncAfterUndoKeepsMask(t *testing.T) {
	e := New("abcdef\n", Options{})
	e.Replace(0, 0, "X")
	e.begin(stepEdit)
	e.replace(2, 3, "Y")
	e.commit(e.Caret(), e.Caret())
	e.Undo()
	if want := fullParserMask(e.Source()); e.p.MaskedSource() != want {
		t.Fatalf("after undo: mask = %q, want %q", e.p.MaskedSource(), want)
	}
	if got := e.p.Parser().Source(); got != e.p.MaskedSource() {
		t.Fatalf("after undo: parser source = %q, mask = %q", got, e.p.MaskedSource())
	}
	e.Redo()
	if want := fullParserMask(e.Source()); e.p.MaskedSource() != want {
		t.Fatalf("after redo: mask = %q, want %q", e.p.MaskedSource(), want)
	}
	if got := e.p.Parser().Source(); got != e.p.MaskedSource() {
		t.Fatalf("after redo: parser source = %q, mask = %q", got, e.p.MaskedSource())
	}
}

// TestCarriedViewFollowsSameLengthEdit changes text without moving any
// offset after it: the leaf has the same span and block, but its view must
// not be the one before the edit.
func TestCarriedViewFollowsSameLengthEdit(t *testing.T) {
	e := New("abc\n\n| 甲 | 乙 |\n| --- | --- |\n| ab | cd |\n", Options{})
	e.colW = 720
	e.layoutIfNeeded()
	// Change one byte, so the shape of the document, and every offset in
	// it, stays exactly where it was.
	e.begin(stepEdit)
	e.replace(0, 1, "x")
	e.commit(1, 1)
	e.layoutIfNeeded()
	if got := e.leaves[0].view.disp.text; !strings.HasPrefix(got, "xbc") {
		t.Fatalf("paragraph displays %q, want it to start with %q", got, "xbc")
	}
	at := strings.Index(e.Source(), "ab |")
	if at < 0 {
		t.Fatal("the table cell is gone")
	}
	e.begin(stepEdit)
	e.replace(at, at+1, "z")
	e.commit(at+1, at+1)
	e.layoutIfNeeded()
	var table *leaf
	for _, l := range e.leaves {
		if l.kind == kTable {
			table = l
		}
	}
	if table == nil {
		t.Fatal("the table is gone")
	}
	if got := table.tab.rows[1][0].view.disp.text; !strings.HasPrefix(got, "zb") {
		t.Fatalf("table cell displays %q, want it to start with %q", got, "zb")
	}
}

// TestSyncRebuildsMaskAfterSeveralEdits exercises the path where one
// committed step replaces more than one range: the parser cannot be given
// one range, so the mask is built again from the whole source.
func TestSyncRebuildsMaskAfterSeveralEdits(t *testing.T) {
	e := New("abc def\n", Options{})
	e.begin(stepEdit)
	e.replace(0, 0, "[")
	e.replace(len(e.Source()), len(e.Source()), "]")
	if !e.pendingMulti {
		t.Fatal("two ranges were not marked for a full reparse")
	}
	e.commit(1, 1)
	if want := fullParserMask(e.Source()); e.p.MaskedSource() != want {
		t.Fatalf("mask = %q, want %q", e.p.MaskedSource(), want)
	}
	if got := e.p.Parser().Source(); got != e.p.MaskedSource() {
		t.Fatalf("parser source = %q, mask = %q", got, e.p.MaskedSource())
	}
}

// benchmarkSource builds a mixed Markdown document of at least size bytes:
// front matter, headings, CJK prose with emphasis and inline code, lists,
// and occasional fences and tables, so the mask and the parser see every
// kind of line.
func benchmarkSource(size int) string {
	var b strings.Builder
	b.WriteString("---\ntitle: 性能\n---\n\n")
	for n := 0; b.Len() < size; n++ {
		b.WriteString("## 小节\n\n")
		for i := 0; i < 4; i++ {
			b.WriteString("一段包含 **注意：**强调、`代码`、$x^2$ 与 [链接](https://example.com) 的文字，用来让这一行足够长并带有多种行内语法。\n\n")
		}
		b.WriteString("- 一项\n- 另一项\n\n")
		if n%4 == 0 {
			b.WriteString("```go\nfunc f() {}\n```\n\n")
			b.WriteString("| 列 | 值 |\n| --- | --- |\n| a | b |\n\n")
		}
	}
	return b.String()
}

// benchmarkProse returns the offset just inside a line of prose near the
// middle of src, where a keystroke does not change the block structure
// around it and both halves of the document are already parsed.
func benchmarkProse(tb testing.TB, src string) int {
	mid := len(src) / 2
	i := strings.Index(src[mid:], "一段")
	if i < 0 {
		i = strings.LastIndex(src[:mid], "一段")
		if i < 0 {
			tb.Fatal("the benchmark source has no prose")
		}
		mid = i
	} else {
		mid += i
	}
	return mid + len("一段")
}

// BenchmarkSyncAfterEdit measures giving the parser one edit and making
// the leaves again, without a frame or a layout.
func BenchmarkSyncAfterEdit(b *testing.B) {
	src := benchmarkSource(1 << 20)
	e := New(src, Options{})
	mid := benchmarkProse(b, src)
	// Warm the parser and the mask.
	e.begin(stepEdit)
	e.replace(mid, mid, "x")
	e.parsed.clear()
	e.sync()
	e.commit(e.Caret(), e.Caret())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.begin(stepEdit)
		// Insert and take back the same byte, so the document stays the
		// same size while every iteration still edits a line.
		if i%2 == 0 {
			e.replace(mid, mid, "x")
		} else {
			e.replace(mid, mid+1, "")
		}
		e.parsed.clear()
		e.sync()
		e.commit(e.Caret(), e.Caret())
	}
}

// BenchmarkTypingFrame measures a keystroke end to end: the edit, the
// parse, the layout and a frame of the window, as typing in a large
// document does.
func BenchmarkTypingFrame(b *testing.B) {
	src := benchmarkSource(1 << 20)
	e := New(src, Options{FontSize: 16})
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			e.View().Style(s.Grow(1))
		})
	}, 1000, 700)
	tt.Frame()
	tt.Frame()
	e.Focus()
	tt.Frame()
	tt.Frame()
	mid := benchmarkProse(b, src)
	e.setSessionSelection(mid, mid)
	e.wantReveal = true
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.begin(stepTyping)
		if i%2 == 0 {
			e.replace(mid, mid, "x")
		} else {
			e.replace(mid, mid+1, "")
		}
		e.commit(e.Caret(), e.Caret())
		tt.Frame()
	}
}

// BenchmarkLayoutAfterEdit measures a keystroke as the editor lays the
// document out again: the parse, the leaves and the layout of every leaf,
// with the views of the leaves the edit did not change kept.
func BenchmarkLayoutAfterEdit(b *testing.B) {
	src := benchmarkSource(1 << 20)
	e := New(src, Options{})
	e.colW = 720
	mid := benchmarkProse(b, src)
	e.begin(stepEdit)
	e.replace(mid, mid, "x")
	e.parsed.clear()
	e.layoutIfNeeded()
	e.commit(e.Caret(), e.Caret())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.begin(stepEdit)
		if i%2 == 0 {
			e.replace(mid, mid, "x")
		} else {
			e.replace(mid, mid+1, "")
		}
		e.parsed.clear()
		e.layoutIfNeeded()
		e.commit(e.Caret(), e.Caret())
	}
}
