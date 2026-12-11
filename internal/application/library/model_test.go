package library

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/vault"
)

type fakeVault struct {
	paths []string
	docs  map[string]vault.Document
}

func (f *fakeVault) Paths() []string { return f.paths }

func (f *fakeVault) Document(path string) (vault.Document, bool) {
	doc, ok := f.docs[path]
	return doc, ok
}

// note builds the projected entity the library consumes: Source is already the
// body, and tags live in the property set exactly as the vault session
// projects them.
func note(title, source, typ string, tags ...string) vault.Document {
	doc := vault.Document{Title: title, Source: source, Type: types.NoteType(typ)}
	if len(tags) > 0 {
		doc.Properties.Set(types.Property{Key: "tags", Kind: types.KindList, List: append([]string(nil), tags...)})
	}
	return doc
}

func testVault() *fakeVault {
	return &fakeVault{
		paths: []string{
			"Inbox.md",
			"Zeta.md",
			"Notes.MD",
			"Projects/Alpha.md",
			"Projects/Beta.md",
			"Projects/Gamma.md",
			"Projects/Sub/Deep.md",
			"Projects/Alpha.md", // duplicate path
			"Journal/Trip.md",
			"Journal/Old.md",
			"ArchiveOnly/Solo.md",
			"Ghost.md", // listed but not indexed
			"photo.png",
			"",
		},
		docs: map[string]vault.Document{
			"Inbox.md": note("Inbox", "# Inbox\nRoot body\n", "note"),
			"Zeta.md": {
				Title:      "Zeta",
				Source:     "# Zeta\nArchived body\n",
				Type:       types.DefaultNoteType,
				Properties: tagsProperty("old", "done"),
				Archived:   true,
			},
			"Notes.MD": note("Notes With Caps", "# Notes With Caps\nUppercase extension\n", "note"),
			"Projects/Alpha.md": {
				Title:      "Alpha",
				Source:     "# Alpha\nAlpha body\n",
				Type:       "project",
				Properties: tagsProperty("work", "urgent"),
			},
			"Projects/Beta.md": note("beta project", "# beta project\nBeta body\n", "project"),
			"Projects/Gamma.md": {
				Title:    "Gamma",
				Source:   "# Gamma\nGamma body\n",
				Type:     types.DefaultNoteType,
				Archived: true,
			},
			"Projects/Sub/Deep.md": note("Deep", "# Deep\nDeep body\n", "note"),
			"Journal/Trip.md":      note("Trip Notes", "# Trip Notes\nTrip body\n", "note"),
			"Journal/Old.md": {
				Title:    "Old Journal",
				Source:   "# Old Journal\nOld body\n",
				Type:     types.DefaultNoteType,
				Archived: true,
			},
			"ArchiveOnly/Solo.md": {
				Title:    "Solo",
				Source:   "# Solo\nSolo body\n",
				Type:     types.DefaultNoteType,
				Archived: true,
			},
		},
	}
}

func notePaths(notes []Note) []string {
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		out = append(out, n.Path)
	}
	return out
}

func collectionIDs(collections []Collection) []string {
	out := make([]string, 0, len(collections))
	for _, c := range collections {
		out = append(out, c.ID)
	}
	return out
}

func findNote(t *testing.T, snapshot CollectionSnapshot, path string) Note {
	t.Helper()
	for _, n := range snapshot.Notes {
		if n.Path == path {
			return n
		}
	}
	t.Fatalf("note %q not found in snapshot", path)
	return Note{}
}

