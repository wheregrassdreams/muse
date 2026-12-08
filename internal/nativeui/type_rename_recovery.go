package nativeui

import (
	"context"
	"strings"
	"time"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	library "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/library"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	migration "github.com/wheregrassdreams/tarn/vault/migration"
)

// typeRenameUndoWindow bounds how long a recovered rename is offered by the
// "撤销重命名" command. The run's in-memory handle died with the crashed
// process, so the journal stands in for it only while the rename is recent
// enough for the user to still mean it; an older journal is completed in the
// files and quietly left unundoable.
const typeRenameUndoWindow = 24 * time.Hour

// typeRenameRecovery is one startup pass over a vault's rename journals. It
// belongs to one vault session and runs off the UI thread; running and done are
// its life cycle, which a frame and a test both observe, and the counts are what
// it resolved.
type typeRenameRecovery struct {
	session *applicationvault.Session
	root    string
	running bool
	done    bool
	// The counts are the journals Recover reported work on, by outcome.
	completed int
	restored  int
	failed    int
}

// startTypeRenameRecovery begins resolving the journals an interrupted rename
// left behind, once the vault index is ready to be refreshed after it. The pass
// is started, never awaited: recovery writes notes, and the frame that started
// it still has to paint.
func (a *App) startTypeRenameRecovery() {
	if a == nil || a.vault == nil || !a.vaultSnapshot.Ready {
		return
	}
	session := a.vault
	if pass := a.typeRenameRecover; pass != nil && pass.session == session {
		return
	}
	root := a.root
	if root == "" {
		root = a.vaultSnapshot.Root
	}
	if root == "" {
		return
	}
	pass := &typeRenameRecovery{session: session, root: root, running: true}
	a.typeRenameRecover = pass
	go a.recoverTypeRenameJournals(pass)
}

// recoverTypeRenameJournals resolves the journals on a worker goroutine. The
// seam is a test's only access to that goroutine: production leaves it nil.
func (a *App) recoverTypeRenameJournals(pass *typeRenameRecovery) {
	if seam := a.typeRenameRecoverSeam; seam != nil {
		seam()
	}
	svc, err := a.typeRenameService(pass.session, pass.root)
	var recovered []applicationvault.TypeRenameRecovery
	if err == nil {
		recovered, err = svc.Recover(context.Background())
	}
	a.onMain(func() { a.finishTypeRenameRecovery(pass, recovered, err) })
}

// finishTypeRenameRecovery reports the pass's one outcome and brings the app up
// to date. Nothing was interrupted is the common case and stays silent; any
// failure is a notice, never a dialog: a broken journal must not hold the app
// closed.
func (a *App) finishTypeRenameRecovery(pass *typeRenameRecovery, recovered []applicationvault.TypeRenameRecovery, err error) {
	if a == nil || a.typeRenameRecover != pass {
		return
	}
	pass.running, pass.done = false, true
	// A vault switch while the pass ran moved the files but took this
	// session's index with it; the next vault's own startup reads them.
	if a.vault != pass.session {
		return
	}
	parts := make([]string, 0, 3)
	var paths []string
	for _, result := range recovered {
		paths = append(paths, result.Files...)
		switch result.Outcome {
		case migration.RecoveryCompleted:
			pass.completed++
		case migration.RecoveryRestored:
			pass.restored++
		default:
			pass.failed++
			parts = append(parts, i18n.TypeRenameRecoveryJournalFailed(result.ID, recoveryReason(result.Err)))
		}
	}
	if err != nil {
		parts = append(parts, i18n.TypeRenameRecoveryFailed(err.Error()))
	}
	if len(recovered) == 0 && err == nil {
		return
	}

	// The notes changed underneath the open panes: reload them through the
	// same external-change path a rename's own finish uses, then rebuild the
	// library so the sidebar and the open notes agree.
	if len(paths) > 0 {
		a.refreshAfterTypeRename(pass.session, paths)
	} else if len(recovered) > 0 {
		// A journal whose file list could not be read still changed the disk;
		// rebuild the whole index rather than trust a partial path list.
		_ = pass.session.Refresh()
		a.refreshLibrary()
	}
	for _, result := range recovered {
		if moveErr := a.finishRecoveredTypeDisplay(result); moveErr != nil {
			parts = append(parts, i18n.TypeRenameEverywhereRegistryFailed(moveErr.Error()))
		}
	}
	if text := typeRenameRecoveryText(pass.completed, pass.restored); text != "" {
		parts = append([]string{text}, parts...)
	}
	if len(parts) > 0 {
		a.notice(strings.Join(parts, " "))
	}
	a.invalidate()
}

// finishRecoveredTypeDisplay completes what the interrupted process never got
// to. A completed recovery moved the notes, so display entries still keyed by
// the old collection ID belong to the new one; the journal's symbol and new
// name are the record of both IDs. A restored recovery put the notes back and
// leaves the registry alone.
func (a *App) finishRecoveredTypeDisplay(result applicationvault.TypeRenameRecovery) error {
	if a == nil || result.Outcome != migration.RecoveryCompleted || result.Symbol.Kind != migration.Type {
		return nil
	}
	oldID := library.TypeCollectionID(result.Symbol.Name)
	newID := library.TypeCollectionID(result.NewName)
	if oldID == "" || newID == "" || oldID == newID {
		return nil
	}
	var moveErr error
	moved := false
	if a.typeDisplay != nil {
		pending := a.typeDisplay.iconID(oldID) != "" || a.typeDisplay.label(oldID) != ""
		moveErr = a.typeDisplay.migrateType(oldID, newID)
		// A failed move left the pair under the old ID on purpose, so undo
		// must not try to move it back later.
		moved = pending && moveErr == nil
	}
	if time.Since(result.CreatedAt) <= typeRenameUndoWindow {
		a.typeRenameUndo = &lastTypeRename{
			id: result.ID, oldCollectionID: oldID, newCollectionID: newID,
			oldValue: result.Symbol.Name, newValue: result.NewName,
			registryMoved: moved,
		}
	}
	return moveErr
}

// typeRenameRecoveryText is the one notice a pass with work shows.
func typeRenameRecoveryText(completed, restored int) string {
	switch {
	case completed > 0 && restored > 0:
		return i18n.TypeRenameRecoveryMixed(completed, restored)
	case completed > 0:
		return i18n.TypeRenameRecoveryCompleted(completed)
	case restored > 0:
		return i18n.TypeRenameRecoveryRolledBack(restored)
	default:
		return ""
	}
}

// recoveryReason names why a journal could not be resolved. The journal is the
// only handle the user has, so an unnamed failure is not useful.
func recoveryReason(err error) string {
	if err == nil {
		return "—"
	}
	return err.Error()
}
