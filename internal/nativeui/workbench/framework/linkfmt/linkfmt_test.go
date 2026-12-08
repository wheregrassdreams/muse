package linkfmt

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wheregrassdreams/muse-editor/markdown/inline"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/dnd"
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

// TestDropAndRenderAgreeOnImages is the parity test: the app's predicate, the
// engine's predicate and the drop writer's embed must make the same call for
// the same name. They disagreed on .heic/.heif versus .ico/.tiff, which drew a
// picture for one surface and a link for another.
func TestDropAndRenderAgreeOnImages(t *testing.T) {
	if app, engine := doctypes.ImageExtensions(), inline.ImageExtensions(); !reflect.DeepEqual(app, engine) {
		t.Fatalf("extension lists disagree: app=%v engine=%v", app, engine)
	}
	cases := []struct {
		name  string
		image bool
	}{
		{"a.png", true}, {"A.PNG", true}, {"a.jpg", true}, {"a.jpeg", true},
		{"a.gif", true}, {"a.webp", true}, {"a.bmp", true},
		{"a.tif", true}, {"a.tiff", true}, {"a.ico", true},
		{"a.avif", true}, {"a.heic", true}, {"a.HEIF", true},
		{"a.svg", true},
		{"photo", false}, {"Note", false}, {"a.md", false},
		{"board.canvas", false}, {"a.png#anchor", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, engine := doctypes.IsImagePath(tc.name), inline.IsImageName(tc.name)
			if app != engine {
				t.Fatalf("predicates disagree on %q: app=%v engine=%v", tc.name, app, engine)
			}
			if app != tc.image {
				t.Fatalf("IsImagePath(%q) = %v, want %v", tc.name, app, tc.image)
			}
			// The drop writer's call is the renderer's: only a File embeds.
			item := dnd.Item{Kind: dnd.File, ID: tc.name, Label: "file"}
			if got, want := strings.HasPrefix(Link(item, Wiki, ""), "![["), tc.image; got != want {
				t.Errorf("wiki drop of %q embedded=%v, renderer draws=%v", tc.name, got, want)
			}
			if got, want := strings.HasPrefix(Link(item, Markdown, ""), "!["), tc.image; got != want {
				t.Errorf("markdown drop of %q embedded=%v, renderer draws=%v", tc.name, got, want)
			}
		})
	}
}

// TestDropEmbedsEveryFormatTheRendererDraws covers the whole canonical list,
// and keeps a note and a non-image file linking as notes and files.
func TestDropEmbedsEveryFormatTheRendererDraws(t *testing.T) {
	for _, ext := range inline.ImageExtensions() {
		item := dnd.Item{Kind: dnd.File, ID: "assets/photo" + ext, Label: "photo"}
		if got := Link(item, Wiki, ""); got != "![[assets/photo"+ext+"]]" {
			t.Errorf("a drop of photo%s wrote %q, want an image embed", ext, got)
		}
		if got := Link(item, Markdown, ""); !strings.HasPrefix(got, "![photo](") {
			t.Errorf("a markdown drop of photo%s wrote %q, want an image embed", ext, got)
		}
	}
	if got := Link(dnd.Item{Kind: dnd.Note, ID: "Notes/Photo.md", Label: "Photo"}, Wiki, ""); got != "[[Notes/Photo]]" {
		t.Errorf("a note wrote %q, want a note link", got)
	}
	if got := Link(dnd.Item{Kind: dnd.File, ID: "Notes/Photo.canvas", Label: "Photo"}, Markdown, ""); got != "[Photo](Notes/Photo.canvas)" {
		t.Errorf("a canvas file wrote %q, want a link", got)
	}
}
