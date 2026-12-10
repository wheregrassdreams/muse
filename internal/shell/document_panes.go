package shell

import (
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/internal/core/workspace"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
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
