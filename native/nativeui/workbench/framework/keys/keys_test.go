package keys

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseChordTable(t *testing.T) {
	cases := map[string]struct {
		mods Mods
		key  Key
	}{
		"CmdOrCtrl+Shift+L": {ModPrimary | ModShift, "L"},
		"CmdOrCtrl+,":       {ModPrimary, ","},
		"CmdOrCtrl++":       {ModPrimary, "+"},
		"Ctrl+Tab":          {ModControl, "Tab"},
		"Alt+Up":            {ModAlt, "Up"},
		"shift+home":        {ModShift, "Home"},
		"F5":                {0, "F5"},
		"f24":               {0, "F24"},
		"BracketLeft":       {0, "["},
		"]":                 {0, "]"},
		"slash":             {0, "/"},
		"equal":             {0, "="},
		"minus":             {0, "-"},
		"PageDown":          {0, "PageDown"},
		"Escape":            {0, "Escape"},
		"1":                 {0, "1"},
	}
	for input, want := range cases {
		chord, err := Parse(input)
		if err != nil {
			t.Fatalf("Parse(%q): %v", input, err)
		}
		if chord.Mods != want.mods || chord.Key != want.key {
			t.Fatalf("Parse(%q) = %+v, want mods=%d key=%q", input, chord, want.mods, want.key)
		}
	}
}

func TestParseRejectsUnknownAndPhysicalSuper(t *testing.T) {
	for _, input := range []string{"Cmd+S", "Super+S", "CmdOrCtrl+Banana", "", "Shift+"} {
		if _, err := Parse(input); err == nil {
			t.Fatalf("Parse(%q) accepted a bad chord", input)
		}
	}
}

func TestDisplayMac(t *testing.T) {
	cases := map[string]string{
		"CmdOrCtrl+Shift+L":     "⌘⇧L",
		"CmdOrCtrl+Alt+S":       "⌘⌥S",
		"Ctrl+Shift+Tab":        "⌃⇧⇥",
		"CmdOrCtrl+,":           "⌘,",
		"CmdOrCtrl+[":           "⌘[",
		"CmdOrCtrl+Shift+Right": "⌘⇧→",
		"CmdOrCtrl+F5":          "⌘F5",
		"Escape":                "esc",
		"Enter":                 "↩",
	}
	for input, want := range cases {
		if got := MustParse(input).Display(Darwin); got != want {
			t.Fatalf("Display(%q, darwin) = %q, want %q", input, got, want)
		}
	}
}

func TestDisplayWindowsLinux(t *testing.T) {
	cases := map[string]string{
		"CmdOrCtrl+Shift+L":     "Ctrl+Shift+L",
		"Ctrl+Shift+Tab":        "Ctrl+Shift+Tab",
		"CmdOrCtrl+,":           "Ctrl+,",
		"CmdOrCtrl+Shift+Right": "Ctrl+Shift+Right",
		"CmdOrCtrl+PageDown":    "Ctrl+PageDown",
		"Escape":                "Esc",
	}
	for _, platform := range []Platform{Windows, Linux} {
		for input, want := range cases {
			got := MustParse(input).Display(platform)
			if got != want {
				t.Fatalf("Display(%q, %s) = %q, want %q", input, platform, got, want)
			}
			if strings.Contains(got, "⌘") || strings.Contains(got, "⇧") {
				t.Fatalf("Display(%q, %s) leaked a mac symbol: %q", input, platform, got)
			}
		}
	}
}

