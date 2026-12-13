package shell

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/fonts"
	"github.com/wheregrassdreams/tarn/internal/shell/contract"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	documentdialogs "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	dialogsui "github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/export"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	tabsui "github.com/wheregrassdreams/tarn/internal/shell/features/tabs"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	"github.com/wheregrassdreams/tarn/internal/shell/layout"
	workspaceui "github.com/wheregrassdreams/tarn/internal/shell/panes/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/titlebar"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	hostingui "github.com/wheregrassdreams/tarn/internal/ui/panes/hosting"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"github.com/wheregrassdreams/tarn/markdown/images"
	domainsearch "github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"github.com/wheregrassdreams/tarn/workspace"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

// initializeWorkbench is the single composition point for feature surfaces.
// Workbench owns the shell frame and translates its UI actions; App supplies
// feature renderers and application capabilities. Every window composes its own
// workbench so its ports close over the session they draw for.
func (a *App) initializeWorkbench() {
	if a == nil {
		return
	}
	a.workspace.workbench = a.newWorkbench(nil)
}

// workbenchFor returns the frame composer of the window being drawn: the first
// window's, or a session window's own. The ports of that composer hold the
// session, so a frame can never read another window's canvas, strip or pane.
func (a *App) workbenchFor(session *windowSession) *shellui.WorkbenchHost {
	if session == nil {
		return a.workspace.workbench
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
			shellui.SurfaceFiles:   func() { a.renderSidebar() },
			shellui.SurfaceOutline: func() { a.renderPanelSurface(shellui.SurfaceOutline, a.outlineView) },
			shellui.SurfaceSearch:  func() { a.renderPanelSurface(shellui.SurfaceSearch, a.features.findReplace.Render) },
			shellui.SurfaceAgent: func() {
				a.renderPanelSurface(shellui.SurfaceAgent, func() { a.agentState.host.Render() })
			},
		},
		// The canvas is laid out against the content pane the shell hands it,
		// never against the window: a zero or stale pane would otherwise let
		// feature content size itself to the whole window.
		RenderCanvas: func(pane ui.Rect, page shellui.PageSurface) {
			if session == nil {
				a.panelState.paneRect = pane
			}
			if a.workspaceRev == nil {
				a.renderEditorCanvas(pane, page, session)
				return
			}
			ui.Dynamic(func() {
				a.workspaceRev.Get()
				a.renderEditorCanvas(pane, page, session)
			})
		},
		RenderChromeSlots: a.renderChromeSlots,
		RenderTabs: func() {
			if a.tabsRev == nil {
				ui.DynamicOn(func() uint64 { return a.tabsRev.Get() }, func(uint64) {
					a.renderTabsBarFor(session)
				})
				return
			}
			ui.DynamicOn(func() uint64 { return a.tabsRev.Get() }, func(uint64) {
				if os.Getenv("TARN_THIN_TABS") == "1" {
					a.renderThinTabs()
					return
				}
				a.renderTabsBarFor(session)
			})
		},
		DrawEditorJoin: func(surface ui.Element, pageInset float32, page s.Color, radius float32) {
			a.tabs.join.Paint(surface, pageInset, page, radius)
		},
		RenderEditorHeader: func() {},
		RenderInspector:    func() { a.features.properties.RenderSidebar() },
		InspectorOpen:      func() bool { return a.features.properties != nil && a.features.properties.IsOpen() },
		RenderOverlays: func(pane ui.Rect) {
			if a.overlayRev == nil {
				a.renderOverlays(pane, session)
				return
			}
			ui.Dynamic(func() {
				a.overlayRev.Get()
				a.renderOverlays(pane, session)
			})
		},
		PanelWidth: func(width float32) { a.panelState.panelW = width },
		Actions: shellui.ActionPorts{
			SelectSurface: func(surface shellui.Surface) { a.selectPanel(surface) },
			TogglePanel: func(open bool, width float32, surface shellui.Surface) {
				a.panelState.panel, a.panelState.panelOpen, a.panelState.panelWidth = surface, open, width
				if open {
					a.panelState.panelW = width
				} else {
					a.panelState.panelW = 0
				}
				a.invalidate()
			},
			Geometry: func(open bool, width float32, surface shellui.Surface) {
				a.panelState.panel, a.panelState.panelOpen, a.panelState.panelWidth, a.panelState.panelW = surface, open, width, width
				if !open {
					a.panelState.panelW = 0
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
func (a *App) fitPanelWidth() {
	c := ui.Current()
	if a == nil || a.panelState.panelFitted || c == nil {
		return
	}
	width := c.Size().Get().Width
	if width <= 0 {
		return
	}
	a.panelState.panelWidth = initialPanelWidth(width)
	a.panelState.panelFitted = true
}

// renderPanelSurface restores the shared workspace header and footer that
// frame every sidebar feature. Feature renderers own only the panel body.
func (a *App) renderPanelSurface(surface shellui.Surface, render func()) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	name := i18n.DocumentUntitled()
	if a.root != "" {
		// The vault's own display name first, as the sidebar's brand row reads
		// it; the folder's name when the vault has none.
		name = a.vaultShownName()
	} else if path := a.activeDocumentPath(); path != "" {
		name = filepath.Base(filepath.Dir(path))
	}
	// TODO(mygo 1.0): .Width(a.panelState.panelWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(a.panelState.panelWidth), s.Height(s.Fill)).Children(func() {
		// The title band keeps clear of the window controls, which move as
		// the window enters and leaves full screen: the inset is read in the
		// style's binding rather than once for the life of the panel.
		bar := c.TitleBar()
		ui.Row().Style(s.Height(titleBand), s.NoShrink(true), s.Padding(0, 8), s.PaddingLeft(func() float32 {
			return max(float32(34), bar.Get().Left+34)
		})).DragWindow().Children(func() {
			if a.features.settings != nil && a.features.settings.Runtime().AIEnabled {
				a.panelIcon(componenticons.AI(), i18n.AiAssistant(), func() { a.selectPanel(shellui.SurfaceAgent) })
			}
		})
		ui.Row().Style(s.Height(44), s.NoShrink(true), s.Padding(0, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
			space := ui.ButtonBase().Style(s.Height(28), s.Padding(0, 4), s.Radius(6)).Label(name).Tooltip(i18n.WorkspaceLabel())
			space.Menu(func(menu *ui.Menu) {
				menu.Item(i18n.FilesOpenFolderMenu()).OnClick(func() {
					a.openFolderDialog()
				})
				menu.Item(i18n.FilesOpenFileMenu()).OnClick(func() {
					a.openFileDialog()
				})
				menu.Separator()
				menu.Item(i18n.MenuOutline()).OnClick(func() {
					a.selectPanel(shellui.SurfaceOutline)
				})
				menu.Item(i18n.MenuSearchWorkspace()).OnClick(func() {
					a.openWorkspaceSearch()
				})
				if a.features.settings != nil && a.features.settings.Runtime().AIEnabled {
					menu.Item(i18n.AiAssistant()).OnClick(func() {
						a.selectPanel(shellui.SurfaceAgent)
					})
				}
			})
			space.Children(func() {
				ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"))
					ui.Icon(componenticons.ChevronDown()).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Spacer()
			a.panelIcon(componenticons.Search(), i18n.MenuSearchWorkspace(), a.openWorkspaceSearch)
			ui.Row().Style(s.Height(28), s.Radius(8), s.Background(s.Palette.Surface), s.Align(s.Center)).Children(func() {
				a.panelIcon(componenticons.Edit(), i18n.DocumentNew(), func() {
					if a.root != "" {
						a.newFileIn(a.root)
					} else {
						a.newDoc()
					}
				})
				more := ui.ButtonBase().Style(s.Width(20), s.Height(28), s.Padding(0)).Label(i18n.DocumentNewMenu()).Tooltip(i18n.DocumentNewMenu())
				more.Menu(func(menu *ui.Menu) {
					menu.Item(i18n.FilesNewFolderMenu()).OnClick(func() {
						a.newFolderIn(a.root)
					})
				})
				more.Children(func() {
					ui.Icon(componenticons.ChevronDown()).Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
		if surface != shellui.SurfaceFiles {
			ui.Row().Style(s.Height(30), s.NoShrink(true), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
				a.panelIcon(componenticons.ChevronLeft(), i18n.FilesBackToTree(), func() { a.selectPanel(shellui.SurfaceFiles) })
			})
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			if render != nil {
				render()
			}
		})
		ui.Row().Style(s.NoShrink(true), s.Padding(0, 8, 10, 8)).Children(func() {
			a.panelIconWithColor(componenticons.Settings(), i18n.SettingsTitle(), a.openSettings, s.Palette.TextMuted)
		})
	})
}

func (a *App) panelIcon(icon *ui.SVG, label string, fn func()) {
	c := ui.Current()
	color := s.Palette.TextMuted
	if c.Theme().Dark {
		color = s.RGBA(255, 255, 255, 0.92)
	}
	a.panelIconWithColor(icon, label, fn, color)
}

func (a *App) panelIconWithColor(icon *ui.SVG, label string, fn func(), color s.Color) {
	button := ui.ButtonBase().Style(s.Width(26), s.Height(26), s.Radius(6), s.Padding(0), s.Justify(s.Center), s.Align(s.Center)).Label(label).Tooltip(label)
	if fn != nil {
		// The hover tint is a style state: it follows the pointer with no
		// per-frame read of the element.
		button.Style(s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(fn)
	}
	button.Children(func() { ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(color)) })
}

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

// pollVault applies the vault session's latest notification: the detached
// snapshot the shell renders, the external-change policy for the open note,
// and the workspace search results it carries.
func (a *App) pollVault() {
	c := ui.Current()
	if a == nil || a.workspace.vault == nil {
		return
	}
	select {
	case result := <-a.workspace.vault.Results():
		a.applyVaultResult(result)
		// The vault's next notification asks for the frame that shows it.
		c.After(time.Millisecond, a.invalidate)
	default:
	}
}

// applyVaultResult folds one session notification into the shell and reports
// whether it ran the external-change coordination. The gate is len(Changed)
// or Full, not Kind: the session's latest-only channel merges the changed
// paths of any notification it replaces into the newest one, so a refresh can
// arrive under another Kind. The gate is evaluated once so the coordination
// cannot run twice for one result.
func (a *App) applyVaultResult(result applicationvault.Result) bool {
	indexChanged := a.workspace.vaultSnapshot.IndexRevision != result.Snapshot.IndexRevision
	a.workspace.vaultSnapshot = result.Snapshot
	a.refreshSidebar()
	refresh := len(result.Changed) > 0 || result.Full
	if refresh {
		// A picture may have been replaced or a symlink retargeted; the
		// resolver's short metadata cache must not keep the old answer.
		images.InvalidateLocalMetadata()
		// The tree's thumbnails are keyed by content, so the next frame
		// re-stats them and decodes only what actually changed.
		if a.storage.thumbnails != nil {
			// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
			a.storage.thumbnails.Invalidate()
		}
		a.reconcileRefreshedDocuments(result)
	}
	if indexChanged {
		// Link styles are cached against the index revision, so a new
		// snapshot has to reach the live editor.
		a.configureActiveNote(0)
	}
	outcome := a.features.workspaceSearch.Complete(searchui.ResultSnapshotFromVault(result))
	if outcome.Kind == searchui.OutcomeNavigate {
		a.navigateIndexed(outcome.Hit.Path, outcome.Hit.Start)
	}
	return refresh
}

// View is the first window's surface. It composes the Explorer, workspace,
// inspector, and transient feature overlays through the workbench host.
func (a *App) View() { a.renderWindow(nil) }

// renderWindow draws one window. session scopes the shared workspace to what
// that window is looking at; nil is the first window, which always follows the
// workspace's active tab and owns the app-wide overlays.
func (a *App) renderWindow(session *windowSession) {
	c := ui.Current()
	if a == nil || a.workspace.workbench == nil {
		return
	}
	a.mainMu.Lock()
	defer a.mainMu.Unlock()
	// The frame's session is the window's one source: the workbench ports were
	// built for it. a.windowing.viewing stays set for the app's document commands while
	// this frame builds, and is restored before any other window draws.
	previous := a.windowing.viewing
	a.windowing.viewing = session
	defer func() { a.windowing.viewing = previous }()
	// The menu bar belongs to the app, so it follows the document the keyboard
	// acts on rather than the window whose frame happens to be building.
	a.syncNativeNoteCommands()
	if !a.windowHasContent(session) {
		return
	}
	// Escape closes what is open, in the order the old frame checked its
	// owners; 1.0 takes the key for as long as the view lasts, so the state
	// that decides whether it acts is read when the key is pressed.
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.windowing.windows != nil && a.windowing.windows.HasModal() {
			if a.windowing.windows.HandleEscape() {
				a.invalidate()
			}
		}
		if a.surfaces.navIconPicker != nil && a.surfaces.navIconPicker.IsOpen() {
			a.surfaces.navIconPicker.Close()
		}
		if a.features.properties != nil &&
			(a.features.properties.EditingKey() != "" || a.features.properties.IsSourceMode()) {
			switch {
			case a.features.properties.EditingKey() != "":
				a.features.properties.CancelEdit()
				a.invalidate()
			case a.features.properties.IsSourceMode():
				a.features.properties.ReturnToProperties()
				a.invalidate()
			}
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyO, func() {
		if !a.hasModalKeyboardOwner() {
			a.openWorkspaceSearch()
		}
	})
	if a.tickWindow(session) {
		a.tickSharedState()
	}
	root := c.Root()
	root.ObserveInput(func(ev ui.InputEvent) {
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
			a.cursor.hidden = true
			// The event carries no timestamp in 1.0: the window's clock is
			// the one the frame's deadline is compared against.
			a.cursor.until = c.Now().Add(1500 * time.Millisecond)
		}
	})
	if a.cursor.hidden && !c.Now().Before(a.cursor.until) {
		a.cursor.hidden = false
	}
	// The hidden pointer is a presentation option as well: while it is hidden
	// the editor must not request its own I-beam cursor, which would win over
	// the window's hidden one. Configuration changes with the transient state.
	if commands := a.noteEditor(); commands != nil && commands.PresentationCommands() != nil {
		if commands.PresentationCommands().Settings().HideMouseCursor != a.cursor.hidden {
			a.configureActiveNote(0)
		}
	}
	if session == nil {
		a.fitPanelWidth()
	}
	// The strip fills the join while it draws; the editor surface reads it
	// later in this same frame. A window that draws no joined strip leaves it
	// empty rather than inheriting the last frame's.
	a.tabs.join = tabsui.Join{}
	// The document's chrome layer opens before anything in the window builds,
	// so every menu, popover and tooltip opened later paints above the whole
	// zlayers ladder; its own children are ordered by that ladder.
	zlayers.Begin()
	defer zlayers.End()
	renderWorkbench := func(kind shellui.PageKind) {
		a.pageOverride = &kind
		a.workbenchFor(session).Render()
		a.pageOverride = nil
	}
	if a.editorVisible == nil {
		renderWorkbench(a.pageSurface(session).Kind)
	} else {
		ui.Show(a.editorVisible,
			func() { renderWorkbench(shellui.PageEditor) },
			func() { renderWorkbench(shellui.PageHome) })
	}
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
	return a.windowing.win == nil || a.windowing.win.IsDestroyed()
}

// tickSharedState advances everything the app owns rather than one window.
func (a *App) tickSharedState() {
	c := ui.Current()
	a.ensureVaultSession()
	if a.workspace.vault != nil {
		a.workspace.vaultSnapshot = a.workspace.vault.Snapshot()
		if !a.workspace.vaultSnapshot.Ready {
			// An index still building asks for the frame that shows it ready.
			c.After(50*time.Millisecond, a.invalidate)
		}
	}
	// A rename interrupted by a crash leaves a journal in the vault. It is
	// resolved once the index is ready, off this frame, just before the
	// library built from that index is shown.
	a.startTypeRenameRecovery()
	a.pollVault()
	a.maybeSavePlaces(time.Now())
	a.documentTick()
	a.refreshLibrary()
	a.linkIndexTick()
}

func (a *App) hasModalKeyboardOwner() bool {
	return a != nil && ((a.windowing.windows != nil && a.windowing.windows.HasModal()) ||
		(a.features.workspaceSearch != nil && a.features.workspaceSearch.IsOpen()) ||
		(a.features.properties != nil && (a.features.properties.EditingKey() != "" || a.features.properties.IsSourceMode())) ||
		(a.surfaces.navIconPicker != nil && a.surfaces.navIconPicker.IsOpen()))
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
	if root == "" || (a.workspace.vault != nil && filepath.Clean(a.workspace.vaultSnapshot.Root) == filepath.Clean(root)) {
		return
	}
	if a.workspace.vault != nil {
		old := a.workspace.vault
		a.workspace.vault = nil
		go old.Close()
	}
	session, err := applicationvault.NewVaultSession(root, applicationvault.SessionDependencies{
		NewIndex: a.newVaultIndex, NewCatalog: a.newVaultCatalog,
		NewWatcher: a.newWatcher, SearchReconciler: a.vaultSearchReconciler,
	})
	if err != nil {
		a.notice(err.Error())
		return
	}
	a.workspace.vault = session
	a.workspace.vaultSnapshot = session.Snapshot()
	go func() {
		<-session.Ready()
		a.onMain(func() {
			if a.workspace.vault != session {
				return
			}
			a.workspace.vaultSnapshot = session.Snapshot()
			a.refreshSidebar()
			a.invalidate()
		})
	}()
	if a.storage.directoryCatalog != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.storage.directoryCatalog.Invalidate()
	}
	if a.surfaces.quickOpen != nil {
		a.surfaces.quickOpen.SetVault(session)
	}
}

// pageSurface decides the page area once per frame. The shell reads it to
// dress the page and hands the same value to the canvas, which switches on it;
// no other code may choose a card from home.visible, root or the image
// document. The overview is the only cardless kind, and it needs a vault to
// land on. An image document is content, not an overview: while one is showing
// the page stays an editor page even when a collection click has just set
// home.visible, which is the state that used to leave the viewer full-bleed on
// the home canvas.
func (a *App) pageSurface(session *windowSession) shellui.PageSurface {
	if a == nil {
		return shellui.PageSurface{}
	}
	page := shellui.PageSurface{Flat: a.panelState.flat}
	if session == nil && a.root != "" && a.home.visible && !a.imageDocumentOpen() {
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
	if a.features.properties != nil && a.features.properties.IsOpen() {
		return i18n.PropertyHide()
	}
	return i18n.PropertyShowPanel()
}

// toggleInspector is the one action both placements dispatch. The properties
// host owns the open state; opening also re-projects the active document, and
// closing leaves the feature's drafts untouched, as its own Close does.
func (a *App) toggleInspector() {
	if a == nil || a.features.properties == nil {
		return
	}
	if a.features.properties.IsOpen() {
		a.features.properties.Close()
	} else {
		a.features.properties.Open()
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
	if a.pageOverride != nil {
		page.Kind = *a.pageOverride
	}
	panelWidth := a.panelState.panelWidth
	if panelWidth <= 0 {
		panelWidth = panelWidthCeiling
	}
	mode, accent := uint8(0), "red"
	windowBlur, windowOpacity := false, float32(0.7)
	if a.features.settings != nil {
		appearance := a.features.settings.Runtime().Appearance
		mode, accent = uint8(appearance.Theme), appearance.AccentID
		windowBlur, windowOpacity = appearance.WindowBlur, float32(appearance.WindowOpacity)
	}
	toggleIcon, toggleTooltip := componenticons.PanelLeftOpen(), i18n.AiSidebarShow()
	if a.panelState.panelOpen {
		toggleIcon, toggleTooltip = componenticons.PanelLeftClose(), i18n.AiSidebarHide()
	}
	return shellui.Frame{
		PanelOpen: a.panelState.panelOpen, PanelWidth: panelWidth, PanelMinWidth: 152,
		PanelMaxWidth: 440, PanelFoldAt: 120, PanelOpenAt: 36,
		PanelResizeTop: 88,
		// One value, dressed by the shell and switched on by the canvas: the
		// overview is the only cardless kind, and it still draws the strip on
		// the editor's line because the flat dressing travels with it.
		Page:        page,
		TabsOutside: page.Kind == shellui.PageEditor || !a.panelState.tabsInside,
		Surface:     a.shellSurface(),
		Window:      a.windowOf(session), HideMouseCursor: a.cursor.hidden,
		CursorUntil:      a.cursor.until,
		PanelToggleLabel: i18n.SidebarLabel(), PanelToggleHint: toggleTooltip, PanelToggleIcon: toggleIcon,
		InspectorTogglePlacement: activeInspectorTogglePlacement(),
		InspectorToggleLabel:     i18n.PropertyPanelLabel(),
		InspectorToggleHint:      a.inspectorToggleHint(),
		InspectorToggleIcon:      componenticons.PanelRightMark(),
		InspectorWidth:           propertypanel.SheetWidth,
		ThemeMode:                mode, AccentID: accent,
		WindowBlur: windowBlur, WindowOpacity: windowOpacity,
		Font: chromeFont(a.fontChoice()),
	}
}

// chromeFont is the face the workbench chrome is set in: the user's pick when
// one is saved, else the document face the app ships, so the sidebar, the
// tabs and the menus speak the same type as the page.
func chromeFont(font config.Font) string {
	if face := font.Chrome.Family; face != "" {
		return face
	}
	return fonts.Family
}

// fontChoice is the app-wide type preference: which family and weight each
// slot draws in. Zero values keep the shipped type.
func (a *App) fontChoice() config.Font {
	if a == nil || a.features.settings == nil {
		return config.Font{}
	}
	return a.features.settings.Runtime().Font
}

func (a *App) shellSurface() shellui.Surface {
	if a == nil {
		return shellui.SurfaceFiles
	}
	return a.panelState.panel
}

// renderWorkspace projects the workspace into a window. The first window
// follows the shared session (focus and split gestures included); a second
// window renders the tab its session shows and keeps pane clicks to itself, so
// it never moves the source window's focus.
func (a *App) renderWorkspace(session *windowSession) {
	if a.workspaceRev == nil {
		a.renderWorkspaceNow(session)
		return
	}
	ui.Dynamic(func() {
		a.workspaceRev.Get()
		if a.workspace.host == nil || a.workspace.session == nil {
			return
		}
		a.renderWorkspaceNow(session)
	})
}

func (a *App) renderWorkspaceNow(session *windowSession) {
	if session == nil {
		a.workspace.host.RenderSession(a.workspace.session, a.workspace.state,
			func(pane workspace.PaneID) { a.workspace.activePane = pane },
			func(state workspace.State) { a.workspace.state = state; a.invalidate() },
		)
		return
	}
	state := a.workspace.state
	if session.Tab != "" {
		state.ActiveTab = session.Tab
	}
	a.workspace.host.Render(state, func(action workspaceui.Action) {
		switch action.Kind {
		case workspaceui.FocusPane:
			session.Pane = action.PaneID
		case workspaceui.SplitRatioChanged:
			if a.workspace.session != nil {
				if err := a.workspace.session.SetSplitRatio(action.TabID, action.SplitPath, action.Ratio); err == nil {
					a.workspace.state = a.workspace.session.Snapshot()
				}
			}
		}
	})
}

// renderEditorCanvas draws the canvas content of the window being drawn. pane is
// the content pane the shell laid the canvas out in; the home grid takes its
// width from it so it never has to guess a width of its own.
func (a *App) renderEditorCanvas(pane ui.Rect, page shellui.PageSurface, session *windowSession) {
	a.panelState.drawnPage = page
	// The page value is the only answer to "overview or editor?" on this
	// frame. The overview is drawn when that value says home; it is not
	// re-decided here from home.visible and root, which is how the chrome and
	// the content drifted apart before.
	if page.Kind == shellui.PageHome {
		a.renderCollectionHome(pane)
		return
	}
	// An image tab draws the viewer itself, header included, in whichever
	// window shows it. The focused-pane viewer belongs to the first window
	// only, which imageDocumentOpen already accounts for.
	if a.imageDocumentOpen() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(editorHeaderH), s.NoShrink(true)).Children(func() {
				a.renderEditorHeader(page.Flat)
			})
			a.renderWorkspace(session)
		})
		return
	}
	a.configureEditorTopInset()
	if !page.Flat {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(editorHeaderH), s.NoShrink(true)).Children(func() {
				a.renderEditorHeader(false)
			})
			a.renderWorkspace(session)
		})
		return
	}
	// Flat mode keeps the same page header as the card: the strip is tabs
	// only, and the header floats over the page in both layouts.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(editorHeaderH), s.NoShrink(true)).Children(func() {
			a.renderEditorHeader(true)
		})
		a.renderWorkspace(session)
	})
}

