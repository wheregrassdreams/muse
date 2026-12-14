package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wheregrassdreams/tarn/search"
	"github.com/wheregrassdreams/tarn/search/quickopen"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
)

var (
	ErrSessionClosed   = errors.New("application/vault: session is closed")
	ErrSessionNotReady = errors.New("application/vault: session is not ready")
)

const (
	searchLimit       = 500
	refreshTimeout    = 30 * time.Second
	resultBufferSize  = 1
	queryBufferSize   = 1
	refreshBufferSize = 1
)

type queryRequest struct {
	token   uint64
	query   string
	literal bool
	path    string
	source  string
	ctx     context.Context
	cancel  context.CancelFunc
}

// VaultSession is a vault-scoped application coordinator. It owns startup,
// refresh, query cancellation, and resource lifetimes while delegating parsing,
// catalog policy, link resolution, search semantics, and filesystem access to
// their owning modules and injected ports.
//
// VaultSession methods are safe for concurrent use. Snapshot returns detached
// slices. Results is a capacity-one latest-state notification stream; when a
// consumer falls behind, the older pending notification is replaced by the
// newest one, but its Changed paths and Full flag are folded into the
// replacement so infrequent polling still observes every changed path. A
// consumer should call Snapshot after each notification and discard query
// results whose token is no longer current.
type VaultSession struct {
	root string
	deps SessionDependencies

	ctx    context.Context
	cancel context.CancelFunc
	opMu   sync.RWMutex

	mu                           sync.RWMutex
	snapshot                     SessionSnapshot
	index                        IndexPort
	catalog                      CatalogPort
	catalogReady                 bool
	watcher                      WatcherPort
	links                        *LinkGraph
	linksPath                    string
	search                       *search.Index
	quickOpen                    *QuickOpen
	wikiSuggestions              []vaultlinks.Suggestion
	wikiSuggestionsRevision      uint64
	wikiSuggestionsFilesRevision uint64
	wikiSuggestionsReady         bool
	closed                       bool
	queryCancel                  context.CancelFunc
	queryMu                      sync.Mutex
	queryJobs                    chan queryRequest
	refreshJobs                  chan struct{}
	refreshMu                    sync.Mutex
	pending                      map[string]vaultwatch.Event
	rescan                       bool

	searchGate chan struct{}
	workers    sync.WaitGroup

	resultMu     sync.Mutex
	results      chan Result
	resultsClose bool

	ready     chan struct{}
	readyOnce sync.Once

	closeOnce sync.Once
	closeDone chan struct{}
	closeErr  error
}

// NewSession creates a session immediately and performs vault startup in the
// background. Startup failures are reported in Snapshot.Error and a
// SessionReady result; independently working capabilities remain available.
// NewSession rejects an empty root and missing index/catalog factories before
// starting any work. The returned session's Ready channel closes when startup
// settles.
func NewVaultSession(root string, deps SessionDependencies) (*VaultSession, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("application/vault: root is required")
	}
	if deps.NewIndex == nil {
		return nil, errors.New("application/vault: index factory is required")
	}
	if deps.NewCatalog == nil {
		return nil, errors.New("application/vault: catalog factory is required")
	}
	absolute, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return nil, fmt.Errorf("application/vault: resolve root: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &VaultSession{
		root: filepath.Clean(absolute), deps: deps, ctx: ctx, cancel: cancel,
		snapshot:    SessionSnapshot{Root: filepath.Clean(absolute)},
		queryJobs:   make(chan queryRequest, queryBufferSize),
		refreshJobs: make(chan struct{}, refreshBufferSize), pending: make(map[string]vaultwatch.Event),
		searchGate: make(chan struct{}, 1),
		results:    make(chan Result, resultBufferSize), closeDone: make(chan struct{}),
		ready: make(chan struct{}),
	}
	s.workers.Add(3)
	go s.queryWorker()
	go s.refreshWorker()
	go s.startup()
	return s, nil
}

