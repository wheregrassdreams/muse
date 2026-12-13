package files

import (
	"path/filepath"
	"reflect"
	"sync"
)

// CatalogSession is the read capability needed to project catalog entries
// for the active vault. The concrete lifecycle remains owned by application/vault.
type CatalogSession interface {
	Children(directory string) []Entry
	Entry(path string) (Entry, bool)
}

// CatalogVersion identifies one ready projection of a vault's file inventory.
// An unready inventory is never cached as an empty directory.
type CatalogVersion struct {
	Ready    bool
	Revision uint64
}

// DirectoryCatalog memoizes directory projections for one active vault
// session and catalog revision. The catalog remains the source of truth;
// explicit invalidation is available for local mutations ahead of watcher
// reconciliation.
type DirectoryCatalog struct {
	mu           sync.RWMutex
	sessionID    uintptr
	sessionValid bool
	version      CatalogVersion
	entries      map[string][]Entry
	generation   uint64
}

// catalogSessionID identifies a pointer-backed session without comparing
// interface values: a CatalogSession may be a struct with slices, which is
// not comparable with ==. A value session is never cached.
func catalogSessionID(session CatalogSession) (uintptr, bool) {
	if session == nil {
		return 0, false
	}
	v := reflect.ValueOf(session)
	switch v.Kind() {
	case reflect.Ptr, reflect.Chan, reflect.Map, reflect.Func, reflect.UnsafePointer:
		return v.Pointer(), true
	default:
		return 0, false
	}
}

func NewDirectoryCatalog() *DirectoryCatalog {
	return &DirectoryCatalog{entries: make(map[string][]Entry)}
}

func (c *DirectoryCatalog) Children(session CatalogSession, directory string, version CatalogVersion) []Entry {
	if c == nil || session == nil {
		return nil
	}
	key := filepath.ToSlash(filepath.Clean(directory))
	id, cacheable := catalogSessionID(session)
	c.mu.Lock()
	same := cacheable && c.sessionValid && c.sessionID == id
	if !same || c.version != version {
		c.sessionID, c.sessionValid = id, cacheable
		c.version = version
		c.entries = make(map[string][]Entry)
		c.generation++
	}
	if !version.Ready {
		c.mu.Unlock()
		return nil
	}
	if cacheable {
		if entries, ok := c.entries[key]; ok {
			out := append([]Entry(nil), entries...)
			c.mu.Unlock()
			return out
		}
	}
	generation := c.generation
	c.mu.Unlock()

	entries := session.Children(key)
	if !cacheable {
		return entries
	}
	c.mu.Lock()
	if c.generation == generation && c.sessionID == id && c.version == version {
		c.entries[key] = append([]Entry(nil), entries...)
	}
	c.mu.Unlock()
	return entries
}

func (c *DirectoryCatalog) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.generation++
	c.entries = make(map[string][]Entry)
	c.mu.Unlock()
}

func (c *DirectoryCatalog) CloseSession(session CatalogSession) {
	if c == nil {
		return
	}
	id, ok := catalogSessionID(session)
	c.mu.Lock()
	if session == nil || !ok || !c.sessionValid || c.sessionID == id {
		c.sessionID, c.sessionValid = 0, false
		c.version = CatalogVersion{}
		c.generation++
		c.entries = make(map[string][]Entry)
	}
	c.mu.Unlock()
}
