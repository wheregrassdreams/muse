package nativeui

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/i18n"
	vaultmigration "github.com/wheregrassdreams/tarn/vault/migration"
)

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
	a.typeRenameRecoverSeam = seam
	if setup != nil {
		setup(a)
	}
	a.setWorkspace(root)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		if a.vault != nil {
			_ = a.vault.Close()
		}
	})
	return a, tt
}

// waitRecoveryStarted frames until the startup pass exists. With a seam set the
// pass is by then held before it has touched the vault.
func waitRecoveryStarted(t *testing.T, tt *ui.Tester, a *App) *typeRenameRecovery {
	t.Helper()
	waitDocument(t, tt, func() bool { return a.typeRenameRecover != nil })
	return a.typeRenameRecover
}

func recoveryFinished(a *App) bool {
	finished := false
	a.onMain(func() {
		finished = a.typeRenameRecover != nil && a.typeRenameRecover.done
	})
	return finished
}

func recoveryRunning(a *App) bool {
	running := false
	a.onMain(func() {
		running = a.typeRenameRecover != nil && a.typeRenameRecover.running
	})
	return running
}

func recoveryCounts(a *App) (completed, restored, failed int) {
	a.onMain(func() {
		if a.typeRenameRecover == nil {
			return
		}
		completed, restored, failed = a.typeRenameRecover.completed, a.typeRenameRecover.restored, a.typeRenameRecover.failed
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
		if err := a.typeDisplay.store.Set(root, "type:project", "bookmark"); err != nil {
			t.Fatal(err)
		}
		if err := a.typeDisplay.store.Set(root, "type-label:type:project", "Projects"); err != nil {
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
	if !strings.Contains(a.status, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("notice = %q, want the rolled-back recovery", a.status)
	}
	waitDocument(t, tt, func() bool {
		_, old := a.librarySnapshot.Collection("type:project")
		_, renamed := a.librarySnapshot.Collection("type:travail")
		return old && !renamed
	})
	// A restore never moved the display registry, so it stays where it was.
	if got := a.typeDisplay.iconID("type:project"); got != "bookmark" {
		t.Fatalf("the restore moved the type icon: %q", got)
	}
	if got := a.typeDisplay.label("type:project"); got != "Projects" {
		t.Fatalf("the restore moved the type label: %q", got)
	}
	if got := a.typeDisplay.iconID("type:travail"); got != "" {
		t.Fatalf("the restore created a new type icon: %q", got)
	}
	if got := a.typeDisplay.label("type:travail"); got != "" {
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
		if err := a.typeDisplay.store.Set(root, "type:project", "bookmark"); err != nil {
			t.Fatal(err)
		}
		if err := a.typeDisplay.store.Set(root, "type-label:type:project", "Projects"); err != nil {
			t.Fatal(err)
		}
	})

	waitRecoveryFinished(t, tt, a)
	if !strings.Contains(a.status, i18n.TypeRenameRecoveryCompleted(1)) {
		t.Fatalf("notice = %q, want the completed recovery", a.status)
	}
	for rel, source := range notes {
		if got := readFileString(t, filepath.Join(root, filepath.FromSlash(rel))); got != renamedRecoveryNote(source) {
			t.Fatalf("%s was not completed:\n%s", rel, got)
		}
	}
	if got := a.typeDisplay.iconID("type:travail"); got != "bookmark" {
		t.Fatalf("the recovered rename left the icon under the old ID: %q", got)
	}
	if got := a.typeDisplay.label("type:travail"); got != "Projects" {
		t.Fatalf("the recovered rename left the label under the old ID: %q", got)
	}
	if got := a.typeDisplay.iconID("type:project"); got != "" {
		t.Fatalf("the recovered rename kept the old icon: %q", got)
	}
	if got := a.typeDisplay.label("type:project"); got != "" {
		t.Fatalf("the recovered rename kept the old label: %q", got)
	}
	if a.typeRenameUndo == nil || a.typeRenameUndo.id != recoveryJournalID {
		t.Fatalf("the recovered rename left no undo handle: %#v", a.typeRenameUndo)
	}

	a.undoTypeRename()
	waitDocument(t, tt, func() bool {
		return readFileString(t, filepath.Join(root, "alpha.md")) == notes["alpha.md"] &&
			a.typeDisplay.iconID("type:project") == "bookmark"
	})
	if got := a.typeDisplay.label("type:project"); got != "Projects" {
		t.Fatalf("undo did not restore the old label: %q", got)
	}
	if got := a.typeDisplay.iconID("type:travail"); got != "" {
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
	_ = first.vault.Close()
	first.vault = nil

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
		if strings.Contains(second.status, notice) {
			t.Fatalf("the second startup reported %q", second.status)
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
	if strings.Contains(a.status, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("the notice arrived before recovery finished: %q", a.status)
	}
	close(release)
	waitRecoveryFinished(t, tt, a)
	if !strings.Contains(a.status, i18n.TypeRenameRecoveryRolledBack(1)) {
		t.Fatalf("notice = %q, want the rolled-back recovery", a.status)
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
	if a.status != want {
		t.Fatalf("notice = %q, want %q", a.status, want)
	}
	if got := readFileString(t, filepath.Join(root, "beta.md")); got != external {
		t.Fatalf("the file edited outside was overwritten:\n%s", got)
	}
}
