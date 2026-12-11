package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/document/types"
)

const (
	fieldID         = "id"
	fieldPath       = "path"
	fieldPathEN     = "path_en"
	fieldPathEdge   = "path_edge"
	fieldPathHanNG  = "path_han_ng"
	fieldRevision   = "revision"
	fieldSource     = "source"
	fieldTitleEN    = "title_en"
	fieldTitleEdge  = "title_edge"
	fieldTitleHanNG = "title_han_ng"
	fieldBodyEN     = "body_en"
	fieldBodyHanNG  = "body_han_ng"
	fieldMetaEN     = "meta_en"
	fieldMetaHanNG  = "meta_han_ng"

	manifestName          = "manifest.json"
	dirtyName             = "dirty.marker"
	ngramMax              = 2
	literalBatchSize      = 64
	nativeDeleteBatchSize = 128
	nativeUpsertBatchSize = 1024
	// A small document count alone does not bound copies of large notes.
	// A single oversized note is allowed on its own.
	nativeBatchSourceBytes = 2 << 20
)

type manifest struct {
	Version int                       `json:"version"`
	Docs    map[string]manifestRecord `json:"docs"`
}

type manifestRecord struct {
	Path     string         `json:"path"`
	Title    string         `json:"title,omitempty"`
	Revision string         `json:"revision"`
	Metadata types.Metadata `json:"metadata,omitempty"`
}

// Index serializes mutation and protects the backend lifetime. The backend
// stores source text in its document store; this struct retains only metadata.
type indexState struct {
	mu       sync.RWMutex
	dir      string
	dataDir  string
	storage  Persistence
	manifest manifest
	backend  backend
	fileLock Lock
	closed   bool
	poisoned bool

	// literalDocs holds lowercase searchable text for the current in-memory
	// snapshot. It avoids fetching and normalizing every stored source for each
	// literal query; original sources remain in Tantivy and are loaded only for
	// matching documents whose snippets are returned.
	literalDocs  map[string]literalDoc
	literalBytes int64
	literalReady bool
	// literalOrder is an optional path/ID-sorted manifest key projection used
	// to avoid sorting the full corpus for every literal query. Its separate
	// budget bounds the extra string headers; IDs share storage with manifest.
	literalOrder      []string
	literalOrderBytes int64
	literalOrderReady bool
}

