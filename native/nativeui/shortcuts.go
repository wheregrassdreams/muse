package nativeui

import (
	"fmt"
	"sort"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	"muse/nativeui/workbench/features/editor/inputadapter"
	keys "muse/nativeui/workbench/framework/keys"
	shellui "muse/nativeui/workbench/framework/shell"
	"muse/stylelab"
	"muse/workspace"
)

// installKeyboardRegistry is the one registration site for application
// bindings. It mirrors the editor's own shortcut table as display-only
// entries, freezes the registry (a conflict fails startup), and installs it as
// the process-wide display source. Every menu accelerator, palette hint,
// tooltip and cheat-sheet row reads this registry; nothing else declares a
// chord.
func (a *App) installKeyboardRegistry() {
	reg := keys.NewRegistry()
	for _, binding := range a.keyboardBindings() {
		reg.MustRegister(binding)
	}
	for _, binding := range editorBindings() {
		reg.MustRegister(binding)
	}
	if err := reg.Freeze(); err != nil {
		panic("keys: " + err.Error())
	}
	keys.Use(reg)
	a.keyboardRouter = keys.NewRouter(reg)
}

// keyboardBindings declares the application-level actions and the shortcuts
// the workbench owns. The menu, the palette and the router all resolve these
// IDs; their handlers are App methods, never copies.
func (a *App) keyboardBindings() []keys.Binding {
	global := func(id keys.ID, label func() string, run func(), chords ...keys.Chord) keys.Binding {
		return keys.Binding{
			ID: id, Label: label, Chords: chords, Scope: keys.ScopeGlobal,
			Owner: keys.OwnerExecutor, Group: "app", Repeat: keys.RepeatReject,
			Run:  run,
			Menu: keys.MenuPolicy{InMenu: true, ShowAccelerator: true, InPalette: true},
		}
	}
	menuBinding := func(id keys.ID, label func() string, run func(), chord string) keys.Binding {
		return global(id, label, run, keys.MustParse(chord))
	}
	quickOpenAliasNote := "Quick Open declares Ctrl+N/P aliases; its overlay scope is nearer in the focus chain while it is up"
	newDocument := menuBinding("file.new", locales.MenuNew, a.newDoc, "CmdOrCtrl+N")
	newDocument.PrecedenceNote = quickOpenAliasNote
	openPalette := menuBinding("palette.open", locales.MenuCommandPalette, a.openCommandPalette, "CmdOrCtrl+P")
	openPalette.PrecedenceNote = quickOpenAliasNote
	bindings := []keys.Binding{
		newDocument,
		openPalette,
		menuBinding("workspace.search", locales.MenuWorkspaceSearch, a.openWorkspaceSearch, "CmdOrCtrl+O"),
		menuBinding("file.open-folder", locales.MenuOpenFolder, a.openFolderDialog, "CmdOrCtrl+Shift+O"),
		menuBinding("file.save", locales.MenuSave, a.save, "CmdOrCtrl+S"),
		menuBinding("file.save-as", locales.MenuSaveAs, a.requestSaveAs, "CmdOrCtrl+Shift+S"),
		menuBinding("find.document", locales.MenuFindDocument, a.toggleFindPanel, "CmdOrCtrl+F"),
		menuBinding("find.workspace", locales.MenuSearchWorkspace, a.openWorkspaceSearch, "CmdOrCtrl+Shift+F"),
		{
			// ⇧⌘L was the panel's only chord for a release. It stays
			// executable as a hidden alias for one version: hiding it from
			// every presentation is the documented default.
			ID: "panel.files.toggle", Label: locales.MenuFiles,
			Chords: []keys.Chord{
				keys.MustParse("CmdOrCtrl+Shift+E"),
				hiddenAlias("Shift+CmdOrCtrl+L"),
			},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "app",
			Repeat: keys.RepeatReject, Run: a.toggleFilesPanel,
			Menu: keys.MenuPolicy{InMenu: true, ShowAccelerator: true, InPalette: true},
		},
		menuBinding("app.settings", locales.MenuSettings, a.openSettings, "CmdOrCtrl+,"),
	}
	bindings = append(bindings,
		keys.Binding{
			ID: "tabs.close", Label: locales.CommonClose, Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+W")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "tabs", Order: 10,
			Run: a.closeActiveTabOrWindow, Menu: keys.MenuPolicy{InMenu: true, ShowAccelerator: true},
			PrecedenceNote: "closing the active tab is a window-level command; the tab strip's own item is a pointer affordance",
		},
		keys.Binding{
			ID: "tabs.new", Label: locales.MenuNew, Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+T")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "tabs", Order: 20,
			Run: a.newTab, Menu: keys.MenuPolicy{ShowAccelerator: true},
		},
		keys.Binding{
			ID: "tabs.next", Label: func() string { return "Next Tab" }, Chords: []keys.Chord{keys.MustParse("Ctrl+Tab")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "tabs", Order: 30,
			Repeat: keys.RepeatAllow, Run: func() { a.cycleTab(1) },
		},
		keys.Binding{
			ID: "tabs.previous", Label: func() string { return "Previous Tab" }, Chords: []keys.Chord{keys.MustParse("Ctrl+Shift+Tab")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "tabs", Order: 31,
			Repeat: keys.RepeatAllow, Run: func() { a.cycleTab(-1) },
		},
		keys.Binding{
			ID: "find.next", Label: func() string { return "Find Next" }, Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+G")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "find", Order: 10,
			Repeat: keys.RepeatAllow, Enabled: a.findPanelOpen, Run: a.findNext,
		},
		keys.Binding{
			ID: "find.previous", Label: func() string { return "Find Previous" }, Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Shift+G")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "find", Order: 11,
			Repeat: keys.RepeatAllow, Enabled: a.findPanelOpen, Run: a.findPrevious,
		},
		keys.Binding{
			ID: "view.zoom-in", Label: func() string { return "Zoom In" },
			Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Shift+=")},
			Scope:  keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "view", Order: 10,
			Run: a.zoomIn,
		},
		keys.Binding{
			ID: "view.zoom-out", Label: func() string { return "Zoom Out" },
			Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Shift+-")},
			Scope:  keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "view", Order: 11,
			Run: a.zoomOut,
		},
		keys.Binding{
			ID: "view.zoom-reset", Label: func() string { return "Actual Size" },
			Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Shift+0")},
			Scope:  keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "view", Order: 12,
			Run: a.zoomReset,
		},
		keys.Binding{
			ID: "quickopen.next", Label: func() string { return "Next Result" },
			Chords: []keys.Chord{keys.MustParse("Down"), keys.MustParse("Ctrl+N")},
			Scope:  keys.ScopeQuickOpen, Owner: keys.OwnerExecutor, Group: "quickopen", Order: 10,
			Repeat: keys.RepeatAllow, AllowBare: true,
			PrecedenceNote: "Quick Open consumes its own navigation while its overlay has focus",
			Run:            func() { a.moveQuickOpen(1) },
		},
		keys.Binding{
			ID: "quickopen.previous", Label: func() string { return "Previous Result" },
			Chords: []keys.Chord{keys.MustParse("Up"), keys.MustParse("Ctrl+P")},
			Scope:  keys.ScopeQuickOpen, Owner: keys.OwnerExecutor, Group: "quickopen", Order: 11,
			Repeat: keys.RepeatAllow, AllowBare: true,
			PrecedenceNote: "Quick Open consumes its own navigation while its overlay has focus",
			Run:            func() { a.moveQuickOpen(-1) },
		},
		keys.Binding{
			ID: "panel.escape", Label: func() string { return "Close Panel" },
			Chords: []keys.Chord{keys.MustParse("Escape")},
			Scope:  keys.ScopePanel, Owner: keys.OwnerExecutor, Group: "panel", Order: 10,
			AllowBare: true, Enabled: a.panelEscapeEnabled, Run: a.closePanelToEditor,
			PrecedenceNote: "Escape is consumed by the innermost focused scope: a focused panel closes and returns to the editor",
		},
		keys.Binding{
			ID: "preview.close", Label: locales.CommonClose,
			Chords: []keys.Chord{keys.MustParse("Escape")},
			Scope:  keys.ScopePreview, Owner: keys.OwnerDisplay, Group: "preview", Order: 10,
			Menu:           keys.MenuPolicy{InPalette: true},
			PrecedenceNote: "both full-window previews own Escape while they are open; the toolkit's overlay takes it before the focus chain",
		},
	)
	if stylelab.Enabled() {
		bindings = append(bindings, keys.Binding{
			ID: "dev.style-lab", Label: func() string { return "Style Lab" },
			Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Alt+S")},
			Scope:  keys.ScopeGlobal, Owner: keys.OwnerExecutor, Group: "dev", Order: 10,
			Run: a.toggleStyleLabWindow, Menu: keys.MenuPolicy{InMenu: true, ShowAccelerator: true},
		})
	}
	return bindings
}

func hiddenAlias(chord string) keys.Chord {
	parsed := keys.MustParse(chord)
	parsed.Hidden = true
	return parsed
}

// editorBindings mirrors inputadapter.Shortcuts() into the registry as
// OwnerEditor entries. They have no Run: the editor keeps execution, and the
// router never registers them. Grouping by command gives one display entry
// for an action with aliases (paste, strike) and keeps the projection tidy.
func editorBindings() []keys.Binding {
	type accumulator struct {
		binding keys.Binding
		seen    map[string]bool
	}
	order := make([]inputadapter.ShortcutCommand, 0, len(inputadapter.Shortcuts()))
	byCommand := map[inputadapter.ShortcutCommand]*accumulator{}
	for _, spec := range inputadapter.Shortcuts() {
		acc, ok := byCommand[spec.Command]
		if !ok {
			id := editorBindingID(spec.Command)
			acc = &accumulator{
				binding: keys.Binding{
					ID: id, Label: editorBindingLabel(spec.Command),
					Scope: keys.ScopeEditor, Owner: keys.OwnerEditor,
					Group: "editor", Order: len(order),
					Menu: keys.MenuPolicy{InPalette: true},
				},
				seen: map[string]bool{},
			}
			byCommand[spec.Command] = acc
			order = append(order, spec.Command)
		}
		chord := keys.MustParse(spec.Chord)
		if spec.MacOnly {
			chord.Platforms = keys.MaskDarwin
		}
		if spec.OtherOS {
			chord.Platforms = keys.MaskOther
		}
		key := fmt.Sprintf("%s|%d|%t", chord.Accelerator(), chord.Platforms, chord.Hidden)
		if acc.seen[key] {
			continue
		}
		acc.seen[key] = true
		acc.binding.Chords = append(acc.binding.Chords, chord)
	}
	result := make([]keys.Binding, 0, len(order))
	for _, command := range order {
		result = append(result, byCommand[command].binding)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Order < result[j].Order })
	return result
}

// editorBindingIDs names the editor's display-only entries. The tooltip and
// cheat-sheet surfaces address them by these stable IDs.
var editorBindingIDs = map[inputadapter.ShortcutCommand]keys.ID{
	inputadapter.ShortcutToggleTask:          "editor.paragraph.task-list",
	inputadapter.ShortcutInsertCodeBlock:     "editor.paragraph.code-block",
	inputadapter.ShortcutInsertTable:         "editor.paragraph.table",
	inputadapter.ShortcutToggleStrike:        "editor.format.strike",
	inputadapter.ShortcutUndo:                "editor.edit.undo",
	inputadapter.ShortcutRedo:                "editor.edit.redo",
	inputadapter.ShortcutSelectAll:           "editor.edit.select-all",
	inputadapter.ShortcutCopy:                "editor.edit.copy",
	inputadapter.ShortcutCut:                 "editor.edit.cut",
	inputadapter.ShortcutPaste:               "editor.edit.paste",
	inputadapter.ShortcutToggleBold:          "editor.format.bold",
	inputadapter.ShortcutToggleItalic:        "editor.format.italic",
	inputadapter.ShortcutToggleUnderline:     "editor.format.underline",
	inputadapter.ShortcutToggleCode:          "editor.format.code",
	inputadapter.ShortcutToggleHighlight:     "editor.format.highlight",
	inputadapter.ShortcutInsertLink:          "editor.format.link",
	inputadapter.ShortcutSelectWord:          "editor.edit.select-word",
	inputadapter.ShortcutSetHeading:          "editor.paragraph.heading",
	inputadapter.ShortcutShiftHeadingUp:      "editor.paragraph.heading-up",
	inputadapter.ShortcutShiftHeadingDown:    "editor.paragraph.heading-down",
	inputadapter.ShortcutToggleQuote:         "editor.paragraph.quote",
	inputadapter.ShortcutToggleOrderedList:   "editor.paragraph.ordered-list",
	inputadapter.ShortcutToggleUnorderedList: "editor.paragraph.unordered-list",
	inputadapter.ShortcutInsertMathBlock:     "editor.paragraph.math-block",
	inputadapter.ShortcutInsertTableRow:      "editor.table.row",
}

func editorBindingID(command inputadapter.ShortcutCommand) keys.ID {
	if id, ok := editorBindingIDs[command]; ok {
		return id
	}
	return keys.ID("editor.shortcut." + command.String())
}

func editorBindingLabel(command inputadapter.ShortcutCommand) func() string {
	switch command {
	case inputadapter.ShortcutToggleBold:
		return locales.FormatBold
	case inputadapter.ShortcutToggleItalic:
		return locales.FormatItalic
	case inputadapter.ShortcutToggleUnderline:
		return locales.FormatUnderline
	case inputadapter.ShortcutToggleStrike:
		return locales.FormatStrike
	case inputadapter.ShortcutToggleCode:
		return locales.FormatInlineCode
	case inputadapter.ShortcutToggleHighlight:
		return locales.FormatHighlight
	case inputadapter.ShortcutInsertLink:
		return locales.FormatLink
	case inputadapter.ShortcutToggleQuote:
		return locales.ParagraphQuote
	case inputadapter.ShortcutToggleTask:
		return locales.ParagraphTaskList
	case inputadapter.ShortcutInsertCodeBlock:
		return locales.ParagraphCodeBlock
	case inputadapter.ShortcutInsertMathBlock:
		return locales.ParagraphMathBlock
	case inputadapter.ShortcutInsertTable:
		return locales.ParagraphTable
	case inputadapter.ShortcutToggleOrderedList:
		return locales.ParagraphOrderedList
	case inputadapter.ShortcutToggleUnorderedList:
		return locales.ParagraphUnorderedList
	}
	return nil
}

// invokeBinding runs a registered binding. Native menu clicks, palette rows and
// the router all come through here, so one action has one handler.
func (a *App) invokeBinding(id keys.ID) {
	if a == nil {
		return
	}
	binding, ok := keys.Current().Binding(id)
	if !ok {
		return
	}
	if binding.Enabled != nil && !binding.Enabled() {
		return
	}
	if binding.Run != nil {
		binding.Run()
	}
}

// ---- Binding handlers ----

func (a *App) requestSaveAs() {
	if a == nil || a.documentSave == nil {
		return
	}
	a.documentSave.RequestSaveAs()
}

func (a *App) toggleFilesPanel() { a.togglePanel(shellui.SurfaceFiles) }

func (a *App) toggleFindPanel() { a.togglePanel(shellui.SurfaceSearch) }

// findPanelOpen gates find navigation to the find/replace panel. The workspace
// search is a different surface with its own key handling.
func (a *App) findPanelOpen() bool {
	return a != nil && a.panelOpen && a.panel == shellui.SurfaceSearch && a.noteEditor() != nil
}

func (a *App) findNext() {
	if a != nil && a.findReplace != nil {
		a.findReplace.Next()
	}
}

func (a *App) findPrevious() {
	if a != nil && a.findReplace != nil {
		a.findReplace.Previous()
	}
}

// activeTabID is the tab the keyboard acts on: the drawn window's own, else
// the shared workspace's active tab.
func (a *App) activeTabID() workspace.TabID {
	if a == nil {
		return ""
	}
	if a.viewing != nil {
		return a.viewing.tab
	}
	return a.workspaceState.ActiveTab
}

func (a *App) closeActiveTabOrWindow() {
	if a == nil {
		return
	}
	active := a.activeTabID()
	if active == "" {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Close()
		}
		return
	}
	// The browser contract: the last tab closes its window rather than
	// leaving an empty frame behind. A headless app (no window) closes the
	// tab and lands on the overview, which is what its tests observe.
	if len(a.workspaceState.Tabs) <= 1 && a.win != nil && !a.win.IsDestroyed() {
		a.win.Close()
		return
	}
	a.closeTab(active)
	a.invalidate()
}

