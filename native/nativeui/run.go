package nativeui

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	documentsave "muse/application/document"
	"muse/fontlab"
	"muse/fonts"
	"muse/locales"
	noteeditor "muse/nativeui/workbench/features/editor/surface"
	searchui "muse/nativeui/workbench/features/search/workspace"
	"muse/nativeui/workbench/features/settings"
	keys "muse/nativeui/workbench/framework/keys"
	shellui "muse/nativeui/workbench/framework/shell"
	"muse/stylelab"
)

// Run is the native executable's compatibility entry. Runtime lifecycle and
// window policy live in shell.Runtime; this function supplies the product
// composition and startup automation.
func Run(deps Dependencies) error {
	// The document face has to be in the engine before the first window asks
	// it for text metrics. The lab's candidates join it on the same terms, and
	// only when this launch asked for the comparison.
	fonts.Register()
	fontlab.Register()
	a := NewWithDependencies(deps)
	closeGate := &shellui.CloseGate{}
	runtime := shellui.NewRuntime(shellui.RuntimeOptions{
		Name: "Muse", Title: "Muse", Width: 1200, Height: 800,
		MinWidth: 720, MinHeight: 480, BackgroundColor: "light-dark(#f5f5f5, #1a1a1a)",
		StateKey: "muse-native", Transparent: true, Vibrancy: mygo.VibrancyAcrylic,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 44,
		// The buttons sit on the tab strip's centre line: the strip band is 44
		// and the active tab is 32 high, so its centre is 26 down. That is the
		// relation Craft uses, and it stops the light row from reading a few
		// points above the tabs.
		TrafficLightPosition: &mygo.Point{X: 12, Y: 18},
		// The strip's centre line, correction included: the lights centre on it
		// whatever height the running system gives them.
		TrafficLightCentreY: 2 + 44.0/2, View: a.View,
		OnWindow:    a.attachWindow,
		InstallMenu: a.installNativeMenu,
		OnReady: func() {
			a.startupFromEnvironment()
			// A lab build is a comparison harness: the panel is the point of
			// it, so it comes up with the window instead of behind a menu.
			a.openStyleLabWindow()
		},

		OnThemeUpdated:  a.invalidate,
		OnLocaleChanged: func(string) { a.invalidate() },
		IsDirty: func() bool {
			commands := a.noteEditor()
			return commands != nil && commands.Snapshot().Dirty
		},
		IsBusy: func() bool { return a.busy },
		CloseDecision: func() shellui.CloseDecision {
			commands := a.noteEditor()
			dirty := commands != nil && commands.Snapshot().Dirty
			return closeGate.Request(dirty, a.busy)
		},
		CompleteClose: closeGate.Finish,
		SaveBeforeClose: func() error {
			if a.documentSave == nil {
				return documentsave.ErrWorkflowUnavailable
			}
			err := a.documentSave.SaveCurrent()
			if err != nil {
				a.notice(fmt.Sprintf("Save failed: %v", err))
			}
			return err
		},
		ConfirmClose: func(done func(shellui.CloseResolution)) {
			go func() {
				result, err := mygo.Dialog.Message(mygo.MessageOptions{
					Parent: a.win, Type: mygo.MessageQuestion, Title: "Unsaved changes",
					Message: "Save changes before closing Muse?",
					Buttons: []string{"Save", "Discard", "Cancel"}, DefaultButton: 0, CancelButton: 2,
				})
				if err != nil {
					done(shellui.CloseCancel)
					return
				}
				switch result.Button {
				case 0:
					done(shellui.CloseSave)
				case 1:
					done(shellui.CloseDiscard)
				default:
					done(shellui.CloseCancel)
				}
			}()
		},
		OnWindowClose: func() {
			a.persistPlacesNow()
			if a.workspaceSession != nil {
				a.workspaceRestorer.Persist(a.workspaceSession.Snapshot())
			}
		},
		OnWillQuit: func(*mygo.QuitEvent) {
			a.persistPlacesNow()
			if a.agentWorkspaceSubscription != nil {
				a.agentWorkspaceSubscription.Close()
			}
			if a.agentWorkspaceEvents != nil {
				a.agentWorkspaceEvents.Close()
			}
			if a.vault != nil {
				go a.vault.Close()
			}
		},
		CapturePath: os.Getenv("MUSE_CAPTURE"), CaptureDelay: shellui.CaptureDelayFromEnv(),
	})
	a.installWindowOpener(runtime)
	return runtime.Run()
}

