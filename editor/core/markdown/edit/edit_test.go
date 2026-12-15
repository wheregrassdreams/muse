package edit

import (
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

func apply(t *testing.T, session *text.Session, snapshot *Snapshot, plan Plan) string {
	t.Helper()
	tx, err := snapshot.Transaction(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Apply(tx); err != nil {
		t.Fatal(err)
	}
	return session.Snapshot().Text()
}

func TestSplitAndJoinParagraphUseSessionTransaction(t *testing.T) {
	session := text.MustSession("> hello world\r\n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.SplitParagraph(8)
	if !ok {
		t.Fatal("SplitParagraph rejected caret")
	}
	if got := apply(t, session, snapshot, plan); got != "> hello \r\n> world\r\n" {
		t.Fatalf("split = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.JoinWithPrevious(11, "")
	if !ok {
		t.Fatal("JoinWithPrevious rejected line start")
	}
	if got := apply(t, session, snapshot, plan); got != "> hello world\r\n" {
		t.Fatalf("join = %q", got)
	}
}

func TestInlineWrapTogglePreservesSelectionDirection(t *testing.T) {
	session := text.MustSession("alpha beta")
	snapshot := Parse(session.Snapshot())
	selection := text.NewSelection(10, 6)
	plan, ok := snapshot.WrapInline(selection, "**", "**")
	if !ok {
		t.Fatal("WrapInline rejected selection")
	}
	if got := apply(t, session, snapshot, plan); got != "alpha **beta**" {
		t.Fatalf("wrapped = %q", got)
	}
	if got := session.Snapshot().Selection(); got != (text.NewSelection(12, 8)) {
		t.Fatalf("reverse selection = %+v", got)
	}
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.ToggleInline(session.Snapshot().Selection(), "**", "**")
	if !ok {
		t.Fatal("ToggleInline rejected wrapped selection")
	}
	if got := apply(t, session, snapshot, plan); got != "alpha beta" {
		t.Fatalf("unwrapped = %q", got)
	}
}

func TestInlineParserFindsAndTogglesNestedCommonMarkFormat(t *testing.T) {
	session := text.MustSession("before ***bold*** after")
	snapshot := Parse(session.Snapshot())
	selection := text.NewSelection(10, 14)
	span, ok := snapshot.InlineAt(selection, FormatStrong)
	if !ok || snapshot.Source()[span.Opening.From:span.Opening.To] != "**" || snapshot.Source()[span.Closing.From:span.Closing.To] != "**" {
		t.Fatalf("strong inline span = %+v, ok=%v", span, ok)
	}
	plan, ok := snapshot.ToggleFormat(selection, FormatStrong)
	if !ok {
		t.Fatal("ToggleFormat rejected parsed strong span")
	}
	if got := apply(t, session, snapshot, plan); got != "before *bold* after" {
		t.Fatalf("strong toggle = %q", got)
	}
}

func TestListContinuationTaskExitIndentAndLift(t *testing.T) {
	session := text.MustSession("- [x] done\n- next\n")
	snapshot := Parse(session.Snapshot())
	item, ok := snapshot.ListItemAt(6)
	if !ok || !item.Task || !item.Checked {
		t.Fatalf("task item = %+v, ok=%v", item, ok)
	}
	plan, ok := snapshot.ContinueList(10)
	if !ok {
		t.Fatal("ContinueList rejected item")
	}
	if got := apply(t, session, snapshot, plan); !strings.Contains(got, "\n- [ ] ") {
		t.Fatalf("task continuation = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	continuationAt := text.Offset(strings.Index(session.Snapshot().Text(), "- [ ]") + len("- [ ] "))
	plan, ok = snapshot.IndentList(continuationAt)
	if !ok {
		t.Fatal("IndentList rejected item")
	}
	if got := apply(t, session, snapshot, plan); !strings.Contains(got, "  - [ ] ") {
		t.Fatalf("indented list = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	continuationAt = text.Offset(strings.Index(session.Snapshot().Text(), "- [ ]") + len("- [ ] "))
	plan, ok = snapshot.LiftList(continuationAt)
	if !ok {
		t.Fatal("LiftList rejected indented item")
	}
	if got := apply(t, session, snapshot, plan); !strings.Contains(got, "\n- [ ] ") {
		t.Fatalf("lifted list = %q", got)
	}
}

func TestSplitParagraphInListUsesContinuationIndent(t *testing.T) {
	session := text.MustSession("- first item\n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.SplitParagraph(7)
	if !ok {
		t.Fatal("SplitParagraph rejected list caret")
	}
	if got := apply(t, session, snapshot, plan); got != "- first\n  item\n" {
		t.Fatalf("list split = %q", got)
	}
}

func TestListIndentAndExitCoverMultilineAndEmptyItems(t *testing.T) {
	session := text.MustSession("- first\n  continuation\n- \n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.IndentList(4)
	if !ok {
		t.Fatal("IndentList rejected multiline item")
	}
	if got := apply(t, session, snapshot, plan); got != "  - first\n    continuation\n- \n" {
		t.Fatalf("multiline indent = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	emptyAt := text.Offset(strings.LastIndex(session.Snapshot().Text(), "- ") + 2)
	plan, ok = snapshot.ContinueList(emptyAt)
	if !ok {
		t.Fatal("empty list item did not plan an exit")
	}
	if got := apply(t, session, snapshot, plan); strings.Contains(got, "- \n") {
		t.Fatalf("empty list marker was not removed: %q", got)
	}
}

// TestGFMTableInsertRowAboveHeaderShiftsTheHeaderDown is the table's own
// top boundary: the blank line becomes the header, the old header becomes
// the first data row, and the separator stays directly below the header it
// serves.
func TestGFMTableInsertRowAboveHeaderShiftsTheHeaderDown(t *testing.T) {
	session := text.MustSession("| A | B |\n| --- | ---: |\n| one | two |\n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.InsertTableRowBefore(4, 0, 0)
	if !ok {
		t.Fatal("InsertTableRowBefore(0) rejected the table")
	}
	got := apply(t, session, snapshot, plan)
	if got != "|   |   |\n| --- | ---: |\n| A | B |\n| one | two |\n" {
		t.Fatalf("row above header = %q", got)
	}
	if _, ok := Parse(session.Snapshot()).TableAt(2); !ok {
		t.Fatalf("row-above-header output no longer parses as GFM: %q", got)
	}
}

// TestGFMTableDeleteHeaderPromotesTheFirstDataRow is the header transfer's
// reverse: the header row goes away, the first data row becomes the header,
// and the separator stays directly below the header it now serves.
func TestGFMTableDeleteHeaderPromotesTheFirstDataRow(t *testing.T) {
	session := text.MustSession("| A | B |\n| --- | ---: |\n| one | two |\n| x | y |\n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.DeleteTableRow(4, 0)
	if !ok {
		t.Fatal("DeleteTableRow(0) rejected the table")
	}
	got := apply(t, session, snapshot, plan)
	if got != "| one | two |\n| --- | ---: |\n| x | y |\n" {
		t.Fatalf("deleted header = %q", got)
	}
	if _, ok := Parse(session.Snapshot()).TableAt(2); !ok {
		t.Fatalf("deleted-header output no longer parses as GFM: %q", got)
	}
}

func TestGFMTableRowColumnAndAlignmentPlans(t *testing.T) {
	session := text.MustSession("| A | B |\n| --- | ---: |\n| one | two |\n")
	snapshot := Parse(session.Snapshot())
	if _, ok := snapshot.TableAt(4); !ok {
		t.Fatal("GFM table not recognized")
	}
	plan, ok := snapshot.InsertTableRowBefore(4, 2, 0)
	if !ok {
		t.Fatal("InsertTableRowBefore(2) rejected data row")
	}
	if got := apply(t, session, snapshot, plan); !strings.Contains(got, "| one | two |\n|   |   |\n") {
		t.Fatalf("inserted row = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.AlignTableColumn(4, 0, "center")
	if !ok {
		t.Fatal("AlignTableColumn rejected column")
	}
	if got := apply(t, session, snapshot, plan); !strings.Contains(got, "| :---: | ---: |") {
		t.Fatalf("aligned table = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.InsertTableColumn(4, 1)
	if !ok {
		t.Fatal("InsertTableColumn rejected column")
	}
	got := apply(t, session, snapshot, plan)
	if _, ok := Parse(session.Snapshot()).TableAt(4); !ok {
		t.Fatalf("inserted-column output no longer parses as GFM: %q", got)
	}
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.DeleteTableColumn(4, 1)
	if !ok {
		t.Fatal("DeleteTableColumn rejected column")
	}
	got = apply(t, session, snapshot, plan)
	if _, ok := Parse(session.Snapshot()).TableAt(4); !ok {
		t.Fatalf("deleted-column output no longer parses as GFM: %q", got)
	}
}

func TestTableParsingSkipsEscapedPipes(t *testing.T) {
	session := text.MustSession("| a\\|b | x |\n| --- | --- |\n| one | two |\n")
	snapshot := Parse(session.Snapshot())
	table, ok := snapshot.TableAt(4)
	if !ok || len(table.Lines[0].Cells) != 2 {
		t.Fatalf("escaped/code span pipes changed table columns: %+v, ok=%v", table, ok)
	}
	plan, ok := snapshot.InsertTableColumn(4, 1)
	if !ok {
		t.Fatal("InsertTableColumn rejected parsed table")
	}
	got := apply(t, session, snapshot, plan)
	if !strings.Contains(got, "a\\|b |   | x") {
		t.Fatalf("cell pipe bytes were not preserved: %q", got)
	}
	if _, ok := Parse(session.Snapshot()).TableAt(4); !ok {
		t.Fatalf("table stopped parsing after column insert: %q", got)
	}
}

func TestTableColumnOperationsSupportOptionalOuterPipes(t *testing.T) {
	session := text.MustSession("A | B\n--- | ---\none | two\n")
	snapshot := Parse(session.Snapshot())
	if _, ok := snapshot.TableAt(2); !ok {
		t.Fatal("table without optional outer pipes was not recognized")
	}
	plan, ok := snapshot.InsertTableColumn(2, 1)
	if !ok {
		t.Fatal("InsertTableColumn rejected table without outer pipes")
	}
	got := apply(t, session, snapshot, plan)
	if _, ok := Parse(session.Snapshot()).TableAt(2); !ok {
		t.Fatalf("column insertion invalidated GFM table: %q", got)
	}
}

func TestTableCellEditAndRowMoveUseOneTransaction(t *testing.T) {
	session := text.MustSession("| A | B |\n| --- | --- |\n| one | first |\n| two | second |\n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.ReplaceTableCell(2, 2, 1, "**updated**")
	if !ok {
		t.Fatal("ReplaceTableCell rejected source cell")
	}
	if got := apply(t, session, snapshot, plan); !strings.Contains(got, "| one | **updated** |") {
		t.Fatalf("cell edit = %q", got)
	}
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.MoveTableRow(2, 2, 3)
	if !ok {
		t.Fatal("MoveTableRow rejected data rows")
	}
	got := apply(t, session, snapshot, plan)
	if !strings.Contains(got, "| two | second |\n| one | **updated** |") {
		t.Fatalf("row move = %q", got)
	}
	if _, ok := Parse(session.Snapshot()).TableAt(2); !ok {
		t.Fatalf("row move invalidated GFM table: %q", got)
	}
}

func TestRectangularTableTypingAndColumnBackspace(t *testing.T) {
	session := text.MustSession("| A | B |\n| --- | --- |\n| xx | old |\n| xx | keep |\n")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.FillTableSelection(2, CellRect{FirstRow: 1, LastRow: 2, FirstColumn: 0, LastColumn: 1}, "typed")
	if !ok {
		t.Fatal("FillTableSelection rejected rectangular cells")
	}
	if got := apply(t, session, snapshot, plan); got != "| A | B |\n| --- | --- |\n| typed |  |\n|  |  |\n" {
		t.Fatalf("filled table selection = %q", got)
	}
	session = text.MustSession("| A | B |\n| --- | --- |\n| xx | xxyy |\n| xx | keep |\n")
	snapshot = Parse(session.Snapshot())
	plan, ok = snapshot.BackspaceTableColumn(2, 1, "yy")
	if !ok {
		t.Fatal("BackspaceTableColumn rejected matching suffix")
	}
	if got := apply(t, session, snapshot, plan); got != "| A | B |\n| --- | --- |\n| xx | xx |\n| xx | keep |\n" {
		t.Fatalf("column backspace = %q", got)
	}
}

func TestStalePlanCannotCommitToSession(t *testing.T) {
	session := text.MustSession("first")
	snapshot := Parse(session.Snapshot())
	plan, ok := snapshot.SplitParagraph(2)
	if !ok {
		t.Fatal("SplitParagraph rejected caret")
	}
	current := session.Snapshot()
	change := current.Transaction()
	change.Replace(text.Range{From: 5, To: 5}, "!")
	if _, err := session.Apply(change); err != nil {
		t.Fatal(err)
	}
	tx, err := snapshot.Transaction(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Apply(tx); err == nil {
		t.Fatal("stale markdown plan unexpectedly committed")
	}
	if got := session.Snapshot().Text(); got != "first!" {
		t.Fatalf("stale plan changed text: %q", got)
	}
}

func TestReadOnlySyntaxSnapshotBindsOnlyMatchingSessionState(t *testing.T) {
	state := text.MustSession("**source**").Snapshot()
	snapshot := ParseSource(state.Text())
	if _, err := snapshot.Transaction(Plan{}); err == nil {
		t.Fatal("unbound syntax snapshot created a transaction")
	}
	bound, err := snapshot.Bind(state)
	if err != nil {
		t.Fatal(err)
	}
	plan, ok := bound.ToggleFormat(text.NewSelection(2, 8), FormatStrong)
	if !ok {
		t.Fatal("bound snapshot failed to parse strong span")
	}
	if _, err := bound.Transaction(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := snapshot.Bind(text.MustSession("different").Snapshot()); err == nil {
		t.Fatal("syntax snapshot bound to unrelated source")
	}
}
