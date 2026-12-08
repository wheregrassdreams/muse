package vault

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/vault/migration"
)

func TestFrontmatterFormattingEdges(t *testing.T) {
	t.Run("BOM is preserved", func(t *testing.T) {
		src := "\ufeff---\ntype: Note\n---\nBody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		locs, err := v.svc.References(migration.Symbol{Kind: migration.Type, Name: "Note"})
		if err != nil || len(locs) != 1 {
			t.Fatalf("references = %#v, %v", locs, err)
		}
		if got := src[locs[0].Range.Start:locs[0].Range.End]; got != "Note" {
			t.Fatalf("range slices %q", got)
		}
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), strings.Replace(src, "type: Note", "type: Idea", 1); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("value on the next line", func(t *testing.T) {
		src := "---\ntype:\n  Note\n---\nBody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), strings.Replace(src, "  Note", "  Idea", 1); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("block scalar is skipped, not rewritten", func(t *testing.T) {
		src := "---\ntype: |\n  Note\n---\nBody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if !errors.Is(err, migration.ErrNoReferences) {
			t.Fatalf("error = %v, want migration.ErrNoReferences", err)
		}
		if len(edit.Skipped) != 1 || !errors.Is(edit.Skipped[0].Err, migration.ErrUnsupported) {
			t.Fatalf("skipped = %#v", edit.Skipped)
		}
		if got := v.read("a.md"); got != src {
			t.Errorf("file changed: %q", got)
		}
	})

	t.Run("an indented marker inside a block scalar does not end frontmatter", func(t *testing.T) {
		src := "---\ndescription: |\n  ---\ntype: Note\n---\nBody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(src, "type: Note", "type: Idea", 1)
		if got := v.read("a.md"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("document end marker", func(t *testing.T) {
		src := "---\ntype: Note\n...\nBody\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), strings.Replace(src, "type: Note", "type: Idea", 1); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("double quoted new value is escaped", func(t *testing.T) {
		src := "---\ntype: \"Note\"\n---\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, `A "quote"`)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), "---\ntype: \"A \\\"quote\\\"\"\n---\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("single quoted new value is escaped", func(t *testing.T) {
		src := "---\ntype: 'Note'\n---\n"
		v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
		edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "It's")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := v.read("a.md"), "---\ntype: 'It''s'\n---\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestApplyRefusesStalePlan(t *testing.T) {
	files := map[string]string{
		"a.md": "---\ntype: Note\n---\nA\n",
		"b.md": "---\ntype: Note\n---\nB\n",
	}
	v := newTestVault(t, files, map[string]string{"a.md": "Note", "b.md": "Note"})
	edit, err := v.svc.Rename(migration.Symbol{Kind: migration.Type, Name: "Note"}, "Idea")
	if err != nil {
		t.Fatal(err)
	}
	v.write("a.md", v.read("a.md")+"edited body\n")
	if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); !errors.Is(err, migration.ErrConflict) {
		t.Fatalf("Apply error = %v, want migration.ErrConflict", err)
	}
	for name, want := range files {
		if name == "a.md" {
			continue
		}
		if got := v.read(name); got != want {
			t.Errorf("%s was written despite the stale plan: %q", name, got)
		}
	}
	if !strings.Contains(v.read("a.md"), "edited body") {
		t.Error("a.md lost the concurrent edit")
	}
}

func TestApplyHandcraftedEdits(t *testing.T) {
	src := "---\ntype: Note\n---\n"
	v := newTestVault(t, map[string]string{"a.md": src}, map[string]string{"a.md": "Note"})
	edit := migration.WorkspaceEdit{
		ID: "handcrafted", Symbol: migration.Symbol{Kind: migration.Type, Name: "Note"}, NewName: "Idea",
		Files: []migration.FileEdit{{Path: "a.md", Offset: strings.Index(src, "Note"), Old: "Note", New: "Idea"}},
	}
	if _, err := v.svc.Apply(context.Background(), edit, migration.ApplyOptions{}); err != nil {
		t.Fatalf("valid handcrafted edit failed: %v", err)
	}
	if got := v.read("a.md"); got != strings.Replace(src, "Note", "Idea", 1) {
		t.Errorf("got %q", got)
	}

	// An edit whose old bytes are not the file's actual symbol value must not be
	// applied just because the offset happens to be in range.
	bad := migration.WorkspaceEdit{
		ID: "handcrafted-bad", Symbol: migration.Symbol{Kind: migration.Type, Name: "Note"}, NewName: "Idea",
		Files: []migration.FileEdit{{Path: "a.md", Offset: strings.Index(v.read("a.md"), "Idea"), Old: "Note", New: "Idea"}},
	}
	if _, err := v.svc.Apply(context.Background(), bad, migration.ApplyOptions{}); !errors.Is(err, migration.ErrConflict) {
		t.Fatalf("mismatched edit error = %v, want migration.ErrConflict", err)
	}
}
