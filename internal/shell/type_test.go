package shell

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/platform"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
	vaultmigration "github.com/wheregrassdreams/tarn/vault/migration"
)

// ---- Display projection ----

// TestTypeDisplaySharesTheIconStore: a type's icon and its display label are
// entries of one per-vault map, keyed apart, so one save carries both and a
// fresh store reads them back.
func TestTypeDisplaySharesTheIconStore(t *testing.T) {
	cacheDir := t.TempDir()
	vault := t.TempDir()
	repository, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := vaulticons.NewIconPreferences(repository)
	if err != nil {
		t.Fatal(err)
	}
	root := func() string { return vault }
	display := newTypeDisplay(store, root)

	// The picker writes a type's icon under the collection ID itself.
	if err := store.Set(vault, "type:project", "bookmark"); err != nil {
		t.Fatal(err)
	}
	if got := display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("type icon = %q, want the picker's bookmark", got)
	}
	if err := display.setLabel("type:project", "  Bets  "); err != nil {
		t.Fatal(err)
	}
	if got := display.label("type:project"); got != "Bets" {
		t.Fatalf("display label = %q, want the trimmed draft", got)
	}

	// A store built over the same cache, as a restart does, sees both.
	restarted, err := platform.NewNavIconStore(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	reloadedStore, err := vaulticons.NewIconPreferences(restarted)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := newTypeDisplay(reloadedStore, root)
	if got := reloaded.iconID("type:project"); got != "bookmark" {
		t.Fatalf("reloaded type icon = %q, want bookmark", got)
	}
	if got := reloaded.label("type:project"); got != "Bets" {
		t.Fatalf("reloaded display label = %q, want Bets", got)
	}

	// Dropping the label leaves the icon alone.
	if err := display.clearLabel("type:project"); err != nil {
		t.Fatal(err)
	}
	if got := display.label("type:project"); got != "" {
		t.Fatalf("cleared display label = %q, want none", got)
	}
	if got := display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("clearing the label dropped the icon: %q", got)
	}
}

