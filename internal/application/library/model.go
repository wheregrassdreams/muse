// Package library derives a collection-first projection of a vault: notes,
// the four system collections, one collection per top-level folder, and one
// query collection per query document.
//
// A document whose frontmatter says "type: query" defines a collection from
// its own properties: "query" is the expression, "sort" its order and "limit"
// how many results it keeps. The expression is parsed and matched with the
// search package's grammar, so a query document filters the same metadata the
// workspace index does. UI packages localise labels and render the returned
// values; this package never imports the app or MyGo UI.
package library

import (
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/search/fields"
	searchquery "github.com/wheregrassdreams/tarn/search/query"
	"github.com/wheregrassdreams/tarn/vault"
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
	// Query holds the notes a query document's expression matches. Query
	// documents themselves are never members.
	Query
)

// Collection IDs. Folder collection IDs are "folder:" plus the folder name,
// type collection IDs "type:" plus the type in lower case, and query
// collection IDs "query:" plus the query document's path.
const (
	IDInbox   = "inbox"
	IDAll     = "all"
	IDRecent  = "recent"
	IDArchive = "archive"

	// typeID prefixes a type collection's ID.
	typeID   = "type:"
	folderID = "folder:"
	queryID  = "query:"
)

// NoteClass is how a document participates in the collection model. Build
// decides a document's class once from its frontmatter type; collection
// membership then follows from Class and Belongs instead of repeating the
// "archived or query" combination at every call site.
type NoteClass uint8

// The constants carry the Class prefix because Query already names a
// collection Kind in this package.
const (
	// ClassOrdinary notes belong to the ordinary collections.
	ClassOrdinary NoteClass = iota
	// ClassQuery documents define a query collection of their own and belong
	// to no ordinary collection.
	ClassQuery
	// ClassSystem documents describe the vault itself, such as the type
	// declaration decision 21-3 will introduce, and belong to no ordinary
	// collection.
	ClassSystem
)

// SystemType is the frontmatter type decision 21-3 reserves for a document
// that declares a note type. It describes the vault rather than its content,
// so it is projected as a System note: still openable from the tree, but not a
// member of Inbox, All, Recent, a folder or a type.
const SystemType types.NoteType = "type"

// Note is one vault document projected for list and grid views. Values are
// immutable after Build returns; Tags and Metadata are private copies of the
// document's metadata.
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
	// Metadata is the document's search metadata: type, tags, aliases and
	// timestamps, in the shape the search field matchers consume.
	Metadata types.Metadata
	// Tags is a copy of the document tags.
	Tags []string
	// Archived reports the document's archived frontmatter state.
	Archived bool
	// IsQuery reports whether the document defines a query collection. It is
	// kept for callers that predate Class; Build sets it from the class.
	IsQuery bool
	// class is the classification Build derived from the document type. It is
	// unexported because Class is the read accessor and Go does not allow a
	// field and a method with the same name.
	class NoteClass
}

// Class reports how the document participates in the collection model.
func (n Note) Class() NoteClass { return n.class }

