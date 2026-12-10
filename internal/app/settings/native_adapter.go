package settings

import (
	"errors"

	"github.com/egoist/mygo"
	applicationagent "github.com/wheregrassdreams/tarn/internal/agent"
	"github.com/wheregrassdreams/tarn/internal/config"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	appearance "github.com/wheregrassdreams/tarn/internal/ui/theme"
)

// AssistantSettingsPort is the narrow feature API used by settings to edit
// provider configuration and request model discovery.
type AssistantSettingsPort interface {
	Settings() config.AssistantSettings
	SetSettings(config.AssistantSettings)
	SaveSettings() error
	FetchModels()
	ModelCatalogSnapshot() applicationagent.ModelCatalogSnapshot
	SelectProvider(magpie bool) config.AssistantSettings
}

// NativePorts are capabilities supplied by the desktop composition root.
// Persisted preferences and editor settings are owned by NativeAdapter;
// toolkit-specific effects are kept behind these narrow callbacks.
type NativePorts struct {
	Configuration config.Repository
	Assistant     AssistantSettingsPort
	ApplyEditor   func(Editor)
	ApplyLayout   func(flat, tabsInside bool)
	ApplyTheme    func(ThemeMode)
	Notify        func(string)
	Invalidate    func()
	SettingsPath  string
}

// RuntimeSettings is the immutable appearance/editor configuration used by
// the shell and note editor while rendering.
type RuntimeSettings struct {
	Appearance Appearance
	Editor     Editor
	AIEnabled  bool
	// Font is the persisted type choice: which family and weight each slot
	// draws in. Zero values keep the shipped platform chains and weights.
	Font config.Font
}

// NativeAdapter owns the persisted settings workflow and its MyGo effects.
// It has no reference to nativeui.App or feature-private UI state.
type NativeAdapter struct {
	ports       NativePorts
	preferences config.Preferences
	editor      config.EditorSettings
	loaded      bool
	headerFade  bool
}

func NewNativeAdapter(ports NativePorts) *NativeAdapter {
	return &NativeAdapter{
		ports: ports, preferences: config.DefaultPreferences(), editor: config.DefaultEditorSettings(),
		headerFade: true,
	}
}

func (a *NativeAdapter) Load() error {
	if a == nil {
		return nil
	}
	preferences := config.DefaultPreferences()
	var preferencesErr error
	editor := config.DefaultEditorSettings()
	var editorErr error
	if a.ports.Configuration != nil {
		if loaded, err := a.ports.Configuration.LoadPreferences(); err != nil {
			preferencesErr = err
		} else {
			preferences = config.NormalizePreferences(loaded)
		}
		if loaded, err := a.ports.Configuration.LoadEditorSettings(); err != nil {
			editorErr = err
		} else {
			editor = config.NormalizeEditorSettings(loaded)
		}
	}
	a.preferences, a.editor, a.loaded = preferences, editor, true
	if preferences.LocaleConfigured {
		mygo.App.SetLocale(preferences.Locale)
	}
	if a.ports.ApplyTheme != nil {
		a.ports.ApplyTheme(themeFromConfig(preferences.Theme))
	}
	if a.ports.ApplyEditor != nil {
		a.ports.ApplyEditor(editorFromConfig(editor))
	}
	if a.ports.ApplyLayout != nil {
		a.ports.ApplyLayout(preferences.FlatEditor, preferences.TabsInside)
	}
	return errors.Join(preferencesErr, editorErr)
}

func (a *NativeAdapter) Runtime() RuntimeSettings {
	if a == nil {
		return RuntimeSettings{}
	}
	if !a.loaded {
		_ = a.Load()
	}
	editorSettings := editorFromConfig(a.editor)
	return RuntimeSettings{
		Appearance: Appearance{
			Theme: themeFromConfig(a.preferences.Theme), Accents: accents(),
			AccentID:   appearance.Normalize(a.preferences.Accent),
			HeaderFade: a.headerFade, FontSize: a.editor.FontSize, LineHeight: a.editor.LineHeight,
			FlatEditor: a.preferences.FlatEditor, TabsInside: a.preferences.TabsInside,
			TabPreviewCard: boolValueDefault(a.preferences.TabPreviewCard, true),
			WindowBlur:     a.preferences.WindowBlur, WindowOpacity: a.preferences.WindowOpacity,
			SmartTypography: boolValueDefault(a.editor.SmartTypography, true),
			Locale:          a.preferences.Locale, LocaleConfigured: a.preferences.LocaleConfigured,
			SmoothPageJumps: a.preferences.SmoothPageJumps,
		},
		Editor: editorSettings, AIEnabled: a.preferences.AIEnabled,
		Font: a.preferences.Font,
	}
}