func TestBuildProjection(t *testing.T) {
	vault := testVault()
	snapshot := Build("/vault", vault, []string{
		"Journal/Trip.md", "Zeta.md", "Projects/Alpha.md", "Projects/Alpha.md", "Ghost.md",
	})

	if snapshot.Root != "/vault" {
		t.Fatalf("Root = %q", snapshot.Root)
	}
	if got, want := len(snapshot.Notes), 10; got != want {
		t.Fatalf("len(Notes) = %d, want %d", got, want)
	}
	wantTitles := []string{"Alpha", "beta project", "Deep", "Gamma", "Inbox", "Notes With Caps", "Old Journal", "Solo", "Trip Notes", "Zeta"}
	var titles []string
	for _, n := range snapshot.Notes {
		titles = append(titles, n.Title)
	}
	if !reflect.DeepEqual(titles, wantTitles) {
		t.Fatalf("note titles = %#v, want %#v", titles, wantTitles)
	}

	wantIDs := []string{"inbox", "all", "recent", "archive", "folder:ArchiveOnly", "folder:Journal", "folder:Projects"}
	if got := collectionIDs(snapshot.Collections); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("collection IDs = %#v, want %#v", got, wantIDs)
	}
	wantKinds := []Kind{Inbox, All, Recent, Archive, Folder, Folder, Folder}
	for i, c := range snapshot.Collections {
		if c.Kind != wantKinds[i] {
			t.Errorf("collection %q Kind = %v, want %v", c.ID, c.Kind, wantKinds[i])
		}
	}
	if got := []string{
		snapshot.Collections[0].Label, snapshot.Collections[1].Label,
		snapshot.Collections[2].Label, snapshot.Collections[3].Label,
	}; !reflect.DeepEqual(got, []string{"Inbox", "All notes", "Recent", "Archive"}) {
		t.Fatalf("system labels = %#v", got)
	}

	wantCollections := map[string][]string{
		"inbox":              {"Inbox.md", "Notes.MD"},
		"all":                {"Projects/Alpha.md", "Projects/Beta.md", "Projects/Sub/Deep.md", "Inbox.md", "Notes.MD", "Journal/Trip.md"},
		"recent":             {"Journal/Trip.md", "Projects/Alpha.md"},
		"archive":            {"Projects/Gamma.md", "Journal/Old.md", "ArchiveOnly/Solo.md", "Zeta.md"},
		"folder:ArchiveOnly": {},
		"folder:Journal":     {"Journal/Trip.md"},
		"folder:Projects":    {"Projects/Alpha.md", "Projects/Beta.md", "Projects/Sub/Deep.md"},
		"type:note":          {"Projects/Sub/Deep.md", "Inbox.md", "Notes.MD", "Journal/Trip.md"},
		"type:project":       {"Projects/Alpha.md", "Projects/Beta.md"},
	}
	for id, want := range wantCollections {
		got := notePaths(snapshot.NotesFor(id))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("NotesFor(%q) = %#v, want %#v", id, got, want)
		}
	}

	wantTypeIDs := []string{"type:note", "type:project"}
	if got := collectionIDs(snapshot.Types); !reflect.DeepEqual(got, wantTypeIDs) {
		t.Fatalf("type IDs = %#v, want %#v", got, wantTypeIDs)
	}
	for _, c := range snapshot.Types {
		if c.Kind != Type || c.Folder != "" {
			t.Errorf("type %q = %#v", c.ID, c)
		}
	}
	if got, want := []string{snapshot.Types[0].Label, snapshot.Types[1].Label}, []string{"Note", "Project"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("type labels = %#v, want %#v", got, want)
	}

	alpha := findNote(t, snapshot, "Projects/Alpha.md")
	if alpha.Title != "Alpha" || alpha.Type != "project" || alpha.Folder != "Projects" || alpha.Archived {
		t.Fatalf("alpha note = %#v", alpha)
	}
	if !reflect.DeepEqual(alpha.Tags, []string{"work", "urgent"}) {
		t.Fatalf("alpha tags = %#v", alpha.Tags)
	}
	if alpha.Body != "# Alpha\nAlpha body\n" {
		t.Fatalf("alpha body = %q", alpha.Body)
	}
	zeta := findNote(t, snapshot, "Zeta.md")
	if !zeta.Archived || zeta.Body != "# Zeta\nArchived body\n" {
		t.Fatalf("zeta note = %#v", zeta)
	}
	if inbox := findNote(t, snapshot, "Inbox.md"); inbox.Body != "# Inbox\nRoot body\n" || inbox.Folder != "" {
		t.Fatalf("inbox note = %#v", inbox)
	}
	if deep := findNote(t, snapshot, "Projects/Sub/Deep.md"); deep.Folder != "Projects" {
		t.Fatalf("deep folder = %q", deep.Folder)
	}

	// Build copies tags; later mutations of the vault must not leak in.
	doc := vault.docs["Projects/Alpha.md"]
	doc.Properties.Set(types.Property{Key: "tags", Kind: types.KindList, List: []string{"mutated", "urgent"}})
	vault.docs["Projects/Alpha.md"] = doc
	if tags := findNote(t, snapshot, "Projects/Alpha.md").Tags; tags[0] != "work" {
		t.Fatalf("snapshot tags aliased vault tags: %#v", tags)
	}
}

