package dialogs

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
)

func TestRecoveryAndHistoryDialogsEmitTypedRestoreActions(t *testing.T) {
	handle := NewDocumentDialogHandle()
	handle.OpenRecovery([]document.Draft{{Key: "draft-key"}})
	var actions []DocumentDialogAction
	tester := ui.NewTester(func() {
		RenderDocumentDialog(handle, func(action DocumentDialogAction) { actions = append(actions, action) })
	}, 800, 600)
	tester.Frame()
	if err := tester.Click("draft-key"); err != nil {
		t.Fatal(err)
	}
	if len(actions) == 0 || actions[len(actions)-1] != (DocumentDialogAction{Kind: RestoreDraft, Key: "draft-key"}) {
		t.Fatalf("recovery action = %+v", actions)
	}

	handle.Apply(DocumentDialogAction{Kind: CloseRecovery})
	handle.OpenHistory("note.md", []document.HistoryEntry{{ID: "entry", Revision: "1234567890", CreatedAt: time.Now()}})
	actions = nil
	tester.Frame()
	if err := tester.Click(i18n.DocumentHistoryVersionLabel(handle.HistoryEntries()[0].CreatedAt.Local(), "12345678")); err != nil {
		t.Fatal(err)
	}
	if len(actions) == 0 || actions[len(actions)-1] != (DocumentDialogAction{Kind: RestoreHistory, ID: "entry"}) {
		t.Fatalf("history action = %+v", actions)
	}
}

func TestConflictDialogEmitsMergeAction(t *testing.T) {
	handle := NewDocumentDialogHandle()
	handle.Apply(DocumentDialogAction{Kind: OpenConflict})
	var actions []DocumentDialogAction
	tester := ui.NewTester(func() {
		RenderDocumentDialog(handle, func(action DocumentDialogAction) { actions = append(actions, action) })
	}, 800, 600)
	tester.Frame()
	if err := tester.Click(i18n.CommonTryMerge()); err != nil {
		t.Fatal(err)
	}
	if len(actions) == 0 || actions[len(actions)-1] != (DocumentDialogAction{Kind: TryMerge}) {
		t.Fatalf("conflict action = %+v", actions)
	}
}

func TestHandleExposesOnlyDetachedWorkflowSnapshot(t *testing.T) {
	handle := NewDocumentDialogHandle()
	handle.OpenHistory("note.md", []document.HistoryEntry{{ID: "entry", Revision: "revision"}})
	if got := handle.Snapshot(); got.HistoryPath != "note.md" || !handle.ModalOpen() || handle.IsConflictOpen() {
		t.Fatalf("snapshot = %+v", got)
	}

	entries := handle.HistoryEntries()
	entries[0].ID = "mutated"
	if got := handle.HistoryEntries()[0].ID; got != "entry" {
		t.Fatalf("history entries were not copied: ID = %q", got)
	}

	handle.Close()
	if handle.ModalOpen() || handle.HistoryPath() != "" || len(handle.HistoryEntries()) != 0 {
		t.Fatalf("handle did not close and release dialog data: %+v", handle.Snapshot())
	}
}

func TestOpeningOneDocumentDialogDismissesTheOther(t *testing.T) {
	handle := NewDocumentDialogHandle()
	handle.Apply(DocumentDialogAction{Kind: OpenConflict})
	if !handle.IsConflictOpen() {
		t.Fatal("conflict did not open")
	}

	handle.OpenRecovery([]document.Draft{{Key: "draft-key"}})
	if handle.IsConflictOpen() || !handle.ModalOpen() {
		t.Fatalf("recovery did not replace the conflict: conflict=%v modal=%v", handle.IsConflictOpen(), handle.ModalOpen())
	}

	handle.OpenHistory("note.md", []document.HistoryEntry{{ID: "entry", Revision: "revision"}})
	if !handle.ModalOpen() || handle.IsConflictOpen() {
		t.Fatal("history did not replace the recovery")
	}

	// A close for the dialog that was already replaced is stale: it must not
	// dismiss the dialog that took its place.
	handle.Apply(DocumentDialogAction{Kind: CloseConflict})
	handle.Apply(DocumentDialogAction{Kind: CloseRecovery})
	if !handle.ModalOpen() {
		t.Fatal("a stale close dismissed the open history dialog")
	}

	handle.Apply(DocumentDialogAction{Kind: OpenConflict})
	if !handle.IsConflictOpen() || handle.HistoryPath() == "" {
		t.Fatalf("conflict did not replace history: conflict=%v path=%q", handle.IsConflictOpen(), handle.HistoryPath())
	}

	handle.OpenCoreMigration()
	if !handle.IsCoreMigrationOpen() || handle.IsConflictOpen() {
		t.Fatal("migration did not replace the conflict")
	}

	handle.OpenHistory("note.md", nil)
	if handle.IsCoreMigrationOpen() || !handle.ModalOpen() {
		t.Fatal("history did not replace the migration")
	}
}
