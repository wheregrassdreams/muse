package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	domainsearch "github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) renderWorkspaceSearch() {
	c := ui.Current()
	if a == nil || a.features.workspaceSearch == nil {
		return
	}
	searchStatus := a.workspace.vaultSnapshot.SearchStatus()
	availability := searchui.VaultRequired
	if a.workspace.vault != nil {
		availability = searchui.IndexBuilding
		if searchStatus != applicationvault.SearchUnavailable {
			availability = searchui.Ready
		}
	}
	vaultName := ""
	if a.root != "" {
		vaultName = filepath.Base(a.root)
		if vaultName == "." || vaultName == string(filepath.Separator) {
			vaultName = "Tarn"
		}
	}
	view := searchui.View{Availability: availability, CanChangeMode: true, VaultName: vaultName,
		SearchIcon: componenticons.Search(), FileIcon: componenticons.File(), IconTint: s.Palette.TextMuted}
	if a.workspace.vaultSnapshot.Ready {
		view.Error = a.workspace.vaultSnapshot.Search.Error
	}
	view.Recent = a.workspaceSearchRecentItems()
	if availability == searchui.Ready && strings.TrimSpace(a.features.workspaceSearch.Query()) != "" {
		for _, hit := range a.workspace.vaultSnapshot.Search.Hits {
			fullPath, err := searchui.NewVaultSearchPort(a.workspace.vault).ResolveHitPath(hit.Path)
			if err != nil {
				continue
			}
			view.Results = append(view.Results, searchui.Result{Path: hit.Path,
				Title:     strings.TrimSuffix(filepath.Base(hit.Path), filepath.Ext(hit.Path)),
				PathLabel: a.workspaceSearchPathLabel(fullPath), Snippet: hit.Snippet, Offset: hit.Start, Revision: string(hit.Revision),
				Thumbnail: a.searchThumbnail(fullPath)})
		}
		view.Busy = searchStatus == applicationvault.SearchBusy
	}
	if a.workspace.vault != nil && a.features.workspaceSearch.IsOpen() {
		wait, _ := a.features.workspaceSearch.ScheduleQuery(searchui.NewVaultSearchPort(a.workspace.vault), a.workspaceSearchInput(), c.Now())
		if wait > 0 {
			// The query debounce coming due asks for the frame that shows
			// its results.
			c.After(wait, a.invalidate)
		}
		if view.Busy {
			// A busy search repaints until its results arrive.
			c.After(50*time.Millisecond, a.invalidate)
		}
	}
	a.features.workspaceSearch.Render(view, func(action searchui.Action) {
		port, input := searchui.NewVaultSearchPort(a.workspace.vault), a.workspaceSearchInput()
		switch action.Kind {
		case searchui.Dismiss:
			if a.workspace.vault != nil {
				_ = a.features.workspaceSearch.CloseSearch(port, input)
			} else {
				a.features.workspaceSearch.ClosePanel()
				a.refreshOverlays()
			}
		case searchui.OpenRecent:
			if a.workspace.vault != nil {
				_ = a.features.workspaceSearch.CloseSearch(port, input)
			}
			a.openNoteInTab(action.Recent.Path)
		case searchui.OpenResult:
			outcome := a.features.workspaceSearch.Navigate(port, a.documents.repository, input, searchHit(action.Result), a.documentPath(), a.documentSnapshot().Revision, c.Now())
			if outcome.Err != nil {
				a.notice(outcome.Err.Error())
			} else if outcome.Kind == searchui.OutcomeNavigate {
				_ = a.features.workspaceSearch.CloseSearch(port, input)
				a.navigateIndexed(outcome.Hit.Path, outcome.Hit.Start)
			}
		}
		a.invalidate()
	})
}

// workspaceSearchRecentItems projects the recently opened documents — notes
// and pictures — as the search pane's rows. A picture is a recent document
// like a note: opening one records it, so hiding it here would leave a list
// that shows nothing while the store remembers something. The row's title is
// the file name without its extension and its caption is the document type
// ("Image" for a picture), the same pair a search result carries; the picture
// itself fills the row's media slot once the shared store has it.
//
// renderWorkspaceSearch runs only while the pane is open or still leaving, so
// the store is asked for row pictures only while the pane is visible.
func (a *App) workspaceSearchRecentItems() []searchui.RecentItem {
	if a == nil || a.storage.recents == nil {
		return nil
	}
	entries := a.storage.recents.LiveDocuments(a.root, 8)
	items := make([]searchui.RecentItem, 0, len(entries))
	for _, entry := range entries {
		items = append(items, searchui.RecentItem{
			Path: entry.Path, Title: strings.TrimSuffix(filepath.Base(entry.Path), filepath.Ext(entry.Path)),
			PathLabel: a.workspaceSearchPathLabel(entry.Path), Thumbnail: a.searchThumbnail(entry.Path),
		})
	}
	return items
}

func searchHit(result searchui.Result) domainsearch.Hit {
	return domainsearch.Hit{Path: result.Path, Revision: document.Revision(result.Revision), Snippet: result.Snippet, Start: result.Offset}
}

