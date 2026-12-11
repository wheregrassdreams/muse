package vault

import (
	"time"

	"github.com/wheregrassdreams/tarn/search"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
)

// IndexPort is the narrow index capability needed by one vault session.
// Implementations own parsing and document projections; the application
// session coordinates lifecycle and never reads files itself.
type IndexPort interface {
	Rebuild() error
	Revision() uint64
	Update(path string) error
	ParseSnapshot(path, source string) (vaultindex.Record, error)
	ApplySnapshot(vaultindex.Record)
	Remove(path string)
	Document(path string) (vaultindex.Record, bool)
	NoteContent(path string) (title, source string, ok bool)
	SearchDocuments() []search.Doc
	LinkSnapshot() []vaultlinks.Document
	LinkDocument(path string) (vaultlinks.Document, bool)
}

type IndexFactory func(root string) (IndexPort, error)

// CatalogPort is the per-vault path inventory used by file navigation and
// Quick Open. Its concrete source is selected by the composition root.
type CatalogPort interface {
	Rebuild() error
	Update(path string)
	Remove(path string)
	Revision() uint64
	Paths() []string
	ImagePaths() []string
	FindImage(name string) string
	Children(directory string) []vaultfiles.Entry
	Entry(path string) (vaultfiles.Entry, bool)
}

type CatalogFactory func(root string) (CatalogPort, error)

type WatcherPort interface {
	Events() <-chan vaultwatch.Event
	WatchFile(path string) error
	Close() error
}

type SessionDependencies struct {
	NewIndex         func(root string) (IndexPort, error)
	NewCatalog       func(root string) (CatalogPort, error)
	NewWatcher       func(root string) (WatcherPort, error)
	SearchReconciler SearchReconciler
}

type SearchSnapshot struct {
	Query   string
	Literal bool
	Token   uint64
	Hits    []search.Hit
	Busy    bool
	Error   string
	Elapsed time.Duration
	Cost    time.Duration
}

// SessionSnapshot is an immutable value projection of a vault session. Slice fields
// are copied by Session.SessionSnapshot, so a UI frame cannot mutate session state.
type SessionSnapshot struct {
	Root            string
	Ready           bool
	CatalogReady    bool
	CatalogError    string
	IndexRevision   uint64
	FilesRevision   uint64
	SearchAvailable bool
	Search          SearchSnapshot
	LinksOpen       bool
	LinksBusy       bool
	Incoming        []vaultlinks.Link
	Outgoing        []vaultlinks.Link
	Error           string
}

// CanNavigate reports whether the session has the state vault-relative
// navigation needs: a ready index and a known vault root. Link resolution,
// wiki previews and embeds, image targets, and link validity share this
// predicate so they cannot disagree about when navigation exists.
func (s SessionSnapshot) CanNavigate() bool {
	return s.Ready && s.Root != ""
}

// SearchStatus is the named search state derived from Ready, SearchAvailable,
// Search.Error, and Search.Busy.
type SearchStatus uint8

const (
	// SearchUnavailable means there is no ready vault with a search index, so
	// queries cannot run.
	SearchUnavailable SearchStatus = iota
	// SearchAvailable means queries can run and the last one finished clean.
	SearchAvailable
	// SearchBusy means a query is in flight.
	SearchBusy
	// SearchFailed means search is available but the last query reported an
	// error.
	SearchFailed
)

// SearchStatus reports the user-visible search state of the snapshot. A
// startup failure (no search index) stays SearchUnavailable and keeps its
// message in Search.Error; a failure of an available index is SearchFailed.
func (s SessionSnapshot) SearchStatus() SearchStatus {
	if !s.Ready || !s.SearchAvailable {
		return SearchUnavailable
	}
	switch {
	case s.Search.Error != "":
		return SearchFailed
	case s.Search.Busy:
		return SearchBusy
	default:
		return SearchAvailable
	}
}

type ResultKind uint8

const (
	SessionReady ResultKind = iota
	QueryStarted
	QueryCompleted
	FilesRefreshed
	ActiveDocumentApplied
	LinksRefreshed
	SessionClosed
)

// Result carries the query token even for non-query updates. Consumers must
// discard QueryCompleted values whose token is no longer current.
// QueryRequest is one vault search request. ActivePath/ActiveSource let the
// query rank the open document without the caller repeating its state.
type QueryRequest struct {
	Text         string
	Literal      bool
	ActivePath   string
	ActiveSource string
}

type Result struct {
	Kind     ResultKind
	Token    uint64
	Query    string
	Literal  bool
	Changed  []string
	Full     bool
	Document *vaultindex.Record
	Err      error
	Elapsed  time.Duration
	Snapshot SessionSnapshot
}
