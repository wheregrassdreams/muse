package platform

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wheregrassdreams/tarn/internal/config"
)

func TestNewUsesMuseConfigDirThenStandardMuseDirectory(t *testing.T) {
	custom := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", custom)
	if got := NewConfigStore().Root(); got != custom {
		t.Fatalf("TARN_CONFIG_DIR root = %q, want %q", got, custom)
	}
	t.Setenv("TARN_CONFIG_DIR", "")
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	if got, want := NewConfigStore().Root(), filepath.Join(base, "Muse"); got != want {
		t.Fatalf("standard root = %q, want %q", got, want)
	}
}

func TestSettingsDefaultsRoundTripAndPrivatePermissions(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Muse")
	store := NewConfigStoreAt(root)
	if got, err := store.LoadPreferences(); err != nil || got != config.DefaultPreferences() {
		t.Fatalf("missing preferences = %+v, %v", got, err)
	}
	if got, err := store.LoadEditorSettings(); err != nil || got != config.DefaultEditorSettings() {
		t.Fatalf("missing editor settings = %+v, %v", got, err)
	}
	if got, err := store.LoadAssistantSettings(); err != nil || got != config.DefaultAssistantSettings() {
		t.Fatalf("missing assistant settings = %+v, %v", got, err)
	}
	want := config.Preferences{Theme: config.ThemeDark, Accent: "blue"}
	if err := store.SavePreferences(want); err != nil {
		t.Fatal(err)
	}
	if got, err := store.LoadPreferences(); err != nil || got != want {
		t.Fatalf("preferences round trip = %+v, %v", got, err)
	}
	info, err := os.Stat(filepath.Join(root, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode = %o, want 600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("config directory mode = %o, want 700", dirInfo.Mode().Perm())
	}
}

func TestAssistantAndDocumentPropertySettingsRoundTrip(t *testing.T) {
	store := NewConfigStoreAt(t.TempDir())
	assistant := config.AssistantSettings{Provider: config.AssistantProviderMagpie, BaseURL: config.AssistantMagpieBaseURL, Model: "m", Tools: config.AssistantTools{Browse: true}}
	if err := store.SaveAssistantSettings(assistant); err != nil {
		t.Fatal(err)
	}
	if got, err := store.LoadAssistantSettings(); err != nil || got != assistant {
		t.Fatalf("assistant settings = %+v, %v; want %+v", got, err, assistant)
	}
	want := config.DocumentPropertyPreferences{Fields: map[string]config.FieldDisplayPreference{
		"tags":   {Pinned: true, Hidden: true},
		"status": {Order: 2},
	}}
	if err := store.SaveDocumentPropertyPreferences("notes/today.md", want); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDocumentPropertyPreferences("notes/other.md", config.DocumentPropertyPreferences{Fields: map[string]config.FieldDisplayPreference{"type": {Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadDocumentPropertyPreferences("notes/archive/../today.md")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("document preferences = %#v, %v; want %#v", got, err, want)
	}
	other, err := store.LoadDocumentPropertyPreferences("notes/other.md")
	if err != nil || !other.Fields["type"].Hidden {
		t.Fatalf("other document preferences = %#v, %v", other, err)
	}
	if got := store.AssistantSettingsLocation(); got != filepath.Join(store.Root(), "ai.json") {
		t.Fatalf("assistant settings location = %q", got)
	}
}

func TestMalformedPropertyFileIsNotSilentlyOverwritten(t *testing.T) {
	root := t.TempDir()
	store := NewConfigStoreAt(root)
	if err := os.WriteFile(filepath.Join(root, "document-properties.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDocumentPropertyPreferences("note.md", config.DocumentPropertyPreferences{}); err == nil {
		t.Fatal("expected malformed property file to be reported")
	}
}

func TestLegacyFontlabChoicesMigrateOnceIntoPreferences(t *testing.T) {
	root := t.TempDir()
	store := NewConfigStoreAt(root)
	legacy := `{
	  "document": {"family": "MiSans", "weight": 400},
	  "heading": {"family": "MiSans", "weight": 600},
	  "code": {"family": "JetBrains Mono", "weight": 400},
	  "chrome": {"family": "", "weight": 400}
	}`
	if err := os.WriteFile(filepath.Join(root, "fontlab.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadPreferences()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Font{
		Document: config.FontChoice{Family: "MiSans", Weight: 400},
		Heading:  config.FontChoice{Family: "MiSans", Weight: 600},
		Code:     config.FontChoice{Family: "JetBrains Mono", Weight: 400},
	}
	if got.Font != want {
		t.Fatalf("migrated font = %+v, want %+v", got.Font, want)
	}
	// The legacy file is gone, so the seed cannot come back over a later
	// explicit "back to the system fonts".
	if _, err := os.Stat(filepath.Join(root, "fontlab.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fontlab.json stat = %v, want not exist", err)
	}
	again, err := store.LoadPreferences()
	if err != nil || again.Font != want {
		t.Fatalf("persisted font = %+v, %v; want %+v", again.Font, err, want)
	}
	// A profile that already chose keeps its own values untouched.
	again.Font = config.Font{}
	if err := store.SavePreferences(again); err != nil {
		t.Fatal(err)
	}
	cleared, err := store.LoadPreferences()
	if err != nil || !cleared.Font.IsZero() {
		t.Fatalf("cleared font = %+v, %v; want zero", cleared.Font, err)
	}
}

func TestEmptyLegacyFontlabFileMigratesNothing(t *testing.T) {
	root := t.TempDir()
	store := NewConfigStoreAt(root)
	if err := os.WriteFile(filepath.Join(root, "fontlab.json"), []byte(`{"document":{"family":"","weight":400}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadPreferences()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Font.IsZero() {
		t.Fatalf("font = %+v, want zero", got.Font)
	}
	if _, err := os.Stat(filepath.Join(root, "fontlab.json")); err != nil {
		t.Fatalf("fontlab.json should stay when nothing migrated: %v", err)
	}
}
