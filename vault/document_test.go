package vault

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/document/types"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

func TestDocumentBodyStripsOnlyTheFrontmatterSpan(t *testing.T) {
	const source = "---\ntype: project\ntags: [work]\n---\n# Title\n\nBody\n"
	doc := documentFromRecord(vaultindex.Record{Source: source, BodyStart: strings.Index(source, "# Title")})
	if got, want := doc.Body(), "# Title\n\nBody\n"; got != want {
		t.Fatalf("Body() = %q, want %q", got, want)
	}

	plain := documentFromRecord(vaultindex.Record{Source: "# No frontmatter\n\nBody\n"})
	if got, want := plain.Body(), "# No frontmatter\n\nBody\n"; got != want {
		t.Fatalf("Body() without frontmatter = %q, want %q", got, want)
	}

	// A malformed projection must never hide the source from a read-only view.
	outOfRange := documentFromRecord(vaultindex.Record{Source: source, BodyStart: len(source) + 1})
	if got := outOfRange.Body(); got != source {
		t.Fatalf("Body() with out-of-range offset = %q, want the whole source", got)
	}
	empty := documentFromRecord(vaultindex.Record{Source: source, BodyStart: len(source)})
	if got := empty.Body(); got != "" {
		t.Fatalf("Body() at end of source = %q, want empty", got)
	}
}

func TestDocumentFromRecordCarriesThePublicFields(t *testing.T) {
	var properties types.PropertySet
	properties.Set(types.Property{Key: "tags", Kind: types.KindList, List: []string{"work"}})
	properties.Set(types.Property{Key: "status", Kind: types.KindSelect, Text: "active"})
	links := []vaultlinks.Link{{Source: "Projects/Alpha.md", Target: "Other", Label: "H"}}
	record := vaultindex.Record{
		Path: "Projects/Alpha.md", Title: "Alpha", Source: "---\ntags: [work]\n---\n# Alpha\n",
		Revision: document.Revision("rev-1"), Type: "project",
		CreatedAt: "2026-01-02", UpdatedAt: "2026-02-03", Archived: true,
		BodyStart: strings.Index("---\ntags: [work]\n---\n# Alpha\n", "# Alpha"), Properties: properties, Links: links,
	}

	doc := documentFromRecord(record)
	if doc.Path != "Projects/Alpha.md" || doc.Title != "Alpha" || doc.Type != types.NoteType("project") {
		t.Fatalf("identity projection = %+v", doc)
	}
	if doc.Revision != document.Revision("rev-1") || doc.CreatedAt != "2026-01-02" || doc.UpdatedAt != "2026-02-03" || !doc.Archived {
		t.Fatalf("lifecycle projection = %+v", doc)
	}
	if got, want := doc.Properties.List("TAGS"), []string{"work"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Properties.List(tags) = %v, want %v", got, want)
	}
	if status, ok := doc.Properties.Get("status"); !ok || status.Text != "active" {
		t.Fatalf("Properties.Get(status) = %+v, %v", status, ok)
	}
	if doc.Body() != "# Alpha\n" {
		t.Fatalf("Body() = %q", doc.Body())
	}

	// The entity owns copies: mutating the record must not leak into it.
	record.Properties.Set(types.Property{Key: "tags", Kind: types.KindList, List: []string{"mutated"}})
	record.Links[0].Target = "mutated"
	if got := doc.Properties.List("tags"); !reflect.DeepEqual(got, []string{"work"}) {
		t.Fatalf("entity properties aliased the record: %v", got)
	}
	if doc.Links[0].Target != "Other" {
		t.Fatalf("entity links aliased the record: %+v", doc.Links)
	}
}

func TestDocumentTypeDefaultsToNote(t *testing.T) {
	record := vaultindex.Record{Path: "note.md", Source: "# Note\n"}
	doc := documentFromRecord(record)
	if doc.Type != types.DefaultNoteType {
		t.Fatalf("Type = %q, want the default note type", doc.Type)
	}
}
