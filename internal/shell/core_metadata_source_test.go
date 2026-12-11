package shell

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
)

// The production session must keep satisfying the adapter's narrow port.
var _ coreMetadataSession = (*applicationvault.VaultSession)(nil)

type fakeCoreMetadataSession struct {
	paths     []string
	documents map[string]applicationvault.Document
	reads     []string
}

func (s *fakeCoreMetadataSession) Paths() []string { return append([]string(nil), s.paths...) }

func (s *fakeCoreMetadataSession) Document(path string) (applicationvault.Document, bool) {
	s.reads = append(s.reads, path)
	doc, ok := s.documents[path]
	return doc, ok
}

func TestAppCoreMetadataSourcePathsAreAbsolute(t *testing.T) {
	root := t.TempDir()
	session := &fakeCoreMetadataSession{
		paths: []string{"notes/a.md", "b.md", "notes/a.md", ""},
		documents: map[string]applicationvault.Document{
			"notes/a.md": {Path: "notes/a.md", Source: "alpha", Revision: document.RevisionOf("alpha")},
			"b.md":       {Path: "b.md", Source: "beta", Revision: document.RevisionOf("beta")},
		},
	}
	source := appCoreMetadataSource{session: session, root: root}

	paths := source.Paths()
	want := []string{filepath.Join(root, "notes", "a.md"), filepath.Join(root, "b.md")}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("Paths() = %#v, want %#v", paths, want)
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			t.Fatalf("Paths() entry %q is not absolute", path)
		}
	}

	candidates := document.CollectCoreMetadataCandidates(source)
	if len(candidates) != 2 {
		t.Fatalf("candidate count = %d, want 2: %+v", len(candidates), candidates)
	}
	if candidates[0].Path != want[0] || candidates[0].Source != "alpha" || candidates[0].Revision != document.RevisionOf("alpha") {
		t.Fatalf("first candidate = %+v", candidates[0])
	}
	if candidates[1].Path != want[1] || candidates[1].Source != "beta" || candidates[1].Revision != document.RevisionOf("beta") {
		t.Fatalf("second candidate = %+v", candidates[1])
	}
	for _, candidate := range candidates {
		if !filepath.IsAbs(candidate.Path) {
			t.Fatalf("candidate path %q is not absolute", candidate.Path)
		}
	}
	// Reading stays keyed by vault-relative paths, matching the document port.
	if wantReads := []string{"notes/a.md", "b.md"}; !reflect.DeepEqual(session.reads, wantReads) {
		t.Fatalf("ReadDocument calls = %#v, want %#v", session.reads, wantReads)
	}
}

func TestAppCoreMetadataSourceKeepsAbsoluteEntries(t *testing.T) {
	root := t.TempDir()
	absolute := filepath.Join(root, "existing.md")
	session := &fakeCoreMetadataSession{
		paths:     []string{"notes/a.md", absolute},
		documents: map[string]applicationvault.Document{},
	}
	source := appCoreMetadataSource{session: session, root: root}

	paths := source.Paths()
	want := []string{filepath.Join(root, "notes", "a.md"), absolute}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("Paths() = %#v, want %#v", paths, want)
	}
}

func TestAppCoreMetadataSourceWithoutAbsoluteRootYieldsNoCandidates(t *testing.T) {
	session := &fakeCoreMetadataSession{
		paths: []string{"notes/a.md"},
		documents: map[string]applicationvault.Document{
			"notes/a.md": {Source: "alpha", Revision: document.RevisionOf("alpha")},
		},
	}
	for _, root := range []string{"", ".", "vault"} {
		source := appCoreMetadataSource{session: session, root: root}
		if paths := source.Paths(); len(paths) != 0 {
			t.Fatalf("root %q: Paths() = %#v, want none", root, paths)
		}
		if candidates := document.CollectCoreMetadataCandidates(source); len(candidates) != 0 {
			t.Fatalf("root %q: candidates = %#v, want none", root, candidates)
		}
	}
}

func TestAppCoreMetadataSourceDropsEscapingPaths(t *testing.T) {
	root := t.TempDir()
	session := &fakeCoreMetadataSession{
		paths: []string{"../escaped.md", "notes/a.md"},
		documents: map[string]applicationvault.Document{
			"../escaped.md": {Source: "escaped", Revision: document.RevisionOf("escaped")},
			"notes/a.md":    {Source: "alpha", Revision: document.RevisionOf("alpha")},
		},
	}
	source := appCoreMetadataSource{session: session, root: root}

	candidates := document.CollectCoreMetadataCandidates(source)
	if len(candidates) != 1 {
		t.Fatalf("candidate count = %d, want 1: %+v", len(candidates), candidates)
	}
	if candidates[0].Path != filepath.Join(root, "notes", "a.md") || candidates[0].Source != "alpha" {
		t.Fatalf("candidate = %+v", candidates[0])
	}

	onlyEscape := appCoreMetadataSource{session: &fakeCoreMetadataSession{
		paths: []string{"../escaped.md"},
		documents: map[string]applicationvault.Document{
			"../escaped.md": {Source: "escaped", Revision: document.RevisionOf("escaped")},
		},
	}, root: root}
	if candidates := document.CollectCoreMetadataCandidates(onlyEscape); len(candidates) != 0 {
		t.Fatalf("escaping candidates = %#v, want none", candidates)
	}
}
