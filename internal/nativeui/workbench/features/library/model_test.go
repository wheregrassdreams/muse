package library

import (
	"reflect"
	"testing"
	"unicode/utf8"

	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
)

type fakeVault struct {
	paths []string
	docs  map[string]vaultindex.Document
}

func (f *fakeVault) Paths() []string { return f.paths }

func (f *fakeVault) Document(path string) (vaultindex.Document, bool) {
	doc, ok := f.docs[path]
	return doc, ok
}

func note(title, source, typ string) vaultindex.Document {
	return vaultindex.Document{Title: title, Source: source, Type: typ}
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
		docs: map[string]vaultindex.Document{
			"Inbox.md": note("Inbox", "# Inbox\nRoot body\n", "note"),
			"Zeta.md": {
				Title:    "Zeta",
				Source:   "---\ntype: note\ntags: [old, done]\narchived: true\n---\n# Zeta\nArchived body\n",
				Type:     "note",
				Tags:     []string{"old", "done"},
				Archived: true,
			},
			"Notes.MD": note("Notes With Caps", "# Notes With Caps\nUppercase extension\n", "note"),
			"Projects/Alpha.md": {
				Title:  "Alpha",
				Source: "---\ntitle: Alpha\ntype: project\ntags:\n  - work\n  - urgent\narchived: false\n---\n# Alpha\nAlpha body\n",
				Type:   "project",
				Tags:   []string{"work", "urgent"},
			},
			"Projects/Beta.md": note("beta project", "---\ntype: project\n---\n# beta project\nBeta body\n", "project"),
			"Projects/Gamma.md": {
				Title:    "Gamma",
				Source:   "---\narchive: true\n---\n# Gamma\nGamma body\n",
				Type:     "note",
				Archived: true,
			},
			"Projects/Sub/Deep.md": note("Deep", "---\ntype: note\n---\n# Deep\nDeep body\n", "note"),
			"Journal/Trip.md":      note("Trip Notes", "# Trip Notes\nTrip body\n", "note"),
			"Journal/Old.md": {
				Title:    "Old Journal",
				Source:   "---\narchived: 1\n---\n# Old Journal\nOld body\n",
				Type:     "note",
				Archived: true,
			},
			"ArchiveOnly/Solo.md": {
				Title:    "Solo",
				Source:   "---\narchived: yes\n---\n# Solo\nSolo body\n",
				Type:     "note",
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

func findNote(t *testing.T, snapshot Snapshot, path string) Note {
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
	doc.Tags[0] = "mutated"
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
		docs: map[string]vaultindex.Document{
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
		docs: map[string]vaultindex.Document{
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

func TestStripFrontmatter(t *testing.T) {
	tests := []struct {
		name, source, want string
	}{
		{"no frontmatter", "# Note\nBody\n", "# Note\nBody\n"},
		{"block removed", "---\ntitle: x\ntags: [a]\n---\nBody\n", "Body\n"},
		{"crlf block removed", "---\r\ntitle: x\r\n---\r\nBody\r\n", "Body\r\n"},
		{"dots terminator", "---\ntitle: x\n...\nBody\n", "Body\n"},
		{"empty block", "---\n---\nBody\n", "Body\n"},
		{"no trailing newline", "---\ntitle: x\n---", ""},
		{"unterminated", "---\ntitle: x\nBody\n", "---\ntitle: x\nBody\n"},
		{"leading blank line", "\n---\ntitle: x\n---\nBody\n", "\n---\ntitle: x\n---\nBody\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripFrontmatter(tt.source); got != tt.want {
				t.Fatalf("stripFrontmatter(%q) = %q, want %q", tt.source, got, tt.want)
			}
		})
	}
}
