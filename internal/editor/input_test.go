package editor

import (
	"fmt"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	"os"
	"strings"
	"testing"
)

func TestBlockSelectionRetainsShortAndBlankDisplayRows(t *testing.T) {
	h := newHarness(t, "abcde\nx\n\nabcde")
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "l3j")
	if got := h.e.SelectedText(); got != "bc\n\n\nbc" {
		t.Fatalf("block rows = %q", got)
	}
	rs := h.e.SelectionRanges()
	if len(rs) != 4 || rs[1].Start != rs[1].End || rs[2].Start != rs[2].End {
		t.Fatalf("short/blank rows lost from ranges: %#v", rs)
	}
	if os.Getenv("MDEDIT_SHOTS") != "" {
		h.shot("rectangle-short-and-empty-rows")
	}
}

func TestBlockChangeTypesAtEverySelectedRowAndUndoesTogether(t *testing.T) {
	const src = "abcde\nx\nabcde"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "l2jcZ")
	h.key(0, ui.KeyEscape)
	if got, want := h.e.Source(), "aZde\nxZ\naZde"; got != want {
		t.Fatalf("block change = %q, want %q", got, want)
	}
	h.e.Undo()
	if got := h.e.Source(); got != src {
		t.Fatalf("one undo did not restore block change: %q", got)
	}
}

func TestBlockUndoRestoresRangesAndRedoClearsThem(t *testing.T) {
	const src = "abcde\nabcde"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "ljd")
	h.e.Undo()
	if got := h.e.SelectedText(); got != "bc\nbc" {
		t.Fatalf("undo selection = %q", got)
	}
	if !h.e.Copy() {
		t.Fatal("copy after undo failed")
	}
	if b, _ := h.clip.Read(transfer.Text); string(b) != "bc\nbc" {
		t.Fatalf("copy after undo = %q", b)
	}
	h.key(ui.Ctrl, ui.KeyR)
	if h.e.Source() != "ade\nade" || len(h.e.SelectionRanges()) != 0 {
		t.Fatalf("redo source/ranges = %q / %#v", h.e.Source(), h.e.SelectionRanges())
	}
}

func TestBlockClipboardCarriesShapeWithoutChangingTextAndPasteModes(t *testing.T) {
	src := "abcde\nabcde"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "lj")
	if !h.e.Copy() {
		t.Fatal("block copy failed")
	}
	b, err := h.clip.Read(rectangleClipboardFormat)
	if err != nil {
		t.Fatal("block metadata missing from native clipboard")
	}
	if rows, ok := decodeRectangleClipboard(b); !ok || len(rows) != 2 || rows[0] != "bc" || rows[1] != "bc" {
		t.Fatalf("clipboard block payload = %q / %v", b, ok)
	}
	plain := newHarness(t, "abcde\nabcde")
	plain.clip = h.clip
	plain.e.Select(1, 1)
	plain.e.Paste(true)
	if plain.e.Source() != "abc\nbcbcde\nabcde" {
		t.Fatalf("plain paste did not use text representation only: %q", plain.e.Source())
	}
	rich := newHarness(t, "abcde\nabcde")
	rich.clip = h.clip
	rich.e.Select(1, 1)
	rich.e.Paste(false)
	if rich.e.Source() != "abcbcde\nabcbcde" {
		t.Fatalf("native paste did not restore block shape: %q", rich.e.Source())
	}
}

func TestBlockInputSessionCommitsOnEscapeAndUndoesAsOneStep(t *testing.T) {
	const src = "abcde\nabcde"
	for _, tc := range []struct{ name, keys, text, want string }{{"change cancel", "ljc", "", "ade\nade"}, {"insert multikey", "l2jI", "你好", "a你好bcde\na你好bcde"}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, src)
			h.e.SetKeymap("vim")
			h.e.Select(1, 1)
			h.key(ui.Ctrl, ui.KeyV)
			sendVim(h, tc.keys)
			if tc.text != "" {
				h.typ("你")
				h.typ("好")
			}
			h.key(0, ui.KeyEscape)
			if got := h.e.Source(); got != tc.want {
				t.Fatalf("source=%q want %q", got, tc.want)
			}
			h.e.Undo()
			if got := h.e.Source(); got != src {
				t.Fatalf("session undo=%q", got)
			}
		})
	}
}

