package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/actionbutton"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/blockactions"
	"image/color"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestTableSourceActionIsTheSharedButton: a table's source control is the
// shared 24 DIP block action, not a glyph: the registered code-xml mark in the
// family's paper plate, inside the table's own top-right corner — inset from
// its top and right edges, clear of the column handles and the add-column
// button.
func TestTableSourceActionIsTheSharedButton(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| a | b |"
	h := newHarness(t, src)
	h.frame()
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	if tbl == nil {
		t.Fatal("the source made no table")
	}
	h.tt.MoveTo(ui.Point{X: h.e.colX + 40, Y: tbl.y + 20 - h.e.scroll.Y()})
	h.frame()
	action, ok := h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatalf("the table's source action is missing; texts=%v", h.tt.Texts())
	}
	if !rectNear(action, ui.Rect{X: action.X, Y: action.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("source action = %.1f×%.1f, want the %v DIP button", action.W, action.H, actionbutton.DefaultSize)
	}
	inset := blockactions.DefaultPadding
	tableLeft := h.e.elemRect.X + tbl.x
	tableTop := h.e.elemRect.Y - h.e.scroll.Y() + tbl.y
	tableWidth := tableViewportWidth(tbl)
	tableRight := tableLeft + tableWidth
	tableBox := ui.Rect{X: tableLeft, Y: tableTop, W: tableWidth, H: tbl.h}
	want := ui.Rect{X: tableRight - inset - actionbutton.DefaultSize, Y: tableTop + inset, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}
	if !rectNear(action, want) {
		t.Fatalf("source action = %+v, want %+v (table box %+v)", action, want, tableBox)
	}
	// The control never leaves the table: all four edges are inside its box,
	// and none of it stands above the top border.
	if !rectInside(action, tableBox) || action.Y < tableTop {
		t.Fatalf("source action = %+v, want it inside the table box %+v", action, tableBox)
	}
	// The top column handles are 20×14 handles over each column, 18 DIPs above
	// the border; the add-column button starts six DIPs before the right edge.
	// The row's inset leaves the button between them.
	for col := 0; col+1 < len(tbl.geom.colX); col++ {
		left := max(tbl.x, tbl.x-tbl.horizontal.Offset+tbl.geom.colX[col])
		right := min(tbl.x+tableWidth, tbl.x-tbl.horizontal.Offset+tbl.geom.colX[col+1])
		if right <= left {
			continue
		}
		handle := ui.Rect{X: h.e.elemRect.X + (left+right)/2 - 10, Y: tableTop - 18, W: 20, H: 14}
		if rectsOverlap(action, handle) {
			t.Fatalf("source action %+v covers the column handle %+v", action, handle)
		}
	}
	if plus := (ui.Rect{X: tableRight - 6, Y: tableTop, W: 24, H: tbl.h}); rectsOverlap(action, plus) {
		t.Fatalf("source action %+v covers the add-column button %+v", action, plus)
	}

	img := h.tt.Image()
	page := rgbaAt(img, 900, 600)
	// The table is on paper, so the plate is the page's paper at 72 %: a flat
	// chip whose fill is the page it sits on.
	wantFill := theme.Paper(false).Alpha(actionbutton.FillOpacity).Over(page)
	fill := rgbaAt(img, int(math.Round(float64(action.X)))+4, int(math.Round(float64(action.Y+action.H/2))))
	if fill != wantFill {
		t.Fatalf("source action fill = %+v, want the paper plate %+v over the page", fill, wantFill)
	}
	extreme, inked, coverage := markInk(img, action, icons.SourceMark(), wantFill)
	wantInk := theme.SidebarIcon(false).Over(wantFill)
	if abs8(extreme.R, wantInk.R) > 12 || abs8(extreme.G, wantInk.G) > 12 || abs8(extreme.B, wantInk.B) > 12 {
		t.Fatalf("fullest glyph pixel = %+v, want the icon ink %+v", extreme, wantInk)
	}
	if inked < coverage/2 {
		t.Fatalf("%d inked pixels, want at least half the code-xml asset's %d", inked, coverage)
	}

	// The click shows the table as its Markdown, keeps the caret, and the same
	// row on the source view puts it back.
	caret := h.e.Caret()
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	if h.e.Caret() != caret {
		t.Fatalf("the source action moved the caret: %d -> %d", caret, h.e.Caret())
	}
	l := h.e.leafAt(h.e.Caret())
	if l == nil || l.kind != kRaw || l.view == nil || !strings.Contains(l.view.disp.text, "| --- |") {
		t.Fatalf("the source action did not show the table's source: %+v", l)
	}
	if h.e.Source() != src {
		t.Fatalf("showing the source changed it: %q", h.e.Source())
	}
	action, ok = h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatalf("the source view has no source action; texts=%v", h.tt.Texts())
	}
	// The source lines take the table's place, so the control stays inside
	// their box too instead of riding above them.
	sourceBox := ui.Rect{
		X: h.e.elemRect.X + l.x,
		Y: h.e.elemRect.Y - h.e.scroll.Y() + l.y,
		W: l.w, H: l.h,
	}
	if !rectInside(action, sourceBox) {
		t.Fatalf("source-view action = %+v, want it inside the source box %+v", action, sourceBox)
	}
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	back := false
	for _, x := range h.e.leaves {
		if x.kind == kTable && x.tab != nil {
			back = true
		}
	}
	if !back {
		t.Fatal("the source action did not draw the table again")
	}
}