// ---- Rename everywhere ----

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
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})
	waitDocument(t, tt, func() bool { return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready })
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
			if ready(a.renameState.everywhere) {
				found = a.renameState.everywhere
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
	store := a.renameState.display.store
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

	if got := a.renameState.display.iconID("type:travail"); got != "bookmark" {
		t.Fatalf("new type icon = %q, want bookmark", got)
	}
	if got := a.renameState.display.label("type:travail"); got != "Projects" {
		t.Fatalf("new type label = %q, want Projects", got)
	}
	if got := a.renameState.display.iconID("type:project"); got != "" {
		t.Fatalf("old type icon survived: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "" {
		t.Fatalf("old type label survived: %q", got)
	}
	if a.renameState.undo == nil || a.renameState.undo.id == "" {
		t.Fatal("a successful rename left no undo handle")
	}
}

// TestTypeRenameEverywhereRollbackRestoresTheVault: an injected write failure
// on the second note rolls the first one back and leaves the registry alone.
func TestTypeRenameEverywhereRollbackRestoresTheVault(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.renameState.display.store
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

	a.renameState.write = func(path string, data []byte) error {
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
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("rollback moved the type icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("rollback moved the type label: %q", got)
	}
	if a.renameState.undo != nil {
		t.Fatal("a rolled-back rename left an undo handle")
	}
}

// TestTypeRenameEverywhereUndoRestoresFilesAndRegistry reverses a completed
// run, including the display entries.
func TestTypeRenameEverywhereUndoRestoresFilesAndRegistry(t *testing.T) {
	a, _, root := typeRenameFixture(t)
	store := a.renameState.display.store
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
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("undo did not restore the type icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("undo did not restore the type label: %q", got)
	}
	if got := a.renameState.display.iconID("type:travail"); got != "" {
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
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameEverywhereDirtyOpenNote("alpha.md")) {
		t.Fatalf("notice = %q, want the dirty-open-note refusal", a.statusLine.text)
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
	store := a.renameState.display.store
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
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("an unsafe rename moved the registry: %q", got)
	}
	if a.renameState.undo != nil {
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

// ---- Startup recovery ----

const recoveryJournalID = "20260101T000000.000000000Z-recovery"

// recoveryNotes is the three-note vault an interrupted rename targets. The
// bodies never contain the type, so a rename touches only the frontmatter.
func recoveryNotes() map[string]string {
	return map[string]string{
		"alpha.md":        "---\ntype: Project\n---\n# Alpha\n",
		"beta.md":         "---\ntype: Project\n---\n# Beta\n",
		"nested/gamma.md": "---\ntype: Project\n---\n# Gamma\n",
	}
}

func renamedRecoveryNote(source string) string {
	return strings.Replace(source, "type: Project", "type: Travail", 1)
}

func writeRecoveryNote(t *testing.T, root, rel, source string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeRecoveryNotes(t *testing.T, root string, notes map[string]string) {
	t.Helper()
	for rel, source := range notes {
		writeRecoveryNote(t, root, rel, source)
	}
}

// writeRenameRecoveryJournal hand-writes the journal a crash leaves behind.
// vaultmigration.Migration is the journal's on-disk shape, so the test can put the
// vault in the exact state the engine would find after a process died between
// two writes: `applied` names the files that already carry the new value.
func writeRenameRecoveryJournal(t *testing.T, root string, notes map[string]string, applied []string, state vaultmigration.MigrationState) {
	t.Helper()
	written := make(map[string]bool, len(applied))
	for _, rel := range applied {
		written[rel] = true
	}
	migration := vaultmigration.Migration{
		Version: 1, ID: recoveryJournalID,
		Symbol:    vaultmigration.Symbol{Kind: vaultmigration.Type, Name: "Project"},
		NewName:   "Travail",
		State:     state,
		CreatedAt: time.Now().UTC(),
	}
	for _, rel := range sortedRecoveryPaths(notes) {
		old := []byte(notes[rel])
		offset := strings.Index(string(old), "type: Project")
		if offset < 0 {
			t.Fatalf("%s carries no Project type to rename", rel)
		}
		record := vaultmigration.FileRecord{
			Path: rel, Offset: offset + len("type: "), Old: "Project", New: "Travail",
			OldHash: sha256Hex(old), OldContent: base64.StdEncoding.EncodeToString(old),
			State: vaultmigration.FilePending,
		}
		if written[rel] {
			record.State = vaultmigration.FileApplied
			record.NewHash = sha256Hex([]byte(renamedRecoveryNote(notes[rel])))
		}
		migration.Files = append(migration.Files, record)
	}
	writeRecoveryJournal(t, root, migration)
}

func writeRecoveryJournal(t *testing.T, root string, migration vaultmigration.Migration) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(vaultmigration.DefaultJournalDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(migration, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, migration.ID+".json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readRecoveryJournal reads the journal back the way a later startup would.
func readRecoveryJournal(t *testing.T, root string) vaultmigration.Migration {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(vaultmigration.DefaultJournalDir), recoveryJournalID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var migration vaultmigration.Migration
	if err := json.Unmarshal(data, &migration); err != nil {
		t.Fatal(err)
	}
	return migration
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sortedRecoveryPaths(notes map[string]string) []string {
	paths := make([]string, 0, len(notes))
	for rel := range notes {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	return paths
}

// typeRenameRecoveryFixture starts an app over root. seam, when set, holds the
// startup recovery open; setup runs once the ports are wired and before the
// vault opens, so a test can seed the display registry a crashed run left.
func typeRenameRecoveryFixture(t *testing.T, root string, seam func(), setup func(*App)) (*App, *ui.Tester) {
	t.Helper()
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.renameState.recoverSeam = seam
	if setup != nil {
		setup(a)
	}
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if a.workspace.vault != nil {
			_ = a.workspace.vault.Close()
		}
	})
	return a, tt
}

// waitRecoveryStarted frames until the startup pass exists. With a seam set the
// pass is by then held before it has touched the vault.
func waitRecoveryStarted(t *testing.T, tt *ui.Tester, a *App) *typeRenameRecovery {
	t.Helper()
	waitDocument(t, tt, func() bool { return a.renameState.recover != nil })
	return a.renameState.recover
}

func recoveryFinished(a *App) bool {
	finished := false
	a.onMain(func() {
		finished = a.renameState.recover != nil && a.renameState.recover.done
	})
	return finished
}

func recoveryRunning(a *App) bool {
	running := false
	a.onMain(func() {
		running = a.renameState.recover != nil && a.renameState.recover.running
	})
	return running
}

func recoveryCounts(a *App) (completed, restored, failed int) {
	a.onMain(func() {
		if a.renameState.recover == nil {
			return
		}
		completed, restored, failed = a.renameState.recover.completed, a.renameState.recover.restored, a.renameState.recover.failed
	})
	return completed, restored, failed
}

func waitRecoveryFinished(t *testing.T, tt *ui.Tester, a *App) {
	t.Helper()
	waitDocument(t, tt, func() bool { return recoveryFinished(a) })
}

// TestTypeRenameRecoveryRestoresAnInterruptedRename: a journal left with two of
// three files written is resolved to the old value everywhere — never a half
// state — and the open pane and the library agree with the disk afterwards.
func TestTypeRenameRecoveryRestoresAnInterruptedRename(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md", "beta.md"}, vaultmigration.StateApplying)
	for _, rel := range []string{"alpha.md", "beta.md"} {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}

	blocked := make(chan struct{})
	release := make(chan struct{})
	a, tt := typeRenameRecoveryFixture(t, root, func() { close(blocked); <-release }, func(a *App) {
		// The display entries still sit under the type's old collection ID.
		if err := a.renameState.display.store.Set(root, "type:project", "bookmark"); err != nil {
			t.Fatal(err)
		}
		if err := a.renameState.display.store.Set(root, "type-label:type:project", "Projects"); err != nil {
			t.Fatal(err)
		}
	})
	waitRecoveryStarted(t, tt, a)
	<-blocked

	// With the journal unresolved, one of the already-renamed notes is open.
	alpha := filepath.Join(root, "alpha.md")
	a.requestOpen(alpha)
	waitDocument(t, tt, func() bool { return a.documentSource() == renamedRecoveryNote(notes["alpha.md"]) })
	close(release)

	waitRecoveryFinished(t, tt, a)
	for rel, want := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("%s was left half renamed:\n%s", rel, got)
		}
	}
	waitDocument(t, tt, func() bool { return a.documentSource() == notes["alpha.md"] })
	if a.noteEditor().Snapshot().Dirty {
		t.Fatal("the reloaded note kept a dirty marker")
	}
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("notice = %q, want the rolled-back recovery", a.statusLine.text)
	}
	waitDocument(t, tt, func() bool {
		_, old := a.library.snapshot.Collection("type:project")
		_, renamed := a.library.snapshot.Collection("type:travail")
		return old && !renamed
	})
	// A restore never moved the display registry, so it stays where it was.
	if got := a.renameState.display.iconID("type:project"); got != "bookmark" {
		t.Fatalf("the restore moved the type icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("the restore moved the type label: %q", got)
	}
	if got := a.renameState.display.iconID("type:travail"); got != "" {
		t.Fatalf("the restore created a new type icon: %q", got)
	}
	if got := a.renameState.display.label("type:travail"); got != "" {
		t.Fatalf("the restore created a new type label: %q", got)
	}
	if completed, restored, failed := recoveryCounts(a); completed != 0 || restored != 1 || failed != 0 {
		t.Fatalf("recovery counts = %d/%d/%d, want one restore", completed, restored, failed)
	}
}

// TestTypeRenameRecoveryCompletesAPendingRegistryMove: every file already
// carries the new value, so the restart completes the rename and finishes the
// display move the crashed process never made; the recovered run is offered by
// "撤销重命名" and undo reverses the display move too.
func TestTypeRenameRecoveryCompletesAPendingRegistryMove(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	all := sortedRecoveryPaths(notes)
	writeRenameRecoveryJournal(t, root, notes, all, vaultmigration.StateApplying)
	for _, rel := range all {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}
	a, tt := typeRenameRecoveryFixture(t, root, nil, func(a *App) {
		if err := a.renameState.display.store.Set(root, "type:project", "bookmark"); err != nil {
			t.Fatal(err)
		}
		if err := a.renameState.display.store.Set(root, "type-label:type:project", "Projects"); err != nil {
			t.Fatal(err)
		}
	})

	waitRecoveryFinished(t, tt, a)
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryCompleted(1)) {
		t.Fatalf("notice = %q, want the completed recovery", a.statusLine.text)
	}
	for rel, source := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != renamedRecoveryNote(source) {
			t.Fatalf("%s was not completed:\n%s", rel, got)
		}
	}
	if got := a.renameState.display.iconID("type:travail"); got != "bookmark" {
		t.Fatalf("the recovered rename left the icon under the old ID: %q", got)
	}
	if got := a.renameState.display.label("type:travail"); got != "Projects" {
		t.Fatalf("the recovered rename left the label under the old ID: %q", got)
	}
	if got := a.renameState.display.iconID("type:project"); got != "" {
		t.Fatalf("the recovered rename kept the old icon: %q", got)
	}
	if got := a.renameState.display.label("type:project"); got != "" {
		t.Fatalf("the recovered rename kept the old label: %q", got)
	}
	if a.renameState.undo == nil || a.renameState.undo.id != recoveryJournalID {
		t.Fatalf("the recovered rename left no undo handle: %#v", a.renameState.undo)
	}

	a.undoTypeRename()
	waitDocument(t, tt, func() bool {
		return readFileString(t, filepath.Join(root, "alpha.md")) == notes["alpha.md"] &&
			a.renameState.display.iconID("type:project") == "bookmark"
	})
	if got := a.renameState.display.label("type:project"); got != "Projects" {
		t.Fatalf("undo did not restore the old label: %q", got)
	}
	if got := a.renameState.display.iconID("type:travail"); got != "" {
		t.Fatalf("undo left the new icon: %q", got)
	}
}

// TestTypeRenameRecoveryIsSilentOnTheSecondStartup: the engine marks the
// journal terminal, so opening the same vault again does no work and says
// nothing — through the app's own startup path, not only the engine's.
func TestTypeRenameRecoveryIsSilentOnTheSecondStartup(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md", "beta.md"}, vaultmigration.StateApplying)
	for _, rel := range []string{"alpha.md", "beta.md"} {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}

	first, firstTester := typeRenameRecoveryFixture(t, root, nil, nil)
	waitRecoveryFinished(t, firstTester, first)
	if _, restored, _ := recoveryCounts(first); restored != 1 {
		t.Fatalf("first startup restored %d journals, want 1", restored)
	}
	if state := readRecoveryJournal(t, root).State; state != vaultmigration.StateRolledBack {
		t.Fatalf("journal state after the first startup = %q, want rolled-back", state)
	}
	_ = first.workspace.vault.Close()
	first.workspace.vault = nil

	second, secondTester := typeRenameRecoveryFixture(t, root, nil, nil)
	waitRecoveryFinished(t, secondTester, second)
	if completed, restored, failed := recoveryCounts(second); completed != 0 || restored != 0 || failed != 0 {
		t.Fatalf("the second startup resolved %d/%d/%d journals, want none", completed, restored, failed)
	}
	// This test app has no workspace repository, so startup reports that;
	// only a recovery notice must be absent.
	for _, notice := range []string{
		i18n.TypeRenameRecoveryCompleted(1),
		i18n.TypeRenameRecoveryRolledBack(1),
	} {
		if strings.Contains(second.statusLine.text, notice) {
			t.Fatalf("the second startup reported %q", second.statusLine.text)
		}
	}
	if state := readRecoveryJournal(t, root).State; state != vaultmigration.StateRolledBack {
		t.Fatalf("the second startup moved the journal to %q", state)
	}
	for rel, want := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Fatalf("the second startup rewrote %s:\n%s", rel, got)
		}
	}
}

// TestTypeRenameRecoveryPaintsWhileTheJournalIsUnresolved: the first frames are
// drawn while recovery is still running; the notice waits for it.
func TestTypeRenameRecoveryPaintsWhileTheJournalIsUnresolved(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md", "beta.md"}, vaultmigration.StateApplying)
	for _, rel := range []string{"alpha.md", "beta.md"} {
		writeRecoveryNote(t, root, rel, renamedRecoveryNote(notes[rel]))
	}

	blocked := make(chan struct{})
	release := make(chan struct{})
	a, tt := typeRenameRecoveryFixture(t, root, func() { close(blocked); <-release }, nil)
	waitRecoveryStarted(t, tt, a)
	<-blocked
	for i := 0; i < 3; i++ {
		tt.Frame()
		if !recoveryRunning(a) {
			t.Fatal("a frame waited for recovery to finish")
		}
	}
	if len(tt.Texts()) == 0 {
		t.Fatal("the frame painted nothing while recovery ran")
	}
	if strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("the notice arrived before recovery finished: %q", a.statusLine.text)
	}
	close(release)
	waitRecoveryFinished(t, tt, a)
	if !strings.Contains(a.statusLine.text, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("notice = %q, want the rolled-back recovery", a.statusLine.text)
	}
}