func TestBlockAInsertsAtTheRightEdgeOnEveryRow(t *testing.T) {
	h := newHarness(t, "abcde\nabcde")
	h.e.SetKeymap("vim")
	h.e.Select(1, 1)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "ljA")
	h.typ("X")
	h.key(0, ui.KeyEscape)
	if got, want := h.e.Source(), "abcXde\nabcXde"; got != want {
		t.Fatalf("block A = %q want %q", got, want)
	}
	h.e.Undo()
	if h.e.Source() != "abcde\nabcde" {
		t.Fatalf("block A undo=%q", h.e.Source())
	}
}

func TestBlockPAndPUseDistinctGeometricColumns(t *testing.T) {
	for _, tc := range []struct{ key, want string }{{"P", "Z中文\nZ中文"}, {"p", "中Z文\n中Z文"}} {
		h := newHarness(t, "中文\n中文")
		h.e.SetKeymap("vim")
		h.e.vimController().SetBlockRegister([]string{"Z", "Z"})
		h.e.Select(0, 0)
		sendVim(h, tc.key)
		if got := h.e.Source(); got != tc.want {
			t.Fatalf("%s result=%q want %q", tc.key, got, tc.want)
		}
	}
}

func TestBlockRangeRevealAndViewCacheUseActualRangeRevision(t *testing.T) {
	h := newHarness(t, "*bold* and `code`")
	e := h.e
	e.block = &blockSelection{x0: 0, y0: 0, revision: 1, ranges: []Range{{Start: 1, End: 2}}}
	if !selectionReveals(e, 0, 6, false) {
		t.Fatal("selected emphasis source did not reveal")
	}
	if selectionReveals(e, 11, 17, false) {
		t.Fatal("unselected inline code revealed through an envelope")
	}
	e.layoutIfNeeded()
	u := e.units()[0]
	first := e.unitView(u, e.Caret())
	e.block.revision++
	e.block.ranges = []Range{{Start: 12, End: 13}}
	e.leavesLaid = false
	e.layoutIfNeeded()
	u = e.units()[0]
	second := e.unitView(u, e.Caret())
	if first == second {
		t.Fatal("block range revision reused an inline source view")
	}
}

func TestBlockSelectionUsesShapedCJKAndSoftWrappedDisplayRows(t *testing.T) {
	h := newHarness(t, "甲乙丙丁\n甲乙丙丁")
	h.e.SetKeymap("vim")
	h.e.Select(len("甲"), len("甲"))
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "lj")
	if got := h.e.SelectedText(); got != "乙丙\n乙丙" {
		t.Fatalf("CJK geometric selection=%q", got)
	}
	if os.Getenv("MDEDIT_SHOTS") != "" {
		h.shot("rectangle-cjk")
	}
	w := newHarness(t, "abcdefghijklmnoabcdefghijklmno")
	opt := w.e.Options()
	opt.MaxWidth = 120
	w.e.SetOptions(opt)
	w.frame()
	w.e.SetKeymap("vim")
	w.e.Select(0, 0)
	w.key(ui.Ctrl, ui.KeyV)
	sendVim(w, "l4j")
	if len(w.e.SelectionRanges()) < 2 {
		t.Fatalf("soft-wrapped display rows collapsed to source envelope: %#v", w.e.SelectionRanges())
	}
	if got := w.e.SelectedText(); !strings.Contains(got, "\n") {
		t.Fatalf("soft-wrapped block copy did not preserve display rows: %q", got)
	}
	if os.Getenv("MDEDIT_SHOTS") != "" {
		w.shot("rectangle-soft-wrap")
	}
}

func TestBlockSelectionPaintsInlineCodeRows(t *testing.T) {
	h := newHarness(t, "a `code` z\na `code` z")
	h.e.SetKeymap("vim")
	h.e.Select(3, 3)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "lj")
	if os.Getenv("MDEDIT_SHOTS") != "" {
		h.shot("rectangle-inline-code")
	}
}

