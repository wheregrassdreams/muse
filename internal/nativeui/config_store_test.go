package nativeui

import "github.com/wheregrassdreams/tarn/platform"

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
	app.homeVisible = false
	return app
}
