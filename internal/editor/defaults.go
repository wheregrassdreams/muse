package editor

import (
	"path/filepath"
	"sort"
	"strings"

	inlineblock "github.com/wheregrassdreams/tarn/editor/core/markdown/inline"
	"github.com/wheregrassdreams/tarn/editor/ports"
)

// defaultSourceFilter is the editor core's self-contained frontmatter scan.
// It mirrors the documented delimiter rules so a zero-port host still hides
// ordinary YAML frontmatter; the shell injects the canonical Tarn scanner.
type defaultSourceFilter struct{}

func (defaultSourceFilter) SpanOf(src string) ports.SourceSpan {
	open, ok := frontmatterOpeningLine(src)
	if !ok {
		return ports.SourceSpan{}
	}
	for off := open; off <= len(src); {
		end := frontmatterLineBreak(src, off)
		if frontmatterClosingDelimiter(src[off:end]) {
			body := end
			if end < len(src) {
				body = end + 1
			}
			return ports.SourceSpan{Start: 0, End: end, BodyStart: body, Has: true}
		}
		if end >= len(src) {
			break
		}
		off = end + 1
	}
	return ports.SourceSpan{}
}

func frontmatterOpeningLine(src string) (int, bool) {
	i := 0
	if strings.HasPrefix(src, "\ufeff") {
		i = len("\ufeff")
	}
	end := frontmatterLineBreak(src, i)
	if end >= len(src) {
		return 0, false
	}
	if strings.TrimRight(src[i:end], " \t\r") != "---" {
		return 0, false
	}
	return end + 1, true
}

func frontmatterLineBreak(src string, off int) int {
	if i := strings.IndexByte(src[off:], '\n'); i >= 0 {
		return off + i
	}
	return len(src)
}

func frontmatterClosingDelimiter(line string) bool {
	switch strings.TrimRight(line, " \t\r") {
	case "---", "...":
		return true
	}
	return false
}

// defaultFileKinds keeps the editor usable without a host file-kind port.
// Pictures use the engine's drawable list; Markdown checks the built-in note
// extensions; code language uses MyGo's syntax registry.
type defaultFileKinds struct{}

func (defaultFileKinds) IsImagePath(path string) bool { return inlineblock.IsImageName(path) }

func (defaultFileKinds) IsMarkdownDocumentPath(path string) bool {
	return isDefaultMarkdownExt(filepath.Ext(path))
}

func (defaultFileKinds) IsMarkdownPath(path string) bool {
	if path == "" || filepath.Ext(path) == "" {
		return true
	}
	return isDefaultMarkdownExt(filepath.Ext(path))
}

func (defaultFileKinds) CodeLanguageFor(path string) string { return CodeLanguageFor(path) }

func isDefaultMarkdownExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".md", ".markdown", ".mdx", ".mdown", ".mkd":
		return true
	}
	return false
}

// defaultWikiLinkText is the built-in link-text policy used when no
// WikiLinkProvider is installed: the stem when unambiguous, the full target
// on a collision. It matches the shell's vault/links policy.
func defaultWikiLinkText(target string, catalogue []string) string {
	stems := make(map[string]int, len(catalogue))
	for _, other := range catalogue {
		stems[defaultWikiStem(other)]++
	}
	if stems[defaultWikiStem(target)] > 1 {
		return target
	}
	return defaultWikiStem(target)
}

func defaultWikiLinkTexts(catalogue []string) map[string]string {
	stems := make(map[string]int, len(catalogue))
	for _, target := range catalogue {
		stems[defaultWikiStem(target)]++
	}
	texts := make(map[string]string, len(catalogue))
	for _, target := range catalogue {
		texts[target] = target
		if stems[defaultWikiStem(target)] == 1 {
			texts[target] = defaultWikiStem(target)
		}
	}
	return texts
}

func defaultWikiStem(target string) string {
	base := filepath.Base(filepath.FromSlash(target))
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".md") {
		return base[:len(base)-len(ext)]
	}
	return base
}

// defaultRankSuggestions is the degraded ranker: case-insensitive substring
// filtering in the host's order, with every score equal so the editor's
// stable tie sort keeps catalogue order. The shell injects quickopen's
// subsequence ranker.
func defaultRankSuggestions(query string, candidates []ports.SuggestionCandidate) []ports.RankedSuggestion {
	needle := strings.ToLower(strings.TrimSpace(query))
	out := make([]ports.RankedSuggestion, 0, len(candidates))
	for _, candidate := range candidates {
		if needle == "" || suggestionCandidateContains(candidate, needle) {
			out = append(out, ports.RankedSuggestion{Path: candidate.Path})
		}
	}
	return out
}

func suggestionCandidateContains(candidate ports.SuggestionCandidate, needle string) bool {
	if strings.Contains(strings.ToLower(candidate.PathText), needle) ||
		strings.Contains(strings.ToLower(candidate.Path), needle) ||
		strings.Contains(strings.ToLower(candidate.Title), needle) {
		return true
	}
	for _, alias := range candidate.Aliases {
		if strings.Contains(strings.ToLower(alias), needle) {
			return true
		}
	}
	return false
}

// sortRankedSuggestionsOrdersByOriginal keeps stable order for equal scores.
func sortRankedSuggestions(matches []ports.RankedSuggestion, order map[string]int) {
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score < matches[j].Score
		}
		return order[matches[i].Path] < order[matches[j].Path]
	})
}
