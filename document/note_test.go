package document

import (
	"testing"
)

func TestNoteRecordOwnsPathSourceAndRevision(t *testing.T) {
	source := "---\ntype: research\ntags: [work]\n---\nfirst"
	note := NewRecord("notes/work.md", source, "disk-r1")
	if note.Path != "notes/work.md" || note.Source != source || note.Revision != "disk-r1" {
		t.Fatalf("record = %#v, want path/source/revision only", note)
	}
}

func TestNewRecordDoesNotParseInvalidFrontmatter(t *testing.T) {
	source := "---\ntype: [unclosed\n---\nbody"
	if InspectProperties(source).Valid {
		t.Fatalf("test fixture is unexpectedly valid frontmatter: %q", source)
	}
	note := NewRecord("notes/broken.md", source, "disk-r2")
	if note.Source != source {
		t.Fatalf("source = %q, want original %q", note.Source, source)
	}
	if note.Path != "notes/broken.md" || note.Revision != "disk-r2" {
		t.Fatalf("record = %#v", note)
	}
}

func TestNoteUsesPathAsCurrentIdentity(t *testing.T) {
	note := NewRecord("", "draft", "")
	if note.Path != "" || note.Source != "draft" {
		t.Fatalf("untitled note = %#v", note)
	}
}
