package nativeui

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/dialogs/document"
	noteeditor "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/surface"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// documentTick advances every open pane's persistence session from the
// window's frame, the role the pre-composition shell played for its single
// document. Pane focus is deliberately not consulted for saving: each pane's
// document session owns its deadline, debounce, baseline revision and
// conflict state, so a background pane lands on disk on its own schedule.
// Focus only decides which pane owns the window-level presentation and which
// conflict dialog is shown right now.
func (a *App) documentTick(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	panes := a.paneDocumentsSnapshot()
	working := false
	for _, pane := range panes {
		if pane == nil || pane.content == nil {
			continue
		}
		a.drainPaneResults(pane)
		if err := pane.workflow.Advance(time.Now()); err != nil && !errors.Is(err, document.ErrWorkflowUnavailable) {
			a.notice(i18n.CommonAutosaveError(err.Error()))
		}
		if panePersistenceActive(pane.content) {
			working = true
		}
	}
	a.surfaceFocusedConflict(panes)
	if working {
		c.After(100 * time.Millisecond)
	}
}

// panePersistenceActive reports whether one pane still has persistence work:
// a claimed save whose result must be drained, a debounce that has not
// elapsed, or a deferred watcher observation. Frames are requested while any
// pane has work; an idle window stops redrawing.
func panePersistenceActive(commands noteeditor.Commands) bool {
	if commands == nil {
		return false
	}
	state := commands.PersistenceState()
	return state.Saving || state.HasDeferred || !state.AutosaveDue.IsZero() || !state.MetadataDue.IsZero()
}

// drainPaneResults applies every completed write already queued for one pane.
func (a *App) drainPaneResults(pane *paneDocument) {
	if pane == nil || pane.content == nil {
		return
	}
	for {
		select {
		case result := <-pane.content.Results():
			a.applyPaneSaveResult(pane, result)
		default:
			return
		}
	}
}

// applyPaneSaveResult presents one completed write and releases any observer
// that was deferred while it was in flight. The write belongs to the same
// pane that requested it, never to whichever pane happens to be focused.
func (a *App) applyPaneSaveResult(pane *paneDocument, result document.SaveResult) {
	if pane == nil || pane.content == nil {
		return
	}
	if !pane.workflow.CompleteSave(result) {
		return
	}
	if result.Err != nil {
		if errors.Is(result.Err, document.ErrConflict) {
			// A background pane keeps its conflict marked; the dialog waits
			// for focus so the user is not interrupted by a pane they cannot
			// currently act on.
			if a.paneIsFocused(pane.pane) {
				a.surfacePaneConflict(pane, result.Request.Path, "")
			}
		} else {
			a.notice(i18n.CommonAutosaveError(result.Err.Error()))
		}
		a.invalidate()
		return
	}
	// Muse's own write can invalidate the note before the result is applied.
	// The deferred payload is only an invalidation hint, never the bytes to
	// reconcile, so reread the durable note instead of trusting it.
	if _, deferred := pane.content.TakeDeferredExternal(); deferred {
		a.reconcilePaneDocument(pane)
	}
	a.invalidate()
}

// surfaceFocusedConflict presents the conflict the focused pane already
// carries. Background panes are marked by the document session when their
// save or reconciliation loses a race; this is where that mark becomes the
// same dialog the focused pane has always shown.
func (a *App) surfaceFocusedConflict(panes []*paneDocument) {
	for _, pane := range panes {
		if pane == nil || pane.content == nil {
			continue
		}
		if !a.paneIsFocused(pane.pane) {
			// A pane may present its unresolved conflict again the next time
			// it is focused; while it is in the background it must never
			// interrupt the focused pane.
			pane.surfacedConflict = ""
			continue
		}
		if conflict := pane.content.PersistenceState().ConflictPath; conflict != "" {
			a.surfacePaneConflict(pane, conflict, "")
		}
	}
}

func (a *App) surfacePaneConflict(pane *paneDocument, path, text string) {
	if a == nil || pane == nil || path == "" || pane.surfacedConflict == path {
		return
	}
	pane.surfacedConflict = path
	a.documents.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
	if text == "" {
		text = i18n.DocumentExternalChangedAutosavePaused()
	}
	a.notice(text)
	a.invalidate()
}

// reconcileRefreshedDocuments applies external-change policy to every open
// pane whose file the vault reports changed. The catalog is an invalidation
// source only: a full rebuild or a listed path, never a payload.
func (a *App) reconcileRefreshedDocuments(result applicationvault.Result) {
	if a == nil {
		return
	}
	for _, pane := range a.paneDocumentsSnapshot() {
		if pane == nil || pane.content == nil {
			continue
		}
		path := pane.content.Snapshot().Path
		if path == "" {
			continue
		}
		if !result.Full && !resultNamesPath(result.Changed, path) {
			continue
		}
		a.reconcilePaneDocument(pane)
	}
}

func resultNamesPath(changed []string, path string) bool {
	for _, candidate := range changed {
		if filepath.Clean(candidate) == filepath.Clean(path) {
			return true
		}
	}
	return false
}

// reconcileActiveDocument rereads the focused pane from the repository. It
// remains the entry point for work that is inherently about the active pane.
func (a *App) reconcileActiveDocument() {
	a.reconcilePaneDocument(a.focusedPaneDocument())
}

// reconcilePaneDocument rereads one pane's note from the repository and lets
// the application workflow decide between a clean reload, a merge, and a
// preserved conflict draft. A background pane is reconciled into its own
// buffer and marks its conflict; only the focused pane presents a notice or
// dialog immediately.
func (a *App) reconcilePaneDocument(pane *paneDocument) {
	if a == nil || pane == nil || pane.content == nil {
		return
	}
	path := pane.content.Snapshot().Path
	root := a.root
	if root == "" {
		root = a.vaultSnapshot.Root
	}
	if path == "" || root == "" {
		return
	}
	focused := a.paneIsFocused(pane.pane)
	outcome, err := pane.workflow.ReconcileCurrent(path, root)
	if err != nil {
		if focused {
			a.notice(err.Error())
		}
		return
	}
	if outcome.Missing {
		if focused {
			a.surfacePaneConflict(pane, path, i18n.VaultCurrentFileDeleted())
		}
		a.invalidate()
		return
	}
	switch outcome.Change {
	case document.ExternalChangeLoaded:
		if focused {
			a.configureActiveNote(0)
			a.notice(i18n.DocumentExternalLoaded())
		}
	case document.ExternalChangeMergedSaving:
		if focused {
			a.configureActiveNote(0)
			a.notice(i18n.VaultExternalMergedSaving())
		}
	case document.ExternalChangeConflict:
		if focused {
			a.surfacePaneConflict(pane, path, "")
		}
	case document.ExternalChangeNoop, document.ExternalChangeAcknowledged, document.ExternalChangeDeferred:
	}
	a.invalidate()
}
