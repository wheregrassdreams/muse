package app

import (
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/events"
	"github.com/wheregrassdreams/tarn/workspace"
)

func TestRuntimeCloseClosesOwnedDispatchersIdempotently(t *testing.T) {
	workspaceEvents := events.New[workspace.WorkspaceRestored]()
	documentEvents := events.New[document.DocumentSaved]()
	workspaceCalls, documentCalls := 0, 0
	workspaceEvents.Subscribe(func(workspace.WorkspaceRestored) { workspaceCalls++ })
	documentEvents.Subscribe(func(document.DocumentSaved) { documentCalls++ })
	runtime := &Runtime{WorkspaceEvents: workspaceEvents, DocumentEvents: documentEvents}

	runtime.Close()
	runtime.Close()
	workspaceEvents.Publish(workspace.WorkspaceRestored{})
	documentEvents.Publish(document.DocumentSaved{})
	if workspaceCalls != 0 || documentCalls != 0 {
		t.Fatalf("events dispatched after runtime close: workspace=%d document=%d", workspaceCalls, documentCalls)
	}
}

func TestRuntimeInjectsConfigurationRepositoryAndLocation(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("TARN_CONFIG_DIR", configRoot)
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	runtime, err := NewRuntime(func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	if runtime.Configuration == nil {
		t.Fatal("configuration repository was not constructed")
	}
	if got, want := runtime.AssistantSettingsLocation, filepath.Join(configRoot, "ai.json"); got != want {
		t.Fatalf("assistant settings location = %q, want %q", got, want)
	}
}

func TestRuntimeOptionsOverridePathsAndCallbacks(t *testing.T) {
	cacheRoot := t.TempDir()
	configRoot := t.TempDir()
	workspacePath := filepath.Join(t.TempDir(), "workspace.json")
	called := false
	runtime, err := NewRuntimeWithOptions(RuntimeOptions{
		CacheRoot: cacheRoot, ConfigRoot: configRoot, WorkspaceStorePath: workspacePath,
		OpenExternal: func(string) error { called = true; return nil },
		TrashItem:    func(string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := runtime.AssistantSettingsLocation, filepath.Join(configRoot, "ai.json"); got != want {
		t.Fatalf("assistant settings location = %q, want %q", got, want)
	}
	if err := runtime.OpenExternal("https://example.test"); err != nil || !called {
		t.Fatalf("OpenExternal called=%v err=%v", called, err)
	}
}

func TestDesktopGroupsRuntimeDependencies(t *testing.T) {
	runtime, err := NewRuntimeWithOptions(RuntimeOptions{
		CacheRoot: t.TempDir(), ConfigRoot: t.TempDir(), WorkspaceStorePath: filepath.Join(t.TempDir(), "workspace.json"),
		TrashItem: func(string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	d := runtime.Desktop()
	if d.Repositories.Configuration == nil || d.Repositories.Workspace == nil || d.Repositories.Documents == nil {
		t.Fatalf("repositories not grouped: %+v", d.Repositories)
	}
	if d.Factories.NewVaultIndex == nil || d.Factories.NewVaultCatalog == nil || d.Factories.NewWatcher == nil {
		t.Fatalf("factories not grouped: %+v", d.Factories)
	}
	if d.Services.VaultSearchReconciler == nil || d.Services.FileOperations == nil {
		t.Fatalf("services not grouped: %+v", d.Services)
	}
	if d.Events.Workspace == nil || d.Events.Documents == nil {
		t.Fatalf("events not grouped: %+v", d.Events)
	}
}