// editorEdge blurs the page's top where it is cut: the material keeps its own
// pixels and only loses its focus, which is what the paper under the floating
// header asks for. The band is the eye-tuned graded blur, not a mask, so the
// page's scrollbar is kept by what the strip leaves out rather than by a
// unioned keep-out mask.
func (a *App) editorEdge(page ui.Rect, scrollY float32) {
	if _, ok := a.editorScrollEdge(scrollY); !ok {
		a.panelState.editorEdgeValid = false
		return
	}
	a.panelState.editorEdgePage, a.panelState.editorEdgeScroll, a.panelState.editorEdgeValid = page, scrollY, true
}

// editorScrollEdge is the page's cut-edge treatment, or false when the setting
// keeps it off. It is split out so a render of the page's edge and the editor
// use one config, not two.
func (a *App) editorScrollEdge(scrollY float32) (edgefade.ScrollEdge, bool) {
	if a == nil || !a.headerFadeEnabled() {
		return edgefade.ScrollEdge{}, false
	}
	return edgefade.ScrollEdge{
		Edges:     edgefade.Edges{Top: true},
		Treatment: edgefade.Blur,
		Reach:     edgefade.FadeReach,
		Header:    editorHeaderH,
		ScrollY:   scrollY,
		// The page paints its own scrollbar inside the strip's box, so the
		// strip stops short of the bar's right-edge band.
		KeepOut: edgefade.BarKeepOut,
		Cache:   &a.panelState.headerFadeCache,
		// The page's edge is the outermost layer of the document, so it is
		// painted in the overlay stack above the blocks' chrome; its clip
		// keeps the card's rounded top corners at the page's own radius.
		Radius: appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth),
	}, true
}

