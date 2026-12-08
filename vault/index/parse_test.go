package index

import "testing"

func TestParseDocumentArchived(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   bool
	}{
		{"absent", "# Note\n", false},
		{"true", "---\narchived: true\n---\n# Note\n", true},
		{"quoted true", "---\narchived: \"true\"\n---\n# Note\n", true},
		{"yes", "---\narchived: yes\n---\n# Note\n", true},
		{"numeric one", "---\narchived: 1\n---\n# Note\n", true},
		{"capitalized key and value", "---\nArchived: TRUE\n---\n# Note\n", true},
		{"spaced key", "---\narchived : Yes\n---\n# Note\n", true},
		{"legacy key", "---\narchive: yes\n---\n# Note\n", true},
		{"legacy key uppercase", "---\nARCHIVE: 1\n---\n# Note\n", true},
		{"false", "---\narchived: false\n---\n# Note\n", false},
		{"quoted false", "---\narchived: \"false\"\n---\n# Note\n", false},
		{"numeric zero", "---\narchived: 0\n---\n# Note\n", false},
		{"arbitrary word", "---\narchived: enabled\n---\n# Note\n", false},
		{"on is not accepted", "---\narchived: on\n---\n# Note\n", false},
		{"prefixed key", "---\narchived_by: someone\n---\n# Note\n", false},
		{"nested value", "---\nmeta:\n  archived: true\n---\n# Note\n", false},
		{"invalid frontmatter", "---\narchived: [\n---\n# Note\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parseDocument("notes/example.md", tt.source)
			if d.Archived != tt.want {
				t.Fatalf("Archived = %v, want %v for source %q", d.Archived, tt.want, tt.source)
			}
			if copy := *d; copy.Archived != tt.want {
				t.Fatalf("value copy lost Archived: %v", copy.Archived)
			}
		})
	}
}

func TestParseDocumentProjectsProperties(t *testing.T) {
	d := parseDocument("notes/example.md", "---\ntype: project\ntags: [work, urgent]\nstatus: active\ndue: 2026-01-02\n---\n# Example\n")
	if got, want := d.Properties.List("tags"), []string{"work", "urgent"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Properties.List(tags) = %v, want %v", got, want)
	}
	if status, ok := d.Properties.Get("status"); !ok || status.Text != "active" {
		t.Fatalf("Properties.Get(status) = %+v, %v", status, ok)
	}
	if d.Type != "project" {
		t.Fatalf("Type = %q, want project", d.Type)
	}

	// A malformed document still yields a usable, empty property set.
	bad := parseDocument("notes/bad.md", "---\ntags: [\n---\nBody\n")
	if bad.Properties.Len() != 0 {
		t.Fatalf("malformed Properties = %+v, want empty", bad.Properties.All())
	}
}
