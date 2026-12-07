package nativeui

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"muse/stylelab"
	appearance "muse/theme"

	applicationvault "muse/application/vault"
	doctypes "muse/document/types"
	"muse/fontlab"
	"muse/fonts"
	"muse/locales"
	"muse/markdown/images"
	documentdialogs "muse/nativeui/workbench/features/dialogs/document"
	dialogsui "muse/nativeui/workbench/features/dialogs/export"
	noteeditor "muse/nativeui/workbench/features/editor/surface"
	"muse/nativeui/workbench/features/explorer"
	propertypanel "muse/nativeui/workbench/features/properties"
	searchui "muse/nativeui/workbench/features/search/workspace"
	"muse/nativeui/workbench/features/sidebar"
	tabsui "muse/nativeui/workbench/features/tabs"
	componenticons "muse/nativeui/workbench/framework/components/icons"
	keys "muse/nativeui/workbench/framework/keys"
	"muse/nativeui/workbench/framework/overflowfade"
	shellui "muse/nativeui/workbench/framework/shell"
	"muse/nativeui/workbench/framework/zlayers"
	domainsearch "muse/search"

	hostingui "muse/nativeui/workbench/framework/hosting"
	workspaceui "muse/nativeui/workbench/framework/workspace"
	"muse/workspace"
)

// initializeWorkbench is the single composition point for feature surfaces.
// Workbench owns the shell frame and translates its UI actions; App supplies
// feature renderers and application capabilities. Every window composes its own
// workbench so its ports close over the session they draw for.
func (a *App) initializeWorkbench() {
	if a == nil {
		return
	}
	a.workbench = a.newWorkbench(nil)
}

// workbenchFor returns the frame composer of the window being drawn: the first
// window's, or a session window's own. The ports of that composer hold the
// session, so a frame can never read another window's canvas, strip or pane.
func (a *App) workbenchFor(session *windowSession) *shellui.WorkbenchHost {
	if session == nil {
		return a.workbench
	}
	if session.workbench == nil {
		session.workbench = a.newWorkbench(session)
	}
	return session.workbench
}

func (a *App) newWorkbench(session *windowSession) *shellui.WorkbenchHost {
	return shellui.NewWorkbenchHost(shellui.Composition{
		Frame: func() shellui.Frame { return a.workbenchFrame(session) },
		Surfaces: map[shellui.Surface]shellui.SurfaceRenderer{
			shellui.SurfaceFiles:   func(c *ui.Context) { a.renderSidebar(c) },
			shellui.SurfaceOutline: func(c *ui.Context) { a.renderPanelSurface(c, shellui.SurfaceOutline, a.outlineView) },
			shellui.SurfaceSearch:  func(c *ui.Context) { a.renderPanelSurface(c, shellui.SurfaceSearch, a.findReplace.Render) },
			shellui.SurfaceAgent: func(c *ui.Context) {
				a.renderPanelSurface(c, shellui.SurfaceAgent, func(c *ui.Context) { a.assistant.Render(c) })
			},
		},
		// The canvas is laid out against the content pane the shell hands it,
		// never against the window: a zero or stale pane would otherwise let
		// feature content size itself to the whole window.
		RenderCanvas: func(c *ui.Context, pane ui.Rect, page shellui.PageSurface) {
			if session == nil {
				a.paneRect = pane
			}
			a.renderEditorCanvas(c, pane, page, session)
		},
		RenderTabs: func(c *ui.Context) { a.renderTabsBarFor(c, session) },
		DrawEditorJoin: func(_ *ui.Context, surface ui.Element, pageInset float32, page ui.Color, radius float32) {
			a.tabJoin.Paint(surface, pageInset, page, radius)
		},
		RenderEditorHeader: func(c *ui.Context) { a.renderEditorHeaderFor(c, true, session) },
		RenderInspector:    func(c *ui.Context) { a.propertiesPanel.RenderSidebar(c) },
		InspectorOpen:      func() bool { return a.propertiesPanel != nil && a.propertiesPanel.IsOpen() },
		RenderOverlays:     func(c *ui.Context, pane ui.Rect) { a.renderOverlays(c, pane, session) },
		PanelWidth:         func(width float32) { a.panelW = width },
		Actions: shellui.ActionPorts{
			SelectSurface: func(surface shellui.Surface) { a.selectPanel(surface) },
			TogglePanel: func(open bool, width float32, surface shellui.Surface) {
				a.panel, a.panelOpen, a.panelWidth = surface, open, width
				if open {
					a.panelW = width
				} else {
					a.panelW = 0
				}
				a.invalidate()
			},
			Geometry: func(open bool, width float32, surface shellui.Surface) {
				a.panel, a.panelOpen, a.panelWidth, a.panelW = surface, open, width, width
				if !open {
					a.panelW = 0
				}
				a.invalidate()
			},
			OpenSettings:    a.openSettings,
			ToggleInspector: a.toggleInspector,
		},
	})
}

// The sidebar opens at a share of the window instead of a fixed width: a
// restored 900-wide window made the old 268 a third of the canvas, where the
// reference sidebar sits near a fifth. The floor is the narrowest panel that
// still holds the brand row's name; the ceiling is where the rows stop gaining
// room.
const (
	panelWidthShare   float32 = 0.22
	panelWidthFloor   float32 = 216
	panelWidthCeiling float32 = 268
)

// initialPanelWidth fits the sidebar to the window it opens in.
func initialPanelWidth(window float32) float32 {
	if window <= 0 {
		return panelWidthCeiling
	}
	return min(max(window*panelWidthShare, panelWidthFloor), panelWidthCeiling)
}