// A type label is UTF-8 text, not ASCII: title-casing must not cut a rune in
// half, which turned 记录 into replacement characters in the sidebar.
func TestBuildKeepsNonASCIITypeLabelsIntact(t *testing.T) {
	const long = "项目计划记录与统计报告汇编归档资料长期保存"
	vault := &fakeVault{
		paths: []string{"record.md", "stats.md", "plan.md"},
		docs: map[string]vault.Document{
			"record.md": note("Record", "---\ntype: 记录\n---\n", "记录"),
			"stats.md":  note("Stats", "---\ntype: 统计\n---\n", "统计"),
			"plan.md":   note("Plan", "---\ntype: "+long+"\n---\n", long),
		},
	}
	snapshot := Build("", vault, nil)
	want := map[string]string{
		"type:记录":      "记录",
		"type:统计":      "统计",
		"type:" + long: long,
	}
	if len(snapshot.Types) != len(want) {
		t.Fatalf("types = %#v, want %d", snapshot.Types, len(want))
	}
	for _, collection := range snapshot.Types {
		label, ok := want[collection.ID]
		if !ok || collection.Label != label {
			t.Fatalf("type %q label = %q, want %q", collection.ID, collection.Label, label)
		}
		if !utf8.ValidString(collection.Label) {
			t.Fatalf("type %q label is not UTF-8: %q", collection.ID, collection.Label)
		}
	}
}

// A vault may hand the model bytes that are not UTF-8. Repairing them keeps
// the label printable instead of lowering invalid bytes into more of them.
func TestTitleTypeRepairsInvalidUTF8(t *testing.T) {
	if got, want := titleType("记录\xff"), "记录\uFFFD"; got != want {
		t.Fatalf("titleType = %q, want %q", got, want)
	}
	if got, want := titleType("JOURNAL"), "Journal"; got != want {
		t.Fatalf("titleType = %q, want %q", got, want)
	}
}

func TestCollectionHelpers(t *testing.T) {
	snapshot := Build("", testVault(), nil)
	collection, ok := snapshot.Collection("folder:Journal")
	if !ok || collection.Label != "Journal" || collection.Folder != "Journal" {
		t.Fatalf("Collection(folder:Journal) = %#v, %v", collection, ok)
	}
	if _, ok := snapshot.Collection("missing"); ok {
		t.Fatal("unknown collection reported as found")
	}
	if got := snapshot.NotesFor("missing"); got != nil {
		t.Fatalf("NotesFor(missing) = %#v, want nil", got)
	}
	notes := snapshot.NotesFor("inbox")
	if len(notes) != 2 || notes[0].Path != "Inbox.md" {
		t.Fatalf("inbox notes = %#v", notes)
	}
	// The returned slice is independent of the snapshot's indices.
	notes[0] = Note{Path: "changed"}
	if got := snapshot.NotesFor("inbox")[0].Path; got != "Inbox.md" {
		t.Fatalf("NotesFor mutated snapshot: %q", got)
	}
}

func TestBuildSortsTitlesCaseInsensitivelyThenByPath(t *testing.T) {
	vault := &fakeVault{
		paths: []string{"b.md", "a.md", "c.md"},
		docs: map[string]vault.Document{
			"a.md": note("Same", "# Same\n", "note"),
			"b.md": note("same", "---\ntype: note\n---\n# Same\n", "note"),
			"c.md": note("Alpha", "# Alpha\n", "note"),
		},
	}
	snapshot := Build("", vault, nil)
	if got, want := notePaths(snapshot.Notes), []string{"c.md", "a.md", "b.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("notes = %#v, want %#v", got, want)
	}
}

func TestBuildWithoutVault(t *testing.T) {
	snapshot := Build("", nil, []string{"ghost.md"})
	if len(snapshot.Notes) != 0 || len(snapshot.Types) != 0 {
		t.Fatalf("empty build = %#v", snapshot)
	}
	wantIDs := []string{"inbox", "all", "recent", "archive"}
	if got := collectionIDs(snapshot.Collections); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("collection IDs = %#v, want %#v", got, wantIDs)
	}
	for _, collection := range snapshot.Collections {
		if len(collection.Notes) != 0 {
			t.Errorf("collection %q has notes: %#v", collection.ID, collection.Notes)
		}
	}
}

