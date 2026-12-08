// Package library derives a collection-first projection of a vault: notes,
// the four system collections, and one collection per top-level folder.
//
// It deliberately depends only on stdlib and the vault index contract so that
// it stays a pure, cache-friendly model. UI packages localise labels and render
// the returned values; this package never imports the app or MyGo UI.
package library

import (
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
)

// Kind identifies the shape of a collection.
type Kind uint8

const (
	// Inbox holds root-level notes.
	Inbox Kind = iota + 1
	// All holds every non-archived note.
	All
	// Recent holds non-archived notes in recency order.
	Recent
	// Archive holds archived notes.
	Archive
	// Folder holds non-archived notes below one top-level folder.
	Folder
	// Type holds non-archived notes whose frontmatter names the type,
	// "Note" for one that names none.
	Type
)

// Collection IDs. Folder collection IDs are "folder:" plus the folder name,
// and type collection IDs "type:" plus the type in lower case.
const (
	IDInbox   = "inbox"
	IDAll     = "all"
	IDRecent  = "recent"
	IDArchive = "archive"

	// typeID prefixes a type collection's ID.
	typeID   = "type:"
	folderID = "folder:"
)

// Note is one vault document projected for list and grid views. Values are
// immutable after Build returns; Tags is a private copy of the index tags.
type Note struct {
	// Path is the vault-relative slash path.
	Path string
	// Title is the display title resolved by the vault index.
	Title string
	// Body is the source with a leading YAML frontmatter block removed.
	Body string
	// Folder is the first path segment, or "" for root notes.
	Folder string
	// Type is the document type metadata.
	Type string
	// Tags is a copy of the document tags.
	Tags []string
	// Archived reports the document's archived frontmatter state.
	Archived bool
}

// TypeCollectionID is the collection ID a frontmatter type projects to. The
// sidebar row groups spellings case-insensitively, which is also why renaming
// "Project" moves the type's display entries to "type:project".
func TypeCollectionID(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		key = "note"
	}
	return typeID + key
}

// Collection is a named group of notes. Notes holds indices into
// Snapshot.Notes and therefore encodes the collection's display order.
type Collection struct {
	ID, Label string
	Kind      Kind
	// Folder is the top-level folder name for Folder collections.
	Folder string
	Notes  []int
}

// Snapshot is an immutable projection of a vault at one revision.
type Snapshot struct {
	Root        string
	Notes       []Note
	Collections []Collection
	// Types holds one collection per note type in the frontmatter, "Note"
	// for notes that name none, sorted by label.
	Types []Collection
}

// VaultPort is the narrow vault capability the library model needs. Paths
// returns vault-relative slash paths and Document returns indexed documents.
type VaultPort interface {
	Paths() []string
	Document(path string) (vaultindex.Document, bool)
}

