package nativeui

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	settingsui "github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/settings"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEditorKeymapPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.noteEditor().ModalCommands().Keymap() != "default" {
		t.Fatal(a.noteEditor().ModalCommands().Keymap())
	}
	a.setEditorKeymap("vim")
	b := newConfigTestApp()
	if b.noteEditor().ModalCommands().Keymap() != "vim" {
		t.Fatalf("restored %q", b.noteEditor().ModalCommands().Keymap())
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("TARN_CONFIG_DIR"), "editor.json"), []byte(`{"keymap":"unknown"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := newConfigTestApp().noteEditor().ModalCommands().Keymap(); got != "default" {
		t.Fatal(got)
	}
}

func TestEditorKeymapSettingsUI(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("按键模式：Vim"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.noteEditor().ModalCommands().Keymap() != "vim" {
		t.Fatal(a.noteEditor().ModalCommands().Keymap())
	}
	if err := tt.Click("按键模式：默认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.noteEditor().ModalCommands().Keymap() != "default" {
		t.Fatal(a.noteEditor().ModalCommands().Keymap())
	}
}

func TestSourceRevealPreferenceIsInformational(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("源码展开偏好") || !tt.HasText("当前策略暂不支持自定义") {
		t.Fatal("settings page does not explain the current source reveal policy")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("TARN_CONFIG_DIR"), "editor.json")); !os.IsNotExist(err) {
		t.Fatalf("showing the informational row wrote editor settings: %v", err)
	}
}

func TestSmartTypographyDefaultsAndReload(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		want         bool
	}{
		{name: "missing file", want: true},
		{name: "legacy keymap", config: `{"keymap":"vim"}`, want: true},
		{name: "enabled", config: `{"keymap":"vim","smartTypography":true}`, want: true},
		{name: "disabled", config: `{"keymap":"vim","smartTypography":false}`, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TARN_CONFIG_DIR", t.TempDir())
			if tc.config != "" {
				if err := os.WriteFile(filepath.Join(os.Getenv("TARN_CONFIG_DIR"), "editor.json"), []byte(tc.config), 0600); err != nil {
					t.Fatal(err)
				}
			}
			a := newConfigTestApp()
			if a.smartTypography() != tc.want || a.noteEditor().PresentationCommands().Settings().DisableSmartTypography != !tc.want {
				t.Fatalf("smartTypography = %v, editor disabled = %v; want enabled %v", a.smartTypography(), a.noteEditor().PresentationCommands().Settings().DisableSmartTypography, tc.want)
			}
		})
	}
}

func TestSmartTypographyAndKeymapSaveTogether(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.setEditorKeymap("vim")
	a.setSmartTypography(false)
	b := newConfigTestApp()
	if b.smartTypography() || b.noteEditor().ModalCommands().Keymap() != "vim" {
		t.Fatalf("typography save restored enabled=%v keymap=%q", b.smartTypography(), b.noteEditor().ModalCommands().Keymap())
	}
	b.setEditorKeymap("helix")
	c := newConfigTestApp()
	if c.smartTypography() || !c.noteEditor().PresentationCommands().Settings().DisableSmartTypography || c.noteEditor().ModalCommands().Keymap() != "helix" {
		t.Fatalf("keymap save restored enabled=%v disabled=%v keymap=%q", c.smartTypography(), c.noteEditor().PresentationCommands().Settings().DisableSmartTypography, c.noteEditor().ModalCommands().Keymap())
	}
	c.setSmartTypography(true)
	d := newConfigTestApp()
	if !d.smartTypography() || d.noteEditor().PresentationCommands().Settings().DisableSmartTypography || d.noteEditor().ModalCommands().Keymap() != "helix" {
		t.Fatalf("re-enable restored enabled=%v disabled=%v keymap=%q", d.smartTypography(), d.noteEditor().PresentationCommands().Settings().DisableSmartTypography, d.noteEditor().ModalCommands().Keymap())
	}
}

func TestSmartTypographySettingsToggle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.AppearancePage)
	a.settingsPanel.SetScrollOffset(600)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("智能排版") {
		t.Fatal("missing smart typography setting")
	}
	for _, enabled := range []bool{false, true} {
		if err := tt.Click("智能排版开关"); err != nil {
			t.Fatal(err)
		}
		// The click updates the active editor without waiting for another frame.
		if a.smartTypography() != enabled || a.editorOptions().DisableSmartTypography != !enabled || a.noteEditor().PresentationCommands().Settings().DisableSmartTypography != !enabled {
			t.Fatalf("toggle: enabled=%v options disabled=%v editor disabled=%v; want enabled %v", a.smartTypography(), a.editorOptions().DisableSmartTypography, a.noteEditor().PresentationCommands().Settings().DisableSmartTypography, enabled)
		}
		saved := a.loadEditorSettings()
		if saved.SmartTypography == nil || *saved.SmartTypography != enabled {
			t.Fatalf("saved smartTypography = %v, want %v", saved.SmartTypography, enabled)
		}
		tt.Frame()
	}
}

func TestVimBlockWalkDefaultsToLinesAndPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if got := a.vimBlockWalk(); got != settingsui.BlockWalkLines ||
		a.noteEditor().PresentationCommands().Settings().VimBlockWalk != settingsui.BlockWalkLines {
		t.Fatalf("block walk should default to virtual lines, got app=%q", got)
	}
	a.setVimBlockWalk(settingsui.BlockWalkOneStop)
	b := newConfigTestApp()
	if b.vimBlockWalk() != settingsui.BlockWalkOneStop ||
		b.noteEditor().PresentationCommands().Settings().VimBlockWalk != settingsui.BlockWalkOneStop {
		t.Fatalf("single-stop block walk was not restored: app=%q editor=%q",
			b.vimBlockWalk(), b.noteEditor().PresentationCommands().Settings().VimBlockWalk)
	}
	b.setVimBlockWalk(settingsui.BlockWalkLines)
	if c := newConfigTestApp(); c.vimBlockWalk() != settingsui.BlockWalkLines ||
		c.noteEditor().PresentationCommands().Settings().VimBlockWalk != settingsui.BlockWalkLines {
		t.Fatalf("virtual-line block walk was not restored: app=%q", c.vimBlockWalk())
	}
}

func TestHeadingMarkerRevealDefaultsOffAndPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.headingMarkerReveal() || a.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("heading marker reveal preference should default off")
	}
	a.setHeadingMarkerReveal(true)
	b := newConfigTestApp()
	if !b.headingMarkerReveal() || !b.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("heading marker reveal preference was not restored")
	}
	b.setHeadingMarkerReveal(false)
	if c := newConfigTestApp(); c.headingMarkerReveal() || c.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("disabled heading marker reveal preference was not restored")
	}
}

func TestHeadingMarkerRevealSettingsToggleThroughEditorPage(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("标题标记按空格展开开关"); err != nil {
		t.Fatal(err)
	}
	if !a.headingMarkerReveal() || !a.noteEditor().PresentationCommands().Settings().HeadingMarkerReveal {
		t.Fatal("settings toggle did not update editor heading reveal behavior")
	}
	if saved := a.loadEditorSettings(); saved.HeadingMarkerReveal == nil || !*saved.HeadingMarkerReveal {
		t.Fatal("settings toggle did not persist heading marker reveal behavior")
	}
}

func TestVimBlockWalkSettingsToggle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	a.setEditorKeymap("vim")
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	for _, tc := range []struct{ label, want string }{
		{"单停靠 + 滑动", settingsui.BlockWalkOneStop},
		{"虚拟行", settingsui.BlockWalkLines},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		gotApp := a.vimBlockWalk()
		gotEditor := a.noteEditor().PresentationCommands().Settings().VimBlockWalk
		if gotApp != tc.want || gotEditor != tc.want {
			t.Fatalf("clicking %q left app=%q editor=%q, want %q", tc.label, gotApp, gotEditor, tc.want)
		}
		if saved := a.loadEditorSettings(); saved.VimBlockWalk != tc.want {
			t.Fatalf("saved vimBlockWalk = %q, want %q", saved.VimBlockWalk, tc.want)
		}
		tt.Frame()
	}
}

func TestCursorSettingsDefaultOffAndPersist(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.cursorFade() || a.smoothCursor() || a.hideMouseCursor() || a.mouseCursorHidden || a.editorOptions().CursorFade || a.editorOptions().SmoothCursor {
		t.Fatal("cursor effects should default off")
	}
	a.setCursorFade(true)
	a.setSmoothCursor(true)
	a.setHideMouseCursor(true)
	b := newConfigTestApp()
	if !b.cursorFade() || !b.smoothCursor() || !b.hideMouseCursor() || !b.editorOptions().CursorFade || !b.editorOptions().SmoothCursor {
		t.Fatal("cursor settings were not restored from settings")
	}
	b.setCursorFade(false)
	b.setSmoothCursor(false)
	b.setHideMouseCursor(false)
	c := newConfigTestApp()
	if c.cursorFade() || c.smoothCursor() || c.hideMouseCursor() || c.editorOptions().CursorFade || c.editorOptions().SmoothCursor {
		t.Fatal("disabled cursor settings were not restored")
	}
}

func TestSearchMatchPulseSettingDefaultAndPersist(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.searchMatchPulse() || a.editorOptions().SearchMatchPulse || a.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("search match pulse should default off")
	}
	a.setSearchMatchPulse(true)
	b := newConfigTestApp()
	if !b.searchMatchPulse() || !b.editorOptions().SearchMatchPulse || !b.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("search match pulse was not restored from settings")
	}
	if saved := a.loadEditorSettings(); saved.SearchMatchPulse == nil || !*saved.SearchMatchPulse {
		t.Fatal("search match pulse was not saved")
	}
	b.setSearchMatchPulse(false)
	if c := newConfigTestApp(); c.searchMatchPulse() || c.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("disabled search match pulse was not restored")
	}
}

func TestSearchMatchPulseSettingToggleThroughEditorPage(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索命中轻微动效开关"); err != nil {
		t.Fatal(err)
	}
	if !a.searchMatchPulse() || !a.noteEditor().PresentationCommands().Settings().SearchMatchPulse {
		t.Fatal("settings toggle did not enable search match pulse")
	}
	if saved := a.loadEditorSettings(); saved.SearchMatchPulse == nil || !*saved.SearchMatchPulse {
		t.Fatal("settings toggle did not persist search match pulse")
	}
}

func TestVimYankFlashSettingDefaultAndPersist(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	if a.vimYankFlash() || a.editorOptions().VimYankFlash || a.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("Vim yank flash should default off")
	}
	a.setEditorKeymap("vim")
	a.setVimYankFlash(true)
	b := newConfigTestApp()
	if !b.vimYankFlash() || !b.editorOptions().VimYankFlash || !b.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("Vim yank flash was not restored from settings")
	}
	if saved := a.loadEditorSettings(); saved.VimYankFlash == nil || !*saved.VimYankFlash {
		t.Fatal("Vim yank flash was not saved")
	}
	b.setVimYankFlash(false)
	if c := newConfigTestApp(); c.vimYankFlash() || c.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("disabled Vim yank flash was not restored")
	}
}

func TestVimYankFlashSettingsToggleAndVisibility(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	standard := ui.NewTester(a.View, 1200, 800)
	standard.Frame()
	if standard.HasText("Vim 复制选区闪显") {
		t.Fatal("Vim-only yank setting is visible in default keymap")
	}
	a.setEditorKeymap("vim")
	standard.Frame()
	// The Vim group sits at the top of the editor page, so the row is in the
	// viewport without scrolling; a fixed offset past the rewritten page used
	// to put it above the clip and the tester reported no visible area. Check
	// the row really has a box, then click it.
	rect, ok := standard.Find("Vim 复制选区闪显开关")
	if !ok || rect.W <= 0 || rect.H <= 0 {
		t.Fatalf("Vim yank flash toggle has no visible row: found=%v rect=%+v", ok, rect)
	}
	if err := standard.Click("Vim 复制选区闪显开关"); err != nil {
		t.Fatal(err)
	}
	if !a.vimYankFlash() || !a.noteEditor().PresentationCommands().Settings().VimYankFlash {
		t.Fatal("Vim yank flash toggle did not update app and editor")
	}
}

func TestCursorSettingsToggleThroughEditorPage(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.setEditorKeymap("vim")
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	for _, tc := range []struct {
		label string
		set   func() bool
		opt   func() bool
	}{
		{"光标淡入淡出开关", func() bool { return a.cursorFade() }, func() bool { return a.noteEditor().PresentationCommands().Settings().CursorFade }},
		{"平滑光标开关", func() bool { return a.smoothCursor() }, func() bool { return a.noteEditor().PresentationCommands().Settings().SmoothCursor }},
		{i18n.SettingsHideMouseCursor(), func() bool { return a.hideMouseCursor() }, func() bool { return a.hideMouseCursor() }},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		if !tc.set() || !tc.opt() {
			t.Fatalf("%s did not update app and editor options", tc.label)
		}
		saved := a.loadEditorSettings()
		if (tc.label == "光标淡入淡出开关" && (saved.CursorFade == nil || !*saved.CursorFade)) ||
			(tc.label == "平滑光标开关" && (saved.SmoothCursor == nil || !*saved.SmoothCursor)) {
			t.Fatalf("%s was not persisted", tc.label)
		}
		if tc.label == i18n.SettingsHideMouseCursor() && (saved.HideMouseCursor == nil || !*saved.HideMouseCursor) {
			t.Fatalf("%s was not persisted", tc.label)
		}
		tt.Frame()
	}
}

func TestHideMouseCursorAfterTypingAndVimInputUntilIdle(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.setHideMouseCursor(true)
	tt := ui.NewTester(a.View, 1200, 800)
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Move(700, 400)
	tt.Type("x")
	if !a.mouseCursorHidden {
		t.Fatal("typing did not hide the mouse pointer")
	}
	if got := tt.Cursor(); got != ui.CursorNone {
		t.Fatalf("native pointer cursor = %v after typing, want CursorNone", got)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.mouseCursorHidden || tt.Cursor() == ui.CursorNone {
		t.Fatal("pointer was not restored after typing stopped")
	}
	a.setEditorKeymap("vim")
	a.noteEditor().FocusCommands().Focus()
	tt.Frame()
	tt.Key(0, ui.KeyJ)
	if !a.mouseCursorHidden {
		t.Fatal("Vim key operation did not hide the mouse pointer")
	}
	if got := tt.Cursor(); got != ui.CursorNone {
		t.Fatalf("native pointer cursor = %v after Vim input, want CursorNone", got)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.mouseCursorHidden || tt.Cursor() == ui.CursorNone {
		t.Fatal("pointer was not restored after Vim input stopped")
	}
}

func TestEditorSettingsHideModeSpecificRows(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	a.settingsPanel.SetPage(settingsui.EditorPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if tt.HasText("块内导航") || tt.HasText("平滑光标") {
		t.Fatal("modal-only settings should be hidden in default keymap")
	}
	a.setEditorKeymap("helix")
	tt.Frame()
	if !tt.HasText("平滑光标") || tt.HasText("块内导航") {
		t.Fatal("Helix should show smooth cursor only")
	}
	a.setEditorKeymap("vim")
	tt.Frame()
	if !tt.HasText("平滑光标") || !tt.HasText("块内导航") {
		t.Fatal("Vim should show Vim and modal cursor settings")
	}
}
