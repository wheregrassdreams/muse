package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	documentapp "github.com/wheregrassdreams/tarn/document"
)

// fakeSessionSource reports the paths it owns and the editors that hold them,
// so the reconcile test can pin every route: a note one session holds mutates
// through that session's source, a note two sessions hold is refused, an
// unopened note goes through the store.
type fakeSessionSource struct {
	owned  map[string][]documentapp.MetadataSource
	mutate []string
}

func newFakeSessionSource(owned ...string) *fakeSessionSource {
	source := &fakeSessionSource{owned: map[string][]documentapp.MetadataSource{}}
	for _, path := range owned {
		source.owned[path] = append(source.owned[path], &fakeMetadataSource{session: source})
	}
	return source
}

func (f *fakeSessionSource) MetadataEditors(absPath string) []documentapp.MetadataSource {
	return f.owned[absPath]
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
	session := newFakeSessionSource(openPath)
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

// A path entry with no session and no store is refused; the store route alone
// is never asked to guess about a note it cannot write.
func TestNotePropertyWithoutStoreOrSessionIsRefused(t *testing.T) {
	root := t.TempDir()
	n := NewNoteProperties(nil, nil)
	if err := n.SetProperty(root, filepath.Join(root, "note.md"), "type", "x"); err == nil {
		t.Fatal("a mutation without a store or a session was accepted")
	}
}

// A note held in two path forms is one note held twice: the reconcile refuses
// it instead of silently writing one session and leaving the other stale.
func TestNotePropertyRefusesAmbiguousOwnership(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: note\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session := newFakeSessionSource(notePath, filepath.Join(root, ".", "note.md"))
	n := NewNoteProperties(NewFileOperations(&localFileSystem{}), session)

	if err := n.SetProperty(root, notePath, "type", "project"); err == nil {
		t.Fatal("an ambiguously owned note was mutated")
	}
	if got, _ := os.ReadFile(notePath); strings.Contains(string(got), "project") {
		t.Fatal("an ambiguous note's file was written")
	}
}

// The pinned entry always rides the given session, whatever the path entry
// would have resolved, and never touches the file.
func TestNotePropertyPinnedSessionMutation(t *testing.T) {
	root := t.TempDir()
	notePath := filepath.Join(root, "note.md")
	if err := os.WriteFile(notePath, []byte("---\ntype: note\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session := newFakeSessionSource()
	n := NewNoteProperties(NewFileOperations(&localFileSystem{}), session)
	editor := &fakeMetadataSource{session: session, source: "---\ntype: note\n---\nBody.\n"}
	session.owned["pinned"] = []documentapp.MetadataSource{editor}

	if err := n.SetPropertyIn(editor, "status", "done"); err != nil {
		t.Fatal(err)
	}
	if len(session.mutate) != 1 || !strings.Contains(session.mutate[0], "done") {
		t.Fatalf("the pinned session was not mutated: %q", session.mutate)
	}
	if got, _ := os.ReadFile(notePath); strings.Contains(string(got), "done") {
		t.Fatal("a pinned mutation reached the file behind the session")
	}
	if err := n.SetPropertyIn(nil, "status", "done"); err == nil {
		t.Fatal("a pinned mutation without a session was accepted")
	}
}

// The path entry's add and delete go through the store for an unopened note
// and author the kind the caller asked for.
func TestNotePropertyAddAndDeleteByPath(t *testing.T) {
	root := t.TempDir()
	closedPath := filepath.Join(root, "closed.md")
	openPath := filepath.Join(root, "open.md")
	for path, body := range map[string]string{closedPath: "Body.\n", openPath: "Body.\n"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	session := newFakeSessionSource(openPath)
	n := NewNoteProperties(NewFileOperations(&localFileSystem{}), session)

	// The store route writes an unopened note's file directly.
	if err := n.AddProperty(root, closedPath, "status", "draft", documentapp.PropertyText); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(closedPath)
	if !strings.Contains(string(got), "draft") {
		t.Fatalf("the added property did not reach the file: %q", got)
	}
	if err := n.DeleteProperty(root, closedPath, "status"); err != nil {
		t.Fatal(err)
	}
	if got, _ = os.ReadFile(closedPath); strings.Contains(string(got), "status") {
		t.Fatalf("the deleted property is still on disk: %q", got)
	}
	// The session route answers the same mutators for a held note.
	if err := n.AddProperty(root, openPath, "status", "done", documentapp.PropertyText); err != nil {
		t.Fatal(err)
	}
	if len(session.mutate) != 1 {
		t.Fatalf("the held note was not routed to its session: %q", session.mutate)
	}
	if err := n.DeleteProperty(root, openPath, "status"); err != nil {
		t.Fatal(err)
	}
	if len(session.mutate) != 2 {
		t.Fatalf("the held note's delete did not ride its session: %q", session.mutate)
	}
}

// The pinned add and delete mirror their path counterparts through the
// session's own transaction.
func TestNotePropertyAddAndDeletePinned(t *testing.T) {
	session := newFakeSessionSource()
	n := NewNoteProperties(NewFileOperations(&localFileSystem{}), session)
	editor := &fakeMetadataSource{session: session, source: "---\nstatus: draft\n---\nBody.\n"}
	session.owned["pinned"] = []documentapp.MetadataSource{editor}

	if err := n.AddPropertyIn(editor, "tags", "work", documentapp.PropertyList); err != nil {
		t.Fatal(err)
	}
	if len(session.mutate) != 1 || !strings.Contains(session.mutate[0], "work") {
		t.Fatalf("the pinned add did not author a list through the session: %q", session.mutate)
	}
	if err := n.DeletePropertyIn(editor, "status"); err != nil {
		t.Fatal(err)
	}
	if len(session.mutate) != 2 || strings.Contains(session.mutate[1], "status") {
		t.Fatalf("the pinned delete did not ride the session: %q", session.mutate)
	}
	if err := n.DeletePropertyIn(nil, "status"); err == nil {
		t.Fatal("a pinned delete without a session was accepted")
	}
}