// Snapshot returns an immutable, detached view of the latest session state.
func (s *VaultSession) Snapshot() SessionSnapshot {
	if s == nil {
		return SessionSnapshot{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSnapshot(s.snapshot)
}

// Results reports state transitions using a latest-only, non-blocking channel.
// When a consumer falls behind, the pending notification is replaced by the
// newest one, and the replaced notification's Changed paths and Full flag are
// merged into the replacement. The channel closes after Close has stopped and
// joined all session workers.
func (s *VaultSession) Results() <-chan Result {
	if s == nil {
		closed := make(chan Result)
		close(closed)
		return closed
	}
	return s.results
}

// Ready returns a channel that closes once startup has settled, whether it
// succeeded or failed, or once Close begins. Waiting on it never blocks after
// that point. A nil session returns an already closed channel.
func (s *VaultSession) Ready() <-chan struct{} {
	if s == nil || s.ready == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return s.ready
}

// markReady publishes startup completion exactly once.
func (s *VaultSession) markReady() {
	if s == nil {
		return
	}
	s.readyOnce.Do(func() {
		if s.ready != nil {
			close(s.ready)
		}
	})
}

// Query starts a latest-wins search. The active editor source is parsed as a
// query overlay and never persisted into the durable search index. A blank
// query clears results immediately. The returned token identifies this query.
func (s *VaultSession) Query(request QueryRequest) (uint64, error) {
	query, literal, activePath, activeSource := request.Text, request.Literal, request.ActivePath, request.ActiveSource
	if s == nil {
		return 0, ErrSessionClosed
	}
	if !s.beginOperation() {
		return 0, ErrSessionClosed
	}
	defer s.endOperation()
	s.queryMu.Lock()
	defer s.queryMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0, ErrSessionClosed
	}
	s.snapshot.Search.Token++
	token := s.snapshot.Search.Token
	s.snapshot.Search.Query = query
	s.snapshot.Search.Literal = literal
	s.snapshot.Search.Hits = nil
	s.snapshot.Search.Error = ""
	s.snapshot.Search.Elapsed = 0
	s.snapshot.Search.Busy = strings.TrimSpace(query) != ""
	if s.queryCancel != nil {
		s.queryCancel()
		s.queryCancel = nil
	}
	index, searchIndex := s.index, s.search
	if strings.TrimSpace(query) == "" {
		s.snapshot.Search.Busy = false
		s.queryCancel = nil
		s.mu.Unlock()
		s.publish(Result{Kind: QueryCompleted})
		return token, nil
	}
	if searchIndex == nil || index == nil {
		s.snapshot.Search.Busy = false
		s.snapshot.Search.Error = ErrSessionNotReady.Error()
		s.mu.Unlock()
		s.publish(Result{Kind: QueryCompleted, Err: ErrSessionNotReady})
		return token, ErrSessionNotReady
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.queryCancel = cancel
	s.mu.Unlock()

	job := queryRequest{token: token, query: query, literal: literal, path: activePath, source: activeSource, ctx: ctx, cancel: cancel}
	select {
	case <-s.ctx.Done():
		cancel()
		return token, ErrSessionClosed
	default:
	}
	select {
	case s.queryJobs <- job:
	default:
		select {
		case <-s.queryJobs:
		default:
		}
		select {
		case s.queryJobs <- job:
		default:
			cancel()
		}
	}
	s.publish(Result{Kind: QueryStarted, Snapshot: s.Snapshot()})
	return token, nil
}

// Refresh queues watcher-style invalidations. An empty path requests a full
// rebuild. Duplicate paths coalesce, and overflow supersedes incremental work.
func (s *VaultSession) Refresh(paths ...string) error {
	if s == nil {
		return ErrSessionClosed
	}
	if !s.beginOperation() {
		return ErrSessionClosed
	}
	defer s.endOperation()
	s.mu.RLock()
	closed, ready := s.closed, s.snapshot.Ready
	s.mu.RUnlock()
	if closed {
		return ErrSessionClosed
	}
	if !ready {
		return ErrSessionNotReady
	}
	s.enqueueRefresh(paths)
	return nil
}

// enqueueRefresh adds changed-path events to the pending refresh set and wakes
// the refresh worker. An empty path or an explicit blank path requests a full
// rescan, superseding incremental work.
func (s *VaultSession) enqueueRefresh(paths []string) {
	s.refreshMu.Lock()
	if len(paths) == 0 {
		s.rescan = true
		clear(s.pending)
	} else if !s.rescan {
		for _, value := range paths {
			if strings.TrimSpace(value) == "" {
				s.rescan = true
				clear(s.pending)
				break
			}
			path := filepath.Clean(value)
			if !filepath.IsAbs(path) {
				path = filepath.Join(s.root, path)
			}
			path, err := filepath.Abs(path)
			if err != nil {
				continue
			}
			s.pending[path] = vaultwatch.Event{Path: path, Kind: vaultwatch.Changed}
		}
	}
	s.refreshMu.Unlock()
	select {
	case s.refreshJobs <- struct{}{}:
	default:
	}
}

// ApplyMoves folds completed local file moves into the ready catalog at once,
// so a tree frame immediately after a move projects the new paths instead of
// waiting for the asynchronous refresh. It also queues targeted refreshes for
// the old source paths and every moved file: the index, link graph, and search
// reconcile those paths without a full vault rescan, and the folder's subtree
// travels with the catalog entry rather than being rebuilt from disk.
func (s *VaultSession) ApplyMoves(moves []vaultfiles.FileMove) error {
	if s == nil {
		return ErrSessionClosed
	}
	if !s.beginOperation() {
		return ErrSessionClosed
	}
	defer s.endOperation()
	s.mu.RLock()
	closed, ready, catalog := s.closed, s.snapshot.Ready, s.catalog
	s.mu.RUnlock()
	if closed {
		return ErrSessionClosed
	}
	if !ready {
		return ErrSessionNotReady
	}
	var refresh []string
	for _, move := range moves {
		refresh = append(refresh, applyCatalogMove(s.root, catalog, move)...)
	}
	s.mu.Lock()
	s.snapshot.FilesRevision = filesRevisionOf(catalog)
	s.mu.Unlock()
	if len(refresh) > 0 {
		s.enqueueRefresh(refresh)
	}
	return nil
}

type movedCatalogEntry struct {
	path      string
	directory bool
}

// applyCatalogMove updates the catalog in memory for one completed move and
// returns the absolute paths the asynchronous refresh must reconcile. The
// catalog already holds the moved subtree, so enumerating the source entries
// before removing them lets a folder move carry its children to the new prefix
// and lets the index/search delete the old paths without walking the vault.
func applyCatalogMove(root string, catalog CatalogPort, move vaultfiles.FileMove) []string {
	if catalog == nil {
		return nil
	}
	source := cleanAbs(move.Source)
	target := cleanAbs(move.Target)
	if source == target {
		return nil
	}
	root = cleanAbs(root)
	relSource, sourceInVault := relativeVaultPath(root, source)
	relTarget, targetInVault := relativeVaultPath(root, target)
	var entries []movedCatalogEntry
	if sourceInVault {
		if entry, ok := catalog.Entry(relSource); ok {
			entries = append(entries, movedCatalogEntry{path: relSource, directory: entry.Kind == vaultfiles.EntryDirectory})
			if entry.Kind == vaultfiles.EntryDirectory {
				var walk func(string)
				walk = func(directory string) {
					for _, child := range catalog.Children(directory) {
						entries = append(entries, movedCatalogEntry{path: child.Path, directory: child.Kind == vaultfiles.EntryDirectory})
						if child.Kind == vaultfiles.EntryDirectory {
							walk(child.Path)
						}
					}
				}
				walk(relSource)
			}
		}
		catalog.Remove(source)
	}
	var refresh []string
	if sourceInVault {
		if len(entries) == 0 {
			refresh = append(refresh, source)
		}
		for _, entry := range entries {
			refresh = append(refresh, filepath.Join(root, filepath.FromSlash(entry.path)))
		}
	}
	if !targetInVault {
		return refresh
	}
	if len(entries) > 0 {
		for _, entry := range entries {
			suffix := strings.TrimPrefix(entry.path, relSource)
			newRel := relTarget + suffix
			targetPath := filepath.Join(root, filepath.FromSlash(newRel))
			catalog.Update(targetPath)
			if !entry.directory && !hiddenVaultPath(newRel) {
				refresh = append(refresh, targetPath)
			}
		}
		return refresh
	}
	catalog.Update(target)
	if entry, ok := catalog.Entry(relTarget); ok && entry.Kind == vaultfiles.EntryRegular && !hiddenVaultPath(relTarget) {
		refresh = append(refresh, target)
	}
	return refresh
}

func cleanAbs(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		return filepath.Clean(absolute)
	}
	return filepath.Clean(path)
}

func relativeVaultPath(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func hiddenVaultPath(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

// ApplyActiveDocument updates the in-memory vault and link snapshots from an
// editor source. It does not write the document or the persistent search
// index; active text is supplied to Query as an ephemeral overlay.
func (s *VaultSession) ApplyActiveDocument(path, source string) error {
	if s == nil {
		return ErrSessionClosed
	}
	if !s.beginOperation() {
		return ErrSessionClosed
	}
	defer s.endOperation()
	s.mu.RLock()
	closed, ready, index, graph := s.closed, s.snapshot.Ready, s.index, s.links
	s.mu.RUnlock()
	if closed {
		return ErrSessionClosed
	}
	if !ready || index == nil {
		return ErrSessionNotReady
	}
	doc, err := index.ParseSnapshot(path, source)
	if err != nil {
		return err
	}
	index.ApplySnapshot(doc)
	if graph != nil {
		if err := graph.Apply(doc.Path); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.snapshot.IndexRevision = index.Revision()
	s.mu.Unlock()
	s.publish(Result{Kind: ActiveDocumentApplied, Changed: []string{doc.Path}, Snapshot: s.Snapshot()})
	return nil
}

// OpenLinks selects the link graph projection for one vault-relative source.
// The graph query is in-memory and returns detached result slices.
func (s *VaultSession) OpenLinks(path string) error {
	if s == nil {
		return ErrSessionClosed
	}
	if !s.beginOperation() {
		return ErrSessionClosed
	}
	defer s.endOperation()
	s.mu.RLock()
	closed, graph := s.closed, s.links
	s.mu.RUnlock()
	if closed {
		return ErrSessionClosed
	}
	if graph == nil {
		return ErrSessionNotReady
	}
	incoming, outgoing := graph.Backlinks(path), graph.Outgoing(path)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrSessionClosed
	}
	s.snapshot.LinksOpen = true
	s.snapshot.LinksBusy = false
	s.snapshot.Incoming = cloneLinks(incoming)
	s.snapshot.Outgoing = cloneLinks(outgoing)
	s.linksPath = path
	s.mu.Unlock()
	s.publish(Result{Kind: LinksRefreshed, Snapshot: s.Snapshot()})
	return nil
}

// CloseLinks clears the selected link projection without closing the graph.
func (s *VaultSession) CloseLinks() error {
	if s == nil {
		return ErrSessionClosed
	}
	if !s.beginOperation() {
		return ErrSessionClosed
	}
	defer s.endOperation()
	s.mu.Lock()
	s.snapshot.LinksOpen = false
	s.snapshot.LinksBusy = false
	s.snapshot.Incoming = nil
	s.snapshot.Outgoing = nil
	s.linksPath = ""
	s.mu.Unlock()
	s.publish(Result{Kind: LinksRefreshed, Snapshot: s.Snapshot()})
	return nil
}

// LookupStatus says why a path has no document, so a caller can distinguish a
// cold/closed session from a path the ready index does not know.
type LookupStatus uint8

const (
	LookupUnknown LookupStatus = iota
	LookupReady
	LookupNotReady
	LookupMissing
)

// Lookup returns the detached public entity for one vault-relative path and
// why it is absent. The index record stays internal: this method owns the
// projection boundary.
func (s *VaultSession) Lookup(path string) (Document, LookupStatus) {
	if s == nil {
		return Document{}, LookupNotReady
	}
	if !s.beginOperation() {
		return Document{}, LookupNotReady
	}
	defer s.endOperation()
	s.mu.RLock()
	index := s.index
	closed := s.closed
	s.mu.RUnlock()
	if closed || index == nil {
		return Document{}, LookupNotReady
	}
	record, ok := index.Document(path)
	if !ok {
		return Document{}, LookupMissing
	}
	return documentFromRecord(record), LookupReady
}

// Document is the compatibility wrapper for callers that only need the
// entity. New code should use Lookup when "not ready" and "missing" differ.
func (s *VaultSession) Document(path string) (Document, bool) {
	doc, status := s.Lookup(path)
	return doc, status == LookupReady
}

// NoteContent returns the title and source snapshot for a vault-relative note.
func (s *VaultSession) NoteContent(path string) (title, source string, ok bool) {
	if s == nil {
		return "", "", false
	}
	if !s.beginOperation() {
		return "", "", false
	}
	defer s.endOperation()
	s.mu.RLock()
	index, closed := s.index, s.closed
	s.mu.RUnlock()
	if closed || index == nil {
		return "", "", false
	}
	return index.NoteContent(path)
}

// Paths returns a stable copy of the vault path catalog.
func (s *VaultSession) Paths() []string {
	if s == nil {
		return nil
	}
	if !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	catalog, closed, ready := s.catalog, s.closed, s.catalogReady
	s.mu.RUnlock()
	if closed || !ready || catalog == nil {
		return nil
	}
	return append([]string(nil), catalog.Paths()...)
}

// ImagePaths returns the catalog's supported image paths.
func (s *VaultSession) ImagePaths() []string {
	if s == nil {
		return nil
	}
	if !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	catalog, closed := s.catalog, s.closed
	s.mu.RUnlock()
	if closed || catalog == nil {
		return nil
	}
	return append([]string(nil), catalog.ImagePaths()...)
}

// WikiSuggestions returns a revision-scoped suggestion projection from the
// vault catalog and indexed note metadata. The cache and its invalidation key
// belong to this vault session, so UI adapters do not retain duplicate data.
func (s *VaultSession) WikiSuggestions() []vaultlinks.Suggestion {
	if s == nil {
		return nil
	}
	snapshot := s.Snapshot()
	if !snapshot.Ready {
		return nil
	}
	s.mu.RLock()
	if s.wikiSuggestionsReady && s.wikiSuggestionsRevision == snapshot.IndexRevision && s.wikiSuggestionsFilesRevision == snapshot.FilesRevision {
		items := append([]vaultlinks.Suggestion(nil), s.wikiSuggestions...)
		s.mu.RUnlock()
		return items
	}
	s.mu.RUnlock()

	paths := s.Paths()
	documents := make([]vaultlinks.Document, 0, len(paths))
	for _, path := range paths {
		// Catalog paths are slash-separated and vault-relative. Do not feed
		// them to filepath.Rel with the absolute vault root: that rejects all
		// relative inputs and silently produces an empty suggestion list.
		rel := filepath.Clean(filepath.FromSlash(path))
		if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		rel = filepath.ToSlash(rel)
		doc, ok := s.Document(rel)
		if !ok {
			continue
		}
		documents = append(documents, vaultlinks.Document{Path: rel, Title: doc.Title, Aliases: doc.Properties.List("aliases")})
	}
	items := vaultlinks.WikiSuggestions(documents, s.ImagePaths())
	s.mu.Lock()
	s.wikiSuggestions = append(s.wikiSuggestions[:0], items...)
	s.wikiSuggestionsRevision = snapshot.IndexRevision
	s.wikiSuggestionsFilesRevision = snapshot.FilesRevision
	s.wikiSuggestionsReady = true
	s.mu.Unlock()
	return append([]vaultlinks.Suggestion(nil), items...)
}

// ResolveImageTarget resolves a Markdown wiki image target using this vault's
// catalog and the source note's directory context.
func (s *VaultSession) ResolveImageTarget(currentPath, target string) (string, bool) {
	if s == nil {
		return "", false
	}
	snapshot := s.Snapshot()
	if !snapshot.CanNavigate() {
		return "", false
	}
	current := ""
	if currentPath != "" {
		rel, err := filepath.Rel(snapshot.Root, currentPath)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", false
		}
		current = filepath.ToSlash(rel)
	}
	rel, ok := vaultlinks.ResolveImageTarget(snapshot.Root, current, target, s.ImagePaths())
	if !ok || !s.HasImage(rel) {
		return "", false
	}
	return filepath.Join(snapshot.Root, filepath.FromSlash(rel)), true
}

func (s *VaultSession) ClearWikiSuggestions() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.wikiSuggestions = nil
	s.wikiSuggestionsReady = false
	s.mu.Unlock()
}

// Children returns a detached list of immediate entries under a
// vault-relative directory. The empty path addresses the vault root.
func (s *VaultSession) Children(directory string) []vaultfiles.Entry {
	if s == nil || !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	catalog, closed, ready := s.catalog, s.closed, s.catalogReady
	s.mu.RUnlock()
	if closed || !ready || catalog == nil {
		return nil
	}
	return append([]vaultfiles.Entry(nil), catalog.Children(directory)...)
}

// Entry returns the current catalog kind for one vault-relative path.
func (s *VaultSession) Entry(path string) (vaultfiles.Entry, bool) {
	if s == nil || !s.beginOperation() {
		return vaultfiles.Entry{}, false
	}
	defer s.endOperation()
	s.mu.RLock()
	catalog, closed, ready := s.catalog, s.closed, s.catalogReady
	s.mu.RUnlock()
	if closed || !ready || catalog == nil {
		return vaultfiles.Entry{}, false
	}
	return catalog.Entry(path)
}

// HasImage reports whether the active catalog contains the exact image path.
func (s *VaultSession) HasImage(path string) bool {
	if s == nil || !s.beginOperation() {
		return false
	}
	defer s.endOperation()
	s.mu.RLock()
	catalog, closed := s.catalog, s.closed
	s.mu.RUnlock()
	if closed || catalog == nil {
		return false
	}
	want := filepath.Clean(path)
	for _, candidate := range catalog.ImagePaths() {
		if filepath.Clean(candidate) == want {
			return true
		}
	}
	return false
}

// FindImage resolves a basename through the per-vault catalog.
func (s *VaultSession) FindImage(name string) string {
	if s == nil {
		return ""
	}
	if !s.beginOperation() {
		return ""
	}
	defer s.endOperation()
	s.mu.RLock()
	catalog, closed := s.catalog, s.closed
	s.mu.RUnlock()
	if closed || catalog == nil {
		return ""
	}
	return catalog.FindImage(name)
}

// WatchFile extends watcher coverage for an active file outside the initial
// directory walk, such as a document opened directly from disk.
func (s *VaultSession) WatchFile(path string) error {
	if s == nil {
		return ErrSessionClosed
	}
	if !s.beginOperation() {
		return ErrSessionClosed
	}
	defer s.endOperation()
	s.mu.RLock()
	watcher, closed := s.watcher, s.closed
	s.mu.RUnlock()
	if closed {
		return ErrSessionClosed
	}
	if watcher == nil {
		return ErrSessionNotReady
	}
	return watcher.WatchFile(path)
}

// QuickOpen searches the latest source-agnostic file/title/alias projection.
func (s *VaultSession) QuickOpen(query string) []quickopen.Match {
	if s == nil {
		return nil
	}
	if !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	quickOpen, closed := s.quickOpen, s.closed
	s.mu.RUnlock()
	if closed || quickOpen == nil {
		return nil
	}
	matches := quickOpen.Search(query)
	out := make([]quickopen.Match, len(matches))
	for i, match := range matches {
		out[i] = match
		out[i].TitleMatches = append([]int(nil), match.TitleMatches...)
		out[i].PathMatches = append([]int(nil), match.PathMatches...)
	}
	return out
}

// ResolveLink resolves a target through the session-owned link graph.
func (s *VaultSession) ResolveLink(current, target string) (vaultlinks.Location, bool) {
	if s == nil {
		return vaultlinks.Location{}, false
	}
	if !s.beginOperation() {
		return vaultlinks.Location{}, false
	}
	defer s.endOperation()
	s.mu.RLock()
	graph, closed := s.links, s.closed
	s.mu.RUnlock()
	if closed || graph == nil {
		return vaultlinks.Location{}, false
	}
	return graph.Resolve(current, target)
}

// Outgoing returns detached links from one vault-relative source path.
func (s *VaultSession) Outgoing(path string) []vaultlinks.Link {
	if s == nil {
		return nil
	}
	if !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	graph, closed := s.links, s.closed
	s.mu.RUnlock()
	if closed || graph == nil {
		return nil
	}
	return cloneLinks(graph.Outgoing(path))
}

// Backlinks returns detached links targeting one vault-relative path.
func (s *VaultSession) Backlinks(path string) []vaultlinks.Link {
	if s == nil {
		return nil
	}
	if !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	graph, closed := s.links, s.closed
	s.mu.RUnlock()
	if closed || graph == nil {
		return nil
	}
	return cloneLinks(graph.Backlinks(path))
}

// BacklinkSources returns detached source-level groups for the properties UI.
func (s *VaultSession) BacklinkSources(path string) []vaultlinks.BacklinkSource {
	if s == nil || !s.beginOperation() {
		return nil
	}
	defer s.endOperation()
	s.mu.RLock()
	graph, closed := s.links, s.closed
	s.mu.RUnlock()
	if closed || graph == nil {
		return nil
	}
	return append([]vaultlinks.BacklinkSource(nil), graph.BacklinkSources(path)...)
}

// BacklinkSourcesForDocument resolves an absolute document path into the
// session's vault-relative link index and returns detached source groups.
// Paths outside the session root produce no backlinks.
func (s *VaultSession) BacklinkSourcesForDocument(path string) []vaultlinks.BacklinkSource {
	if s == nil || path == "" {
		return nil
	}
	s.mu.RLock()
	root := s.root
	s.mu.RUnlock()
	if root == "" {
		return nil
	}
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil
	}
	return s.BacklinkSources(filepath.ToSlash(relative))
}

