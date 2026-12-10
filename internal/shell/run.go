package shell

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	documentsave "github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/internal/fonts"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
)

// Run is the native executable's compatibility entry. Runtime lifecycle and
// window policy live in shell.Runtime; this function supplies the product
// composition and startup automation.
func Run(deps Dependencies) error {
	// The document face has to be in the engine before the first window asks
	// it for text metrics.
	fonts.Register()
	a := NewWithDependencies(deps)
	closeGate := &shellui.CloseGate{}
	runtime := shellui.NewRuntime(shellui.RuntimeOptions{
		Name: "Tarn", Title: "Tarn", Width: 1200, Height: 800,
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
		},

		OnThemeUpdated:  a.invalidate,
		OnLocaleChanged: func(string) { a.invalidate() },
		IsDirty: func() bool {
			commands := a.noteEditor()
			return commands != nil && commands.Snapshot().Dirty
		},
		IsBusy: func() bool { return a.statusLine.busy },
		CloseDecision: func() shellui.CloseDecision {
			commands := a.noteEditor()
			dirty := commands != nil && commands.Snapshot().Dirty
			return closeGate.Request(dirty, a.statusLine.busy)
		},
		CompleteClose: closeGate.Finish,
		SaveBeforeClose: func() error {
			if a.documents.save == nil {
				return documentsave.ErrWorkflowUnavailable
			}
			err := a.documents.save.SaveCurrent()
			if err != nil {
				a.notice(fmt.Sprintf("Save failed: %v", err))
			}
			return err
		},
		ConfirmClose: func(done func(shellui.CloseResolution)) {
			go func() {
				result, err := mygo.Dialog.Message(mygo.MessageOptions{
					Parent: a.windowing.win, Type: mygo.MessageQuestion, Title: "Unsaved changes",
					Message: "Save changes before closing Tarn?",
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
			if a.workspace.session != nil {
				_ = a.workspaceRestorer.Persist(a.workspace.session.Snapshot()) // exit is best-effort
			}
		},
		OnWillQuit: func(*mygo.QuitEvent) {
			a.persistPlacesNow()
			if a.agentState.subscription != nil {
				a.agentState.subscription.Close()
			}
			if a.agentState.events != nil {
				a.agentState.events.Close()
			}
			if a.workspace.vault != nil {
				go a.workspace.vault.Close()
			}
		},
		CapturePath: os.Getenv("TARN_CAPTURE"), CaptureDelay: shellui.CaptureDelayFromEnv(),
	})
	a.installWindowOpener(runtime)
	return runtime.Run()
}

func (a *App) startupFromEnvironment() {
	if a == nil {
		return
	}
	switch os.Getenv("TARN_THEME") {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	if os.Getenv("TARN_FLAT") == "1" {
		a.panelState.flat = true
		a.panelState.flatForced = true
		a.configureActiveNote(0)
	}
	if os.Getenv("TARN_PANEL_CLOSED") == "1" {
		a.panelState.panelOpen, a.panelState.panelW = false, 0
	}
	if os.Getenv("TARN_TABS_OUTSIDE") == "1" {
		a.panelState.tabsInside = false
		a.panelState.tabsForced = true
		a.configureActiveNote(0)
	}
	if root := os.Getenv("TARN_WORKSPACE"); root != "" {
		a.setWorkspace(root)
	}
	if path := os.Getenv("TARN_OPEN"); path != "" {
		a.openNoteInTab(path)
	}
	if os.Getenv("TARN_HOME") == "1" {
		a.home.visible = true
	}
	if name := os.Getenv("TARN_COLLECTION"); name != "" {
		// The library snapshot is populated during the first render; set the
		// target directly so the first home frame opens the requested tab.
		a.library.activeCollection, a.home.visible = name, true
	}
	if os.Getenv("TARN_SETTINGS") == "1" && a.features.settings != nil {
		a.features.settings.OpenAt(AppearancePage)
	}
	if offset, err := strconv.Atoi(os.Getenv("TARN_SCROLL")); err == nil && offset >= 0 {
		if commands := a.noteEditor(); commands != nil {
			commands.NavigationCommands().ScrollToOffset(offset)
		}
	}
	// Scrolling demo pages happens after their first layout, which clamps the
	// offset to the content it has then.
	if offset, err := strconv.Atoi(os.Getenv("TARN_HOME_SCROLL")); err == nil && offset >= 0 {
		home := float32(offset)
		go func() {
			// The first frames still lay the home out and may clamp the
			// offset away; keep setting it until it sticks.
			for i := 0; i < 10; i++ {
				time.Sleep(300 * time.Millisecond)
				mygo.RunOnMain(func() {
					a.home.scroll.Y = home
					a.invalidate()
				})
			}
		}()
	}
	if offset, err := strconv.Atoi(os.Getenv("TARN_SIDEBAR_SCROLL")); err == nil && offset >= 0 {
		sidebar := float32(offset)
		time.AfterFunc(600*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				a.sidebar.scroll.Y = sidebar
				a.invalidate()
			})
		})
	}
	switch os.Getenv("TARN_PANEL") {
	case "properties":
		if a.features.properties != nil {
			a.features.properties.Open()
		}
	case "vault-search":
		a.openWorkspaceSearch()
		if query := os.Getenv("TARN_SEARCH_QUERY"); query != "" {
			a.features.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: query})
		}
	case "outline":
		a.togglePanel(shellui.SurfaceOutline)
	case "search":
		a.togglePanel(shellui.SurfaceSearch)
	case "ai":
		a.togglePanel(shellui.SurfaceAgent)
	case "closed":
		a.panelState.panelOpen, a.panelState.panelW = false, 0
	}
	a.invalidate()
}

