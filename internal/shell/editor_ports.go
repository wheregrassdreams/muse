// Shell-side implementations of the editor's optional domain ports. The
// editor core depends only on editor/ports; this file is where Tarn's
// concrete vault, quick-open, frontmatter and document-type capabilities are
// wired back in. It lives in the shell root like editor_text.go: the frozen
// shell tree has no separate editor adapter subpackage.

package shell

import (
	"strings"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/editor/ports"
	editorui "github.com/wheregrassdreams/tarn/internal/editor"
	"github.com/wheregrassdreams/tarn/search/quickopen"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

// SourceFilter implements ports.SourceFilter with Tarn's canonical
// document/frontmatter span scanner.
type SourceFilter struct{}

// SpanOf returns the canonical frontmatter span of src.
func (SourceFilter) SpanOf(src string) ports.SourceSpan {
	span := frontmatter.SpanOf(src)
	return ports.SourceSpan{Start: span.Start, End: span.End, BodyStart: span.BodyStart, Has: span.Has}
}

// FileKinds implements ports.FileKindResolver with Tarn's document type
// registry and the editor's MyGo syntax language lookup.
type FileKinds struct{}

// IsImagePath reports whether path is one the app treats as an image.
func (FileKinds) IsImagePath(path string) bool { return doctypes.IsImagePath(path) }

// IsMarkdownDocumentPath reports whether an existing path is a Markdown note.
func (FileKinds) IsMarkdownDocumentPath(path string) bool {
	return doctypes.IsMarkdownDocumentPath(path)
}

// IsMarkdownPath reports whether path uses the Markdown surface (including
// extensionless note names).
func (FileKinds) IsMarkdownPath(path string) bool { return doctypes.IsMarkdownPath(path) }

// CodeLanguageFor reports the syntax language a path opens with; empty means
// the rich Markdown surface.
func (FileKinds) CodeLanguageFor(path string) string { return editorui.CodeLanguageFor(path) }

// SuggestionRanker implements ports.SuggestionRanker with search/quickopen's
// subsequence ranking, preserving the editor's tie-break contract.
type SuggestionRanker struct{}

// Rank filters and orders candidates with quickopen.Rank.
func (SuggestionRanker) Rank(query string, candidates []ports.SuggestionCandidate) []ports.RankedSuggestion {
	items := make([]quickopen.Candidate, len(candidates))
	for i, candidate := range candidates {
		items[i] = quickopen.Candidate{
			Path: candidate.Path, PathText: candidate.PathText,
			Title: candidate.Title, Aliases: candidate.Aliases,
		}
	}
	matches := quickopen.Rank(query, items)
	out := make([]ports.RankedSuggestion, len(matches))
	for i, match := range matches {
		out[i] = ports.RankedSuggestion{Path: match.Path, Score: match.Score}
	}
	return out
}

// WikiLinkProvider implements ports.WikiLinkProvider. Suggestions delegate to
// the shell's vault catalog, while link text uses vault/links' disambiguation
// policy.
type WikiLinkProvider struct {
	SuggestionsFunc func(query string) []vaultlinks.Suggestion
}

// NewWikiLinkProvider adapts a vault suggestion callback to the public port.
func NewWikiLinkProvider(details func(query string) []vaultlinks.Suggestion) WikiLinkProvider {
	return WikiLinkProvider{SuggestionsFunc: details}
}

// Suggestions returns detached public suggestions for query.
func (p WikiLinkProvider) Suggestions(query string) []ports.WikiSuggestion {
	if p.SuggestionsFunc == nil {
		return nil
	}
	items := p.SuggestionsFunc(query)
	out := make([]ports.WikiSuggestion, 0, len(items))
	for _, item := range items {
		target := strings.TrimSpace(item.Target)
		if target == "" {
			continue
		}
		out = append(out, ports.WikiSuggestion{
			Target: target, Title: item.Title, Aliases: append([]string(nil), item.Aliases...),
		})
	}
	return out
}

// LinkText returns the disambiguated write form of target in catalogue.
func (WikiLinkProvider) LinkText(target string, catalogue []string) string {
	return vaultlinks.LinkText(target, catalogue)
}

// LinkTexts folds LinkText over catalogue in one pass.
func (WikiLinkProvider) LinkTexts(catalogue []string) map[string]string {
	return vaultlinks.LinkTexts(catalogue)
}

// LinkResolver implements ports.LinkResolver by delegating target state and
// embedded note resolution to the shell's vault navigation callbacks.
type LinkResolver struct {
	TargetStateFunc  func(currentPath, target string) ports.LinkTargetState
	ResolveEmbedFunc func(currentPath, target string) (path, source string, ok bool)
}

// TargetState reports the current index status of a wiki target.
func (r LinkResolver) TargetState(currentPath, target string) ports.LinkTargetState {
	if r.TargetStateFunc == nil {
		return ports.LinkTargetUnknown
	}
	return r.TargetStateFunc(currentPath, target)
}

// ResolveEmbed loads a target note using currentPath as context.
func (r LinkResolver) ResolveEmbed(currentPath, target string) (path, source string, ok bool) {
	if r.ResolveEmbedFunc == nil {
		return "", "", false
	}
	return r.ResolveEmbedFunc(currentPath, target)
}