func TestAcceleratorGrammar(t *testing.T) {
	cases := map[string]string{
		"CmdOrCtrl++":       "CmdOrCtrl++",
		"CmdOrCtrl+,":       "CmdOrCtrl+,",
		"Ctrl+Tab":          "Ctrl+Tab",
		"CmdOrCtrl+Shift+L": "CmdOrCtrl+Shift+L",
		"CmdOrCtrl+Alt+S":   "CmdOrCtrl+Alt+S",
	}
	for input, want := range cases {
		if got := MustParse(input).Accelerator(); got != want {
			t.Fatalf("Accelerator(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestUIMapping(t *testing.T) {
	mods, key := MustParse("CmdOrCtrl+Shift+[ ").UI()
	if mods != ui.Cmd|ui.Shift || key != ui.KeyBracketLeft {
		t.Fatalf("UI() = %d/%d, want Cmd|Shift and bracket left", mods, key)
	}
	mods, key = MustParse("Ctrl+Tab").UI()
	if mods != ui.Ctrl || key != ui.KeyTab {
		t.Fatalf("UI(Ctrl+Tab) = %d/%d", mods, key)
	}
}

func executor(id ID, scope Scope, run func()) Binding {
	return Binding{
		ID: id, Chords: []Chord{MustParse("CmdOrCtrl+K")}, Scope: scope,
		Owner: OwnerExecutor, Run: run, Menu: MenuPolicy{ShowAccelerator: true},
	}
}

func TestDuplicateChordRejected(t *testing.T) {
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(executor("one", ScopeGlobal, func() {}))
	reg.MustRegister(executor("two", ScopeGlobal, func() {}))
	err := reg.Freeze()
	if err == nil || !strings.Contains(err.Error(), "E3") {
		t.Fatalf("Freeze() = %v, want E3 duplicate", err)
	}
}

func TestCrossScopeRequiresPrecedenceNote(t *testing.T) {
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(executor("one", ScopeGlobal, func() {}))
	reg.MustRegister(executor("two", ScopePanel, func() {}))
	if err := reg.Freeze(); err == nil || !strings.Contains(err.Error(), "E4") {
		t.Fatalf("Freeze() = %v, want E4 cross-scope conflict", err)
	}

	reg = NewRegistryFor(Darwin)
	first := executor("one", ScopeGlobal, func() {})
	first.PrecedenceNote = "window level"
	second := executor("two", ScopePanel, func() {})
	second.PrecedenceNote = "the focused panel is nearer in the chain"
	reg.MustRegister(first)
	reg.MustRegister(second)
	if err := reg.Freeze(); err != nil {
		t.Fatalf("documented precedence rejected: %v", err)
	}
}

func TestOwnerRules(t *testing.T) {
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(Binding{ID: "bad", Chords: []Chord{MustParse("CmdOrCtrl+K")}, Scope: ScopeGlobal, Owner: OwnerExecutor})
	if err := reg.Freeze(); err == nil || !strings.Contains(err.Error(), "E2") {
		t.Fatalf("executor without Run = %v, want E2", err)
	}

	reg = NewRegistryFor(Darwin)
	reg.MustRegister(Binding{ID: "bad", Chords: []Chord{MustParse("CmdOrCtrl+K")}, Scope: ScopeEditor, Owner: OwnerEditor, Run: func() {}})
	if err := reg.Freeze(); err == nil || !strings.Contains(err.Error(), "E2") {
		t.Fatalf("editor with Run = %v, want E2", err)
	}
}

func TestPlatformNormalizationCollision(t *testing.T) {
	reg := NewRegistryFor(Windows)
	reg.MustRegister(Binding{
		ID: "bad", Chords: []Chord{MustParse("CmdOrCtrl+Ctrl+S")}, Scope: ScopeGlobal,
		Owner: OwnerExecutor, Run: func() {},
	})
	if err := reg.Freeze(); err == nil || !strings.Contains(err.Error(), "E6") {
		t.Fatalf("Freeze() = %v, want E6", err)
	}
}

func TestGlobalBareBindingRejected(t *testing.T) {
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(Binding{ID: "bare", Chords: []Chord{MustParse("B")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}})
	if err := reg.Freeze(); err == nil || !strings.Contains(err.Error(), "E6") {
		t.Fatalf("global bare binding = %v, want E6", err)
	}
}

func TestHintUnknownIDIsEmptyAndRecorded(t *testing.T) {
	ResetForTest()
	if got := Hint("missing.binding"); got != "" {
		t.Fatalf("Hint(unknown) = %q, want empty", got)
	}
	missing := Current().Missing()
	if len(missing) != 1 || missing[0].ID != "missing.binding" || missing[0].Count != 1 {
		t.Fatalf("Missing() = %+v", missing)
	}
	if got := Tooltip("Save", "missing.binding"); got != "Save" {
		t.Fatalf("Tooltip(unknown) = %q, want the label alone", got)
	}
	if _, _, ok := UIChord("missing.binding"); ok {
		t.Fatal("UIChord(unknown) reported a chord")
	}
}

func TestTooltipFormat(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(Binding{ID: "file.save", Chords: []Chord{MustParse("CmdOrCtrl+S")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	Use(reg)
	if got := Tooltip("Save", "file.save"); got != "Save · ⌘S" {
		t.Fatalf("Tooltip = %q", got)
	}
	if got := Tooltip("", "file.save"); got != "⌘S" {
		t.Fatalf("Tooltip(empty label) = %q", got)
	}
}

func TestHintIsPlatformCorrect(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(Binding{ID: "panel.files", Chords: []Chord{MustParse("CmdOrCtrl+Shift+E")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}, Menu: MenuPolicy{ShowAccelerator: true}})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	Use(reg)
	if got := Hint("panel.files"); got != "⌘⇧E" {
		t.Fatalf("darwin hint = %q", got)
	}
	if got := HintOn("panel.files", Windows); got != "Ctrl+Shift+E" {
		t.Fatalf("windows hint = %q", got)
	}
	if strings.Contains(HintOn("panel.files", Linux), "⌘") {
		t.Fatalf("linux hint is not platform correct: %q", HintOn("panel.files", Linux))
	}
	if got := MenuAccelerator("panel.files"); got != "CmdOrCtrl+Shift+E" {
		t.Fatalf("MenuAccelerator = %q", got)
	}
	if id, ok := AcceleratorFor("CmdOrCtrl+Shift+E"); !ok || id != "panel.files" {
		t.Fatalf("AcceleratorFor = %q, %v", id, ok)
	}
}

func TestHiddenAliasIsExecutableButNotDisplayed(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	reg.MustRegister(Binding{
		ID: "panel.files", Chords: []Chord{
			MustParse("CmdOrCtrl+Shift+E"),
			{Hidden: true, Platforms: MaskAll, Mods: ModPrimary | ModShift, Key: "L"},
		},
		Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}, Menu: MenuPolicy{ShowAccelerator: true},
	})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	Use(reg)
	if got := Hint("panel.files"); got != "⌘⇧E" {
		t.Fatalf("hidden alias was displayed: %q", got)
	}
	b, _ := Current().Binding("panel.files")
	if len(b.ChordsFor(Darwin)) != 2 {
		t.Fatalf("hidden alias is not executable: %+v", b.ChordsFor(Darwin))
	}
}

func TestRouteWindowRunsBindingAndSkipsEditor(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	calls := 0
	reg.MustRegister(Binding{ID: "file.save", Chords: []Chord{MustParse("CmdOrCtrl+S")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() { calls++ }})
	reg.MustRegister(Binding{ID: "editor.bold", Chords: []Chord{MustParse("CmdOrCtrl+B")}, Scope: ScopeEditor, Owner: OwnerEditor})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(reg)
	tester := ui.NewTester(func(c *ui.Context) {
		router.RouteWindow(c, FocusSnapshot{})
	}, 400, 300)
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyS)
	tester.Frame()
	if calls != 1 {
		t.Fatalf("save calls = %d, want 1", calls)
	}

	// The editor-owned chord is never registered at the window: the toolkit
	// has no handler, so the key is not delivered to the router.
	tester.Key(ui.Cmd, ui.KeyB)
	tester.Frame()
	if calls != 1 {
		t.Fatalf("editor-owned chord reached the router: calls = %d", calls)
	}
}

func TestRouteWindowSkipsWhenOverlayOpen(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	calls := 0
	reg.MustRegister(Binding{ID: "file.save", Chords: []Chord{MustParse("CmdOrCtrl+S")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() { calls++ }})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(reg)
	tester := ui.NewTester(func(c *ui.Context) {
		router.RouteWindow(c, FocusSnapshot{OverlayOpen: true})
	}, 400, 300)
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyS)
	tester.Frame()
	if calls != 0 {
		t.Fatalf("global binding ran behind an overlay: calls = %d", calls)
	}
}

func TestRepeatRejectConsumesWithoutRunning(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	calls := 0
	reg.MustRegister(Binding{ID: "panel.toggle", Chords: []Chord{MustParse("CmdOrCtrl+Shift+E")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Repeat: RepeatReject, Run: func() { calls++ }})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(reg)
	tester := ui.NewTester(func(c *ui.Context) {
		router.RouteWindow(c, FocusSnapshot{})
	}, 400, 300)
	tester.Frame()
	tester.KeyRepeat(ui.Cmd|ui.Shift, ui.KeyE)
	tester.Frame()
	if calls != 0 {
		t.Fatalf("rejected repeat ran: calls = %d", calls)
	}
}

func TestRepeatAllowRunsOnRepeat(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	calls := 0
	reg.MustRegister(Binding{ID: "tabs.next", Chords: []Chord{MustParse("Ctrl+Tab")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Repeat: RepeatAllow, Run: func() { calls++ }})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(reg)
	tester := ui.NewTester(func(c *ui.Context) {
		router.RouteWindow(c, FocusSnapshot{})
	}, 400, 300)
	tester.Frame()
	tester.KeyRepeat(ui.Ctrl, ui.KeyTab)
	tester.Frame()
	if calls != 1 {
		t.Fatalf("allowed repeat calls = %d, want 1", calls)
	}
}

func TestBindElementScope(t *testing.T) {
	ResetForTest()
	reg := NewRegistryFor(Darwin)
	calls := 0
	reg.MustRegister(Binding{ID: "panel.escape", Chords: []Chord{MustParse("Escape")}, Scope: ScopePanel, Owner: OwnerExecutor, AllowBare: true, Run: func() { calls++ }})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(reg)
	tester := ui.NewTester(func(c *ui.Context) {
		panel := ui.Column(c).Gap(4)
		panel = router.BindElement(c, panel, ScopePanel)
		panel.Children(func() {
			ui.Button(c, "panel action").AutoFocus()
		})
	}, 400, 300)
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if calls != 1 {
		t.Fatalf("panel scope Escape calls = %d, want 1", calls)
	}
}

func TestNoDuplicateChordsInScope(t *testing.T) {
	reg := NewRegistryFor(Darwin)
	darwinPrimary := MustParse("CmdOrCtrl+A")
	darwinPrimary.Platforms = MaskDarwin
	darwinControl := MustParse("Ctrl+A")
	darwinControl.Platforms = MaskDarwin
	reg.MustRegister(Binding{ID: "a", Chords: []Chord{darwinPrimary}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}})
	reg.MustRegister(Binding{ID: "b", Chords: []Chord{darwinControl}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}})
	if err := reg.Freeze(); err != nil {
		t.Fatal(err)
	}
	// On darwin primary and physical Control are distinct keys, so neither
	// collides. On Windows/Linux they normalize to Ctrl+A and must fail.
	reg = NewRegistryFor(Windows)
	reg.MustRegister(Binding{ID: "a", Chords: []Chord{MustParse("CmdOrCtrl+A")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}})
	reg.MustRegister(Binding{ID: "b", Chords: []Chord{MustParse("Ctrl+A")}, Scope: ScopeGlobal, Owner: OwnerExecutor, Run: func() {}})
	if err := reg.Freeze(); err == nil {
		t.Fatal("windows normalized duplicate was accepted")
	}
}
