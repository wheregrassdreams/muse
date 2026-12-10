package shell

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	library "github.com/wheregrassdreams/tarn/internal/application/library"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	mdoc "github.com/wheregrassdreams/tarn/internal/markdown"
	"github.com/wheregrassdreams/tarn/internal/shell/features/linkpreview"
	"github.com/wheregrassdreams/tarn/internal/shell/features/sidebar"
	"github.com/wheregrassdreams/tarn/internal/shell/features/vaulthome"
	componenticons "github.com/wheregrassdreams/tarn/internal/ui/icons"
	markdownui "github.com/wheregrassdreams/tarn/internal/ui/markdown"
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
	if a.library.ready && a.library.root == a.root &&
		a.library.filesRevision == a.workspace.vaultSnapshot.FilesRevision &&
		a.library.indexRevision == a.workspace.vaultSnapshot.IndexRevision &&
		a.library.recentKey == recentKey {
		return
	}
	var port library.VaultPort
	if a.workspace.vault != nil {
		port = a.workspace.vault
	}
	a.library.snapshot = library.Build(a.root, port, recents)
	a.library.root = a.root
	a.library.filesRevision = a.workspace.vaultSnapshot.FilesRevision
	a.library.indexRevision = a.workspace.vaultSnapshot.IndexRevision
	a.library.recentKey = recentKey
	a.library.ready = true
	a.previewDocs = make(map[string]*mdoc.Doc)
	a.home.cards = make(map[homeCardKey]vaulthome.Card)
	// A rebuilt snapshot changes the projection even when its revisions did
	// not move, as a new recent list does: the overview's caches re-derive.
	a.home.viewReady = false
	a.home.filterReady = false
	if _, ok := a.library.snapshot.Collection(a.library.activeCollection); !ok {
		a.library.activeCollection = library.IDRecent
		if _, ok := a.library.snapshot.Collection(a.library.activeCollection); !ok {
			a.library.activeCollection = library.IDAll
		}
	}
	// A rename does not outlive the type it edits: a snapshot without it has
	// no row to hold the field.
	if a.renameState.inline != nil && a.renameState.inline.Kind == sidebar.RenameKindType {
		if _, ok := a.library.snapshot.Collection(a.renameState.inline.ID); !ok {
			a.renameState.inline = nil
		}
	}
}

// libraryRecentPaths is the overview's Recent collection: notes only, because
// that collection is by definition a list of notes ("Inbox", "All notes",
// "Recent"). Pictures are recent documents too, but they are shown by the
// search pane's recent list rather than projected as note cards here.
func (a *App) libraryRecentPaths() []string {
	if a == nil || a.storage.recents == nil {
		return nil
	}
	entries := a.storage.recents.LiveNotes(a.root, 8)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if relative, ok := a.vaultRelativePath(entry.Path); ok {
			paths = append(paths, relative)
		}
	}
	return paths
}

func (a *App) markRecent(path string) {
	if a == nil || a.storage.recents == nil || strings.TrimSpace(path) == "" {
		return
	}
	_ = a.storage.recents.Add(path, false)
}

// selectCollection is the navigation entry point for the collection-first
// sidebar. It returns to the overview even when notes are already open.
func (a *App) selectCollection(id string) {
	if a == nil || strings.TrimSpace(id) == "" {
		return
	}
	if _, ok := a.library.snapshot.Collection(id); !ok {
		return
	}
	a.library.activeCollection = id
	a.home.visible = true
	a.home.search = ""
	a.home.scroll = ui.ScrollState{}
	a.home.grid = vaulthome.GridState{}
	a.invalidate()
}

func (a *App) showHome() {
	if a == nil {
		return
	}
	a.home.visible = true
	a.invalidate()
}