func (a *App) headerFadeEnabled() bool {
	if a == nil || a.features.settings == nil {
		return false
	}
	return a.features.settings.Runtime().Appearance.HeaderFade
}

func (a *App) editorSurfaceTint() s.Color {
	// The flat editor surface is its own layer above the window material. Its
	// treatment stays fixed; WindowOpacity belongs to the window backdrop.
	c := ui.Current()
	return shellui.WindowBackground(c.Theme().Dark)
}

func (a *App) renderEditorHeader(flat bool) {
	a.renderEditorHeaderFor(flat, a.windowing.viewing)
}

// renderEditorHeaderFor draws the document header for the window whose session
// built it. Header buttons run on input, after the frame that drew them: the
// captured session keeps Save, Export and Info on that window's document.
func (a *App) renderEditorHeaderFor(flat bool, session *windowSession) {
	if a == nil {
		return
	}
	noteeditor.RenderHeader(a.editorHeaderModel(flat), func(action noteeditor.HeaderAction) {
		a.withSession(session, func() { a.dispatchEditorHeader(action) })
	})
}

// renderEditorHeaderOverlay floats the document header over the page's top
// band. The strip is transparent on purpose: the graded blur behind it is the
// separation, and a fill or a hairline would be a second one laid over the
// pixels the blur just softened. The header is always there, so the note's
// location stays readable while the note scrolls under it.
func (a *App) renderEditorHeaderOverlay(pane ui.Rect) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	// The header floats over the page's cut edge, so it is page chrome above
	// that edge: both are in the window's overlay stack, and the ladder puts
	// the header one rung above the edge it sits on. It gets a page box of
	// its own, clipped to the canvas, so the clip is the same one the page
	// gives its blocks and no block rung can paint over the header.
	// The editor's own page rect, reported by its draw. The top edge and the
	// header share this one page box, so the edge cannot paint over the header
	// and the header cannot land in the tab band; a frame before the draw
	// falls back to the canvas pane.
	page := pane
	if a.panelState.editorEdgeValid {
		page = a.panelState.editorEdgePage
	}
	if page.Y <= 0 {
		page.Y = titleBand
	}
	zlayers.OpenPage(page, appearance.ConcentricRadius(appearance.CardRadius, appearance.CardBorderWidth))
	defer zlayers.ClosePage()
	if a.panelState.editorEdgeValid {
		if edge, ok := a.editorScrollEdge(a.panelState.editorEdgeScroll); ok {
			zlayers.Build(zlayers.PageScrollEdge, func() { edge.PaintBand(page) })
		}
	}
	zlayers.Build(zlayers.PageChrome, func() {
		bar := ui.Box().Style(s.Position(s.Absolute), s.Left(page.X), s.Top(page.Y), s.Width(page.W), s.Height(editorHeaderH))
		bar.Children(func() { a.renderEditorHeader(a.panelState.flat) })
	})
}

