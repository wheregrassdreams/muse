package vault_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/platform"
	"github.com/wheregrassdreams/tarn/search"
	appvault "github.com/wheregrassdreams/tarn/vault"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
)

type sessionTestWatcher struct {
	events chan vaultwatch.Event
	once   sync.Once
	mu     sync.Mutex
	closed int
}

type blockingCatalog struct {
	appvault.CatalogPort
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

type inProcessSearchReconciler struct{ store appvault.SearchIndexStore }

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
	return current, current.ReconcileCorpus(ctx, corpus)
}

func (c *blockingCatalog) Paths() []string {
	c.once.Do(func() { close(c.entered) })
	<-c.release
	return c.CatalogPort.Paths()
}

func newSessionTestWatcher() *sessionTestWatcher {
	return &sessionTestWatcher{events: make(chan vaultwatch.Event, 16)}
}

func (w *sessionTestWatcher) Events() <-chan vaultwatch.Event { return w.events }
func (w *sessionTestWatcher) WatchFile(string) error          { return nil }
func (w *sessionTestWatcher) Close() error {
	w.once.Do(func() {
		w.mu.Lock()
		w.closed++
		w.mu.Unlock()
		close(w.events)
	})
	return nil
}

func (w *sessionTestWatcher) closeCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

func sessionTestDependencies(t *testing.T, watcher *sessionTestWatcher) appvault.SessionDependencies {
	t.Helper()
	cache, err := platform.NewVaultSearchStore(filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	return appvault.SessionDependencies{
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
		NewWatcher:       func(string) (appvault.WatcherPort, error) { return watcher, nil },
		SearchReconciler: inProcessSearchReconciler{store: cache},
	}
}

func TestSessionExposesCatalogChildrenAndEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes", "child.md"), []byte("# Child"), 0o600); err != nil {
		t.Fatal(err)
	}
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })

	entries := session.Children("")
	want := []vaultfiles.Entry{{Path: "empty", Kind: vaultfiles.EntryDirectory}, {Path: "notes", Kind: vaultfiles.EntryDirectory}}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("root children = %+v, want %+v", entries, want)
	}
	if got := session.Children("notes"); !reflect.DeepEqual(got, []vaultfiles.Entry{{Path: "notes/child.md", Kind: vaultfiles.EntryRegular}}) {
		t.Fatalf("notes children = %+v", got)
	}
	if got, ok := session.Entry("notes"); !ok || got.Kind != vaultfiles.EntryDirectory {
		t.Fatalf("notes entry = %+v, %v", got, ok)
	}
}

