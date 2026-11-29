package nativeui

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	documentsave "muse/application/document"
	applicationvault "muse/application/vault"
	"muse/document"
	"muse/locales"
	documentdialogs "muse/nativeui/workbench/features/dialogs/document"
	noteeditor "muse/nativeui/workbench/features/editor/surface"
)

// documentTick drives the active note's persistence session from the window's
// frame, the role the pre-composition shell played for its single document.
// The application workflow owns deadline ordering, the managed timestamp
// patch, and the save claim; this method only schedules those calls and
// presents the outcomes they return.
func (a *App) documentTick(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	commands := a.noteEditor()
	if commands == nil {
		return
	}
	workflow := a.documentWorkflows()
drained:
	for {
		select {
		case result := <-commands.Results():
			a.applySaveResult(workflow, result)
		default:
			break drained
		}
	}
	if err := workflow.Advance(time.Now()); err != nil && !errors.Is(err, documentsave.ErrWorkflowUnavailable) {
		a.notice(locales.CommonAutosaveError(err.Error()))
	}
	a.scheduleDocumentFrames(c, commands)
}

// scheduleDocumentFrames keeps frames coming only while persistence still has
// work: a claimed save whose result must be drained, a debounce that has not
// elapsed, or a deferred watcher observation. An idle note stops redrawing,
// which a fixed 100 ms tick did not.
func (a *App) scheduleDocumentFrames(c *ui.Context, commands noteeditor.Commands) {
	state := commands.PersistenceState()
	if state.Saving || state.HasDeferred || !state.AutosaveDue.IsZero() || !state.MetadataDue.IsZero() {
		c.After(100 * time.Millisecond)
	}
}

// applySaveResult presents one completed write and releases any observer that
// was deferred while it was in flight.
func (a *App) applySaveResult(workflow documentsave.SessionWorkflows, result documentsave.SaveResult) {
	if !workflow.CompleteSave(result) {
		return
	}
	if result.Err != nil {
		if errors.Is(result.Err, document.ErrConflict) {
			a.documents.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
			a.notice(locales.DocumentExternalChangedAutosavePaused())
		} else {
			a.notice(locales.CommonAutosaveError(result.Err.Error()))
		}
		a.invalidate()
		return
	}
	// Muse's own write can invalidate the note before the result is applied.
	// The deferred payload is only an invalidation hint, never the bytes to
	// reconcile, so reread the durable note instead of trusting it.
	if commands := a.noteEditor(); commands != nil {
		if _, deferred := commands.TakeDeferredExternal(); deferred {
			a.reconcileActiveDocument()
		}
	}
	a.invalidate()
}

// reconcileRefreshedDocuments applies external-change policy when the vault
// reports that the active note changed on disk. The catalog is an
// invalidation source only: a full rebuild or a listed path, never a payload.
func (a *App) reconcileRefreshedDocuments(result applicationvault.Result) {
	active := a.documentPath()
	if active == "" {
		return
	}
	if !result.Full {
		changed := false
		for _, path := range result.Changed {
			if filepath.Clean(path) == filepath.Clean(active) {
				changed = true
				break
			}
		}
		if !changed {
			return
		}
	}
	a.reconcileActiveDocument()
}

// reconcileActiveDocument rereads the open note from the repository and lets
// the application workflow decide between a clean reload, a merge, and a
// preserved conflict draft.
func (a *App) reconcileActiveDocument() {
	path := a.documentPath()
	root := a.root
	if root == "" {
		root = a.vaultSnapshot.Root
	}
	if path == "" || root == "" {
		return
	}
	outcome, err := a.documentWorkflows().ReconcileCurrent(path, root)
	if err != nil {
		a.notice(err.Error())
		return
	}
	if outcome.Missing {
		a.documents.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
		a.notice(locales.VaultCurrentFileDeleted())
		a.invalidate()
		return
	}
	switch outcome.Change {
	case documentsave.ExternalChangeLoaded:
		a.configureActiveNote(0)
		a.notice(locales.DocumentExternalLoaded())
	case documentsave.ExternalChangeMergedSaving:
		a.configureActiveNote(0)
		a.notice(locales.VaultExternalMergedSaving())
	case documentsave.ExternalChangeConflict:
		a.documents.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
		a.notice(locales.DocumentExternalChangedAutosavePaused())
	case documentsave.ExternalChangeNoop, documentsave.ExternalChangeAcknowledged, documentsave.ExternalChangeDeferred:
	}
	a.invalidate()
}
