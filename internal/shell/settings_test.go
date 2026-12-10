package shell

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/config"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// ---- Accent integration ----

func TestAccentSettingsPersistAndFollowTheme(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.applyNativePreferences(a.loadNativePreferences())
	if a.accentID() != "red" {
		t.Fatalf("default accent=%q", a.accentID())
	}
	a.openSettings()
	var theme ui.Theme
	tt := ui.NewTester(func(c *ui.Context) { a.View(c); theme = *c.Theme() }, 1200, 800)
	tt.Frame()
	if !tt.HasText("重点色") {
		t.Fatal("missing accent palette")
	}
	fadeShot(t, tt.Image(), "accent-settings-red-light")
	if err := tt.Click("重点色：蓝色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.accentID() != "blue" || a.loadNativePreferences().Accent != "blue" {
		t.Fatal("accent click was not persisted")
	}
	if theme.Accent != appearance.From(appearance.Color("blue"), a.dark()).Accent {
		t.Fatal("theme did not use selected accent")
	}
	a.setThemeMode(themeDark)
	a.setAIEnabled(true)
	tt.Frame()
	if theme.Accent != appearance.From(appearance.Color("blue"), true).Accent {
		t.Fatal("accent did not adapt to dark theme")
	}
	fadeShot(t, tt.Image(), "accent-settings-blue-dark")
	restarted := newConfigTestApp()
	restarted.applyNativePreferences(restarted.loadNativePreferences())
	if restarted.accentID() != "blue" || restarted.themeMode() != themeDark || !restarted.aiEnabled() {
		t.Fatal("settings overwrote one another")
	}
	restarted.features.settings.Dispatch(Action{Kind: AccentChanged, AccentID: "unknown"})
	if restarted.accentID() != "red" {
		t.Fatal("invalid saved accent should fall back to red")
	}
}

func TestAccentDocumentThemeScreenshots(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	const src = "# 这是一个标题\n\n一个很长的段落，用来检查换行与滚动：在很长很长的文本里，排版应当把每一行都摆对，光标应当能落在任意两字之间。再加一些标点，括号（圆括号）、【方括号】、「引号」，以及 an occasional English sentence.\n\n## 添加文字样式\n\n你可以为文本添加各种样式，包括：**粗体**、*斜体*、~~删除线~~、[链接](https://example.com)、`行内代码`、==高亮==、#标签，以及公式 $a^2+b^2=c^2$。\n\n> 普通引用。\n> 第二行。\n\n> [!NOTE] 提示\n> callout 的正文。\n\n| 项目 | 内容 |\n| --- | --- |\n| 表格 | 与正文协调 |"
	for _, dark := range []bool{false, true} {
		a := newConfigTestApp()
		a.panelState.panelOpen = false
		a.panelState.panelW = 0
		a.panelState.panelWidth = 0
		name := "bear-style-red-light"
		if dark {
			a.setThemeMode(themeDark)
			name = "bear-style-red-dark"
		} else {
			a.setThemeMode(themeLight)
		}
		a.loadDoc(src)
		tt := ui.NewTester(a.View, 1200, 1000)
		tt.Frame()
		tt.Frame()
		if a.accentID() != "red" {
			t.Fatal("default must remain red")
		}
		fadeShot(t, tt.Image(), name)
	}
}

// ---- Host ----

func TestHostKeepsNavigationLocalAndRoutesTypedPreferenceRequests(t *testing.T) {
	var received []Action
	host := NewHost(Ports{
		Snapshot: func() ViewModel { return ViewModel{} },
		Dispatch: func(action Action) { received = append(received, action) },
	})
	host.OpenAt(AppearancePage)
	host.Dispatch(Action{Kind: SelectPage, Page: AssistantPage})
	if host.Page() != AssistantPage || len(received) != 0 {
		t.Fatalf("local page transition = %v, forwarded=%+v", host.Page(), received)
	}
	host.Dispatch(Action{Kind: ThemeChanged, Theme: ThemeDark})
	if len(received) != 1 || received[0].Kind != ThemeChanged || received[0].Theme != ThemeDark {
		t.Fatalf("routed preference actions = %+v", received)
	}
	host.Dispatch(Action{Kind: Close})
	if host.IsOpen() || len(received) != 1 {
		t.Fatalf("close state=%t, forwarded=%+v", host.IsOpen(), received)
	}
}