func (a *App) startupFromEnvironment() {
	if a == nil {
		return
	}
	switch os.Getenv("MUSE_THEME") {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	if os.Getenv("MUSE_FLAT") == "1" {
		a.flat = true
		a.flatForced = true
		a.configureActiveNote(0)
	}
	if os.Getenv("MUSE_PANEL_CLOSED") == "1" {
		a.panelOpen, a.panelW = false, 0
	}
	if os.Getenv("MUSE_TABS_OUTSIDE") == "1" {
		a.tabsInside = false
		a.tabsForced = true
		a.configureActiveNote(0)
	}
	if root := os.Getenv("MUSE_WORKSPACE"); root != "" {
		a.setWorkspace(root)
	}
	if path := os.Getenv("MUSE_OPEN"); path != "" {
		a.openNoteInTab(path)
	}
	if os.Getenv("MUSE_HOME") == "1" {
		a.homeVisible = true
	}
	if name := os.Getenv("MUSE_COLLECTION"); name != "" {
		// The library snapshot is populated during the first render; set the
		// target directly so the first home frame opens the requested tab.
		a.activeCollection, a.homeVisible = name, true
	}
	if os.Getenv("MUSE_SETTINGS") == "1" && a.settingsPanel != nil {
		a.settingsPanel.OpenAt(settings.AppearancePage)
	}
	if offset, err := strconv.Atoi(os.Getenv("MUSE_SCROLL")); err == nil && offset >= 0 {
		if commands := a.noteEditor(); commands != nil {
			commands.NavigationCommands().ScrollToOffset(offset)
		}
	}
	// Scrolling demo pages happens after their first layout, which clamps the
	// offset to the content it has then.
	if offset, err := strconv.Atoi(os.Getenv("MUSE_HOME_SCROLL")); err == nil && offset >= 0 {
		home := float32(offset)
		go func() {
			// The first frames still lay the home out and may clamp the
			// offset away; keep setting it until it sticks.
			for i := 0; i < 10; i++ {
				time.Sleep(300 * time.Millisecond)
				mygo.RunOnMain(func() {
					a.homeScroll.Y = home
					a.invalidate()
				})
			}
		}()
	}
	if offset, err := strconv.Atoi(os.Getenv("MUSE_SIDEBAR_SCROLL")); err == nil && offset >= 0 {
		sidebar := float32(offset)
		time.AfterFunc(600*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				a.sidebarScroll.Y = sidebar
				a.invalidate()
			})
		})
	}
	switch os.Getenv("MUSE_PANEL") {
	case "properties":
		if a.propertiesPanel != nil {
			a.propertiesPanel.Open()
		}
	case "vault-search":
		a.openWorkspaceSearch()
		if query := os.Getenv("MUSE_SEARCH_QUERY"); query != "" {
			a.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: query})
		}
	case "outline":
		a.togglePanel(shellui.SurfaceOutline)
	case "search":
		a.togglePanel(shellui.SurfaceSearch)
	case "ai":
		a.togglePanel(shellui.SurfaceAgent)
	case "closed":
		a.panelOpen, a.panelW = false, 0
	}
	a.invalidate()
}

func (a *App) installNativeMenu(window *mygo.Window) {
	if a == nil || window == nil {
		return
	}
	mygo.App.SetMenu(a.nativeMenu())
}

// nativeMenu builds the application menu. Every accelerator and every
// application command click comes from the binding registry: the menu cannot
// promise a key the router does not run, and cannot run a handler the keyboard
// and the palette do not share.
// bindingLabel is the menu label of a migrated item: the binding owns its
// name as well as its key, so a relabel happens in one place.
// windowRoleSubmenu is the Window menu's system items without Close.
func windowRoleSubmenu() []*mygo.MenuItem {
	items := []*mygo.MenuItem{{Role: mygo.RoleMinimize}}
	if runtime.GOOS == "darwin" {
		items = append(items, &mygo.MenuItem{Role: mygo.RoleZoom}, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleFront})
	}
	return items
}