func tagsProperty(tags ...string) types.PropertySet {
	var set types.PropertySet
	set.Set(types.Property{Key: "tags", Kind: types.KindList, List: append([]string(nil), tags...)})
	return set
}

// queryDoc builds a query document as the vault projects it: an ordinary
// Markdown note whose type is "query" and whose properties hold the
// expression and, optionally, its order and size.
func queryDoc(title, expression string, extra ...types.Property) vault.Document {
	var properties types.PropertySet
	properties.Set(types.Property{Key: "query", Kind: types.KindText, Text: expression})
	for _, property := range extra {
		properties.Set(property)
	}
	return vault.Document{
		Title: title, Source: "# " + title + "\n", Type: types.QueryType,
		Properties: properties,
	}
}

func sortProperty(order string) types.Property {
	return types.Property{Key: "sort", Kind: types.KindSelect, Text: order}
}

func limitProperty(limit int) types.Property {
	return types.Property{Key: "limit", Kind: types.KindNumber, Number: float64(limit), Text: strconv.Itoa(limit)}
}

func limitText(text string) types.Property {
	return types.Property{Key: "limit", Kind: types.KindText, Text: text}
}

// queryTestVault is a small vault whose query documents exercise free text,
// type, tag, date, recent order, limit and failure.
func queryTestVault() *fakeVault {
	alpha := note("Alpha", "# Alpha\nalpha body\n", "project", "work")
	alpha.CreatedAt = "2026-01-01"
	alpha.Properties.Set(types.Property{Key: "aliases", Kind: types.KindList, List: []string{"A"}})
	beta := note("Beta", "# Beta\nbeta body\n", "project", "work")
	beta.CreatedAt = "2026-02-15"
	gamma := note("Gamma", "# Gamma\ngamma body\n", "project", "work")
	gamma.CreatedAt = "2026-02-20"
	trip := note("Trip Notes", "# Trip Notes\nroadmap and notes\n", "note", "travel")
	trip.CreatedAt = "2026-03-01"
	inbox := note("Inbox", "# Inbox\nmisc\n", "note")
	inbox.CreatedAt = "2025-12-01"
	zeta := note("Zeta", "# Zeta\narchived work\n", "note", "work")
	zeta.Archived = true
	// Authored property keys and values are matched case-insensitively.
	caps := vault.Document{Title: "Caps", Source: "# Caps\n", Type: types.QueryType}
	caps.Properties.Set(types.Property{Key: "Query", Kind: types.KindText, Text: "tag:work"})
	caps.Properties.Set(types.Property{Key: "SORT", Kind: types.KindSelect, Text: "RECENT"})
	caps.Properties.Set(types.Property{Key: "LIMIT", Kind: types.KindNumber, Number: 1, Text: "1"})
	return &fakeVault{
		paths: []string{
			"Projects/Alpha.md", "Projects/Beta.md", "Projects/Gamma.md",
			"Journal/Trip.md", "Inbox.md", "Old/Zeta.md",
			"Queries/Work.md", "Queries/Work One.md", "Queries/Projects.md",
			"Queries/Roadmap.md", "Queries/Created.md", "Queries/Everything.md",
			"Queries/Broken.md", "Queries/Unknown.md", "Queries/Bad Limit.md",
			"Queries/Zero.md", "Queries/Caps.md",
		},
		docs: map[string]vault.Document{
			"Projects/Alpha.md": alpha,
			"Projects/Beta.md":  beta,
			"Projects/Gamma.md": gamma,
			"Journal/Trip.md":   trip,
			"Inbox.md":          inbox,
			"Old/Zeta.md":       zeta,
			"Queries/Work.md":   queryDoc("Work", "tag:work", sortProperty("recent")),
			"Queries/Work One.md": queryDoc("Work One", "tag:work",
				sortProperty("recent"), limitProperty(1)),
			"Queries/Projects.md":   queryDoc("Projects", "type=project"),
			"Queries/Roadmap.md":    queryDoc("Roadmap", "roadmap"),
			"Queries/Created.md":    queryDoc("Created", "created>=2026-02-01"),
			"Queries/Everything.md": queryDoc("Everything", ""),
			"Queries/Broken.md":     queryDoc("Broken", `tag:"unfinished`),
			"Queries/Unknown.md":    queryDoc("Unknown", "bogus:x"),
			"Queries/Bad Limit.md":  queryDoc("Bad Limit", "tag:work", limitText("many")),
			"Queries/Zero.md":       queryDoc("Zero", "tag:work", limitProperty(-5)),
			"Queries/Caps.md":       caps,
		},
	}
}