func openIndex(storage Persistence) (*Index, error) {
	if storage == nil || strings.TrimSpace(storage.Root()) == "" {
		return nil, errors.New("search: empty index directory")
	}
	abs := filepath.Clean(storage.Root())
	if err := storage.MkdirAll(".", 0o700); err != nil {
		return nil, fmt.Errorf("search: create index directory: %w", err)
	}
	fileLock, locked, err := storage.TryLock(".search.lock")
	if err != nil {
		return nil, fmt.Errorf("search: acquire index lock: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("search: index in use: %s", abs)
	}
	opened := false
	defer func() {
		if !opened {
			_ = fileLock.Unlock()
		}
	}()
	termBackend := newBackend()
	subdir := termBackend.name()
	dataDir := filepath.Join(abs, subdir)
	meta, manifestErr := readManifest(storage, manifestName)
	if manifestErr != nil && !recoverableManifestError(manifestErr) {
		return nil, manifestErr
	}
	_, dataErr := storage.Stat(subdir)
	dataExists := dataErr == nil
	if dataErr != nil && !errors.Is(dataErr, fs.ErrNotExist) {
		return nil, fmt.Errorf("search: inspect %s directory: %w", subdir, dataErr)
	}
	_, manifestStatErr := storage.Stat(manifestName)
	manifestMissing := errors.Is(manifestStatErr, fs.ErrNotExist)
	if manifestStatErr != nil && !manifestMissing {
		return nil, fmt.Errorf("search: inspect manifest: %w", manifestStatErr)
	}
	_, dirtyErr := storage.Stat(dirtyName)
	dirty := dirtyErr == nil
	if dirtyErr != nil && !errors.Is(dirtyErr, fs.ErrNotExist) {
		return nil, fmt.Errorf("search: inspect dirty marker: %w", dirtyErr)
	}
	recovering := dirty || manifestMissing || manifestErr != nil || !dataExists
	if recovering && !dirty {
		if err := writeDirtyMarker(storage, dirtyName); err != nil {
			return nil, fmt.Errorf("search: mark recovery in progress: %w", err)
		}
	}
	resetManifest := manifestErr != nil || !dataExists
	if dirty || manifestErr != nil || manifestMissing || !dataExists {
		reason := "manifest missing"
		if dirty {
			reason = "an interrupted index transaction was marked dirty"
		}
		if manifestErr != nil {
			reason = manifestErr.Error()
		} else if !dataExists {
			reason = subdir + " data is missing"
		}
		if dataExists {
			quarantine, qErr := quarantineIndexDir(storage, subdir)
			if qErr != nil {
				return nil, fmt.Errorf("search: quarantine index after %s: %w", reason, qErr)
			}
			log.Printf("search: quarantined index at %s: %s", quarantine, reason)
			dataExists = false
		}
		resetManifest = true
		meta = manifest{Version: 1, Docs: make(map[string]manifestRecord)}
	}
	if manifestErr != nil {
		quarantinedManifest := manifestName + ".corrupt-" + fmt.Sprint(time.Now().UnixNano())
		if err := storage.Rename(manifestName, quarantinedManifest); err != nil {
			return nil, fmt.Errorf("search: quarantine invalid manifest: %w", err)
		}
		log.Printf("search: quarantined invalid manifest at %s: %v", filepath.Join(abs, quarantinedManifest), manifestErr)
	}
	if !dataExists {
		if err := storage.MkdirAll(subdir, 0o700); err != nil {
			return nil, fmt.Errorf("search: create %s directory: %w", subdir, err)
		}
	}
	err = termBackend.open(dataDir)
	if err != nil && termBackend.recoverable(err) {
		openErr := err
		if !recovering {
			if markerErr := writeDirtyMarker(storage, dirtyName); markerErr != nil {
				return nil, fmt.Errorf("search: mark incompatible-index recovery: %w", markerErr)
			}
			recovering = true
		}
		quarantine := dataDir + ".corrupt-" + fmt.Sprint(time.Now().UnixNano())
		if renameErr := storage.Rename(subdir, filepath.Base(quarantine)); renameErr != nil {
			return nil, fmt.Errorf("search: %s index is incompatible (%v), quarantine failed: %w", subdir, err, renameErr)
		}
		if mkdirErr := storage.MkdirAll(subdir, 0o700); mkdirErr != nil {
			return nil, fmt.Errorf("search: create replacement %s directory: %w", subdir, mkdirErr)
		}
		err = termBackend.open(dataDir)
		if err != nil {
			return nil, fmt.Errorf("search: open replacement %s index: %w", subdir, err)
		}
		meta.Docs = make(map[string]manifestRecord)
		if saveErr := writeManifest(storage, manifestName, meta); saveErr != nil {
			_ = termBackend.close()
			return nil, fmt.Errorf("search: save rebuilt manifest: %w", saveErr)
		}
		log.Printf("search: quarantined incompatible index at %s: %v", quarantine, openErr)
	} else if err != nil {
		return nil, fmt.Errorf("search: open %s index: %w", subdir, err)
	}
	if meta.Docs == nil {
		meta.Docs = make(map[string]manifestRecord)
	}
	if manifestMissing || manifestErr != nil || resetManifest {
		if err := writeManifest(storage, manifestName, meta); err != nil {
			_ = termBackend.close()
			return nil, fmt.Errorf("search: initialize recovered manifest: %w", err)
		}
	}
	if recovering {
		if err := clearDirtyMarker(storage, dirtyName); err != nil {
			_ = termBackend.close()
			return nil, fmt.Errorf("search: finish index recovery: %w", err)
		}
	}
	s := &indexState{dir: abs, dataDir: dataDir, manifest: meta, backend: termBackend, fileLock: fileLock, storage: storage}
	opened = true
	return &Index{state: s}, nil
}

func recoverableManifestError(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "decode manifest") || strings.Contains(message, "unsupported or invalid manifest version")
}