// Close cancels query and watcher work, joins all workers, closes the watcher
// and search index, and then closes Results. It is idempotent.
func (s *VaultSession) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.opMu.Lock()
		s.mu.Lock()
		s.closed = true
		if s.queryCancel != nil {
			s.queryCancel()
			s.queryCancel = nil
		}
		s.mu.Unlock()
		s.cancel()
		s.opMu.Unlock()
		// Release Ready waiters even if startup is still blocked: Close is
		// the session's terminal state. markReady is idempotent.
		s.markReady()
		go s.closeResources()
	})
	<-s.closeDone
	return s.closeErr
}

func (s *VaultSession) beginOperation() bool {
	s.opMu.RLock()
	s.mu.RLock()
	closed := s.closed
	s.mu.RUnlock()
	if closed {
		s.opMu.RUnlock()
		return false
	}
	return true
}

func (s *VaultSession) endOperation() { s.opMu.RUnlock() }

func (s *VaultSession) closeResources() {
	s.workers.Wait()
	s.mu.Lock()
	watcher, searchIndex, graph := s.watcher, s.search, s.links
	s.watcher, s.search, s.links = nil, nil, nil
	s.index, s.catalog, s.quickOpen = nil, nil, nil
	s.catalogReady = false
	s.wikiSuggestions = nil
	s.wikiSuggestionsReady = false
	s.snapshot.Ready = false
	s.snapshot.CatalogReady = false
	s.snapshot.CatalogError = ""
	s.snapshot.SearchAvailable = false
	s.snapshot.Search.Busy = false
	s.snapshot.LinksBusy = false
	s.snapshot.LinksOpen = false
	s.snapshot.Incoming = nil
	s.snapshot.Outgoing = nil
	s.linksPath = ""
	snapshot := cloneSnapshot(s.snapshot)
	s.mu.Unlock()
	var errs []error
	if watcher != nil {
		errs = append(errs, watcher.Close())
	}
	if graph != nil {
		graph.Close()
	}
	if searchIndex != nil {
		errs = append(errs, searchIndex.Close())
	}
	s.closeErr = errors.Join(errs...)
	s.publish(Result{Kind: SessionClosed, Err: s.closeErr, Snapshot: snapshot})
	s.resultMu.Lock()
	if !s.resultsClose {
		s.resultsClose = true
		close(s.results)
	}
	s.resultMu.Unlock()
	close(s.closeDone)
}

