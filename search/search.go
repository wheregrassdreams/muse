package search

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/wheregrassdreams/tarn/search/rank"
)

func (i *Index) search(ctx context.Context, query string, limit int, overlays ...Doc) ([]Hit, error) {
	if limit <= 0 || strings.TrimSpace(query) == "" {
		return nil, nil
	}
	if !utf8.ValidString(query) {
		return nil, errors.New("search: query is not valid UTF-8")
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	shadowed := make(map[string]struct{}, len(overlays))
	for _, d := range overlays {
		if err := validateDocument(d); err != nil {
			return nil, err
		}
		if _, duplicate := shadowed[d.ID]; duplicate {
			return nil, fmt.Errorf("search: duplicate overlay ID %q", d.ID)
		}
		shadowed[d.ID] = struct{}{}
	}
	disk, err := s.backend.search(query, limit+len(overlays))
	if err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(disk)+len(overlays))
	for _, d := range disk {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, replaced := shadowed[d.ID]; replaced {
			continue
		}
		hits = append(hits, hitFromStored(d, query))
	}
	for _, d := range overlays {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if score, ok := rank.ScoreOverlay(rank.OverlayInput{
			Query: query, Title: d.Title, Path: d.Path, Source: d.Source,
			Aliases: d.Metadata.Aliases, Tags: d.Metadata.Tags,
		}); ok {
			start, end := findFold(d.Source, query)
			hits = append(hits, Hit{ID: d.ID, Path: d.Path, Revision: d.Revision, Start: start, End: end, Score: score, Snippet: makeSnippet(d.Source, start, end)})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool {
		if hits[a].Score != hits[b].Score {
			return hits[a].Score > hits[b].Score
		}
		return hits[a].Path < hits[b].Path
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

func hitFromStored(d storedHit, query string) Hit {
	start, end := findFold(d.Source, query)
	return Hit{ID: d.ID, Path: d.Path, Revision: d.Revision, Start: start, End: end, Score: d.Score, Snippet: makeSnippet(d.Source, start, end)}
}

// findFold returns byte offsets in the original source while comparing Unicode
// simple-fold-equivalent rune windows.
func makeSnippet(source string, start, end int) string {
	if start < 0 || end < start || end > len(source) {
		start, end = 0, 0
	}
	left, right := start-72, end+112
	if left < 0 {
		left = 0
	}
	if right > len(source) {
		right = len(source)
	}
	for left > 0 && left < len(source) && !utf8.RuneStart(source[left]) {
		left--
	}
	for right < len(source) && !utf8.RuneStart(source[right]) {
		right++
	}
	text := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(source[left:right])
	text = strings.TrimSpace(text)
	if left > 0 {
		text = "…" + text
	}
	if right < len(source) {
		text += "…"
	}
	runes := []rune(text)
	if len(runes) > 160 {
		text = string(runes[:159]) + "…"
	}
	return text
}