func quarantineIndexDir(storage Persistence, relative string) (string, error) {
	quarantine := relative + ".corrupt-" + fmt.Sprint(time.Now().UnixNano())
	if err := storage.Rename(relative, quarantine); err != nil {
		return "", err
	}
	return filepath.Join(storage.Root(), quarantine), nil
}

func readManifest(storage Persistence, path string) (manifest, error) {
	data, err := storage.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return manifest{Version: 1, Docs: make(map[string]manifestRecord)}, nil
	}
	if err != nil {
		return manifest{}, fmt.Errorf("search: read manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return manifest{}, fmt.Errorf("search: decode manifest: %w", err)
	}
	if m.Version != 1 || m.Docs == nil {
		return manifest{}, fmt.Errorf("search: unsupported or invalid manifest version %d", m.Version)
	}
	return m, nil
}

func writeManifest(storage Persistence, path string, m manifest) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := storage.WriteAtomic(path, data, 0o600); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	return nil
}

func (i *Index) getState() (*indexState, error) {
	if i == nil || i.state == nil {
		return nil, errors.New("search: index is closed or uninitialized")
	}
	return i.state, nil
}

func (i *Index) reconcile(ctx context.Context, docs []Doc) error {
	s, err := i.getState()
	if err != nil {
		return err
	}
	// Build the bounded projection outside the exclusive index lock so
	// normalization of large snapshots does not block concurrent readers.
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return errors.New("search: index is closed")
	}
	previous := make(map[string]literalDoc, len(s.literalDocs))
	for id, projection := range s.literalDocs {
		previous[id] = projection
	}
	s.mu.RUnlock()
	nextLiteral, nextLiteralBytes, nextOrder, nextOrderReady, err := buildLiteralProjection(ctx, docs, previous)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("search: index is closed")
	}
	if s.poisoned {
		return errors.New("search: index transaction is incomplete; close and reopen to rebuild")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(docs))
	upserts := make([]Doc, 0, len(docs))
	for _, d := range docs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := validateDocument(d); err != nil {
			return err
		}
		if _, ok := seen[d.ID]; ok {
			return fmt.Errorf("search: duplicate document ID %q", d.ID)
		}
		seen[d.ID] = struct{}{}
		key := d.Revision
		if key == "" {
			key = sourceDigest(d.Source)
		}
		if old, ok := s.manifest.Docs[d.ID]; ok && old.Path == d.Path && old.Title == d.Title && old.Revision == string(key) && reflect.DeepEqual(old.Metadata, d.Metadata) {
			continue
		}
		d.Revision = key
		upserts = append(upserts, d)
	}
	deletes := make([]string, 0)
	for id := range s.manifest.Docs {
		if _, ok := seen[id]; !ok {
			deletes = append(deletes, id)
		}
	}
	sort.Strings(deletes)
	if len(upserts) == 0 && len(deletes) == 0 {
		s.literalDocs = nextLiteral
		s.literalBytes = nextLiteralBytes
		s.literalReady = true
		s.literalOrder = nextOrder
		s.literalOrderBytes = literalOrderSize(nextOrder)
		s.literalOrderReady = nextOrderReady
		return nil
	}
	if err := s.applyLocked(ctx, upserts, deletes); err != nil {
		return err
	}
	s.literalDocs = nextLiteral
	s.literalBytes = nextLiteralBytes
	s.literalReady = true
	s.literalOrder = nextOrder
	s.literalOrderBytes = literalOrderSize(nextOrder)
	s.literalOrderReady = nextOrderReady
	return nil
}

// NeedsReconcile reports whether the durable index snapshot differs from
// docs without mutating the index or building its query-time projections.
// Callers can use this to move expensive full-corpus indexing into a short-lived
// worker process while keeping the long-lived UI process read-only.
func (i *Index) needsReconcile(docs []Doc) (bool, error) {
	s, err := i.getState()
	if err != nil {
		return false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return false, errors.New("search: index is closed")
	}
	if s.poisoned {
		return false, errors.New("search: index transaction is incomplete; close and reopen to rebuild")
	}
	if len(docs) != len(s.manifest.Docs) {
		return true, nil
	}
	seen := make(map[string]struct{}, len(docs))
	for _, d := range docs {
		if err := validateDocument(d); err != nil {
			return false, err
		}
		if _, ok := seen[d.ID]; ok {
			return false, fmt.Errorf("search: duplicate document ID %q", d.ID)
		}
		seen[d.ID] = struct{}{}
		revision := d.Revision
		if revision == "" {
			revision = sourceDigest(d.Source)
		}
		old, ok := s.manifest.Docs[d.ID]
		if !ok || old.Path != d.Path || old.Title != d.Title || old.Revision != string(revision) || !reflect.DeepEqual(old.Metadata, d.Metadata) {
			return true, nil
		}
	}
	return false, nil
}

