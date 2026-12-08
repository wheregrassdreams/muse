package nativeui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/platform"
)

const typeRenameProjectNote = "---\n" +
	"type: Project\n" +
	"status: active\n" +
	"# the comment belongs to the author, not the rename\n" +
	"tags: [work, 2026]\n" +
	"---\n" +
	"# %s\n" +
	"\n" +
	"A body line that says type: Project and must stay byte-identical.\n"

// typeRenameFixture is a vault of three Project notes and one Area note. The
// fixture wires the real vault index and document workflow, so preview and
// apply read the same projection the sidebar does.
func typeRenameFixture(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	notes := map[string]string{
		"alpha.md":        strings.Replace(typeRenameProjectNote, "%s", "Alpha", 1),
		"beta.md":         strings.Replace(typeRenameProjectNote, "%s", "Beta", 1),
		"nested/gamma.md": strings.Replace(typeRenameProjectNote, "%s", "Gamma", 1),
		"area.md":         "---\ntype: Area\n---\n# Area\n",
	}
	for rel, source := range notes {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if a.vault != nil {
			_ = a.vault.Close()
		}
	})
	waitDocument(t, tt, func() bool { return a.vault != nil && a.vaultSnapshot.Ready })
	a.refreshLibrary()
	return a, tt, root
}

// openTypeRenameDialog opens the dialog for one type row and waits for the
// asynchronous reference scan.
func openTypeRenameDialog(t *testing.T, a *App, collectionID string) *typeRenameEverywhere {
	t.Helper()
	a.openTypeRenameEverywhere(collectionID)
	return waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && !st.checking && st.count >= 0
	})
}

func waitTypeRenameState(t *testing.T, a *App, ready func(*typeRenameEverywhere) bool) *typeRenameEverywhere {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var found *typeRenameEverywhere
		// Reading through onMain keeps the check off the worker's writes.
		a.onMain(func() {
			if ready(a.typeRename) {
				found = a.typeRename
			}
		})
		if found != nil {
			return found
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("type rename operation did not reach the expected state")
	return nil
}

func waitTypeRenameDone(t *testing.T, a *App) *typeRenameEverywhere {
	t.Helper()
	return waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && !st.running && !st.checking && (st.errText != "" || st.result != "")
	})
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestTypeRenameEverywhereRewritesOnlyTheTypeValue: the preview counts three
// notes, apply rewrites exactly their frontmatter value, and the display
// entries move with the type.
func TestTypeRenameEverywhereRewritesOnlyTheTypeValue(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.typeDisplay.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(root, "type-label:type:project", "Projects"); err != nil {
		t.Fatal(err)
	}
	originals := map[string]string{}
	for _, name := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		originals[name] = readFileString(t, filepath.Join(root, filepath.FromSlash(name)))
	}

	st := openTypeRenameDialog(t, a, "type:project")
	if st.oldValue != "Project" {
		t.Fatalf("rename targets %q, want the authored frontmatter value", st.oldValue)
	}
	if st.count != 3 {
		t.Fatalf("preview count = %d, want 3", st.count)
	}

	a.confirmTypeRenameEverywhere("Travail")
	st = waitTypeRenameDone(t, a)
	if st.errText != "" {
		t.Fatalf("rename failed: %s", st.errText)
	}
	if !strings.Contains(st.result, i18n.TypeRenameEverywhereDone(3)) {
		t.Fatalf("result = %q, want the completed count", st.result)
	}

	for name, original := range originals {
		want := strings.Replace(original, "type: Project", "type: Travail", 1)
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(name))); got != want {
			t.Fatalf("%s was not rewritten byte-for-byte:\n%s", name, got)
		}
	}
	if body := readFileString(t, filepath.Join(root, "area.md")); body != "---\ntype: Area\n---\n# Area\n" {
		t.Fatalf("an unrelated note changed: %q", body)
	}

	if got := a.typeDisplay.iconID("type:travail"); got != "bookmark" {
		t.Fatalf("new type icon = %q, want bookmark", got)
	}
	if got := a.typeDisplay.label("type:travail"); got != "Projects" {
		t.Fatalf("new type label = %q, want Projects", got)
	}
	if got := a.typeDisplay.iconID("type:project"); got != "" {
		t.Fatalf("old type icon survived: %q", got)
	}
	if got := a.typeDisplay.label("type:project"); got != "" {
		t.Fatalf("old type label survived: %q", got)
	}
	if a.typeRenameUndo == nil || a.typeRenameUndo.id == "" {
		t.Fatal("a successful rename left no undo handle")
	}
}

