package workspace

import (
	"errors"
	"path/filepath"
	"strings"
)

// MaxPlaceEntries caps one vault's place cache. The cache is disposable and
// rewritten as a whole, so the cap keeps the JSON small without making a
// lookup expensive. A window's navigation history is capped separately.
const MaxPlaceEntries = 200

// PlaceRepository persists one vault's places and checks whether a stored
// path still exists, so a cache can prune documents that were deleted while
// Muse was not running.
type PlaceRepository interface {
	Load(root string) ([]Position, error)
	Save(root string, places []Position) error
	Exists(path string) bool
}

// PlaceCache owns one vault's remembered places: one entry per note, most
// recently left first, with deleted paths pruned on load and before every
// save. Serialization and path checks are repository ports.
type PlaceCache struct {
	repository PlaceRepository
	root       string
	entries    []Position
}

// NewPlaceCache loads a vault's cache. A missing or malformed cache is an
// empty one: places are disposable, and a broken file must not stop the app.
func NewPlaceCache(repository PlaceRepository, root string) *PlaceCache {
	cache := &PlaceCache{repository: repository, root: filepath.Clean(root)}
	if cache.root == "." || cache.root == "" {
		cache.root = ""
	}
	cache.load()
	return cache
}

func (c *PlaceCache) Root() string {
	if c == nil {
		return ""
	}
	return c.root
}

func (c *PlaceCache) load() {
	if c == nil || c.repository == nil || c.root == "" {
		return
	}
	places, err := c.repository.Load(c.root)
	if err != nil {
		return
	}
	seen := make(map[string]bool, len(places))
	for _, place := range places {
		place.Path = filepath.Clean(place.Path)
		if place.Path == "." || place.Path == "" || place.Zero() || seen[place.Path] || !c.repository.Exists(place.Path) {
			continue
		}
		seen[place.Path] = true
		c.entries = append(c.entries, place.clone())
		if len(c.entries) == MaxPlaceEntries {
			break
		}
	}
}

// Get returns a copy of the place stored for a path.
func (c *PlaceCache) Get(path string) (Position, bool) {
	if c == nil || path == "" {
		return Position{}, false
	}
	path = filepath.Clean(path)
	for _, place := range c.entries {
		if place.Path == path {
			return place.clone(), true
		}
	}
	return Position{}, false
}

// Put remembers a document's place, replacing an older place for the same
// note and moving it to the front. A zero place removes the entry: a note
// left at its start should not keep an older place that would jump on open.
func (c *PlaceCache) Put(place Position) bool {
	if c == nil || c.root == "" || place.Path == "" {
		return false
	}
	place.Path = filepath.Clean(place.Path)
	if place.Path == "." {
		return false
	}
	before := len(c.entries)
	entries := c.entries[:0]
	for _, current := range c.entries {
		if current.Path != place.Path {
			entries = append(entries, current)
		}
	}
	c.entries = entries
	replaced := len(c.entries) != before
	if !place.Zero() {
		c.entries = append([]Position{place.clone()}, c.entries...)
		if len(c.entries) > MaxPlaceEntries {
			c.entries = c.entries[:MaxPlaceEntries]
		}
	}
	return replaced || !place.Zero()
}

// Entries returns a detached snapshot, most recently left first.
func (c *PlaceCache) Entries() []Position {
	if c == nil {
		return nil
	}
	entries := make([]Position, len(c.entries))
	for i, place := range c.entries {
		entries[i] = place.clone()
	}
	return entries
}

// Prune drops entries whose files no longer exist. It reports how many were
// removed so a caller can decide whether the cache needs a save.
func (c *PlaceCache) Prune() int {
	if c == nil || c.repository == nil {
		return 0
	}
	entries := c.entries[:0]
	for _, place := range c.entries {
		if place.Path != "" && c.repository.Exists(place.Path) {
			entries = append(entries, place)
		}
	}
	removed := len(c.entries) - len(entries)
	c.entries = entries
	return removed
}

// Save prunes deleted paths and writes the bounded file. It is called on the
// owner thread; the repository does the file work.
func (c *PlaceCache) Save() error {
	if c == nil || c.repository == nil || c.root == "" {
		return errors.New("workspace: place repository is not configured")
	}
	c.Prune()
	return c.repository.Save(c.root, c.Entries())
}

// NormalizePlacePath cleans a path the same way the cache keys it. Callers
// that compare a captured editor path with a stored one use this so both
// spellings name one entry.
func NormalizePlacePath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	return filepath.Clean(path)
}
