package shell

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/platform"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
	tt := ui.NewTester(func() { c := ui.Current(); a.View(); theme = *c.Theme() }, 1200, 800)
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
		a.setPanelOpen(false)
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
	host := NewController(Ports{
		Snapshot: func() ViewModel { return ViewModel{} },
		Dispatch: func(action Action) { received = append(received, action) },
	})
	host.OpenAt(AppearanceSection)
	host.Dispatch(Action{Kind: SelectSection, Section: AssistantSection})
	if host.Section() != AssistantSection || len(received) != 0 {
		t.Fatalf("local page transition = %v, forwarded=%+v", host.Section(), received)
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
	host := NewController(Ports{
		Snapshot: func() ViewModel {
			return ViewModel{Appearance: Appearance{Theme: ThemeSystem}}
		},
		Dispatch: func(action Action) { received = append(received, action) },
	})
	host.OpenAt(AppearanceSection)
	tester := ui.NewTester(func() { host.RenderDialog() }, 820, 620)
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
	a.features.settings.SetSection(AssistantSection)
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
	tt.Scroll(ui.Point{X: 800, Y: 500}, 0, 1000)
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
	controller.OpenAt(EditorSection)
	tt := ui.NewTester(func() {
		render(controller, ViewModel{}, nil)
	}, w, h)

	// The page's reading column keeps 16 DIP on the right; the bar's 12 DIP
	// track lives in that gutter.
	strip := image.Rect(w-14, 120, w-3, 400)
	scrollcheck.Probe(t, tt, ui.Point{X: w / 2, Y: 300}, strip, func() bool {
		return controller.state.scroll.Y() > 0
	})
}

// ---- Controller state ----

func TestControllerOwnsTransientPageAndScrollState(t *testing.T) {
	controller := newController()
	if controller.IsOpen() || controller.Section() != AppearanceSection || controller.ScrollOffset() != 0 {
		t.Fatalf("new controller = open:%v page:%v scroll:%v", controller.IsOpen(), controller.Section(), controller.ScrollOffset())
	}

	controller.OpenAt(AssistantSection)
	controller.SetScrollOffset(84)
	if !controller.IsOpen() || controller.Section() != AssistantSection || controller.ScrollOffset() != 84 {
		t.Fatalf("opened controller = open:%v page:%v scroll:%v", controller.IsOpen(), controller.Section(), controller.ScrollOffset())
	}

	controller.Apply(Action{Kind: SelectSection, Section: EditorSection})
	if controller.Section() != EditorSection {
		t.Fatalf("page after typed action = %v, want %v", controller.Section(), EditorSection)
	}
	controller.Apply(Action{Kind: Close})
	if controller.IsOpen() {
		t.Fatal("close action left the settings panel open")
	}
}

func TestZeroControllerCanOpenAndApplyActions(t *testing.T) {
	var controller controller
	controller.OpenAt(EditorSection)
	controller.Apply(Action{Kind: Close})
	if controller.IsOpen() || controller.Section() != EditorSection {
		t.Fatalf("zero controller = open:%v page:%v", controller.IsOpen(), controller.Section())
	}
}

// ---- View actions ----