// TestTypeRenameEverywhereRollbackRestoresTheVault: an injected write failure
// on the second note rolls the first one back and leaves the registry alone.
func TestTypeRenameEverywhereRollbackRestoresTheVault(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.typeDisplay.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(root, "type-label:type:project", "Projects"); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, rel := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		before[rel] = readFileString(t, filepath.Join(root, filepath.FromSlash(rel)))
	}

	a.typeRenameWrite = func(path string, data []byte) error {
		if filepath.Base(path) == "beta.md" {
			return errors.New("injected write failure")
		}
		perm := os.FileMode(0o644)
		if info, err := os.Stat(path); err == nil {
			perm = info.Mode().Perm()
		}
		_, err := platform.WriteAtomic(path, ".rename-test-*.tmp", data, perm)
		return err
	}

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	st := waitTypeRenameDone(t, a)
	if st.errText == "" {
		t.Fatalf("a failed write was reported as success: %q", st.result)
	}
	for rel, want := range before {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was not restored after rollback:\n%s", rel, got)
		}
	}
	if got := a.typeDisplay.iconID("type:project"); got != "bookmark" {
		t.Fatalf("rollback moved the type icon: %q", got)
	}
	if got := a.typeDisplay.label("type:project"); got != "Projects" {
		t.Fatalf("rollback moved the type label: %q", got)
	}
	if a.typeRenameUndo != nil {
		t.Fatal("a rolled-back rename left an undo handle")
	}
}

// TestTypeRenameEverywhereUndoRestoresFilesAndRegistry reverses a completed
// run, including the display entries.
func TestTypeRenameEverywhereUndoRestoresFilesAndRegistry(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.typeDisplay.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(root, "type-label:type:project", "Projects"); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, rel := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		before[rel] = readFileString(t, filepath.Join(root, filepath.FromSlash(rel)))
	}
	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	waitTypeRenameDone(t, a)

	a.undoTypeRename()
	// Undo restores the files on its worker and then moves the registry on the
	// UI thread; wait for that same callback before inspecting either.
	waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && st.result == i18n.TypeRenameUndone(3)
	})
	for rel, want := range before {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was not restored by undo:\n%s", rel, got)
		}
	}
	if got := a.typeDisplay.iconID("type:project"); got != "bookmark" {
		t.Fatalf("undo did not restore the type icon: %q", got)
	}
	if got := a.typeDisplay.label("type:project"); got != "Projects" {
		t.Fatalf("undo did not restore the type label: %q", got)
	}
	if got := a.typeDisplay.iconID("type:travail"); got != "" {
		t.Fatalf("undo left the new type icon: %q", got)
	}
}

