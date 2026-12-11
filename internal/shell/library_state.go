package shell

import (
	library "github.com/wheregrassdreams/tarn/internal/application/library"
)

// libraryState owns the collection-first projection: the snapshot derived
// from the vault, the key it was built under, and the collection the sidebar
// and overview show. Grouping it keeps that bookkeeping in one place.
type libraryState struct {
	snapshot library.CollectionSnapshot
	// root, filesRevision, indexRevision and recentKey are the cache key
	// refreshLibrary checks before rebuilding the snapshot.
	root          string
	filesRevision uint64
	indexRevision uint64
	recentKey     string
	ready         bool
	// activeCollection is the collection the overview shows; selecting a row
	// sets it, and a snapshot that loses it falls back to recent then all.
	activeCollection string
}