// fitPanelWidth gives the panel its opening width from the first frame's
// window, so a narrow restored window does not open with a wide sidebar.
func (a *App) fitPanelWidth(c *ui.Context) {
	if a == nil || a.panelFitted || c == nil {
		return
	}
	width, _ := c.Size()
	if width <= 0 {
		return
	}
	a.panelWidth = initialPanelWidth(width)
	a.panelFitted = true
}

// renderPanelSurface restores the shared workspace header and footer that
// frame every sidebar feature. Feature renderers own only the panel body.
func (a *App) renderPanelSurface(c *ui.Context, surface shellui.Surface, render func(*ui.Context)) {
	if a == nil || c == nil {
		return
	}
	name := locales.DocumentUntitled()
	if a.root != "" {
		// The vault's own display name first, as the sidebar's brand row reads
		// it; the folder's name when the vault has none.
		name = a.vaultShownName()
	} else if path := a.activeDocumentPath(); path != "" {
		name = filepath.Base(filepath.Dir(path))
	}
	ui.Column(c).Width(a.panelWidth).FillHeight().Children(func() {
		bar := c.TitleBar()
		ui.Row(c).Height(titleBand).Shrink(0).Padding(0, 8, 0, max(float32(34), bar.Left+34)).DragWindow().Children(func() {
			if a.settingsPanel != nil && a.settingsPanel.Runtime().AIEnabled {
				a.panelIcon(c, componenticons.AI(), locales.AiAssistant(), func() { a.selectPanel(shellui.SurfaceAgent) })
			}
		})
		ui.Row(c).Height(44).Shrink(0).Padding(0, 10).Gap(4).AlignItems(ui.Center).Children(func() {
			space := ui.ButtonBase(c).Height(28).Padding(0, 4).Radius(6).Label(name).Tooltip(locales.WorkspaceLabel())
			space.Menu(func(menu *ui.Menu) {
				if menu.Item(locales.FilesOpenFolderMenu()).Chosen() {
					a.openFolderDialog()
				}
				if menu.Item(locales.FilesOpenFileMenu()).Chosen() {
					a.openFileDialog()
				}
				menu.Separator()
				if menu.Item(locales.MenuOutline()).Chosen() {
					a.selectPanel(shellui.SurfaceOutline)
				}
				if menu.Item(locales.MenuSearchWorkspace()).Chosen() {
					a.openWorkspaceSearch()
				}
				if a.settingsPanel != nil && a.settingsPanel.Runtime().AIEnabled && menu.Item(locales.AiAssistant()).Chosen() {
					a.selectPanel(shellui.SurfaceAgent)
				}
			})
			space.Children(func() {
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
					ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().Ellipsis("…")
					ui.Icon(c, componenticons.ChevronDown()).Size(12, 12).TextColor(c.Theme().TextMuted)
				})
			})
			ui.Spacer(c)
			a.panelIcon(c, componenticons.Search(), locales.MenuSearchWorkspace(), a.openWorkspaceSearch)
			ui.Row(c).Height(28).Radius(8).Background(c.Theme().Surface).AlignItems(ui.Center).Children(func() {
				a.panelIcon(c, componenticons.Edit(), locales.DocumentNew(), func() {
					if a.root != "" {
						a.newFileIn(a.root)
					} else {
						a.newDoc()
					}
				})
				more := ui.ButtonBase(c).Size(20, 28).Padding(0).Label(locales.DocumentNewMenu()).Tooltip(locales.DocumentNewMenu())
				more.Menu(func(menu *ui.Menu) {
					if menu.Item(locales.FilesNewFolderMenu()).Chosen() {
						a.newFolderIn(a.root)
					}
				})
				more.Children(func() { ui.Icon(c, componenticons.ChevronDown()).Size(11, 11).TextColor(c.Theme().TextMuted) })
			})
		})
		if surface != shellui.SurfaceFiles {
			ui.Row(c).Height(30).Shrink(0).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				a.panelIcon(c, componenticons.ChevronLeft(), locales.FilesBackToTree(), func() { a.selectPanel(shellui.SurfaceFiles) })
			})
		}
		ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			if render != nil {
				render(c)
			}
		})
		ui.Row(c).Shrink(0).Padding(0, 8, 10, 8).Children(func() {
			a.panelIconWithColor(c, componenticons.Settings(), locales.SettingsTitle(), a.openSettings, c.Theme().TextMuted)
		})
	})
}

func (a *App) panelIcon(c *ui.Context, icon *ui.SVG, label string, fn func()) {
	color := c.Theme().TextMuted
	if c.Theme().Dark {
		color = ui.RGBA(255, 255, 255, 0.92)
	}
	a.panelIconWithColor(c, icon, label, fn, color)
}

func (a *App) panelIconWithColor(c *ui.Context, icon *ui.SVG, label string, fn func(), color ui.Color) {
	button := ui.ButtonBase(c).Size(26, 26).Radius(6).Padding(0).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
	if button.Hovered() && fn != nil {
		button.Background(c.Theme().SurfaceHover)
	}
	if fn != nil {
		button.OnClick(fn)
	}
	button.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(color) })
}