// TestTypeRenameEverywhereRefusesDirtyOpenNote: an open note with unsaved
// edits blocks the rename before any byte is written.
func TestTypeRenameEverywhereRefusesDirtyOpenNote(t *testing.T) {
	a, tt, root := typeRenameFixture(t)
	alpha := filepath.Join(root, "alpha.md")
	a.requestOpen(alpha)
	tt.Frame()
	waitDocument(t, tt, func() bool { return a.noteEditor() != nil && a.documentPath() == alpha })
	if err := a.noteEditor().ReplaceUser(readFileString(t, alpha) + "\nunsaved edit\n"); err != nil {
		t.Fatal(err)
	}
	if !a.noteEditor().Snapshot().Dirty {
		t.Fatal("the test buffer never became dirty")
	}
	before := readFileString(t, alpha)

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	if !strings.Contains(a.status, i18n.TypeRenameEverywhereDirtyOpenNote("alpha.md")) {
		t.Fatalf("notice = %q, want the dirty-open-note refusal", a.status)
	}
	if got := readFileString(t, alpha); got != before {
		t.Fatalf("a refused rename wrote the note:\n%s", got)
	}
	for _, rel := range []string{"beta.md", "nested/gamma.md"} {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); !strings.Contains(got, "type: Project") {
			t.Fatalf("%s changed during a refused rename", rel)
		}
	}
}

// TestTypeRenameEverywhereRefusesUnsafeYAMLValue: `true` would decode as a
// boolean, so the engine refuses the plan and writes nothing.
func TestTypeRenameEverywhereRefusesUnsafeYAMLValue(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.typeDisplay.store
	if err := store.Set(root, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, rel := range []string{"alpha.md", "beta.md", "nested/gamma.md"} {
		before[rel] = readFileString(t, filepath.Join(root, filepath.FromSlash(rel)))
	}

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("true")
	st := waitTypeRenameDone(t, a)
	if st.errText != i18n.TypeRenameEverywhereUnsafeValue() {
		t.Fatalf("error = %q, want the unsafe-value notice", st.errText)
	}
	for rel, want := range before {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was written despite an unsafe value:\n%s", rel, got)
		}
	}
	if got := a.typeDisplay.iconID("type:project"); got != "bookmark" {
		t.Fatalf("an unsafe rename moved the registry: %q", got)
	}
	if a.typeRenameUndo != nil {
		t.Fatal("a refused rename left an undo handle")
	}
}

// TestTypeRenameEverywhereReloadsACleanOpenNote: the open note is reconciled
// through the document workflow after the rename, not clobbered.
func TestTypeRenameEverywhereReloadsACleanOpenNote(t *testing.T) {
	a, tt, root := typeRenameFixture(t)
	alpha := filepath.Join(root, "alpha.md")
	a.requestOpen(alpha)
	tt.Frame()
	waitDocument(t, tt, func() bool {
		return a.noteEditor() != nil && a.documentPath() == alpha && a.documentSource() != ""
	})

	openTypeRenameDialog(t, a, "type:project")
	a.confirmTypeRenameEverywhere("Travail")
	waitTypeRenameDone(t, a)
	waitDocument(t, tt, func() bool {
		return strings.Contains(a.documentSource(), "type: Travail")
	})
	if a.noteEditor().Snapshot().Dirty {
		t.Fatal("the reloaded note kept a dirty marker")
	}
	if got := readFileString(t, alpha); !strings.Contains(got, "type: Travail") {
		t.Fatalf("the open note was not rewritten on disk:\n%s", got)
	}
}

// TestTypeRowMenuOpensTheRenameEverywhereDialog: the new entry sits on the
// type row's menu and opens the dialog with the preview count.
func TestTypeRowMenuOpensTheRenameEverywhereDialog(t *testing.T) {
	a, tt, _ := typeRenameFixture(t)
	rightClickTreeRow(t, tt, "Project")
	if err := tt.ChooseMenuItem(i18n.SidebarTypeRenameEverywhere()); err != nil {
		t.Fatalf("choose the type rename entry: %v", err)
	}
	waitTypeRenameState(t, a, func(st *typeRenameEverywhere) bool {
		return st != nil && !st.checking && st.count == 3
	})
	tt.Frame()
	if !tt.HasText(i18n.TypeRenameEverywhereCount(3)) {
		t.Fatalf("the dialog did not show the preview count: %q", tt.Texts())
	}
}