func TestVimVisualLineInTableSelectsCurrentStructuralRow(t *testing.T) {
	const src = "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n| gamma | 3 |\n\nafter"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[1][1]
	h.caretAt(cell.start)
	sendVim(h, "V")
	if h.e.tableSelection == nil || h.e.tableSelection.axis != tableRows || h.e.tableSelection.firstIndex() != 1 || h.e.tableSelection.lastIndex() != 1 {
		t.Fatalf("V in table cell did not select its structural row: selection=%+v bridge=%+v", h.e.tableSelection, h.e.tableBridge)
	}
	if h.e.Session.Selection().Linewise || h.e.Session.Selection().Inclusive {
		t.Fatal("table structural Visual Line also retained text linewise/inclusive flags")
	}
	if got := h.e.selectionFocus(); h.e.srcLineTableOffset(got) != 1 {
		t.Fatalf("structural Visual Line focus belongs to table row %d, want 1 at offset %d", h.e.srcLineTableOffset(got), got)
	}
	if !h.e.Copy() {
		t.Fatal("structural Visual Line copy failed")
	}
	md, _ := h.clip.Read(transfer.Markdown)
	if got := string(md); got != "| name | value |\n| --- | ---: |\n| alpha | 1 |" {
		t.Fatalf("row copy is not a standalone valid table: %q", got)
	}
}

func TestVimVisualLineMovesByRenderedTableRowsAndReverses(t *testing.T) {
	h := newHarness(t, "before\n\n| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n| gamma | 3 |\n\nafter")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][1].start)
	sendVim(h, "V2j")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 3 || s.anchorIndex() != 1 || s.activeIndex() != 3 {
		t.Fatalf("V2j did not select successive table rows: %+v", s)
	}
	sendVim(h, "2k")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 || s.anchorIndex() != 1 || s.activeIndex() != 1 {
		t.Fatalf("2k did not reverse the row range to its original row: %+v", s)
	}
	if got := h.e.SelectedText(); !strings.Contains(got, "| alpha | 1 |") || strings.Contains(got, "| beta | 2 |") {
		t.Fatalf("reversed structural row selection = %q", got)
	}
}

func TestVimVisualLineKeepsRowShapeAcrossHorizontalAndWordMotions(t *testing.T) {
	for _, keys := range []string{"Vh", "Vl", "Vw", "V^", "V$"} {
		t.Run(keys, func(t *testing.T) {
			h := newHarness(t, "| name | value |\n| --- | ---: |\n| alpha beta | one two |\n| gamma | three |")
			h.e.SetKeymap("vim")
			table := documentTestTable(t, h.e)
			cell := table.tab.rows[1][0]
			h.caretAt(cell.start)
			sendVim(h, keys)
			if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 1 {
				t.Fatalf("%s shrunk the active row structure: %+v", keys, s)
			}
			if h.e.Session.Selection().Linewise || h.e.Session.Selection().Inclusive {
				t.Fatalf("%s activated a competing text selection", keys)
			}
		})
	}
}

func TestVimVisualLineWordMotionAcrossRowsExpandsStructure(t *testing.T) {
	h := newHarness(t, "| name | value |\n| --- | ---: |\n| alpha | one |\n| beta | two |\n| gamma | three |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][0].start)
	sendVim(h, "Vjw")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 1 || s.lastIndex() != 2 || s.anchorIndex() != 1 || s.activeIndex() != 2 {
		t.Fatalf("word motion after vertical row expansion changed the anchored row range: %+v", s)
	}
}

func TestVimVisualLineLeavesTableWithMixedVisibleFocus(t *testing.T) {
	h := newHarness(t, "before\n\n| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n\nafter")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[len(table.tab.rows)-1][1].start)
	sendVim(h, "V2j")
	if h.e.tableSelection != nil || !h.e.Session.Selection().Linewise {
		t.Fatalf("leaving table did not convert to mixed linewise selection: table=%+v linewise=%v", h.e.tableSelection, h.e.Session.Selection().Linewise)
	}
	if u := h.e.unitAt(h.e.Caret()); u == nil || u.table != nil {
		t.Fatalf("focus remained in table after j exit: offset=%d unit=%+v", h.e.Caret(), u)
	}
	if _, ok := h.e.caretRect(h.e.selectionFocus()); !ok {
		t.Fatal("leaving table lost visible linewise focus")
	}
	if got := h.e.SelectedText(); !strings.Contains(got, "| beta | 2 |") || !strings.Contains(got, "after") {
		t.Fatalf("mixed table/document selection lost a selected component: %q", got)
	}
}

