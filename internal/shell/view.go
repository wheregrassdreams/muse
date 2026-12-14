package shell

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/fonts"
	propertypanel "github.com/wheregrassdreams/tarn/internal/shell/features/properties"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	"github.com/wheregrassdreams/tarn/internal/shell/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/window"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"github.com/wheregrassdreams/tarn/markdown/images"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"path/filepath"
	"time"
)

// initializeWindow is the single composition point for feature surfaces: window
// owns the shell frame and translates its UI actions, App supplies renderers and
// capabilities. Every window composes its own frame host, so its ports close over
// the session they draw for.
func (a *App) initializeWindow() {
	if a == nil {
		return
	}
	a.workspace.windowHost = a.newWindowHost(nil)
}

// windowHostFor returns the frame composer of the window being drawn: the first
// window's, or a session window's own. The ports of that composer hold the
// session, so a frame can never read another window's canvas, strip or pane.
func (a *App) windowHostFor(session *window.Session) *window.FrameHost {
	if session == nil {
		return a.workspace.windowHost
	}
	if session.Host == nil {
		session.Host = a.newWindowHost(session)
	}
	return session.Host
}

func (a *App) newWindowHost(session *window.Session) *window.FrameHost {
	host := window.NewFrameHost(window.Composition{
		Frame:   func() window.Frame { return a.windowFrame(session) },
		Sidebar: a.sidebarHostConfig(),
		Surfaces: map[window.Surface]window.SurfaceRenderer{
			window.SurfaceFiles:   func() { a.renderSidebar(session) },
			window.SurfaceOutline: func() { a.renderPanelSurface(window.SurfaceOutline, a.outlineView) },
			window.SurfaceSearch:  func() { a.renderPanelSurface(window.SurfaceSearch, a.features.findReplace.Render) },
			window.SurfaceAgent: func() {
				a.renderPanelSurface(window.SurfaceAgent, func() { a.agentState.host.Render() })
			},
		},
		// The canvas is laid out against the content pane layout.Output gives
		// the frame it composes in, never against the window: a zero or stale
		// pane would otherwise let feature content size itself to the whole
		// window.
		ContentBounds: func(content ui.Rect) {
			// A zero box is a frame with no content on screen (a closing window,
			// the canvas scope not yet laid out): keep the last real content
			// rather than lose the anchor it gave.
			if session == nil && content.W > 0 && content.H > 0 {
				a.panelState.paneRect = content
			}
		},
		RenderCanvas: func(pane ui.Rect, surface window.MainSurface) {
			if a.workspaceRev == nil {
				a.renderEditorCanvas(pane, surface, session)
				return
			}
			ui.Dynamic(func() {
				a.workspaceRev.Get()
				a.renderEditorCanvas(pane, surface, session)
			})
		},
		RenderTabs: func() {
			a.renderTabsBarFor(session)
		},
		RenderInspector:    func() { a.features.properties.RenderSidebar() },
		InspectorOpen:      func() bool { return a.features.properties != nil && a.features.properties.IsOpen() },
		InspectorPlacement: activeInspectorTogglePlacement,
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
		Actions: window.ActionPorts{
			SelectSurface: func(surface window.Surface) { a.selectPanel(surface) },
			Geometry: func(open bool, width float32, surface window.Surface) {
				// One call per completed gesture, never per move: persist the
				// sidebar's live state, which this window's host owns.
				a.persistSidebar(open, width)
			},
			OpenSettings:    a.openSettings,
			ToggleInspector: a.toggleInspector,
		},
	})
	// The surface is the host's; the app seeds the opening value once, from
	// the same union the window starts on. Every later switch is a host call.
	if sidebarHost := host.SidebarHost(); sidebarHost != nil {
		sidebarHost.SetSurface(sidebar.Leading, window.SurfaceFiles)
	}
	// One retained title band per window: the app owns the readers, the window
	// owns the slots and the strip, and both read their rects from this host.
	host.SetChrome(a.newChromeHost(host, session))
	return host
}