func (a *App) editorHeaderModel(flat bool) noteeditor.HeaderModel {
	snapshot := a.documentSnapshot()
	path := snapshot.Path
	if a.imageDocumentOpen() {
		path = a.imageDocumentPath()
	}
	label := path
	if path == "" {
		label = i18n.DocumentUntitled()
	} else if a.root != "" {
		if relative, err := filepath.Rel(a.root, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			label = filepath.ToSlash(relative)
		}
	}
	mode := ""
	if commands := a.noteEditor(); commands != nil && commands.ModalCommands() != nil {
		mode = commands.ModalCommands().ModeLabel()
	}
	items := []string{i18n.DocumentPathValue(label)}
	// A picture has no characters or lines to count; only its path and its
	// file's modification time are true of it.
	if !a.imageDocumentOpen() {
		chars := utf8.RuneCountInString(snapshot.Source)
		lines := strings.Count(snapshot.Source, "\n") + 1
		items = append(items, i18n.DocumentCharacterLineCount(chars, lines))
	}
	if info, err := os.Stat(path); err == nil {
		items = append(items, i18n.DocumentModifiedAt(info.ModTime()))
	}
	model := noteeditor.HeaderModel{
		Flat:       flat,
		PanelWidth: a.panelState.panelW, HeaderHeight: titleBand,
		Path: label, HasPrevious: a.activeHistory() != nil && a.activeHistory().CanMove(-1),
		HasNext:       a.activeHistory() != nil && a.activeHistory().CanMove(1),
		ImageDocument: a.imageDocumentOpen(), Mode: mode, Status: a.statusLine.text,
		Dirty: snapshot.Dirty, Properties: a.features.properties != nil && a.features.properties.Enabled(),
		CanExport: path != "" && !a.imageDocumentOpen() && doctypes.IsMarkdownPath(path),
		InfoItems: items, HasFile: path != "",
	}
	if activeInspectorTogglePlacement() == shellui.InspectorTogglePageHeader {
		model.InspectorToggle = func() {
			shellui.RenderInspectorToggle(shellui.InspectorToggleOptions{
				Label:   i18n.PropertyPanelLabel(),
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
		if a.documents.save != nil {
			a.documents.save.Save()
		}
	case noteeditor.HeaderOpenProperties:
		if a.features.properties != nil {
			a.features.properties.Open()
			a.invalidate()
		}
	case noteeditor.HeaderToggleInspector:
		a.toggleInspector()
	case noteeditor.HeaderRevealFile:
		if path := a.activeDocumentPath(); path != "" {
			mygo.Shell.ShowItemInFolder(path)
		}
	case noteeditor.HeaderExportMarkdown:
		if a.dialogs.exportHost != nil {
			a.dialogs.exportHost.Select(dialogsui.ExportMarkdown)
		}
	case noteeditor.HeaderExportHTML:
		if a.dialogs.exportHost != nil {
			a.dialogs.exportHost.Select(dialogsui.ExportHTML)
		}
	case noteeditor.HeaderExportPDF:
		if a.dialogs.exportHost != nil {
			a.dialogs.exportHost.Select(dialogsui.ExportPDF)
		}
	case noteeditor.HeaderOpenHistory:
		if commands := a.noteEditor(); commands != nil {
			if entries, err := commands.ListHistory(a.documentPath()); err == nil {
				a.dialogs.documentDialogs.OpenHistory(a.documentPath(), entries)
			}
		}
	case noteeditor.HeaderOpenRecovery:
		if commands := a.noteEditor(); commands != nil {
			if drafts, err := commands.ListDrafts(); err == nil {
				a.dialogs.documentDialogs.OpenRecovery(drafts)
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
			a.notice(i18n.DocumentCopiedPath())
		}
	}
	a.invalidate()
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

// homePageMargin is the overview page's side margin, either side of the grid.
const homePageMargin float32 = 24

// renderCollectionHome draws the overview of the selected collection. It is
// not a tab: the tab strip stays visible above it and no tab is active.
func (a *App) renderCollectionHome(pane ui.Rect) {
	c := ui.Current()
	if a == nil || c == nil {
		return
	}
	collection, _ := a.activeCollectionModel()
	cards, count, revision := a.homeCardList()
	mode := vaulthome.Grid
	if a.home.mode == int(vaulthome.List) {
		mode = vaulthome.List
	}
	// The page is named the way the type's sidebar row is: a renamed type
	// keeps one name wherever the reader meets it.
	title := a.typeLabel(collection)
	// The tree's own judgment of where a drag in flight would land, only
	// while the tree is the panel showing: a stale answer from a panel
	// since swapped would shrink copies over a sidebar that is not there.
	folderDrop := ""
	if a.panelState.panelOpen && a.panelState.panel == shellui.SurfaceFiles {
		folderDrop = a.sidebar.drop.OverPath
	}
	model := vaulthome.ViewModel{
		Title: title, CountLabel: i18n.WorkspaceNoteCount(count),
		// The shell measured the content pane; the grid lays out against it
		// instead of measuring its own page, which is zero until the first
		// frame has been laid out.
		Width: max(pane.W-2*homePageMargin, 0),
		Mode:  mode, Search: a.home.search, Scroll: a.home.scroll, ScrollIndicator: &a.home.scrollIndicator,
		Grid:              &a.home.grid,
		ScrollEdge:        a.headerFadeEnabled(),
		SearchPlaceholder: i18n.CollectionSearchPlaceholder(),
		Cards:             cards,
		Revision:          revision,
		EmptyTitle:        i18n.CollectionEmptyTitle(),
		EmptyMessage:      i18n.CollectionEmptyMessage(),
		NewLabel:          i18n.CollectionNewNote(),
		OpenLabel:         i18n.CollectionOpenFile(),
		MoveFolders:       a.moveVaultFolders,
		FolderDrop:        folderDrop,
	}
	vaulthome.Render(model, func(action vaulthome.Action) {
		switch action.Kind {
		case vaulthome.OpenNote:
			if absolute, ok := a.absoluteVaultPath(action.Path); ok {
				a.openNoteInTab(absolute)
			}
		case vaulthome.CopyPath:
			a.copyVaultPath(action.Path)
		case vaulthome.CopyLink:
			a.copyVaultLink(action.Path, action.Label)
		case vaulthome.Reveal:
			a.revealInSidebar(action.Path)
		case vaulthome.MoveInto:
			a.moveVaultItem(action.Path, action.TargetPath)
		case vaulthome.Trash:
			a.trashVaultItem(action.Path)
		case vaulthome.SetGrid:
			a.home.mode = int(vaulthome.Grid)
			a.invalidate()
		case vaulthome.SetList:
			a.home.mode = int(vaulthome.List)
			a.invalidate()
		case vaulthome.SearchChanged:
			a.home.search = action.Query
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			a.home.scroll = ui.NewScrollState()
			a.home.grid = vaulthome.GridState{}
			a.invalidate()
		case vaulthome.NewNote:
			if a.root != "" {
				a.newFileIn(a.activeDirectory())
			} else {
				a.newDoc()
			}
		case vaulthome.OpenFile:
			a.openFileDialog()
		}
	})
}

// editorFontFamily is the face the document is set in. The user's choice, when
// one is saved, leads the list because the app can register that family
// itself; the platform chain behind it still catches the glyphs the chosen
// face lacks. Each platform gets the family its system draws Chinese in well;
// the comma list is a fallback chain, so a machine without the first family
// still lands on something sane.
//
// The system default on Windows is Segoe UI, whose Chinese falls through to
// Microsoft YaHei with Latin metrics that read heavy next to it. Noto Sans SC
// (思源黑体) keeps the Latin and Han shapes on one skeleton and ships in the
// weights the heading scale asks for.
func editorFontFamily(font config.Font) string {
	if family := font.Document.Family; family != "" {
		return family + ", " + platformEditorFontFamily()
	}
	return platformEditorFontFamily()
}

func platformEditorFontFamily() string {
	switch runtime.GOOS {
	case "darwin":
		return "HarmonyOS Sans SC, PingFang SC, Noto Sans SC, Helvetica Neue, sans-serif"
	case "windows":
		return "HarmonyOS Sans SC, Noto Sans SC, Microsoft YaHei UI, Segoe UI, sans-serif"
	default:
		return "HarmonyOS Sans SC, Noto Sans CJK SC, Source Han Sans SC, sans-serif"
	}
}

// editorMonoFamily is the face for code, inline code and tables' monospaced
// cells. The user's choice leads when one is saved; the platform lists are the
// terminals developers already have open.
func editorMonoFamily(font config.Font) string {
	if family := font.Code.Family; family != "" {
		return family + ", " + platformEditorMonoFamily()
	}
	return platformEditorMonoFamily()
}

func platformEditorMonoFamily() string {
	switch runtime.GOOS {
	case "darwin":
		return "SF Mono, Menlo, JetBrains Mono, monospace"
	case "windows":
		return "Cascadia Mono, JetBrains Mono, Consolas, monospace"
	default:
		return "JetBrains Mono, Cascadia Mono, DejaVu Sans Mono, monospace"
	}
}

// These dimensions are part of the existing canvas design. Keep them in the
// shell geometry while the app and editor surface are composed by separate
// packages.
const (
	canvasPadding float32 = 8
	cardBorder    float32 = 1
	editorHeaderH float32 = appearance.ChromeBand
	// titleBand is the strip the traffic lights live in. It stays a chrome
	// band however far down the buttons are placed, so putting them on the tab
	// strip's centre line does not grow the rows that keep clear of them.
	titleBand float32 = appearance.ChromeBand
)

// editorHeader is retained as the narrow callback used by hosted image
// documents. The implementation is the same header rendered by the note
// canvas, so both content types keep the same controls and dimensions.
func (a *App) editorHeader() { a.renderEditorHeader(false) }

func (a *App) headerH() float32 {
	return editorHeaderH
}

// canvasLeft follows the card as the context panel opens and closes, while
// reserving the traffic-light inset when the panel is folded.
func (a *App) canvasLeft() float32 {
	c := ui.Current()
	if a == nil || a.panelState.flat {
		return 0
	}
	left := float32(canvasPadding)
	if a.panelState.panelWidth <= 0 || c == nil {
		return left
	}
	openness := a.panelState.panelW / a.panelState.panelWidth
	if openness > 1 {
		openness = 1
	}
	if openness < 0 {
		openness = 0
	}
	if extra := c.TitleBar().Get().Left - 56; extra > 0 {
		left += extra * (1 - openness)
	}
	return left
}

// renderChromeSlots hands the title band's app slots to the framework. The
// left toggle is a leading slot; it right-aligns inside the zone so the
// control keeps its place at the sidebar's edge.
func (a *App) renderChromeSlots(g layout.Output) {
	icon, tooltip := componenticons.PanelLeftOpen(), i18n.AiSidebarShow()
	if a.panelState.panelOpen {
		icon, tooltip = componenticons.PanelLeftClose(), i18n.AiSidebarHide()
	}
	slot := contract.Slot{
		ID:   "panel-toggle",
		Size: contract.SlotSize{Flex: true},
		View: func(r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			button := shellui.RenderPanelToggleContent(shellui.PanelToggleContent{
				Label: i18n.SidebarLabel(), Tooltip: tooltip, Icon: icon,
				OnClick: func() {
					if w := a.workbenchFor(nil); w != nil {
						w.TogglePanel()
					}
				},
			})
			x := r.X + r.W - appearance.ToggleSize - shellui.PanelToggleInset()
			if x < r.X {
				x = r.X
			}
			button.Style(s.Position(s.Absolute), s.Left(x), s.Top(r.Y+(r.H-appearance.ToggleSize)/2))
		},
	}
	titlebar.RenderSlots(g, []contract.Slot{slot}, nil, nil)
}
