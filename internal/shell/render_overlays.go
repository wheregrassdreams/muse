package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	"github.com/wheregrassdreams/tarn/internal/shell/features/naviconpicker"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	overlayhost "github.com/wheregrassdreams/tarn/internal/shell/overlay/host"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	domainsearch "github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"path/filepath"
	"strings"
	"time"
)

// The window OverlayHost's entry IDs. They are the replaceable identities of
// the panels the host owns: opening one again replaces and raises it, and
// closing it is a single call whatever dismissed it.
const (
	settingsOverlayID      = "settings"
	navIconPickerOverlayID = "nav-icon-picker"
	// navIconPickerSize is the picker card (336 x 444) inside the popover's
	// 4 DIP frame, so the hosted panel keeps the rest look.
	navIconPickerWidth  float32 = 336 + 8
	navIconPickerHeight float32 = 444 + 8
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
	// The window's OverlayHost owns the dialogs and pickers that are retained
	// entries rather than part of this pass. It is bound and reconciled from
	// a handler, not here: this function runs inside the overlay revision's
	// Dynamic, and a layer made in that scope would go down with the scope's
	// next remake. The post also lets the first frame's layers (the document
	// chrome ladder) exist first, so the host paints above them.
	a.requestOverlaySync()
	// The overlay pass is part of the window's build: a refresh asked for
	// while it runs would remake the scope that is reading it.
	defer a.beginBuild()()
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
	if a.windowing.windows != nil {
		a.windowing.windows.Render(workspaceui.MainHost, hostingui.Overlay)
		a.windowing.windows.Render(workspaceui.MainHost, hostingui.ModalOverlay)
	}
	if a.surfaces.linkPreview != nil {
		a.surfaces.linkPreview.Render()
	}
}

// requestOverlaySync queues one handler pass that binds the window's overlay
// host and reconciles its entries with the features' open state. Many overlay
// passes can ask for it; only one pass runs, and the flag is cleared by that
// pass itself.
func (a *App) requestOverlaySync() {
	if a == nil || a.overlaySyncQueued || a.overlays == nil {
		return
	}
	c := ui.Current()
	if c == nil {
		return
	}
	a.overlaySyncQueued = true
	c.Post(a.syncOverlays)
}

// syncOverlays binds the window layer and opens or closes the entries the
// features say are open. It runs in a handler: the host's elements and its
// Escape listener outlive the overlay scope that asked for it.
func (a *App) syncOverlays() {
	if a == nil || a.overlays == nil {
		return
	}
	a.overlaySyncQueued = false
	a.overlays.Bind()
	a.syncSettingsOverlay()
	a.syncNavIconPickerOverlay()
}

// syncSettingsOverlay keeps the settings host entry equal to the feature's
// open state. Opening replaces nothing while it is already open, and closing
// a feature that closed itself (a Close button, a preference handler) closes
// the entry on the same pass.
func (a *App) syncSettingsOverlay() {
	if a == nil || a.overlays == nil {
		return
	}
	open := a.features.settings != nil && a.features.settings.IsOpen()
	if !open {
		a.overlays.CloseEntry(settingsOverlayID)
		return
	}
	if a.overlays.Has(settingsOverlayID) {
		return
	}
	err := a.overlays.Open(overlayhost.Request{
		ID:    settingsOverlayID,
		Layer: contract.LayerModal,
		// The dialog is a modal layer: it blocks the page, traps Tab and
		// owns Escape. Its backdrop is clear, as the old dialog's was, and
		// pressing it cancels, also as it did.
		Modal:           true,
		Placement:       contract.Placement{Kind: contract.PlacementCentered},
		SizeOf:          func(window ui.Size) ui.Size { return DialogSize(window) },
		BackdropClear:   true,
		BackdropDismiss: true,
		Focus:           contract.FocusTrap,
		Dismiss:         contract.DismissPolicy{Escape: true},
		OnClose: func() {
			if a.features.settings != nil {
				a.features.settings.Close()
			}
		},
		Panel: func(panel ui.Element) {
			if a.features.settings != nil {
				a.features.settings.RenderPanel(panel, a.dispatchSettingsAction)
			}
		},
	})
	if err != nil {
		// A window whose host is not bound yet asks for the next pass; the
		// open state stays in the feature, so nothing is lost by retrying.
		a.requestOverlaySync()
	}
}

// dispatchSettingsAction routes the hosted dialog's actions and closes the
// entry on the same event when the feature closes itself.
func (a *App) dispatchSettingsAction(action Action) {
	if a == nil || a.features.settings == nil {
		return
	}
	a.features.settings.Dispatch(action)
	if action.Kind == Close && a.overlays != nil {
		a.overlays.CloseEntry(settingsOverlayID)
	}
	a.invalidate()
}