func (a *App) renderWorkspaceSearch(c *ui.Context) {
	if a == nil || a.workspaceSearch == nil {
		return
	}
	availability := searchui.VaultRequired
	if a.vault != nil {
		availability = searchui.IndexBuilding
		if a.vaultSnapshot.Ready && a.vaultSnapshot.SearchAvailable {
			availability = searchui.Ready
		}
	}
	vaultName := ""
	if a.root != "" {
		vaultName = filepath.Base(a.root)
		if vaultName == "." || vaultName == string(filepath.Separator) {
			vaultName = "Muse"
		}
	}
	view := searchui.View{Availability: availability, CanChangeMode: true, VaultName: vaultName,
		SearchIcon: componenticons.Search(), FileIcon: componenticons.File(), IconTint: c.Theme().TextMuted}
	if a.vaultSnapshot.Ready {
		view.Error = a.vaultSnapshot.Search.Error
	}
	view.Recent = a.workspaceSearchRecentItems()
	if availability == searchui.Ready && strings.TrimSpace(a.workspaceSearch.Query()) != "" {
		for _, hit := range a.vaultSnapshot.Search.Hits {
			fullPath, err := searchui.NewVaultSearchPort(a.vault).ResolveHitPath(hit.Path)
			if err != nil {
				continue
			}
			view.Results = append(view.Results, searchui.Result{Path: hit.Path,
				Title:     strings.TrimSuffix(filepath.Base(hit.Path), filepath.Ext(hit.Path)),
				PathLabel: a.workspaceSearchPathLabel(fullPath), Snippet: hit.Snippet, Offset: hit.Start, Revision: hit.Revision,
				Thumbnail: a.searchThumbnail(fullPath)})
		}
		view.Busy = a.vaultSnapshot.Search.Busy
	}
	if a.vault != nil && a.workspaceSearch.IsOpen() {
		wait, _ := a.workspaceSearch.ScheduleQuery(searchui.NewVaultSearchPort(a.vault), a.workspaceSearchInput(), c.Now())
		if wait > 0 {
			c.After(wait)
		}
		if view.Busy {
			c.After(50 * time.Millisecond)
		}
	}
	a.workspaceSearch.Render(c, view, func(action searchui.Action) {
		port, input := searchui.NewVaultSearchPort(a.vault), a.workspaceSearchInput()
		switch action.Kind {
		case searchui.Dismiss:
			if a.vault != nil {
				_ = a.workspaceSearch.CloseSearch(port, input)
			} else {
				a.workspaceSearch.ClosePanel()
			}
		case searchui.OpenRecent:
			if a.vault != nil {
				_ = a.workspaceSearch.CloseSearch(port, input)
			}
			a.openNoteInTab(action.Recent.Path)
		case searchui.OpenResult:
			outcome := a.workspaceSearch.Navigate(port, a.documentRepository, input, searchHit(action.Result), a.documentPath(), a.documentSnapshot().Revision, c.Now())
			if outcome.Err != nil {
				a.notice(outcome.Err.Error())
			} else if outcome.Kind == searchui.OutcomeNavigate {
				_ = a.workspaceSearch.CloseSearch(port, input)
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
	if a == nil || a.recentItems == nil {
		return nil
	}
	entries := a.recentItems.LiveDocuments(a.root, 8)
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
	return domainsearch.Hit{Path: result.Path, Revision: result.Revision, Snippet: result.Snippet, Start: result.Offset}
}

func (a *App) workspaceSearchInput() searchui.InputSnapshot {
	snapshot := a.documentSnapshot()
	return searchui.InputSnapshot{Query: a.workspaceSearch.Query(), Literal: a.workspaceSearch.Mode() == searchui.Literal,
		ActivePath: snapshot.Path, ActiveRevision: string(snapshot.Revision), ActiveSource: snapshot.Source}
}

func (a *App) workspaceSearchPathLabel(path string) string {
	root := a.root
	if root == "" {
		root = a.vaultSnapshot.Root
	}
	if relative, err := filepath.Rel(root, path); err == nil && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(relative)
	}
	return filepath.Base(path)
}

// pollVault applies the vault session's latest notification: the detached
// snapshot the shell renders, the external-change policy for the open note,
// and the workspace search results it carries.
func (a *App) pollVault(c *ui.Context) {
	if a == nil || a.vault == nil {
		return
	}
	select {
	case result := <-a.vault.Results():
		indexChanged := a.vaultSnapshot.IndexRevision != result.Snapshot.IndexRevision
		a.vaultSnapshot = result.Snapshot
		if result.Kind == applicationvault.FilesRefreshed {
			// A picture may have been replaced or a symlink retargeted; the
			// resolver's short metadata cache must not keep the old answer.
			images.InvalidateLocalMetadata()
			// The tree's thumbnails are keyed by content, so the next frame
			// re-stats them and decodes only what actually changed.
			if a.thumbnails != nil {
				a.thumbnails.Invalidate()
			}
			a.reconcileRefreshedDocuments(result)
		}
		if indexChanged {
			// Link styles are cached against the index revision, so a new
			// snapshot has to reach the live editor.
			a.configureActiveNote(0)
		}
		outcome := a.workspaceSearch.Complete(searchui.ResultSnapshotFromVault(result))
		if outcome.Kind == searchui.OutcomeNavigate {
			a.navigateIndexed(outcome.Hit.Path, outcome.Hit.Start)
		}
		c.After(time.Millisecond)
	default:
	}
}

// View is the first window's surface. It composes the Explorer, workspace,
// inspector, and transient feature overlays through the workbench host.
func (a *App) View(c *ui.Context) { a.renderWindow(c, nil) }

// renderWindow draws one window. session scopes the shared workspace to what
// that window is looking at; nil is the first window, which always follows the
// workspace's active tab and owns the app-wide overlays.
func (a *App) renderWindow(c *ui.Context, session *windowSession) {
	if a == nil || a.workbench == nil {
		return
	}
	a.mainMu.Lock()
	defer a.mainMu.Unlock()
	// The frame's session is the window's one source: the workbench ports were
	// built for it. a.viewing stays set for the app's document commands while
	// this frame builds, and is restored before any other window draws.
	previous := a.viewing
	a.viewing = session
	defer func() { a.viewing = previous }()
	// The menu bar belongs to the app, so it follows the document the keyboard
	// acts on rather than the window whose frame happens to be building.
	a.syncNativeNoteCommands()
	if !a.windowHasContent(session) {
		return
	}
	a.applyUIZoom(c)
	a.routeWindowShortcuts(c)
	if a.windows != nil && a.windows.HasModal() && c.Shortcut(0, ui.KeyEscape) {
		if a.windows.HandleEscape() {
			a.invalidate()
		}
	}
	if a.navIconPicker != nil && a.navIconPicker.IsOpen() && c.Shortcut(0, ui.KeyEscape) {
		a.navIconPicker.Close()
	}
	if a.propertiesPanel != nil &&
		(a.propertiesPanel.EditingKey() != "" || a.propertiesPanel.IsSourceMode()) &&
		c.Shortcut(0, ui.KeyEscape) {
		switch {
		case a.propertiesPanel.EditingKey() != "":
			a.propertiesPanel.CancelEdit()
			a.invalidate()
		case a.propertiesPanel.IsSourceMode():
			a.propertiesPanel.ReturnToProperties()
			a.invalidate()
		}
	}
	if a.tickWindow(session) {
		a.tickSharedState(c)
	}
	root := c.Root()
	root.ObserveInput(func(ev ui.InputEvent) {
		// Composition state guards bare key bindings; observe it before the
		// pointer-hiding early return below.
		switch ev.Kind {
		case ui.InputCompose:
			a.imeComposing = true
		case ui.InputText, ui.InputKeyDown:
			a.imeComposing = false
		}
		// The tree derives its drag from the frame (the rows report the press
		// and a session settles it), so a release the tree never hears — over
		// the editor, outside the window, taken by another surface — needs no
		// handling here.
		if !a.hideMouseCursorPreference() {
			return
		}
		// The closure runs on input, outside this frame: resolve the editor by
		// the window it was built for, not by whichever frame comes next.
		editor := a.noteEditorFor(session)
		if editor == nil || editor.FocusCommands() == nil || !editor.FocusCommands().Focused() {
			return
		}
		keymap := ""
		if modal := editor.ModalCommands(); modal != nil {
			keymap = modal.Keymap()
		}
		if (keymap == "vim" || keymap == "helix") && ev.Kind == ui.InputKeyDown || ev.Kind == ui.InputText || ev.Kind == ui.InputCompose {
			a.mouseCursorHidden = true
			a.mouseCursorHiddenUntil = ev.Time.Add(1500 * time.Millisecond)
		}
	})
	if a.mouseCursorHidden && !c.Now().Before(a.mouseCursorHiddenUntil) {
		a.mouseCursorHidden = false
	}
	// The hidden pointer is a presentation option as well: while it is hidden
	// the editor must not request its own I-beam cursor, which would win over
	// the window's hidden one. Configuration changes with the transient state.
	if commands := a.noteEditor(); commands != nil && commands.PresentationCommands() != nil {
		if commands.PresentationCommands().Settings().HideMouseCursor != a.mouseCursorHidden {
			a.configureActiveNote(0)
		}
	}
	if session == nil {
		a.fitPanelWidth(c)
	}
	stylelab.ResetBoxes()
	// The strip fills the join while it draws; the editor surface reads it
	// later in this same frame. A window that draws no joined strip leaves it
	// empty rather than inheriting the last frame's.
	a.tabJoin = tabsui.Join{}
	// The document's chrome layer opens before anything in the window builds,
	// so every menu, popover and tooltip opened later paints above the whole
	// zlayers ladder; its own children are ordered by that ladder.
	zlayers.Begin(c)
	defer zlayers.End()
	a.workbenchFor(session).Render(c)
	a.renderGuides(c)
	// A history restore waits for the target's pane to be laid out; the frame
	// that did that is the one that can place the caret and scroll. While no
	// restore is pending this is a single check.
	if len(a.pendingRestores) > 0 {
		a.applyPendingRestore(session)
	}
}

// tickWindow reports whether this window's frame advances the shared state.
// The app's vault, persistence, library and link ticks run once per redraw of
// the shared workspace, not once per window: a second window is a view of the
// same app. When the first window is gone, a remaining one keeps them going.
func (a *App) tickWindow(session *windowSession) bool {
	if session == nil {
		return true
	}
	return a.win == nil || a.win.IsDestroyed()
}

// tickSharedState advances everything the app owns rather than one window.
func (a *App) tickSharedState(c *ui.Context) {
	a.ensureVaultSession()
	if a.vault != nil {
		a.vaultSnapshot = a.vault.Snapshot()
		if !a.vaultSnapshot.Ready {
			c.After(50 * time.Millisecond)
		}
	}
	// A rename interrupted by a crash leaves a journal in the vault. It is
	// resolved once the index is ready, off this frame, just before the
	// library built from that index is shown.
	a.startTypeRenameRecovery()
	a.pollVault(c)
	a.maybeSavePlaces(time.Now())
	a.documentTick(c)
	a.refreshLibrary()
	a.linkIndexTick(c)
}

func (a *App) hasModalKeyboardOwner() bool {
	return a != nil && ((a.windows != nil && a.windows.HasModal()) ||
		(a.workspaceSearch != nil && a.workspaceSearch.IsOpen()) ||
		(a.propertiesPanel != nil && (a.propertiesPanel.EditingKey() != "" || a.propertiesPanel.IsSourceMode())) ||
		(a.navIconPicker != nil && a.navIconPicker.IsOpen()))
}

// ensureVaultSession restores the vault catalog and watcher that back the
// file tree, link navigation, and workspace search. The session owns its own
// asynchronous startup; View only refreshes its detached snapshot while it
// becomes ready.
func (a *App) ensureVaultSession() {
	if a == nil {
		return
	}
	root := a.root
	if root == "" {
		if path := a.documentPath(); path != "" {
			root = filepath.Dir(path)
		}
	}
	if root == "" || (a.vault != nil && filepath.Clean(a.vaultSnapshot.Root) == filepath.Clean(root)) {
		return
	}
	if a.vault != nil {
		old := a.vault
		a.vault = nil
		go old.Close()
	}
	session, err := applicationvault.NewSession(root, applicationvault.SessionDependencies{
		NewIndex: a.newVaultIndex, NewCatalog: a.newVaultCatalog,
		NewWatcher: a.newWatcher, SearchReconciler: a.vaultSearchReconciler,
	})
	if err != nil {
		a.notice(err.Error())
		return
	}
	a.vault = session
	a.vaultSnapshot = session.Snapshot()
	if a.directoryCatalog != nil {
		a.directoryCatalog.Invalidate()
	}
	if a.quickOpen != nil {
		a.quickOpen.SetVault(session)
	}
}

// pageSurface decides the page area once per frame. The shell reads it to
// dress the page and hands the same value to the canvas, which switches on it;
// no other code may choose a card from homeVisible, root or the image
// document. The overview is the only cardless kind, and it needs a vault to
// land on. An image document is content, not an overview: while one is showing
// the page stays an editor page even when a collection click has just set
// homeVisible, which is the state that used to leave the viewer full-bleed on
// the home canvas.
func (a *App) pageSurface(session *windowSession) shellui.PageSurface {
	if a == nil {
		return shellui.PageSurface{}
	}
	page := shellui.PageSurface{Flat: a.flat}
	if session == nil && a.root != "" && a.homeVisible && !a.imageDocumentOpen() {
		page.Kind = shellui.PageHome
	}
	return page
}

// inspectorTogglePlacement is the one switch between the two candidates this
// exploration compares. Changing it moves the control between the window's
// title band and the document header's right cluster; neither placement needs
// a different layout calculation, because both read this value.
const inspectorTogglePlacement = shellui.InspectorToggleTitleBand

// inspectorTogglePlacementOverride lets the opt-in shot test render both
// candidates in one run. Production never writes it; a shipped frame reads the
// constant above.
var inspectorTogglePlacementOverride *shellui.InspectorTogglePlacement

func activeInspectorTogglePlacement() shellui.InspectorTogglePlacement {
	if inspectorTogglePlacementOverride != nil {
		return *inspectorTogglePlacementOverride
	}
	return inspectorTogglePlacement
}

// inspectorToggleHint is the tooltip that carries the sheet's state: the same
// pattern as the left toggle's "Show/Hide Sidebar", not a second open marker.
func (a *App) inspectorToggleHint() string {
	if a.propertiesPanel != nil && a.propertiesPanel.IsOpen() {
		return locales.PropertyHide()
	}
	return locales.PropertyShowPanel()
}

// toggleInspector is the one action both placements dispatch. The properties
// host owns the open state; opening also re-projects the active document, and
// closing leaves the feature's drafts untouched, as its own Close does.
func (a *App) toggleInspector() {
	if a == nil || a.propertiesPanel == nil {
		return
	}
	if a.propertiesPanel.IsOpen() {
		a.propertiesPanel.Close()
	} else {
		a.propertiesPanel.Open()
	}
	a.invalidate()
}

// workbenchFrame describes the chrome of the window being drawn. Most of it is
// the app's (the panel, the theme, the tab style); the window and the page
// surface are the session's, because a second window shows a note rather than
// the shared overview and its controls belong to itself.
func (a *App) workbenchFrame(session *windowSession) shellui.Frame {
	if a == nil {
		return shellui.Frame{}
	}
	page := a.pageSurface(session)
	panelWidth := a.panelWidth
	if panelWidth <= 0 {
		panelWidth = panelWidthCeiling
	}
	mode, accent := uint8(0), "red"
	windowBlur, windowOpacity := false, float32(0.7)
	if a.settingsPanel != nil {
		appearance := a.settingsPanel.Runtime().Appearance
		mode, accent = uint8(appearance.Theme), appearance.AccentID
		windowBlur, windowOpacity = appearance.WindowBlur, float32(appearance.WindowOpacity)
	}
	toggleIcon, toggleTooltip := componenticons.PanelLeftOpen(), locales.AiSidebarShow()
	if a.panelOpen {
		toggleIcon, toggleTooltip = componenticons.PanelLeftClose(), locales.AiSidebarHide()
	}
	return shellui.Frame{
		PanelOpen: a.panelOpen, PanelWidth: panelWidth, PanelMinWidth: 152,
		PanelMaxWidth: 440, PanelFoldAt: 120, PanelOpenAt: 36,
		PanelResizeTop: 88,
		// One value, dressed by the shell and switched on by the canvas: the
		// overview is the only cardless kind, and it still draws the strip on
		// the editor's line because the flat dressing travels with it.
		Page:        page,
		TabsOutside: !a.tabsInside,
		Surface:     a.shellSurface(),
		Window:      a.windowOf(session), HideMouseCursor: a.mouseCursorHidden,
		CursorUntil:      a.mouseCursorHiddenUntil,
		PanelToggleLabel: locales.SidebarLabel(), PanelToggleHint: keys.Tooltip(toggleTooltip, "panel.files.toggle"), PanelToggleIcon: toggleIcon,
		InspectorTogglePlacement: activeInspectorTogglePlacement(),
		InspectorToggleLabel:     locales.PropertyPanelLabel(),
		InspectorToggleHint:      a.inspectorToggleHint(),
		InspectorToggleIcon:      componenticons.PanelRightMark(),
		InspectorWidth:           propertypanel.SheetWidth,
		ThemeMode:                mode, AccentID: accent,
		WindowBlur: windowBlur, WindowOpacity: windowOpacity,
		Font: chromeFont(),
	}
}

// chromeFont is the face the workbench chrome is set in: the lab's pick when a
// lab build chose one, else the document face the app ships, so the sidebar,
// the tabs and the menus speak the same type as the page.
func chromeFont() string {
	if face := fontlab.ChromeFamily(); face != "" {
		return face
	}
	return fonts.Family
}

func (a *App) shellSurface() shellui.Surface {
	if a == nil {
		return shellui.SurfaceFiles
	}
	return a.panel
}

// renderWorkspace projects the workspace into a window. The first window
// follows the shared session (focus and split gestures included); a second
// window renders the tab its session shows and keeps pane clicks to itself, so
// it never moves the source window's focus.
func (a *App) renderWorkspace(c *ui.Context, session *windowSession) {
	if a.workspaceHost == nil || a.workspaceSession == nil {
		return
	}
	if session == nil {
		a.workspaceHost.RenderSession(c, a.workspaceSession, a.workspaceState,
			func(pane workspace.PaneID) { a.activePane = pane },
			func(state workspace.State) { a.workspaceState = state; a.invalidate() },
		)
		return
	}
	state := a.workspaceState
	if session.tab != "" {
		state.ActiveTab = session.tab
	}
	a.workspaceHost.Render(c, state, func(action workspaceui.Action) {
		switch action.Kind {
		case workspaceui.FocusPane:
			session.pane = action.PaneID
		case workspaceui.SplitRatioChanged:
			if a.workspaceSession != nil {
				if err := a.workspaceSession.SetSplitRatio(action.TabID, action.SplitPath, action.Ratio); err == nil {
					a.workspaceState = a.workspaceSession.Snapshot()
				}
			}
		}
	})
}

// renderEditorCanvas draws the canvas content of the window being drawn. pane is
// the content pane the shell laid the canvas out in; the home grid takes its
// width from it so it never has to guess a width of its own.
func (a *App) renderEditorCanvas(c *ui.Context, pane ui.Rect, page shellui.PageSurface, session *windowSession) {
	a.drawnPage = page
	// The page value is the only answer to "overview or editor?" on this
	// frame. The overview is drawn when that value says home; it is not
	// re-decided here from homeVisible and root, which is how the chrome and
	// the content drifted apart before.
	if page.Kind == shellui.PageHome {
		a.renderCollectionHome(c, pane)
		return
	}
	// An image tab draws the viewer itself, header included, in whichever
	// window shows it. The focused-pane viewer belongs to the first window
	// only, which imageDocumentOpen already accounts for.
	if a.imageDocumentOpen() {
		a.renderWorkspace(c, session)
		return
	}
	a.configureEditorTopInset(c)
	if !page.Flat {
		ui.Column(c).Fill().Children(func() {
			a.renderWorkspace(c, session)
		})
		a.renderEditorHeaderOverlay(c, pane)
		return
	}
	// Flat mode has no editor header: history, info and the document menu
	// move into the tab strip, and the note starts at the top of the paper.
	// Its top edge still blurs under the band editorEdge paints.
	ui.Column(c).Fill().Children(func() {
		a.renderWorkspace(c, session)
	})
}

// editorEdge blurs the page's top where it is cut: the material keeps its own
// pixels and only loses its focus, which is what the paper under the floating
// header asks for. The band is the eye-tuned graded blur, not a mask, so the
// page's scrollbar is kept by what the strip leaves out rather than by a
// unioned keep-out mask.
func (a *App) editorEdge(c *ui.Context, page ui.Rect, scrollY float32) {
	edge, ok := a.editorScrollEdge(scrollY)
	if !ok {
		return
	}
	zlayers.Build(c, zlayers.PageScrollEdge, func() { edge.PaintBand(c, page) })
}

// editorScrollEdge is the page's cut-edge treatment, or false when the setting
// keeps it off. It is split out so a render of the page's edge and the editor
// use one config, not two.
func (a *App) editorScrollEdge(scrollY float32) (overflowfade.ScrollEdge, bool) {
	if a == nil || !a.headerFadeEnabled() {
		return overflowfade.ScrollEdge{}, false
	}
	return overflowfade.ScrollEdge{
		Edges:     overflowfade.Edges{Top: true},
		Treatment: overflowfade.Blur,
		Reach:     overflowfade.FadeReach,
		Header:    editorHeaderH,
		ScrollY:   scrollY,
		// The page paints its own scrollbar inside the strip's box, so the
		// strip stops short of the bar's right-edge band.
		KeepOut: overflowfade.BarKeepOut,
		Cache:   &a.headerFadeCache,
		// The page's edge is the outermost layer of the document, so it is
		// painted in the overlay stack above the blocks' chrome; its clip
		// keeps the card's rounded top corners at the page's own radius.
		Radius: appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth),
	}, true
}

func (a *App) headerFadeEnabled() bool {
	if a == nil || a.settingsPanel == nil {
		return false
	}
	return a.settingsPanel.Runtime().Appearance.HeaderFade
}

func (a *App) editorSurfaceTint(c *ui.Context) ui.Color {
	// The flat editor surface is its own layer above the window material. Its
	// treatment stays fixed; WindowOpacity belongs to the window backdrop.
	return shellui.WindowBackground(c.Theme().Dark)
}

func (a *App) renderEditorHeader(c *ui.Context, flat bool) {
	a.renderEditorHeaderFor(c, flat, a.viewing)
}

// renderEditorHeaderFor draws the document header for the window whose session
// built it. Header buttons run on input, after the frame that drew them: the
// captured session keeps Save, Export and Info on that window's document.
func (a *App) renderEditorHeaderFor(c *ui.Context, flat bool, session *windowSession) {
	if a == nil {
		return
	}
	noteeditor.RenderHeader(c, a.editorHeaderModel(c, flat), func(action noteeditor.HeaderAction) {
		a.withSession(session, func() { a.dispatchEditorHeader(action) })
	})
}

// renderEditorHeaderOverlay floats the document header over the page's top
// band. The strip is transparent on purpose: the graded blur behind it is the
// separation, and a fill or a hairline would be a second one laid over the
// pixels the blur just softened. The header is always there, so the note's
// location stays readable while the note scrolls under it.
func (a *App) renderEditorHeaderOverlay(c *ui.Context, pane ui.Rect) {
	if a == nil || c == nil {
		return
	}
	// The header floats over the page's cut edge, so it is page chrome above
	// that edge: both are in the window's overlay stack, and the ladder puts
	// the header one rung above the edge it sits on. It gets a page box of
	// its own, clipped to the canvas, so the clip is the same one the page
	// gives its blocks and no block rung can paint over the header.
	zlayers.OpenPage(c, pane, appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth))
	defer zlayers.ClosePage()
	zlayers.Build(c, zlayers.PageChrome, func() {
		bar := ui.Box(c).Absolute().Left(pane.X).Top(pane.Y).Width(pane.W).Height(editorHeaderH)
		bar.Children(func() { a.renderEditorHeader(c, false) })
	})
}

func (a *App) editorHeaderModel(c *ui.Context, flat bool) noteeditor.HeaderModel {
	snapshot := a.documentSnapshot()
	path := snapshot.Path
	if a.imageDocumentOpen() {
		path = a.imageDocumentPath()
	}
	label := path
	if path == "" {
		label = locales.DocumentUntitled()
	} else if a.root != "" {
		if relative, err := filepath.Rel(a.root, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			label = filepath.ToSlash(relative)
		}
	}
	mode := ""
	if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
		mode = commands.ModalCommands().ModeLabel()
	}
	items := []string{locales.DocumentPathValue(label)}
	// A picture has no characters or lines to count; only its path and its
	// file's modification time are true of it.
	if !a.imageDocumentOpen() {
		chars := utf8.RuneCountInString(snapshot.Source)
		lines := strings.Count(snapshot.Source, "\n") + 1
		items = append(items, locales.DocumentCharacterLineCount(chars, lines))
	}
	if info, err := os.Stat(path); err == nil {
		items = append(items, locales.DocumentModifiedAt(info.ModTime()))
	}
	model := noteeditor.HeaderModel{
		Flat:       flat,
		PanelWidth: a.panelW, HeaderHeight: titleBand,
		Path: label, HasPrevious: a.activeHistory() != nil && a.activeHistory().CanMove(-1),
		HasNext:       a.activeHistory() != nil && a.activeHistory().CanMove(1),
		ImageDocument: a.imageDocumentOpen(), Mode: mode, Status: a.status,
		Dirty: snapshot.Dirty, Properties: a.propertiesPanel != nil && a.propertiesPanel.Enabled(),
		CanExport: path != "" && !a.imageDocumentOpen() && doctypes.IsMarkdownPath(path),
		InfoItems: items, HasFile: path != "",
	}
	if activeInspectorTogglePlacement() == shellui.InspectorTogglePageHeader {
		model.InspectorToggle = func(c *ui.Context) {
			shellui.RenderInspectorToggle(c, shellui.InspectorToggleOptions{
				Label:   locales.PropertyPanelLabel(),
				Hint:    a.inspectorToggleHint(),
				Icon:    componenticons.PanelRightMark(),
				OnClick: a.toggleInspector,
			})
		}
	}
	return model
}