func (a *App) workspaceSearchInput() searchui.InputSnapshot {
	snapshot := a.documentSnapshot()
	return searchui.InputSnapshot{Query: a.features.workspaceSearch.Query(), Literal: a.features.workspaceSearch.Mode() == searchui.Literal,
		ActivePath: snapshot.Path, ActiveRevision: string(snapshot.Revision), ActiveSource: snapshot.Source}
}

func (a *App) workspaceSearchPathLabel(path string) string {
	root := a.root
	if root == "" {
		root = a.workspace.vaultSnapshot.Root
	}
	if relative, err := filepath.Rel(root, path); err == nil && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(relative)
	}
	return filepath.Base(path)
}

func (a *App) dispatchDocumentAction(action documentdialogs.Action) {
	if a == nil || a.dialogs.documentDialogs == nil {
		return
	}
	a.dialogs.documentDialogs.Apply(action)
	workflow := a.documentWorkflows()
	var err error
	closeConflict := false
	switch action.Kind {
	case documentdialogs.RestoreDraft:
		err = workflow.RestoreDraft(action.Key)
	case documentdialogs.RestoreHistory:
		err = workflow.RestoreHistory(a.dialogs.documentDialogs.HistoryPath(), action.ID)
	case documentdialogs.TryMerge:
		_, err = workflow.TryMergeExternalChanges()
		closeConflict = err == nil
		if err == nil {
			a.notice(i18n.DocumentExternalMerged())
		}
	case documentdialogs.KeepCopy:
		err = workflow.KeepCopy()
		closeConflict = err == nil
	case documentdialogs.ReloadDisk:
		err = workflow.ReloadDisk()
		closeConflict = err == nil
		if err == nil {
			a.notice(i18n.DocumentExternalLoaded())
		}
	}
	if err != nil {
		a.notice(err.Error())
	}
	switch action.Kind {
	case documentdialogs.RestoreDraft, documentdialogs.RestoreHistory, documentdialogs.TryMerge,
		documentdialogs.KeepCopy, documentdialogs.ReloadDisk:
		if err == nil {
			a.configureActiveNote(0)
		}
	}
	if closeConflict {
		a.dialogs.documentDialogs.Apply(documentdialogs.Action{Kind: documentdialogs.CloseConflict})
	}
	a.invalidate()
}

// renderOverlays draws the app-wide floating surfaces over the first window's
// canvas. pane is that window's content pane; a session window owns no modal, so
// the shared overlays are drawn once, by the first window.
func (a *App) renderOverlays(pane ui.Rect, session *windowSession) {
	if a == nil || session != nil {
		return
	}
	// The overlay pass draws against the frame's own pane: a preview left over
	// from a note canvas anchors inside the pane that is on screen now.
	a.panelState.overlayPane = pane
	if a.dialogs.commandPalette != nil {
		a.dialogs.commandPalette.Render(a.dispatchCommandPaletteAction)
	}
	if a.features.workspaceSearch != nil && (a.features.workspaceSearch.IsOpen() || a.features.workspaceSearch.Visible()) {
		a.renderWorkspaceSearch()
	}
	if a.dialogs.migrationHost != nil {
		a.dialogs.migrationHost.Render()
	}
	if a.renameState.everywhere != nil && a.renameState.everywhere.open {
		sidebar.RenderTypeRenameEverywhere(a.typeRenameModel(), a.dispatchTypeRenameEverywhere)
	}
	if a.dialogs.documentDialogs != nil {
		documentdialogs.Render(a.dialogs.documentDialogs, a.dispatchDocumentAction)
	}
	if a.features.settings != nil && a.features.settings.IsOpen() {
		a.features.settings.RenderDialog()
	}
	if a.windowing.windows != nil {
		a.windowing.windows.Render(workspaceui.MainHost, hostingui.Overlay)
		a.windowing.windows.Render(workspaceui.MainHost, hostingui.ModalOverlay)
	}
	if a.surfaces.linkPreview != nil {
		a.surfaces.linkPreview.Render()
	}
	a.renderNavIconPicker()
}

// renderNavIconPicker places the picker beside the tree row it edits. Near the
// bottom of the window it shifts up to stay whole, rather than flipping to the
// top edge and leaving its list away from the row.
func (a *App) renderNavIconPicker() {
	c := ui.Current()
	if a == nil || a.surfaces.navIconPicker == nil || !a.surfaces.navIconPicker.IsOpen() || !a.surfaces.navIconAnchor.Valid() {
		return
	}
	bounds := a.surfaces.navIconAnchor.Bounds()
	height := c.Size().Get().Height
	const pickerHeight = float32(444)
	top := bounds.Y + bounds.H + 4
	if top+pickerHeight > height-4 {
		top = height - pickerHeight - 4
	}
	// TODO(mygo 1.0): .Left(bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	anchor := ui.Box().Key("nav-icon-picker-anchor").Style(s.Position(s.Absolute), s.Left(bounds.X), s.Top(top), s.Width(1), s.Height(1))
	a.surfaces.navIconPicker.RenderPopover(anchor)
}