func TestVimVisualLineReversesMixedTableExitToOriginalRow(t *testing.T) {
	h := newHarness(t, "before\n\n| H |\n| --- |\n| one |\n| two |\n\nafter")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[0][0].start)
	sendVim(h, "V3j")
	if h.e.tableSelection != nil || !h.e.Session.Selection().Linewise {
		t.Fatalf("counted V motion did not leave the table into linewise document selection: table=%+v linewise=%v", h.e.tableSelection, h.e.Session.Selection().Linewise)
	}
	sendVim(h, "3k")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 0 || s.anchorIndex() != 0 || s.activeIndex() != 0 {
		t.Fatalf("reverse motion failed to restore the original header-row structure: %+v (linewise=%v)", s, h.e.Session.Selection().Linewise)
	}
	if got := h.e.SelectedText(); got != "| H |\n| --- |" {
		t.Fatalf("reverse motion did not recover original row range: %q", got)
	}
}

func TestVimCtrlVColumnKeepsStructureWhileMovingRows(t *testing.T) {
	h := newHarness(t, "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n| gamma | 3 |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[1][1]
	if !h.e.nativeStartTableColumnVisual(cell.start) {
		t.Fatal("table column visual helper rejected a table cell")
	}
	h.e.vimController().SetMode(helix.ModeBlockVisual)
	sendVim(h, "2j")
	if s := h.e.tableSelection; s == nil || s.axis != tableColumns || s.firstIndex() != 1 || s.lastIndex() != 1 || s.activeRow != 3 {
		t.Fatalf("2j changed the selected table column or missed focus row: %+v", s)
	}
	sendVim(h, "2k")
	if s := h.e.tableSelection; s == nil || s.axis != tableColumns || s.firstIndex() != 1 || s.lastIndex() != 1 || s.activeRow != 1 {
		t.Fatalf("2k did not reverse the active row within the column: %+v", s)
	}
}

func TestVimVisualTableYAndPUseValidRowRegister(t *testing.T) {
	const src = "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n| gamma | 3 |"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][0].start)
	sendVim(h, "Vy")
	if h.e.modal.registerTable == nil || h.e.modal.registerTable.Axis() != tableRows || h.e.tableSelection != nil {
		t.Fatalf("Vy did not transfer the row structure to its table register: reg=%+v selection=%+v", h.e.modal.registerTable, h.e.tableSelection)
	}
	if html, _ := h.clip.Read(transfer.HTML); !strings.Contains(string(html), "<table>") {
		md, _ := h.clip.Read(transfer.Markdown)
		t.Fatalf("Vy clipboard is not a standalone table row: %q", md)
	}
	table = documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[len(table.tab.rows)-1][0].start)
	sendVim(h, "p")
	table = documentTestTable(t, h.e)
	if len(table.tab.rows) != 5 || h.e.Source()[table.tab.rows[4][0].start:table.tab.rows[4][0].end] != "alpha" {
		t.Fatalf("p did not paste a valid copied row: %q", h.e.Source())
	}
	sendVim(h, "u")
	if h.e.Source() != src {
		t.Fatalf("table row paste undo lost original source: %q", h.e.Source())
	}
}

func TestVimVisualTableDeleteThenPutRestoresSelectedRow(t *testing.T) {
	const src = "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n| gamma | 3 |"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][0].start)
	sendVim(h, "Vj")
	sendVim(h, "d")
	sendVim(h, "p")
	h.e.layoutIfNeeded()
	tables := 0
	for _, leaf := range h.e.leaves {
		if leaf.kind == kTable {
			tables++
			if len(leaf.tab.rows) != 4 {
				t.Fatalf("Vjd p created %d table rows, source=%q", len(leaf.tab.rows), h.e.Source())
			}
			for i, want := range []string{"gamma", "alpha", "beta"} {
				cell := leaf.tab.rows[i+1][0]
				if got := h.e.Source()[cell.start:cell.end]; got != want {
					t.Fatalf("pasted row %d = %q, want %q; source=%q", i, got, want, h.e.Source())
				}
			}
		}
	}
	if tables != 1 {
		t.Fatalf("Vjd p left %d tables, want one: %q", tables, h.e.Source())
	}
}

