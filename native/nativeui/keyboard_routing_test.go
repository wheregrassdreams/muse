package nativeui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/features/editor/inputadapter"
	keys "muse/nativeui/workbench/framework/keys"
)

// menuItems walks the application menu, skipping system-role subtrees whose
// accelerators belong to the platform rather than the registry.
func menuItems(items []*mygo.MenuItem, visit func(*mygo.MenuItem)) {
	for _, item := range items {
		if item == nil || item.Role != "" {
			continue
		}
		visit(item)
		if len(item.Submenu) > 0 {
			menuItems(item.Submenu, visit)
		}
	}
}

func TestEveryMenuAcceleratorHasBinding(t *testing.T) {
	a := New()
	menu := a.nativeMenu()
	if menu == nil {
		t.Fatal("nativeMenu returned nil")
	}
	seen := 0
	menuItems(menu.Items(), func(item *mygo.MenuItem) {
		if item.Accelerator == "" {
			return
		}
		seen++
		id, ok := keys.AcceleratorFor(item.Accelerator)
		if !ok {
			t.Fatalf("menu item %q has accelerator %q with no binding", item.Label, item.Accelerator)
		}
		if got := keys.MenuAccelerator(id); got != item.Accelerator {
			t.Fatalf("menu accelerator %q resolves to %q, which projects back as %q", item.Accelerator, id, got)
		}
		binding, _ := keys.Current().Binding(id)
		if binding.Owner == keys.OwnerEditor {
			t.Fatalf("editor-owned binding %q took a native menu accelerator; that moves execution to the menu", id)
		}
	})
	if seen == 0 {
		t.Fatal("the menu carries no accelerators at all")
	}
}