func (s *VaultSession) startup() {
	defer s.workers.Done()
	// Startup has settled once this function returns: the session owns its
	// resources, or it recorded the failure that prevented it. Close also
	// closes this channel so a wait cannot outlive a canceled session.
	defer s.markReady()
	var errs []error
	var catalogErr error
	index, err := s.deps.NewIndex(s.root)
	if err != nil {
		errs = append(errs, fmt.Errorf("create index: %w", err))
	}
	catalog, catalogErr := s.deps.NewCatalog(s.root)
	if catalogErr != nil {
		errs = append(errs, fmt.Errorf("create catalog: %w", catalogErr))
	} else if catalog == nil {
		catalogErr = errors.New("catalog factory returned no catalog")
		errs = append(errs, fmt.Errorf("create catalog: %w", catalogErr))
	}
	var watcher WatcherPort
	if s.deps.NewWatcher != nil {
		watcher, err = s.deps.NewWatcher(s.root)
		if err != nil {
			errs = append(errs, fmt.Errorf("start watcher: %w", err))
		}
	} else {
		errs = append(errs, errors.New("watcher factory is not configured"))
	}
	if s.ctx.Err() != nil {
		closeUnstarted(watcher)
		return
	}
	indexReady := false
	if index != nil {
		if err := index.Rebuild(); err != nil {
			errs = append(errs, fmt.Errorf("rebuild index: %w", err))
		} else {
			indexReady = true
			graph, graphErr := NewLinkGraph(s.root, index)
			if graphErr != nil {
				errs = append(errs, fmt.Errorf("build link graph: %w", graphErr))
			} else {
				s.mu.Lock()
				s.links = graph
				s.mu.Unlock()
			}
		}
	}
	catalogReady := false
	if catalog != nil {
		if err := catalog.Rebuild(); err != nil {
			catalogErr = errors.Join(catalogErr, err)
			errs = append(errs, fmt.Errorf("rebuild catalog: %w", err))
		} else {
			catalogReady = catalogErr == nil
		}
	}
	var searchIndex *search.Index
	if indexReady && s.deps.SearchReconciler != nil {
		searchIndex, err = s.deps.SearchReconciler.OpenAndReconcile(s.ctx, s.root, index)
		if err != nil {
			errs = append(errs, fmt.Errorf("open search index: %w", err))
		}
	} else if s.deps.SearchReconciler == nil {
		errs = append(errs, errors.New("search index store is not configured"))
	} else if index != nil && !indexReady {
		errs = append(errs, errors.New("search index unavailable because vault index failed to rebuild"))
	}
	if s.ctx.Err() != nil {
		closeUnstarted(watcher)
		if searchIndex != nil {
			_ = searchIndex.Close()
		}
		return
	}
	s.mu.Lock()
	s.index, s.catalog, s.watcher, s.search = index, catalog, watcher, searchIndex
	s.catalogReady = catalogReady
	if index != nil && catalog != nil {
		s.quickOpen = NewQuickOpen(s.root, catalog, index)
	}
	s.snapshot.Ready = true
	s.snapshot.CatalogReady = catalogReady
	s.snapshot.CatalogError = errorString(catalogErr)
	s.snapshot.IndexRevision = revisionOf(index)
	s.snapshot.FilesRevision = filesRevisionOf(catalog)
	s.snapshot.SearchAvailable = searchIndex != nil
	s.snapshot.Search.Error = ""
	if searchIndex == nil {
		for _, startupErr := range errs {
			if strings.Contains(startupErr.Error(), "search") {
				s.snapshot.Search.Error = startupErr.Error()
				break
			}
		}
	}
	if joined := errors.Join(errs...); joined != nil {
		s.snapshot.Error = joined.Error()
	} else {
		s.snapshot.Error = ""
	}
	s.mu.Unlock()

	if watcher != nil {
		s.workers.Add(1)
		go s.watchEvents(watcher)
	}
	s.publish(Result{Kind: SessionReady, Err: errors.Join(errs...), Snapshot: s.Snapshot()})
}