func TestVimVisualTableFullColumnDeleteThenPutKeepsStructure(t *testing.T) {
	const src = "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |"
	h := newHarness(t, src)
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][0].start)
	if !h.e.modalKey(ui.KeyV, ui.Ctrl) {
		t.Fatal("Ctrl+v did not enter table column selection")
	}
	h.frame()
	if s := h.e.tableSelection; s == nil || s.axis != tableCells || s.anchorRow != 1 || s.anchorCol != 0 || s.focusRow != 1 || s.focusCol != 0 {
		t.Fatalf("Ctrl+v did not start at the current cell: %+v", s)
	}
	// Extend from the first body cell through the header and the final body row,
	// producing the complete first column rectangle.
	sendVim(h, "k2j")
	if s := h.e.tableSelection; s == nil || s.axis != tableCells || s.anchorCol != 0 || s.focusCol != 0 || s.anchorRow != 1 || s.focusRow != 2 {
		t.Fatalf("motions did not create a full-height column rectangle: %+v", s)
	}
	sendVim(h, "d")
	sendVim(h, "p")
	h.e.layoutIfNeeded()
	tables := 0
	for _, leaf := range h.e.leaves {
		if leaf.kind == kTable {
			tables++
			if leaf.tab.cols() != 2 || len(leaf.tab.rows) != 3 {
				t.Fatalf("d p lost column structure: cols=%d rows=%d source=%q", leaf.tab.cols(), len(leaf.tab.rows), h.e.Source())
			}
		}
	}
	if tables != 1 {
		t.Fatalf("d p produced %d tables, want one: %q", tables, h.e.Source())
	}
}

func TestVimCtrlVColumnChangeUsesTableMultiInsertPath(t *testing.T) {
	h := newHarness(t, "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	if !h.e.nativeStartTableColumnVisual(table.tab.rows[1][1].start) {
		t.Fatal("table column visual helper rejected the current cell")
	}
	h.e.vimController().SetMode(helix.ModeBlockVisual)
	sendVim(h, "c")
	if h.e.vimController().Mode() != helix.ModeInsert || h.e.modal.blockInsert == nil || h.e.block != nil {
		t.Fatalf("table c did not enter the table-specific multi-insert path: mode=%q blockInsert=%+v block=%+v", h.e.vimController().Mode(), h.e.modal.blockInsert, h.e.block)
	}
	h.typ("x")
	table = documentTestTable(t, h.e)
	for row := range table.tab.rows {
		cell := table.tab.rows[row][1]
		if got := h.e.Source()[cell.start:cell.end]; got != "x" {
			t.Fatalf("table c input was not replicated in row %d, cell=%q source=%q", row, got, h.e.Source())
		}
	}
}

func TestVimCtrlVColumnLeavesTableAtVisibleEdge(t *testing.T) {
	h := newHarness(t, "before\n\n| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n\nafter")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[len(table.tab.rows)-1][1]
	if !h.e.nativeStartTableColumnVisual(cell.start) {
		t.Fatal("table column visual helper rejected the current cell")
	}
	h.e.vimController().SetMode(helix.ModeBlockVisual)
	sendVim(h, "j")
	if h.e.tableSelection != nil || h.e.vimController().Mode() != helix.ModeNormal {
		t.Fatalf("column edge did not exit structural mode cleanly: mode=%q selection=%+v", h.e.vimController().Mode(), h.e.tableSelection)
	}
	if u := h.e.unitAt(h.e.Caret()); u == nil || u.table != nil {
		t.Fatalf("column edge left focus in table: offset=%d unit=%+v", h.e.Caret(), u)
	}
	if _, ok := h.e.caretRect(h.e.selectionFocus()); !ok {
		t.Fatal("column edge lost visible focus")
	}
}

func TestVimTableDeleteAllColumnsRemovesWholeTableAndUndoRestoresShape(t *testing.T) {
	const src = "before\n\n| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |\n\nafter"
	h := newHarness(t, src)
	table := documentTestTable(t, h.e)
	h.e.selectTableAxis(table, tableColumns, 0, table.tab.cols()-1, false)
	if !h.e.applyTableSelection(operatorDelete) {
		t.Fatal("deleting all table columns was rejected")
	}
	if strings.Contains(h.e.Source(), "| name |") || strings.Contains(h.e.Source(), "| --- |") || strings.Contains(h.e.Source(), "| alpha |") {
		t.Fatalf("deleting all columns left table delimiter fragments: %q", h.e.Source())
	}
	if !h.e.Undo() || h.e.Source() != src || h.e.tableSelection == nil || h.e.tableSelection.axis != tableColumns || h.e.tableSelection.firstIndex() != 0 || h.e.tableSelection.lastIndex() != 1 {
		t.Fatalf("undo did not restore the full table and column selection: source=%q selection=%+v", h.e.Source(), h.e.tableSelection)
	}
}

