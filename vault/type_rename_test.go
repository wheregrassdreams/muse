package vault

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"github.com/wheregrassdreams/tarn/vault/migration"
	"time"
)

type testIndex struct {
	docs  []string
	types map[string]string
	links map[string][]string
}

func (i *testIndex) Documents() []string { return append([]string(nil), i.docs...) }
func (i *testIndex) Type(path string) string {
	return i.types[path]
}
func (i *testIndex) Links(path string) []string { return i.links[path] }

type testVault struct {
	t    *testing.T
	root string
	fs   *migration.DirFS
	svc  *typeRenamePlanner
	idx  *testIndex
}

func newTestVault(t *testing.T, files map[string]string, types map[string]string) *testVault {
	t.Helper()
	root := t.TempDir()
	docs := make([]string, 0, len(files))
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		docs = append(docs, name)
	}
	sort.Strings(docs)
	dfs, err := migration.NewDirFS(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dfs.Close() })
	idx := &testIndex{docs: docs, types: types}
	svc, err := newTestRenamePlanner(testRenameOptions{FS: dfs, Index: idx})
	if err != nil {
		t.Fatal(err)
	}
	return &testVault{t: t, root: root, fs: dfs, svc: svc, idx: idx}
}

func (v *testVault) read(name string) string {
	v.t.Helper()
	data, err := os.ReadFile(filepath.Join(v.root, filepath.FromSlash(name)))
	if err != nil {
		v.t.Fatal(err)
	}
	return string(data)
}

func (v *testVault) write(name, content string) {
	v.t.Helper()
	full := filepath.Join(v.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		v.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		v.t.Fatal(err)
	}
}

func (v *testVault) journal(id string) migration.Migration {
	v.t.Helper()
	m, err := v.svc.ReadJournal(id)
	if err != nil {
		v.t.Fatal(err)
	}
	return m
}

func noTempFiles(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.Contains(entry.Name(), ".muse-tmp-") || strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("leftover temp file: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReferencesExactRanges(t *testing.T) {
	v := newTestVault(t, map[string]string{
		"a.md": "---\ntype: Note\n---\n# A\n",
		"b.md": "---\ntype: \"Note\"\n---\n# B\n",
		"c.md": "---\ntype: Other\n---\n",
		"d.md": "---\nstatus: Note\n---\n",
	}, map[string]string{"a.md": "Note", "b.md": "Note", "c.md": "Other"})

	locations, err := v.svc.References(migration.Symbol{Kind: migration.Type, Name: "Note"})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 2 {
		t.Fatalf("got %d references, want 2: %#v", len(locations), locations)
	}
	for _, loc := range locations {
		src := v.read(loc.Path)
		if loc.Range.Start < 0 || loc.Range.End > len(src) || loc.Range.Start > loc.Range.End {
			t.Fatalf("%s has bad range %#v", loc.Path, loc.Range)
		}
		if got := src[loc.Range.Start:loc.Range.End]; got != "Note" {
			t.Errorf("%s range slices %q, want Note", loc.Path, got)
		}
		if idx := strings.Index(src, "Note"); loc.Range.Start != idx {
			t.Errorf("%s start = %d, want %d", loc.Path, loc.Range.Start, idx)
		}
	}
}

func TestRenameApplyPreservesEverythingElse(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\nstatus: draft\ntags: [a, b]\n# keep this comment\ncreated_at: 2026-01-01\n---\nBody A\n",
		"b.md": "---\ntitle: \"B: a title\"\ntype: \"Note\" # inline\naliases:\n  - Bee\n---\nBody B\n",
		"c.md": "---\ntype: Other\n---\nBody C\n",
	}
	v := newTestVault(t, files, map[string]string{"a.md": "Note", "b.md": "Note", "c.md": "Other"})
	old := map[string]string{"a.md": v.read("a.md"), "b.md": v.read("b.md"), "c.md": v.read("c.md")}

	edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
	if err != nil {
		t.Fatal(err)
	}
	if len(edit.Files) != 2 {
		t.Fatalf("planned %d files, want 2: %#v", len(edit.Files), edit.Skipped)
	}
	for _, fe := range edit.Files {
		if fe.Old != "Note" {
			t.Errorf("%s Old = %q, want the value without quotes", fe.Path, fe.Old)
		}
		if fe.BeforeHash == "" {
			t.Errorf("%s has no preflight hash", fe.Path)
		}
	}

	var progress [][2]int
	m, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{Progress: func(done, total int) {
		progress = append(progress, [2]int{done, total})
	}})
	if err != nil {
		t.Fatal(err)
	}
	if m.State != migration.StateApplied {
		t.Fatalf("migration state = %s, want applied", m.State)
	}
	if len(m.Files) != 2 {
		t.Fatalf("migration has %d files", len(m.Files))
	}
	wantProgress := [][2]int{{0, 2}, {1, 2}, {2, 2}}
	if fmt.Sprint(progress) != fmt.Sprint(wantProgress) {
		t.Errorf("progress = %v, want %v", progress, wantProgress)
	}

	wantA := strings.Replace(files["a.md"], "type: Note", "type: Idea", 1)
	wantB := strings.Replace(files["b.md"], `type: "Note"`, `type: "Idea"`, 1)
	if got := v.read("a.md"); got != wantA {
		t.Errorf("a.md changed more than the value:\n got %q\nwant %q", got, wantA)
	}
	if got := v.read("b.md"); got != wantB {
		t.Errorf("b.md changed more than the value:\n got %q\nwant %q", got, wantB)
	}
	if got := v.read("c.md"); got != old["c.md"] {
		t.Errorf("c.md was touched:\n got %q\nwant %q", got, old["c.md"])
	}
	if strings.Contains(v.read("a.md"), "Body A\n") == false || !strings.Contains(v.read("a.md"), "# keep this comment") {
		t.Error("a.md lost its body or comment")
	}
	if _, err := os.Stat(filepath.Join(v.root, filepath.FromSlash(v.svc.JournalPath(m.ID)))); err != nil {
		t.Errorf("journal missing: %v", err)
	}
	noTempFiles(t, v.root)
}

