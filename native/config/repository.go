package config

import "errors"

var ErrRepositoryUnavailable = errors.New("configuration repository is not configured")

// Repository loads and saves typed configuration values. Implementations own
// storage paths, file permissions, and serialization I/O.
type Repository interface {
	LoadPreferences() (Preferences, error)
	SavePreferences(Preferences) error
	LoadEditorSettings() (EditorSettings, error)
	SaveEditorSettings(EditorSettings) error
	LoadAssistantSettings() (AssistantSettings, error)
	SaveAssistantSettings(AssistantSettings) error
	LoadDocumentPropertyPreferences(notePath string) (DocumentPropertyPreferences, error)
	SaveDocumentPropertyPreferences(notePath string, preferences DocumentPropertyPreferences) error
	AssistantSettingsLocation() string
}
