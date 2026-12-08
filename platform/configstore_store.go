// Package configstore persists the user's application settings as private
// JSON files in the standard per-user configuration directory.
package platform

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/wheregrassdreams/tarn/internal/config"
)

type ConfigStore struct {
	root string
	mu   sync.Mutex
}

var _ config.Repository = (*ConfigStore)(nil)

// NewConfigStore resolves TARN_CONFIG_DIR first, then the standard user configuration
// directory, and finally the system temporary directory when unavailable.
func NewConfigStore() *ConfigStore {
	root := os.Getenv("TARN_CONFIG_DIR")
	if root == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = os.TempDir()
		}
		root = filepath.Join(base, "Muse")
	}
	return NewConfigStoreAt(root)
}

// NewConfigStoreAt constructs a store at an explicit directory, primarily for tests and
// callers that already resolved their platform configuration root.
func NewConfigStoreAt(root string) *ConfigStore {
	return &ConfigStore{root: filepath.Clean(root)}
}

func (s *ConfigStore) Root() string { return s.root }

func (s *ConfigStore) AssistantSettingsLocation() string { return filepath.Join(s.root, "ai.json") }

func (s *ConfigStore) LoadPreferences() (config.Preferences, error) {
	data, err := s.read("settings.json")
	if errors.Is(err, os.ErrNotExist) {
		return s.migrateLegacyFont(config.DefaultPreferences()), nil
	}
	if err != nil {
		return config.DefaultPreferences(), err
	}
	preferences, err := config.DecodePreferences(data)
	if err != nil {
		return config.DefaultPreferences(), err
	}
	return s.migrateLegacyFont(preferences), nil
}

// migrateLegacyFont carries the retired style lab's face choices into the
// font preference, once. A profile upgraded from a lab build holds them in
// fontlab.json next to settings.json; a profile that already has a font
// section (or never ran the lab) is left untouched. The legacy file is
// removed after a successful seed so it cannot resurrect stale choices over
// a later explicit "back to the system fonts".
func (s *ConfigStore) migrateLegacyFont(preferences config.Preferences) config.Preferences {
	if !preferences.Font.IsZero() {
		return preferences
	}
	data, err := s.read("fontlab.json")
	if err != nil {
		return preferences
	}
	var legacy struct {
		Document config.FontChoice `json:"document"`
		Heading  config.FontChoice `json:"heading"`
		Code     config.FontChoice `json:"code"`
		Chrome   config.FontChoice `json:"chrome"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return preferences
	}
	// A slot migrates only when it names a face: the lab's own defaults for
	// an empty download folder carry no choice, and a weight without a family
	// only ever belonged to a face the lab registered itself.
	seeded := config.Font{}
	if legacy.Document.Family != "" {
		seeded.Document = legacy.Document
	}
	if legacy.Heading.Family != "" {
		seeded.Heading = legacy.Heading
	}
	if legacy.Code.Family != "" {
		seeded.Code = legacy.Code
	}
	if legacy.Chrome.Family != "" {
		seeded.Chrome = legacy.Chrome
	}
	if seeded.IsZero() {
		return preferences
	}
	preferences.Font = config.NormalizeFont(seeded)
	if err := s.SavePreferences(preferences); err != nil {
		// The in-memory value still applies to this launch; the next one
		// retries the migration while the legacy file is still around.
		log.Printf("configstore: cannot persist migrated font choices: %v", err)
		return preferences
	}
	if err := os.Remove(filepath.Join(s.root, "fontlab.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("configstore: cannot remove migrated fontlab.json: %v", err)
	}
	return preferences
}

func (s *ConfigStore) SavePreferences(value config.Preferences) error {
	data, err := config.EncodePreferences(value)
	if err != nil {
		return err
	}
	return s.write("settings.json", data)
}

func (s *ConfigStore) LoadEditorSettings() (config.EditorSettings, error) {
	data, err := s.read("editor.json")
	if errors.Is(err, os.ErrNotExist) {
		return config.DefaultEditorSettings(), nil
	}
	if err != nil {
		return config.DefaultEditorSettings(), err
	}
	return config.DecodeEditorSettings(data)
}

func (s *ConfigStore) SaveEditorSettings(value config.EditorSettings) error {
	data, err := config.EncodeEditorSettings(value)
	if err != nil {
		return err
	}
	return s.write("editor.json", data)
}

func (s *ConfigStore) LoadAssistantSettings() (config.AssistantSettings, error) {
	data, err := s.read("ai.json")
	if errors.Is(err, os.ErrNotExist) {
		return config.DefaultAssistantSettings(), nil
	}
	if err != nil {
		return config.DefaultAssistantSettings(), err
	}
	return config.DecodeAssistantSettings(data)
}

func (s *ConfigStore) SaveAssistantSettings(value config.AssistantSettings) error {
	data, err := config.EncodeAssistantSettings(value)
	if err != nil {
		return err
	}
	return s.write("ai.json", data)
}

func (s *ConfigStore) LoadDocumentPropertyPreferences(notePath string) (config.DocumentPropertyPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.readDocumentPropertyFile()
	if errors.Is(err, os.ErrNotExist) {
		return config.DocumentPropertyPreferences{}, nil
	}
	if err != nil {
		return config.DocumentPropertyPreferences{}, err
	}
	return config.DocumentPreferences(all, notePath), nil
}

func (s *ConfigStore) SaveDocumentPropertyPreferences(notePath string, preferences config.DocumentPropertyPreferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.readDocumentPropertyFile()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	all = config.SetDocumentPreferences(all, notePath, preferences)
	data, err := config.EncodeDocumentPropertyFile(all)
	if err != nil {
		return err
	}
	return s.write("document-properties.json", data)
}

func (s *ConfigStore) readDocumentPropertyFile() (config.DocumentPropertyFile, error) {
	data, err := s.read("document-properties.json")
	if err != nil {
		return nil, err
	}
	return config.DecodeDocumentPropertyFile(data)
}

func (s *ConfigStore) read(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.root, name))
}

func (s *ConfigStore) write(name string, data []byte) error {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return err
	}
	_, err := WriteAtomic(filepath.Join(s.root, name), ".config-*.tmp", data, 0o600)
	return err
}
