package text_test

import (
	"math/rand"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/editor/core/text"
	"github.com/wheregrassdreams/tarn/editor/core/text/commands"
	"github.com/wheregrassdreams/tarn/editor/core/text/keymap"
	"github.com/wheregrassdreams/tarn/editor/core/text/vim"
)

func TestBufferGapEditsAndUTF8Offsets(t *testing.T) {
	b := text.MustBuffer("甲乙丙")
	removed, err := b.Replace(text.Range{From: 3, To: 6}, "🦊")
	if err != nil {
		t.Fatal(err)
	}
	got := b.String()
	if removed != "乙" || got != "甲🦊丙" {
		t.Fatalf("removed=%q text=%q", removed, got)
	}
	if _, err := b.Replace(text.Range{From: 2, To: 2}, "x"); err == nil {
		t.Fatal("expected a UTF-8 boundary error")
	}
}

func TestResetSourceReplacesBaselineAndInvalidatesOldTransactions(t *testing.T) {
	s := text.MustSession("old")
	tx := s.Transaction()
	tx.Replace(text.Range{From: 0, To: 3}, "edit")
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	preReset := s.Transaction()
	beforeReset := s.Snapshot().Revision()
	state, err := s.ResetSource("new source")
	if err != nil {
		t.Fatal(err)
	}
	if state.Text() != "new source" || state.Selection() != text.Cursor(0) || state.Revision() != beforeReset+1 {
		t.Fatalf("reset state=%q selection=%+v revision=%d", state.Text(), state.Selection(), state.Revision())
	}
	if s.CanUndo() || s.CanRedo() {
		t.Fatal("reset retained old history")
	}
	if _, err := s.Apply(preReset); err == nil {
		t.Fatal("transaction from before source reset was accepted")
	}
}

