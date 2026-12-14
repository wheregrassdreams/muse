package settings

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/config"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/testutil/scrollcheck"
)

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