func queryResults(t *testing.T, snapshot CollectionSnapshot, label string) []string {
	t.Helper()
	for _, collection := range snapshot.Queries {
		if collection.Label == label {
			return notePaths(snapshot.NotesFor(collection.ID))
		}
	}
	t.Fatalf("query %q not found in %#v", label, collectionIDs(snapshot.Queries))
	return nil
}

func TestBuildQueryCollections(t *testing.T) {
	snapshot := Build("/vault", queryTestVault(), []string{
		"Projects/Beta.md", "Projects/Alpha.md", "Journal/Trip.md",
	})

	// Query documents sort by title, not by folder or expression.
	wantOrder := []string{"Bad Limit", "Broken", "Caps", "Created", "Everything", "Projects", "Roadmap", "Unknown", "Work", "Work One", "Zero"}
	var labels []string
	for _, collection := range snapshot.Queries {
		labels = append(labels, collection.Label)
		if collection.Kind != Query {
			t.Errorf("query %q Kind = %v, want Query", collection.ID, collection.Kind)
		}
		if !strings.HasPrefix(collection.ID, "query:") || strings.TrimPrefix(collection.ID, "query:") == "" {
			t.Errorf("query %q has an unstable ID %q", collection.Label, collection.ID)
		}
	}
	if !reflect.DeepEqual(labels, wantOrder) {
		t.Fatalf("query labels = %#v, want %#v", labels, wantOrder)
	}

	cases := map[string][]string{
		"Work":       {"Projects/Beta.md", "Projects/Alpha.md", "Projects/Gamma.md"},
		"Work One":   {"Projects/Beta.md"},
		"Caps":       {"Projects/Beta.md"},
		"Projects":   {"Projects/Alpha.md", "Projects/Beta.md", "Projects/Gamma.md"},
		"Roadmap":    {"Journal/Trip.md"},
		"Created":    {"Projects/Beta.md", "Projects/Gamma.md", "Journal/Trip.md"},
		"Everything": {"Projects/Alpha.md", "Projects/Beta.md", "Projects/Gamma.md", "Inbox.md", "Journal/Trip.md"},
		"Zero":       {"Projects/Alpha.md", "Projects/Beta.md", "Projects/Gamma.md"},
	}
	for label, want := range cases {
		if got := queryResults(t, snapshot, label); !reflect.DeepEqual(got, want) {
			t.Errorf("query %q = %#v, want %#v", label, got, want)
		}
	}

	// One broken document does not take the other queries with it.
	for _, label := range []string{"Broken", "Unknown", "Bad Limit"} {
		collection, ok := queryCollection(snapshot, label)
		if !ok {
			t.Fatalf("query %q missing", label)
		}
		if collection.QueryError == "" {
			t.Errorf("query %q has no error", label)
		}
		if len(collection.Notes) != 0 {
			t.Errorf("query %q notes = %v, want none", label, collection.Notes)
		}
	}

	// The expression is kept as authored so the UI can show what failed.
	broken, _ := queryCollection(snapshot, "Broken")
	if broken.Query != `tag:"unfinished` {
		t.Fatalf("broken query expression = %q", broken.Query)
	}
	projects, _ := queryCollection(snapshot, "Projects")
	if projects.Query != "type=project" || projects.QueryError != "" {
		t.Fatalf("projects query = %#v", projects)
	}
	if collection, ok := snapshot.Collection(projects.ID); !ok || collection.ID != projects.ID {
		t.Fatalf("Collection(%q) = %#v, %v", projects.ID, collection, ok)
	}
}

// queryCollection resolves one query collection by its label.
func queryCollection(snapshot CollectionSnapshot, label string) (Collection, bool) {
	for _, collection := range snapshot.Queries {
		if collection.Label == label {
			return collection, true
		}
	}
	return Collection{}, false
}