func TestNoUnknownDisplayIDs(t *testing.T) {
	a := New()
	keys.Current().ResetMissing()
	_ = a.nativeMenu()
	for _, command := range a.paletteCatalog() {
		if command.HintID != "" {
			keys.Hint(command.HintID)
		}
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	if missing := keys.Current().Missing(); len(missing) != 0 {
		t.Fatalf("display requested unknown binding IDs: %+v", missing)
	}
}

func TestPaletteHintsResolve(t *testing.T) {
	a := New()
	for _, command := range a.paletteCatalog() {
		if command.HintID == "" {
			continue
		}
		binding, ok := keys.Current().Binding(command.HintID)
		if !ok {
			t.Fatalf("palette command %q names unknown binding %q", command.ID, command.HintID)
		}
		hint := keys.Hint(command.HintID)
		if hint == "" {
			t.Fatalf("palette command %q has no display chord for %q", command.ID, command.HintID)
		}
		if binding.Owner == keys.OwnerEditor {
			t.Fatalf("palette command %q advertises an editor-owned chord without a display bridge", command.ID)
		}
	}
	// Platform correctness is a property of the registry, not the catalog.
	if got := keys.HintOn("file.save", keys.Windows); strings.Contains(got, "⌘") || !strings.Contains(got, "Ctrl+") {
		t.Fatalf("Windows palette hint = %q", got)
	}
}

func TestTooltipHintsResolve(t *testing.T) {
	keys.Current().ResetMissing()
	got := keys.Tooltip("Close", "tabs.close")
	hint := keys.Hint("tabs.close")
	if hint == "" || !strings.HasSuffix(got, hint) {
		t.Fatalf("Tooltip(Close, tabs.close) = %q, hint = %q", got, hint)
	}
	if got := keys.Tooltip("Plain", "no.such.binding"); got != "Plain" {
		t.Fatalf("unknown tooltip ID = %q, want the label alone", got)
	}
	if missing := keys.Current().Missing(); len(missing) != 1 || missing[0].ID != "no.such.binding" {
		t.Fatalf("unknown tooltip was not recorded: %+v", missing)
	}
}

func TestEditorTableMatchesRegistry(t *testing.T) {
	registry := map[string]bool{}
	for _, chord := range keys.Current().EditorChords() {
		registry[chordSignature(chord)] = true
	}
	editor := map[string]bool{}
	for _, spec := range inputadapter.Shortcuts() {
		chord := keys.MustParse(spec.Chord)
		if spec.MacOnly {
			chord.Platforms = keys.MaskDarwin
		}
		if spec.OtherOS {
			chord.Platforms = keys.MaskOther
		}
		editor[chordSignature(chord)] = true
	}
	if len(registry) == 0 {
		t.Fatal("the registry mirrors no editor chords")
	}
	for chord := range editor {
		if !registry[chord] {
			t.Fatalf("editor chord %s is missing from the registry mirror", chord)
		}
	}
	for chord := range registry {
		if !editor[chord] {
			t.Fatalf("registry mirrors editor chord %s that the editor table does not declare", chord)
		}
	}
}

func chordSignature(chord keys.Chord) string {
	return fmt.Sprintf("%s|%d", chord.Accelerator(), chord.Platforms)
}

func TestMenuAndKeyboardInvokeTheSameHandler(t *testing.T) {
	a := New()
	menu := a.nativeMenu()
	accel := keys.MenuAccelerator("app.settings")
	var settingsItem *mygo.MenuItem
	menuItems(menu.Items(), func(item *mygo.MenuItem) {
		if item.Accelerator == accel {
			settingsItem = item
		}
	})
	if settingsItem == nil || settingsItem.Click == nil {
		t.Fatalf("no settings menu item for accelerator %q", accel)
	}
	a.settingsPanel.Close()
	settingsItem.Click(settingsItem, nil)
	if !a.settingsPanel.IsOpen() {
		t.Fatal("clicking the settings menu item did not run its binding")
	}
	a.settingsPanel.Close()

	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if !a.settingsPanel.IsOpen() {
		t.Fatal("the settings binding did not run from the keyboard")
	}
}

// installTestRegistry replaces both the process singleton and this app's
// router, so a test can observe the router's calls without app side effects.
func installTestRegistry(t *testing.T, app *App, platform keys.Platform, bindings ...keys.Binding) *keys.Registry {
	t.Helper()
	registry := keys.NewRegistryFor(platform)
	for _, binding := range bindings {
		registry.MustRegister(binding)
	}
	if err := registry.Freeze(); err != nil {
		t.Fatal(err)
	}
	keys.Use(registry)
	app.keyboardRouter = keys.NewRouter(registry)
	return registry
}

func TestEditorFirstNoDoubleDispatch(t *testing.T) {
	// The editor maps ModMeta to its command modifier. On a Linux test host
	// ui.Cmd is Ctrl, so pin the toolkit's primary modifier to Super for the
	// duration of this case: the router's CmdOrCtrl chords then project to
	// the same key the editor expects.
	previousCmd := ui.Cmd
	ui.Cmd = ui.Super
	defer func() { ui.Cmd = previousCmd }()
	a := New()
	if err := a.noteEditor().ReplaceUser("hello"); err != nil {
		t.Fatal(err)
	}
	saveCalls := 0
	installTestRegistry(t, a, keys.Darwin,
		keys.Binding{
			ID: "editor.format.bold", Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+B")},
			Scope: keys.ScopeEditor, Owner: keys.OwnerEditor,
		},
		keys.Binding{
			ID: "test.save", Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+S")},
			Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor,
			Run: func() { saveCalls++ },
		},
	)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()

	tt.Key(ui.Super, ui.KeyA)
	tt.Frame()
	tt.Key(ui.Super, ui.KeyB)
	tt.Frame()
	if got := a.documentSource(); !strings.Contains(got, "**hello**") {
		t.Fatalf("Cmd+B did not reach the editor: %q (focused=%v)", got, a.noteEditor().FocusCommands().Focused())
	}
	if saveCalls != 0 {
		t.Fatalf("the router ran an editor-owned chord: save calls = %d", saveCalls)
	}

	before := a.documentSource()
	tt.Key(ui.Super, ui.KeyS)
	tt.Frame()
	if saveCalls != 1 {
		t.Fatalf("Cmd+S binding calls = %d, want 1", saveCalls)
	}
	if a.documentSource() != before {
		t.Fatalf("Cmd+S changed the document: %q", a.documentSource())
	}
}

func TestTypingLetterDoesNotFireBinding(t *testing.T) {
	a := New()
	if err := a.noteEditor().ReplaceUser(""); err != nil {
		t.Fatal(err)
	}
	calls := 0
	installTestRegistry(t, a, keys.Darwin, keys.Binding{
		ID: "test.bold", Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+B")},
		Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Run: func() { calls++ },
	})
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Type("b")
	tt.Frame()
	if calls != 0 {
		t.Fatalf("typing a letter fired a modifier binding: calls = %d", calls)
	}
	if got := a.documentSource(); !strings.Contains(got, "b") {
		t.Fatalf("typed letter did not reach the editor: %q", got)
	}
}

func TestEscapeClosesPanelAndReturnsToEditor(t *testing.T) {
	a := New()
	a.panelOpen = true
	installTestRegistry(t, a, keys.Darwin, keys.Binding{
		ID: "panel.escape", Chords: []keys.Chord{keys.MustParse("Escape")},
		Scope: keys.ScopePanel, Owner: keys.OwnerExecutor, AllowBare: true,
		Run: a.closePanelToEditor,
	})
	tt := ui.NewTester(func(c *ui.Context) {
		panel := keys.BindElement(c, ui.Column(c), keys.ScopePanel)
		panel.Children(func() {
			ui.Button(c, "panel action").AutoFocus()
		})
	}, 600, 400)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.panelOpen {
		t.Fatal("Escape inside the panel did not close it")
	}
	if a.noteEditor() == nil || a.noteEditor().FocusCommands() == nil {
		t.Fatal("the editor is unavailable")
	}

	// The editor keeps its own Escape: with the caret in the body, the same
	// key must not close the panel behind it.
	a.panelOpen = true
	viewTester := ui.NewTester(a.View, 1200, 800)
	viewTester.Frame()
	viewTester.Frame()
	a.noteEditor().FocusCommands().Focus()
	viewTester.Frame()
	viewTester.Key(0, ui.KeyEscape)
	viewTester.Frame()
	if !a.panelOpen {
		t.Fatal("Escape in the editor closed the panel")
	}
	// The command's other half: closing the panel asks the editor for the
	// keyboard. The editor is drawn by View, so the request lands.
	a.closePanelToEditor()
	viewTester.Frame()
	if a.panelOpen {
		t.Fatal("closePanelToEditor left the panel open")
	}
	if !a.noteEditor().FocusCommands().Focused() {
		t.Fatal("closePanelToEditor did not return focus to the editor")
	}
}

func TestPanelFilesChord(t *testing.T) {
	a := New()
	a.panelOpen = true
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyE)
	tt.Frame()
	if a.panelOpen {
		t.Fatal("Cmd+Shift+E did not toggle the files panel")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	tt.Frame()
	if !a.panelOpen {
		t.Fatal("the hidden Shift+Cmd+L alias did not toggle the files panel")
	}
	if got := keys.MenuAccelerator("panel.files.toggle"); got != "CmdOrCtrl+Shift+E" {
		t.Fatalf("menu accelerator = %q, want the canonical chord", got)
	}
}

// TestNoLiteralHintsInUI enforces the single registration point: no
// nativeui production string may spell a chord. Keys live in the registry and
// its formatter.
func TestNoLiteralHintsInUI(t *testing.T) {
	root := "."
	forbidden := []string{"⌘", "⇧", "⌥", "⌃", "CmdOrCtrl+", "Shift+CmdOrCtrl"}
	checked := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "keys" && strings.Contains(filepath.ToSlash(path), "workbench/framework/keys") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		// The two legitimate declaration sites: the composition root that
		// registers application bindings, and the editor's own table that the
		// registry mirrors for display. Presentation code may not spell one.
		slash := filepath.ToSlash(path)
		if slash == "shortcuts.go" || strings.HasSuffix(slash, "/shortcuts.go") ||
			strings.HasSuffix(slash, "editor/inputadapter/shortcut.go") {
			return nil
		}
		parsed, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		checked++
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			for _, bad := range forbidden {
				if strings.Contains(literal.Value, bad) {
					t.Errorf("%s:%d contains the literal chord %s", path, literal.Pos(), literal.Value)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("the literal scan found no files")
	}
}

// TestShortcutDisplayProjection verifies the platform-correct projections the
// menus, palette and cheat sheet read, without changing runtime.GOOS.
func TestShortcutDisplayProjection(t *testing.T) {
	mac := keys.NewRegistryFor(keys.Darwin)
	mac.MustRegister(keys.Binding{
		ID: "panel.files.toggle", Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Shift+E")},
		Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Run: func() {},
		Menu: keys.MenuPolicy{ShowAccelerator: true},
	})
	if err := mac.Freeze(); err != nil {
		t.Fatal(err)
	}
	keys.Use(mac)
	if got := keys.Hint("panel.files.toggle"); got != "⌘⇧E" {
		t.Fatalf("mac hint = %q", got)
	}
	windows := keys.NewRegistryFor(keys.Windows)
	windows.MustRegister(keys.Binding{
		ID: "panel.files.toggle", Chords: []keys.Chord{keys.MustParse("CmdOrCtrl+Shift+E")},
		Scope: keys.ScopeGlobal, Owner: keys.OwnerExecutor, Run: func() {},
		Menu: keys.MenuPolicy{ShowAccelerator: true},
	})
	if err := windows.Freeze(); err != nil {
		t.Fatal(err)
	}
	keys.Use(windows)
	if got := keys.Hint("panel.files.toggle"); got != "Ctrl+Shift+E" {
		t.Fatalf("windows hint = %q", got)
	}
	if got := keys.MenuAccelerator("panel.files.toggle"); got != "CmdOrCtrl+Shift+E" {
		t.Fatalf("windows menu accelerator = %q", got)
	}
}

func TestCmdWClosesActiveTab(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"Alpha.md": "# Alpha\n",
		"Beta.md":  "# Beta\n",
	})
	before := len(a.workspaceState.Tabs)
	if before != 2 {
		t.Fatalf("fixture tabs = %d, want 2", before)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if got := len(a.workspaceState.Tabs); got != before-1 {
		t.Fatalf("Cmd+W left %d tabs, want %d", got, before-1)
	}
}

func TestCtrlTabCyclesTabs(t *testing.T) {
	a, _ := windowTestApp(t, map[string]string{
		"Alpha.md": "# Alpha\n",
		"Beta.md":  "# Beta\n",
	})
	active := a.workspaceState.ActiveTab
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if a.workspaceState.ActiveTab == active {
		t.Fatal("Ctrl+Tab did not move to the next tab")
	}
	next := a.workspaceState.ActiveTab
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	tt.Frame()
	if a.workspaceState.ActiveTab != active {
		t.Fatalf("Ctrl+Shift+Tab moved to %q, want %q", a.workspaceState.ActiveTab, active)
	}
	if next == active {
		t.Fatal("the fixture has one tab")
	}
}

// TestNoDuplicateMenuAccelerators walks the whole menu, system-role subtrees
// included. Two items claiming one key means the OS dispatches whichever it
// finds first, which is how a keyboard shortcut stops matching its label.
func TestNoDuplicateMenuAccelerators(t *testing.T) {
	a := New()
	seen := map[string]string{}
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			if item == nil {
				continue
			}
			if item.Accelerator != "" {
				if previous, ok := seen[item.Accelerator]; ok {
					t.Fatalf("accelerator %q is claimed by %q and %q", item.Accelerator, previous, item.Label)
				}
				seen[item.Accelerator] = item.Label
			}
			if len(item.Submenu) > 0 {
				walk(item.Submenu)
			}
		}
	}
	walk(a.nativeMenu().Items())
	if seen["CmdOrCtrl+W"] == "" {
		t.Fatalf("Cmd+W has no menu item after the Close takeover; accelerators=%v", seen)
	}
}