// TestAPictureDropsTheOldChip: a picture's source control is the action row's
// button on the picture; the old `</>` chip above it is gone, so the picture
// offers exactly one source control.
func TestAPictureDropsTheOldChip(t *testing.T) {
	h, hit := pictureHarness(t, "![flat](flat.png)", flatPicture(t, color.RGBA{R: 90, G: 120, B: 150, A: 255}))
	hoverPicture(h, hit)
	source, ok := h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatalf("the picture's source action is missing; texts=%v", h.tt.Texts())
	}
	if !rectNear(source, ui.Rect{X: source.X, Y: source.Y, W: actionbutton.DefaultSize, H: actionbutton.DefaultSize}) {
		t.Fatalf("source action = %.1f×%.1f, want the %v DIP button", source.W, source.H, actionbutton.DefaultSize)
	}
	controls := 0
	for _, text := range h.tt.Texts() {
		if text == testText.EditorSourceAction() {
			controls++
		}
	}
	if controls != 1 {
		t.Fatalf("the picture shows %d source controls, want the action row's one", controls)
	}
	// Where the old chip rode, above the picture's top-right corner, the page
	// now shows through: no plate, border, or `</>` text.
	box := pictureWindowBox(h, hit)
	chipH := h.e.lk.size * 1.5
	chipW := chipH * 1.7
	// The chip's last two DIPs covered the picture's edge, so only the strip
	// above the picture must stay clear of its plate and border.
	chip := ui.Rect{X: box.X + box.W - chipW - 2, Y: box.Y - chipH + 2, W: chipW, H: chipH - 2}
	// A page that starts near the top leaves no strip above the picture:
	// only the on-screen part of the old chip's box can be checked.
	if chip.Y < 0 {
		chip.H += chip.Y
		chip.Y = 0
	}
	if ink(h, chip) {
		t.Fatal("the old </> chip is still painted above the picture")
	}
}

// rectInside reports whether inner lies within outer, edges included.
func rectInside(inner, outer ui.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}

// rectsOverlap reports whether two boxes share any area.
func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// TestTableSourceActionIsOnThePaperPlate: the table's row sits on the page,
// so its plate is paper, not a material that samples the backdrop. In dark
// the plate is the raised dark paper the family uses on every block.
func TestTableSourceActionIsOnThePaperPlate(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| a | b |"
	h := newHarness(t, src)
	h.tt.SetDark(true)
	h.frame()
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	if tbl == nil {
		t.Fatal("the source made no table")
	}
	h.tt.MoveTo(ui.Point{X: h.e.colX + 40, Y: tbl.y + 20 - h.e.scroll.Y()})
	h.frame()
	action, ok := h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatalf("the table's source action is missing; texts=%v", h.tt.Texts())
	}
	img := h.tt.Image()
	x := int(math.Round(float64(action.X)))
	y := int(math.Round(float64(action.Y + action.H/2)))
	backdrop := rgbaAt(img, x-4, y)
	got := rgbaAt(img, x+4, y)
	paper := theme.Paper(true).Mix(style.RGB(255, 255, 255), actionbutton.DarkPaperLift)
	want := paper.Alpha(actionbutton.FillOpacity).Over(backdrop)
	for _, channel := range [][2]uint8{{got.R, want.R}, {got.G, want.G}, {got.B, want.B}} {
		if diff := int(channel[0]) - int(channel[1]); diff < -2 || diff > 2 {
			t.Fatalf("source action fill = %+v, want the raised dark paper at 72%% %+v", got, want)
		}
	}
}

// ink reports whether anything is painted inside r.
func ink(h *harness, r ui.Rect) bool {
	img := h.tt.Image()
	bg := img.RGBAAt(900, 600)
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if img.RGBAAt(x, y) != bg {
				return true
			}
		}
	}
	return false
}