// Belongs reports whether the note is a member of c under the ordinary
// collection rules. A query or system document belongs to no ordinary
// collection, and an archived note belongs only to Archive. Folder and Type
// membership also compare the collection's key. Query collections are filled
// by evaluating their expression, so Belongs reports false for that Kind.
func (n Note) Belongs(c Collection) bool {
	if n.Class() != ClassOrdinary {
		return false
	}
	switch c.Kind {
	case Archive:
		return n.Archived
	case Inbox:
		return !n.Archived && n.Folder == ""
	case All, Recent:
		return !n.Archived
	case Folder:
		return !n.Archived && c.Folder != "" && n.Folder == c.Folder
	case Type:
		return !n.Archived && c.ID != "" && TypeCollectionID(n.Type) == c.ID
	default:
		return false
	}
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

// classifyNoteType is the one place a frontmatter type becomes a class. A new
// document kind is added here, and every collection rule follows through
// Class and Belongs without another predicate to keep in step.
func classifyNoteType(noteType types.NoteType) NoteClass {
	switch {
	case strings.EqualFold(strings.TrimSpace(string(noteType)), string(types.QueryType)):
		return ClassQuery
	case strings.EqualFold(strings.TrimSpace(string(noteType)), string(SystemType)):
		return ClassSystem
	default:
		return ClassOrdinary
	}
}

// Collection is a named group of notes. Notes holds indices into
// Snapshot.Notes and therefore encodes the collection's display order.
type Collection struct {
	ID, Label string
	Kind      Kind
	// Folder is the top-level folder name for Folder collections.
	Folder string
	// Query is the authored expression of a Query collection.
	Query string
	// QueryError is why a Query collection has no results: a malformed
	// expression, an unknown field or an invalid limit. It is empty for every
	// other collection and for a query that ran.
	QueryError string
	Notes      []int
}

// CollectionSnapshot is an immutable projection of a vault at one revision.
type CollectionSnapshot struct {
	Root        string
	Notes       []Note
	Collections []Collection
	// Types holds one collection per note type in the frontmatter, "Note"
	// for notes that name none, sorted by label.
	Types []Collection
	// Queries holds one collection per query document, sorted by label.
	Queries []Collection
}

// VaultPort is the narrow vault capability the library model needs. Paths
// returns vault-relative slash paths and Document returns public entities.
type VaultPort interface {
	Paths() []string
	Document(path string) (vault.Document, bool)
}

// Build projects a vault into notes and collections. Only Markdown paths are
// considered, paths are deduplicated, and paths without an indexed document are
// skipped. recentPaths is ordered most-recent-first; archived notes are omitted
// from every collection except Archive, folder collections exist for every
// top-level folder that has any non-query note, and query documents project to
// Snapshot.Queries instead of any other collection.
func Build(root string, vault VaultPort, recentPaths []string) CollectionSnapshot {
	snapshot := CollectionSnapshot{Root: root}
	var paths []string
	if vault != nil {
		paths = vault.Paths()
	}
	seen := make(map[string]struct{}, len(paths))
	queryProperties := make(map[string]types.PropertySet)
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
		noteType := doc.Type
		if noteType == "" {
			noteType = types.DefaultNoteType
		}
		// Authored tags and aliases stay private copies: the snapshot must not
		// change when the vault's property set does.
		tags := doc.Properties.List("tags")
		aliases := doc.Properties.List("aliases")
		class := classifyNoteType(noteType)
		snapshot.Notes = append(snapshot.Notes, Note{
			Path:   p,
			Title:  doc.Title,
			Body:   doc.Body(),
			Folder: topFolder(p),
			Type:   string(noteType),
			Metadata: types.Metadata{
				Type:      noteType,
				CreatedAt: doc.CreatedAt,
				UpdatedAt: doc.UpdatedAt,
				Aliases:   aliases,
				Tags:      append([]string(nil), tags...),
			},
			Tags:     append([]string(nil), tags...),
			Archived: doc.Archived,
			IsQuery:  class == ClassQuery,
			class:    class,
		})
		if class == ClassQuery {
			queryProperties[p] = doc.Properties.Clone()
		}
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
		if note.Belongs(all) {
			all.Notes = append(all.Notes, i)
		}
		if note.Belongs(inbox) {
			inbox.Notes = append(inbox.Notes, i)
		}
		if note.Belongs(archive) {
			archive.Notes = append(archive.Notes, i)
		}
	}
	seenRecent := make(map[string]struct{}, len(recentPaths))
	recentRank := make(map[string]int, len(recentPaths))
	for _, p := range recentPaths {
		if _, duplicate := seenRecent[p]; duplicate {
			continue
		}
		seenRecent[p] = struct{}{}
		recentRank[p] = len(recentRank)
		i, ok := byPath[p]
		if !ok || !snapshot.Notes[i].Belongs(recent) {
			continue
		}
		recent.Notes = append(recent.Notes, i)
	}
	snapshot.Collections = []Collection{inbox, all, recent, archive}

	folders := make(map[string]struct{})
	for _, note := range snapshot.Notes {
		// A system or query document describes the vault, not a folder's
		// notes, so it creates no folder collection.
		if note.Folder != "" && note.Class() == ClassOrdinary {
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
		folder := Collection{Kind: Folder, Folder: note.Folder}
		if !note.Belongs(folder) {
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
	// the one every note has unless it says otherwise. Query documents name a
	// type too, but it is not a grouping of notes; it only defines a query.
	typeNotes := make(map[string][]int)
	labels := make(map[string]string)
	for i, note := range snapshot.Notes {
		key := strings.ToLower(strings.TrimSpace(note.Type))
		if key == "" {
			key = "note"
		}
		if !note.Belongs(Collection{ID: typeID + key, Kind: Type}) {
			continue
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

	// Queries are evaluated last: they read the immutable note projection, and
	// one broken expression must not disturb another collection.
	for _, note := range snapshot.Notes {
		if note.Class() != ClassQuery {
			continue
		}
		snapshot.Queries = append(snapshot.Queries, buildQueryCollection(
			note, queryProperties[note.Path], snapshot.Notes, recentRank,
		))
	}
	sort.Slice(snapshot.Queries, func(i, j int) bool {
		a, b := snapshot.Queries[i], snapshot.Queries[j]
		x, y := strings.ToLower(a.Label), strings.ToLower(b.Label)
		if x != y {
			return x < y
		}
		return a.ID < b.ID
	})
	return snapshot
}

// buildQueryCollection applies one query document to the note projection.
// Failures are reported on the collection instead of aborting the projection:
// a malformed expression or an unknown field leaves that query empty while
// every other collection stays intact.
func buildQueryCollection(note Note, properties types.PropertySet, notes []Note, recentRank map[string]int) Collection {
	collection := Collection{ID: queryID + note.Path, Label: note.Title, Kind: Query}
	collection.Query = propertyText(properties, "query")
	ast, err := searchquery.Parse(collection.Query)
	if err != nil {
		collection.QueryError = err.Error()
		return collection
	}
	limit, err := queryLimit(properties)
	if err != nil {
		collection.QueryError = err.Error()
		return collection
	}
	registry := fields.NewDefaults()
	// Validate the filters before looking at notes: an unknown field or a bad
	// date must be reported even when no note happens to match free text.
	for _, filter := range ast.Filters {
		if _, filterErr := registry.Match(types.Metadata{}, filter); filterErr != nil {
			collection.QueryError = filterErr.Error()
			return collection
		}
	}
	matches := make([]int, 0)
	for i := range notes {
		candidate := &notes[i]
		// All is exactly the ordinary, unarchived membership rule a query
		// searches: query and system documents define collections, they are
		// not candidates for one.
		if !candidate.Belongs(Collection{Kind: All}) {
			continue
		}
		if !queryTextMatches(ast.Text, *candidate) {
			continue
		}
		matched := true
		for _, filter := range ast.Filters {
			ok, matchErr := registry.Match(candidate.Metadata, filter)
			if matchErr != nil {
				collection.QueryError = matchErr.Error()
				collection.Notes = nil
				return collection
			}
			if !ok {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, i)
		}
	}
	if strings.EqualFold(strings.TrimSpace(propertyText(properties, "sort")), "recent") {
		// The note projection is already in title order, so a stable sort by
		// recency keeps that order for notes the recent list does not know.
		sort.SliceStable(matches, func(i, j int) bool {
			a, aKnown := recentRank[notes[matches[i]].Path]
			b, bKnown := recentRank[notes[matches[j]].Path]
			switch {
			case aKnown && bKnown:
				return a < b
			case aKnown != bKnown:
				return aKnown
			default:
				return false
			}
		})
	}
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	collection.Notes = matches
	return collection
}

// queryTextMatches keeps a note whose title or body contains every free-text
// term, case-insensitively. Typed filters are applied separately.
func queryTextMatches(text string, note Note) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return true
	}
	haystack := strings.ToLower(note.Title) + "\n" + strings.ToLower(note.Body)
	for _, term := range strings.Fields(text) {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

// queryLimit reads the collection's limit. A missing, zero or negative limit
// means unlimited; an authored value that is not a whole number is an error.
func queryLimit(properties types.PropertySet) (int, error) {
	property, ok := propertyByKey(properties, "limit")
	if !ok {
		return 0, nil
	}
	raw := strings.TrimSpace(property.Text)
	if raw == "" {
		if property.Kind != types.KindNumber {
			return 0, nil
		}
		if math.Trunc(property.Number) != property.Number {
			return 0, fmt.Errorf("query: limit must be a whole number, got %v", property.Number)
		}
		return int(property.Number), nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("query: invalid limit %q", raw)
	}
	return limit, nil
}

// propertyByKey resolves a property case-insensitively. The set stores the
// authored key spelling, and a query author may write "Query" or "LIMIT".
func propertyByKey(properties types.PropertySet, key string) (types.Property, bool) {
	for _, property := range properties.All() {
		if strings.EqualFold(strings.TrimSpace(property.Key), key) {
			return property, true
		}
	}
	return types.Property{}, false
}

// propertyText returns an authored scalar value. List-valued properties have no
// single authored text, so they are left empty rather than comma-joined: a
// query expression or a sort name is one value, not a list.
func propertyText(properties types.PropertySet, key string) string {
	property, ok := propertyByKey(properties, key)
	if !ok || property.Kind == types.KindList {
		return ""
	}
	if property.Text != "" {
		return property.Text
	}
	return property.DisplayValue()
}

// Collection returns the collection with the given ID, a type's or a query's
// included.
func (s CollectionSnapshot) Collection(id string) (Collection, bool) {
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
	for _, collection := range s.Queries {
		if collection.ID == id {
			return collection, true
		}
	}
	return Collection{}, false
}

// NotesFor returns the notes of a collection in collection order. Unknown IDs
// return nil. Note values share their Tags and Metadata with the snapshot and
// should be treated as immutable.
func (s CollectionSnapshot) NotesFor(collectionID string) []Note {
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
