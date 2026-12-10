package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	workspaceapp "github.com/wheregrassdreams/tarn/internal/core/workspace"
	noteeditor "github.com/wheregrassdreams/tarn/internal/shell/editor/surface"
	"github.com/wheregrassdreams/tarn/platform"
)

// placesFixture builds a headless app with the place cache rooted at cacheDir.
// The cache is explicit (not a side effect of the environment) so a restart
// test can construct a second app over the same directory. Config is separate
// per app: only the cache is shared.
func placesFixture(t *testing.T, cacheDir, configDir, root, path string) (*App, *ui.Tester) {
	t.Helper()
	t.Setenv("TARN_CONFIG_DIR", configDir)
	t.Setenv("TARN_CACHE_DIR", cacheDir)
	store, err := platform.NewPlaceStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	configuration := platform.NewConfigStore()
	a := NewWithDependencies(Dependencies{
		Configuration:             configuration,
		AssistantSettingsLocation: configuration.AssistantSettingsLocation(),
		Places:                    store,
	})
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(path)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if v := a.workspace.vault; v != nil {
			if err := v.Close(); err != nil {
				t.Errorf("close vault session: %v", err)
			}
		}
	})
	waitDocument(t, tt, func() bool {
		return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready && (a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "")
	})
	return a, tt
}

// placeVault writes the fixture notes and returns the vault root, the note the
// fixture opens, and a config directory for the first app.
func placeVault(t *testing.T, notes map[string]string) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	if _, ok := notes["note.md"]; !ok {
		notes["note.md"] = "original"
	}
	for rel, source := range notes {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root, path, t.TempDir()
}

func TestClosingATabCapturesItsPlaceForReopen(t *testing.T) {
	source := longNoteSource(120)
	root, note, config := placeVault(t, map[string]string{"note.md": source})
	a, tt := placesFixture(t, t.TempDir(), config, root, note)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	placeEditor(t, a, tt, a.noteEditor, 60, 280)
	selection := a.noteEditor().NavigationCommands()
	selection.Select(70, 150)
	tt.Frame()
	want := editorPlace(t, a)

	tab, _, ok := a.tabForPath(note)
	if !ok {
		t.Fatal("the note has no tab to close")
	}
	a.closeTab(tab)
	waitDocument(t, tt, func() bool { return a.documentPath() != note })
	if entry, ok := a.windowing.primary.History.EntryFor(note); !ok || entry.Selection.Start != want.Selection.Start || entry.Selection.End != want.Selection.End {
		t.Fatalf("closing the tab lost the history entry: %+v ok=%v", entry, ok)
	}

	// The sidebar, palette and history all use this transition.
	a.openNoteInTab(note)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	waitEditorPlace(t, tt, a.noteEditor, note, func(place noteeditor.Place) bool {
		return place.Caret == want.Caret && place.Scroll == want.Scroll &&
			place.Selection.Start == want.Selection.Start && place.Selection.End == want.Selection.End
	})
}