func (s *VaultSession) queryWorker() {
	defer s.workers.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case request := <-s.queryJobs:
			started := time.Now()
			hits, err := s.runQuery(request)
			request.cancel()
			elapsed := time.Since(started)
			s.mu.Lock()
			if !s.closed && request.token == s.snapshot.Search.Token {
				s.queryCancel = nil
				s.snapshot.Search.Hits = cloneHits(hits)
				s.snapshot.Search.Busy = false
				s.snapshot.Search.Elapsed = elapsed
				s.snapshot.Search.Error = errorString(err)
				if elapsed > 0 {
					if s.snapshot.Search.Cost == 0 {
						s.snapshot.Search.Cost = elapsed
					} else {
						s.snapshot.Search.Cost = (s.snapshot.Search.Cost*3 + elapsed) / 4
					}
				}
				snapshot := cloneSnapshot(s.snapshot)
				s.mu.Unlock()
				s.publish(Result{Kind: QueryCompleted, Err: err, Snapshot: snapshot})
				continue
			}
			s.mu.Unlock()
		}
	}
}

func (s *VaultSession) runQuery(request queryRequest) ([]search.Hit, error) {
	if err := request.ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	index, searchIndex := s.index, s.search
	s.mu.RUnlock()
	if index == nil || searchIndex == nil {
		return nil, ErrSessionNotReady
	}
	var overlays []search.Doc
	if request.path != "" && strings.EqualFold(filepath.Ext(request.path), ".md") {
		doc, err := index.ParseSnapshot(request.path, request.source)
		if err == nil {
			overlays = append(overlays, searchDocument(doc))
		}
	}
	if err := acquire(request.ctx, s.searchGate); err != nil {
		return nil, err
	}
	defer release(s.searchGate)
	s.mu.RLock()
	searchIndex = s.search
	s.mu.RUnlock()
	if searchIndex == nil {
		return nil, ErrSessionNotReady
	}
	if request.literal {
		return searchIndex.Literal(request.ctx, request.query, searchLimit, overlays...)
	}
	return searchIndex.Search(request.ctx, request.query, searchLimit, overlays...)
}