func TestVimCtrlVInTableSelectsCurrentCell(t *testing.T) {
	h := newHarness(t, "| name | value |\n| --- | ---: |\n| alpha | 1 |\n| beta | 2 |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	cell := table.tab.rows[1][1]
	h.caretAt(cell.start)
	h.key(ui.Ctrl, ui.KeyV)
	if h.e.vimController().Mode() != helix.ModeBlockVisual || h.e.tableSelection == nil || h.e.tableSelection.axis != tableCells || h.e.tableSelection.anchorRow != 1 || h.e.tableSelection.anchorCol != 1 || h.e.tableSelection.focusRow != 1 || h.e.tableSelection.focusCol != 1 {
		t.Fatalf("Ctrl+V in cell did not start at the current cell: mode=%q selection=%+v", h.e.vimController().Mode(), h.e.tableSelection)
	}
}

func TestVimCtrlVCellRegionExpandsInTwoDimensions(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| one | two | three |\n| four | five | six |\n| seven | eight | nine |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[1][1].start)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "j")
	if s := h.e.tableSelection; s == nil || s.axis != tableCells || s.anchorRow != 1 || s.focusRow != 2 || s.anchorCol != 1 || s.focusCol != 1 {
		t.Fatalf("j did not extend the cell region to row 2: %+v", s)
	}
	sendVim(h, "l")
	if s := h.e.tableSelection; s == nil || s.axis != tableCells || s.anchorRow != 1 || s.focusRow != 2 || s.anchorCol != 1 || s.focusCol != 2 {
		t.Fatalf("l did not extend the same region to column 2: %+v", s)
	}
	sendVim(h, "k")
	if s := h.e.tableSelection; s == nil || s.anchorRow != 1 || s.focusRow != 1 || s.anchorCol != 1 || s.focusCol != 2 {
		t.Fatalf("k changed the anchor or horizontal extent: %+v", s)
	}
}

func (e *Editor) srcLineTableOffset(off int) int {
	_, row, _, ok := e.tableBoundaryAtOffset(off)
	if !ok {
		return -1
	}
	return row
}