// persistSidebar writes the window's settled sidebar state. It is the one
// persistence point; drags report once, at release.
func (a *App) persistSidebar(open bool, width float32) {
	if a == nil || a.features.settings == nil {
		return
	}
	a.features.settings.SaveSidebar(open, float64(width))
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
// inspector, and transient feature overlays through the window host.
func (a *App) View() { a.renderWindow(nil) }

// renderWindow draws one window. session scopes the shared workspace to what
// that window is looking at; nil is the first window, which always follows the
// workspace's active tab and owns the app-wide overlays.
func (a *App) renderWindow(session *window.Session) {
	c := ui.Current()
	if a == nil || a.workspace.windowHost == nil {
		return
	}
	a.mainMu.Lock()
	defer a.mainMu.Unlock()
	// The frame's session is the window's one source: the window ports were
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
	// The window is building from here to the end of the frame: a refresh
	// asked for from inside it must not write the revision that would re-run
	// the scope being made. The guard covers the overlays too, whose scopes
	// read a revision the build itself sets.
	defer a.beginBuild()()
	// The document's chrome layer opens before anything in the window builds,
	// so every menu, popover and tooltip opened later paints above the whole
	// zlayers ladder; its own children are ordered by that ladder.
	zlayers.Begin()
	defer zlayers.End()
	renderMain := func(kind window.Mode) {
		a.override = &kind
		a.windowHostFor(session).Render()
		a.override = nil
	}
	if a.editorVisible == nil {
		renderMain(a.mainSurface(session).Kind)
	} else {
		ui.Show(a.editorVisible,
			func() { renderMain(window.Document) },
			func() { renderMain(window.Overview) })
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
func (a *App) tickWindow(session *window.Session) bool {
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

// windowFrame describes the chrome of the window being drawn. Most of it is
// the app's (the panel, the theme, the tab style); the window and the main
// surface are the session's, because a second window shows a note rather than
// the shared overview and its controls belong to itself.
func (a *App) windowFrame(session *window.Session) window.Frame {
	if a == nil {
		return window.Frame{}
	}
	surface := a.mainSurface(session)
	if a.override != nil {
		surface.Kind = *a.override
	}
	mode, accent := uint8(0), "red"
	windowBlur, windowOpacity := false, float32(0.7)
	if a.features.settings != nil {
		appearance := a.features.settings.Runtime().Appearance
		mode, accent = uint8(appearance.Theme), appearance.AccentID
		windowBlur, windowOpacity = appearance.WindowBlur, float32(appearance.WindowOpacity)
	}
	toggleIcon, toggleTooltip := componenticons.PanelLeftOpen(), i18n.AiSidebarShow()
	openIcon, openTooltip := componenticons.PanelLeftClose(), i18n.AiSidebarHide()
	return window.Frame{
		// One value, dressed by the shell and switched on by the canvas: the
		// overview is the only cardless kind, and it still draws the strip on
		// the editor's line because the flat dressing travels with it.
		Main:        surface,
		TabsOutside: surface.Kind == window.Document || !a.panelState.tabsInside,
		Window:      a.windowOf(session), HideMouseCursor: a.cursor.hidden,
		CursorUntil:      a.cursor.until,
		PanelToggleLabel: i18n.SidebarLabel(), PanelToggleHint: toggleTooltip, PanelToggleIcon: toggleIcon,
		PanelToggleHintOpen: openTooltip, PanelToggleIconOpen: openIcon,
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

// chromeFont is the face the window chrome is set in: the user's pick when
// one is saved, else the document face the app ships, so the sidebar, the
// tabs and the menus speak the same type as the document.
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

// shellSurface is the surface the window being drawn (or the focused one)
// shows. The host owns it, so there is no second value for a switch to leave
// behind.
func (a *App) shellSurface() window.Surface {
	if h := a.sidebarHost(a.activeSession()); h != nil {
		if surface, ok := h.Surface(sidebar.Leading).(window.Surface); ok {
			return surface
		}
	}
	return window.SurfaceFiles
}

// activeSession is the window the app's non-frame queries act for: the one
// whose frame is building, else the focused one. nil is the first window.
func (a *App) activeSession() *window.Session {
	if a == nil {
		return nil
	}
	if a.windowing.viewing != nil {
		return a.windowing.viewing
	}
	return a.windowing.focused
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
