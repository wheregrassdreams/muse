package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/ports"
)

type fakeSourceFilter struct {
	span ports.SourceSpan
}

func (f fakeSourceFilter) SpanOf(string) ports.SourceSpan { return f.span }

type fakeFileKinds struct {
	image    bool
	markdown bool
}

func (f fakeFileKinds) IsImagePath(string) bool            { return f.image }
func (f fakeFileKinds) IsMarkdownDocumentPath(string) bool { return f.markdown }
func (f fakeFileKinds) IsMarkdownPath(string) bool         { return f.markdown }
func (f fakeFileKinds) CodeLanguageFor(string) string      { return "testlang" }

type fakeWikiProvider struct {
	suggestions []ports.WikiSuggestion
	texts       map[string]string
}

func (f fakeWikiProvider) Suggestions(string) []ports.WikiSuggestion { return f.suggestions }
func (f fakeWikiProvider) LinkText(target string, _ []string) string {
	if text, ok := f.texts[target]; ok {
		return text
	}
	return defaultWikiLinkText(target, nil)
}
func (f fakeWikiProvider) LinkTexts(catalogue []string) map[string]string {
	out := make(map[string]string, len(catalogue))
	for _, target := range catalogue {
		if text, ok := f.texts[target]; ok {
			out[target] = text
			continue
		}
		out[target] = defaultWikiLinkText(target, catalogue)
	}
	return out
}

type reverseRanker struct{}

func (reverseRanker) Rank(_ string, candidates []ports.SuggestionCandidate) []ports.RankedSuggestion {
	out := make([]ports.RankedSuggestion, 0, len(candidates))
	for i := len(candidates) - 1; i >= 0; i-- {
		out = append(out, ports.RankedSuggestion{Path: candidates[i].Path, Score: len(candidates) - 1 - i})
	}
	return out
}

func TestSourceFilterPortOverridesFrontmatterSpan(t *testing.T) {
	const src = "@@meta@@\n# Body\n"
	e := New(src, Options{
		HideFrontmatter: true,
		SourceFilter:    fakeSourceFilter{span: ports.SourceSpan{Start: 0, End: 8, BodyStart: 9, Has: true}},
	})
	if got := e.BodyStart(); got != 9 {
		t.Fatalf("BodyStart() = %d, want 9 from fake SourceFilter", got)
	}
	if got := e.searchSource(); got[:8] != "        " {
		t.Fatalf("searchSource() = %q, want the fake span masked", got)
	}
	if len(e.leaves) == 0 || e.leaves[0].kind != kHeading {
		t.Fatalf("first visible leaf = %+v, want body heading after fake span", e.leaves)
	}
	for _, leaf := range e.leaves {
		if leaf.lineStart < 9 {
			t.Fatalf("leaf at %d was not hidden by the fake SourceFilter", leaf.lineStart)
		}
	}
}

func TestFileKindResolverPortClassifiesPaths(t *testing.T) {
	e := New("body", Options{FileKindResolver: fakeFileKinds{image: true, markdown: false}})
	if !e.isImagePath("anything.xyz") || e.isImagePath("photo.png") != true {
		t.Fatal("FileKindResolver.IsImagePath was not used")
	}
	if e.isMarkdownVaultItem("note.md") {
		t.Fatal("FileKindResolver.IsMarkdownDocumentPath was not used")
	}
	e.SetOptions(Options{FileKindResolver: fakeFileKinds{image: false, markdown: true}})
	if e.isImagePath("photo.png") {
		t.Fatal("updated FileKindResolver did not classify non-images")
	}
	if !e.isMarkdownVaultItem("note.md") {
		t.Fatal("updated FileKindResolver did not classify Markdown")
	}
}

func TestWikiLinkProviderAndRankerPortsDrivePicker(t *testing.T) {
	h := newHarness(t, "# Home\n\nAsk \n")
	h.e.opts.WikiLinkProvider = fakeWikiProvider{
		suggestions: []ports.WikiSuggestion{
			{Target: "A/Note", Title: "First"},
			{Target: "B/Note", Title: "Second", Aliases: []string{"alias"}},
		},
		texts: map[string]string{"A/Note": "ShortA", "B/Note": "CustomB"},
	}
	h.e.opts.SuggestionRanker = reverseRanker{}
	h.caretAt(len(h.e.Source()))
	h.typ("[")
	h.typ("[")
	frame := h.e.wikiPopup.Frame()
	if !frame.Open() || len(frame.Items()) != 2 {
		t.Fatalf("popup did not list provider suggestions: %+v", frame)
	}
	if got := frame.Items()[0]; got.Target != "B/Note" || got.Insert != "CustomB" {
		t.Fatalf("first row = %+v, want reversed ranker order with provider LinkTexts", got)
	}
	if got := frame.Items()[1]; got.Target != "A/Note" || got.Insert != "ShortA" {
		t.Fatalf("second row = %+v", got)
	}
	h.key(0, ui.KeyEnter)
	h.want("# Home\n\nAsk \n[[CustomB]]")
}

func TestLinkResolverPortResolvesStateAndEmbed(t *testing.T) {
	h := newHarness(t, "Host.\n\n![[Target]]\n")
	opts := h.e.Options()
	opts.CurrentPath = "/vault/Host.md"
	opts.AssetRoot = "/vault"
	opts.LinkResolver = fakeLinkResolver{
		state: ports.LinkTargetInvalid,
		embed: func(currentPath, target string) (string, string, bool) {
			if currentPath != "/vault/Host.md" || target != "Target" {
				return "", "", false
			}
			return "Projects/Target.md", "# Embedded\n\nBody.", true
		},
	}
	h.e.SetOptions(opts)
	h.frame()
	if got := h.e.wikiTargetState("missing"); got != ports.LinkTargetInvalid {
		t.Fatalf("target state = %v, want invalid from LinkResolver", got)
	}
	if obj := findEmbeddedNoteObject(h.e); obj == nil || obj.embed == nil {
		t.Fatal("LinkResolver.ResolveEmbed did not render the embedded note")
	}
}

type fakeLinkResolver struct {
	state ports.LinkTargetState
	embed func(currentPath, target string) (string, string, bool)
}

func (f fakeLinkResolver) TargetState(string, string) ports.LinkTargetState { return f.state }
func (f fakeLinkResolver) ResolveEmbed(currentPath, target string) (string, string, bool) {
	if f.embed == nil {
		return "", "", false
	}
	return f.embed(currentPath, target)
}

func TestZeroPortsDegradeCleanly(t *testing.T) {
	const src = "---\ntitle: hidden\n---\n\n# Body\n\n[[Missing]] ![[Target]]\n"
	e := New(src, Options{HideFrontmatter: true})
	tt := ui.NewTester(func() {
		ui.Column().Style().Children(func() { e.View() })
	}, 800, 600)
	tt.Frame()
	tt.Frame()
	if e.BodyStart() == 0 {
		t.Fatal("default frontmatter scan did not hide frontmatter with zero ports")
	}
	if e.wikiTargetState("Missing") != ports.LinkTargetUnknown {
		t.Fatal("zero LinkResolver should leave targets unknown")
	}
	if obj := findEmbeddedNoteObject(e); obj != nil {
		t.Fatal("zero LinkResolver should leave embeds unrendered")
	}
	// The built-in file kind default still recognizes pictures and notes.
	if !e.isImagePath("photo.png") || !e.isMarkdownVaultItem("note.md") || e.isMarkdownVaultItem("photo.png") {
		t.Fatal("default file kinds misclassified paths")
	}
}