func TestSystemPatchFoldsIntoPreviousHistoryAndReturnsMapping(t *testing.T) {
	s := text.MustSession("a")
	tx := s.Transaction()
	tx.Replace(text.Range{From: 1, To: 1}, "b")
	tx.SetSelection(text.Cursor(2))
	tx.Group, tx.Origin = "typing", "user"
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	result, err := s.ApplySystemPatch(text.SystemPatch{
		Edits:  []text.Edit{{Range: text.Range{From: 0, To: 1}, Insert: "A"}},
		Policy: text.SystemPatchFoldIntoPrevious,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.State.Text() != "Ab" || result.Mapping.Map(1, text.AssocAfter) != 1 {
		t.Fatalf("patch result text=%q map=%d", result.State.Text(), result.Mapping.Map(1, text.AssocAfter))
	}
	if state, ok := s.Undo(); !ok || state.Text() != "a" {
		t.Fatalf("undo did not undo user input and folded correction: ok=%v text=%q", ok, state.Text())
	}
	if state, ok := s.Redo(); !ok || state.Text() != "Ab" {
		t.Fatalf("redo did not reapply correction: ok=%v text=%q", ok, state.Text())
	}
}

func TestSystemPatchCanResetUndoBaseline(t *testing.T) {
	s := text.MustSession("a")
	tx := s.Transaction()
	tx.Replace(text.Range{From: 1, To: 1}, "b")
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplySystemPatch(text.SystemPatch{
		Edits:  []text.Edit{{Range: text.Range{From: 0, To: 1}, Insert: "A"}},
		Policy: text.SystemPatchResetBaseline,
	}); err != nil {
		t.Fatal(err)
	}
	if s.CanUndo() || s.CanRedo() {
		t.Fatal("reset baseline retained undo history")
	}
}

func TestTypingHistoryTreatsWhitespaceLikeOtherTextAndRespectsExplicitBoundaries(t *testing.T) {
	s := text.MustSession("")
	applyInsert := func(pos text.Offset, value string, at time.Time) {
		t.Helper()
		tx := s.Transaction()
		tx.Replace(text.Range{From: pos, To: pos}, value)
		tx.SetSelection(text.Cursor(pos + text.Offset(len(value))))
		tx.Group, tx.Origin, tx.Timestamp = "typing", "user", at
		if _, err := s.Apply(tx); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Unix(100, 0)
	applyInsert(0, "a", start)
	applyInsert(1, " ", start.Add(time.Millisecond))
	s.CloseHistoryGroup()
	applyInsert(2, "b", start.Add(2*time.Millisecond))
	if state, ok := s.Undo(); !ok || state.Text() != "a " {
		t.Fatalf("explicit boundary did not split typing group: ok=%v text=%q", ok, state.Text())
	}
	if state, ok := s.Undo(); !ok || state.Text() != "" {
		t.Fatalf("space was handled differently from other text: ok=%v text=%q", ok, state.Text())
	}

	s = text.MustSession("")
	applyInsert = func(pos text.Offset, value string, at time.Time) {
		t.Helper()
		tx := s.Transaction()
		tx.Replace(text.Range{From: pos, To: pos}, value)
		tx.SetSelection(text.Cursor(pos + text.Offset(len(value))))
		tx.Group, tx.Origin, tx.Timestamp = "typing", "user", at
		if _, err := s.Apply(tx); err != nil {
			t.Fatal(err)
		}
	}
	applyInsert(0, "a", start)
	applyInsert(1, "b", start.Add(3*time.Second))
	if state, ok := s.Undo(); !ok || state.Text() != "a" {
		t.Fatalf("typing outside time window merged: ok=%v text=%q", ok, state.Text())
	}
}

func TestDeletionHistoryCoalescesByDirectionAndOrigin(t *testing.T) {
	s := text.MustSession("abcd")
	if err := s.SetSelection(text.Cursor(4)); err != nil {
		t.Fatal(err)
	}
	for _, r := range []text.Range{{From: 3, To: 4}, {From: 2, To: 3}} {
		tx := s.Transaction()
		tx.Replace(r, "")
		tx.SetSelection(text.Cursor(r.From))
		tx.Origin = "user"
		if _, err := s.Apply(tx); err != nil {
			t.Fatal(err)
		}
	}
	if state, ok := s.Undo(); !ok || state.Text() != "abcd" {
		t.Fatalf("backspace sequence did not coalesce: ok=%v text=%q", ok, state.Text())
	}

	s = text.MustSession("abcd")
	if err := s.SetSelection(text.Cursor(0)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		tx := s.Transaction()
		tx.Replace(text.Range{From: 0, To: 1}, "")
		tx.SetSelection(text.Cursor(0))
		tx.Origin = "remote"
		if _, err := s.Apply(tx); err != nil {
			t.Fatal(err)
		}
	}
	// A user-origin operation must never be merged into the remote history.
	tx := s.Transaction()
	tx.Replace(text.Range{From: 0, To: 1}, "")
	tx.SetSelection(text.Cursor(0))
	tx.Origin = "user"
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	if state, ok := s.Undo(); !ok || state.Text() != "cd" {
		t.Fatalf("origin boundary ignored: ok=%v text=%q", ok, state.Text())
	}
	if state, ok := s.Undo(); !ok || state.Text() != "abcd" {
		t.Fatalf("remote delete sequence did not coalesce: ok=%v text=%q", ok, state.Text())
	}
}

type testDomainHistory struct{ value int }

func (d *testDomainHistory) CaptureHistory() int      { return d.value }
func (d *testDomainHistory) RestoreHistory(value int) { d.value = value }

func TestTypedHistoryParticipantAndMetadataOverrides(t *testing.T) {
	s := text.MustSession("x")
	domain := &testDomainHistory{value: 1}
	unbind, err := text.BindHistoryParticipant[int](s, "table", domain)
	if err != nil {
		t.Fatal(err)
	}
	defer unbind()
	state := s.Snapshot()
	tx := state.Transaction()
	tx.Replace(text.Range{From: 1, To: 1}, "y")
	tx.HistoryBefore = text.HistoryMetadata{}
	if err := text.SetHistoryValue(&tx.HistoryBefore, "table", 0); err != nil {
		t.Fatal(err)
	}
	domain.value = 2
	if err := text.SetHistoryValue(&tx.HistoryAfter, "table", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Undo(); !ok || domain.value != 0 {
		t.Fatalf("undo participant state=%d ok=%v", domain.value, ok)
	}
	if _, ok := s.Redo(); !ok || domain.value != 2 {
		t.Fatalf("redo participant state=%d ok=%v", domain.value, ok)
	}
}

func TestUpdateLastHistoryParticipantAfterDomainCommit(t *testing.T) {
	s := text.MustSession("x")
	domain := &testDomainHistory{}
	unbind, err := text.BindHistoryParticipant[int](s, "paragraph", domain)
	if err != nil {
		t.Fatal(err)
	}
	defer unbind()
	tx := s.Transaction()
	tx.Replace(text.Range{From: 1, To: 1}, "y")
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	domain.value = 7
	if err := text.UpdateLastHistoryValue(s, "paragraph", 7); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Undo(); !ok || domain.value != 0 {
		t.Fatalf("undo participant state=%d ok=%v", domain.value, ok)
	}
	if _, ok := s.Redo(); !ok || domain.value != 7 {
		t.Fatalf("redo participant state=%d ok=%v", domain.value, ok)
	}
}

func TestMergePreviousForcesDomainOperationIntoSameUndoStep(t *testing.T) {
	s := text.MustSession("")
	first := s.Transaction()
	first.Replace(text.Range{From: 0, To: 0}, "a")
	if _, err := s.Apply(first); err != nil {
		t.Fatal(err)
	}
	domain := s.Transaction()
	domain.Replace(text.Range{From: 1, To: 1}, "()")
	domain.MergePrevious = true
	if _, err := s.Apply(domain); err != nil {
		t.Fatal(err)
	}
	if state, ok := s.Undo(); !ok || state.Text() != "" {
		t.Fatalf("domain operation was not merged: ok=%v text=%q", ok, state.Text())
	}
}

func TestBufferRandomEditsMatchStringModel(t *testing.T) {
	rng := rand.New(rand.NewSource(41))
	model := "开头"
	b := text.MustBuffer(model)
	insertions := []string{"", "x", "中", "🐈", "\n"}
	for step := 0; step < 1500; step++ {
		bounds := runeBoundaries(model)
		a, z := rng.Intn(len(bounds)), rng.Intn(len(bounds))
		if a > z {
			a, z = z, a
		}
		r := text.Range{From: bounds[a], To: bounds[z]}
		insert := insertions[rng.Intn(len(insertions))]
		removed, err := b.Replace(r, insert)
		if err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
		wantRemoved := model[int(r.From):int(r.To)]
		model = model[:int(r.From)] + insert + model[int(r.To):]
		if removed != wantRemoved || b.String() != model {
			t.Fatalf("step %d: removed=%q want=%q buffer=%q model=%q", step, removed, wantRemoved, b.String(), model)
		}
	}
}

func runeBoundaries(s string) []text.Offset {
	result := []text.Offset{0}
	for i := range s {
		if i > 0 {
			result = append(result, text.Offset(i))
		}
	}
	if result[len(result)-1] != text.Offset(len(s)) {
		result = append(result, text.Offset(len(s)))
	}
	return result
}

func TestTransactionMapsSelectionAndUndoRedo(t *testing.T) {
	s := text.MustSession("abcdef")
	if err := s.SetSelection(text.NewSelection(2, 4)); err != nil {
		t.Fatal(err)
	}
	tx := s.Transaction()
	tx.Replace(text.Range{From: 4, To: 5}, "")
	tx.Replace(text.Range{From: 1, To: 2}, "XYZ")
	result, err := s.Apply(tx)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := result.State.Text(), "aXYZcdf"; got != want {
		t.Fatalf("text=%q want %q", got, want)
	}
	if got := result.Mapping.Map(3, text.AssocAfter); got != 5 {
		t.Fatalf("mapped offset=%d want 5", got)
	}
	if got := result.State.Selection(); got != (text.Selection{Anchor: 1, Head: 6}) {
		t.Fatalf("selection=%+v", got)
	}
	if state, ok := s.Undo(); !ok || state.Text() != "abcdef" || state.Selection() != (text.Selection{Anchor: 2, Head: 4}) {
		t.Fatalf("undo: ok=%v state=%+v text=%q", ok, state.Selection(), state.Text())
	}
	if state, ok := s.Redo(); !ok || state.Text() != "aXYZcdf" {
		t.Fatalf("redo: ok=%v text=%q", ok, state.Text())
	}
}

func TestMappingKeepsCaretCollapsedAndComposes(t *testing.T) {
	s := text.MustSession("abcd")
	tx := s.Transaction()
	tx.Replace(text.Range{From: 2, To: 2}, "XY")
	result, err := s.Apply(tx)
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Mapping.MapSelection(text.Cursor(2)); got != (text.Selection{Anchor: 4, Head: 4}) {
		t.Fatalf("insert split caret into selection: %+v", got)
	}
	next := text.Mapping{}
	if got := result.Mapping.Append(next).Map(3, text.AssocAfter); got != 5 {
		t.Fatalf("identity append changed mapping: %d", got)
	}
}

func TestTransactionRejectsStaleAndInvalidSelectionAtomically(t *testing.T) {
	s := text.MustSession("abc")
	tx := s.Transaction()
	tx.Replace(text.Range{From: 1, To: 2}, "long")
	tx.SetSelection(text.Cursor(99))
	if _, err := s.Apply(tx); err == nil {
		t.Fatal("expected invalid post-edit selection")
	}
	if got := s.Snapshot().Text(); got != "abc" {
		t.Fatalf("failed transaction mutated text: %q", got)
	}
	tx = s.Transaction()
	tx.Replace(text.Range{From: 0, To: 0}, "x")
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(tx); err == nil {
		t.Fatal("expected stale revision error")
	}
}

func TestTransactionCannotBeAppliedToAnotherSession(t *testing.T) {
	one := text.MustSession("abc")
	two := text.MustSession("abc")
	tx := one.Transaction()
	tx.Replace(text.Range{From: 1, To: 2}, "X")
	if _, err := two.Apply(tx); err == nil {
		t.Fatal("transaction from another session was accepted")
	}
	if got := two.Snapshot().Text(); got != "abc" {
		t.Fatalf("foreign transaction changed target session: %q", got)
	}
}

func TestHistoryGroupsTypingAndClosesAfterCaretMove(t *testing.T) {
	s := text.MustSession("")
	for _, ch := range []string{"a", "b"} {
		state := s.Snapshot()
		tx := state.Transaction()
		tx.Replace(text.Range{From: state.Selection().Head, To: state.Selection().Head}, ch)
		tx.SetSelection(text.Cursor(text.Offset(state.Len() + len(ch))))
		tx.Group = "typing"
		if _, err := s.Apply(tx); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := s.Undo(); !ok || s.Snapshot().Text() != "" {
		t.Fatal("adjacent typing should undo as one group")
	}
	if _, ok := s.Redo(); !ok || s.Snapshot().Text() != "ab" {
		t.Fatal("redo did not restore grouped typing")
	}
	if err := s.SetSelection(text.Cursor(1)); err != nil {
		t.Fatal(err)
	}
	state := s.Snapshot()
	tx := state.Transaction()
	tx.Replace(text.Range{From: 1, To: 1}, "X")
	tx.SetSelection(text.Cursor(2))
	tx.Group = "typing"
	if _, err := s.Apply(tx); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Undo(); !ok || got.Text() != "ab" {
		t.Fatalf("move should close typing group: ok=%v text=%q", ok, got.Text())
	}
}

func TestStandardCommandsAndKeymapAreConsumerNeutral(t *testing.T) {
	s := text.MustSession("猫")
	if err := s.SetSelection(text.Cursor(3)); err != nil {
		t.Fatal(err)
	}
	registry := text.NewCommands()
	if err := commands.RegisterStandard(registry); err != nil {
		t.Fatal(err)
	}
	bindings := keymap.New()
	bindings.Bind(keymap.Stroke{Key: "Backspace"}, text.Intent{Name: commands.Backspace})
	if handled, err := text.Dispatch(bindings, registry, s, text.KeyEvent{Key: "Backspace"}); !handled || err != nil {
		t.Fatalf("dispatch: handled=%v err=%v", handled, err)
	}
	if got := s.Snapshot().Text(); got != "" {
		t.Fatalf("backspace text=%q", got)
	}
}

func TestStandardBackspaceDeletesWholeGrapheme(t *testing.T) {
	s := text.MustSession("a\u0301b")
	if err := s.SetSelection(text.Cursor(3)); err != nil {
		t.Fatal(err)
	}
	registry := text.NewCommands()
	if err := commands.RegisterStandard(registry); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Execute(s, text.Intent{Name: commands.Backspace}); err != nil {
		t.Fatal(err)
	}
	if got := s.Snapshot().Text(); got != "b" {
		t.Fatalf("Backspace left a combining fragment: %q", got)
	}
}

func TestSelectionMustStayOnGraphemeBoundaries(t *testing.T) {
	s := text.MustSession("a\u0301b")
	if err := s.SetSelection(text.Cursor(1)); err == nil {
		t.Fatal("accepted caret inside a combining grapheme")
	}
	view := s.Snapshot().View()
	if got := view.NormalizeGraphemeOffset(1); got != 0 {
		t.Fatalf("nearest boundary=%d want preceding 0", got)
	}
	if got := view.NormalizeGraphemeOffset(2); got != 3 {
		t.Fatalf("nearest boundary=%d want following 3", got)
	}
	if err := s.SetSelection(view.NormalizeSelection(text.NewSelection(1, 2))); err != nil {
		t.Fatalf("normalized selection rejected: %v", err)
	}
}

func TestInsertBeforeCombiningSuffixKeepsCaretAfterCluster(t *testing.T) {
	s := text.MustSession("\u0301b")
	commands := text.NewCommands()
	if err := commands.Register(text.CommandFunc{ID: "insert", Do: func(session *text.Session, in text.Intent) error {
		state := session.Snapshot()
		tx := state.Transaction()
		tx.Replace(text.Range{From: 0, To: 0}, in.Text)
		_, err := session.Apply(tx)
		return err
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := commands.Execute(s, text.Intent{Name: "insert", Text: "a"}); err != nil {
		t.Fatal(err)
	}
	state := s.Snapshot()
	if got := state.Text(); got != "a\u0301b" {
		t.Fatalf("text=%q", got)
	}
	if got := state.Selection(); got != text.Cursor(3) {
		t.Fatalf("caret=%+v want 3 after combined cluster", got)
	}
}

func TestVimIsAnExtensibleModalKeymap(t *testing.T) {
	s := text.MustSession("ab")
	if err := s.SetSelection(text.Cursor(0)); err != nil {
		t.Fatal(err)
	}
	registry := text.NewCommands()
	if err := vim.RegisterCommands(registry); err != nil {
		t.Fatal(err)
	}
	v := vim.New()
	if handled, err := text.Dispatch(v, registry, s, text.KeyEvent{Text: "a"}); !handled || err != nil {
		t.Fatalf("append dispatch: handled=%v err=%v", handled, err)
	}
	if v.Mode() != "insert" {
		t.Fatalf("mode=%q", v.Mode())
	}
	if handled, err := text.Dispatch(v, registry, s, text.KeyEvent{Text: "!"}); !handled || err != nil {
		t.Fatalf("insert dispatch: handled=%v err=%v", handled, err)
	}
	if got := s.Snapshot().Text(); got != "a!b" {
		t.Fatalf("vim text=%q", got)
	}
	if _, ok := v.Handle(text.KeyEvent{Key: "Escape"}, s.Snapshot()); !ok || v.Mode() != "normal" {
		t.Fatalf("escape did not return to normal mode: %q", v.Mode())
	}
	if err := v.Register(vim.Normal, "Q", func(text.KeyEvent, text.State) (text.Intent, bool) {
		return text.Intent{Name: "custom.quit"}, true
	}); err != nil {
		t.Fatal(err)
	}
	if intent, ok := v.Handle(text.KeyEvent{Text: "Q"}, s.Snapshot()); !ok || intent.Name != "custom.quit" {
		t.Fatalf("custom vim binding=%+v handled=%v", intent, ok)
	}
}