func (s *VaultSession) watchEvents(watcher WatcherPort) {
	defer s.workers.Done()
	events := watcher.Events()
	for {
		select {
		case <-s.ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			s.enqueueEvent(event)
		}
	}
}

func (s *VaultSession) enqueueEvent(event vaultwatch.Event) {
	s.refreshMu.Lock()
	if event.Overflow || event.Path == "" {
		s.rescan = true
		clear(s.pending)
	} else if !s.rescan {
		path, err := filepath.Abs(filepath.Clean(event.Path))
		if err == nil {
			event.Path = path
			s.pending[path] = event
		}
	}
	s.refreshMu.Unlock()
	select {
	case s.refreshJobs <- struct{}{}:
	default:
	}
}

func (s *VaultSession) refreshWorker() {
	defer s.workers.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.refreshJobs:
			paths, full := s.takePending()
			if len(paths) == 0 && !full {
				continue
			}
			s.refresh(paths, full)
		}
	}
}

func (s *VaultSession) takePending() (map[string]vaultwatch.Event, bool) {
	s.refreshMu.Lock()
	paths, full := s.pending, s.rescan
	s.pending = make(map[string]vaultwatch.Event)
	s.rescan = false
	s.refreshMu.Unlock()
	return paths, full
}

func (s *VaultSession) refresh(events map[string]vaultwatch.Event, full bool) {
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return
	}
	index, catalog, graph, searchIndex := s.index, s.catalog, s.links, s.search
	s.mu.RUnlock()
	ctx, cancel := context.WithTimeout(s.ctx, refreshTimeout)
	defer cancel()
	var errs []error
	var upserts []search.Doc
	var deletes []string
	changed := make([]string, 0, len(events))
	indexReady := false
	if full {
		if catalog != nil {
			if err := catalog.Rebuild(); err != nil {
				errs = append(errs, fmt.Errorf("rebuild catalog: %w", err))
			}
		}
		if index != nil {
			if err := index.Rebuild(); err != nil {
				errs = append(errs, fmt.Errorf("rebuild index: %w", err))
			} else {
				indexReady = true
				if graph != nil {
					errs = appendIfError(errs, graph.Rebuild())
				}
				upserts = index.SearchDocuments()
			}
		}
	} else {
		ordered := make([]string, 0, len(events))
		for path := range events {
			ordered = append(ordered, path)
		}
		sort.Strings(ordered)
		for _, path := range ordered {
			event := events[path]
			changed = append(changed, path)
			if event.Deleted || event.Kind == vaultwatch.Removed {
				relative := relativePath(s.root, path)
				if catalog != nil {
					catalog.Remove(path)
				}
				if index != nil {
					found := false
					prefix := strings.TrimSuffix(relative, "/") + "/"
					for _, doc := range index.SearchDocuments() {
						if doc.Path == relative || strings.HasPrefix(doc.Path, prefix) {
							deletes = append(deletes, searchDocumentID(doc.Path))
							found = true
						}
					}
					if !found {
						deletes = append(deletes, searchDocumentID(relative))
					}
					index.Remove(path)
				}
				if graph != nil {
					graph.Remove(path)
				}
				continue
			}
			if catalog != nil {
				catalog.Update(path)
			}
			if index == nil {
				continue
			}
			if err := index.Update(path); err != nil {
				errs = append(errs, fmt.Errorf("update %s: %w", path, err))
				continue
			}
			if doc, ok := index.Document(path); ok {
				if graph != nil {
					errs = appendIfError(errs, graph.Apply(doc.Path))
				}
				upserts = append(upserts, searchDocument(doc))
			} else {
				if graph != nil {
					graph.Remove(path)
				}
				deletes = append(deletes, searchDocumentID(relativePath(s.root, path)))
			}
		}
	}
	if (full && indexReady && s.deps.SearchReconciler != nil) || (!full && searchIndex != nil) {
		if err := acquire(ctx, s.searchGate); err != nil {
			errs = append(errs, err)
		} else {
			s.mu.RLock()
			current := s.search
			s.mu.RUnlock()
			if full && indexReady {
				next, err := s.deps.SearchReconciler.Reconcile(ctx, s.root, current, index)
				errs = appendIfError(errs, err)
				s.mu.Lock()
				s.search = next
				s.snapshot.SearchAvailable = next != nil
				s.mu.Unlock()
			} else if current != nil {
				errs = appendIfError(errs, current.Apply(ctx, upserts, deletes))
			}
			release(s.searchGate)
		}
	}
	s.mu.Lock()
	s.snapshot.IndexRevision = revisionOf(index)
	s.snapshot.FilesRevision = filesRevisionOf(catalog)
	if graph != nil && s.linksPath != "" && s.snapshot.LinksOpen {
		s.snapshot.Incoming = cloneLinks(graph.Backlinks(s.linksPath))
		s.snapshot.Outgoing = cloneLinks(graph.Outgoing(s.linksPath))
	}
	if len(errs) > 0 {
		s.snapshot.Error = errors.Join(errs...).Error()
	} else {
		s.snapshot.Error = ""
	}
	snapshot := cloneSnapshot(s.snapshot)
	s.mu.Unlock()
	sortStrings(changed)
	s.publish(Result{Kind: FilesRefreshed, Changed: changed, Full: full, Err: errors.Join(errs...), Snapshot: snapshot})
}

