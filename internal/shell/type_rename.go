package shell

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wheregrassdreams/tarn/i18n"
	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultmigration "github.com/wheregrassdreams/tarn/vault/migration"
)

// ---- Rename everywhere ----

// typeRenameEverywhere is one "rename this type everywhere" operation: the
// dialog's projection, the vault it was opened on, and the cancellation of a
// run in flight. Every field is read and written on the UI thread; the worker
// reports back through onMain.
type typeRenameEverywhere struct {
	open         bool
	collectionID string
	// oldValue is the authored frontmatter spelling being renamed. The row
	// groups spellings case-insensitively, but only this exact value can be
	// rewritten byte-for-byte.
	oldValue string
	oldLabel string
	newName  string
	checking bool
	// paths are the notes the reference scan found, kept for the dirty-open-
	// note check before applying.
	paths   []string
	count   int
	running bool
	done    int
	total   int
	cancel  context.CancelFunc
	errText string
	result  string
	undoID  string
	session *applicationvault.VaultSession
	root    string
}

// lastTypeRename is what undo needs after a successful run: the journal id,
// the collection IDs whose display entries moved, and whether that move
// happened (a failed registry write must not be undone twice).
type lastTypeRename struct {
	id              string
	oldCollectionID string
	newCollectionID string
	oldValue        string
	newValue        string
	registryMoved   bool
}

// typeRenameService adapts the symbols engine to the vault the dialog was
// opened on. The session and root are captured by the caller so the worker
// never reads mutable App fields.
func (a *App) typeRenameService(session *applicationvault.VaultSession, root string) (*applicationvault.TypeRenameService, error) {
	write := a.renameState.write
	if write == nil {
		write = func(p string, data []byte) error {
			_, err := platform.WriteAtomic(p, ".muse-rename-*.tmp", data, 0o644)
			return err
		}
	}
	return applicationvault.NewTypeRenameService(applicationvault.TypeRenameOptions{
		Root: root, Vault: session, Write: write,
	})
}

// openTypeRenameEverywhere starts the dialog with an asynchronous reference
// count, so opening a large vault does not stall the frame.
func (a *App) openTypeRenameEverywhere(collectionID string) {
	if a == nil || collectionID == "" {
		return
	}
	if a.root == "" || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready {
		a.notice(i18n.VaultOpenFirst())
		return
	}
	a.refreshLibrary()
	collection, ok := a.library.snapshot.Collection(collectionID)
	if !ok || collection.Kind != library.Type {
		return
	}
	st := &typeRenameEverywhere{
		open: true, collectionID: collectionID, oldLabel: a.typeLabel(collection),
		oldValue: a.typeFrontmatterValue(collection), count: -1,
		session: a.workspace.vault, root: a.root,
	}
	a.renameState.everywhere = st
	if st.oldValue == "" {
		// A type named by no note has nothing to rewrite; the dialog still
		// offers the display-only rename.
		st.count = 0
		a.invalidate()
		return
	}
	st.checking = true
	a.invalidate()
	go a.scanTypeRenameReferences(st)
}

// scanTypeRenameReferences asks the engine how many notes carry the type.
func (a *App) scanTypeRenameReferences(st *typeRenameEverywhere) {
	svc, err := a.typeRenameService(st.session, st.root)
	var locations []vaultmigration.Location
	if err == nil {
		locations, err = svc.References(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: st.oldValue})
	}
	a.onMain(func() {
		if a.renameState.everywhere != st {
			return
		}
		st.checking = false
		if err != nil {
			st.errText = typeRenameErrorText(err)
			a.invalidate()
			return
		}
		st.paths = make([]string, 0, len(locations))
		for _, location := range locations {
			st.paths = append(st.paths, location.Path)
		}
		st.count = len(locations)
		a.invalidate()
	})
}

// updateTypeRenameEverywhereDraft keeps the typed name across frames.
func (a *App) updateTypeRenameEverywhereDraft(name string) {
	if a == nil || a.renameState.everywhere == nil || !a.renameState.everywhere.open {
		return
	}
	a.renameState.everywhere.newName = name
	a.invalidate()
}