// TestASourceControlShowsABlockAsMarkdown: a block draws itself, and its
// source action at the top right corner — the shared action row's code-xml
// button — shows the Markdown it is written as: the table stops being cells
// and becomes the lines of its source, which is what the caret then edits.
func TestASourceControlShowsABlockAsMarkdown(t *testing.T) {
	const src = "| 甲 | 乙 |\n| --- | --- |\n| a | b |"
	h := newHarness(t, src)
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	if tbl == nil {
		t.Fatal("the source made no table")
	}
	if _, ok := h.tt.Find(testText.EditorSourceAction()); ok {
		t.Fatal("the control is drawn before the pointer is on the block")
	}
	// The pointer on the block shows its tools.
	h.tt.MoveTo(ui.Point{X: h.e.colX + 40, Y: tbl.y + 20 - h.e.scroll.Y()})
	h.frame()
	action, ok := h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatalf("the control is not drawn while the pointer is on the block; texts=%v", h.tt.Texts())
	}
	// The control turns the block into its source.
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	l := h.e.leafAt(h.e.Caret())
	if l == nil || l.kind != kRaw || l.view == nil {
		t.Fatalf("the block is not its source: %+v", l)
	}
	if !strings.Contains(l.view.disp.text, "| --- |") {
		t.Fatalf("the source shows %q", l.view.disp.text)
	}
	for _, u := range h.e.units() {
		if u.table != nil {
			t.Fatal("the table's cells are still units while it shows its source")
		}
	}
	// And back again, from the row that stays on the source view.
	action, ok = h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatal("the source view has no source control")
	}
	h.tt.ClickAt(ui.Point{X: action.X + action.W/2, Y: action.Y + action.H/2})
	h.frame()
	back := false
	for _, x := range h.e.leaves {
		if x.kind == kTable && x.tab != nil {
			back = true
		}
	}
	if !back {
		t.Fatal("the control did not draw the table again")
	}
}

// TestTheControlGoesWithThePointer: the tools belong to the block the
// pointer is on, and leave with it.
func TestTheControlGoesWithThePointer(t *testing.T) {
	h := newHarness(t, "前\n\n| 甲 | 乙 |\n| --- | --- |\n| a | b |\n\n后")
	var tbl *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			tbl = l
		}
	}
	h.tt.MoveTo(ui.Point{X: h.e.colX + 40, Y: tbl.y + 20 - h.e.scroll.Y()})
	h.frame()
	if h.e.hoverBlock != tbl.lineStart {
		t.Fatalf("hoverBlock = %d, want the table at %d", h.e.hoverBlock, tbl.lineStart)
	}
	action, ok := h.tt.Find(testText.EditorSourceAction())
	if !ok {
		t.Fatal("the control is not drawn while the pointer is on the block")
	}
	h.tt.MoveTo(ui.Point{X: h.e.colX + 40, Y: tbl.y + tbl.h + 80 - h.e.scroll.Y()})
	h.frame()
	if h.e.hoverBlock != -1 {
		t.Fatalf("hoverBlock = %d, want none", h.e.hoverBlock)
	}
	if _, ok := h.tt.Find(testText.EditorSourceAction()); ok {
		t.Fatal("the control stayed after the pointer left the block")
	}
	if ink(h, action) {
		t.Fatal("ink stayed where the control was after the pointer left the block")
	}
}

// TestABlockIsSelectedWhole: a block that draws as one thing is one unit of
// the source too — a triple click on a table or on a picture of its own
// takes its whole lines, markers and all, and the break that ends the last
// of them. Deleting it then takes the block, not half a row.
func TestABlockIsSelectedWhole(t *testing.T) {
	for _, src := range []string{
		"前\n\n| 甲 | 乙 |\n| --- | --- |\n| a | b |\n\n后",
		"前\n\n![图](a.png)\n\n后",
	} {
		h := newHarness(t, src)
		s, z := h.e.blockRangeAt(len("前\n\n") + 1)
		if !strings.HasSuffix(src[s:z], "\n") {
			t.Fatalf("%q: the block's range %d..%d is %q, without its last break", src, s, z, src[s:z])
		}
		h.e.Select(s, z)
		h.frame()
		h.key(0, ui.KeyBackspace)
		if got := h.e.Source(); got != "前\n\n\n后" {
			t.Fatalf("%q: deleting the block left %q", src, got)
		}
	}
}

// TestAPictureHasASourceControlToo: a picture of its own has the same
// control at its corner: it shows the tag it is written as, and draws the
// picture under it, until the control puts it back.
func TestAPictureHasASourceControlToo(t *testing.T) {
	h := newHarness(t, "前\n\n![图](a.png)\n\n后")
	var pic *leaf
	for _, l := range h.e.leaves {
		if h.e.pictureBlock(l) {
			pic = l
		}
	}
	if pic == nil {
		t.Fatal("no picture block")
	}
	disp := func() string {
		for _, l := range h.e.leaves {
			if l.start == pic.start && l.view != nil {
				return l.view.disp.text
			}
		}
		return ""
	}
	if got := disp(); got != "￼" {
		t.Fatalf("the picture draws %q, want the object alone", got)
	}
	if !pressPictureTag(h) {
		t.Fatal("the drawing picture has no source control")
	}
	h.frame()
	if got := disp(); !strings.Contains(got, "![图](a.png)") {
		t.Fatalf("the control showed %q, want the tag", got)
	}
	if !pressPictureTag(h) {
		t.Fatal("the revealed picture has no way back")
	}
	h.frame()
	if got := disp(); got != "￼" {
		t.Fatalf("the control put back %q, want the picture again", got)
	}
}