// TestTypeRenameRecoveryConflictLeavesTheJournalOpen: a file edited outside the
// rename makes recovery fail; the journal stays non-terminal and the notice
// names it and the reason, without a dialog.
func TestTypeRenameRecoveryConflictLeavesTheJournalOpen(t *testing.T) {
	root := t.TempDir()
	notes := recoveryNotes()
	writeRecoveryNotes(t, root, notes)
	writeRenameRecoveryJournal(t, root, notes, []string{"alpha.md"}, vaultmigration.StateApplying)
	writeRecoveryNote(t, root, "alpha.md", renamedRecoveryNote(notes["alpha.md"]))
	// beta.md changed outside the rename: neither the old nor the new bytes.
	external := strings.Replace(notes["beta.md"], "# Beta", "# Beta, edited elsewhere", 1)
	writeRecoveryNote(t, root, "beta.md", external)

	a, tt := typeRenameRecoveryFixture(t, root, nil, nil)
	waitRecoveryFinished(t, tt, a)
	if completed, restored, failed := recoveryCounts(a); completed != 0 || restored != 0 || failed != 1 {
		t.Fatalf("recovery counts = %d/%d/%d, want one failure", completed, restored, failed)
	}
	journal := readRecoveryJournal(t, root)
	if journal.State != vaultmigration.StateFailed || journal.Error == "" {
		t.Fatalf("journal = %q (%q), want a non-terminal failure", journal.State, journal.Error)
	}
	want := i18n.TypeRenameRecoveryJournalFailed(recoveryJournalID, journal.Error)
	if a.statusLine.text != want {
		t.Fatalf("notice = %q, want %q", a.statusLine.text, want)
	}
	if got := readFileString(t, filepath.Join(root, "beta.md")); got != external {
		t.Fatalf("the file edited outside was overwritten:\n%s", got)
	}
}