func waitSession(t *testing.T, session *appvault.VaultSession, predicate func(appvault.SessionSnapshot) bool) appvault.SessionSnapshot {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		snapshot := session.Snapshot()
		if predicate(snapshot) {
			return snapshot
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for session state: %+v", session.Snapshot())
	return appvault.SessionSnapshot{}
}

func TestSessionStartsRefreshesQueriesAndCloses(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "A.md"), []byte("# Alpha\n\nunique-needle [[B]]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "B.md"), []byte("# Beta\n\nBack to [[A]]"), 0o644); err != nil {
		t.Fatal(err)
	}
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	ready := waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })
	if ready.Error != "" || !ready.SearchAvailable || len(session.Paths()) != 2 {
		t.Fatalf("initial session snapshot = %+v paths=%v", ready, session.Paths())
	}
	if err := session.OpenLinks("B.md"); err != nil {
		t.Fatal(err)
	}
	links := session.Snapshot()
	if len(links.Incoming) != 1 || !links.LinksOpen {
		t.Fatalf("incoming links = %+v", links)
	}
	links.Incoming[0].Source = "mutated"
	if got := session.Snapshot().Incoming[0].Source; got == "mutated" {
		t.Fatal("appvault.Snapshot exposed mutable link storage")
	}

	token, err := session.Query(appvault.QueryRequest{Text: "unique-needle", Literal: false, ActivePath: filepath.Join(root, "A.md"), ActiveSource: "# Alpha\n\nunique-needle [[B]]"})
	if err != nil {
		t.Fatal(err)
	}
	queried := waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool {
		return !snapshot.Search.Busy && snapshot.Search.Token == token
	})
	if queried.Search.Error != "" || len(queried.Search.Hits) != 1 || queried.Search.Hits[0].Path != "A.md" {
		t.Fatalf("query snapshot = %+v", queried.Search)
	}

	if err := session.ApplyActiveDocument(filepath.Join(root, "A.md"), "# Renamed\n\nlive-buffer-token [[B]]"); err != nil {
		t.Fatal(err)
	}
	if title, source, ok := session.NoteContent("A.md"); !ok || title != "Renamed" || source != "# Renamed\n\nlive-buffer-token [[B]]" {
		t.Fatalf("applied active document = %q %q %t", title, source, ok)
	}

	newPath := filepath.Join(root, "C.md")
	if err := os.WriteFile(newPath, []byte("# Gamma"), 0o644); err != nil {
		t.Fatal(err)
	}
	watcher.events <- vaultwatch.Event{Path: newPath, Kind: vaultwatch.Changed}
	waitSession(t, session, func(appvault.SessionSnapshot) bool {
		for _, path := range session.Paths() {
			if path == "C.md" {
				return true
			}
		}
		return false
	})
	if err := session.Refresh("C.md"); err != nil {
		t.Fatalf("manual refresh: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "D.md"), []byte("# Delta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh("D.md"); err != nil {
		t.Fatalf("manual relative refresh: %v", err)
	}
	waitSession(t, session, func(appvault.SessionSnapshot) bool {
		for _, path := range session.Paths() {
			if path == "D.md" {
				return true
			}
		}
		return false
	})
	if err := os.Remove(filepath.Join(root, "B.md")); err != nil {
		t.Fatal(err)
	}
	watcher.events <- vaultwatch.Event{Path: filepath.Join(root, "B.md"), Kind: vaultwatch.Removed, Deleted: true}
	waitSession(t, session, func(appvault.SessionSnapshot) bool {
		_, ok := session.Document("B.md")
		return !ok
	})

	nestedPath := filepath.Join(root, "nested", "child.md")
	if err := os.MkdirAll(filepath.Dir(nestedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedPath, []byte("# Child\n\nchild-only-token"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(nestedPath); err != nil {
		t.Fatal(err)
	}
	waitSession(t, session, func(appvault.SessionSnapshot) bool {
		_, ok := session.Document("nested/child.md")
		return ok
	})
	if err := os.RemoveAll(filepath.Dir(nestedPath)); err != nil {
		t.Fatal(err)
	}
	watcher.events <- vaultwatch.Event{Path: filepath.Join(root, "nested"), Kind: vaultwatch.Removed, Deleted: true}
	waitFilesRefreshed(t, session, "nested")
	removed, err := session.Query(appvault.QueryRequest{Text: "child-only-token", Literal: false, ActivePath: "", ActiveSource: ""})
	if err != nil {
		t.Fatal(err)
	}
	removedSnapshot := waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool {
		return snapshot.Search.Token == removed && !snapshot.Search.Busy
	})
	if len(removedSnapshot.Search.Hits) != 0 {
		t.Fatalf("deleted subtree remained in search index: %+v", removedSnapshot.Search.Hits)
	}

	if err := session.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	if watcher.closeCount() != 1 {
		t.Fatalf("watcher closed %d times", watcher.closeCount())
	}
	if _, err := session.Query(appvault.QueryRequest{Text: "after-close", Literal: false, ActivePath: "", ActiveSource: ""}); !errors.Is(err, appvault.ErrSessionClosed) {
		t.Fatalf("query after close error = %v", err)
	}
	if err := session.CloseLinks(); !errors.Is(err, appvault.ErrSessionClosed) {
		t.Fatalf("CloseLinks after close error = %v", err)
	}
	drainDeadline := time.After(time.Second)
	for {
		select {
		case _, ok := <-session.Results():
			if !ok {
				return
			}
		case <-drainDeadline:
			t.Fatal("results channel did not close after Close")
		}
	}
}

func TestSessionQueryCapsAndOrdersMatchingNotes(t *testing.T) {
	root := t.TempDir()
	notesDir := filepath.Join(root, "Notes")
	if err := os.MkdirAll(notesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 512; n++ {
		path := filepath.Join(notesDir, fmt.Sprintf("%04d.md", n))
		if err := os.WriteFile(path, []byte("oldqueueprobe latestqueueprobe"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })

	token, err := session.Query(appvault.QueryRequest{Text: "latestqueueprobe", Literal: true, ActivePath: "", ActiveSource: ""})
	if err != nil {
		t.Fatal(err)
	}
	result := waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool {
		return snapshot.Search.Token == token && !snapshot.Search.Busy
	})
	if result.Search.Error != "" {
		t.Fatalf("query failed: %s", result.Search.Error)
	}
	if got := len(result.Search.Hits); got != 500 {
		t.Fatalf("query returned %d hits, want capped result count %d", got, 500)
	}
	for n, hit := range result.Search.Hits {
		want := fmt.Sprintf("Notes/%04d.md", n)
		if hit.Path != want {
			t.Fatalf("hit %d path = %q, want deterministic path order %q", n, hit.Path, want)
		}
	}
}

func waitFilesRefreshed(t *testing.T, session *appvault.VaultSession, changedPath string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case result, ok := <-session.Results():
			if !ok {
				t.Fatal("session closed before file refresh result")
			}
			if result.Kind == appvault.FilesRefreshed {
				for _, path := range result.Changed {
					if filepath.Base(path) == changedPath || strings.HasSuffix(filepath.ToSlash(path), "/"+changedPath) {
						return
					}
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for appvault.FilesRefreshed(%q); snapshot=%+v", changedPath, session.Snapshot())
		}
	}
}

func TestSessionQueryTokensAndLatestResultChannel(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# Searchable\n\nalpha beta gamma"), 0o644); err != nil {
		t.Fatal(err)
	}
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })
	first, err := session.Query(appvault.QueryRequest{Text: "alpha", Literal: false, ActivePath: "", ActiveSource: ""})
	if err != nil {
		t.Fatal(err)
	}
	second, err := session.Query(appvault.QueryRequest{Text: "gamma", Literal: true, ActivePath: "", ActiveSource: ""})
	if err != nil {
		t.Fatal(err)
	}
	if second <= first {
		t.Fatalf("query token did not advance: first=%d second=%d", first, second)
	}
	result := waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool {
		return snapshot.Search.Token == second && !snapshot.Search.Busy
	})
	if result.Search.Query != "gamma" || !result.Search.Literal || len(result.Search.Hits) != 1 {
		t.Fatalf("latest query state = %+v", result.Search)
	}
	if len(session.Results()) > 1 {
		t.Fatalf("result channel exceeded its latest-only capacity: %d", len(session.Results()))
	}
}

