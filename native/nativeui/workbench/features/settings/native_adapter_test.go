package settings

import (
	"testing"

	applicationconfig "muse/application/config"
	"muse/config"
)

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

var _ applicationconfig.Repository = (*memorySettingsRepository)(nil)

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