func TestThemeChoiceEmitsTypedTheme(t *testing.T) {
	var actions []Action
	state := newController()
	tester := ui.NewTester(func() {
		render(state, ViewModel{}, func(action Action) { actions = append(actions, action) })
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
	tester := ui.NewTester(func() {
		render(state, ViewModel{Appearance: Appearance{WindowBlur: true, WindowOpacity: 0.7}}, func(action Action) {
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
	tester := ui.NewTester(func() {
		render(state, ViewModel{}, func(action Action) { actions = append(actions, action) })
	}, 820, 620)
	tester.Frame()
	if err := tester.Click(i18n.SettingsEditor()); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != SelectSection || actions[0].Section != EditorSection {
		t.Fatalf("actions = %+v, want editor-page selection", actions)
	}
}

func TestAssistantSaveAndCapabilityActions(t *testing.T) {
	var actions []Action
	state := newController()
	state.SetSection(AssistantSection)
	tester := ui.NewTester(func() {
		render(state, ViewModel{}, func(action Action) { actions = append(actions, action) })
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
	tester := ui.NewTester(func() {
		render(state, ViewModel{Appearance: Appearance{TabsInside: true}}, func(action Action) {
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
	controller.OpenAt(EditorSection)
	page := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(page).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(2400), style.NoShrink(true))
		})
		controller.renderDialog(ViewModel{}, nil)
	}, w, h)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if page.MaxY() <= 0 {
		t.Fatal("the fixture page must scroll behind the dialog")
	}

	// The page's own content: the wheel scrolls the dialog and the page stays.
	x, y := float32(w/2), float32(h/2)
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	for i := 0; i < 4; i++ {
		tt.Scroll(ui.Point{X: x, Y: y}, 0, 240)
	}
	tt.Frame()
	if controller.state.scroll.Y() <= 0 {
		t.Fatalf("the wheel over the dialog did not scroll it: %v", controller.state.scroll.Y())
	}
	if page.Y() != 0 {
		t.Fatalf("the wheel over the dialog moved the page to %v", page.Y())
	}

	// Its dim, clear of the panel: the dialog's, not the page's.
	tt.MoveTo(ui.Point{X: 4, Y: 4})
	tt.Frame()
	tt.Scroll(ui.Point{X: 4, Y: 4}, 0, 240)
	tt.Frame()
	if page.Y() != 0 {
		t.Fatalf("the wheel on the dialog's dim moved the page to %v", page.Y())
	}
}

func newConfigTestApp() *App {
	store := platform.NewConfigStore()
	// Dependencies must be present at construction: the settings host binds
	// its configuration repository when it is built.
	app := NewWithDependencies(Dependencies{
		Configuration:             store,
		AssistantSettingsLocation: store.AssistantSettingsLocation(),
	})
	// These tests exercise editor-side controls; a new app otherwise opens on
	// the collection home instead of a note.
	app.home.visible = false
	return app
}

func TestChildrenShowsImagesButHidesOtherBinaryFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.md", "b.png", "c.json", "d.pdf"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	got := a.children(dir)
	want := map[string]bool{
		filepath.Join(dir, "sub"):    true,
		filepath.Join(dir, "a.md"):   true,
		filepath.Join(dir, "b.png"):  true,
		filepath.Join(dir, "c.json"): true,
	}
	if len(got) != len(want) {
		t.Fatalf("children = %v", got)
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("unexpected child %q", p)
		}
	}
}

func TestCommonImagesAreVisibleButNotEditable(t *testing.T) {
	// The union the renderer draws: no format that used to be visible became
	// hidden, and the ones a drop now embeds are visible too.
	for _, ext := range []string{
		"png", "jpg", "jpeg", "gif", "bmp", "webp", "svg", "avif",
		"heic", "heif", "ico", "tif", "tiff",
	} {
		path := "image." + ext
		if !doctypes.IsImagePath(path) || !doctypes.IsVisibleWorkspacePath(path) {
			t.Errorf("%q should be shown in the file tree", path)
		}
		if doctypes.IsEditablePath(path) {
			t.Errorf("%q must not be opened as editor text", path)
		}
	}
	for _, ext := range []string{"pdf", "zip", "exe", "bin", "docx"} {
		if doctypes.IsVisibleWorkspacePath("payload." + ext) {
			t.Errorf("non-image binary %q should remain hidden", ext)
		}
	}
}

func TestOpenRejectsBinaryData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fake.txt")
	if err := os.WriteFile(path, []byte{'a', 0, 'b'}, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newAppWithDocumentPorts(t)
	a.loadDoc("keep")
	a.openPathNow(path)
	if a.documentSource() != "keep" {
		t.Fatalf("source = %q", a.documentSource())
	}
}

func TestOpenRejectsBinaryExtension(t *testing.T) {
	if doctypes.IsEditablePath("image.png") {
		t.Fatal("image extensions must never be editable text")
	}
}

func TestFileTreeImageClickOpensImageDocumentAndKeepsDirtyNote(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(path, []byte{0, 1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "existing.md")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFileTreeTestApp(t, dir)
	a.setWorkspace(dir)
	a.openNoteInTab(existing)
	a.noteEditor().ReplaceUser("preserve me")
	noteTabID := a.workspace.state.ActiveTab
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("photo.png") {
		t.Fatalf("image missing from tree: %q", tt.Texts())
	}
	imageRow, ok := tt.Find("photo.png")
	if !ok {
		t.Fatal("image missing from tree")
	}
	tt.ClickAt(ui.Point{X: imageRow.X + 4, Y: imageRow.Y + imageRow.H/2})
	if !a.imageDocumentOpen() || a.imageDocumentPath() != path {
		t.Fatalf("image document open=%v path=%q, want %q", a.imageDocumentOpen(), a.imageDocumentPath(), path)
	}
	imageTabID, _, ok := a.tabForPath(path)
	if !ok || imageTabID == noteTabID {
		t.Fatalf("image opened in the note's tab: image=%q note=%q", imageTabID, noteTabID)
	}
	if a.imagePreviewOpen() {
		t.Fatal("opening image from file tree opened global preview")
	}
	if a.displayName() != "photo.png" || a.docPath() != "photo.png" {
		t.Fatalf("image title path=%q display=%q", a.docPath(), a.displayName())
	}
	// The dirty note keeps its own tab and its buffer: the image did not take
	// the text surface away.
	if _, ok := a.tabByID(noteTabID); !ok {
		t.Fatal("opening the image closed the note's tab")
	}
	a.activateTab(noteTabID)
	if a.documentPath() != existing || a.noteEditor().Source() != "preserve me" || !a.documentDirty() {
		t.Fatalf("opening image changed dirty editor document: path=%q source=%q dirty=%v", a.documentPath(), a.noteEditor().Source(), a.documentDirty())
	}
	a.activateTab(imageTabID)
	tt.Frame()
	if !tt.HasText("无法解码此图片格式") {
		t.Fatal("invalid image bytes were not handled by the image document")
	}
}

// The production session must keep satisfying the adapter's narrow port.
var _ coreMetadataSession = (*applicationvault.VaultSession)(nil)

type fakeCoreMetadataSession struct {
	paths     []string
	documents map[string]applicationvault.Document
	reads     []string
}

func (s *fakeCoreMetadataSession) Paths() []string { return append([]string(nil), s.paths...) }

func (s *fakeCoreMetadataSession) Document(path string) (applicationvault.Document, bool) {
	s.reads = append(s.reads, path)
	doc, ok := s.documents[path]
	return doc, ok
}

func TestAppCoreMetadataSourcePathsAreAbsolute(t *testing.T) {
	root := t.TempDir()
	session := &fakeCoreMetadataSession{
		paths: []string{"notes/a.md", "b.md", "notes/a.md", ""},
		documents: map[string]applicationvault.Document{
			"notes/a.md": {Path: "notes/a.md", Source: "alpha", Revision: document.RevisionOf("alpha")},
			"b.md":       {Path: "b.md", Source: "beta", Revision: document.RevisionOf("beta")},
		},
	}
	source := appCoreMetadataSource{session: session, root: root}

	paths := source.Paths()
	want := []string{filepath.Join(root, "notes", "a.md"), filepath.Join(root, "b.md")}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("Paths() = %#v, want %#v", paths, want)
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			t.Fatalf("Paths() entry %q is not absolute", path)
		}
	}

	candidates := document.CollectCoreMetadataCandidates(source)
	if len(candidates) != 2 {
		t.Fatalf("candidate count = %d, want 2: %+v", len(candidates), candidates)
	}
	if candidates[0].Path != want[0] || candidates[0].Source != "alpha" || candidates[0].Revision != document.RevisionOf("alpha") {
		t.Fatalf("first candidate = %+v", candidates[0])
	}
	if candidates[1].Path != want[1] || candidates[1].Source != "beta" || candidates[1].Revision != document.RevisionOf("beta") {
		t.Fatalf("second candidate = %+v", candidates[1])
	}
	for _, candidate := range candidates {
		if !filepath.IsAbs(candidate.Path) {
			t.Fatalf("candidate path %q is not absolute", candidate.Path)
		}
	}
	// Reading stays keyed by vault-relative paths, matching the document port.
	if wantReads := []string{"notes/a.md", "b.md"}; !reflect.DeepEqual(session.reads, wantReads) {
		t.Fatalf("ReadDocument calls = %#v, want %#v", session.reads, wantReads)
	}
}

func TestAppCoreMetadataSourceKeepsAbsoluteEntries(t *testing.T) {
	root := t.TempDir()
	absolute := filepath.Join(root, "existing.md")
	session := &fakeCoreMetadataSession{
		paths:     []string{"notes/a.md", absolute},
		documents: map[string]applicationvault.Document{},
	}
	source := appCoreMetadataSource{session: session, root: root}

	paths := source.Paths()
	want := []string{filepath.Join(root, "notes", "a.md"), absolute}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("Paths() = %#v, want %#v", paths, want)
	}
}

func TestAppCoreMetadataSourceWithoutAbsoluteRootYieldsNoCandidates(t *testing.T) {
	session := &fakeCoreMetadataSession{
		paths: []string{"notes/a.md"},
		documents: map[string]applicationvault.Document{
			"notes/a.md": {Source: "alpha", Revision: document.RevisionOf("alpha")},
		},
	}
	for _, root := range []string{"", ".", "vault"} {
		source := appCoreMetadataSource{session: session, root: root}
		if paths := source.Paths(); len(paths) != 0 {
			t.Fatalf("root %q: Paths() = %#v, want none", root, paths)
		}
		if candidates := document.CollectCoreMetadataCandidates(source); len(candidates) != 0 {
			t.Fatalf("root %q: candidates = %#v, want none", root, candidates)
		}
	}
}

func TestAppCoreMetadataSourceDropsEscapingPaths(t *testing.T) {
	root := t.TempDir()
	session := &fakeCoreMetadataSession{
		paths: []string{"../escaped.md", "notes/a.md"},
		documents: map[string]applicationvault.Document{
			"../escaped.md": {Source: "escaped", Revision: document.RevisionOf("escaped")},
			"notes/a.md":    {Source: "alpha", Revision: document.RevisionOf("alpha")},
		},
	}
	source := appCoreMetadataSource{session: session, root: root}

	candidates := document.CollectCoreMetadataCandidates(source)
	if len(candidates) != 1 {
		t.Fatalf("candidate count = %d, want 1: %+v", len(candidates), candidates)
	}
	if candidates[0].Path != filepath.Join(root, "notes", "a.md") || candidates[0].Source != "alpha" {
		t.Fatalf("candidate = %+v", candidates[0])
	}

	onlyEscape := appCoreMetadataSource{session: &fakeCoreMetadataSession{
		paths: []string{"../escaped.md"},
		documents: map[string]applicationvault.Document{
			"../escaped.md": {Source: "escaped", Revision: document.RevisionOf("escaped")},
		},
	}, root: root}
	if candidates := document.CollectCoreMetadataCandidates(onlyEscape); len(candidates) != 0 {
		t.Fatalf("escaping candidates = %#v, want none", candidates)
	}
}

// TestScopeJudgmentSurvivesReflow drives the REAL app sidebar (zlayers,
// scroll, the shared DropState): two nested folders expanded, then a note is
// dragged onto the nested folder's row right after the tree re-laid out —
// the exact moment the reflow slide used to sweep hit boxes across the
// pointer and light the wrong folder.
func TestScopeJudgmentSurvivesReflow(t *testing.T) {
	// OPEN BUG: moving the pointer from a child row up onto its parent
	// folder's row leaves the drag-over delivery empty (over="") — no row
	// is judged, the scope freezes at the last folder. The mygo runtime's
	// d.over update points (dragMove on move events, retarget at frame
	// end) are the suspects. Gated until that is chased into the toolkit.
	if os.Getenv("TARN_SCOPE_APP_DEBUG") == "" {
		t.Skip("TARN_SCOPE_APP_DEBUG is unset; the app-level scope repro is opt-in")
	}
	root := t.TempDir()
	for _, f := range []struct{ dir, name string }{
		{"Projects", "Overview.md"},
		{"Projects/Atlas", "Design Notes.md"},
		{"", "Home.md"},
	} {
		dir := filepath.Join(root, filepath.FromSlash(f.dir))
		if f.dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		} else {
			dir = root
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte("# "+f.name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, _ := runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
	tt.Frame()

	a.toggleSidebarFolder("Projects")
	a.toggleSidebarFolder("Projects/Atlas")
	tt.Frame()
	tt.Frame()

	atlas, ok := tt.Find("Atlas")
	if !ok {
		t.Fatalf("Atlas missing; texts=%v", tt.Texts())
	}
	overview, ok := tt.Find("Overview")
	if !ok {
		t.Fatalf("Overview missing; texts=%v", tt.Texts())
	}
	projects, pok := tt.Find("Projects")
	if !pok {
		t.Fatalf("Projects missing; texts=%v", tt.Texts())
	}

	// The samples read rows AWAY from the pointer: the drag's copy hangs
	// around the hand and would cover the hovered row's own pixels.
	design, ok := tt.Find("Design Notes")
	if !ok {
		t.Fatalf("Design Notes missing")
	}
	restAtlas := tt.Image().RGBAAt(int(atlas.X+60), int(atlas.Y+atlas.H/2))
	restProjects := tt.Image().RGBAAt(int(projects.X+60), int(projects.Y+projects.H/2))
	restDesign := tt.Image().RGBAAt(int(design.X+60), int(design.Y+design.H/2))

	// Drag Overview — Atlas's child — onto the Atlas row: the Atlas
	// container's box lights across its whole body (the row and its
	// children), and the ancestor Projects' body stays dark — deepest box
	// on the deepest folder.
	tt.PressButton(ui.Point{X: overview.X + 40, Y: overview.Y + overview.H/2}, 0, 1)
	for step := 1; step <= 6; step++ {
		f := float32(step) / 6
		tt.MoveTo(ui.Point{X: overview.X + (atlas.X+40-overview.X)*f, Y: overview.Y + (atlas.Y+atlas.H/2-overview.Y)*f})
		tt.Frame()
		tt.Frame()
	}

	atlasLit := tt.Image().RGBAAt(int(atlas.X+60), int(atlas.Y+atlas.H/2))
	projectsLit := tt.Image().RGBAAt(int(projects.X+60), int(projects.Y+projects.H/2))
	if atlasLit == restAtlas {
		t.Fatal("the Atlas scope did not light over its own body")
	}
	if projectsLit != restProjects {
		t.Fatal("the ancestor Projects' body lit with Atlas's scope — two boxes on one drop")
	}

	// Then up onto the Projects folder's own row: the scope hands to
	// Projects, whose box lights over its own body, and Atlas goes dark.
	projectsRow, ok := tt.Find("Projects")
	if !ok {
		t.Fatalf("Projects missing")
	}
	tt.MoveTo(ui.Point{X: projectsRow.X + 60, Y: projectsRow.Y + projectsRow.H/2})
	for f := 0; f < 4; f++ {
		tt.Frame()
	}
	atlasAfter := tt.Image().RGBAAt(int(atlas.X+60), int(atlas.Y+atlas.H/2))
	designAfter := tt.Image().RGBAAt(int(design.X+60), int(design.Y+design.H/2))
	if designAfter == restDesign {
		t.Fatal("the Projects scope did not light over its own body")
	}
	if atlasAfter == restAtlas {
		t.Fatal("Atlas's scope stayed lit while the drop rested on Projects")
	}
}