// confirmTypeRenameEverywhere refuses while a note it would rewrite is open
// with unsaved edits: the engine cannot merge a buffer it cannot see, and
// saving for the user would hide the change. Everything else is planned and
// applied off the UI thread.
func (a *App) confirmTypeRenameEverywhere(name string) {
	st := a.renameState.everywhere
	if a == nil || st == nil || !st.open || st.checking || st.running || st.count <= 0 {
		return
	}
	name = strings.TrimSpace(name)
	st.newName = name
	if a.workspace.vault != st.session || a.root != st.root {
		st.errText = i18n.TypeRenameEverywhereVaultChanged()
		a.invalidate()
		return
	}
	switch {
	case name == "":
		st.errText = i18n.TypeRenameEverywhereEmptyName()
		a.invalidate()
		return
	case name == st.oldValue:
		st.errText = i18n.TypeRenameEverywhereNoChange()
		a.invalidate()
		return
	}
	if dirty := a.dirtyOpenNote(st.paths); dirty != "" {
		a.notice(i18n.TypeRenameEverywhereDirtyOpenNote(filepath.Base(dirty)))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.running = true
	st.cancel = cancel
	st.errText = ""
	st.done, st.total = 0, st.count
	a.invalidate()
	go a.runTypeRenameEverywhere(ctx, st, name)
}

// runTypeRenameEverywhere plans from the current index, then applies the plan
// as one transaction. Progress is posted to the UI thread; cancellation is the
// engine's rollback.
func (a *App) runTypeRenameEverywhere(ctx context.Context, st *typeRenameEverywhere, newName string) {
	svc, err := a.typeRenameService(st.session, st.root)
	var edit vaultmigration.WorkspaceEdit
	var migration vaultmigration.Migration
	if err == nil {
		edit, err = svc.Rename(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: st.oldValue}, newName)
	}
	if err == nil {
		migration, err = svc.Apply(ctx, edit, func(done, total int) {
			a.onMain(func() {
				if a.renameState.everywhere != st {
					return
				}
				st.done, st.total = done, total
				if total > 0 {
					a.notice(i18n.TypeRenameEverywhereProgress(done, total))
				}
			})
		})
	}
	a.onMain(func() {
		a.finishTypeRenameEverywhere(st, edit, migration, err)
	})
}

// finishTypeRenameEverywhere presents the outcome and, after a successful
// apply, moves the display registry and asks the vault to re-index the files.
// A rollback reaches here with an error, so the registry is untouched.
func (a *App) finishTypeRenameEverywhere(st *typeRenameEverywhere, edit vaultmigration.WorkspaceEdit, migration vaultmigration.Migration, err error) {
	if a == nil || a.renameState.everywhere != st {
		return
	}
	if st.cancel != nil {
		// Releasing the context is safe after a completed run too; a cancelled
		// one has already fired it.
		st.cancel()
		st.cancel = nil
	}
	st.running = false
	if err != nil {
		st.errText = typeRenameErrorText(err)
		a.notice(st.errText)
		a.invalidate()
		return
	}

	oldID := st.collectionID
	newID := library.TypeCollectionID(migration.NewName)
	registryErr := error(nil)
	// A vault switch while the worker ran means the display store now belongs
	// to another vault; leave it alone and report the rename's file result.
	if a.workspace.vault == st.session && a.renameState.display != nil {
		registryErr = a.renameState.display.migrateType(oldID, newID)
	}
	paths := make([]string, len(migration.Files))
	for i, file := range migration.Files {
		paths[i] = file.Path
	}
	a.refreshAfterTypeRename(st.session, paths)
	a.renameState.undo = &lastTypeRename{
		id: migration.ID, oldCollectionID: oldID, newCollectionID: newID,
		registryMoved: registryErr == nil && a.renameState.display != nil && a.workspace.vault == st.session,
	}

	completion := i18n.TypeRenameEverywhereDone(len(migration.Files))
	if len(edit.Skipped) > 0 {
		completion += " " + i18n.TypeRenameEverywhereSkipped(len(edit.Skipped), typeRenameSkipText(edit.Skipped))
	}
	if registryErr != nil {
		completion += " " + i18n.TypeRenameEverywhereRegistryFailed(registryErr.Error())
	}
	st.result = completion
	st.undoID = migration.ID
	if st.newName != migration.NewName {
		st.newName = migration.NewName
	}
	a.notice(completion)
	a.invalidate()
}

