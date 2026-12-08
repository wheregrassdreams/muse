package vault

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultmigration "github.com/wheregrassdreams/tarn/vault/migration"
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

func newAdapter(t *testing.T, files map[string]string, types map[string]string) (*TypeRenameService, string) {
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
	svc, err := NewTypeRenameService(TypeRenameOptions{Root: root, Vault: fakeVault{paths: paths, docs: docs}})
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

	locations, err := svc.References(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 3 {
		t.Fatalf("references = %d, want 3", len(locations))
	}

	edit, err := svc.Rename(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"}, "Travail")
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
	if _, err := os.Stat(filepath.Join(root, vaultmigration.DefaultJournalDir, migration.ID+".json")); err != nil {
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

// TestRecoverReportsTheJournalAnInterruptedRunLeft: a journal left between two
// writes is resolved, and the result carries the journal's symbol, new name and
// files — what the app needs to finish a display move the crashed process never
// made. A second recovery over the same vault finds the journal terminal.
func TestRecoverReportsTheJournalAnInterruptedRunLeft(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Project\n---\nBody a\n",
		"b.md": "---\ntype: Project\n---\nBody b\n",
	}
	svc, root := newAdapter(t, files, map[string]string{"a.md": "Project", "b.md": "Project"})
	edit, err := svc.Rename(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"}, "Travail")
	if err != nil {
		t.Fatal(err)
	}
	migration, err := svc.Apply(context.Background(), edit, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Rewind one file and the journal to the state a crash between two writes
	// leaves: a.md is old again, b.md is new, and the journal is applying.
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte(files["a.md"]), 0o644); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(root, vaultmigration.DefaultJournalDir, migration.ID+".json")
	data, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	var journal vaultmigration.Migration
	if err := json.Unmarshal(data, &journal); err != nil {
		t.Fatal(err)
	}
	journal.State = vaultmigration.StateApplying
	for i := range journal.Files {
		journal.Files[i].State = vaultmigration.FileApplied
	}
	journal.Files[0].State, journal.Files[0].NewHash = vaultmigration.FilePending, ""
	data, err = json.MarshalIndent(journal, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journalPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	recovered, err := svc.Recover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(recovered) != 1 {
		t.Fatalf("recovered %d journals, want 1", len(recovered))
	}
	result := recovered[0]
	if result.ID != migration.ID || result.Outcome != vaultmigration.RecoveryRestored {
		t.Fatalf("result = %#v, want restored %s", result, migration.ID)
	}
	if result.Symbol.Name != "Project" || result.NewName != "Travail" || result.Symbol.Kind != vaultmigration.Type {
		t.Fatalf("result lost the journal's rename: %#v", result)
	}
	paths := append([]string(nil), result.Files...)
	sort.Strings(paths)
	if strings.Join(paths, ",") != "a.md,b.md" {
		t.Fatalf("result files = %v, want both notes", result.Files)
	}
	if result.CreatedAt.IsZero() {
		t.Fatal("result lost the journal's creation time")
	}
	for name, want := range files {
		if got := read(t, root, name); got != want {
			t.Fatalf("%s was not restored: %q", name, got)
		}
	}

	again, err := svc.Recover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("a terminal journal was recovered again: %#v", again)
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
	svc, err := NewTypeRenameService(TypeRenameOptions{Root: root, Vault: fakeVault{paths: []string{"a.md", "b.md"}, docs: docs},
		Write: func(path string, data []byte) error {
			if filepath.Base(path) == "b.md" {
				return errors.New("injected write failure")
			}
			return os.WriteFile(path, data, 0o644)
		}})
	if err != nil {
		t.Fatal(err)
	}
	edit, err := svc.Rename(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"}, "Travail")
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
	edit, err := svc.Rename(vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"}, "Travail")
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
