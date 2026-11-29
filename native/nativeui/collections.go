package nativeui

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"muse/locales"
	mdoc "muse/markdown"
	library "muse/nativeui/workbench/features/library"
	"muse/nativeui/workbench/features/linkpreview"
	"muse/nativeui/workbench/features/vaulthome"
	componenticons "muse/nativeui/workbench/framework/components/icons"
	markdownui "muse/nativeui/workbench/framework/markdown"
)

// refreshLibrary rebuilds the collection-first projection only when the vault
// revision or the recent list changed. The projection is pure; this method
// owns the cache key and invalidation of derived previews.
func (a *App) refreshLibrary() {
	if a == nil {
		return
	}
	recents := a.libraryRecentPaths()
	recentKey := strings.Join(recents, "\n")
	if a.libraryReady && a.libraryRoot == a.root &&
		a.libraryFilesRevision == a.vaultSnapshot.FilesRevision &&
		a.libraryIndexRevision == a.vaultSnapshot.IndexRevision &&
		a.libraryRecentKey == recentKey {
		return
	}
	var port library.VaultPort
	if a.vault != nil {
		port = a.vault
	}
	a.librarySnapshot = library.Build(a.root, port, recents)
	a.libraryRoot = a.root
	a.libraryFilesRevision = a.vaultSnapshot.FilesRevision
	a.libraryIndexRevision = a.vaultSnapshot.IndexRevision
	a.libraryRecentKey = recentKey
	a.libraryReady = true
	a.previewDocs = make(map[string]*mdoc.Doc)
	a.homeCards = make(map[homeCardKey]vaulthome.Card)
	// A rebuilt snapshot changes the projection even when its revisions did
	// not move, as a new recent list does: the overview's cache re-derives.
	a.homeViewReady = false
	if _, ok := a.librarySnapshot.Collection(a.activeCollection); !ok {
		a.activeCollection = library.IDRecent
		if _, ok := a.librarySnapshot.Collection(a.activeCollection); !ok {
			a.activeCollection = library.IDAll
		}
	}
}

func (a *App) libraryRecentPaths() []string {
	if a == nil || a.recentItems == nil {
		return nil
	}
	entries := a.recentItems.LiveNotes(a.root, 8)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if relative, ok := a.vaultRelativePath(entry.Path); ok {
			paths = append(paths, relative)
		}
	}
	return paths
}

func (a *App) markRecent(path string) {
	if a == nil || a.recentItems == nil || strings.TrimSpace(path) == "" {
		return
	}
	_ = a.recentItems.Add(path, false)
}

// selectCollection is the navigation entry point for the collection-first
// sidebar. It returns to the overview even when notes are already open.
func (a *App) selectCollection(id string) {
	if a == nil || strings.TrimSpace(id) == "" {
		return
	}
	if _, ok := a.librarySnapshot.Collection(id); !ok {
		return
	}
	a.activeCollection = id
	a.homeVisible = true
	a.homeSearch = ""
	a.homeScroll = ui.ScrollState{}
	a.homeGrid = vaulthome.GridState{}
	a.invalidate()
}

func (a *App) showHome() {
	if a == nil {
		return
	}
	a.homeVisible = true
	a.invalidate()
}

func (a *App) activeDirectory() string {
	if a == nil {
		return ""
	}
	if collection, ok := a.activeCollectionModel(); ok && collection.Kind == library.Folder && collection.Folder != "" {
		return filepath.Join(a.root, collection.Folder)
	}
	return a.root
}

func (a *App) activeCollectionModel() (library.Collection, bool) {
	if a == nil {
		return library.Collection{}, false
	}
	return a.librarySnapshot.Collection(a.activeCollection)
}

// homeViewKey identifies one projection of the overview's cards: the
// collection at a vault revision, under a search text, in a presentation.
type homeViewKey struct {
	root       string
	collection string
	files      uint64
	index      uint64
	search     string
	mode       int
}

// homeCardList returns the overview's cards, its note count and a revision
// that changes with them. A frame reuses the slice it built the frame before:
// the collection is filtered and projected only when the vault revision, the
// search text, the mode or the collection changes.
func (a *App) homeCardList() (cards []vaulthome.Card, count int, revision uint64) {
	key := a.overviewKey()
	if a.homeViewReady && a.homeViewKey == key {
		return a.homeViewCards, a.homeViewCount, a.homeViewRevision
	}
	notes := a.homeNotes(key)
	cards = make([]vaulthome.Card, len(notes))
	for i := range notes {
		cards[i] = a.homeCard(notes[i])
		cards[i].Variant = i
	}
	a.homeViewKey = key
	a.homeViewCards = cards
	a.homeViewCount = len(notes)
	a.homeViewReady = true
	a.homeViewRevision++
	return cards, len(notes), a.homeViewRevision
}