// cancelTypeRenameEverywhereRun asks the engine to stop; its rollback restores
// every file already written before the cancelled result arrives.
func (a *App) cancelTypeRenameEverywhereRun() {
	if a == nil || a.renameState.everywhere == nil || !a.renameState.everywhere.running || a.renameState.everywhere.cancel == nil {
		return
	}
	a.renameState.everywhere.cancel()
	a.notice(i18n.TypeRenameEverywhereCanceling())
}

// closeTypeRenameEverywhere dismisses the dialog. A run in flight is not
// cancelled here: its cancel button is the explicit way to stop it.
func (a *App) closeTypeRenameEverywhere() {
	if a == nil || a.renameState.everywhere == nil {
		return
	}
	if a.renameState.everywhere.running {
		return
	}
	a.renameState.everywhere = nil
	a.invalidate()
}

// dispatchTypeRenameEverywhere routes the dialog's typed intents.
func (a *App) dispatchTypeRenameEverywhere(action sidebar.TypeRenameEverywhereAction) {
	switch action.Kind {
	case sidebar.TypeRenameEverywhereDraft:
		a.updateTypeRenameEverywhereDraft(action.Name)
	case sidebar.TypeRenameEverywhereConfirm:
		a.confirmTypeRenameEverywhere(action.Name)
	case sidebar.TypeRenameEverywhereDismiss:
		a.closeTypeRenameEverywhere()
	case sidebar.TypeRenameEverywhereCancelRun:
		a.cancelTypeRenameEverywhereRun()
	case sidebar.TypeRenameEverywhereDisplayOnly:
		if a.renameState.everywhere == nil {
			return
		}
		collectionID := a.renameState.everywhere.collectionID
		a.renameState.everywhere = nil
		a.beginTypeRename(collectionID)
	case sidebar.TypeRenameEverywhereUndo:
		a.undoTypeRename()
	}
}

// typeRenameModel projects the dialog state for the view.
func (a *App) typeRenameModel() sidebar.TypeRenameEverywhereModel {
	st := a.renameState.everywhere
	if st == nil {
		return sidebar.TypeRenameEverywhereModel{}
	}
	return sidebar.TypeRenameEverywhereModel{
		Open: st.open, OldLabel: st.oldLabel, NewName: st.newName,
		Checking: st.checking, Count: st.count, Running: st.running,
		Done: st.done, Total: st.total, Error: st.errText, Result: st.result,
		UndoAvailable: st.undoID != "" && a.renameState.undo != nil && a.renameState.undo.id == st.undoID,
	}
}

// typeFrontmatterValue is the authored spelling the type row groups. The
// label is derived from the first note in the row's display order, so that
// note's value is the one a rename can rewrite exactly.
func (a *App) typeFrontmatterValue(collection library.Collection) string {
	if a == nil {
		return ""
	}
	for _, i := range collection.Notes {
		if i < 0 || i >= len(a.library.snapshot.Notes) {
			continue
		}
		if value := strings.TrimSpace(a.library.snapshot.Notes[i].Type); value != "" {
			return value
		}
	}
	return ""
}