func (s *VaultSession) publish(result Result) {
	if result.Snapshot.Root == "" && s != nil {
		result.Snapshot = s.Snapshot()
	}
	result.Changed = append([]string(nil), result.Changed...)
	result.Snapshot = cloneSnapshot(result.Snapshot)
	s.resultMu.Lock()
	defer s.resultMu.Unlock()
	if s.resultsClose {
		return
	}
	select {
	case s.results <- result:
		return
	default:
	}
	// The consumer has not read the pending notification. Replace it, but
	// carry its change signal forward: a refresh that arrives while another
	// refresh is unread must not disappear from the latest-only stream. The
	// newest result keeps its own Kind, Err, Snapshot, and Token.
	select {
	case pending := <-s.results:
		result.Changed = mergeChanged(pending.Changed, result.Changed)
		result.Full = result.Full || pending.Full
	default:
	}
	select {
	case s.results <- result:
	default:
	}
}

// mergeChanged concatenates two changed-path sets in first-seen order,
// removing duplicates. The previous set comes first because those changes
// happened first.
func mergeChanged(previous, next []string) []string {
	if len(previous) == 0 {
		return next
	}
	if len(next) == 0 {
		return append([]string(nil), previous...)
	}
	merged := make([]string, 0, len(previous)+len(next))
	seen := make(map[string]struct{}, len(previous)+len(next))
	for _, paths := range [][]string{previous, next} {
		for _, path := range paths {
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
			merged = append(merged, path)
		}
	}
	return merged
}