type failOnceFS struct {
	migration.FS
	path   string
	failed bool
}

func (f *failOnceFS) WriteFile(path string, data []byte) error {
	if path == f.path && !f.failed {
		f.failed = true
		return errors.New("injected write failure")
	}
	return f.FS.WriteFile(path, data)
}

func TestApplyRollsBackOnWriteFailure(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\n---\nA\n",
		"b.md": "---\ntype: Note\n---\nB\n",
	}
	v := newTestVault(t, files, map[string]string{"a.md": "Note", "b.md": "Note"})
	edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
	if err != nil {
		t.Fatal(err)
	}
	fs := &failOnceFS{FS: v.fs, path: "b.md"}
	svc, err := newTestRenamePlanner(testRenameOptions{FS: fs, Index: v.idx})
	if err != nil {
		t.Fatal(err)
	}
	m, err := svc.Apply(context.Background(), edit, migration.ApplyOptions{})
	if err == nil {
		t.Fatal("Apply succeeded, want injected failure")
	}
	if !strings.Contains(err.Error(), "injected write failure") {
		t.Errorf("error = %v, want the injected failure", err)
	}
	if m.State != migration.StateRolledBack {
		t.Fatalf("state = %s, want rolled-back", m.State)
	}
	for name, want := range files {
		if got := v.read(name); got != want {
			t.Errorf("%s not restored:\n got %q\nwant %q", name, got, want)
		}
	}
	noTempFiles(t, v.root)
}

func TestUndoRestoresExactBytes(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\n---\nA\n",
		"b.md": "---\ntype: \"Note\"\n---\nB\n",
		"c.md": "---\ntype: Note\n---\nC\n",
	}
	v := newTestVault(t, files, map[string]string{"a.md": "Note", "b.md": "Note", "c.md": "Note"})
	edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
	if err != nil {
		t.Fatal(err)
	}
	m, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	undone, err := v.svc.Undo(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if undone.State != migration.StateUndone {
		t.Fatalf("state = %s, want undone", undone.State)
	}
	for name, want := range files {
		if got := v.read(name); got != want {
			t.Errorf("%s not restored exactly:\n got %q\nwant %q", name, got, want)
		}
	}
	if _, err := v.svc.Undo(m.ID); !errors.Is(err, migration.ErrNotApplied) {
		t.Fatalf("second Undo error = %v, want migration.ErrNotApplied", err)
	}
}

func TestUndoRefusesFileEditedAfterRename(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\n---\nA\n",
		"b.md": "---\ntype: Note\n---\nB\n",
	}
	v := newTestVault(t, files, map[string]string{"a.md": "Note", "b.md": "Note"})
	edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
	if err != nil {
		t.Fatal(err)
	}
	m, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	v.write("a.md", v.read("a.md")+"later edit\n")
	beforeB := v.read("b.md")
	if _, err := v.svc.Undo(m.ID); !errors.Is(err, migration.ErrConflict) {
		t.Fatalf("Undo error = %v, want migration.ErrConflict", err)
	}
	if got := v.read("b.md"); got != beforeB {
		t.Errorf("Undo wrote to b.md despite refusing: %q", got)
	}
	if !strings.Contains(v.read("a.md"), "later edit") {
		t.Error("Undo clobbered the later edit")
	}
}

