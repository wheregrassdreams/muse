package config

import (
	"reflect"
	"testing"
)

func TestDecodeAssistantSettingsDefaultsLegacyToolsAndPreservesExplicitValues(t *testing.T) {
	legacy, err := DecodeAssistantSettings([]byte(`{"baseUrl":"https://example.test/v1","model":"m"}`))
	if err != nil || legacy.Tools != DefaultAssistantTools() {
		t.Fatalf("legacy assistant settings = %+v, %v", legacy, err)
	}
	explicit, err := DecodeAssistantSettings([]byte(`{"tools":{"browse":true}}`))
	if err != nil || explicit.Tools != (AssistantTools{Browse: true}) {
		t.Fatalf("explicit tools = %+v, %v", explicit.Tools, err)
	}
}

func TestVimBlockWalkDefaultsToLinesAndMigratesTheOldBoolean(t *testing.T) {
	got, err := DecodeEditorSettings([]byte(`{"keymap":"vim"}`))
	if err != nil || got.VimBlockWalk != VimBlockWalkLines {
		t.Fatalf("default block walk = %q, %v", got.VimBlockWalk, err)
	}
	off, err := DecodeEditorSettings([]byte(`{"keymap":"vim","vimVirtualImageRows":false}`))
	if err != nil || off.VimBlockWalk != VimBlockWalkOneStop || off.VimVirtualImageRows != nil {
		t.Fatalf("legacy off walk = %q (legacy %v), %v", off.VimBlockWalk, off.VimVirtualImageRows, err)
	}
	oneStop, err := DecodeEditorSettings([]byte(`{"vimBlockWalk":"one-stop"}`))
	if err != nil || oneStop.VimBlockWalk != VimBlockWalkOneStop {
		t.Fatalf("explicit one-stop walk = %q, %v", oneStop.VimBlockWalk, err)
	}
}

func TestSettingsEncodeDecodeNormalizeValues(t *testing.T) {
	prefs, err := DecodePreferences([]byte(`{"theme":"invalid","accent":"red"}`))
	if err != nil || prefs.Theme != ThemeSystem || prefs.Accent != "red" {
		t.Fatalf("preferences normalization = %+v, %v", prefs, err)
	}
	encoded, err := EncodeEditorSettings(EditorSettings{Keymap: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := DecodeEditorSettings(encoded)
	if err != nil || settings.Keymap != "default" {
		t.Fatalf("editor settings normalization = %+v, %v", settings, err)
	}
}

func TestWindowBackdropPreferencesDefaultAndLegacyDecode(t *testing.T) {
	defaults := DefaultPreferences()
	if !defaults.WindowBlur || defaults.WindowOpacity != 0.7 {
		t.Fatalf("window backdrop defaults = blur %v opacity %.2f", defaults.WindowBlur, defaults.WindowOpacity)
	}
	got, err := DecodePreferences([]byte(`{"theme":"dark"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !got.WindowBlur || got.WindowOpacity != 0.7 {
		t.Fatalf("legacy preferences did not receive window defaults: %+v", got)
	}
}

func TestDocumentPropertyFileRoundTripAndPathNormalization(t *testing.T) {
	want := DocumentPropertyPreferences{Fields: map[string]FieldDisplayPreference{
		"tags":   {Pinned: true, Hidden: true},
		"status": {Order: 2},
	}}
	all := SetDocumentPreferences(nil, "notes/today.md", want)
	encoded, err := EncodeDocumentPropertyFile(all)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeDocumentPropertyFile(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got := DocumentPreferences(decoded, "notes/archive/../today.md"); !reflect.DeepEqual(got, want) {
		t.Fatalf("document preferences = %#v, want %#v", got, want)
	}
	if got := DocumentPreferences(decoded, "notes/other.md"); len(got.Fields) != 0 {
		t.Fatalf("other note preferences = %#v", got)
	}
}

func TestEditorTypeDefaultsAndRoundTrip(t *testing.T) {
	// A profile written before the type fields existed, and a zero struct,
	// both read as the shipped 15 / 1.5 rather than as zero.
	legacy, err := DecodeEditorSettings([]byte(`{"keymap":"default"}`))
	if err != nil {
		t.Fatal(err)
	}
	if legacy.FontSize != DefaultFontSize || legacy.LineHeight != DefaultLineHeight {
		t.Fatalf("legacy type defaults = %.2f / %.2f, want %.2f / %.2f",
			legacy.FontSize, legacy.LineHeight, DefaultFontSize, DefaultLineHeight)
	}
	if got := NormalizeEditorSettings(EditorSettings{}); got.FontSize != DefaultFontSize || got.LineHeight != DefaultLineHeight {
		t.Fatalf("zero editor settings = %.2f / %.2f", got.FontSize, got.LineHeight)
	}
	// A chosen value is written and read back; the defaults never become zero.
	encoded, err := EncodeEditorSettings(EditorSettings{Keymap: "default", FontSize: 17, LineHeight: 1.7})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeEditorSettings(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.FontSize != 17 || decoded.LineHeight != 1.7 {
		t.Fatalf("round trip = %.2f / %.2f, want 17 / 1.7", decoded.FontSize, decoded.LineHeight)
	}
	defaults, err := EncodeEditorSettings(DefaultEditorSettings())
	if err != nil {
		t.Fatal(err)
	}
	read, err := DecodeEditorSettings(defaults)
	if err != nil {
		t.Fatal(err)
	}
	if read.FontSize != 15 || read.LineHeight != 1.5 {
		t.Fatalf("shipped defaults round trip = %.2f / %.2f", read.FontSize, read.LineHeight)
	}
}

func TestSidebarPreferencesDefaultLegacyAndCorruptWidth(t *testing.T) {
	defaults := DefaultPreferences()
	if !defaults.SidebarOpen || defaults.SidebarWidth != 0 {
		t.Fatalf("sidebar defaults = open %v width %v, want open with no chosen width", defaults.SidebarOpen, defaults.SidebarWidth)
	}
	// An older profile has neither field: the decoded value keeps the shipped
	// open panel, because DecodePreferences starts from the defaults.
	legacy, err := DecodePreferences([]byte(`{"theme":"dark"}`))
	if err != nil || !legacy.SidebarOpen || legacy.SidebarWidth != 0 {
		t.Fatalf("legacy sidebar preferences = %+v, %v", legacy, err)
	}
	corrupt, err := DecodePreferences([]byte(`{"sidebarOpen":false,"sidebarWidth":-4}`))
	if err != nil || corrupt.SidebarOpen || corrupt.SidebarWidth != 0 {
		t.Fatalf("corrupt sidebar width = %+v, %v", corrupt, err)
	}
	encoded, err := EncodePreferences(Preferences{Theme: ThemeDark, SidebarOpen: false, SidebarWidth: 312})
	if err != nil {
		t.Fatal(err)
	}
	round, err := DecodePreferences(encoded)
	if err != nil || round.SidebarOpen || round.SidebarWidth != 312 {
		t.Fatalf("sidebar preference round trip = %+v, %v", round, err)
	}
}
