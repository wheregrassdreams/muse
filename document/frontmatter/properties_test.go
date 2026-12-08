package frontmatter

import (
	"strings"
	"testing"
)

func TestSetPropertyKeepsTitleAndListSemantics(t *testing.T) {
	const source = "---\ntitle: Legacy\nstatus: draft\n---\nBody\n"
	withTitle, err := SetProperty(source, "title", "", "text")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(withTitle, "title:") || !strings.HasSuffix(withTitle, "Body\n") {
		t.Fatalf("empty title did not remove only its override: %q", withTitle)
	}
	withTags, err := SetProperty(source, "tags", "one, two", "text")
	if err != nil {
		t.Fatal(err)
	}
	fields := Parse(withTags).Fields
	for _, field := range fields {
		if field.Key == "tags" && (field.Kind != "list" || field.Value != "one, two") {
			t.Fatalf("tags field = %+v", field)
		}
	}
}

func TestDeletePropertyProtectsCoreMetadata(t *testing.T) {
	const source = "---\ntype: note\ntags: [one]\nstatus: in_progress\n---\nBody\n"
	if _, err := DeleteProperty(source, "tags"); err == nil {
		t.Fatal("core tags field was deletable")
	}
	if _, err := SetProperty("---\ncreated_at: today\n---\n", "created", "tomorrow", "date"); err == nil {
		t.Fatal("managed timestamp was editable through generic property operation")
	}
}

func TestReplaceYAMLSourceOnlyReplacesFrontmatter(t *testing.T) {
	const source = "---\ntags: [old]\n---\n# Keep body\n"
	next, err := ReplaceYAMLSource(source, "---\ntags: [new]\n---")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(next, "---\ntags: [new]\n---\n") || !strings.HasSuffix(next, "# Keep body\n") {
		t.Fatalf("merged source = %q", next)
	}
	if _, err := ReplaceYAMLSource(source, "---\ntitle: bad\n---\nbody overwrite"); err == nil {
		t.Fatal("body content in source editor was accepted")
	}
}