func (a *App) dispatchEditorHeader(action noteeditor.HeaderAction) {
	switch action.Kind {
	case noteeditor.HeaderBack:
		a.navigateDocumentHistory(-1)
	case noteeditor.HeaderForward:
		a.navigateDocumentHistory(1)
	case noteeditor.HeaderOpenImagePreview:
		a.openImagePreview(a.imageDocumentPath())
	case noteeditor.HeaderSave:
		if a.documentSave != nil {
			a.documentSave.Save()
		}
	case noteeditor.HeaderOpenProperties:
		if a.propertiesPanel != nil {
			a.propertiesPanel.Open()
			a.invalidate()
		}
	case noteeditor.HeaderToggleInspector:
		a.toggleInspector()
	case noteeditor.HeaderRevealFile:
		if path := a.activeDocumentPath(); path != "" {
			mygo.Shell.ShowItemInFolder(path)
		}
	case noteeditor.HeaderExportMarkdown:
		if a.exportHost != nil {
			a.exportHost.Select(dialogsui.ExportMarkdown)
		}
	case noteeditor.HeaderExportHTML:
		if a.exportHost != nil {
			a.exportHost.Select(dialogsui.ExportHTML)
		}
	case noteeditor.HeaderExportPDF:
		if a.exportHost != nil {
			a.exportHost.Select(dialogsui.ExportPDF)
		}
	case noteeditor.HeaderOpenHistory:
		if commands := a.noteEditor(); commands != nil {
			if entries, err := commands.ListHistory(a.documentPath()); err == nil {
				a.documents.OpenHistory(a.documentPath(), entries)
			}
		}
	case noteeditor.HeaderOpenRecovery:
		if commands := a.noteEditor(); commands != nil {
			if drafts, err := commands.ListDrafts(); err == nil {
				a.documents.OpenRecovery(drafts)
			}
		}
	case noteeditor.HeaderOpenBacklinks:
		a.openLinks()
	case noteeditor.HeaderSetWorkspace:
		if path := a.activeDocumentPath(); path != "" {
			a.setWorkspace(filepath.Dir(path))
		}
	case noteeditor.HeaderCopyPath:
		if path := a.activeDocumentPath(); path != "" {
			mygo.Clipboard.WriteText(path)
			a.notice(locales.DocumentCopiedPath())
		}
	}
	a.invalidate()
}