func (a *App) newTab() {
	if a == nil {
		return
	}
	if a.root != "" {
		a.newFileIn(a.activeDirectory())
		return
	}
	a.newDoc()
}

func (a *App) cycleTab(delta int) {
	if a == nil || len(a.workspaceState.Tabs) < 2 || delta == 0 {
		return
	}
	tabs := a.workspaceState.Tabs
	active := a.activeTabID()
	index := -1
	for i, tab := range tabs {
		if tab.ID == active {
			index = i
			break
		}
	}
	if index < 0 {
		index = 0
	}
	next := (index + delta%len(tabs) + len(tabs)) % len(tabs)
	tabID := tabs[next].ID
	if a.viewing != nil {
		a.showSessionTab(a.viewing, tabID)
		return
	}
	a.activateTab(tabID)
}

// panelEscapeEnabled keeps Escape with a focused text field or an input
// method: inline rename, search and the find query cancel or compose first.
// The panel closes only when the key would otherwise fall through.
func (a *App) panelEscapeEnabled() bool {
	return a != nil && !a.textFieldFocused && !a.imeComposing
}

func (a *App) closePanelToEditor() {
	if a == nil {
		return
	}
	if a.panelOpen {
		a.panelOpen = false
		a.panelW = 0
	}
	if commands := a.noteEditor(); commands != nil && commands.FocusCommands() != nil {
		commands.FocusCommands().Focus()
	}
	a.invalidate()
}

