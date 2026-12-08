package nativeui

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

// TestFM003SavingIsIdempotent: the managed timestamp rewrites only its value.
// The block's separator is the one the note already had (or the one the first
// save created), never a second blank line, and a save with nothing to do
// writes the same bytes.
func TestFM003SavingIsIdempotent(t *testing.T) {
	const withFrontmatter = "---\naliases:\n  - Atlas Overview\n---\n# Atlas Overview\n\nBody.\n"
	const plain = "# Atlas Overview\n\nBody.\n"
	for _, tc := range []struct{ name, src string }{
		{"frontmatter", withFrontmatter},
		{"no frontmatter", plain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, path := runtimeFixtureWithNotes(t, map[string]string{"note.md": tc.src})
			tt.Frame()
			tt.Frame()

			save := func(tail string) string {
				t.Helper()
				if err := a.noteEditor().ReplaceUser(a.noteEditor().Source() + tail); err != nil {
					t.Fatal(err)
				}
				expireAutosave(a)
				waitDocument(t, tt, func() bool {
					state := a.noteEditor().PersistenceState()
					return !state.Saving && state.AutosaveDue.IsZero() && state.MetadataDue.IsZero() && !a.noteEditor().Snapshot().Dirty
				})
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}

			first := save("1")
			second := save("2")
			firstSpan, secondSpan := frontmatter.SpanOf(first), frontmatter.SpanOf(second)
			if firstSpan.Has != secondSpan.Has {
				t.Fatalf("the first save and the second disagree about having frontmatter: %+v then %+v", firstSpan, secondSpan)
			}
			// The timestamp's fractional digits vary, so offsets may move by a
			// few bytes; the shape must not. Normalise the value and the edit
			// tail and require the whole note to be the same.
			normal := func(source string, span frontmatter.Span) string {
				lines := strings.Split(source, "\n")
				for i, line := range lines {
					if strings.HasPrefix(line, "updated_at:") {
						lines[i] = "updated_at: <timestamp>"
					}
				}
				if n := len(lines); n > 0 {
					lines[n-1] = "<tail>"
				}
				return strings.Join(lines, "\n")
			}
			if normal(first, firstSpan) != normal(second, secondSpan) {
				t.Fatalf("a save changed the note besides its timestamp and edit:\nfirst=%q\nsecond=%q", first, second)
			}
			if strings.Count(first, "\n") != strings.Count(second, "\n") {
				t.Fatalf("a save changed the line count: %d then %d", strings.Count(first, "\n"), strings.Count(second, "\n"))
			}
			if firstGap, secondGap := strings.HasPrefix(first[firstSpan.End:], "\n\n"), strings.HasPrefix(second[secondSpan.End:], "\n\n"); firstGap != secondGap {
				t.Fatalf("a save added or removed the separator after the block: %q then %q", first, second)
			}

			// Saving with nothing to do is byte-identical.
			if err := a.documentSave.SaveCurrent(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.documentSave.SaveCurrent(); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("two saves with no edit differ:\n%s\n%s", before, after)
			}
		})
	}
}
