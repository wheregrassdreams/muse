package search

import "github.com/wheregrassdreams/tarn/document"

// backend is the term-index engine behind Index. The manifest, its dirty
// marker, the index lock, batching policy, overlays, literal scanning,
// reconciliation diffing, and ranking stay in the shared layer; a backend owns
// only the on-disk term index, its schema, and its queries.
//
// Two implementations exist:
//
//   - backend_tantivy.go, built with `-tags tantivy`, wraps Anytype's Rust
//     binding and needs cgo.
//   - backend_bleve.go, the default build, is pure Go.
//
// The source text is stored by the backend so literal search and snippets can
// read a document back by ID without touching the vault.
type backend interface {
	// name is the on-disk subdirectory this backend owns, and the name used in
	// recovery messages. Switching backends therefore rebuilds rather than
	// reusing another engine's data.
	name() string

	// open opens or creates the index in dir. A non-nil error for which
	// recoverable reports true means the directory must be quarantined.
	open(dir string) error

	// apply deletes deleteIDs and then adds docs, committing the batch. The
	// caller bounds batch size; an interrupted apply is recovered by the
	// shared dirty-marker policy.
	apply(docs []Doc, deleteIDs []string) error

	// reload makes the latest committed batch visible to searches, for engines
	// whose readers are snapshot-pinned. No-op backends return nil.
	reload() error

	// search runs the plain-text query and returns up to limit stored hits.
	search(text string, limit int) ([]storedHit, error)

	// fetch returns stored hits for the given document IDs in any order.
	fetch(ids []string) ([]storedHit, error)

	close() error

	// recoverable reports whether open failed because the on-disk index is
	// incompatible and should be quarantined and rebuilt.
	recoverable(err error) bool
}

// storedHit is one document as the backend stores and returns it.
type storedHit struct {
	ID       string            `json:"id"`
	Path     string            `json:"path"`
	Revision document.Revision `json:"revision"`
	Source   string            `json:"source"`
	Score    float64           `json:"score"`
}