func TestQueryDocumentsLeaveFoldersTypesAndAll(t *testing.T) {
	snapshot := Build("", queryTestVault(), nil)

	if got := notePaths(snapshot.NotesFor(IDAll)); !reflect.DeepEqual(got,
		[]string{"Projects/Alpha.md", "Projects/Beta.md", "Projects/Gamma.md", "Inbox.md", "Journal/Trip.md"}) {
		t.Fatalf("All notes includes a query document or an archived note: %#v", got)
	}
	if got := notePaths(snapshot.NotesFor(IDArchive)); !reflect.DeepEqual(got, []string{"Old/Zeta.md"}) {
		t.Fatalf("Archive = %#v, want only the archived note", got)
	}
	if got := notePaths(snapshot.NotesFor(IDInbox)); !reflect.DeepEqual(got, []string{"Inbox.md"}) {
		t.Fatalf("Inbox = %#v", got)
	}

	for _, collection := range snapshot.Types {
		if collection.ID == "type:query" {
			t.Fatal("query documents became a type collection")
		}
		for _, i := range collection.Notes {
			if snapshot.Notes[i].IsQuery {
				t.Fatalf("query document %q joined %q", snapshot.Notes[i].Path, collection.ID)
			}
		}
	}
	for _, collection := range snapshot.Collections {
		if collection.ID == "folder:Queries" {
			t.Fatal("query documents created a folder collection")
		}
	}
	for _, note := range snapshot.Notes {
		if note.IsQuery && !strings.HasPrefix(note.Path, "Queries/") {
			t.Fatalf("note %q is a query but not under Queries", note.Path)
		}
	}
	// Query documents stay in the projection: the tree can still open them in
	// the editor even though they are not members of any other collection.
	if !findNote(t, snapshot, "Queries/Work.md").IsQuery {
		t.Fatal("the query document left the note projection")
	}
}

func TestQueryNoteMetadataIsFilled(t *testing.T) {
	vault := queryTestVault()
	snapshot := Build("", vault, nil)
	alpha := findNote(t, snapshot, "Projects/Alpha.md")
	if alpha.Metadata.Type != "project" || alpha.Metadata.CreatedAt != "2026-01-01" {
		t.Fatalf("alpha metadata = %#v", alpha.Metadata)
	}
	if !reflect.DeepEqual(alpha.Metadata.Tags, []string{"work"}) ||
		!reflect.DeepEqual(alpha.Metadata.Aliases, []string{"A"}) {
		t.Fatalf("alpha metadata tags/aliases = %#v", alpha.Metadata)
	}
	work := findNote(t, snapshot, "Queries/Work.md")
	if !work.IsQuery || work.Metadata.Type != types.QueryType {
		t.Fatalf("query note = %#v", work)
	}
	// Metadata is a private copy, like Tags.
	doc := vault.docs["Projects/Alpha.md"]
	doc.Properties.Set(types.Property{Key: "tags", Kind: types.KindList, List: []string{"mutated"}})
	vault.docs["Projects/Alpha.md"] = doc
	if tags := findNote(t, snapshot, "Projects/Alpha.md").Metadata.Tags; !reflect.DeepEqual(tags, []string{"work"}) {
		t.Fatalf("snapshot metadata aliased vault tags: %#v", tags)
	}
}