func (a *NativeAdapter) ViewModel() ViewModel {
	runtime := a.Runtime()
	assistant := Assistant{}
	if a.ports.Assistant != nil {
		settings := a.ports.Assistant.Settings()
		catalog := a.ports.Assistant.ModelCatalogSnapshot()
		models := make([]string, 0, len(catalog.Models))
		for _, model := range catalog.Models {
			models = append(models, model.ID)
		}
		assistant = Assistant{
			Enabled: runtime.AIEnabled, Provider: settings.Provider, BaseURL: settings.BaseURL,
			APIKey: settings.APIKey, Model: settings.Model, SystemPrompt: settings.System,
			Capabilities:    Capabilities{Browse: settings.Tools.Browse, Edit: settings.Tools.Edit, Manage: settings.Tools.Manage},
			AvailableModels: models, ModelsLoading: catalog.Loading, ModelsError: catalog.Error,
			SettingsPath: a.ports.SettingsPath, CapabilitiesDetail: i18n.AiCapabilitiesDetail(),
		}
	}
	return ViewModel{Appearance: runtime.Appearance, Editor: runtime.Editor, Assistant: assistant}
}

func (a *NativeAdapter) Dispatch(action Action) {
	if a == nil {
		return
	}
	if !a.loaded {
		_ = a.Load()
	}
	switch action.Kind {
	case ThemeChanged:
		a.preferences.Theme = themeToConfig(action.Theme)
		a.persistPreferences()
		if a.ports.ApplyTheme != nil {
			a.ports.ApplyTheme(action.Theme)
		}
	case AccentChanged:
		a.preferences.Accent = appearance.Normalize(action.AccentID)
		a.persistPreferences()
		if a.ports.Invalidate != nil {
			a.ports.Invalidate()
		}
	case LocaleChanged:
		a.preferences.Locale, a.preferences.LocaleConfigured = action.Locale, true
		a.persistPreferences()
		mygo.App.SetLocale(action.Locale)
	case SmoothPageJumpsChanged:
		a.preferences.SmoothPageJumps = action.Enabled
		a.persistPreferences()
		a.applyEditor()
	case HeaderFadeChanged:
		// Header fade is a window presentation preference. It is persisted in
		// the settings feature and read by the shell at render time.
		a.headerFade = action.Enabled
		if a.ports.Invalidate != nil {
			a.ports.Invalidate()
		}
	case FlatEditorChanged:
		a.preferences.FlatEditor = action.Enabled
		a.persistPreferences()
		if a.ports.ApplyLayout != nil {
			a.ports.ApplyLayout(a.preferences.FlatEditor, a.preferences.TabsInside)
		}
	case TabsInsideChanged:
		a.preferences.TabsInside = action.Enabled
		a.persistPreferences()
		if a.ports.ApplyLayout != nil {
			a.ports.ApplyLayout(a.preferences.FlatEditor, a.preferences.TabsInside)
		}
	case TabPreviewCardChanged:
		a.preferences.TabPreviewCard = boolPtr(action.Enabled)
		a.persistPreferences()
	case WindowBlurChanged:
		a.preferences.WindowBlur = action.Enabled
		a.persistPreferences()
	case WindowOpacityChanged:
		a.preferences.WindowOpacity = config.NormalizePreferences(config.Preferences{WindowOpacity: action.Number}).WindowOpacity
		a.persistPreferences()
	case SmartTypographyChanged:
		a.editor.SmartTypography = boolPtr(action.Enabled)
		a.persistEditor()
	case KeymapChanged:
		a.editor.Keymap = action.Text
		a.persistEditor()
	case WikilinksChanged:
		a.editor.Wikilinks = boolPtr(action.Enabled)
		a.persistEditor()
	case HideMouseCursorChanged:
		a.editor.HideMouseCursor = boolPtr(action.Enabled)
		a.persistEditor()
	case CursorFadeChanged:
		a.editor.CursorFade = boolPtr(action.Enabled)
		a.persistEditor()
	case SmoothCursorChanged:
		a.editor.SmoothCursor = boolPtr(action.Enabled)
		a.persistEditor()
	case HeadingMarkerRevealChanged:
		a.editor.HeadingMarkerReveal = boolPtr(action.Enabled)
		a.persistEditor()
	case VimBlockWalkChanged:
		a.editor.VimBlockWalk = action.Text
		if a.editor.VimBlockWalk != config.VimBlockWalkOneStop {
			a.editor.VimBlockWalk = config.VimBlockWalkLines
		}
		a.persistEditor()
	case VimYankFlashChanged:
		a.editor.VimYankFlash = boolPtr(action.Enabled)
		a.persistEditor()
	case SearchMatchPulseChanged:
		a.editor.SearchMatchPulse = boolPtr(action.Enabled)
		a.persistEditor()
	case FontSizeChanged:
		// Type is a persisted editor preference, not window state: writing it
		// here is what lets the next launch read the same size back.
		a.editor.FontSize = action.Number
		a.persistEditor()
	case LineHeightChanged:
		a.editor.LineHeight = action.Number
		a.persistEditor()
	case AssistantEnabledChanged:
		a.preferences.AIEnabled = action.Enabled
		a.persistPreferences()
	case ProviderChanged, BaseURLChanged, APIKeyChanged, ModelChanged, SystemPromptChanged, CapabilityChanged:
		a.dispatchAssistant(action)
	case FetchModels:
		if a.ports.Assistant != nil {
			a.ports.Assistant.FetchModels()
		}
	case SaveAssistant:
		if a.ports.Assistant == nil {
			a.notify(i18n.CommonSaveFailed("assistant settings are unavailable"))
			return
		}
		if err := a.ports.Assistant.SaveSettings(); err != nil {
			a.notify(i18n.CommonSaveFailed(err.Error()))
		} else {
			a.notify(i18n.AiModelSettingsSaved())
		}
	}
	if a.ports.Invalidate != nil {
		a.ports.Invalidate()
	}
}