func (i *Index) apply(ctx context.Context, upserts []Doc, deletes []string) error {
	s, err := i.getState()
	if err != nil {
		return err
	}
	prepared := append([]Doc(nil), upserts...)
	s.mu.RLock()
	prepareProjection := s.literalReady
	availableProjectionBytes := int64(0)
	if prepareProjection {
		availableProjectionBytes = literalProjectionBudget - s.literalBytes
		reclaim := make(map[string]struct{}, len(deletes)+len(prepared))
		for _, id := range deletes {
			reclaim[id] = struct{}{}
		}
		for _, d := range prepared {
			reclaim[d.ID] = struct{}{}
		}
		for id := range reclaim {
			if old, ok := s.literalDocs[id]; ok {
				availableProjectionBytes += old.bytes(id)
			}
		}
		availableProjectionBytes = min(availableProjectionBytes, literalProjectionBudget)
	}
	s.mu.RUnlock()
	projections := make(map[string]literalDoc)
	if prepareProjection {
		for n := range prepared {
			if prepared[n].Revision == "" {
				prepared[n].Revision = sourceDigest(prepared[n].Source)
			}
		}
		projections = prepareLiteralProjections(prepared, availableProjectionBytes)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("search: index is closed")
	}
	if s.poisoned {
		return errors.New("search: index transaction is incomplete; close and reopen to rebuild")
	}
	if err := s.applyLocked(ctx, prepared, deletes); err != nil {
		return err
	}
	if s.literalReady {
		s.applyLiteralProjection(prepared, deletes, projections)
	}
	s.applyLiteralOrder(prepared, deletes)
	return nil
}