func TestMermaidSourceTokensPreserveUTF8ByteRanges(t *testing.T) {
	line := "A[开始] --> B[解析] %% 注释"
	tokens := syntax.HighlightMermaidLine(line)
	if len(tokens) == 0 {
		t.Fatal("Mermaid lexer returned no tokens")
	}
	at := 0
	for _, token := range tokens {
		if token.Start < at || token.End > len(line) || token.Start >= token.End {
			t.Fatalf("invalid or overlapping token range: %+v in %q", token, line)
		}
		if !utf8.RuneStart(line[token.Start]) || token.End < len(line) && !utf8.RuneStart(line[token.End]) {
			t.Fatalf("token split a UTF-8 rune: %+v in %q", token, line)
		}
		at = token.End
	}
	assertTokenTextKind(t, line, tokens, "A", syntax.SourceTokenVariable)
	assertTokenTextKind(t, line, tokens, "开始", syntax.SourceTokenString)
	assertTokenTextKind(t, line, tokens, "-->", syntax.SourceTokenOperator)
	assertTokenTextKind(t, line, tokens, "%% 注释", syntax.SourceTokenComment)
}

func assertTokenTextKind(t *testing.T, line string, tokens []syntax.SourceToken, text string, kind syntax.SourceTokenKind) {
	t.Helper()
	for _, token := range tokens {
		if token.Kind == kind && line[token.Start:token.End] == text {
			return
		}
	}
	t.Fatalf("did not find %q with token kind %v in %q: %+v", text, kind, line, tokens)
}

func TestMermaidSourceRevealColorsWithoutRenderingDiagram(t *testing.T) {
	const src = "```mermaid\ngraph LR\nA[开始] --> B[解析]\n%% 注释\n```\n\n尾\n"
	h := newHarness(t, src)
	l := h.e.leaves[0]
	if l.kind != kCode || !isMermaid(l) {
		t.Fatalf("fixture did not parse as Mermaid code: %+v", l)
	}
	h.e.toggleSource(l)
	h.frame()
	l = h.e.leaves[0]
	if l.view == nil || l.view.diagramModel != nil {
		t.Fatal("source reveal still rendered a diagram")
	}
	if !strings.Contains(l.view.disp.text, "graph LR\nA[开始] --> B[解析]") {
		t.Fatalf("source reveal lost Mermaid source: %q", l.view.disp.text)
	}
	h.shot("mermaid-syntax-source-reveal")
	assertCodeViewPiece(t, h, l, "graph", editor.TokenKeyword)
	assertCodeViewPiece(t, h, l, "开始", editor.TokenString)
	assertCodeViewPiece(t, h, l, "-->", editor.TokenOperator)

	// Every visible source piece maps directly to the same UTF-8 byte range.
	for _, piece := range l.view.disp.pieces {
		if piece.kind != pText || piece.s1 <= piece.s0 {
			continue
		}
		a, z := piece.s0+l.lineStart, piece.s1+l.lineStart
		if a < 0 || z > len(src) || piece.text != src[a:z] {
			t.Fatalf("Mermaid piece changed byte mapping: %+v source=%q", piece, src)
		}
	}
	selectStart := strings.Index(src, "解析")
	h.e.setSessionSelection(selectStart, selectStart+len("解析"))
	h.frame()
	if got := h.e.SelectedText(); got != "解析" {
		t.Fatalf("CJK selection range moved across Mermaid token styling: %q", got)
	}
}

func assertCodeViewPiece(t *testing.T, h *harness, l *leaf, text string, kind editor.TokenKind) {
	t.Helper()
	for _, piece := range l.view.disp.pieces {
		if piece.kind == pText && piece.text == text {
			want := h.e.lk.code.TokenColor(kind)
			if testSpanColor != want {
				t.Fatalf("Mermaid token %q color = %+v, want token %v color %+v", text, testSpanColor, kind, want)
			}
			return
		}
	}
	t.Fatalf("Mermaid source has no visible piece %q", text)
}

func TestInlineMathSourceUsesTeXSyntaxColorsAndKeepsPreview(t *testing.T) {
	const src = "before $\\frac{中文}{2}+x_1$ after\n"
	h := newHarness(t, src)
	formulaStart := strings.Index(src, "$\\frac")
	contentStart := formulaStart + 1
	contentEnd := strings.Index(src[contentStart:], "$") + contentStart
	h.caretAt(contentStart + 2)
	h.frame()
	if h.e.Caret() != contentStart+2 {
		t.Fatalf("TeX highlighting moved the source caret: got %d want %d", h.e.Caret(), contentStart+2)
	}
	requireMathCodeStyle(t, h, contentStart, contentEnd)
	l := h.e.leafAt(contentStart)
	assertMathToken(t, h, l, "\\frac", editor.TokenFunction)
	assertMathToken(t, h, l, "{", editor.TokenPunctuation)
	assertMathToken(t, h, l, "+", editor.TokenOperator)
	assertMathToken(t, h, l, "2", editor.TokenNumber)
	h.shot("inline-math-syntax-reveal")

	h.caretAt(len(src))
	h.frame()
	l = h.e.leaves[0]
	foundFormulaObject := false
	for _, piece := range l.view.disp.pieces {
		foundFormulaObject = foundFormulaObject || piece.kind == pAtom && piece.obj != nil && piece.obj.math != nil && piece.obj.math.Image != nil
	}
	if !foundFormulaObject {
		t.Fatal("collapsing source reveal stopped projecting the inline formula raster")
	}
}