func TestClassifyNoteType(t *testing.T) {
	cases := []struct {
		raw  types.NoteType
		want NoteClass
	}{
		{"", ClassOrdinary},
		{"note", ClassOrdinary},
		{"project", ClassOrdinary},
		{"query", ClassQuery},
		{"Query", ClassQuery},
		{" query ", ClassQuery},
		{"type", ClassSystem},
		{"TYPE", ClassSystem},
	}
	for _, tc := range cases {
		if got := classifyNoteType(tc.raw); got != tc.want {
			t.Errorf("classifyNoteType(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

// TestNoteClassAndBelongs is the membership matrix: every class against every
// collection Kind. An ordinary note follows archive, folder and type keys; a
// query or system document belongs nowhere.
func TestNoteClassAndBelongs(t *testing.T) {
	notes := map[string]Note{
		"ordinary": {
			Path: "Projects/Alpha.md", Title: "Alpha", Type: "project",
			Folder: "Projects", class: ClassOrdinary,
		},
		"root": {
			Path: "Inbox.md", Title: "Inbox", Type: "project",
			class: ClassOrdinary,
		},
		"archived": {
			Path: "Projects/Old.md", Title: "Old", Type: "project",
			Folder: "Projects", Archived: true, class: ClassOrdinary,
		},
		"query": {
			Path: "Queries/Work.md", Title: "Work", Type: string(types.QueryType),
			Folder: "Queries", IsQuery: true, class: ClassQuery,
		},
		"system": {
			Path: "Types/Project.md", Title: "Project", Type: string(SystemType),
			Folder: "Types", class: ClassSystem,
		},
	}
	wantClasses := map[string]NoteClass{
		"ordinary": ClassOrdinary,
		"root":     ClassOrdinary,
		"archived": ClassOrdinary,
		"query":    ClassQuery,
		"system":   ClassSystem,
	}
	for name, want := range wantClasses {
		if got := notes[name].Class(); got != want {
			t.Errorf("%s Class() = %v, want %v", name, got, want)
		}
	}

	collections := map[string]Collection{
		"inbox":   {ID: IDInbox, Kind: Inbox},
		"all":     {ID: IDAll, Kind: All},
		"recent":  {ID: IDRecent, Kind: Recent},
		"archive": {ID: IDArchive, Kind: Archive},
		"folder":  {ID: "folder:Projects", Kind: Folder, Folder: "Projects"},
		"type":    {ID: TypeCollectionID("project"), Kind: Type},
		"query":   {ID: "query:Queries/Work.md", Kind: Query},
	}
	never := map[string]bool{
		"inbox": false, "all": false, "recent": false, "archive": false,
		"folder": false, "type": false, "query": false,
	}
	want := map[string]map[string]bool{
		"ordinary": {
			"inbox": false, "all": true, "recent": true, "archive": false,
			"folder": true, "type": true, "query": false,
		},
		"root": {
			"inbox": true, "all": true, "recent": true, "archive": false,
			"folder": false, "type": true, "query": false,
		},
		"archived": {
			"inbox": false, "all": false, "recent": false, "archive": true,
			"folder": false, "type": false, "query": false,
		},
		"query":  never,
		"system": never,
	}
	for noteName, note := range notes {
		for collectionName, collection := range collections {
			if got := note.Belongs(collection); got != want[noteName][collectionName] {
				t.Errorf("%s.Belongs(%s) = %v, want %v", noteName, collectionName, got, want[noteName][collectionName])
			}
		}
	}
}

// A future System document (decision 21-3's type declaration) is projected and
// openable, but no ordinary collection may claim it. The test constructs the
// class directly so the exclusion holds even before Build learns every system
// type.
func TestSystemDocumentsStayOutOfOrdinaryCollections(t *testing.T) {
	system := Note{
		Path: "Types/Project.md", Title: "Project", Type: string(SystemType),
		Folder: "Types", class: ClassSystem,
	}
	for _, kind := range []Kind{Inbox, All, Recent, Archive, Folder, Type, Query} {
		collection := Collection{Kind: kind}
		if kind == Folder {
			collection.Folder = system.Folder
		}
		if kind == Type {
			collection.ID = TypeCollectionID(system.Type)
		}
		if system.Belongs(collection) {
			t.Errorf("a System note belongs to Kind %d", kind)
		}
	}

	vault := &fakeVault{
		paths: []string{"Inbox.md", "Projects/Alpha.md", "Types/Project.md"},
		docs: map[string]vault.Document{
			"Inbox.md":          note("Inbox", "# Inbox\n", "note"),
			"Projects/Alpha.md": note("Alpha", "# Alpha\n", "project"),
			"Types/Project.md":  {Title: "Project", Source: "# Project\n", Type: SystemType},
		},
	}
	snapshot := Build("", vault, []string{"Types/Project.md", "Projects/Alpha.md"})
	projected := findNote(t, snapshot, "Types/Project.md")
	if projected.Class() != ClassSystem || projected.IsQuery {
		t.Fatalf("system note = %#v", projected)
	}
	if _, ok := snapshot.Collection("folder:Types"); ok {
		t.Fatal("the system document created a folder collection")
	}
	if _, ok := snapshot.Collection("type:type"); ok {
		t.Fatal("the system document created a type collection")
	}
	for _, collection := range snapshot.Collections {
		for _, i := range collection.Notes {
			if snapshot.Notes[i].Path == projected.Path {
				t.Errorf("the system document joined %q", collection.ID)
			}
		}
	}
	for _, collection := range snapshot.Types {
		for _, i := range collection.Notes {
			if snapshot.Notes[i].Path == projected.Path {
				t.Errorf("the system document joined %q", collection.ID)
			}
		}
	}
}