func TestHostRendersSnapshotAndRoutesViewActionsThroughPorts(t *testing.T) {
	var received []Action
	host := NewHost(Ports{
		Snapshot: func() ViewModel {
			return ViewModel{Appearance: Appearance{Theme: ThemeSystem}}
		},
		Dispatch: func(action Action) { received = append(received, action) },
	})
	host.OpenAt(AppearancePage)
	tester := ui.NewTester(func(c *ui.Context) { host.RenderDialog(c) }, 820, 620)
	tester.Frame()
	if !tester.HasText(i18n.SettingsAppearance()) {
		t.Fatal("host did not render the feature-owned settings dialog")
	}
	if err := tester.Click(i18n.ThemeDark()); err != nil {
		t.Fatal(err)
	}
	if len(received) != 1 || received[0].Kind != ThemeChanged || received[0].Theme != ThemeDark {
		t.Fatalf("view action port received %+v", received)
	}
}

// ---- Native adapter ----

type memorySettingsRepository struct {
	preferences config.Preferences
	editor      config.EditorSettings
}

func (r *memorySettingsRepository) LoadPreferences() (config.Preferences, error) {
	return r.preferences, nil
}
func (r *memorySettingsRepository) SavePreferences(value config.Preferences) error {
	r.preferences = value
	return nil
}
func (r *memorySettingsRepository) LoadEditorSettings() (config.EditorSettings, error) {
	return r.editor, nil
}
func (r *memorySettingsRepository) SaveEditorSettings(value config.EditorSettings) error {
	r.editor = value
	return nil
}
func (*memorySettingsRepository) LoadAssistantSettings() (config.AssistantSettings, error) {
	return config.DefaultAssistantSettings(), nil
}
func (*memorySettingsRepository) SaveAssistantSettings(config.AssistantSettings) error { return nil }
func (*memorySettingsRepository) LoadDocumentPropertyPreferences(string) (config.DocumentPropertyPreferences, error) {
	return config.DocumentPropertyPreferences{}, nil
}
func (*memorySettingsRepository) SaveDocumentPropertyPreferences(string, config.DocumentPropertyPreferences) error {
	return nil
}
func (*memorySettingsRepository) AssistantSettingsLocation() string { return "" }

var _ config.Repository = (*memorySettingsRepository)(nil)

func TestNativeHostOwnsPreferencePersistenceAndRuntimeProjection(t *testing.T) {
	repository := &memorySettingsRepository{preferences: config.DefaultPreferences(), editor: config.DefaultEditorSettings()}
	var appliedTheme ThemeMode
	host := NewNativeHost(NativePorts{
		Configuration: repository,
		ApplyTheme:    func(theme ThemeMode) { appliedTheme = theme },
	})
	if err := host.Load(); err != nil {
		t.Fatal(err)
	}
	host.Dispatch(Action{Kind: ThemeChanged, Theme: ThemeDark})
	host.Dispatch(Action{Kind: AccentChanged, AccentID: "blue"})
	host.Dispatch(Action{Kind: HideMouseCursorChanged, Enabled: true})
	host.Dispatch(Action{Kind: WindowBlurChanged, Enabled: false})
	host.Dispatch(Action{Kind: WindowOpacityChanged, Number: 0.55})

	runtime := host.Runtime()
	if runtime.Appearance.Theme != ThemeDark || runtime.Appearance.AccentID != "blue" {
		t.Fatalf("appearance runtime=%+v", runtime.Appearance)
	}
	if runtime.Appearance.WindowBlur || runtime.Appearance.WindowOpacity != 0.55 || repository.preferences.WindowBlur || repository.preferences.WindowOpacity != 0.55 {
		t.Fatalf("window backdrop runtime=%+v preferences=%+v", runtime.Appearance, repository.preferences)
	}
	if !runtime.Editor.HideMouseCursor {
		t.Fatalf("editor runtime=%+v", runtime.Editor)
	}
	if appliedTheme != ThemeDark || repository.preferences.Theme != config.ThemeDark || repository.preferences.Accent != "blue" {
		t.Fatalf("theme callback=%v preferences=%+v", appliedTheme, repository.preferences)
	}
	if repository.editor.HideMouseCursor == nil || !*repository.editor.HideMouseCursor {
		t.Fatalf("persisted editor settings=%+v", repository.editor)
	}
}

