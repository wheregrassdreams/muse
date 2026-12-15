// Package ports defines the editor's optional domain extension contracts.
//
// The types here are self-contained: they use only the standard library and
// host-independent values, never Tarn internal or domain packages. A host
// embeds the editor without any of them; each nil port degrades to a safe
// default (frontmatter and file kinds keep conservative built-ins, wiki
// completion and embedding stay unavailable, and candidates stay in the
// host's order).
package ports

import "strings"

// SourceSpan describes the YAML frontmatter range of a note.
//
// A span is [Start, End) with BodyStart at the first byte of the body. The
// zero value means the source has no frontmatter, so the whole source is
// body. Has distinguishes an empty frontmatter pair from no frontmatter.
type SourceSpan struct {
	Start     int
	End       int
	BodyStart int
	Has       bool
}

// Mask returns src with every byte of [Start, End) replaced by a space,
// keeping line breaks and every byte offset intact. It is how a source filter
// hides frontmatter from painting and search without shifting offsets.
func (s SourceSpan) Mask(src string) string {
	if !s.Has || s.End <= s.Start {
		return src
	}
	end := min(s.End, len(src))
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < end; i++ {
		switch src[i] {
		case '\n', '\r':
			b.WriteByte(src[i])
		default:
			b.WriteByte(' ')
		}
	}
	b.WriteString(src[end:])
	return b.String()
}

// SourceFilter finds and masks a note's frontmatter. A nil filter falls back
// to the editor's built-in delimiter scan; the shell supplies an adapter over
// Tarn's canonical document/frontmatter scanner.
type SourceFilter interface {
	SpanOf(src string) SourceSpan
}

// WikiSuggestion is one wiki-link completion candidate.
type WikiSuggestion struct {
	// Target is the stable vault-relative target inserted into the source.
	Target string
	// Title is the optional display title.
	Title string
	// Aliases are extra searchable names for the same target.
	Aliases []string
}

// LinkTargetState reports whether a wiki target resolves in the current
// context. Unknown means no resolver supplied a result yet.
type LinkTargetState uint8

const (
	LinkTargetUnknown LinkTargetState = iota
	LinkTargetValid
	LinkTargetInvalid
)

// WikiLinkProvider supplies wiki-link completion candidates and the policy
// that chooses the text a link writes for a target (the short stem when it is
// unambiguous, the full target otherwise).
type WikiLinkProvider interface {
	Suggestions(query string) []WikiSuggestion
	LinkText(target string, catalogue []string) string
	LinkTexts(catalogue []string) map[string]string
}

// LinkResolver resolves wiki-link targets and embedded note content. A nil
// resolver leaves links unknown and embeds unrendered.
type LinkResolver interface {
	TargetState(currentPath, target string) LinkTargetState
	ResolveEmbed(currentPath, target string) (path, source string, ok bool)
}

// SuggestionCandidate is the catalogue input to a SuggestionRanker.
type SuggestionCandidate struct {
	Path, PathText, Title string
	Aliases               []string
}

// RankedSuggestion is one ranked candidate. Score orders results ascending,
// matching the editor's existing quick-open ranking.
type RankedSuggestion struct {
	Path  string
	Score int
}

// SuggestionRanker filters and orders suggestion candidates. A nil ranker
// keeps candidates whose target, title or alias contains the query, in the
// host's original order.
type SuggestionRanker interface {
	Rank(query string, candidates []SuggestionCandidate) []RankedSuggestion
}

// FileKindResolver classifies paths for editor presentation: whether a path
// is a picture, whether it is a Markdown document (with or without treating
// extensionless paths as notes), and which code language a non-Markdown file
// opens as. A nil resolver uses the editor's conservative built-ins.
type FileKindResolver interface {
	IsImagePath(path string) bool
	IsMarkdownDocumentPath(path string) bool
	IsMarkdownPath(path string) bool
	CodeLanguageFor(path string) string
}
