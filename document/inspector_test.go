package document

import (
	"testing"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

func TestInspectDocumentReturnsPropertiesBodyAndFactsFromOneParse(t *testing.T) {
	const source = "---\ntags: [work, notes]\n---\n# Heading\n\nbody words\n"
	snapshot := InspectDocument(source, "/vault/note.md", nil)
	if !snapshot.Valid || snapshot.Error != "" {
		t.Fatalf("snapshot = %+v, want valid", snapshot)
	}
	if got, want := snapshot.Properties.Keys(), []string{"tags"}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("property keys = %v, want %v", got, want)
	}
	if snapshot.Body != "# Heading\n\nbody words\n" {
		t.Fatalf("body = %q", snapshot.Body)
	}
	if snapshot.Facts.BodyWords != 4 {
		t.Fatalf("body words = %d, want 4", snapshot.Facts.BodyWords)
	}
	if snapshot.YAMLSource != "---\ntags: [work, notes]\n---\n" {
		t.Fatalf("YAML source = %q", snapshot.YAMLSource)
	}
}

func TestInspectDocumentKeepsTheWholeSourceWhenFrontmatterIsBad(t *testing.T) {
	const source = "---\nfoo: [unclosed\n---\nbody\n"
	snapshot := InspectDocument(source, "/vault/note.md", nil)
	if snapshot.Valid {
		t.Fatal("bad YAML reported as valid")
	}
	if snapshot.Body != source {
		t.Fatalf("body = %q, want the whole source", snapshot.Body)
	}
}

func TestInspectPropertiesParsesAuthoredProperties(t *testing.T) {
	const source = "---\ntype: note\ntags: [work, notes]\nstatus: draft\n---\n# Heading\n"
	snapshot := InspectProperties(source)
	if !snapshot.Valid || snapshot.Error != "" {
		t.Fatalf("snapshot = %+v, want valid", snapshot)
	}
	if snapshot.YAMLSource != "---\ntype: note\ntags: [work, notes]\nstatus: draft\n---\n" {
		t.Errorf("YAML source = %q", snapshot.YAMLSource)
	}
	if got, want := snapshot.Properties.Keys(), []string{"type", "tags", "status"}; len(got) != len(want) {
		t.Fatalf("property keys = %v, want %v", got, want)
	}
	tags, ok := snapshot.Properties.Get("tags")
	if !ok || tags.Kind != KindList || len(tags.List) != 2 || !tags.Editable {
		t.Errorf("tags = %+v, want an editable list", tags)
	}
}

func TestInspectPropertiesReportsBadYAML(t *testing.T) {
	const source = "---\nfoo: [unclosed\n---\nbody\n"
	snapshot := InspectProperties(source)
	if snapshot.Valid {
		t.Fatal("bad YAML reported as valid")
	}
	if snapshot.Properties.Len() != 0 {
		t.Errorf("bad YAML properties = %v, want empty", snapshot.Properties.Keys())
	}
	if want := frontmatter.Parse(source).Err.Error(); snapshot.Error != want {
		t.Errorf("error = %q, want the panel's current message %q", snapshot.Error, want)
	}
}

func TestInspectPropertiesWithoutFrontmatter(t *testing.T) {
	for _, source := range []string{"body only\n", "---\n---\nbody\n"} {
		snapshot := InspectProperties(source)
		if !snapshot.Valid || snapshot.Error != "" {
			t.Errorf("InspectProperties(%q) = %+v, want valid", source, snapshot)
		}
		if snapshot.Properties.Len() != 0 {
			t.Errorf("InspectProperties(%q) properties = %v, want empty", source, snapshot.Properties.Keys())
		}
		if snapshot.YAMLSource != "---\n---\n" {
			t.Errorf("InspectProperties(%q) YAML source = %q", source, snapshot.YAMLSource)
		}
	}
}

func TestValidFrontmatter(t *testing.T) {
	cases := map[string]bool{
		"---\ntags: [one]\n---\nbody\n": true,
		"body only\n":                   true,
		"---\n---\nbody\n":              true,
		"---\nfoo: [unclosed\n---\n":    false,
		"---\ntags: [one]\nbody\n":      false,
	}
	for source, want := range cases {
		if got := ValidFrontmatter(source); got != want {
			t.Errorf("ValidFrontmatter(%q) = %v, want %v", source, got, want)
		}
	}
}

func TestPropertiesSnapshotParseErr(t *testing.T) {
	valid := InspectProperties("---\ntags: [one]\n---\nbody\n")
	if err := valid.ParseErr(); err != nil {
		t.Errorf("valid snapshot ParseErr() = %v, want nil", err)
	}

	invalid := InspectProperties("---\nfoo: [unclosed\n---\nbody\n")
	if invalid.Valid || invalid.Error == "" {
		t.Fatalf("invalid snapshot = %+v, want Valid=false and an error message", invalid)
	}
	if err := invalid.ParseErr(); err == nil || err.Error() != invalid.Error {
		t.Errorf("invalid snapshot ParseErr() = %v, want %q", err, invalid.Error)
	}

	empty := PropertiesSnapshot{}
	if empty.Valid {
		t.Fatal("zero snapshot reported as valid")
	}
	err := empty.ParseErr()
	if err == nil || err.Error() == "" {
		t.Errorf("empty-error snapshot ParseErr() = %v, want a generic non-empty error", err)
	}
}

func TestDocumentTitleUsesBodyH1ThenFileName(t *testing.T) {
	if got := DocumentTitle("---\ntitle: Legacy\n---\n# Canonical title\n", "/vault/note.md"); got != "Canonical title" {
		t.Errorf("DocumentTitle with H1 = %q", got)
	}
	if got := DocumentTitle("body only\n", "/vault/note.md"); got != "note" {
		t.Errorf("DocumentTitle fallback = %q, want note", got)
	}
}