// Build projects a vault into notes and collections. Only Markdown paths are
// considered, paths are deduplicated, and paths without an indexed document are
// skipped. recentPaths is ordered most-recent-first; archived notes are omitted
// from every collection except Archive, and folder collections exist for every
// top-level folder that has any note.
func Build(root string, vault VaultPort, recentPaths []string) Snapshot {
	snapshot := Snapshot{Root: root}
	var paths []string
	if vault != nil {
		paths = vault.Paths()
	}
	seen := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		if p == "" || !strings.EqualFold(path.Ext(p), ".md") {
			continue
		}
		if _, duplicate := seen[p]; duplicate {
			continue
		}
		seen[p] = struct{}{}
		doc, ok := vault.Document(p)
		if !ok {
			continue
		}
		snapshot.Notes = append(snapshot.Notes, Note{
			Path:     p,
			Title:    doc.Title,
			Body:     stripFrontmatter(doc.Source),
			Folder:   topFolder(p),
			Type:     doc.Type,
			Tags:     append([]string(nil), doc.Tags...),
			Archived: doc.Archived,
		})
	}
	sort.Slice(snapshot.Notes, func(i, j int) bool {
		a, b := strings.ToLower(snapshot.Notes[i].Title), strings.ToLower(snapshot.Notes[j].Title)
		if a != b {
			return a < b
		}
		return snapshot.Notes[i].Path < snapshot.Notes[j].Path
	})

	byPath := make(map[string]int, len(snapshot.Notes))
	for i, note := range snapshot.Notes {
		byPath[note.Path] = i
	}

	inbox := Collection{ID: IDInbox, Label: "Inbox", Kind: Inbox}
	all := Collection{ID: IDAll, Label: "All notes", Kind: All}
	recent := Collection{ID: IDRecent, Label: "Recent", Kind: Recent}
	archive := Collection{ID: IDArchive, Label: "Archive", Kind: Archive}
	for i, note := range snapshot.Notes {
		if note.Archived {
			archive.Notes = append(archive.Notes, i)
			continue
		}
		all.Notes = append(all.Notes, i)
		if note.Folder == "" {
			inbox.Notes = append(inbox.Notes, i)
		}
	}
	seenRecent := make(map[string]struct{}, len(recentPaths))
	for _, p := range recentPaths {
		if _, duplicate := seenRecent[p]; duplicate {
			continue
		}
		seenRecent[p] = struct{}{}
		i, ok := byPath[p]
		if !ok || snapshot.Notes[i].Archived {
			continue
		}
		recent.Notes = append(recent.Notes, i)
	}
	snapshot.Collections = []Collection{inbox, all, recent, archive}

	folders := make(map[string]struct{})
	for _, note := range snapshot.Notes {
		if note.Folder != "" {
			folders[note.Folder] = struct{}{}
		}
	}
	names := make([]string, 0, len(folders))
	for name := range folders {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return lessFolder(names[i], names[j]) })

	folderNotes := make(map[string][]int, len(names))
	for i, note := range snapshot.Notes {
		if note.Folder == "" || note.Archived {
			continue
		}
		folderNotes[note.Folder] = append(folderNotes[note.Folder], i)
	}
	for _, name := range names {
		snapshot.Collections = append(snapshot.Collections, Collection{
			ID:     folderID + name,
			Label:  name,
			Kind:   Folder,
			Folder: name,
			Notes:  folderNotes[name],
		})
	}

	// Types come from the frontmatter, not from the folders: "type: Note" is
	// the one every note has unless it says otherwise.
	typeNotes := make(map[string][]int)
	labels := make(map[string]string)
	for i, note := range snapshot.Notes {
		if note.Archived {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(note.Type))
		if key == "" {
			key = "note"
		}
		if _, ok := labels[key]; !ok {
			labels[key] = titleType(note.Type)
		}
		typeNotes[key] = append(typeNotes[key], i)
	}
	typeKeys := make([]string, 0, len(typeNotes))
	for key := range typeNotes {
		typeKeys = append(typeKeys, key)
	}
	sort.Slice(typeKeys, func(i, j int) bool { return lessFolder(labels[typeKeys[i]], labels[typeKeys[j]]) })
	for _, key := range typeKeys {
		collection := Collection{
			ID:    typeID + key,
			Label: labels[key],
			Kind:  Type,
			Notes: typeNotes[key],
		}
		snapshot.Types = append(snapshot.Types, collection)
	}
	return snapshot
}

// Collection returns the collection with the given ID, a type's included.
func (s Snapshot) Collection(id string) (Collection, bool) {
	for _, collection := range s.Collections {
		if collection.ID == id {
			return collection, true
		}
	}
	for _, collection := range s.Types {
		if collection.ID == id {
			return collection, true
		}
	}
	return Collection{}, false
}

// NotesFor returns the notes of a collection in collection order. Unknown IDs
// return nil. Note values share their Tags with the snapshot and should be
// treated as immutable.
func (s Snapshot) NotesFor(collectionID string) []Note {
	collection, ok := s.Collection(collectionID)
	if !ok {
		return nil
	}
	notes := make([]Note, 0, len(collection.Notes))
	for _, i := range collection.Notes {
		if i >= 0 && i < len(s.Notes) {
			notes = append(notes, s.Notes[i])
		}
	}
	return notes
}

// titleType is a frontmatter type as a label: "journal" and "JOURNAL" both
// read "Journal", and one that names nothing is "Note". Title-casing works on
// runes, so a type without case, such as a Chinese one, keeps every byte; a
// value that is not UTF-8 is repaired rather than sliced mid-rune.
func titleType(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "Note"
	}
	if !utf8.ValidString(raw) {
		return strings.ToValidUTF8(raw, "\uFFFD")
	}
	lower := strings.ToLower(raw)
	r, size := utf8.DecodeRuneInString(lower)
	return strings.ToUpper(string(r)) + lower[size:]
}

// topFolder returns the first path segment of a vault-relative slash path.
func topFolder(p string) string {
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

// lessFolder orders folder labels case-insensitively, falling back to the raw
// name so the order is deterministic.
func lessFolder(a, b string) bool {
	x, y := strings.ToLower(a), strings.ToLower(b)
	if x != y {
		return x < y
	}
	return a < b
}

// stripFrontmatter removes one leading YAML frontmatter block. The remaining
// body is preserved byte for byte; malformed or unterminated frontmatter is
// left untouched.
func stripFrontmatter(source string) string {
	if !strings.HasPrefix(source, "---\n") && !strings.HasPrefix(source, "---\r\n") {
		return source
	}
	for at := strings.IndexByte(source, '\n') + 1; at < len(source); {
		end := strings.IndexByte(source[at:], '\n')
		if end < 0 {
			end = len(source)
		} else {
			end += at
		}
		line := strings.TrimSpace(strings.TrimSuffix(source[at:end], "\r"))
		if line == "---" || line == "..." {
			if end < len(source) {
				return source[end+1:]
			}
			return ""
		}
		if end == len(source) {
			break
		}
		at = end + 1
	}
	return source
}