func bindingLabel(id keys.ID) string {
	binding, ok := keys.Current().Binding(id)
	if !ok || binding.Label == nil {
		return ""
	}
	return binding.Label()
}

func (a *App) nativeMenu() *mygo.Menu {
	if a == nil {
		return nil
	}
	click := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.invalidate()
		}
	}
	// bindingClick runs the exact handler the keyboard and the palette use.
	bindingClick := func(id keys.ID) func(*mygo.MenuItem, *mygo.Window) {
		return click(func() { a.invokeBinding(id) })
	}
	accelerator := keys.MenuAccelerator
	edit := func(fn func(noteeditor.FormattingCommands)) func() {
		return func() {
			commands := a.noteEditor()
			if commands == nil {
				return
			}
			formatting := commands.FormattingCommands()
			if formatting == nil {
				return
			}
			fn(formatting)
			if focus := commands.FocusCommands(); focus != nil {
				focus.Focus()
			}
		}
	}
	paragraph := make([]*mygo.MenuItem, 0, 17)
	for level, label := range []string{locales.ParagraphHeading1(), locales.ParagraphHeading2(), locales.ParagraphHeading3(), locales.ParagraphHeading4(), locales.ParagraphHeading5(), locales.ParagraphHeading6()} {
		level := level + 1
		paragraph = append(paragraph, &mygo.MenuItem{Label: label, Click: click(edit(func(f noteeditor.FormattingCommands) { f.SetHeading(level) }))})
	}
	paragraph = append(paragraph,
		&mygo.MenuItem{Label: locales.ParagraphBody(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.SetHeading(0) }))},
		mygo.Separator(),
		&mygo.MenuItem{Label: locales.ParagraphQuote(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleQuote() }))},
		&mygo.MenuItem{Label: locales.ParagraphOrderedList(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleList("1.") }))},
		&mygo.MenuItem{Label: locales.ParagraphUnorderedList(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleList("-") }))},
		&mygo.MenuItem{Label: locales.ParagraphTaskList(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleList("- [ ]") }))},
		mygo.Separator(),
		&mygo.MenuItem{Label: locales.ParagraphCodeBlock(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertCodeBlock() }))},
		&mygo.MenuItem{Label: locales.ParagraphMathBlock(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertMathBlock() }))},
		&mygo.MenuItem{Label: locales.ParagraphTable(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertTable(3, 3) }))},
		&mygo.MenuItem{Label: locales.ParagraphRule(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertRule() }))},
	)
	format := []*mygo.MenuItem{
		{Label: locales.FormatBold(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleBold() }))},
		{Label: locales.FormatItalic(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleItalic() }))},
		{Label: locales.FormatUnderline(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleUnderline() }))},
		{Label: locales.FormatStrike(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleStrike() }))},
		{Label: locales.FormatInlineCode(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleCode() }))},
		{Label: locales.FormatHighlight(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleHighlight() }))},
		mygo.Separator(),
		{Label: locales.FormatLink(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertLink() }))},
	}
	viewItems := []*mygo.MenuItem{
		{Label: bindingLabel("panel.files.toggle"), Accelerator: accelerator("panel.files.toggle"), Click: bindingClick("panel.files.toggle")},
		{Label: locales.MenuOutline(), Click: click(func() { a.togglePanel(shellui.SurfaceOutline) })},
		{Label: bindingLabel("find.document"), Accelerator: accelerator("find.document"), Click: bindingClick("find.document")},
		{Label: bindingLabel("find.workspace"), Accelerator: accelerator("find.workspace"), Click: bindingClick("find.workspace")},
		{Label: locales.MenuFlatStyle(), Click: click(func() { a.flat = !a.flat; a.configureActiveNote(0) })},
		{Label: locales.MenuHeaderFade(), Click: click(func() {
			enabled := !a.headerFadeEnabled()
			a.settingsPanel.Dispatch(settings.Action{Kind: settings.HeaderFadeChanged, Enabled: enabled})
		})},
	}
	if stylelab.Enabled() {
		// Development-only, so it is not in the localized menu: the lab is the
		// only place the entry exists. The font rows register into the same
		// panel, so this is the one window a lab build opens.
		viewItems = append(viewItems, mygo.Separator(),
			&mygo.MenuItem{Label: bindingLabel("dev.style-lab"), Accelerator: accelerator("dev.style-lab"), Click: bindingClick("dev.style-lab")})
	}
	viewItems = append(viewItems, mygo.Separator(),
		&mygo.MenuItem{Label: bindingLabel("app.settings"), Accelerator: accelerator("app.settings"), Click: bindingClick("app.settings")})
	// Save and Save As write the note the editor holds. They are kept as state
	// holders so the menu can hide them — and their key equivalents with them —
	// while the shown document is a picture.
	saveItem := &mygo.MenuItem{Label: bindingLabel("file.save"), Accelerator: accelerator("file.save"), Click: bindingClick("file.save")}
	saveAsItem := &mygo.MenuItem{Label: bindingLabel("file.save-as"), Accelerator: accelerator("file.save-as"), Click: bindingClick("file.save-as")}
	a.noteOnlyMenuItems = []*mygo.MenuItem{saveItem, saveAsItem}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: locales.MenuFile(), Submenu: []*mygo.MenuItem{
			{Label: bindingLabel("file.new"), Accelerator: accelerator("file.new"), Click: bindingClick("file.new")},
			{Label: bindingLabel("palette.open"), Accelerator: accelerator("palette.open"), Click: bindingClick("palette.open")},
			{Label: bindingLabel("workspace.search"), Accelerator: accelerator("workspace.search"), Click: bindingClick("workspace.search")},
			{Label: locales.MenuOpen(), Click: click(a.openFileDialog)},
			{Label: bindingLabel("file.open-folder"), Accelerator: accelerator("file.open-folder"), Click: bindingClick("file.open-folder")},
			mygo.Separator(),
			saveItem,
			saveAsItem,
			{Label: locales.TypeRenameUndo(), Click: click(a.undoTypeRename)},
			mygo.Separator(),
			// The application owns Close now: it closes the active tab first,
			// and the last tab closes its window, as browsers and editors do.
			{Label: bindingLabel("tabs.close"), Accelerator: accelerator("tabs.close"), Click: bindingClick("tabs.close")},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: locales.MenuParagraph(), Submenu: paragraph},
		{Label: locales.MenuFormat(), Submenu: format},
		{Label: locales.MenuView(), Submenu: viewItems},
		// The Window menu keeps its role label but not the role's Close item:
		// File > Close now owns Cmd+W, and two menu items may not claim one
		// key. Minimize (and, on macOS, Zoom and Front) stay the system's.
		{Label: "", Role: mygo.RoleWindowMenu, Submenu: windowRoleSubmenu()},
	})
}