func (a *App) installNativeMenu(window *mygo.Window) {
	if a == nil || window == nil {
		return
	}
	click := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.invalidate()
		}
	}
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
	for level, label := range []string{i18n.ParagraphHeading1(), i18n.ParagraphHeading2(), i18n.ParagraphHeading3(), i18n.ParagraphHeading4(), i18n.ParagraphHeading5(), i18n.ParagraphHeading6()} {
		level := level + 1
		paragraph = append(paragraph, &mygo.MenuItem{Label: label, Click: click(edit(func(f noteeditor.FormattingCommands) { f.SetHeading(level) }))})
	}
	paragraph = append(paragraph,
		&mygo.MenuItem{Label: i18n.ParagraphBody(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.SetHeading(0) }))},
		mygo.Separator(),
		&mygo.MenuItem{Label: i18n.ParagraphQuote(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleQuote() }))},
		&mygo.MenuItem{Label: i18n.ParagraphOrderedList(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleList("1.") }))},
		&mygo.MenuItem{Label: i18n.ParagraphUnorderedList(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleList("-") }))},
		&mygo.MenuItem{Label: i18n.ParagraphTaskList(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleList("- [ ]") }))},
		mygo.Separator(),
		&mygo.MenuItem{Label: i18n.ParagraphCodeBlock(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertCodeBlock() }))},
		&mygo.MenuItem{Label: i18n.ParagraphMathBlock(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertMathBlock() }))},
		&mygo.MenuItem{Label: i18n.ParagraphTable(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertTable(3, 3) }))},
		&mygo.MenuItem{Label: i18n.ParagraphRule(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertRule() }))},
	)
	format := []*mygo.MenuItem{
		{Label: i18n.FormatBold(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleBold() }))},
		{Label: i18n.FormatItalic(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleItalic() }))},
		{Label: i18n.FormatUnderline(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleUnderline() }))},
		{Label: i18n.FormatStrike(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleStrike() }))},
		{Label: i18n.FormatInlineCode(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleCode() }))},
		{Label: i18n.FormatHighlight(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.ToggleHighlight() }))},
		mygo.Separator(),
		{Label: i18n.FormatLink(), Click: click(edit(func(f noteeditor.FormattingCommands) { f.InsertLink() }))},
	}
	viewItems := []*mygo.MenuItem{
		{Label: i18n.MenuFiles(), Accelerator: "Shift+CmdOrCtrl+L", Click: click(func() { a.togglePanel(shellui.SurfaceFiles) })},
		{Label: i18n.MenuOutline(), Click: click(func() { a.togglePanel(shellui.SurfaceOutline) })},
		{Label: i18n.MenuFindDocument(), Accelerator: "CmdOrCtrl+F", Click: click(func() { a.togglePanel(shellui.SurfaceSearch) })},
		{Label: i18n.MenuSearchWorkspace(), Accelerator: "CmdOrCtrl+Shift+F", Click: click(a.openWorkspaceSearch)},
		{Label: i18n.MenuFlatStyle(), Click: click(func() { a.panelState.flat = !a.panelState.flat; a.configureActiveNote(0) })},
		{Label: i18n.MenuHeaderFade(), Click: click(func() {
			enabled := !a.headerFadeEnabled()
			a.features.settings.Dispatch(Action{Kind: HeaderFadeChanged, Enabled: enabled})
		})},
	}
	viewItems = append(viewItems, mygo.Separator(),
		&mygo.MenuItem{Label: i18n.MenuSettings(), Accelerator: "CmdOrCtrl+,", Click: click(a.openSettings)})
	// Save and Save As write the note the editor holds. They are kept as state
	// holders so the menu can hide them — and their key equivalents with them —
	// while the shown document is a picture.
	saveItem := &mygo.MenuItem{Label: i18n.MenuSave(), Accelerator: "CmdOrCtrl+S", Click: click(a.save)}
	saveAsItem := &mygo.MenuItem{Label: i18n.MenuSaveAs(), Accelerator: "Shift+CmdOrCtrl+S", Click: click(func() {
		if a.documents.save != nil {
			a.documents.save.RequestSaveAs()
		}
	})}
	a.noteOnlyMenuItems = []*mygo.MenuItem{saveItem, saveAsItem}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: i18n.MenuFile(), Submenu: []*mygo.MenuItem{
			{Label: i18n.MenuNew(), Accelerator: "CmdOrCtrl+N", Click: click(a.newDoc)},
			{Label: i18n.MenuCommandPalette(), Accelerator: "CmdOrCtrl+P", Click: click(a.openCommandPalette)},
			{Label: i18n.MenuWorkspaceSearch(), Accelerator: "CmdOrCtrl+O", Click: click(a.openWorkspaceSearch)},
			{Label: i18n.MenuOpen(), Click: click(a.openFileDialog)},
			{Label: i18n.MenuOpenFolder(), Accelerator: "Shift+CmdOrCtrl+O", Click: click(a.openFolderDialog)},
			mygo.Separator(),
			saveItem,
			saveAsItem,
			{Label: i18n.TypeRenameUndo(), Click: click(a.undoTypeRename)},
			mygo.Separator(), {Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: i18n.MenuParagraph(), Submenu: paragraph},
		{Label: i18n.MenuFormat(), Submenu: format},
		{Label: i18n.MenuView(), Submenu: viewItems},
		{Role: mygo.RoleWindowMenu},
	}))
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
	if a.windowing.focused != nil && a.windowing.focused.Pane != "" {
		return a.imagePanePath(a.windowing.focused.Pane) != ""
	}
	if a.imagePanePath(a.focusedPane()) != "" {
		return true
	}
	return a.focusedPaneImageOpen()
}