func (a *App) moveQuickOpen(delta int) {
	if a == nil || a.quickOpen == nil {
		return
	}
	a.quickOpen.MoveSelection(delta)
	a.invalidate()
}

// keyboardFocusSnapshot is the router's small input: overlay ownership, text
// focus and IME composition. Everything else is the toolkit's focus chain.
func (a *App) keyboardFocusSnapshot(c *ui.Context) keys.FocusSnapshot {
	if a == nil || c == nil {
		return keys.FocusSnapshot{}
	}
	textFocused := c.FocusTakesText()
	a.textFieldFocused = textFocused
	return keys.FocusSnapshot{
		OverlayOpen: a.hasModalKeyboardOwner() ||
			(a.commandPalette != nil && a.commandPalette.IsOpen()) ||
			a.quickOpenOpen(),
		TextFocused:  textFocused,
		IMEComposing: a.imeComposing,
	}
}

// routeWindowShortcuts declares the global bindings for this frame. It runs
// before the workbench builds so panels and overlays declared later are nearer
// in the toolkit's focus chain.
func (a *App) routeWindowShortcuts(c *ui.Context) {
	if a == nil || a.keyboardRouter == nil || c == nil {
		return
	}
	a.keyboardRouter.RouteWindow(c, a.keyboardFocusSnapshot(c))
}

const (
	minUIZoom     float32 = 0.5
	maxUIZoom     float32 = 3
	uiZoomStep    float32 = 1.1
	defaultUIZoom float32 = 1
)

func (a *App) zoomIn()  { a.setUIZoom(a.currentUIZoom() * uiZoomStep) }
func (a *App) zoomOut() { a.setUIZoom(a.currentUIZoom() / uiZoomStep) }
func (a *App) zoomReset() {
	a.setUIZoom(defaultUIZoom)
}

func (a *App) currentUIZoom() float32 {
	if a == nil || a.uiZoom <= 0 {
		return defaultUIZoom
	}
	return a.uiZoom
}

func (a *App) setUIZoom(zoom float32) {
	if a == nil {
		return
	}
	a.uiZoom = min(max(zoom, minUIZoom), maxUIZoom)
	a.invalidate()
}

// applyUIZoom hands the persisted factor to the window. SetZoom is a no-op
// when the value did not change.
func (a *App) applyUIZoom(c *ui.Context) {
	if a == nil || c == nil {
		return
	}
	c.SetZoom(a.currentUIZoom())
}