func assertMathToken(t *testing.T, h *harness, l *leaf, text string, kind editor.TokenKind) {
	t.Helper()
	for _, piece := range l.view.disp.pieces {
		if piece.kind == pText && piece.text == text {
			if testSpanColor != h.e.lk.code.TokenColor(kind) {
				t.Fatalf("LaTeX token %q color = %+v, want token %v color %+v", text, testSpanColor, kind, h.e.lk.code.TokenColor(kind))
			}
			return
		}
	}
	t.Fatalf("inline math source has no token piece %q", text)
}

func TestDisplayMathSourceUsesTeXSyntaxColors(t *testing.T) {
	const src = "$$\n\\frac{中文}{2} + x_1\n$$\n\n尾\n"
	h := newHarness(t, src)
	math := h.e.leaves[0]
	if math.kind != kMath {
		t.Fatalf("fixture is not a display math block: %+v", math)
	}
	h.caretAt(strings.Index(src, "\\frac") + 1)
	h.frame()
	math = h.e.leaves[0]
	assertMathToken(t, h, math, "\\frac", editor.TokenFunction)
	assertMathToken(t, h, math, "2", editor.TokenNumber)
	if math.view == nil || math.view.block == nil || math.view.block.math == nil || math.view.block.math.Image == nil {
		t.Fatal("display math source reveal stopped projecting the formula preview raster")
	}
	h.shot("display-math-syntax-reveal")
}

