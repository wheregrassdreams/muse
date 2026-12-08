package migration

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

func buildSingleEdit(t *testing.T, root, rel, oldType, newType string) WorkspaceEdit {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := frontmatter.ParseScalarFields(src)
	if err != nil {
		t.Fatal(err)
	}
	field, ok := doc.First("type")
	if !ok || !field.Ranged {
		t.Fatalf("missing ranged type in %s", rel)
	}
	return WorkspaceEdit{
		Symbol:  Symbol{Kind: Type, Name: oldType},
		NewName: newType,
		Files: []FileEdit{{
			Path:       rel,
			Offset:     field.Start,
			Old:        oldType,
			New:        newType,
			BeforeHash: HashBytes(src),
		}},
	}
}

func TestEngineApplyAndUndoRestoresBytes(t *testing.T) {
	root := t.TempDir()
	orig := "---\ntype: Project\n---\nBody\n"
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	eng, err := NewEngine(EngineOptions{FS: mustDirFS(t, root)})
	if err != nil {
		t.Fatal(err)
	}
	edit := buildSingleEdit(t, root, "a.md", "Project", "Initiative")
	mig, err := eng.Apply(context.Background(), edit, ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if mig.State != StateApplied {
		t.Fatalf("State = %s, want applied", mig.State)
	}
	if _, err := eng.Undo(mig.ID); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "a.md"))
	if string(got) != orig {
		t.Fatalf("after Undo = %q, want %q", got, orig)
	}
}

type failingFS struct {
	FS
	failPath string
}

func (f failingFS) WriteFile(rel string, data []byte) error {
	if rel == f.failPath {
		return errors.New("injected write error")
	}
	return f.FS.WriteFile(rel, data)
}

func TestEngineWriteFailureRollsBack(t *testing.T) {
	root := t.TempDir()
	aOrig, bOrig := "---\ntype: Project\n---\nA\n", "---\ntype: Project\n---\nB\n"
	_ = os.WriteFile(filepath.Join(root, "a.md"), []byte(aOrig), 0o644)
	_ = os.WriteFile(filepath.Join(root, "b.md"), []byte(bOrig), 0o644)
	eng, err := NewEngine(EngineOptions{FS: failingFS{FS: mustDirFS(t, root), failPath: "b.md"}})
	if err != nil {
		t.Fatal(err)
	}
	eA := buildSingleEdit(t, root, "a.md", "Project", "Initiative")
	eB := buildSingleEdit(t, root, "b.md", "Project", "Initiative")
	edit := WorkspaceEdit{Symbol: eA.Symbol, NewName: eA.NewName, Files: append(eA.Files, eB.Files...)}
	if _, err := eng.Apply(context.Background(), edit, ApplyOptions{}); err == nil {
		t.Fatal("expected Apply to fail")
	}
	gotA, _ := os.ReadFile(filepath.Join(root, "a.md"))
	if string(gotA) != aOrig {
		t.Fatalf("a.md not rolled back: %q", gotA)
	}
}

func TestEngineCancelRollsBack(t *testing.T) {
	root := t.TempDir()
	orig := "---\ntype: Project\n---\nA\n"
	_ = os.WriteFile(filepath.Join(root, "a.md"), []byte(orig), 0o644)
	eng, err := NewEngine(EngineOptions{FS: mustDirFS(t, root)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	edit := buildSingleEdit(t, root, "a.md", "Project", "Initiative")
	if _, err := eng.Apply(ctx, edit, ApplyOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Apply err = %v, want context.Canceled", err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "a.md"))
	if string(got) != orig {
		t.Fatalf("a.md modified after cancel: %q", got)
	}
}

func TestEngineRecoverInterruptedJournal(t *testing.T) {
	root := t.TempDir()
	orig := "---\ntype: Project\n---\nA\n"
	_ = os.WriteFile(filepath.Join(root, "a.md"), []byte(orig), 0o644)
	eng, err := NewEngine(EngineOptions{FS: mustDirFS(t, root)})
	if err != nil {
		t.Fatal(err)
	}
	edit := buildSingleEdit(t, root, "a.md", "Project", "Initiative")
	f := edit.Files[0]
	mig := &Migration{
		Version: JournalVersion,
		ID:      "20260101T000000Z-00000001",
		State:   StateApplying,
		Symbol:  edit.Symbol,
		NewName: edit.NewName,
		Files: []FileRecord{{
			Path:       f.Path,
			Offset:     f.Offset,
			Old:        f.Old,
			New:        f.New,
			OldHash:    f.BeforeHash,
			OldContent: base64.StdEncoding.EncodeToString([]byte(orig)),
			State:      FilePending,
		}},
	}
	if err := eng.WriteJournal(mig); err != nil {
		t.Fatal(err)
	}
	recovered, err := eng.Recover(context.Background())
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(recovered) != 1 || recovered[0].Outcome != RecoveryRestored {
		t.Fatalf("recovered = %+v, want 1 RecoveryRestored", recovered)
	}
}

func mustDirFS(t *testing.T, root string) FS {
	t.Helper()
	fs, err := NewDirFS(root)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}
