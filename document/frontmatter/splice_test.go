package frontmatter

import (
	"errors"
	"testing"
)

func TestParseScalarFieldsAndSpliceBytes(t *testing.T) {
	src := []byte("---\ntitle: \"Hello\"\ntype: 'Project' # keep comment\n---\nBody text.\n")
	doc, err := ParseScalarFields(src)
	if err != nil {
		t.Fatalf("ParseScalarFields: %v", err)
	}
	field, ok := doc.First("type")
	if !ok || !field.Ranged {
		t.Fatalf("expected ranged type field, got %+v (ok=%v)", field, ok)
	}
	if field.Value != "Project" || field.Text(src) != "Project" {
		t.Fatalf("field value/text = %q/%q, want Project", field.Value, field.Text(src))
	}
	got := string(SpliceBytes(src, field.Start, field.End, "Initiative"))
	want := "---\ntitle: \"Hello\"\ntype: 'Initiative' # keep comment\n---\nBody text.\n"
	if got != want {
		t.Fatalf("spliced = %q, want %q", got, want)
	}
}

func TestParseScalarFieldsEdges(t *testing.T) {
	if _, err := ParseScalarFields([]byte("no frontmatter\n")); !errors.Is(err, ErrNoFrontmatter) {
		t.Fatalf("no frontmatter err = %v, want ErrNoFrontmatter", err)
	}
	if _, err := ParseScalarFields([]byte("---\ntype: [unterminated\n---\n")); !errors.Is(err, ErrUnparseable) {
		t.Fatalf("unparseable err = %v, want ErrUnparseable", err)
	}
	dupSrc := []byte("---\ntype: A\ntype: B\n---\n")
	doc, err := ParseScalarFields(dupSrc)
	if err != nil {
		t.Fatalf("duplicate key parse: %v", err)
	}
	if doc.Duplicates["type"] != 2 {
		t.Fatalf("Duplicates[type] = %d, want 2", doc.Duplicates["type"])
	}
}