func TestSelectionRevealsEditableSource(t *testing.T) {
	h := newHarness(t, "**bold** and plain\n\nnext")
	h.e.Select(2, 6)
	h.frame()
	if !h.shows("**bold**") {
		t.Fatalf("selected emphasis source is hidden: %q", h.e.leaves[0].view.disp.text)
	}
	h.shot("selection-emphasis-source-reveal")
	h.caretAt(len(h.e.Source()))
	h.frame()
	if h.shows("**bold**") {
		t.Fatalf("cleared selection left source revealed: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestSearchHighlightsRevealOnlyMatchedInlineSource(t *testing.T) {
	const src = "**bold** and ~~strike~~ tail"
	h := newHarness(t, src)
	h.caretAt(len(h.e.Source()))
	h.frame()
	if h.shows("**bold**") || h.shows("~~strike~~") {
		t.Fatalf("fixture started with inline syntax visible: %q", h.e.leaves[0].view.disp.text)
	}

	// A non-current match must reveal the same hidden source as a caret or
	// selection, while an unrelated hidden span remains in preview form.
	h.e.SetHighlights([]Range{{Start: strings.Index(src, "bold"), End: strings.Index(src, "bold") + len("bold")}}, -1)
	if !sourceRangeTargeted(h.e, 0, len(src), false) {
		t.Fatalf("highlight range index was not active: %+v", h.e.sourceRevealRanges)
	}
	h.frame()
	if !h.shows("**bold**") {
		t.Fatalf("highlighted match did not reveal its Markdown delimiters: %q", h.e.leaves[0].view.disp.text)
	}
	if h.shows("~~strike~~") {
		t.Fatalf("unmatched inline syntax was revealed: %q", h.e.leaves[0].view.disp.text)
	}

	strike := strings.Index(src, "strike")
	h.e.SetHighlights([]Range{{Start: strike, End: strike + len("strike")}}, 0)
	h.frame()
	if h.shows("**bold**") || !h.shows("~~strike~~") {
		t.Fatalf("incremental match replacement kept stale reveal state: %q", h.e.leaves[0].view.disp.text)
	}

	h.e.SetHighlights(nil, -1)
	h.e.setVimSearchHighlights([]Range{{Start: strike, End: strike + len("strike")}}, 0)
	h.frame()
	if !h.shows("~~strike~~") || h.shows("**bold**") {
		t.Fatalf("Vim match did not share targeted reveal behavior: %q", h.e.leaves[0].view.disp.text)
	}
}

func TestVirtualSearchHighlightRevealsVisibleMatch(t *testing.T) {
	var parts []string
	for i := 0; i < virtualLayoutCeiling; i++ {
		parts = append(parts, "ordinary paragraph")
	}
	parts[0] = "**search target**"
	src := strings.Join(parts, "\n\n")
	h := newHarness(t, src)
	if !h.e.virtualLayout() {
		t.Fatal("fixture did not activate virtual layout")
	}
	h.e.setSessionSelection(len(src), len(src))
	h.e.wantReveal = false
	h.frame()
	h.e.SetHighlights([]Range{{Start: 2, End: len("**search target")}}, -1)
	h.frame()
	var visibleMatch *leaf
	for _, l := range h.e.leaves {
		if strings.Contains(src[l.lineStart:min(l.end, len(src))], "search target") {
			visibleMatch = l
			break
		}
	}
	if visibleMatch == nil || visibleMatch.view == nil {
		t.Fatal("search target was not shaped in the virtual viewport")
	}
	if !strings.Contains(visibleMatch.view.disp.text, "**search target**") {
		t.Fatalf("visible virtual search match did not reveal source: %q", visibleMatch.view.disp.text)
	}
}

func TestVirtualSearchRevealIsAppliedWhenOffscreenMatchEntersViewport(t *testing.T) {
	var parts []string
	for i := 0; i < virtualLayoutCeiling; i++ {
		parts = append(parts, "ordinary paragraph")
	}
	parts[30] = "**search target**"
	src := strings.Join(parts, "\n\n")
	h := newHarness(t, src)
	h.e.setSessionSelection(len(src), len(src))
	h.e.wantReveal = false
	h.frame()
	var target *leaf
	for _, l := range h.e.leaves {
		if strings.Contains(src[l.lineStart:min(l.end, len(src))], "search target") {
			target = l
			break
		}
	}
	if target == nil || target.view != nil {
		t.Fatalf("fixture target should be outside the shaped viewport: %+v", target)
	}
	h.e.SetHighlights([]Range{{Start: target.start + 2, End: target.start + 15}}, -1)
	h.frame()
	if target.view != nil {
		t.Fatal("offscreen search result was eagerly shaped")
	}
	h.e.scroll.ScrollTo(h.e.scroll.X(), target.y)
	h.frame()
	if target.view == nil || !strings.Contains(target.view.disp.text, "**search target**") {
		t.Fatalf("offscreen match did not reveal source when virtual scrolling reached it: view=%+v scroll=%.1f targetY=%.1f view=[%.1f,%.1f] stale=%v", target.view, h.e.scroll.Y(), target.y, h.e.viewTop, h.e.viewBottom, h.e.sourceRevealStale(target))
	}
}

func TestVirtualSearchHeightCorrectionUsesIndexedDeltas(t *testing.T) {
	longTarget := "<https://example.com/" + strings.Repeat("segment/", 100) + ">"
	parts := []string{"[findme](" + longTarget + ")"}
	for i := 0; i < virtualLayoutCeiling; i++ {
		parts = append(parts, "ordinary paragraph")
	}
	src := strings.Join(parts, "\n\n")
	h := newHarness(t, src)
	h.e.setSessionSelection(len(src), len(src))
	h.e.wantReveal = false
	h.frame()
	if !h.e.virtualIndex.Ready(len(h.e.visibleLeaves)) {
		t.Fatal("fixture did not initialize virtual height index")
	}
	target := h.e.leaves[0]
	oldHeight := target.h
	oldNextY := h.e.virtualY(1)
	baseDocH := h.e.virtualIndex.BaseDocumentHeight()
	match := strings.Index(src, "findme")
	h.e.SetHighlights([]Range{{Start: match, End: match + len("findme")}}, -1)
	h.frame()
	if target.h <= oldHeight {
		t.Fatalf("revealing the long link source did not increase height: old=%v new=%v view=%q", oldHeight, target.h, target.view.disp.text)
	}
	delta := target.h - oldHeight
	if math.Abs(float64(h.e.virtualY(1)-oldNextY-delta)) > 0.05 {
		t.Fatalf("following leaf did not move by indexed height delta: before=%v after=%v delta=%v", oldNextY, h.e.virtualY(1), delta)
	}
	if want := h.e.virtualIndex.BaseDocumentHeight() + h.e.virtualHeightPrefix(len(h.e.visibleLeaves)); math.Abs(float64(h.e.docH-want)) > 0.05 || math.Abs(float64(h.e.docH-baseDocH-delta)) > 0.05 {
		t.Fatalf("document extent did not use indexed correction: before=%v got=%v want=%v", baseDocH, h.e.docH, want)
	}
	h.e.scroll.ScrollTo(h.e.scroll.X(), max(h.e.virtualY(len(h.e.visibleLeaves)-10)-h.e.viewH/2, 0))
	h.frame()
	previousY := float32(-1)
	for i, leaf := range h.e.visibleLeaves {
		y := h.e.virtualY(i)
		if y < previousY {
			t.Fatalf("virtual geometry is not ordered after height correction: leaf=%d y=%v previous=%v", i, y, previousY)
		}
		previousY = y
		if y+leaf.h > h.e.scroll.Y() && y < h.e.scroll.Y()+h.e.viewH && math.Abs(float64(leaf.y-y)) > 0.05 {
			t.Fatalf("visible leaf %d cached y=%v differs from indexed y=%v", i, leaf.y, y)
		}
		if leaf.kind == kPara && y+leaf.h > h.e.scroll.Y() && y < h.e.scroll.Y()+h.e.viewH && leaf.view == nil {
			t.Fatalf("visible leaf %d remained unshaped after scrolling through indexed correction", i)
		}
	}
}

func TestSearchHighlightRevealsFencedCodeSource(t *testing.T) {
	const src = "before\n\n```go\nx := 1\n```\n\nafter"
	h := newHarness(t, src)
	var code *leaf
	for _, l := range h.e.leaves {
		if l.kind == kCode {
			code = l
			break
		}
	}
	if code == nil {
		t.Fatal("fixture has no code leaf")
	}
	h.caretAt(len(src))
	h.frame()
	if strings.Contains(code.view.disp.text, "```go") {
		t.Fatalf("fixture unexpectedly exposed code fence: %q", code.view.disp.text)
	}
	match := strings.Index(src, "x := 1")
	h.e.SetHighlights([]Range{{Start: match, End: match + len("x := 1")}}, 0)
	h.frame()
	if !strings.Contains(code.view.disp.text, "```go") {
		t.Fatalf("search match inside code block did not reveal fence source: %q", code.view.disp.text)
	}
}

func TestSearchHighlightRevealsHTMLBlockSource(t *testing.T) {
	const src = "<section>\ncontent\n</section>\n\nafter"
	h := newHarness(t, src)
	var html *leaf
	for _, l := range h.e.leaves {
		if l.kind == kHTML {
			html = l
			break
		}
	}
	if html == nil {
		t.Fatal("fixture has no HTML leaf")
	}
	h.e.setSessionSelection(len(src), len(src))
	h.e.wantReveal = false
	h.frame()
	h.e.SetHighlights([]Range{{Start: strings.Index(src, "content"), End: strings.Index(src, "content") + len("content")}}, 0)
	h.frame()
	if !strings.Contains(html.view.disp.text, "<section>") {
		t.Fatalf("search match inside HTML block did not reveal its source: %q", html.view.disp.text)
	}
}

func TestSearchHighlightRevealsInlineSourceInsideTableCell(t *testing.T) {
	const src = "| heading |\n| --- |\n| **bold** |\n\nafter"
	h := newHarness(t, src)
	var table *leaf
	for _, l := range h.e.leaves {
		if l.kind == kTable {
			table = l
			break
		}
	}
	if table == nil {
		t.Fatal("fixture has no table")
	}
	h.e.setSessionSelection(len(src), len(src))
	h.e.wantReveal = false
	h.frame()
	start := strings.Index(src, "bold")
	h.e.SetHighlights([]Range{{Start: start, End: start + len("bold")}}, -1)
	h.frame()
	cell := table.tab.rows[1][0]
	if !strings.Contains(cell.view.disp.text, "**bold**") {
		t.Fatalf("search match did not reveal cell syntax: %q", cell.view.disp.text)
	}
}

func TestReverseSelectionRevealsAcrossParagraphs(t *testing.T) {
	h := newHarness(t, "**first**\n\n~~second~~")
	h.e.setSessionSelection(len(h.e.Source()), 0)
	h.e.wantReveal = true
	h.frame()
	if !strings.Contains(h.e.leaves[0].view.disp.text, "**first**") {
		t.Fatalf("reverse selection did not reveal first paragraph: %q", h.e.leaves[0].view.disp.text)
	}
	last := h.e.leaves[len(h.e.leaves)-1]
	if !strings.Contains(last.view.disp.text, "~~second~~") {
		t.Fatalf("reverse selection did not reveal second paragraph: %q", last.view.disp.text)
	}
}

func TestCaretCanEnterTaskPrefix(t *testing.T) {
	h := newHarness(t, "- [ ] task")
	leaf := h.e.leaves[0]
	content := leaf.start
	if content < 0 || content >= len(h.e.Source()) || h.e.Source()[content] != 't' {
		t.Fatalf("task content starts at %d", content)
	}
	h.caretAt(content)
	h.key(0, ui.KeyLeft)
	if h.e.Caret() != content-1 {
		t.Fatalf("left from task text landed at %d, want checkbox prefix byte %d; start=%d opens=%v reveal=%d disp=%q stops=%v", h.e.Caret(), content-1, leaf.start, leaf.opensItem(), h.e.revealFor(leaf, content-1), leaf.view.disp.text, leaf.view.disp.stops())
	}
	if !strings.Contains(h.e.leaves[0].view.disp.text, "- [ ] task") {
		t.Fatalf("task prefix did not reveal while caret entered it: %q", h.e.leaves[0].view.disp.text)
	}
	h.shot("task-prefix-caret-reveal")
}

func TestClickingExpandedTaskSourceDoesNotToggleCheckbox(t *testing.T) {
	h := newHarness(t, "- [ ] task")
	l := h.e.leaves[0]
	it, ok := l.innerItem()
	if !ok || it.taskAt < 0 {
		t.Fatal("task did not parse")
	}
	h.e.Select(it.taskAt, it.taskAt+1)
	h.frame()
	r, ok := h.e.caretRect(it.taskAt)
	if !ok {
		t.Fatal("expanded task source has no caret geometry")
	}
	x, y := r.X, r.Y-h.e.scroll.Y()
	if _, hit := h.e.taskBoxAt(x, y); hit {
		t.Fatal("expanded task source still has a checkbox hit target")
	}
	h.tt.ClickAt(ui.Point{X: x, Y: y + r.H/2})
	h.want("- [ ] task")
}

func TestListPrefixStopsMatchSourceAndHitGeometry(t *testing.T) {
	h := newHarness(t, "- first\n12. second\n  - [ ] nested\n  - [x] done")
	h.e.layoutIfNeeded()
	items := 0
	for _, l := range h.e.leaves {
		s, end, ok := itemPrefixRange(l)
		if !ok {
			continue
		}
		items++
		for off := s; off <= end; off++ {
			h.caretAt(l.start)
			v := h.e.unitView(l, off)
			d, mapped := v.disp.srcToDisp(off - l.lineStart)
			if !mapped || v.disp.dispToSrc(d, false)+l.lineStart != off {
				t.Fatalf("list prefix source offset %d is not a stable display stop (display=%d mapped=%v text=%q)", off, d, mapped, v.disp.text)
			}
			r, visible := h.e.caretRect(off)
			if !visible || !h.e.stopOK(l, off) {
				t.Fatalf("list prefix offset %d has no visible caret stop", off)
			}
			if hit := h.e.hitUnit(l, v, r.X, r.Y+r.H/2); hit != off {
				t.Fatalf("list prefix hit at caret geometry returned %d, want %d (rect=%+v text=%q)", hit, off, r, v.disp.text)
			}
		}
	}
	if items < 4 {
		t.Fatalf("covered %d list/task prefixes, want bullet, ordered, nested unchecked and checked", items)
	}
}

func TestCellTextSelectionRevealsInlineSyntax(t *testing.T) {
	h := newHarness(t, "| cell |\n| --- |\n| **bold** |")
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
	cell := table.tab.rows[1][0]
	h.e.Select(cell.start+2, cell.start+6)
	h.frame()
	if !strings.Contains(cell.view.disp.text, "**bold**") {
		t.Fatalf("cell text selection did not reveal inline syntax: %q", cell.view.disp.text)
	}
}

func TestStructuralTableSelectionKeepsGridRendering(t *testing.T) {
	h := newHarness(t, "| cell |\n| --- |\n| **bold** |")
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
	h.e.selectTableAxis(table, tableRows, 0, len(table.tab.rows)-1, false)
	h.frame()
	cell := table.tab.rows[1][0]
	if strings.Contains(cell.view.disp.text, "**") {
		t.Fatalf("structural table selection revealed cell syntax: %q", cell.view.disp.text)
	}
}

func TestSelectionRevealsEditableBlockSyntax(t *testing.T) {
	src := "## heading\n\n```go\nx := 1\n```\n\n$$\nx^2\n$$\n\n> quote\n\n> [!NOTE]\n> callout\n\n<div>\nhtml\n</div>\n\noutside"
	h := newHarness(t, src)
	h.e.setSessionSelection(0, len(src))
	h.frame()
	h.shot("selection-editable-block-syntax")
	wantByKind := map[leafKind]string{
		kHeading: "## heading",
		kCode:    "```go",
		kMath:    "$$",
		kHTML:    "<div>",
	}
	seen := map[leafKind]bool{}
	for _, l := range h.e.leaves {
		if want, ok := wantByKind[l.kind]; ok && !seen[l.kind] {
			if l.view == nil || !strings.Contains(l.view.disp.text, want) {
				t.Fatalf("selection did not reveal %v syntax %q: %q", l.kind, want, dispText(l))
			}
			seen[l.kind] = true
		}
		if l.kind == kPara && strings.Contains(src[l.lineStart:min(l.end, len(src))], "> quote") {
			if !strings.Contains(l.view.disp.text, "> quote") {
				t.Fatalf("selection did not reveal quote prefix: %q", l.view.disp.text)
			}
		}
		if l.kind == kPara {
			if _, _, ok := h.e.calloutHeader(l); ok && !strings.Contains(l.view.disp.text, "> [!NOTE]") {
				t.Fatalf("selection did not reveal callout header: %q", l.view.disp.text)
			}
		}
	}
	for kind := range wantByKind {
		if !seen[kind] {
			t.Fatalf("fixture did not produce leaf kind %v", kind)
		}
	}
	if got := h.e.SelectionRange(); got.Start != 0 || got.End != len(src) || h.e.Source() != src {
		t.Fatalf("source reveal altered source selection or text: range=%+v source=%q", got, h.e.Source())
	}
}

func dispText(l *leaf) string {
	if l == nil || l.view == nil {
		return "<no view>"
	}
	return l.view.disp.text
}