func TestCrashRecoveryRestoresOrCompletes(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\n---\nA\n",
		"b.md": "---\ntype: Note\n---\nB\n",
		"c.md": "---\ntype: \"Note\"\n---\nC\n",
	}
	types := map[string]string{"a.md": "Note", "b.md": "Note", "c.md": "Note"}

	plan := func(v *testVault) migration.WorkspaceEdit {
		t.Helper()
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		return edit
	}
	newContent := func(old string, fe migration.FileEdit) string {
		return old[:fe.Offset] + fe.New + old[fe.Offset+len(fe.Old):]
	}
	journal := func(v *testVault, id string, edit migration.WorkspaceEdit) {
		t.Helper()
		m := migration.Migration{
			Version: migration.JournalVersion, ID: id, Symbol: edit.Symbol, NewName: edit.NewName,
			State: migration.StateApplying, CreatedAt: time.Now().UTC(),
		}
		for _, fe := range edit.Files {
			old := v.read(fe.Path)
			m.Files = append(m.Files, migration.FileRecord{
				Path: fe.Path, Offset: fe.Offset, Old: fe.Old, New: fe.New,
				OldHash: migration.HashBytes([]byte(old)), OldContent: base64.StdEncoding.EncodeToString([]byte(old)),
				State: migration.FilePending,
			})
		}
		if err := v.svc.WriteJournal(&m); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("crash after one write restores all", func(t *testing.T) {
		v := newTestVault(t, files, types)
		edit := plan(v)
		journal(v, "crash-restore", edit)
		first := edit.Files[0]
		v.write(first.Path, newContent(v.read(first.Path), first))

		results, err := v.svc.Recover(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Outcome != migration.RecoveryRestored {
			t.Fatalf("recovery = %#v, want one restored", results)
		}
		for name, want := range files {
			if got := v.read(name); got != want {
				t.Errorf("%s = %q, want restored %q", name, got, want)
			}
		}
		if m := v.journal("crash-restore"); m.State != migration.StateRolledBack {
			t.Errorf("journal state = %s, want rolled-back", m.State)
		}
	})

	t.Run("crash after every write completes", func(t *testing.T) {
		v := newTestVault(t, files, types)
		edit := plan(v)
		journal(v, "crash-complete", edit)
		for _, fe := range edit.Files {
			v.write(fe.Path, newContent(v.read(fe.Path), fe))
		}
		results, err := v.svc.Recover(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Outcome != migration.RecoveryCompleted {
			t.Fatalf("recovery = %#v, want one completed", results)
		}
		for _, fe := range edit.Files {
			doc, err := frontmatter.ParseScalarFields([]byte(v.read(fe.Path)))
			if err != nil {
				t.Fatal(err)
			}
			field, ok := doc.First("type")
			if !ok || field.Value != "Idea" {
				t.Errorf("%s was not left renamed: %q", fe.Path, v.read(fe.Path))
			}
		}
		if m := v.journal("crash-complete"); m.State != migration.StateApplied {
			t.Errorf("journal state = %s, want applied", m.State)
		}
	})

	t.Run("never half applied", func(t *testing.T) {
		v := newTestVault(t, files, types)
		edit := plan(v)
		journal(v, "crash-half", edit)
		first := edit.Files[0]
		v.write(first.Path, newContent(v.read(first.Path), first))
		if _, err := v.svc.Recover(context.Background()); err != nil {
			t.Fatal(err)
		}
		oldCount, newCount := 0, 0
		for _, fe := range edit.Files {
			if v.read(fe.Path) == files[fe.Path] {
				oldCount++
			} else if strings.Contains(v.read(fe.Path), "type: Idea") {
				newCount++
			}
		}
		if oldCount != 0 && newCount != 0 {
			t.Fatalf("half applied: %d old, %d new", oldCount, newCount)
		}
	})
}

func TestApplyCancelRollsBack(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\n---\nA\n",
		"b.md": "---\ntype: Note\n---\nB\n",
	}
	v := newTestVault(t, files, map[string]string{"a.md": "Note", "b.md": "Note"})
	edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m, err := v.svc.Apply(ctx, edit, migration.ApplyOptions{Progress: func(done, total int) {
		if done == 1 {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if m.State != migration.StateRolledBack {
		t.Fatalf("state = %s, want rolled-back", m.State)
	}
	for name, want := range files {
		if got := v.read(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestYAMLEdgeCases(t *testing.T) {
	t.Run("double quoted value keeps its quotes and comment", func(t *testing.T) {
		src := "---\ntype: \"记录\" # 保留注释\ntags: [a]\n---\n正文\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "记录"})
		locs, err := v.svc.References(migration.Symbol{Kind: migration.Type, Name: "记录"})
		if err != nil || len(locs) != 1 {
			t.Fatalf("references = %#v, %v", locs, err)
		}
		if got := src[locs[0].Range.Start:locs[0].Range.End]; got != "记录" {
			t.Fatalf("range slices %q", got)
		}
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "记录"}, "笔记")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(src, "\"记录\"", "\"笔记\"", 1)
		if got := v.read("a.md"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("single quoted value", func(t *testing.T) {
		src := "---\ntype: 'Note'\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), strings.Replace(src, "'Note'", "'Idea'", 1); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("trailing comment", func(t *testing.T) {
		src := "---\ntype: Note # kind\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if edit.Files[0].Old != "Note" {
			t.Fatalf("Old = %q, want Note", edit.Files[0].Old)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), strings.Replace(src, "type: Note", "type: Idea", 1); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("quoted key", func(t *testing.T) {
		src := "---\n\"type\": \"Note\"\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), strings.Replace(src, "\"Note\"", "\"Idea\"", 1); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("CRLF", func(t *testing.T) {
		src := "---\r\ntype: Note\r\nstatus: draft\r\n---\r\nBody\r\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		got := v.read("a.md")
		want := strings.Replace(src, "type: Note", "type: Idea", 1)
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if strings.Count(got, "\r\n") != 5 {
			t.Errorf("CRLF count = %d, want 5: %q", strings.Count(got, "\r\n"), got)
		}
	})

	t.Run("missing value is skipped and reported", func(t *testing.T) {
		src := "---\ntitle: no type here\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if !errors.Is(err, migration.ErrNoReferences) {
			t.Fatalf("error = %v, want migration.ErrNoReferences", err)
		}
		if len(edit.Files) != 0 || len(edit.Skipped) != 1 {
			t.Fatalf("edit = %#v", edit)
		}
		if !errors.Is(edit.Skipped[0].Err, errMissingValue) {
			t.Errorf("skipped error = %v", edit.Skipped[0].Err)
		}
		if got := v.read("a.md"); got != src {
			t.Errorf("file changed: %q", got)
		}
	})

	t.Run("unparseable file is skipped and reported", func(t *testing.T) {
		src := "---\ntype: [unclosed\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if !errors.Is(err, migration.ErrNoReferences) {
			t.Fatalf("error = %v, want migration.ErrNoReferences", err)
		}
		if len(edit.Skipped) != 1 || !errors.Is(edit.Skipped[0].Err, frontmatter.ErrUnparseable) {
			t.Fatalf("skipped = %#v", edit.Skipped)
		}
		if got := v.read("a.md"); got != src {
			t.Errorf("unparseable file was rewritten: %q", got)
		}
	})

	t.Run("duplicate key refuses the plan", func(t *testing.T) {
		src := "---\ntype: Note\ntype: Note\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		_, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if !errors.Is(err, migration.ErrDuplicateKey) {
			t.Fatalf("error = %v, want migration.ErrDuplicateKey", err)
		}
		if got := v.read("a.md"); got != src {
			t.Errorf("file changed: %q", got)
		}
	})

	t.Run("unsafe plain value is refused", func(t *testing.T) {
		src := "---\ntype: Note\n---\nbody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		_, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea #1")
		if !errors.Is(err, migration.ErrUnsafeValue) {
			t.Fatalf("error = %v, want migration.ErrUnsafeValue", err)
		}
		if got := v.read("a.md"); got != src {
			t.Errorf("file changed: %q", got)
		}
	})
}

func TestDiagnostics(t *testing.T) {
	v := newTestVault(t, map[string]string{
		"typed.md":    "---\ntype: Note\n---\n",
		"typeless.md": "---\ntitle: x\n---\n",
		"broken.md":   "---\ntype: [unclosed\n---\n",
		"dup.md":      "---\ntype: Note\ntype: Note\n---\n",
		"links.md":    "---\ntype: Note\n---\n[[missing.md]] [[typed.md]]\n",
	}, map[string]string{"typed.md": "Note", "links.md": "Note"})
	v.idx.links = map[string][]string{"links.md": {"missing.md", "typed.md"}}

	diagnostics, err := v.svc.Diagnostics()
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string][]string)
	for _, d := range diagnostics {
		got[d.Path] = append(got[d.Path], d.Code)
	}
	want := map[string]string{
		"typeless.md": DiagnosticMissingType,
		"broken.md":   DiagnosticUnparseable,
		"dup.md":      DiagnosticDuplicateKey,
		"links.md":    DiagnosticDanglingLink,
	}
	for path, code := range want {
		if !contains(got[path], code) {
			t.Errorf("%s diagnostics = %v, want %s", path, got[path], code)
		}
	}
	if contains(got["links.md"], DiagnosticDanglingLink) && len(got["links.md"]) != 1 {
		t.Errorf("typed link was reported: %v", got["links.md"])
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestDefinitionFromRegistryAndFallback(t *testing.T) {
	v := newTestVault(t, map[string]string{
		"a.md": "---\ntype: Note\n---\n",
	}, map[string]string{"a.md": "Note"})
	registryPath := DefaultRegistryPath
	registrySrc := `{"types":{"Note":{"icon":"note","label":"Note label"}}}`
	v.write(registryPath, registrySrc)
	registry, err := NewFileRegistry(v.fs, registryPath)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := newTestRenamePlanner(testRenameOptions{FS: v.fs, Index: v.idx, Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	def, err := svc.Definition(migration.Symbol{Kind: migration.Type, Name: "Note"})
	if err != nil {
		t.Fatal(err)
	}
	if !def.Declared || def.Label != "Note label" || def.Icon != "note" {
		t.Fatalf("definition = %#v", def)
	}
	if len(def.Locations) != 1 || def.Locations[0].Path != registryPath {
		t.Fatalf("locations = %#v", def.Locations)
	}
	loc := def.Locations[0]
	if got := registrySrc[loc.Range.Start:loc.Range.End]; got != "Note" {
		t.Errorf("registry range slices %q", got)
	}

	fallback, err := v.svc.Definition(migration.Symbol{Kind: migration.Type, Name: "Note"})
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Declared || len(fallback.Locations) != 1 || fallback.Locations[0].Path != "a.md" {
		t.Fatalf("fallback definition = %#v", fallback)
	}
}

func TestPackageHasNoUIImports(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := []string{"github.com/wheregrassdreams/tarn/internal/nativeui", "github.com/wheregrassdreams/tarn/internal/ui"}
	checked := 0
	for _, pkg := range pkgs {
		for name, file := range pkg.Files {
			checked++
			for _, spec := range file.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				for _, prefix := range forbidden {
					if path == prefix || strings.HasPrefix(path, prefix+"/") {
						t.Errorf("%s imports %s; symbols must stay UI-free", name, path)
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no Go files checked")
	}
}

func TestJournalRoundTripAndIDs(t *testing.T) {
	if !migration.ValidID(migration.NewMigrationID()) {
		t.Fatalf("generated id is invalid: %q", migration.NewMigrationID())
	}
	for _, bad := range []string{"", ".", "..", "../evil", "a/b", "a b", strings.Repeat("x", 129)} {
		if migration.ValidID(bad) {
			t.Errorf("migration.ValidID(%q) = true", bad)
		}
	}
	src := "---\ntype: Note\n---\n"
	v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
	m := migration.Migration{Version: migration.JournalVersion, ID: migration.NewMigrationID(), Symbol: migration.Symbol{Kind: migration.Type, Name: "Note"}, NewName: "Idea", State: migration.StatePlanned, CreatedAt: time.Now().UTC()}
	m.Files = []migration.FileRecord{{Path: "a.md", Offset: strings.Index(src, "Note"), Old: "Note", New: "Idea", OldHash: migration.HashBytes([]byte(src)), OldContent: base64.StdEncoding.EncodeToString([]byte(src))}}
	if err := v.svc.WriteJournal(&m); err != nil {
		t.Fatal(err)
	}
	got, err := v.svc.ReadJournal(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(got)
	if !strings.Contains(string(data), `"symbol":{"kind":1,"name":"Note"}`) {
		t.Errorf("journal JSON = %s", data)
	}
	if _, err := v.svc.ReadJournal("missing"); !errors.Is(err, migration.ErrNotFound) {
		t.Errorf("missing journal error = %v", err)
	}
}

type testRenameOptions struct {
	FS         migration.FS
	Index      migration.Index
	Registry   Registry
	JournalDir string
}

func newTestRenamePlanner(opts testRenameOptions) (*typeRenamePlanner, error) {
	return newTypeRenamePlanner(opts.FS, opts.Index, opts.Registry, opts.JournalDir)
}