func (a *App) overviewKey() homeViewKey {
	return homeViewKey{
		root: a.root, collection: a.activeCollection,
		files: a.libraryFilesRevision, index: a.libraryIndexRevision,
		search: searchKey(a.homeSearch), mode: a.homeMode,
	}
}

// searchKey is the text a search matches: trimmed, in the case the filter
// compares in. The cache keys on it, so "Note" and "note " are one query.
func searchKey(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

// activeCollectionNotes is the collection's notes under the current search.
func (a *App) activeCollectionNotes() []library.Note {
	return a.homeNotes(a.overviewKey())
}

// homeNotes returns the notes of the key's collection that its search keeps.
func (a *App) homeNotes(key homeViewKey) []library.Note {
	notes := a.librarySnapshot.NotesFor(key.collection)
	if key.search == "" {
		return notes
	}
	filtered := make([]library.Note, 0, len(notes))
	for _, note := range notes {
		if strings.Contains(strings.ToLower(note.Title), key.search) ||
			strings.Contains(strings.ToLower(note.Body), key.search) {
			filtered = append(filtered, note)
		}
	}
	return filtered
}

func (a *App) collectionLabel(collection library.Collection) string {
	switch collection.Kind {
	case library.Inbox:
		return locales.CollectionInbox()
	case library.All:
		return locales.CollectionAll()
	case library.Recent:
		return locales.CollectionRecent()
	case library.Archive:
		return locales.CollectionArchive()
	default:
		return collection.Label
	}
}

func (a *App) collectionIcon(collection library.Collection) *ui.SVG {
	switch collection.Kind {
	case library.Inbox:
		return componenticons.Inbox()
	case library.All:
		return componenticons.Grid()
	case library.Recent:
		return componenticons.Clock()
	case library.Archive:
		return componenticons.Archive()
	case library.Type:
		return componenticons.File()
	default:
		if a.navIconPicker != nil && collection.Folder != "" {
			if icon := a.navIconPicker.IconForPath(filepath.Join(a.root, collection.Folder), true); icon != nil {
				return icon
			}
		}
		return componenticons.Folder()
	}
}

func (a *App) noteIcon(note library.Note) *ui.SVG {
	if a == nil || a.navIconPicker == nil || note.Path == "" {
		return componenticons.Note()
	}
	absolute := filepath.Join(a.root, filepath.FromSlash(note.Path))
	if id := a.navIconPicker.IconID(absolute); id != "" {
		if icon, ok := componenticons.Lookup(id); ok {
			return icon
		}
	}
	return componenticons.Note()
}

// homeCardKey identifies one note's overview projection at a library
// revision. A new snapshot clears the cache, and the revisions also keep a
// still-rendered old card from being served after the snapshot moved on.
type homeCardKey struct {
	path          string
	filesRevision uint64
	indexRevision uint64
}

// homeCard returns the overview card for a note, parsing and preparing its
// preview only once per library revision instead of once per frame.
func (a *App) homeCard(note library.Note) vaulthome.Card {
	key := homeCardKey{path: note.Path, filesRevision: a.libraryFilesRevision, indexRevision: a.libraryIndexRevision}
	if card, ok := a.homeCards[key]; ok {
		return card
	}
	card := vaulthome.Card{
		Path: note.Path, Title: note.Title, Tags: note.Tags,
		Doc: a.previewDoc(note), Meta: note.Folder, Preview: a.previewOptions(note),
	}
	if a.homeCards == nil {
		a.homeCards = make(map[homeCardKey]vaulthome.Card)
	}
	a.homeCards[key] = card
	return card
}

func (a *App) previewDoc(note library.Note) *mdoc.Doc {
	if a.previewDocs == nil {
		a.previewDocs = make(map[string]*mdoc.Doc)
	}
	if doc, ok := a.previewDocs[note.Path]; ok {
		return doc
	}
	doc := mdoc.Parse(linkpreview.PreviewSource(note.Body, 0))
	a.previewDocs[note.Path] = doc
	return doc
}

// previewOptions is the hover-preview environment reused by overview cards:
// the same image resolution and read-only Markdown pipeline, with the card
// setting its own smaller body size.
func (a *App) previewOptions(note library.Note) markdownui.Options {
	base := a.root
	if note.Path != "" {
		base = filepath.Dir(filepath.Join(a.root, filepath.FromSlash(note.Path)))
	}
	return markdownui.Options{
		BodyFontSize: 11.5, Padding: 0.01, BaseDir: base, AssetRoot: a.root,
		ImageCacheStore: a.imageCacheStore, LocalFiles: a.imageLocalFiles,
		ResolveImage: a.resolveVaultImage, OnAsync: a.invalidate,
	}
}