func (a *App) activeDirectory() string {
	if a == nil {
		return ""
	}
	collection, ok := a.activeCollectionModel()
	if !ok {
		return a.root
	}
	face := collectionFaceFor(collection.Kind)
	if !face.folderScoped || collection.Folder == "" {
		return a.root
	}
	return filepath.Join(a.root, collection.Folder)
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

// homeFilterKey identifies the notes a search left. It is a prefix of the
// view key so a growing query can narrow the previous result instead of
// scanning the whole collection again.
type homeFilterKey struct {
	root       string
	collection string
	files      uint64
	index      uint64
	query      string
}

func (a *App) activeCollectionModel() (library.Collection, bool) {
	if a == nil {
		return library.Collection{}, false
	}
	return a.library.snapshot.Collection(a.library.activeCollection)
}

// homeCardList returns the overview's cards, its note count and a revision
// that changes with them. A frame reuses the slice it built the frame before:
// the collection is filtered and projected only when the vault revision, the
// search text, the mode or the collection changes.
func (a *App) homeCardList() (cards []vaulthome.Card, count int, revision uint64) {
	key := a.overviewKey()
	if a.home.viewReady && a.home.viewKey == key {
		return a.home.viewCards, a.home.viewCount, a.home.viewRevision
	}
	notes := a.filteredHomeNotes(key)
	cards = make([]vaulthome.Card, len(notes))
	for i := range notes {
		cards[i] = a.homeCard(notes[i])
		cards[i].Variant = i
	}
	a.home.viewKey = key
	a.home.viewCards = cards
	a.home.viewCount = len(notes)
	a.home.viewReady = true
	a.home.viewRevision++
	return cards, len(notes), a.home.viewRevision
}

func (a *App) overviewKey() homeViewKey {
	return homeViewKey{
		root: a.root, collection: a.library.activeCollection,
		files: a.library.filesRevision, index: a.library.indexRevision,
		search: searchKey(a.home.search), mode: a.home.mode,
	}
}

// searchKey is the text a search matches: trimmed, in the case the filter
// compares in. The cache keys on it, so "Note" and "note " are one query.
func searchKey(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

// activeCollectionNotes is the collection's notes under the current search.
// It is cached by revision and query; a frame never rescans the collection.
func (a *App) activeCollectionNotes() []library.Note {
	key := a.overviewKey()
	return a.filteredHomeNotes(key)
}

// filteredHomeNotes returns the notes of the key's collection that its search
// keeps. The last result is reused when the query only grew, so each keystroke
// narrows what the previous one matched rather than walking every note again.
func (a *App) filteredHomeNotes(key homeViewKey) []library.Note {
	fkey := homeFilterKey{
		root: key.root, collection: key.collection,
		files: key.files, index: key.index, query: key.search,
	}
	if a.home.filterReady && a.home.filterKey == fkey {
		return a.home.filterNotes
	}
	var base []library.Note
	reuse := a.home.filterReady &&
		a.home.filterKey.root == fkey.root &&
		a.home.filterKey.collection == fkey.collection &&
		a.home.filterKey.files == fkey.files &&
		a.home.filterKey.index == fkey.index &&
		strings.HasPrefix(fkey.query, a.home.filterKey.query)
	if reuse {
		base = a.home.filterNotes
	} else {
		base = a.library.snapshot.NotesFor(key.collection)
	}
	notes := base
	if key.search != "" {
		notes = make([]library.Note, 0, len(base))
		for _, note := range base {
			if strings.Contains(strings.ToLower(note.Title), key.search) ||
				strings.Contains(strings.ToLower(note.Body), key.search) {
				notes = append(notes, note)
			}
		}
	}
	a.home.filterKey = fkey
	a.home.filterNotes = notes
	a.home.filterReady = true
	return notes
}

// collectionFace is the UI policy for one collection Kind: how it is named
// and drawn, whether the sidebar lists it, whether it carries a note count,
// and whether a new note made from it belongs inside its folder. The face
// lives in nativeui, not in library, because copy and icons are presentation.
type collectionFace struct {
	label        func(library.Collection) string
	icon         func(*App, library.Collection) *ui.SVG
	inSidebar    bool
	counted      bool
	folderScoped bool
}

// collectionFaces is the one place a Kind's presentation is decided: a new
// Kind is added here rather than to five switches.
var collectionFaces = map[library.Kind]collectionFace{
	library.Inbox: {
		label: func(library.Collection) string { return i18n.CollectionInbox() },
		icon:  staticCollectionIcon(componenticons.Inbox), inSidebar: true, counted: true,
	},
	library.All: {
		label: func(library.Collection) string { return i18n.CollectionAll() },
		icon:  staticCollectionIcon(componenticons.AllNotes), inSidebar: true, counted: true,
	},
	library.Recent: {
		label: func(library.Collection) string { return i18n.CollectionRecent() },
		icon:  staticCollectionIcon(componenticons.Clock), inSidebar: true,
	},
	library.Archive: {
		label: func(library.Collection) string { return i18n.CollectionArchive() },
		icon:  staticCollectionIcon(componenticons.Archive), inSidebar: true,
	},
	library.Folder: {
		label: plainCollectionLabel, icon: folderCollectionIcon,
		inSidebar: false, folderScoped: true,
	},
	library.Type: {
		label: plainCollectionLabel,
		icon:  staticCollectionIcon(componenticons.File), inSidebar: true,
	},
	library.Query: {
		label: plainCollectionLabel,
		icon:  staticCollectionIcon(componenticons.Search), inSidebar: true,
	},
}

// defaultCollectionFace keeps an unregistered Kind readable and listed, drawn
// as a folder and uncounted, matching the switches this table replaced.
var defaultCollectionFace = collectionFace{
	label: plainCollectionLabel, icon: folderCollectionIcon, inSidebar: true,
}

// collectionFaceFor resolves a Kind's policy, falling back to the plain face
// so a Kind the table does not know still renders.
func collectionFaceFor(kind library.Kind) collectionFace {
	if face, ok := collectionFaces[kind]; ok {
		return face
	}
	return defaultCollectionFace
}

// plainCollectionLabel is the authored label a folder, type or query carries.
func plainCollectionLabel(collection library.Collection) string { return collection.Label }

// staticCollectionIcon adapts a fixed glyph to a face's icon policy.
func staticCollectionIcon(icon func() *ui.SVG) func(*App, library.Collection) *ui.SVG {
	return func(*App, library.Collection) *ui.SVG { return icon() }
}

// folderCollectionIcon is a folder collection's navigation icon, which is
// per-path policy rather than a fixed glyph.
func folderCollectionIcon(a *App, collection library.Collection) *ui.SVG {
	if a != nil && a.surfaces.navIconPicker != nil && collection.Folder != "" {
		if icon := a.surfaces.navIconPicker.IconForPath(filepath.Join(a.root, collection.Folder), true); icon != nil {
			return icon
		}
	}
	return componenticons.Folder()
}

func (a *App) collectionLabel(collection library.Collection) string {
	return collectionFaceFor(collection.Kind).label(collection)
}

func (a *App) collectionIcon(collection library.Collection) *ui.SVG {
	return collectionFaceFor(collection.Kind).icon(a, collection)
}

func (a *App) noteIcon(note library.Note) *ui.SVG {
	if a == nil || a.surfaces.navIconPicker == nil || note.Path == "" {
		return componenticons.Note()
	}
	absolute := filepath.Join(a.root, filepath.FromSlash(note.Path))
	if id := a.surfaces.navIconPicker.IconID(absolute); id != "" {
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
	key := homeCardKey{path: note.Path, filesRevision: a.library.filesRevision, indexRevision: a.library.indexRevision}
	if card, ok := a.home.cards[key]; ok {
		return card
	}
	card := vaulthome.Card{
		Path: note.Path, Title: note.Title, Tags: note.Tags,
		Doc: a.previewDoc(note), Meta: note.Folder, Preview: a.previewOptions(note),
	}
	if a.home.cards == nil {
		a.home.cards = make(map[homeCardKey]vaulthome.Card)
	}
	a.home.cards[key] = card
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
		ImageCacheStore: a.storage.imageCache, LocalFiles: a.storage.imageFiles,
		ResolveImage: a.resolveVaultImage, OnAsync: a.invalidate,
	}
}
