package noteeditor

import (
	"reflect"
	"testing"

	"github.com/wheregrassdreams/tarn/editor/ports"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

func TestSourceFilterMatchesCanonicalSpan(t *testing.T) {
	span := (SourceFilter{}).SpanOf("---\ntitle: x\n---\nBody\n")
	if !span.Has || span.Start != 0 || span.BodyStart <= span.End || span.End == 0 {
		t.Fatalf("span = %+v", span)
	}
	if got := span.Mask("---\ntitle: x\n---\nBody\n"); got[:3] != "   " || got[len(got)-5:] != "Body\n" {
		t.Fatalf("masked source = %q", got)
	}
	if got := (SourceFilter{}).SpanOf("not frontmatter"); got.Has {
		t.Fatalf("unexpected span = %+v", got)
	}
}

func TestFileKindsUseDocumentTypesAndCodeLanguage(t *testing.T) {
	f := FileKinds{}
	if !f.IsImagePath("assets/photo.png") || f.IsImagePath("notes.md") {
		t.Fatal("image classification mismatch")
	}
	if !f.IsMarkdownDocumentPath("notes.md") || f.IsMarkdownDocumentPath("main.go") || f.IsMarkdownDocumentPath("README") {
		t.Fatal("Markdown document classification mismatch")
	}
	if !f.IsMarkdownPath("") || !f.IsMarkdownPath("README") || f.IsMarkdownPath("main.go") {
		t.Fatal("Markdown path classification mismatch")
	}
	if f.CodeLanguageFor("main.go") == "" || f.CodeLanguageFor("a.md") != "" {
		t.Fatalf("code language = %q/%q", f.CodeLanguageFor("main.go"), f.CodeLanguageFor("a.md"))
	}
}

func TestSuggestionRankerRanksLikeQuickOpen(t *testing.T) {
	ranked := (SuggestionRanker{}).Rank("ov", []ports.SuggestionCandidate{
		{Path: "Projects/Atlas/Overview", PathText: "Projects/Atlas/Overview", Title: "Overview"},
		{Path: "Other/Beacon", PathText: "Other/Beacon", Title: "Beacon"},
	})
	if len(ranked) != 1 || ranked[0].Path != "Projects/Atlas/Overview" {
		t.Fatalf("ranked = %+v", ranked)
	}
	ordered := (SuggestionRanker{}).Rank("", []ports.SuggestionCandidate{
		{Path: "B", PathText: "B"},
		{Path: "A", PathText: "A"},
	})
	if len(ordered) != 2 || ordered[0].Path != "A" {
		t.Fatalf("empty query order = %+v, want quickopen alphabetical order", ordered)
	}
}

func TestWikiLinkProviderUsesVaultPolicies(t *testing.T) {
	provider := NewWikiLinkProvider(func(query string) []vaultlinks.Suggestion {
		return []vaultlinks.Suggestion{
			{Target: "A/Note", Title: "Note", Aliases: []string{"alias"}},
			{Target: "B/Note", Title: "Other"},
			{Target: "  ", Title: "empty"},
		}
	})
	suggestions := provider.Suggestions("")
	if len(suggestions) != 2 || suggestions[0].Target != "A/Note" || suggestions[0].Aliases[0] != "alias" {
		t.Fatalf("suggestions = %+v", suggestions)
	}
	if got := provider.LinkText("A/Note", []string{"A/Note", "B/Note"}); got != "A/Note" {
		t.Fatalf("colliding LinkText = %q, want full target", got)
	}
	if got := provider.LinkText("A/Note", []string{"A/Note"}); got != "Note" {
		t.Fatalf("unambiguous LinkText = %q, want stem", got)
	}
	texts := provider.LinkTexts([]string{"A/Note", "Unique"})
	if !reflect.DeepEqual(texts, map[string]string{"A/Note": "Note", "Unique": "Unique"}) {
		t.Fatalf("LinkTexts = %+v", texts)
	}
}

func TestLinkResolverDelegatesCallbacks(t *testing.T) {
	var gotCurrent, gotTarget string
	resolver := LinkResolver{
		TargetStateFunc: func(currentPath, target string) ports.LinkTargetState {
			gotCurrent, gotTarget = currentPath, target
			return ports.LinkTargetValid
		},
		ResolveEmbedFunc: func(currentPath, target string) (string, string, bool) {
			return currentPath + "/" + target, "source", true
		},
	}
	if got := resolver.TargetState("/vault/Note.md", "Target"); got != ports.LinkTargetValid {
		t.Fatalf("state = %v", got)
	}
	if gotCurrent != "/vault/Note.md" || gotTarget != "Target" {
		t.Fatalf("callback args = %q/%q", gotCurrent, gotTarget)
	}
	path, source, ok := resolver.ResolveEmbed("/vault/Note.md", "Target")
	if !ok || path != "/vault/Note.md/Target" || source != "source" {
		t.Fatalf("embed = %q/%q/%v", path, source, ok)
	}
	if (LinkResolver{}).TargetState("", "") != ports.LinkTargetUnknown {
		t.Fatal("zero resolver target state should be unknown")
	}
	if _, _, ok := (LinkResolver{}).ResolveEmbed("", ""); ok {
		t.Fatal("zero resolver should not resolve embeds")
	}
}