// syncNativeNoteCommands hides the File menu's note-only commands while the
// document the keyboard acts on is a picture. An image has no editor and
// nothing to save, so Save and Save As are absent rather than greyed out: a
// disabled Save would still say the picture could be saved, and their key
// equivalents would still be reachable. The check is window-independent (the
// focused window's pane, else the workspace's), so two windows never fight
// over the one menu bar.
func (a *App) syncNativeNoteCommands() {
	if a == nil || len(a.noteOnlyMenuItems) == 0 {
		return
	}
	available := !a.shownDocumentIsImage()
	if a.noteMenuSynced && a.noteMenuAvailable == available {
		return
	}
	a.noteMenuSynced, a.noteMenuAvailable = true, available
	for _, item := range a.noteOnlyMenuItems {
		item.SetVisible(available)
	}
}

// shownDocumentIsImage reports whether the document app-wide commands act on
// is a picture: the focused window's pane when a window has the keyboard, else
// the workspace's shown pane.
func (a *App) shownDocumentIsImage() bool {
	if a == nil {
		return false
	}
	if a.focusedSession != nil && a.focusedSession.pane != "" {
		return a.imagePanePath(a.focusedSession.pane) != ""
	}
	if a.imagePanePath(a.focusedPane()) != "" {
		return true
	}
	return a.focusedPaneImageOpen()
}
