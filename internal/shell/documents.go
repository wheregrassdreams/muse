package shell

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	editorsource "github.com/wheregrassdreams/tarn/editor/core/markdown/source"
	"github.com/wheregrassdreams/tarn/i18n"
	applicationdocuments "github.com/wheregrassdreams/tarn/internal/application/documents"
	"github.com/wheregrassdreams/tarn/internal/shell/window"

	"github.com/wheregrassdreams/tarn/workspace"
)

func (a *App) setWorkspace(root string) {
	if a == nil || a.workspace.lifecycle == nil {
		return
	}
	if a.editorVisible != nil {
		a.editorVisible.Set(false)
	}
	if a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready &&
		filepath.Clean(a.workspace.vaultSnapshot.Root) == filepath.Clean(root) {
		a.root = root
		a.refreshSidebar()
		a.invalidate()
		return
	}
	if err := a.workspace.lifecycle.SwitchVault(root); err != nil {
		a.notice(err.Error())
		return
	}
	a.refreshTabs()
	a.workspace.activePane = a.workspace.host.FocusedPane(a.workspace.activePane)
	a.ensureVaultSession()
	a.invalidate()
}

func (a *App) navigateIndexed(path string, offset int) {
	if a == nil || path == "" || a.root == "" {
		return
	}
	full := filepath.Join(a.root, filepath.FromSlash(path))
	if filepath.Clean(full) == filepath.Clean(a.documentPath()) {
		if editor := a.noteEditor(); editor != nil {
			editor.NavigationCommands().ScrollToOffset(editorsource.OffsetInNormalizedSource(a.diskSource(), offset))
		}
		return
	}
	a.indexedPath, a.indexedOffset = full, offset
	a.requestOpen(full)
	if editor := a.noteEditor(); editor != nil && filepath.Clean(editor.Snapshot().Path) == filepath.Clean(full) {
		editor.NavigationCommands().ScrollToOffset(editorsource.OffsetInNormalizedSource(editor.Snapshot().DiskSource, offset))
	}
}

// documentWorkflows binds the application workflow to the focused pane. Work
// that is inherently about "the current document" (explicit save, save as,
// recovery and history dialogs) goes through this; the frame tick uses each
// pane's own workflow from paneDocuments instead.
func (a *App) documentWorkflows() document.SessionWorkflows {
	return a.paneWorkflow(a.noteEditor())
}

func (a *App) newDoc() {
	if a == nil {
		return
	}
	commands := a.noteEditor()
	if commands == nil {
		// A picture tab has no editor to reuse, but New is a document command,
		// not a note-tab command: a note opens in a tab of its own. A vault
		// gives it a file, which is where the strip's plus would put one.
		if a.root != "" {
			a.newFileIn(a.activeDirectory())
		}
		return
	}
	if commands.Snapshot().Dirty {
		if _, err := commands.PreserveDraft(); err != nil {
			a.notice(err.Error())
			return
		}
	}
	if err := commands.Open(document.NewRecord("", "", document.RevisionOf("")), 0); err != nil {
		a.notice(err.Error())
		return
	}
	if a.workspace.session != nil {
		if plan, err := a.workspace.session.RecordActiveDocument(workspace.ActiveDocumentSnapshot{PaneID: a.focusedPane()}); err == nil {
			a.workspace.activePane = plan.PaneID
			a.refreshTabs()
			a.persistWorkspace(a.tabsSnapshot())
		}
	}
	a.sidebar.selectedPath = ""
	a.home.visible = false
	a.invalidate()
}

// validateTextSource refuses a path Muse cannot show in the text editor before
// it can replace the active document: an extension that has no text
// presentation, or a text extension holding binary bytes (a renamed or
// corrupt file that would otherwise be loaded as if it were text).
func (a *App) validateTextSource(path string) error {
	if a.documents.service == nil {
		return nil
	}
	if _, err := a.documents.service.Open(path); err != nil {
		switch {
		case errors.Is(err, applicationdocuments.ErrUnsupported):
			return errors.New(i18n.FilesUnsupportedType(filepath.Base(path)))
		case errors.Is(err, document.ErrNotText):
			return errors.New(i18n.DocumentNotTextWithName(filepath.Base(path)))
		default:
			return err
		}
	}
	return nil
}

// requestOpen routes a selected document through application/workspace state
// and asks the workspace host to replace the focused pane surface. It is a
// navigation: the window that shows the document records it in its history.
func (a *App) requestOpen(path string) {
	if a != nil && a.editorVisible != nil {
		a.editorVisible.Set(true)
	}
	if a == nil || strings.TrimSpace(path) == "" {
		return
	}
	// A picture reached from history or a link follows the same tab rules as
	// one reached from the tree: its own tab, never the note editor.
	if doctypes.IsImagePath(path) {
		a.openImageInTab(path)
		return
	}
	if err := a.validateTextSource(path); err != nil {
		a.notice(err.Error())
		a.invalidate()
		return
	}
	// Record the outgoing document's place before its pane is replaced.
	a.captureNavigationPosition()
	a.home.visible = false
	a.markRecent(path)
	a.openInFocusedPane(path)
}

// openInFocusedPane installs a document in the focused pane through the
// durable workspace session. The caller has already announced the selection:
// this only performs the workspace transition and its bookkeeping.
func (a *App) openInFocusedPane(path string) {
	a.openInFocusedPaneRecording(path, true)
}

// openInFocusedPaneRecording is openInFocusedPane with the history push made
// optional: a caller that is restoring a place rather than navigating (the
// assistant's explicit image effect with record=false) still needs the pane
// transition but not a second history entry.
func (a *App) openInFocusedPaneRecording(path string, record bool) {
	if a == nil || a.workspace.session == nil || a.workspace.host == nil {
		return
	}
	pane := a.focusedPane()
	if pane == "" {
		pane = workspace.PaneID(workspace.DefaultPaneID)
	}
	previous := a.workspace.session.Snapshot()
	plan, err := a.workspace.session.RecordActiveDocument(workspace.ActiveDocumentSnapshot{Path: path, PaneID: pane})
	if err != nil {
		a.notice(err.Error())
		return
	}
	request := window.PaneRequest{TabID: plan.TabID, PaneID: plan.PaneID, Path: path, Focused: true}
	if _, err := a.workspace.host.OpenPane(request); err != nil {
		_, _ = a.workspace.session.Restore(previous)
		a.refreshTabs()
		a.notice(err.Error())
		return
	}
	a.workspace.activePane = plan.PaneID
	a.refreshTabs()
	a.sidebar.selectedPath = path
	if record {
		a.recordNavigation(path)
	}
	a.configureActiveNote(0)
	a.queueLinkIndexSnapshot()
	a.persistWorkspace(a.tabsSnapshot())
	a.invalidate()
}