func TestLayoutPreferencesApplyAndPersist(t *testing.T) {
	repository := &memorySettingsRepository{preferences: config.DefaultPreferences(), editor: config.DefaultEditorSettings()}
	var flat, tabsInside bool
	host := NewNativeHost(NativePorts{
		Configuration: repository,
		ApplyLayout:   func(f, inside bool) { flat, tabsInside = f, inside },
	})
	if err := host.Load(); err != nil {
		t.Fatal(err)
	}
	host.Dispatch(Action{Kind: FlatEditorChanged, Enabled: true})
	host.Dispatch(Action{Kind: TabsInsideChanged, Enabled: false})
	runtime := host.Runtime()
	if !runtime.Appearance.FlatEditor || runtime.Appearance.TabsInside {
		t.Fatalf("layout runtime=%+v", runtime.Appearance)
	}
	if !flat || tabsInside {
		t.Fatalf("applied layout=(%v,%v)", flat, tabsInside)
	}
	if !repository.preferences.FlatEditor || repository.preferences.TabsInside {
		t.Fatalf("persisted layout=%+v", repository.preferences)
	}
}

func TestEditorTypePreferenceRoundTripsAcrossAdapters(t *testing.T) {
	repository := &memorySettingsRepository{preferences: config.DefaultPreferences(), editor: config.DefaultEditorSettings()}
	first := NewNativeHost(NativePorts{Configuration: repository})
	if err := first.Load(); err != nil {
		t.Fatal(err)
	}
	// A reader who never touched the sliders keeps the shipped type.
	if runtime := first.Runtime(); runtime.Appearance.FontSize != 15 || runtime.Appearance.LineHeight != 1.5 {
		t.Fatalf("untouched type = %.2f / %.2f, want 15 / 1.5", runtime.Appearance.FontSize, runtime.Appearance.LineHeight)
	}
	first.Dispatch(Action{Kind: FontSizeChanged, Number: 17})
	first.Dispatch(Action{Kind: LineHeightChanged, Number: 1.7})
	if repository.editor.FontSize != 17 || repository.editor.LineHeight != 1.7 {
		t.Fatalf("persisted type = %.2f / %.2f, want 17 / 1.7", repository.editor.FontSize, repository.editor.LineHeight)
	}
	// A new adapter over the same repository is the next launch: it reads the
	// saved numbers, not its constructor's guesses.
	next := NewNativeHost(NativePorts{Configuration: repository})
	if err := next.Load(); err != nil {
		t.Fatal(err)
	}
	runtime := next.Runtime()
	if runtime.Appearance.FontSize != 17 || runtime.Appearance.LineHeight != 1.7 {
		t.Fatalf("next launch type = %.2f / %.2f, want 17 / 1.7", runtime.Appearance.FontSize, runtime.Appearance.LineHeight)
	}
}

// ---- Preferences integration ----