func (a *NativeAdapter) dispatchAssistant(action Action) {
	if a.ports.Assistant == nil {
		return
	}
	settings := a.ports.Assistant.Settings()
	switch action.Kind {
	case ProviderChanged:
		updated := a.ports.Assistant.SelectProvider(action.Text == config.AssistantProviderMagpie)
		if updated != settings {
			settings = updated
		}
	case BaseURLChanged:
		settings.BaseURL = action.Text
	case APIKeyChanged:
		settings.APIKey = action.Text
	case ModelChanged:
		settings.Model = action.Text
	case SystemPromptChanged:
		settings.System = action.Text
	case CapabilityChanged:
		switch action.Capability {
		case BrowseCapability:
			settings.Tools.Browse = action.Enabled
		case EditCapability:
			settings.Tools.Edit = action.Enabled
		case ManageCapability:
			settings.Tools.Manage = action.Enabled
		}
	}
	a.ports.Assistant.SetSettings(settings)
	if action.Kind == ProviderChanged || action.Kind == CapabilityChanged {
		if err := a.ports.Assistant.SaveSettings(); err != nil {
			a.notify(i18n.CommonSaveFailed(err.Error()))
		}
	}
}

func (a *NativeAdapter) persistPreferences() {
	if a.ports.Configuration == nil {
		return
	}
	if err := a.ports.Configuration.SavePreferences(config.NormalizePreferences(a.preferences)); err != nil {
		a.notify(i18n.CommonSettingSaveError(err.Error()))
	}
}

func (a *NativeAdapter) persistEditor() {
	if a.ports.Configuration != nil {
		if err := a.ports.Configuration.SaveEditorSettings(config.NormalizeEditorSettings(a.editor)); err != nil {
			a.notify(i18n.CommonSettingSaveError(err.Error()))
		}
	}
	if a.ports.ApplyEditor != nil {
		a.ports.ApplyEditor(editorFromConfig(a.editor))
	}
}

func (a *NativeAdapter) applyEditor() {
	if a.ports.ApplyEditor != nil {
		a.ports.ApplyEditor(a.Runtime().Editor)
	}
}

func (a *NativeAdapter) notify(message string) {
	if a.ports.Notify != nil && message != "" {
		a.ports.Notify(message)
	}
}

func accents() []Accent {
	items := make([]Accent, 0, len(appearance.Presets))
	for _, preset := range appearance.Presets {
		items = append(items, Accent{ID: preset.ID, Label: LocalizedAccentName(preset.ID), Color: preset.Color})
	}
	return items
}

func themeFromConfig(mode config.ThemeMode) ThemeMode {
	switch mode {
	case config.ThemeLight:
		return ThemeLight
	case config.ThemeDark:
		return ThemeDark
	default:
		return ThemeSystem
	}
}

func themeToConfig(mode ThemeMode) config.ThemeMode {
	switch mode {
	case ThemeLight:
		return config.ThemeLight
	case ThemeDark:
		return config.ThemeDark
	default:
		return config.ThemeSystem
	}
}

func editorFromConfig(settings config.EditorSettings) Editor {
	return Editor{
		Keymap:              settings.Keymap,
		Wikilinks:           boolValueDefault(settings.Wikilinks, true),
		HeadingMarkerReveal: boolValue(settings.HeadingMarkerReveal),
		VimBlockWalk:        blockWalkFromConfig(settings.VimBlockWalk),
		CursorFade:          boolValue(settings.CursorFade), SmoothCursor: boolValue(settings.SmoothCursor),
		HideMouseCursor: boolValue(settings.HideMouseCursor), SearchMatchPulse: boolValue(settings.SearchMatchPulse),
		VimYankFlash: boolValue(settings.VimYankFlash),
	}
}

func blockWalkFromConfig(value string) string {
	if value == config.VimBlockWalkOneStop {
		return BlockWalkOneStop
	}
	return BlockWalkLines
}

func boolValue(value *bool) bool { return value != nil && *value }

// boolValueDefault reads an optional preference whose unset value is not
// false. Smart typography shipped enabled, so an older or missing editor
// configuration must keep it on.
func boolValueDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
func boolPtr(value bool) *bool { return &value }