// syncNavIconPickerOverlay opens the picker beside the tree row it edits and
// closes it when the feature does. A lost row is the host's anchor-lost
// close; it writes the feature closed through OnClose.
func (a *App) syncNavIconPickerOverlay() {
	if a == nil || a.overlays == nil {
		return
	}
	picker := a.surfaces.navIconPicker
	open := picker != nil && picker.IsOpen() && a.surfaces.navIconAnchor.Valid()
	if !open {
		a.overlays.CloseEntry(navIconPickerOverlayID)
		return
	}
	if a.overlays.Has(navIconPickerOverlayID) {
		return
	}
	err := a.overlays.Open(overlayhost.Request{
		ID:    navIconPickerOverlayID,
		Layer: contract.LayerPopover,
		Placement: contract.Placement{
			Kind:   contract.PlacementAnchored,
			Anchor: &a.surfaces.navIconAnchor,
			Side:   contract.SideBelow,
			Align:  contract.AlignStart,
			Offset: ui.Point{Y: 4},
		},
		// Near the bottom the picker slides up to stay whole rather than
		// flipping above the row and leaving its list away from it.
		AnchorShift: true,
		Size:        ui.Size{Width: navIconPickerWidth, Height: navIconPickerHeight},
		Focus:       contract.FocusFirst,
		Dismiss: contract.DismissPolicy{
			Outside: true, Escape: true, AnchorLost: true,
		},
		OnClose: func() {
			if a.surfaces.navIconPicker != nil {
				a.surfaces.navIconPicker.Close()
			}
		},
		Panel: func(panel ui.Element) {
			// The picker card keeps the popover frame it had at rest: a 4 DIP
			// inset with the same radius, border and shadow.
			panel.Style(
				s.Padding(4),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: s.RGBA(0, 0, 0, 0.18)}),
			)
			a.renderNavIconPickerContent(panel)
		},
	})
	if err != nil {
		a.requestOverlaySync()
	}
}

// renderNavIconPickerContent is the retained picker card. Its own revision
// follows the query, the asynchronous results and the virtualized list's
// scroll, so the list remakes without replacing the query field's element.
func (a *App) renderNavIconPickerContent(panel ui.Element) {
	c := ui.Current()
	a.navPickerMu.Lock()
	a.navPickerPost = c.Post
	a.navPickerMu.Unlock()
	panel.Children(func() {
		ui.Dynamic(func() {
			revision := a.navPickerRevision()
			revision.Get()
			picker := a.surfaces.navIconPicker
			if picker == nil || !picker.IsOpen() {
				return
			}
			model := picker.Snapshot()
			naviconpicker.Render(model, a.dispatchNavIconPicker)
			if model.Scroll == nil {
				return
			}
			offset := model.Scroll.Y()
			ui.Watch(model.Scroll.Y, func(next, _ float32) {
				if next == offset {
					return
				}
				// Post rather than remake here: this runs inside the
				// ScrollView's own gesture, and replacing the element that
				// is handling the wheel would drop the offset it just set.
				c.Post(a.bumpNavIconPicker)
			})
		})
	})
}

// dispatchNavIconPicker routes the picker's typed actions. The query change
// reaches the card through the picker's Invalidate port, which posts the
// revision write; choosing, restoring and dismissing close the host entry on
// the same event.
func (a *App) dispatchNavIconPicker(action naviconpicker.Action) {
	if a == nil || a.surfaces.navIconPicker == nil {
		return
	}
	a.surfaces.navIconPicker.Dispatch(action)
	switch action.Kind {
	case naviconpicker.Choose, naviconpicker.RestoreDefault, naviconpicker.Close:
		if a.overlays != nil {
			a.overlays.CloseEntry(navIconPickerOverlayID)
		}
	}
	a.invalidate()
}

// navPickerRevision is the picker content's revision signal. It is made in
// the constructor for real apps; a bare App in a unit test gets one here.
func (a *App) navPickerRevision() *ui.Signal[uint64] {
	if a.navPickerRev == nil {
		a.navPickerRev = ui.NewSignal(uint64(0))
	}
	return a.navPickerRev
}

// bumpNavIconPicker asks the picker card to rebuild its virtualized rows.
func (a *App) bumpNavIconPicker() {
	if a == nil {
		return
	}
	a.navPickerRevision().Update(func(v uint64) uint64 { return v + 1 })
}

// navIconPickerChanged is the picker's Invalidate port. Its search completes
// on another goroutine, so the revision write and the repaint go through the
// picker window's Post: rebuilding elements from that goroutine would race
// the frame's own context stack. Before the card has been built there is no
// Post yet, and the first build reads the completed snapshot anyway.
func (a *App) navIconPickerChanged() {
	if a == nil {
		return
	}
	a.navPickerMu.Lock()
	post := a.navPickerPost
	a.navPickerMu.Unlock()
	if post == nil {
		a.invalidate()
		return
	}
	post(func() {
		if a.surfaces.navIconPicker != nil && a.surfaces.navIconPicker.IsOpen() {
			a.bumpNavIconPicker()
		}
		a.invalidate()
	})
}