func TestSettingsDialog(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.openSettings()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	for _, want := range []string{"设置", "主题", "排版", "浅色", "深色", "智能排版", "字号", "行高"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText("AI 助手") {
		t.Fatal("AI assistant control should be on the AI page, not appearance")
	}
	if err := tt.Click("编辑器"); err != nil {
		t.Fatalf("open editor settings: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"按键模式", "光标淡入淡出", "源码展开偏好"} {
		if !tt.HasText(want) {
			t.Fatalf("editor page missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText("智能排版") || tt.HasText("字号") || tt.HasText("行高") {
		t.Fatalf("appearance controls leaked into editor page; texts = %q", tt.Texts())
	}
	if err := tt.Click("外观"); err != nil {
		t.Fatalf("back to appearance: %v", err)
	}
	tt.Frame()
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("switch theme: %v", err)
	}
	if a.themeMode() != themeDark {
		t.Fatalf("themeMode = %d, want dark", a.themeMode())
	}
	if err := tt.Click("AI"); err != nil {
		t.Fatalf("open AI settings: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"AI 助手", "服务", "接口地址", "API Key", "模型"} {
		if !tt.HasText(want) {
			t.Fatalf("AI settings page missing %q; texts = %q", want, tt.Texts())
		}
	}
}

func TestAISettingClickPersistsAcrossAppRestart(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", configDir)
	a := newConfigTestApp()
	a.openSettings()
	a.features.settings.SetPage(AssistantPage)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if a.aiEnabled() {
		t.Fatal("AI should start disabled")
	}
	if err := tt.Click("AI 助手开关"); err != nil {
		t.Fatalf("enable AI: %v", err)
	}
	tt.Frame()
	if !a.aiEnabled() {
		t.Fatal("AI switch click did not enable the feature")
	}
	if err := tt.Click("AI 助手开关"); err != nil {
		t.Fatalf("disable AI: %v", err)
	}
	tt.Frame()
	if a.aiEnabled() {
		t.Fatal("AI switch click did not disable the feature")
	}
	if got := a.loadNativePreferences(); got.AIEnabled {
		t.Fatalf("persisted AI enabled = true after disabling")
	}
	if err := tt.Click("AI 助手开关"); err != nil {
		t.Fatalf("enable AI again: %v", err)
	}
	tt.Frame()
	if !a.aiEnabled() {
		t.Fatal("AI switch click did not re-enable the feature")
	}
	restarted := newConfigTestApp()
	restarted.applyNativePreferences(restarted.loadNativePreferences())
	if !restarted.aiEnabled() {
		t.Fatal("AI setting did not survive recreating the app")
	}
	if restarted.themeMode() != themeSystem {
		t.Fatalf("missing saved theme must default to system, got %d", restarted.themeMode())
	}
}

func TestThemePreferenceRoundTripsAndDefaultsToSystem(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.applyNativePreferences(a.loadNativePreferences())
	if a.themeMode() != themeSystem {
		t.Fatalf("missing preference theme = %d, want system", a.themeMode())
	}
	a.setThemeMode(themeDark)
	if got := a.loadNativePreferences(); got.Theme != "dark" {
		t.Fatalf("saved theme = %q, want dark", got.Theme)
	}
	restarted := newConfigTestApp()
	restarted.applyNativePreferences(restarted.loadNativePreferences())
	if restarted.themeMode() != themeDark {
		t.Fatalf("reloaded theme = %d, want dark", restarted.themeMode())
	}
}

func TestSmoothPageJumpAppearanceSettingDefaultsOffAndPersists(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	a := newConfigTestApp()
	a.applyNativePreferences(a.loadNativePreferences())
	if a.smoothPageJumps() || a.noteEditor().PresentationCommands().Settings().SmoothPageJumps {
		t.Fatal("smooth page jumps should default off")
	}
	a.openSettings()
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("页内跳转平滑滚动") {
		t.Fatal("missing appearance option for smooth in-page navigation")
	}
	tt.Scroll(800, 500, 0, 1000)
	tt.Frame()
	if err := tt.Click("页内跳转平滑滚动开关"); err != nil {
		t.Fatalf("enable smooth page jumps: %v", err)
	}
	if !a.smoothPageJumps() || !a.noteEditor().PresentationCommands().Settings().SmoothPageJumps {
		t.Fatal("setting did not update editor navigation options")
	}
	restarted := newConfigTestApp()
	restarted.applyNativePreferences(restarted.loadNativePreferences())
	if !restarted.smoothPageJumps() || !restarted.noteEditor().PresentationCommands().Settings().SmoothPageJumps {
		t.Fatal("smooth page jump setting did not persist")
	}
}

func TestSettingsPersistenceFailureIsVisible(t *testing.T) {
	root := t.TempDir()
	badConfigDir := filepath.Join(root, "file")
	if err := os.WriteFile(badConfigDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TARN_CONFIG_DIR", badConfigDir)
	a := newConfigTestApp()
	a.setAIEnabled(true)
	if !strings.Contains(a.statusLine.text, "保存设置失败") {
		t.Fatalf("status = %q, want visible preference write error", a.statusLine.text)
	}
}

// ---- Scrollbar policy ----

// TestSettingsBarOnlyWhileScrolling pins the preferences page to the app's
// one scroll-only bar: hovering paints none, the wheel paints one, and the
// indicator's window takes it away again.
func TestSettingsBarOnlyWhileScrolling(t *testing.T) {
	const w, h = 900, 520
	controller := newController()
	controller.OpenAt(EditorPage)
	tt := ui.NewTester(func(c *ui.Context) {
		render(c, controller, ViewModel{}, nil)
	}, w, h)

	// The page's reading column keeps 16 DIP on the right; the bar's 12 DIP
	// track lives in that gutter.
	strip := image.Rect(w-14, 120, w-3, 400)
	scrollcheck.Probe(t, tt, ui.Point{X: w / 2, Y: 300}, strip, func() bool {
		return controller.state.scroll.Y > 0
	})
}

// ---- Controller state ----

func TestControllerOwnsTransientPageAndScrollState(t *testing.T) {
	controller := newController()
	if controller.IsOpen() || controller.Page() != AppearancePage || controller.ScrollOffset() != 0 {
		t.Fatalf("new controller = open:%v page:%v scroll:%v", controller.IsOpen(), controller.Page(), controller.ScrollOffset())
	}

	controller.OpenAt(AssistantPage)
	controller.SetScrollOffset(84)
	if !controller.IsOpen() || controller.Page() != AssistantPage || controller.ScrollOffset() != 84 {
		t.Fatalf("opened controller = open:%v page:%v scroll:%v", controller.IsOpen(), controller.Page(), controller.ScrollOffset())
	}

	controller.Apply(Action{Kind: SelectPage, Page: EditorPage})
	if controller.Page() != EditorPage {
		t.Fatalf("page after typed action = %v, want %v", controller.Page(), EditorPage)
	}
	controller.Apply(Action{Kind: Close})
	if controller.IsOpen() {
		t.Fatal("close action left the settings panel open")
	}
}

func TestZeroControllerCanOpenAndApplyActions(t *testing.T) {
	var controller controller
	controller.OpenAt(EditorPage)
	controller.Apply(Action{Kind: Close})
	if controller.IsOpen() || controller.Page() != EditorPage {
		t.Fatalf("zero controller = open:%v page:%v", controller.IsOpen(), controller.Page())
	}
}

// ---- View actions ----

func TestThemeChoiceEmitsTypedTheme(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.ThemeDark()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != ThemeChanged || actions[0].Theme != ThemeDark {
		t.Fatalf("actions = %+v, want dark theme change", actions)
	}
}

func TestWindowBackdropControlsEmitTypedActions(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{Appearance: Appearance{WindowBlur: true, WindowOpacity: 0.7}}, func(action Action) {
			actions = append(actions, action)
		})
	}, 820, 620)
	tester.Frame()
	if !tester.HasText(i18n.SettingsWindowOpacity()) {
		t.Fatal("window opacity slider is missing while window blur is enabled")
	}
	if err := tester.Click(i18n.SettingsWindowBlur()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != WindowBlurChanged || actions[0].Enabled {
		t.Fatalf("actions = %+v, want window-blur toggle", actions)
	}
}

func TestPageNavigationEmitsTypedPage(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.SettingsEditor()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != SelectPage || actions[0].Page != EditorPage {
		t.Fatalf("actions = %+v, want editor-page selection", actions)
	}
}

func TestAssistantSaveAndCapabilityActions(t *testing.T) {
	var actions []Action
	state := newController()
	state.SetPage(AssistantPage)
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.AiSaveModelSettings()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != SaveAssistant {
		t.Fatalf("actions = %+v, want save-assistant", actions)
	}
}

func TestLayoutTogglesEmitTypedActions(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func(c *ui.Context) {
		render(c, state, ViewModel{Appearance: Appearance{TabsInside: true}}, func(action Action) {
			actions = append(actions, action)
		})
	}, 820, 760)
	tester.Frame()
	if err := tester.Click(i18n.SettingsFlatEditor()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(i18n.SettingsTabsInside()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0].Kind != FlatEditorChanged || !actions[0].Enabled ||
		actions[1].Kind != TabsInsideChanged || actions[1].Enabled {
		t.Fatalf("actions = %+v, want flat=true and tabs-inside=false", actions)
	}
}

// ---- Wheel scope ----

// TestWheelOverTheSettingsDialogStaysInTheDialog: the dialog is a surface of
// its own. Its page scrolls, the dim around it is the dialog's too, and the
// wheel never reaches the page behind.
func TestWheelOverTheSettingsDialogStaysInTheDialog(t *testing.T) {
	const w, h = 900, 520
	controller := newController()
	controller.OpenAt(EditorPage)
	var page ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(&page).Children(func() {
			ui.Box(c).FillWidth().Height(2400).Shrink(0)
		})
		controller.renderDialog(c, ViewModel{}, nil)
	}, w, h)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY <= 0 {
		t.Fatal("the fixture page must scroll behind the dialog")
	}

	// The page's own content: the wheel scrolls the dialog and the page stays.
	x, y := float32(w/2), float32(h/2)
	tt.Move(x, y)
	tt.Frame()
	for i := 0; i < 4; i++ {
		tt.Scroll(x, y, 0, 240)
	}
	tt.Frame()
	if controller.state.scroll.Y <= 0 {
		t.Fatalf("the wheel over the dialog did not scroll it: %+v", controller.state.scroll)
	}
	if page.Y != 0 {
		t.Fatalf("the wheel over the dialog moved the page to %v", page.Y)
	}

	// Its dim, clear of the panel: the dialog's, not the page's.
	tt.Move(4, 4)
	tt.Frame()
	tt.Scroll(4, 4, 0, 240)
	tt.Frame()
	if page.Y != 0 {
		t.Fatalf("the wheel on the dialog's dim moved the page to %v", page.Y)
	}
}
