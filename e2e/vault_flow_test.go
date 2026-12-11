//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/document"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/platform"
	"github.com/wheregrassdreams/tarn/search"
	appvault "github.com/wheregrassdreams/tarn/vault"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
)

const alphaSource = `---
type: project
tags: [alpha, pilot]
---
# Alpha Note

The only needle lives in this paragraph.
`

// inProcessSearchReconciler is the test-side implementation of the public
// SearchReconciler port. Production spawns a short-lived worker here; the e2e
// seat keeps reconciliation in process so the test does not re-exec itself.
type inProcessSearchReconciler struct {
	store appvault.SearchIndexStore
}

func (r inProcessSearchReconciler) OpenAndReconcile(ctx context.Context, root string, corpus search.Corpus) (*search.Index, error) {
	index, err := r.store.Open(root)
	if err != nil {
		return nil, err
	}
	if err := index.ReconcileCorpus(ctx, corpus); err != nil {
		_ = index.Close()
		return nil, err
	}
	return index, nil
}

func (r inProcessSearchReconciler) Reconcile(ctx context.Context, root string, current *search.Index, corpus search.Corpus) (*search.Index, error) {
	if current == nil {
		return r.OpenAndReconcile(ctx, root, corpus)
	}
	if err := current.ReconcileCorpus(ctx, corpus); err != nil {
		return current, err
	}
	return current, nil
}

// TestVaultSessionFlow exercises the shipped vault session composition on a
// real temporary directory: index, catalog, search, document reads, query
// results, and a repository save followed by a refresh.
func TestVaultSessionFlow(t *testing.T) {
	root := t.TempDir()
	notesDir := filepath.Join(root, "notes")
	if err := os.MkdirAll(notesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	alphaPath := filepath.Join(notesDir, "alpha.md")
	if err := os.WriteFile(alphaPath, []byte(alphaSource), 0o644); err != nil {
		t.Fatal(err)
	}

	cacheRoot := t.TempDir()
	searchStore, err := platform.NewVaultSearchStore(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	session, err := appvault.NewVaultSession(root, appvault.SessionDependencies{
		NewIndex: func(root string) (appvault.IndexPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultindex.New(source), nil
		},
		NewCatalog: func(root string) (appvault.CatalogPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultfiles.New(source), nil
		},
		// This scenario drives invalidations explicitly through Refresh, so it
		// opts out of OS watch notifications for deterministic results.
		NewWatcher:       func(string) (appvault.WatcherPort, error) { return nil, nil },
		SearchReconciler: inProcessSearchReconciler{store: searchStore},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	select {
	case <-session.Ready():
	case <-time.After(15 * time.Second):
		t.Fatal("vault session did not become ready")
	}
	if snapshot := session.Snapshot(); !snapshot.Ready || !snapshot.CatalogReady || !snapshot.SearchAvailable || snapshot.Error != "" {
		t.Fatalf("startup snapshot = %+v", snapshot)
	}

	doc, ok := session.Document("notes/alpha.md")
	if !ok {
		t.Fatal("Document(notes/alpha.md) was not indexed")
	}
	if doc.Title != "Alpha Note" {
		t.Fatalf("Title = %q, want Alpha Note", doc.Title)
	}
	if doc.Type != doctypes.NoteType("project") {
		t.Fatalf("Type = %q, want project", doc.Type)
	}
	if got, want := doc.Properties.List("tags"), []string{"alpha", "pilot"}; !slices.Equal(got, want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}
	if !slices.Contains(session.Paths(), "notes/alpha.md") {
		t.Fatalf("Paths() = %v, want notes/alpha.md", session.Paths())
	}

	token, err := session.Query(appvault.QueryRequest{Text: "needle", Literal: true, ActivePath: "", ActiveSource: ""})
	if err != nil {
		t.Fatal(err)
	}
	completed := waitResult(t, session.Results(), func(result appvault.Result) bool {
		return result.Kind == appvault.QueryCompleted && result.Snapshot.Search.Token == token
	})
	if completed.Err != nil {
		t.Fatalf("query completed with error: %v", completed.Err)
	}
	hits := completed.Snapshot.Search.Hits
	if !slices.ContainsFunc(hits, func(hit search.Hit) bool { return hit.Path == "notes/alpha.md" }) {
		t.Fatalf("query hits = %+v, want notes/alpha.md", hits)
	}

	// Use the public repository for a real write, then let the session observe
	// it through its public Refresh seam.
	repository := platform.NewDocumentStore(filepath.Join(root, ".document-store"))
	betaPath := filepath.Join(notesDir, "beta.md")
	record := document.NewRecord(betaPath, "# Beta\n\nSaved through document.Repository.\n", "")
	revision, err := repository.Save(record.Path, record.Source, "")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := repository.Read(betaPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Source != record.Source || saved.Revision != revision {
		t.Fatalf("round trip = %+v revision %q, want %q / %q", saved, saved.Revision, record.Source, revision)
	}
	onDisk, err := os.ReadFile(betaPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != record.Source {
		t.Fatalf("disk = %q, want %q", onDisk, record.Source)
	}

	if err := session.Refresh(betaPath); err != nil {
		t.Fatal(err)
	}
	refreshed := waitResult(t, session.Results(), func(result appvault.Result) bool {
		return result.Kind == appvault.FilesRefreshed
	})
	if refreshed.Err != nil {
		t.Fatalf("refresh completed with error: %v", refreshed.Err)
	}
	if _, ok := session.Document("notes/beta.md"); !ok {
		t.Fatalf("notes/beta.md is not visible after Refresh; changed = %v", refreshed.Changed)
	}

	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
}

func waitResult(t *testing.T, results <-chan appvault.Result, match func(appvault.Result) bool) appvault.Result {
	t.Helper()
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case result, ok := <-results:
			if !ok {
				t.Fatal("vault session results closed before the expected result")
			}
			if match(result) {
				return result
			}
		case <-timeout.C:
			t.Fatal("timed out waiting for vault session result")
		}
	}
}

var _ appvault.SearchReconciler = inProcessSearchReconciler{}