// dirtyOpenNote names the open pane whose unsaved buffer overlaps the paths a
// rename would write. A pane that is saving counts as dirty: its write and the
// rename would race for the same bytes.
func (a *App) dirtyOpenNote(relPaths []string) string {
	if a == nil || len(relPaths) == 0 {
		return ""
	}
	wanted := make(map[string]bool, len(relPaths))
	for _, rel := range relPaths {
		if absolute, ok := a.absoluteVaultPath(rel); ok {
			wanted[filepath.Clean(absolute)] = true
		}
	}
	for _, pane := range a.paneDocumentsSnapshot() {
		if pane == nil || pane.content == nil {
			continue
		}
		snapshot := pane.content.Snapshot()
		if snapshot.Path == "" || !wanted[filepath.Clean(snapshot.Path)] {
			continue
		}
		if snapshot.Dirty || pane.content.PersistenceState().IsSaving() {
			return snapshot.Path
		}
	}
	return ""
}

// refreshAfterTypeRename re-indexes the written notes and reloads any open
// pane through the document workflow, which is the same external-change path
// the watcher uses. The buffers were clean when the run started, so this is a
// plain reload rather than a merge.
func (a *App) refreshAfterTypeRename(session *applicationvault.VaultSession, relPaths []string) {
	if a == nil || session == nil || a.workspace.vault != session {
		return
	}
	if a.workspace.vault != nil {
		_ = a.workspace.vault.Refresh(relPaths...)
	}
	if len(relPaths) == 0 {
		return
	}
	wanted := make(map[string]bool, len(relPaths))
	for _, rel := range relPaths {
		if absolute, ok := a.absoluteVaultPath(rel); ok {
			wanted[filepath.Clean(absolute)] = true
		}
	}
	for _, pane := range a.paneDocumentsSnapshot() {
		if pane == nil || pane.content == nil {
			continue
		}
		if wanted[filepath.Clean(pane.content.Snapshot().Path)] {
			a.reconcilePaneDocument(pane)
		}
	}
	a.refreshLibrary()
}

// undoTypeRename reverses the most recent successful rename, including the
// display entries when they moved. The engine refuses with ErrConflict if any
// file changed since; nothing is written in that case.
func (a *App) undoTypeRename() {
	if a == nil || a.renameState.undo == nil {
		a.notice(i18n.TypeRenameUndoUnavailable())
		return
	}
	last := *a.renameState.undo
	a.renameState.undo = nil
	if st := a.renameState.everywhere; st != nil && st.undoID == last.id {
		st.undoID = ""
		st.errText = ""
	}
	session, root := a.workspace.vault, a.root
	if session == nil {
		a.renameState.undo = &last
		a.notice(i18n.TypeRenameUndoUnavailable())
		return
	}
	a.notice(i18n.TypeRenameUndoing())
	go func() {
		svc, err := a.typeRenameService(session, root)
		var migration vaultmigration.Migration
		if err == nil {
			migration, err = svc.Undo(last.id)
		}
		a.onMain(func() {
			if err != nil {
				if a.renameState.undo == nil {
					a.renameState.undo = &last
				}
				if st := a.renameState.everywhere; st != nil {
					st.undoID = last.id
				}
				if errors.Is(err, vaultmigration.ErrConflict) {
					a.notice(i18n.TypeRenameUndoConflict())
				} else {
					a.notice(i18n.TypeRenameUndoFailed(err.Error()))
				}
				a.invalidate()
				return
			}
			if last.registryMoved && a.renameState.display != nil {
				if registryErr := a.renameState.display.migrateType(last.newCollectionID, last.oldCollectionID); registryErr != nil {
					a.notice(i18n.TypeRenameEverywhereRegistryFailed(registryErr.Error()))
				}
			}
			paths := make([]string, len(migration.Files))
			for i, file := range migration.Files {
				paths[i] = file.Path
			}
			a.refreshAfterTypeRename(session, paths)
			if st := a.renameState.everywhere; st != nil && st.undoID == "" {
				st.result = i18n.TypeRenameUndone(len(migration.Files))
			}
			a.notice(i18n.TypeRenameUndone(len(migration.Files)))
			a.invalidate()
		})
	}()
}

