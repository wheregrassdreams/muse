package nativeui

import "muse/platform/filesystem/configstore"

func newConfigTestApp() *App {
	store := configstore.New()
	// Dependencies must be present at construction: the settings host binds
	// its configuration repository when it is built.
	return NewWithDependencies(Dependencies{
		Configuration:             store,
		AssistantSettingsLocation: store.AssistantSettingsLocation(),
	})
}