func cloneSnapshot(snapshot SessionSnapshot) SessionSnapshot {
	snapshot.Search.Hits = cloneHits(snapshot.Search.Hits)
	snapshot.Incoming = cloneLinks(snapshot.Incoming)
	snapshot.Outgoing = cloneLinks(snapshot.Outgoing)
	return snapshot
}

func cloneHits(in []search.Hit) []search.Hit { return append([]search.Hit(nil), in...) }

func cloneLinks(in []vaultlinks.Link) []vaultlinks.Link { return append([]vaultlinks.Link(nil), in...) }

func searchDocument(doc vaultindex.Record) search.Doc {
	return search.Doc{ID: searchDocumentID(doc.Path), Path: doc.Path, Title: doc.Title, Source: doc.Source, Revision: doc.Revision, Metadata: doc.Metadata()}
}

func searchDocumentID(path string) string {
	key := sha256.Sum256([]byte(filepath.ToSlash(filepath.Clean(path))))
	return hex.EncodeToString(key[:])
}

func relativePath(root, path string) string {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return filepath.ToSlash(clean)
	}
	rel, err := filepath.Rel(root, clean)
	if err != nil {
		return filepath.ToSlash(clean)
	}
	return filepath.ToSlash(rel)
}

func revisionOf(index IndexPort) uint64 {
	if index == nil {
		return 0
	}
	return index.Revision()
}

func filesRevisionOf(catalog CatalogPort) uint64 {
	if catalog == nil {
		return 0
	}
	return catalog.Revision()
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func appendIfError(errs []error, err error) []error {
	if err != nil {
		return append(errs, err)
	}
	return errs
}

func acquire(ctx context.Context, gate chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case gate <- struct{}{}:
		return nil
	}
}

func release(gate chan struct{}) { <-gate }

func closeUnstarted(watcher WatcherPort) {
	if watcher != nil {
		_ = watcher.Close()
	}
}

func sortStrings(values []string) {
	sort.Strings(values)
}
