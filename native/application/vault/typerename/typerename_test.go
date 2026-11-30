package typerename

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"muse/symbols"
	vaultindex "muse/vault/index"
)

type fakeVault struct {
	paths []string
	docs  map[string]vaultindex.Document
}

func (v fakeVault) Paths() []string { return append([]string(nil), v.paths...) }

func (v fakeVault) Document(path string) (vaultindex.Document, bool) {
	doc, ok := v.docs[path]
	return doc, ok
}

func newAdapter(t *testing.T, files map[string]string, types map[string]string) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	paths := make([]string, 0, len(files))
	for name, source := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, name)
	}
	docs := make(map[string]vaultindex.Document, len(types))
	for path, typ := range types {
		docs[path] = vaultindex.Document{Path: path, Type: typ}
	}
	svc, err := New(Options{Root: root, Vault: fakeVault{paths: paths, docs: docs}})
	if err != nil {
		t.Fatal(err)
	}
	return svc, root
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestAdapterUsesTheVaultIndexAndRestoresOnUndo covers the wiring the app
// relies on: the session's paths/types drive the preview, writes land through
// the platform's atomic writer, and undo is byte-exact.
func TestAdapterUsesTheVaultIndexAndRestoresOnUndo(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Project\n# note\n---\nBody a\n",
		"b.md": "---\ntype: Project\n---\nBody b\n",
		"c.md": "---\ntype: Project\n---\nBody c\n",
		"d.md": "---\ntype: Area\n---\nBody d\n",
	}
	types := map[string]string{"a.md": "Project", "b.md": "Project", "c.md": "Project", "d.md": "Area"}
	svc, root := newAdapter(t, files, types)

	locations, err := svc.References(symbols.Symbol{Kind: symbols.Type, Name: "Project"})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 3 {
		t.Fatalf("references = %d, want 3", len(locations))
	}

	edit, err := svc.Rename(symbols.Symbol{Kind: symbols.Type, Name: "Project"}, "Travail")
	if err != nil {
		t.Fatal(err)
	}
	var progress []int
	migration, err := svc.Apply(context.Background(), edit, func(done, total int) {
		if total != 3 {
			t.Errorf("progress total = %d, want 3", total)
		}
		progress = append(progress, done)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(progress) != 4 || progress[0] != 0 || progress[3] != 3 {
		t.Fatalf("progress = %v, want 0..3", progress)
	}
	if got := read(t, root, "a.md"); got != "---\ntype: Travail\n# note\n---\nBody a\n" {
		t.Fatalf("comment or body changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, JournalDir, migration.ID+".json")); err != nil {
		t.Fatalf("journal missing: %v", err)
	}

	if _, err := svc.Undo(migration.ID); err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		if got := read(t, root, name); got != want {
			t.Fatalf("%s was not restored: %q", name, got)
		}
	}
}

// TestAdapterWriteFailureRollsBack proves the injected write seam the UI test
// uses is faithful: the engine sees a failed write and restores the notes it
// already rewrote.
func TestAdapterWriteFailureRollsBack(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Project\n---\nBody a\n",
		"b.md": "---\ntype: Project\n---\nBody b\n",
	}
	types := map[string]string{"a.md": "Project", "b.md": "Project"}
	root := t.TempDir()
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	docs := map[string]vaultindex.Document{}
	for path, typ := range types {
		docs[path] = vaultindex.Document{Path: path, Type: typ}
	}
	svc, err := New(Options{Root: root, Vault: fakeVault{paths: []string{"a.md", "b.md"}, docs: docs},
		Write: func(path string, data []byte) error {
			if filepath.Base(path) == "b.md" {
				return errors.New("injected write failure")
			}
			return os.WriteFile(path, data, 0o644)
		}})
	if err != nil {
		t.Fatal(err)
	}
	edit, err := svc.Rename(symbols.Symbol{Kind: symbols.Type, Name: "Project"}, "Travail")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Apply(context.Background(), edit, nil); err == nil {
		t.Fatal("apply ignored the injected write failure")
	}
	for name, want := range files {
		if got := read(t, root, name); got != want {
			t.Fatalf("%s was not restored: %q", name, got)
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "a.md")); err != nil || strings.Contains(string(data), "Travail") {
		t.Fatalf("a.md kept the failed edit: %q (%v)", data, err)
	}
}

// TestAdapterCancellationRestoresTheVault cancels between files; the engine
// rolls back through the same atomic writer.
func TestAdapterCancellationRestoresTheVault(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Project\n---\nBody a\n",
		"b.md": "---\ntype: Project\n---\nBody b\n",
	}
	svc, root := newAdapter(t, files, map[string]string{"a.md": "Project", "b.md": "Project"})
	edit, err := svc.Rename(symbols.Symbol{Kind: symbols.Type, Name: "Project"}, "Travail")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.Apply(ctx, edit, nil); err == nil {
		t.Fatal("apply ignored the cancelled context")
	}
	for name, want := range files {
		if got := read(t, root, name); got != want {
			t.Fatalf("%s was not restored after cancellation: %q", name, got)
		}
	}
}