func TestVimVisualHeaderRowExtendsDownAndBack(t *testing.T) {
	h := newHarness(t, "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| attachment | source | creator | license |\n| next | next | next | next |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[0][1].start + 1)
	sendVim(h, "V")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 0 {
		t.Fatalf("V on header did not select the header row: %+v", s)
	}
	sendVim(h, "j")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 || s.anchorIndex() != 0 || s.activeIndex() != 1 {
		t.Fatalf("Vj from header omitted the header row: %+v", s)
	}
	h.shot("header-row-visual-vj")
	sendVim(h, "k")
	if s := h.e.tableSelection; s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 0 {
		t.Fatalf("Vk did not shrink back to the header row: %+v", s)
	}
}

func TestVimCtrlVHeaderCellExtendsIntoBodyAndBack(t *testing.T) {
	h := newHarness(t, "| A | B | C |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |")
	h.e.SetKeymap("vim")
	table := documentTestTable(t, h.e)
	h.caretAt(table.tab.rows[0][1].start)
	h.key(ui.Ctrl, ui.KeyV)
	sendVim(h, "j")
	if s := h.e.tableSelection; s == nil || s.anchorRow != 0 || s.focusRow != 1 || s.axis != tableCells {
		t.Fatalf("Ctrl+Vj from header omitted header cells: %+v", s)
	}
	sendVim(h, "k")
	if s := h.e.tableSelection; s == nil || s.anchorRow != 0 || s.focusRow != 0 {
		t.Fatalf("Ctrl+Vk did not return to header cell: %+v", s)
	}
}

func TestPointerPlacedHeaderCaretSelectsHeaderAndNextRow(t *testing.T) {
	h := newHarness(t, "| Local file | Source page | Creator / source | License |\n| --- | --- | --- | --- |\n| attachment | source | creator | license |\n| next | next | next | next |")
	h.e.SetKeymap("vim")
	h.e.layoutIfNeeded()
	table := documentTestTable(t, h.e)
	x := table.x + (table.geom.colX[1]+table.geom.colX[2])/2
	y := table.y + (table.geom.rowY[0]+table.geom.rowY[1])/2
	row, col, inside := tableCellIndexAt(table, x, y)
	if !inside || row != 0 || col != 1 {
		t.Fatalf("header point mapped to cell (%d,%d), inside=%v", row, col, inside)
	}
	h.tt.Press(ui.Point{X: x, Y: y - h.e.scroll.Y()}, 0)
	h.tt.Release(ui.Point{X: x, Y: y - h.e.scroll.Y()})
	_, row, col = cellAt(table, h.e.Caret())
	if row != 0 || col != 1 {
		t.Fatalf("pointer placed caret in table cell (%d,%d), want header (0,1), offset=%d", row, col, h.e.Caret())
	}
	sendVim(h, "Vj")
	s := h.e.tableSelection
	if s == nil || s.axis != tableRows || s.firstIndex() != 0 || s.lastIndex() != 1 || s.anchorIndex() != 0 || s.activeIndex() != 1 {
		t.Fatalf("pointer-placed header caret omitted header row from Vj: %+v focus=%d", s, h.e.selectionFocus())
	}
}

func TestVimVisualUsesWholeGraphemeEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, src, start, motion, want string
	}{
		{"combining single", "Ae\u0301B", "e\u0301", "", "e\u0301"},
		{"combining left", "Ae\u0301B", "e\u0301", "h", "Ae\u0301"},
		{"combining right", "Ae\u0301B", "e\u0301", "l", "e\u0301B"},
		{"ZWJ emoji single", "a👩‍💻b", "👩‍💻", "", "👩‍💻"},
		{"ZWJ emoji right", "a👩‍💻b", "👩‍💻", "l", "👩‍💻b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			h.e.SetKeymap("vim")
			at := strings.Index(tc.src, tc.start)
			h.e.Select(at, at)
			sendVim(h, "v"+tc.motion)
			if got := h.e.SelectedText(); got != tc.want {
				t.Fatalf("selection = %q, want grapheme-complete %q", got, tc.want)
			}
			r := h.e.SelectionRange()
			if got := h.e.Source()[r.Start:r.End]; got != tc.want {
				t.Fatalf("native range = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestVimVisualDollarExcludesLineBreak(t *testing.T) {
	h := newHarness(t, "abc\nnext")
	h.e.SetKeymap("vim")
	h.e.Select(0, 0)
	sendVim(h, "v$")
	if got := h.e.SelectedText(); got != "abc" {
		t.Fatalf("v$ selected %q, want line text without newline", got)
	}
}

func TestInclusiveSelectionCachesSourceGraphemesPerRevision(t *testing.T) {
	e := New(strings.Repeat("word 👩‍💻 e\u0301 ", 1200), Options{})
	e.setSessionInclusive(true)
	e.setSessionSelection(2, 2)
	for range 100 {
		e.selection()
	}
	if got := e.graphemeCache.BuildCount(); got != 1 {
		t.Fatalf("selection queries segmented source %d times in one revision", got)
	}
	e.begin(stepEdit)
	e.replace(0, 0, "x")
	e.commit(3, 3)
	e.setSessionInclusive(true)
	e.selection()
	if got := e.graphemeCache.BuildCount(); got != 2 {
		t.Fatalf("source revision did not rebuild grapheme index once: builds=%d", got)
	}
}

// TestComposeOnNewLineStaysOnNewLine: Enter at the end of a heading puts the
// caret in an empty paragraph that starts where the heading ends. What the
// input method composes there belongs to that paragraph and only to it: the
// heading must not grow a copy of it while it is being composed.
func TestComposeOnNewLineStaysOnNewLine(t *testing.T) {
	h := newHarness(t, "# 123qweq we")
	h.caretAt(len("# 123qweq we"))
	h.key(0, ui.KeyEnter)
	if l := h.e.leafAt(h.e.Caret()); l == nil || l.kind != kBlank {
		t.Fatalf("Enter at the end of the heading did not open a line: %+v", l)
	}
	h.e.imeClient.SetMarkedText(nil, "q.we", ui.TextInputRange{Start: 4, End: 4})
	h.frame()

	if len(h.e.leaves) != 2 {
		t.Fatalf("leaves = %d, want the heading and the paragraph after it", len(h.e.leaves))
	}
	head, line := h.e.leaves[0], h.e.leaves[1]
	if head.kind != kHeading || line.kind != kBlank {
		t.Fatalf("leaves = %d, %d; want a heading and the line below it", head.kind, line.kind)
	}
	if head.view == nil || line.view == nil {
		t.Fatal("the heading or the new paragraph has no view")
	}
	if got := head.view.disp.text; strings.Contains(got, "q.we") {
		t.Fatalf("the composition shows in the heading: %q", got)
	}
	if got := line.view.disp.text; !strings.Contains(got, "q.we") {
		t.Fatalf("the composition is not in the new paragraph: %q", got)
	}
	n := 0
	for _, l := range h.e.leaves {
		if l.view == nil {
			continue
		}
		for _, p := range l.view.disp.pieces {
			if p.kind == pDeco && p.text == "q.we" {
				n++
			}
		}
	}
	if n != 1 {
		t.Fatalf("the composition is drawn %d times, want once", n)
	}
	h.shot("compose-new-line")

	// The commit goes into the paragraph, after the heading's own line.
	h.e.imeClient.ReplaceText(nil, "q.we")
	h.frame()
	h.want("# 123qweq we\nq.we")
	h.shot("compose-new-line-committed")
}

// TestPageKeysScrollExactlyOnePageAndKeepTheCaretVisible pins the page key's
// contract: PageDown and PageUp move the viewport by the page height the
// editor computes, in one step, and leave the caret inside the new viewport.
// A caret reveal used to run after the page scroll and pull the view back to
// the caret's top margin, landing the first PageDown a page short.
func TestPageKeysScrollExactlyOnePageAndKeepTheCaretVisible(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&src, "Page line %03d: the quick brown fox jumps over the lazy dog.\n", i)
	}
	h := newHarness(t, src.String())
	if err := h.tt.Focus("文档"); err != nil {
		t.Fatalf("the editor did not take the focus: %v", err)
	}
	h.frame()
	h.e.scroll.ScrollTo(h.e.scroll.X(), 0)
	h.e.wantReveal = false
	h.frame()
	h.e.layoutIfNeeded()
	page := max(h.e.viewH-h.e.lk.size*3, h.e.lk.size*3)
	if page <= 0 || h.e.docH <= h.e.viewH+2*page {
		t.Fatalf("the fixture does not scroll far enough: viewH=%v docH=%v page=%v", h.e.viewH, h.e.docH, page)
	}
	visible := func(what string) {
		t.Helper()
		r, ok := h.e.caretRect(h.e.Caret())
		if !ok {
			t.Fatalf("%s: the caret has no rect", what)
		}
		if r.Y < h.e.scroll.Y() || r.Y+r.H > h.e.scroll.Y()+h.e.viewH {
			t.Fatalf("%s: caret y=%v h=%v is outside the viewport [%v, %v]",
				what, r.Y, r.H, h.e.scroll.Y(), h.e.scroll.Y()+h.e.viewH)
		}
	}
	for i := 1; i <= 4; i++ {
		h.key(0, ui.KeyPageDown)
		if got, want := h.e.scroll.Y(), page*float32(i); got != want {
			t.Fatalf("PageDown %d landed at %v, want %v", i, got, want)
		}
		visible(fmt.Sprintf("PageDown %d", i))
	}
	for i := 4; i >= 1; i-- {
		h.key(0, ui.KeyPageUp)
		if got, want := h.e.scroll.Y(), page*float32(i-1); got != want {
			t.Fatalf("PageUp from page %d landed at %v, want %v", i, got, want)
		}
		visible(fmt.Sprintf("PageUp from page %d", i))
	}
}

// TestShiftPageDownExtendsByOnePage: the same page move with Shift keeps the
// anchor and moves the head, so the selection spans the page it scrolled.
func TestShiftPageDownExtendsByOnePage(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&src, "Page line %03d: the quick brown fox jumps over the lazy dog.\n", i)
	}
	h := newHarness(t, src.String())
	if err := h.tt.Focus("文档"); err != nil {
		t.Fatalf("the editor did not take the focus: %v", err)
	}
	h.frame()
	h.e.scroll.ScrollTo(h.e.scroll.X(), 0)
	h.e.wantReveal = false
	h.frame()
	anchor, head := h.e.Selection().Anchor, h.e.Selection().Head
	h.key(ui.Shift, ui.KeyPageDown)
	sel := h.e.Selection()
	if sel.Anchor != anchor {
		t.Fatalf("Shift+PageDown moved the anchor %d -> %d", anchor, sel.Anchor)
	}
	if sel.Head == head {
		t.Fatal("Shift+PageDown did not move the head")
	}
	if got := h.e.scroll.Y(); got <= 0 {
		t.Fatalf("Shift+PageDown did not page the view: scroll=%v", got)
	}
}
