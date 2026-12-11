package vault

import (
	"context"
	"errors"
	"reflect"
	"testing"

	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
)

// revisionCatalog is the minimum catalog a synchronous refresh needs: an
// Update sink and a Revision the test can advance between refreshes. The
// embedded nil port keeps the methods refresh does not call out of the body.
type revisionCatalog struct {
	CatalogPort
	revision uint64
}

func (c *revisionCatalog) Rebuild() error   { return nil }
func (c *revisionCatalog) Update(string)    {}
func (c *revisionCatalog) Revision() uint64 { return c.revision }

func newResultChannelSession(t *testing.T) *VaultSession {
	t.Helper()
	return &VaultSession{
		root:    "/vault",
		ctx:     context.Background(),
		results: make(chan Result, resultBufferSize),
		snapshot: SessionSnapshot{
			Root:  "/vault",
			Ready: true,
		},
	}
}

func readOnlyResult(t *testing.T, session *VaultSession) Result {
	t.Helper()
	select {
	case result := <-session.results:
		return result
	default:
		t.Fatal("no result was published")
		return Result{}
	}
}

// TestResultPublishMergesOverwrittenChanged is the regression for a slow
// consumer: two refresh results arrive while the first is unread, and the one
// result the consumer finally reads must name both changed paths once.
func TestResultPublishMergesOverwrittenChanged(t *testing.T) {
	session := newResultChannelSession(t)
	session.publish(Result{
		Kind:     FilesRefreshed,
		Changed:  []string{"/vault/a.md", "/vault/shared.md"},
		Snapshot: SessionSnapshot{Root: "/vault", FilesRevision: 1},
	})
	session.publish(Result{
		Kind:     FilesRefreshed,
		Changed:  []string{"/vault/b.md", "/vault/shared.md"},
		Snapshot: SessionSnapshot{Root: "/vault", FilesRevision: 2},
	})

	if len(session.results) != 1 {
		t.Fatalf("latest-only channel holds %d results before the read", len(session.results))
	}
	result := readOnlyResult(t, session)
	want := []string{"/vault/a.md", "/vault/shared.md", "/vault/b.md"}
	if !reflect.DeepEqual(result.Changed, want) {
		t.Fatalf("merged Changed = %v, want %v", result.Changed, want)
	}
	if result.Kind != FilesRefreshed || result.Snapshot.FilesRevision != 2 {
		t.Fatalf("merged result did not keep the newest identity: %+v", result)
	}
}

// TestResultPublishPreservesNewestIdentity checks that merging only carries
// the change signal: Kind, Token, Err, Elapsed, and Snapshot stay the newest
// notification's own values.
func TestResultPublishPreservesNewestIdentity(t *testing.T) {
	session := newResultChannelSession(t)
	newestErr := errors.New("newest failure")
	session.publish(Result{
		Kind:     FilesRefreshed,
		Changed:  []string{"/vault/old.md"},
		Snapshot: SessionSnapshot{Root: "/vault", IndexRevision: 1},
	})
	session.publish(Result{
		Kind:     QueryCompleted,
		Changed:  []string{"/vault/new.md"},
		Err:      newestErr,
		Snapshot: SessionSnapshot{Root: "/vault", IndexRevision: 7, Search: SearchSnapshot{Token: 9, Query: "needle", Literal: true}},
	})

	result := readOnlyResult(t, session)
	if result.Kind != QueryCompleted || result.Snapshot.Search.Token != 9 || result.Snapshot.Search.Query != "needle" || !result.Snapshot.Search.Literal {
		t.Fatalf("newest identity was replaced: %+v", result)
	}
	if !errors.Is(result.Err, newestErr) {
		t.Fatalf("newest Err = %v, want %v", result.Err, newestErr)
	}
	if result.Snapshot.Root != "/vault" || result.Snapshot.IndexRevision != 7 {
		t.Fatalf("newest Snapshot = %+v", result.Snapshot)
	}
	if want := []string{"/vault/old.md", "/vault/new.md"}; !reflect.DeepEqual(result.Changed, want) {
		t.Fatalf("Changed = %v, want %v", result.Changed, want)
	}
}

// TestRefreshMergesChangesForSlowConsumer drives the real refresh path twice
// without reading Results in between, then reads the single surviving result.
func TestRefreshMergesChangesForSlowConsumer(t *testing.T) {
	session := newResultChannelSession(t)
	catalog := &revisionCatalog{revision: 1}
	session.catalog = catalog

	session.refresh(map[string]vaultwatch.Event{
		"/vault/a.md": {Path: "/vault/a.md", Kind: vaultwatch.Changed},
	}, false)
	catalog.revision = 2
	session.refresh(map[string]vaultwatch.Event{
		"/vault/b.md": {Path: "/vault/b.md", Kind: vaultwatch.Changed},
	}, false)

	result := readOnlyResult(t, session)
	if want := []string{"/vault/a.md", "/vault/b.md"}; !reflect.DeepEqual(result.Changed, want) {
		t.Fatalf("refresh merge Changed = %v, want %v", result.Changed, want)
	}
	if result.Kind != FilesRefreshed || result.Full {
		t.Fatalf("refresh merge identity = kind %v full %t", result.Kind, result.Full)
	}
	if result.Snapshot.FilesRevision != 2 {
		t.Fatalf("refresh merge snapshot revision = %d, want newest 2", result.Snapshot.FilesRevision)
	}
}

// TestRefreshFullMergesPendingChanged keeps a file refresh pending and then
// publishes a full rescan: the survivor is the full result and still lists the
// file that the replaced notification named.
func TestRefreshFullMergesPendingChanged(t *testing.T) {
	session := newResultChannelSession(t)
	catalog := &revisionCatalog{revision: 1}
	session.catalog = catalog

	session.refresh(map[string]vaultwatch.Event{
		"/vault/a.md": {Path: "/vault/a.md", Kind: vaultwatch.Changed},
	}, false)
	catalog.revision = 2
	session.refresh(nil, true)

	result := readOnlyResult(t, session)
	if !result.Full || result.Kind != FilesRefreshed {
		t.Fatalf("full merge identity = kind %v full %t", result.Kind, result.Full)
	}
	if want := []string{"/vault/a.md"}; !reflect.DeepEqual(result.Changed, want) {
		t.Fatalf("full merge Changed = %v, want %v", result.Changed, want)
	}
	if result.Snapshot.FilesRevision != 2 {
		t.Fatalf("full merge snapshot revision = %d, want newest 2", result.Snapshot.FilesRevision)
	}
}
