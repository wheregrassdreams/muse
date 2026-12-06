package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	documentapp "muse/application/document"
)

// fakeSessionSource reports the one path it owns, so the reconcile test can
// pin both routes: a note a session holds mutates through the session's
// source, an unopened note through the store.
type fakeSessionSource struct {
	owned  string
	mutate []string
}

func (f *fakeSessionSource) MetadataEditor(absPath string) (documentapp.MetadataSource, bool) {
	if absPath == f.owned {
		return &fakeMetadataSource{session: f}, true
	}
	return nil, false
}

type fakeMetadataSource struct {
	session *fakeSessionSource
	source  string
}

func (f *fakeMetadataSource) Source() string { return f.source }
func (f *fakeMetadataSource) ReplaceUser(source string) error {
	f.source = source
	f.session.mutate = append(f.session.mutate, source)
	return nil
}

func TestNotePropertyReconcileRoutesByOwnership(t *testing.T) {
	root := t.TempDir()
	openPath := filepath.Join(root, "open.md")
	closedPath := filepath.Join(root, "closed.md")
	for path, body := range map[string]string{
		openPath:   "---\ntype: note\n---\n\nBody.\n",
		closedPath: "---\ntype: note\n---\n\nBody.\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	session := &fakeSessionSource{owned: openPath}
	n := NewNoteProperties(NewFileOperations(&localFileSystem{}), session)

	if err := n.SetProperty(root, openPath, "archived", "true"); err != nil {
		t.Fatal(err)
	}
	// The session route: the file on disk is untouched — the session's
	// autosave owns when the bytes land.
	if got, _ := os.ReadFile(openPath); string(got) != "---\ntype: note\n---\n\nBody.\n" {
		t.Fatalf("the open note's file was written behind its session: %q", got)
	}
	if len(session.mutate) != 1 || session.mutate[0] == "---\ntype: note\n---\n\nBody.\n" {
		t.Fatalf("the session source was not mutated: %q", session.mutate)
	}

	if err := n.SetProperty(root, closedPath, "type", "project"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(closedPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "project") {
		t.Fatalf("the unopened note did not gain the type: %q", got)
	}

	// Outside the vault is refused before anything is read.
	if err := n.SetProperty(root, filepath.Join(root, "..", "elsewhere.md"), "type", "x"); err == nil {
		t.Fatal("a path outside the vault was accepted")
	}
}