func (a *App) dispatchDocumentAction(action documentdialogs.Action) {
	if a == nil || a.documents == nil {
		return
	}
	a.documents.Apply(action)
	workflow := a.documentWorkflows()
	var err error
	closeConflict := false
	switch action.Kind {
	case documentdialogs.RestoreDraft:
		err = workflow.RestoreDraft(action.Key)
	case documentdialogs.RestoreHistory:
		err = workflow.RestoreHistory(a.documents.HistoryPath(), action.ID)
	case documentdialogs.TryMerge:
		_, err = workflow.TryMergeExternalChanges()
		closeConflict = err == nil
		if err == nil {
			a.notice(locales.DocumentExternalMerged())
		}
	case documentdialogs.KeepCopy:
		err = workflow.KeepCopy()
		closeConflict = err == nil
	case documentdialogs.ReloadDisk:
		err = workflow.ReloadDisk()
		closeConflict = err == nil
		if err == nil {
			a.notice(locales.DocumentExternalLoaded())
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
		a.documents.Apply(documentdialogs.Action{Kind: documentdialogs.CloseConflict})
	}
	a.invalidate()
}

func (a *App) renderFilesSurface(c *ui.Context) {
	if a.fileTreeState == nil {
		return
	}
	useCases := a.vaultFileUseCases()
	var dragPreview *explorer.DragSnapshot
	if item := a.treeDragItem; item.Path != "" {
		displayID := item.Path
		if relative, err := filepath.Rel(a.root, item.Path); err == nil {
			displayID = filepath.ToSlash(relative)
		}
		icon := componenticons.File()
		if item.Directory {
			icon = componenticons.Folder()
		}
		if a.navIconPicker != nil {
			if custom := a.navIconPicker.IconForPath(item.Path, item.Directory); custom != nil {
				icon = custom
			}
		}
		dragPreview = &explorer.DragSnapshot{
			ItemName: filepath.Base(item.Path), DisplayID: displayID, Directory: item.Directory,
			ItemIcon: icon, FileIcon: componenticons.File(), IconTint: c.Theme().TextMuted,
		}
	}
	explorer.RenderSurface(c, explorer.SurfacePorts{CatalogPanelPorts: explorer.CatalogPanelPorts{
		Root: a.root, ActivePath: a.activeDocumentPath(), Controller: a.fileTreeState,
		Loading:     a.vault == nil || !a.vaultSnapshot.Ready,
		LoadError:   a.vaultSnapshot.CatalogError,
		Revision:    a.vaultSnapshot.FilesRevision,
		DragPreview: dragPreview,
		Drag: explorer.DragPort{
			Make: func(path string, selected []string) explorer.DragItem {
				return explorer.DragItem{Path: path, Name: filepath.Base(path),
					Directory: useCases.IsCatalogDirectory(a.vault, path), Paths: append([]string(nil), selected...)}
			},
			IDs: func(item explorer.DragItem) []string {
				if len(item.Paths) > 0 {
					return append([]string(nil), item.Paths...)
				}
				if item.Path == "" {
					return nil
				}
				return []string{item.Path}
			},
		},
		Focus: &a.treeFocusHandle, OnAction: a.routeExplorerAction,
		Children:    a.catalogChildren,
		VisibleFile: doctypes.IsVisibleWorkspacePath,
		IsDirectory: func(path string) bool { return useCases.IsCatalogDirectory(a.vault, path) },
		Icon: func(path string, directory bool) *ui.SVG {
			if a.navIconPicker != nil {
				return a.navIconPicker.IconForPath(path, directory)
			}
			return nil
		},
	}, OnNewDocument: a.newDoc, OnOpenFile: a.openFileDialog, OnOpenFolder: a.openFolderDialog})
}

// renderOverlays draws the app-wide floating surfaces over the first window's
// canvas. pane is that window's content pane; a session window owns no modal, so
// the shared overlays are drawn once, by the first window.
func (a *App) renderOverlays(c *ui.Context, pane ui.Rect, session *windowSession) {
	if a == nil || session != nil {
		return
	}
	// The overlay pass draws against the frame's own pane: a preview left over
	// from a note canvas anchors inside the pane that is on screen now.
	a.overlayPane = pane
	if a.commandPalette != nil {
		a.commandPalette.Render(c, a.dispatchCommandPaletteAction)
	}
	if a.workspaceSearch != nil && (a.workspaceSearch.IsOpen() || a.workspaceSearch.Visible()) {
		a.renderWorkspaceSearch(c)
	}
	if a.migrationHost != nil {
		a.migrationHost.Render(c)
	}
	if a.typeRename != nil && a.typeRename.open {
		sidebar.RenderTypeRenameEverywhere(c, a.typeRenameModel(), a.dispatchTypeRenameEverywhere)
	}
	if a.documents != nil {
		documentdialogs.Render(c, a.documents, a.dispatchDocumentAction)
	}
	if a.settingsPanel != nil && a.settingsPanel.IsOpen() {
		a.settingsPanel.RenderDialog(c)
	}
	if a.windows != nil {
		a.windows.Render(c, workspaceui.MainHost, hostingui.Overlay)
		a.windows.Render(c, workspaceui.MainHost, hostingui.ModalOverlay)
	}
	if a.linkPreview != nil {
		a.linkPreview.Render(c)
	}
	a.renderNavIconPicker(c)
}

// renderNavIconPicker places the picker beside the tree row it edits. Near the
// bottom of the window it shifts up to stay whole, rather than flipping to the
// top edge and leaving its list away from the row.
func (a *App) renderNavIconPicker(c *ui.Context) {
	if a == nil || a.navIconPicker == nil || !a.navIconPicker.IsOpen() || !a.navIconAnchor.Valid() {
		return
	}
	bounds := a.navIconAnchor.Bounds()
	_, height := c.Size()
	const pickerHeight = float32(444)
	top := bounds.Y + bounds.H + 4
	if top+pickerHeight > height-4 {
		top = height - pickerHeight - 4
	}
	anchor := ui.Box(c).Key("nav-icon-picker-anchor").Absolute().Left(bounds.X).Top(top).Size(1, 1)
	a.navIconPicker.RenderPopover(c, anchor)
}
