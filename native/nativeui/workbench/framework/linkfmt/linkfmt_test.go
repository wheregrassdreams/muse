package linkfmt

import (
	"testing"

	"muse/nativeui/workbench/framework/dnd"
)

func TestLinkWritesTheVaultsOwnLinks(t *testing.T) {
	cases := []struct {
		name   string
		item   dnd.Item
		format Format
		from   string
		want   string
	}{
		{
			name: "a note links by path",
			item: dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"},
			want: "[[Projects/Atlas/Overview|Atlas Overview]]",
		},
		{
			name: "a note whose title is its name needs no alias",
			item: dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Overview"},
			want: "[[Projects/Atlas/Overview]]",
		},
		{
			name: "a note without a title falls back to its name",
			item: dnd.Item{Kind: dnd.Note, ID: "Inbox/Quick note.md"},
			want: "[[Inbox/Quick note]]",
		},
		{
			name: "an image embeds and keeps its extension",
			item: dnd.Item{Kind: dnd.File, ID: "Attachments/animation.gif", Label: "animation"},
			want: "![[Attachments/animation.gif]]",
		},
		{
			name: "a plain file links",
			item: dnd.Item{Kind: dnd.File, ID: "Attachments/report.pdf", Label: "report"},
			want: "[[Attachments/report.pdf|report]]",
		},
		{
			name:   "markdown links a note",
			item:   dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"},
			format: Markdown,
			want:   "[Atlas Overview](Projects/Atlas/Overview.md)",
		},
		{
			name:   "markdown embeds an image",
			item:   dnd.Item{Kind: dnd.File, ID: "Attachments/photo.jpg", Label: "photo"},
			format: Markdown,
			want:   "![photo](Attachments/photo.jpg)",
		},
		{
			name:   "a markdown link from the note's own directory drops the shared prefix",
			item:   dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"},
			format: Markdown,
			from:   "Projects/Atlas",
			want:   "[Atlas Overview](Overview.md)",
		},
		{
			name:   "a markdown link walks down from a sibling directory",
			item:   dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"},
			format: Markdown,
			from:   "Projects/Budget",
			want:   "[Atlas Overview](../Atlas/Overview.md)",
		},
		{
			name:   "a markdown link to an attachment with a space is bracketed",
			item:   dnd.Item{Kind: dnd.File, ID: "Attachments/flow chart.webp", Label: "flow chart"},
			format: Markdown,
			from:   "Notes",
			want:   "![flow chart](<../Attachments/flow chart.webp>)",
		},
		{
			name:   "a wiki link ignores where it is written",
			item:   dnd.Item{Kind: dnd.Note, ID: "Projects/Atlas/Overview.md", Label: "Atlas Overview"},
			format: Wiki,
			from:   "Inbox",
			want:   "[[Projects/Atlas/Overview|Atlas Overview]]",
		},
		{
			name:   "a pipe in a title is escaped, not read as an alias",
			item:   dnd.Item{Kind: dnd.Note, ID: "Notes/Agenda.md", Label: "Agenda | 2027"},
			format: Wiki,
			want:   `[[Notes/Agenda|Agenda \| 2027]]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Link(tc.item, tc.format, tc.from); got != tc.want {
				t.Fatalf("Link(%+v) = %q, want %q", tc.item, got, tc.want)
			}
		})
	}
}

func TestLinkWritesNothingForAPlace(t *testing.T) {
	if got := Link(dnd.Item{Kind: dnd.Folder, ID: "Projects"}, Wiki, ""); got != "" {
		t.Fatalf("a folder wrote %q", got)
	}
	if got := Link(dnd.Item{Kind: dnd.Note}, Wiki, ""); got != "" {
		t.Fatalf("an empty path wrote %q", got)
	}
}
