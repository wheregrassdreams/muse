package shell

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/events"
	"github.com/wheregrassdreams/tarn/i18n"
	applicationdocuments "github.com/wheregrassdreams/tarn/internal/application/documents"
	"github.com/wheregrassdreams/tarn/internal/exporter"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"github.com/wheregrassdreams/tarn/workspace"
	"path/filepath"
	"time"
)

// paneDocument is one open pane's persistence workflow. The pane's own
// document session already owns the save scheduler, debounce, baseline
// revision, conflict state and recovery/history binding; this value only
// binds the application workflow to that pane's command port so the window
// frame can advance it without resolving, or disturbing, focus.
type paneDocument struct {
	pane     workspace.PaneID
	content  *noteeditor.Content
	workflow document.SessionWorkflows
	// surfacedConflict is the conflict path already presented for this pane.
	// A background pane marks its conflict but leaves the dialog for the
	// moment it regains focus, and a dismissed dialog must not reopen every
	// frame.
	surfacedConflict string
}

// registerPaneDocument binds a workflow to a pane whose content was just
// created. It is the only place a workflow is born; the pane's content is
// already the owner of its mutable persistence state.
func (a *App) registerPaneDocument(pane workspace.PaneID, content *noteeditor.Content) {
	if a == nil || pane == "" || content == nil {
		return
	}
	if a.workspace.paneDocuments == nil {
		a.workspace.paneDocuments = make(map[workspace.PaneID]*paneDocument)
	}
	a.workspace.paneDocuments[pane] = &paneDocument{
		pane: pane, content: content, workflow: a.paneWorkflow(content),
	}
}

// releasePaneDocument forgets a pane whose content closed. The identity check
// keeps a replaced surface from releasing the workflow that replaced it: the
// window host closes the old content after the new one registered.
func (a *App) releasePaneDocument(pane workspace.PaneID, content *noteeditor.Content) {
	if a == nil {
		return
	}
	open := a.workspace.paneDocuments[pane]
	if open == nil || (content != nil && open.content != content) {
		return
	}
	delete(a.workspace.paneDocuments, pane)
}

// paneDocumentsSnapshot detaches the registry for one frame so callbacks that
// register or release a pane cannot disturb the iteration.
func (a *App) paneDocumentsSnapshot() []*paneDocument {
	if a == nil || len(a.workspace.paneDocuments) == 0 {
		return nil
	}
	open := make([]*paneDocument, 0, len(a.workspace.paneDocuments))
	for _, doc := range a.workspace.paneDocuments {
		open = append(open, doc)
	}
	return open
}

func (a *App) focusedPaneDocument() *paneDocument {
	if a == nil {
		return nil
	}
	return a.workspace.paneDocuments[a.focusedPane()]
}

func (a *App) paneIsFocused(pane workspace.PaneID) bool {
	return pane != "" && pane == a.focusedPane()
}

// paneWorkflow binds the application document workflow to one pane's command
// port. Every capability that mutates the document goes through that pane, so
// a background save or reconciliation can never edit the focused buffer.
func (a *App) paneWorkflow(commands noteeditor.Commands) document.SessionWorkflows {
	workflow := document.SessionWorkflows{
		Repository: a.documents.repository, Recovery: a.documents.recovery, History: a.documents.history,
		Editing: noteeditor.WorkflowEditingPort(commands),
		Save: func(path, source string, expected document.Revision) error {
			if commands == nil {
				return document.ErrWorkflowUnavailable
			}
			if _, err := commands.SaveExact(path, source, expected); err != nil {
				return err
			}
			// A successful application-captured write becomes the pane's new
			// baseline: when the buffer still shows exactly that source it is
			// no longer dirty, and the durable revision replaces the stale one.
			commands.Rebase(path, document.RevisionOf(source), source)
			return nil
		},
	}
	workflow.Replace = func(path, source string, dirty bool) error {
		return a.replacePaneDocument(commands, path, source, dirty)
	}
	return workflow
}

// replacePaneDocument installs a source the document workflow selected — an
// external revision, a recovery draft, a history version, or the copy the user
// chose to keep — into one pane. Only the focused pane may also move window
// identity, link indexing and presentation settings; a background pane owns
// nothing but its own buffer.
func (a *App) replacePaneDocument(commands noteeditor.Commands, path, source string, dirty bool) error {
	if commands == nil {
		return document.ErrWorkflowUnavailable
	}
	if err := commands.Open(document.NewRecord(path, source, document.RevisionOf(source)), 0); err != nil {
		return err
	}
	if dirty {
		commands.MarkDirty()
	}
	if !a.paneIsFocused(commands.Snapshot().PaneID) {
		a.invalidate()
		return nil
	}
	a.home.visible = false
	a.sidebar.selectedPath = path
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.invalidate()
	return nil
}

// documentTick advances every open pane's persistence session from the
// window's frame, the role the pre-composition shell played for its single
// document. Pane focus is deliberately not consulted for saving: each pane's
// document session owns its deadline, debounce, baseline revision and
// conflict state, so a background pane lands on disk on its own schedule.
// Focus only decides which pane owns the window-level presentation and which
// conflict dialog is shown right now.
func (a *App) documentTick() {
	c := ui.Current()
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
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(100*time.Millisecond, a.invalidate)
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
	return state.Phase != document.SaveIdle || !state.AutosaveDue.IsZero() || !state.MetadataDue.IsZero()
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
	a.dialogs.documentDialogs.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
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
		root = a.workspace.vaultSnapshot.Root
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

// documentPorts owns the document capability seam: the repositories a pane
// persists through, the application service the shell drives, and the
// dispatcher and save actions its lifecycle rebuilds. Grouping it keeps the
// ports one workflow depends on together.
type documentPorts struct {
	repository   document.Repository
	recovery     document.RecoveryRepository
	history      document.HistoryRepository
	service      *applicationdocuments.Service
	exportWriter exporter.Writer
	metadata     document.MetadataReader
	events       *events.Dispatcher[document.DocumentSaved]
	save         *noteeditor.SaveActions
}