func TestSessionCloseWaitsForInFlightPublicOperation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# Note"), 0o644); err != nil {
		t.Fatal(err)
	}
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })
	var blocked *blockingCatalog
	session.SetCatalogForTest(func(c appvault.CatalogPort) appvault.CatalogPort {
		blocked = &blockingCatalog{CatalogPort: c, entered: make(chan struct{}), release: make(chan struct{})}
		return blocked
	})
	operationDone := make(chan struct{})
	go func() {
		defer close(operationDone)
		_ = session.Paths()
	}()
	select {
	case <-blocked.entered:
	case <-time.After(time.Second):
		t.Fatal("public operation did not enter catalog")
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- session.Close() }()
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned before public operation finished: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(blocked.release)
	select {
	case <-operationDone:
	case <-time.After(time.Second):
		t.Fatal("public operation did not finish")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not finish after public operation")
	}
}

func TestSessionDocumentProjectsThePublicEntity(t *testing.T) {
	root := t.TempDir()
	source := "---\ntype: project\ntags: [work, urgent]\ncreated_at: 2026-01-02\nupdated_at: 2026-02-03\narchived: true\n---\n# Note\n\nBody\n"
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })

	doc, ok := session.Document("note.md")
	if !ok {
		t.Fatal("note.md not projected")
	}
	if doc.Type != "project" || doc.Title != "Note" || !doc.Archived {
		t.Fatalf("document = %+v", doc)
	}
	if doc.CreatedAt != "2026-01-02" || doc.UpdatedAt != "2026-02-03" || doc.Revision == "" {
		t.Fatalf("document lifecycle = %+v", doc)
	}
	if got, want := doc.Properties.List("tags"), []string{"work", "urgent"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Properties.List(tags) = %v, want %v", got, want)
	}
	if got, want := doc.Body(), "# Note\n\nBody\n"; got != want {
		t.Fatalf("Body() = %q, want %q", got, want)
	}
	if _, status := session.Lookup("note.md"); status != appvault.LookupReady {
		t.Fatalf("Lookup ready status = %v", status)
	}
	if _, status := session.Lookup("missing.md"); status != appvault.LookupMissing {
		t.Fatalf("Lookup missing status = %v", status)
	}
	var cold *appvault.VaultSession
	if _, status := cold.Lookup("note.md"); status != appvault.LookupNotReady {
		t.Fatalf("nil session status = %v", status)
	}
}