func (s *indexState) applyLocked(ctx context.Context, upserts []Doc, deletes []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	upsertIDs := make(map[string]struct{}, len(upserts))
	for _, d := range upserts {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := validateDocument(d); err != nil {
			return err
		}
		if _, ok := upsertIDs[d.ID]; ok {
			return fmt.Errorf("search: duplicate upsert ID %q", d.ID)
		}
		upsertIDs[d.ID] = struct{}{}
	}
	deleteSet := make(map[string]struct{}, len(deletes)+len(upserts))
	explicitDeletes := make(map[string]struct{}, len(deletes))
	for _, id := range deletes {
		if id == "" {
			return errors.New("search: empty delete ID")
		}
		deleteSet[id] = struct{}{}
		if _, replaced := upsertIDs[id]; !replaced {
			explicitDeletes[id] = struct{}{}
		}
	}
	for id := range upsertIDs {
		deleteSet[id] = struct{}{}
	}
	deleteIDs := make([]string, 0, len(explicitDeletes))
	for id := range explicitDeletes {
		deleteIDs = append(deleteIDs, id)
	}
	sort.Strings(deleteIDs)
	if len(upserts) == 0 && len(deleteIDs) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := writeDirtyMarker(s.storage, dirtyName); err != nil {
		return fmt.Errorf("search: mark index transaction dirty: %w", err)
	}
	s.poisoned = true
	// The backend commits each bounded batch independently. The marker makes a
	// partial operation recoverable; it is cleared only after the final manifest.
	for at := 0; at < len(deleteIDs); at += nativeDeleteBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(at+nativeDeleteBatchSize, len(deleteIDs))
		if err := s.backend.apply(nil, deleteIDs[at:end]); err != nil {
			return fmt.Errorf("search: apply delete batch %d: %w", at/nativeDeleteBatchSize, err)
		}
	}
	for at := 0; at < len(upserts); {
		if err := ctx.Err(); err != nil {
			return err
		}
		end, sourceBytes := at, 0
		for end < len(upserts) && end-at < nativeUpsertBatchSize {
			d := upserts[end]
			size := len(d.Source) + len(d.Title) + len(d.Path)
			for _, value := range d.Metadata.Aliases {
				size += len(value)
			}
			for _, value := range d.Metadata.Tags {
				size += len(value)
			}
			if end > at && sourceBytes+size > nativeBatchSourceBytes {
				break
			}
			sourceBytes += size
			end++
		}
		batch := make([]Doc, 0, end-at)
		for _, input := range upserts[at:end] {
			d := input // shallow copy; Source and metadata strings remain caller-owned.
			if d.Revision == "" {
				d.Revision = sourceDigest(d.Source)
			}
			batch = append(batch, d)
		}
		if err := s.backend.apply(batch, nil); err != nil {
			return fmt.Errorf("search: apply upsert batch %d: %w", at/nativeUpsertBatchSize, err)
		}
		at = end
	}
	if err := s.backend.reload(); err != nil {
		return err
	}
	next := manifest{Version: 1, Docs: make(map[string]manifestRecord, len(s.manifest.Docs)+len(upserts))}
	for id, rec := range s.manifest.Docs {
		if _, removed := deleteSet[id]; !removed {
			next.Docs[id] = rec
		}
	}
	for _, d := range upserts {
		revision := d.Revision
		if revision == "" {
			revision = sourceDigest(d.Source)
		}
		next.Docs[d.ID] = manifestRecord{Path: d.Path, Title: d.Title, Revision: string(revision), Metadata: d.Metadata.Clone()}
	}
	if err := writeManifest(s.storage, manifestName, next); err != nil {
		return fmt.Errorf("search: commit succeeded but manifest update failed: %w", err)
	}
	if err := clearDirtyMarker(s.storage, dirtyName); err != nil {
		return fmt.Errorf("search: commit succeeded but dirty marker could not be cleared: %w", err)
	}
	s.manifest = next
	s.poisoned = false
	return nil
}

func writeDirtyMarker(storage Persistence, path string) error {
	return storage.WriteAndSync(path, []byte("transaction in progress\n"), 0o600)
}

func clearDirtyMarker(storage Persistence, path string) error {
	return storage.RemoveAndSync(path)
}

func validateDocument(d Doc) error {
	if d.ID == "" || d.Path == "" {
		return errors.New("search: document ID and path are required")
	}
	if !utf8.ValidString(d.ID) || !utf8.ValidString(d.Path) || !utf8.ValidString(d.Title) || !utf8.ValidString(d.Source) || !utf8.ValidString(string(d.Revision)) {
		return fmt.Errorf("search: document %q contains invalid UTF-8", d.ID)
	}
	return nil
}

func sourceDigest(source string) document.Revision {
	sum := sha256.Sum256([]byte(source))
	return document.Revision(hex.EncodeToString(sum[:]))
}

func hanOnly(source string) string {
	var out strings.Builder
	out.Grow(len(source))
	hasHan, previousHan := false, false
	for _, r := range source {
		if unicode.Is(unicode.Han, r) {
			// Defer the separator until another Han rune arrives. This is
			// equivalent to collapsing intervening non-Han runs with Fields,
			// without allocating builder and Fields copies.
			if hasHan && !previousHan {
				out.WriteByte(' ')
			}
			out.WriteRune(r)
			hasHan, previousHan = true, true
		} else {
			previousHan = false
		}
	}
	return out.String()
}

func (i *Index) close() error {
	s, err := i.getState()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("search: index already closed")
	}
	s.closed = true
	s.literalDocs = nil
	s.literalBytes = 0
	s.literalOrder = nil
	s.literalOrderBytes = 0
	s.literalOrderReady = false
	engineErr := s.backend.close()
	lockErr := s.fileLock.Unlock()
	return errors.Join(wrapCloseError("close index", engineErr), wrapCloseError("release index lock", lockErr))
}

func wrapCloseError(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("search: %s: %w", action, err)
}

// A conservative guard prevents invalid numeric scores from disrupting sort.
func safeScore(score float64) float64 {
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return 0
	}
	return score
}