func TestPlaceCacheSurvivesRestart(t *testing.T) {
	cache := t.TempDir()
	source := longNoteSource(140)
	root, note, config := placeVault(t, map[string]string{"note.md": source})

	first, tt := placesFixture(t, cache, config, root, note)
	waitDocument(t, tt, func() bool { return first.documentPath() == note })
	placeEditor(t, first, tt, first.noteEditor, 90, 420)
	selection := first.noteEditor().NavigationCommands()
	selection.Select(100, 260)
	tt.Frame()
	want := editorPlace(t, first)
	first.persistPlacesNow()

	store, err := platform.NewPlaceStore(cache)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(store.Path(root))
	if err != nil {
		t.Fatalf("place cache was not written: %v", err)
	}
	var shape struct {
		Version int                  `json:"version"`
		Root    string               `json:"root"`
		Entries []workspaceapp.Place `json:"entries"`
	}
	if err := json.Unmarshal(data, &shape); err != nil {
		t.Fatalf("place cache is not JSON: %v", err)
	}
	if shape.Version != platform.FormatVersion || shape.Root != filepath.Clean(root) {
		t.Fatalf("cache header = version %d root %q", shape.Version, shape.Root)
	}
	if len(shape.Entries) != 1 || shape.Entries[0].Path != note {
		t.Fatalf("cache entries = %+v, want exactly the note", shape.Entries)
	}
	if shape.Entries[0].Selection.Start != want.Selection.Start || shape.Entries[0].Selection.End != want.Selection.End {
		t.Fatalf("cache selection = %+v", shape.Entries[0].Selection)
	}
	if len(shape.Entries) > workspaceapp.MaxPlaceEntries {
		t.Fatalf("cache holds %d entries, over cap %d", len(shape.Entries), workspaceapp.MaxPlaceEntries)
	}

	// The first app is still alive; stop its vault before a second watcher
	// opens the same root.
	if first.workspace.vault != nil {
		if err := first.workspace.vault.Close(); err != nil {
			t.Fatal(err)
		}
		first.workspace.vault = nil
	}

	second, tt2 := placesFixture(t, cache, t.TempDir(), root, note)
	waitDocument(t, tt2, func() bool { return second.documentPath() == note })
	waitEditorPlace(t, tt2, second.noteEditor, note, func(place noteeditor.Place) bool {
		return place.Caret == want.Caret && place.Scroll == want.Scroll &&
			place.Selection.Start == want.Selection.Start && place.Selection.End == want.Selection.End
	})
	// The restored place is applied once: moving afterwards sticks.
	second.noteEditor().NavigationCommands().Select(0, 0)
	tt2.Frame()
	for i := 0; i < 3; i++ {
		tt2.Frame()
		if got := second.noteEditor().NavigationCommands().Caret(); got != 0 {
			t.Fatalf("a later frame re-applied the stored place: caret=%d", got)
		}
	}
}

func TestPlaceCachePrunesDeletedNotes(t *testing.T) {
	source := longNoteSource(60)
	root, note, config := placeVault(t, map[string]string{"note.md": source})
	a, tt := placesFixture(t, t.TempDir(), config, root, note)
	waitDocument(t, tt, func() bool { return a.documentPath() == note })
	placeEditor(t, a, tt, a.noteEditor, 40, 200)
	tab, _, ok := a.tabForPath(note)
	if !ok {
		t.Fatal("the note has no tab")
	}
	a.closeTab(tab)
	a.flushPlaces()

	cacheDir := os.Getenv("TARN_CACHE_DIR")
	store, err := platform.NewPlaceStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	read := func() []workspaceapp.Place {
		t.Helper()
		data, err := os.ReadFile(store.Path(root))
		if err != nil {
			t.Fatal(err)
		}
		var shape struct {
			Entries []workspaceapp.Place `json:"entries"`
		}
		if err := json.Unmarshal(data, &shape); err != nil {
			t.Fatal(err)
		}
		return shape.Entries
	}
	if entries := read(); len(entries) != 1 || entries[0].Path != note {
		t.Fatalf("cache before delete = %+v", entries)
	}
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	a.flushPlaces()
	if entries := read(); len(entries) != 0 {
		t.Fatalf("deleted note survived the prune: %+v", entries)
	}
}

func TestTwoVaultsDoNotSharePlaces(t *testing.T) {
	cache := t.TempDir()
	rootA, noteA, configA := placeVault(t, map[string]string{"note.md": longNoteSource(80)})
	rootB, noteB, configB := placeVault(t, map[string]string{"note.md": longNoteSource(80)})

	first, tt := placesFixture(t, cache, configA, rootA, noteA)
	waitDocument(t, tt, func() bool { return first.documentPath() == noteA })
	placeEditor(t, first, tt, first.noteEditor, 70, 260)
	first.persistPlacesNow()
	if first.workspace.vault != nil {
		if err := first.workspace.vault.Close(); err != nil {
			t.Fatal(err)
		}
		first.workspace.vault = nil
	}

	second, tt2 := placesFixture(t, cache, configB, rootB, noteB)
	waitDocument(t, tt2, func() bool { return second.documentPath() == noteB })
	placeEditor(t, second, tt2, second.noteEditor, 30, 120)
	second.persistPlacesNow()

	third, tt3 := placesFixture(t, cache, t.TempDir(), rootA, noteA)
	waitDocument(t, tt3, func() bool { return third.documentPath() == noteA })
	waitEditorPlace(t, tt3, third.noteEditor, noteA, func(place noteeditor.Place) bool {
		return place.Caret == 70 && place.Scroll == 260
	})
}