// typeRenameErrorText turns engine refusals into readable dialog text. The
// sentinels are matched, not the strings, so the messages stay localisable.
func typeRenameErrorText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return i18n.TypeRenameEverywhereCanceled()
	case errors.Is(err, vaultmigration.ErrUnsafeValue):
		return i18n.TypeRenameEverywhereUnsafeValue()
	case errors.Is(err, vaultmigration.ErrDuplicateKey):
		var fileErr *vaultmigration.FileError
		if errors.As(err, &fileErr) {
			return i18n.TypeRenameEverywhereDuplicateKey(fileErr.Path)
		}
		return i18n.TypeRenameEverywhereDuplicateKey("")
	case errors.Is(err, vaultmigration.ErrConflict):
		return i18n.TypeRenameEverywhereConflict()
	case errors.Is(err, vaultmigration.ErrNoChange):
		return i18n.TypeRenameEverywhereNoChange()
	case errors.Is(err, vaultmigration.ErrNoReferences):
		return i18n.TypeRenameEverywhereNoReferences()
	case errors.Is(err, vaultmigration.ErrInvalidSymbol):
		return i18n.TypeRenameEverywhereInvalidName()
	default:
		return i18n.TypeRenameEverywhereFailed(err.Error())
	}
}

// typeRenameSkipText lists why notes were left alone. Paths come first so a
// user can open the note the engine could not rewrite.
func typeRenameSkipText(skipped []vaultmigration.FileIssue) string {
	// A large vault can skip many notes; name a few so the notice stays a
	// notice, and let the count carry the rest.
	parts := make([]string, 0, len(skipped))
	for i, issue := range skipped {
		if i == maxReportedSkips {
			parts = append(parts, "…")
			break
		}
		reason := "—"
		if issue.Err != nil {
			reason = issue.Err.Error()
		}
		parts = append(parts, fmt.Sprintf("%s: %s", issue.Path, reason))
	}
	return strings.Join(parts, "；")
}

const maxReportedSkips = 3

// ---- Recovery after an interrupted run ----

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
	session *applicationvault.VaultSession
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
	if a == nil || a.workspace.vault == nil || !a.workspace.vaultSnapshot.Ready {
		return
	}
	session := a.workspace.vault
	if pass := a.renameState.recover; pass != nil && pass.session == session {
		return
	}
	root := a.root
	if root == "" {
		root = a.workspace.vaultSnapshot.Root
	}
	if root == "" {
		return
	}
	pass := &typeRenameRecovery{session: session, root: root, running: true}
	a.renameState.recover = pass
	go a.recoverTypeRenameJournals(pass)
}

// recoverTypeRenameJournals resolves the journals on a worker goroutine. The
// seam is a test's only access to that goroutine: production leaves it nil.
func (a *App) recoverTypeRenameJournals(pass *typeRenameRecovery) {
	if seam := a.renameState.recoverSeam; seam != nil {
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
	if a == nil || a.renameState.recover != pass {
		return
	}
	pass.running, pass.done = false, true
	// A vault switch while the pass ran moved the files but took this
	// session's index with it; the next vault's own startup reads them.
	if a.workspace.vault != pass.session {
		return
	}
	parts := make([]string, 0, 3)
	var paths []string
	for _, result := range recovered {
		paths = append(paths, result.Files...)
		switch result.Outcome {
		case vaultmigration.RecoveryCompleted:
			pass.completed++
		case vaultmigration.RecoveryRestored:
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
	if a == nil || result.Outcome != vaultmigration.RecoveryCompleted || result.Symbol.Kind != vaultmigration.Type {
		return nil
	}
	oldID := library.TypeCollectionID(result.Symbol.Name)
	newID := library.TypeCollectionID(result.NewName)
	if oldID == "" || newID == "" || oldID == newID {
		return nil
	}
	var moveErr error
	moved := false
	if a.renameState.display != nil {
		pending := a.renameState.display.iconID(oldID) != "" || a.renameState.display.label(oldID) != ""
		moveErr = a.renameState.display.migrateType(oldID, newID)
		// A failed move left the pair under the old ID on purpose, so undo
		// must not try to move it back later.
		moved = pending && moveErr == nil
	}
	if time.Since(result.CreatedAt) <= typeRenameUndoWindow {
		a.renameState.undo = &lastTypeRename{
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
