package search

import (
	"github.com/wheregrassdreams/tarn/document"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/search/fields"
	"github.com/wheregrassdreams/tarn/search/plan"
	"github.com/wheregrassdreams/tarn/search/query"
	"github.com/wheregrassdreams/tarn/search/rank"
)

type queryCandidate struct {
	ID, Path, Title string
	Revision document.Revision
	Metadata                  types.Metadata
	Score                     float64
	Source                    string
	Volatile                  bool
}

// SearchQuery parses and compiles the typed query language before searching.
// Plain text expressions retain Search's established literal-query behavior.
// Structured filters are applied to the persisted metadata projection, then
// only the final page of source text is loaded for snippets.
func (i *Index) SearchQuery(ctx context.Context, expression string, limit int, options QueryOptions, overlays ...Doc) ([]Hit, error) {
	if limit <= 0 || strings.TrimSpace(expression) == "" {
		return nil, nil
	}
	if !utf8.ValidString(expression) {
		return nil, errors.New("search: query is not valid UTF-8")
	}
	ast, parseErr := query.Parse(expression)
	if parseErr != nil {
		// Preserve the existing literal search contract for arbitrary punctuation
		// and query-language-looking text. A malformed filter remains an error.
		if looksLikeFilter(expression) {
			return nil, parseErr
		}
		return i.search(ctx, expression, limit, overlays...)
	}
	if len(ast.Filters) == 0 {
		return i.search(ctx, expression, limit, overlays...)
	}
	fieldRegistry := options.Fields
	if fieldRegistry == nil {
		fieldRegistry = fields.NewDefaults()
	}
	compiled, err := plan.Compile(ast, fieldRegistry)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := i.getState()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, errors.New("search: index is closed")
	}
	if s.poisoned {
		return nil, errors.New("search: index transaction is incomplete; close and reopen to rebuild")
	}
	overlayByID := make(map[string]Doc, len(overlays))
	for _, d := range overlays {
		if err := validateDocument(d); err != nil {
			return nil, err
		}
		if _, exists := overlayByID[d.ID]; exists {
			return nil, fmt.Errorf("search: duplicate overlay ID %q", d.ID)
		}
		overlayByID[d.ID] = d
	}
	candidates := make([]queryCandidate, 0, min(len(s.manifest.Docs), 2048)+len(overlays))
	if compiled.Text != "" {
		nativeCandidates, readErr := s.backend.search(compiled.Text, len(s.manifest.Docs))
		if readErr != nil {
			return nil, readErr
		}
		for _, hit := range nativeCandidates {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if _, shadowed := overlayByID[hit.ID]; shadowed {
				continue
			}
			record, ok := s.manifest.Docs[hit.ID]
			if !ok {
				continue
			}
			revision := hit.Revision
			if revision == "" {
				revision = document.Revision(record.Revision)
			}
			candidates = append(candidates, queryCandidate{
				ID: hit.ID, Path: record.Path, Title: record.Title,
				Revision: revision, Metadata: record.Metadata, Score: hit.Score,
			})
		}
	} else {
		for id, record := range s.manifest.Docs {
			if _, shadowed := overlayByID[id]; !shadowed {
				candidates = append(candidates, queryCandidate{ID: id, Path: record.Path, Title: record.Title, Revision: document.Revision(record.Revision), Metadata: record.Metadata})
			}
		}
	}
	for _, d := range overlays {
		score := 0.0
		if compiled.Text != "" {
			var ok bool
			score, ok = rank.ScoreOverlay(rank.OverlayInput{
				Query: compiled.Text, Title: d.Title, Path: d.Path, Source: d.Source,
				Aliases: d.Metadata.Aliases, Tags: d.Metadata.Tags,
			})
			if !ok {
				continue
			}
		}
		candidates = append(candidates, queryCandidate{ID: d.ID, Path: d.Path, Title: d.Title, Revision: d.Revision, Metadata: d.Metadata, Source: d.Source, Score: score, Volatile: true})
	}
	filtered := candidates[:0]
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		matched, err := compiled.Match(candidate.Metadata)
		if err != nil {
			return nil, err
		}
		if !matched {
			continue
		}
		if options.Rankers != nil {
			candidate.Score += options.Rankers.Score(rank.Context{Query: compiled.Text, ID: candidate.ID, Path: candidate.Path, Title: candidate.Title, Metadata: candidate.Metadata})
		}
		candidate.Score = safeScore(candidate.Score)
		filtered = append(filtered, candidate)
	}
	sort.SliceStable(filtered, func(a, b int) bool {
		if filtered[a].Score != filtered[b].Score {
			return filtered[a].Score > filtered[b].Score
		}
		if filtered[a].Path != filtered[b].Path {
			return filtered[a].Path < filtered[b].Path
		}
		return filtered[a].ID < filtered[b].ID
	})
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	if err := hydrateCandidateSources(ctx, s.backend, filtered); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(filtered))
	for _, candidate := range filtered {
		start, end := 0, 0
		snippet := makeSnippet(candidate.Source, 0, 0)
		if compiled.Text != "" {
			start, end = findFold(candidate.Source, compiled.Text)
			snippet = makeSnippet(candidate.Source, start, end)
		}
		hits = append(hits, Hit{ID: candidate.ID, Path: candidate.Path, Revision: candidate.Revision, Start: start, End: end, Score: candidate.Score, Snippet: snippet})
	}
	return hits, nil
}

func looksLikeFilter(expression string) bool {
	for _, field := range []string{"tag:", "tag=", "type:", "type=", "created<", "created>", "updated<", "updated>"} {
		if strings.Contains(strings.ToLower(expression), field) {
			return true
		}
	}
	return false
}

func hydrateCandidateSources(ctx context.Context, termBackend backend, candidates []queryCandidate) error {
	for at := 0; at < len(candidates); at += literalBatchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		batch := candidates[at:min(at+literalBatchSize, len(candidates))]
		ids := make([]string, 0, len(batch))
		for _, candidate := range batch {
			ids = append(ids, candidate.ID)
		}
		stored, readErr := termBackend.fetch(ids)
		if readErr != nil {
			return readErr
		}
		byID := make(map[string]storedHit, len(stored))
		for _, doc := range stored {
			byID[doc.ID] = doc
		}
		for n := range batch {
			if batch[n].Volatile {
				continue
			}
			doc, ok := byID[batch[n].ID]
			if !ok {
				return fmt.Errorf("search: missing source for candidate %q", batch[n].ID)
			}
			batch[n].Source = doc.Source
			if batch[n].Revision == "" {
				batch[n].Revision = doc.Revision
			}
		}
	}
	return nil
}