func TestSessionReadyClosesAfterStartupSettles(t *testing.T) {
	root := t.TempDir()
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	select {
	case <-session.Ready():
	case <-time.After(8 * time.Second):
		t.Fatal("Ready() did not close after startup settled")
	}
	if !session.Snapshot().Ready {
		t.Fatalf("startup settled without a ready snapshot: %+v", session.Snapshot())
	}
	select {
	case <-session.Ready():
	default:
		t.Fatal("Ready() returned an open channel after it closed once")
	}
}

func TestSessionReadyClosesWhenCloseInterruptsStartup(t *testing.T) {
	root := t.TempDir()
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	session, err := appvault.NewVaultSession(root, appvault.SessionDependencies{
		NewIndex: func(string) (appvault.IndexPort, error) {
			enteredOnce.Do(func() { close(entered) })
			<-release
			return nil, nil
		},
		NewCatalog: func(string) (appvault.CatalogPort, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("startup did not enter the index factory")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- session.Close() }()
	select {
	case <-session.Ready():
	case <-time.After(2 * time.Second):
		unblock()
		t.Fatal("Ready() stayed open while Close interrupted startup")
	}
	unblock()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not finish after startup was released")
	}
}

func TestNilSessionReadyIsClosed(t *testing.T) {
	var session *appvault.VaultSession
	select {
	case <-session.Ready():
	case <-time.After(time.Second):
		t.Fatal("nil session Ready() blocked")
	}
}

// TestSessionResultMergesSlowConsumerChanges leaves the result channel unread
// across two publications. The one result the consumer finally reads must
// carry both changed documents and the newest snapshot.
func TestSessionResultMergesSlowConsumerChanges(t *testing.T) {
	root := t.TempDir()
	paths := []string{filepath.Join(root, "a.md"), filepath.Join(root, "b.md")}
	for index, path := range paths {
		if err := os.WriteFile(path, []byte(fmt.Sprintf("# Note %d", index)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	watcher := newSessionTestWatcher()
	session, err := appvault.NewVaultSession(root, sessionTestDependencies(t, watcher))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	waitSession(t, session, func(snapshot appvault.SessionSnapshot) bool { return snapshot.Ready })
	// Consume startup's notification so the two foreground applications below
	// are the only results the slow consumer misses.
	waitResultKind(t, session, appvault.SessionReady)

	if err := session.ApplyActiveDocument(paths[0], "# Alpha\n\n[[b]]"); err != nil {
		t.Fatal(err)
	}
	if err := session.ApplyActiveDocument(paths[1], "# Beta\n\n[[a]]"); err != nil {
		t.Fatal(err)
	}
	latest := session.Snapshot()

	select {
	case result, ok := <-session.Results():
		if !ok {
			t.Fatal("results channel closed before the merged result")
		}
		if result.Kind != appvault.ActiveDocumentApplied {
			t.Fatalf("merged Kind = %v, want the newest ActiveDocumentApplied", result.Kind)
		}
		if result.Snapshot.IndexRevision != latest.IndexRevision {
			t.Fatalf("merged Snapshot revision = %d, want newest %d", result.Snapshot.IndexRevision, latest.IndexRevision)
		}
		for _, want := range []string{"a.md", "b.md"} {
			found := false
			for _, changed := range result.Changed {
				if changed == want {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("merged Changed = %v, missing %q", result.Changed, want)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no merged result was published")
	}
}

func waitResultKind(t *testing.T, session *appvault.VaultSession, kind appvault.ResultKind) appvault.Result {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case result, ok := <-session.Results():
			if !ok {
				t.Fatalf("results channel closed before a %v result", kind)
			}
			if result.Kind == kind {
				return result
			}
		case <-deadline:
			t.Fatalf("timed out waiting for result kind %v", kind)
		}
	}
}
