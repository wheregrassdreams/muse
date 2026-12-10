package shell

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSidebarTreeRowsCountDirectChildren: a folder's number is what sits
// directly inside it — notes and subfolders — rather than its whole subtree,
// and a file row carries none. The count follows the tree's own visibility
// rule, so hidden and unsupported files do not inflate it.
func TestSidebarTreeRowsCountDirectChildren(t *testing.T) {
	root := t.TempDir()
	write := func(relative, body string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Top.md", "# top\n")
	write("Projects/One.md", "# one\n")
	write("Projects/Two.md", "# two\n")
	write("Projects/Nested/Deep.md", "# deep\n")
	write("Projects/.hidden.md", "# hidden\n")
	write("Projects/archive.zip", "not a note\n")
	write("Filtered/.hidden.md", "# hidden\n")
	write("Filtered/archive.zip", "not a note\n")
	a := newFileTreeTestApp(t, root)

	counts := func() map[string]int {
		t.Helper()
		out := map[string]int{}
		for _, row := range a.sidebarTreeRows("") {
			out[row.Path] = row.Count
			if !row.Directory && row.Count != 0 {
				t.Fatalf("the file row %q carries a count: %d", row.Path, row.Count)
			}
		}
		return out
	}

	rows := counts()
	if got, want := rows["Projects"], 3; got != want {
		t.Fatalf("Projects shows %d, want its two notes and one subfolder (%d)", got, want)
	}
	if got := rows["Top.md"]; got != 0 {
		t.Fatalf("the top-level note shows %d, want no count", got)
	}
	if got, ok := rows["Filtered"]; !ok || got != 0 {
		t.Fatalf("a folder of hidden and unsupported files shows %d (present=%v), want 0", got, ok)
	}

	// The subfolder's own note belongs to it, not to the folder above.
	a.features.fileTree.SetExpanded(filepath.Join(root, "Projects"), true)
	rows = counts()
	if got, want := rows["Projects/Nested"], 1; got != want {
		t.Fatalf("Nested shows %d, want %d", got, want)
	}
}
