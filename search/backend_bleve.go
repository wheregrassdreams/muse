//go:build !tantivy

package search

import (
	"github.com/wheregrassdreams/tarn/document"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/custom"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/keyword"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/standard"
	"github.com/blevesearch/bleve/v2/analysis/lang/en"
	"github.com/blevesearch/bleve/v2/analysis/token/edgengram"
	"github.com/blevesearch/bleve/v2/analysis/token/lowercase"
	"github.com/blevesearch/bleve/v2/analysis/token/ngram"
	"github.com/blevesearch/bleve/v2/analysis/tokenizer/unicode"
	"github.com/blevesearch/bleve/v2/analysis/tokenizer/whitespace"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/blevesearch/bleve/v2/search/query"
)

// bleveBackend is the pure-Go fallback engine. It is the backend of the default
// build, so Muse cross-compiles to any GOOS with CGO_ENABLED=0. It is kept at
// behavioural parity with the Tantivy backend, not at score or performance
// parity: the Rust engine remains the priority implementation.
//
// The schema version is part of the directory name, so changing the mapping
// quarantines and rebuilds instead of opening an index whose fields no longer
// match.
const (
	bleveSchemaVersion = "v1"
	bleveMetaFile      = "index_meta.json"

	bleveEdgeFilter = "muse_edge_filter"
	bleveHanFilter  = "muse_han_filter"
	bleveEdgeAna    = "muse_edge"
	bleveHanAna     = "muse_han"
)

var errIncompatibleBleveIndex = errors.New("search: incompatible bleve index")

type bleveBackend struct {
	index bleve.Index
}

func newBackend() backend { return &bleveBackend{} }

func (b *bleveBackend) name() string { return "bleve-" + bleveSchemaVersion }

func (b *bleveBackend) open(dir string) error {
	indexMapping, err := bleveIndexMapping()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(filepath.Join(dir, bleveMetaFile)); statErr == nil {
		index, openErr := bleve.Open(dir)
		if openErr != nil {
			return fmt.Errorf("%w: %v", errIncompatibleBleveIndex, openErr)
		}
		b.index = index
		return nil
	}
	index, newErr := bleve.New(dir, indexMapping)
	if newErr != nil {
		return fmt.Errorf("search: create bleve index: %w", newErr)
	}
	b.index = index
	return nil
}

func (b *bleveBackend) apply(docs []Doc, deleteIDs []string) error {
	if len(docs) == 0 && len(deleteIDs) == 0 {
		return nil
	}
	batch := b.index.NewBatch()
	for _, id := range deleteIDs {
		batch.Delete(id)
	}
	for _, input := range docs {
		d := input // shallow copy; Source and metadata strings remain caller-owned.
		if d.Revision == "" {
			d.Revision = sourceDigest(d.Source)
		}
		if err := batch.Index(d.ID, bleveDocument(d)); err != nil {
			return fmt.Errorf("search: index document %q: %w", d.ID, err)
		}
	}
	if err := b.index.Batch(batch); err != nil {
		return fmt.Errorf("search: apply bleve batch: %w", err)
	}
	return nil
}

func (b *bleveBackend) reload() error { return nil }

func (b *bleveBackend) search(text string, limit int) ([]storedHit, error) {
	request := bleve.NewSearchRequestOptions(bleveTextQuery(text), limit, 0, false)
	request.Fields = storedFields()
	result, err := b.index.Search(request)
	if err != nil {
		return nil, fmt.Errorf("search: execute bleve query: %w", err)
	}
	return bleveHits(result), nil
}

func (b *bleveBackend) fetch(ids []string) ([]storedHit, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	disjunction := bleve.NewDisjunctionQuery()
	for _, id := range ids {
		term := bleve.NewTermQuery(id)
		term.SetField(fieldID)
		disjunction.AddQuery(term)
	}
	request := bleve.NewSearchRequestOptions(disjunction, len(ids), 0, false)
	request.Fields = storedFields()
	result, err := b.index.Search(request)
	if err != nil {
		return nil, fmt.Errorf("search: read stored snapshots: %w", err)
	}
	return bleveHits(result), nil
}

func (b *bleveBackend) close() error { return b.index.Close() }

func (b *bleveBackend) recoverable(err error) bool {
	return errors.Is(err, errIncompatibleBleveIndex)
}

func storedFields() []string {
	return []string{fieldID, fieldPath, fieldRevision, fieldSource}
}

func bleveHits(result *bleve.SearchResult) []storedHit {
	hits := make([]storedHit, 0, len(result.Hits))
	for _, hit := range result.Hits {
		hits = append(hits, storedHit{
			ID:       hit.ID,
			Path:     bleveString(hit.Fields, fieldPath),
			Revision: document.Revision(bleveString(hit.Fields, fieldRevision)),
			Source:   bleveString(hit.Fields, fieldSource),
			Score:    safeScore(hit.Score),
		})
	}
	return hits
}

func bleveString(fields map[string]interface{}, name string) string {
	switch value := fields[name].(type) {
	case string:
		return value
	case nil:
		return ""
	default:
		return fmt.Sprint(value)
	}
}

// bleveTextQuery mirrors the Tantivy field weights: title beats path beats
// metadata beats body, and Han text is also searched through its 1..2 rune
// ngrams so a single character is recallable.
func bleveTextQuery(text string) *query.DisjunctionQuery {
	disjunction := bleve.NewDisjunctionQuery()
	// Terms must all match, as Tantivy's PhrasePrefix/EveryTerm queries require.
	add := func(field, value string, boost float64) {
		match := bleve.NewMatchQuery(value)
		match.SetField(field)
		match.SetBoost(boost)
		match.Operator = query.MatchQueryOperatorAnd
		disjunction.AddQuery(match)
	}
	add(fieldTitleEN, text, 14)
	add(fieldTitleEdge, text, 10)
	add(fieldPathEN, text, 10)
	add(fieldPathEdge, text, 8)
	add(fieldBodyEN, text, 1)
	add(fieldMetaEN, text, 4)
	if han := hanOnly(text); han != "" {
		add(fieldTitleHanNG, han, 8)
		add(fieldPathHanNG, han, 6)
		add(fieldBodyHanNG, han, 0.75)
		add(fieldMetaHanNG, han, 3)
	}
	return disjunction
}

func bleveDocument(d Doc) map[string]interface{} {
	metaValues := append(append([]string(nil), d.Metadata.Aliases...), d.Metadata.Tags...)
	metaValues = append(metaValues, string(d.Metadata.Type), d.Metadata.CreatedAt, d.Metadata.UpdatedAt)
	meta := strings.Join(metaValues, "\n")
	return map[string]interface{}{
		fieldID:         d.ID,
		fieldPath:       d.Path,
		fieldRevision:   d.Revision,
		fieldSource:     d.Source,
		fieldPathEN:     d.Path,
		fieldPathEdge:   d.Path,
		fieldPathHanNG:  hanOnly(d.Path),
		fieldTitleEN:    d.Title,
		fieldTitleEdge:  d.Title,
		fieldTitleHanNG: hanOnly(d.Title),
		fieldBodyEN:     d.Source,
		fieldBodyHanNG:  hanOnly(d.Source),
		fieldMetaEN:     meta,
		fieldMetaHanNG:  hanOnly(meta),
	}
}

func bleveIndexMapping() (mapping.IndexMapping, error) {
	indexMapping := mapping.NewIndexMapping()
	indexMapping.DefaultAnalyzer = standard.Name
	indexMapping.IndexDynamic = false
	indexMapping.StoreDynamic = false
	if err := indexMapping.AddCustomTokenFilter(bleveEdgeFilter, map[string]interface{}{
		"type": edgengram.Name,
		"min":  float64(1),
		"max":  float64(32),
	}); err != nil {
		return nil, fmt.Errorf("search: add bleve edge filter: %w", err)
	}
	if err := indexMapping.AddCustomTokenFilter(bleveHanFilter, map[string]interface{}{
		"type": ngram.Name,
		"min":  float64(1),
		"max":  float64(ngramMax),
	}); err != nil {
		return nil, fmt.Errorf("search: add bleve ngram filter: %w", err)
	}
	for name, config := range map[string]map[string]interface{}{
		bleveEdgeAna: {
			"type":          custom.Name,
			"tokenizer":     unicode.Name,
			"token_filters": []string{lowercase.Name, bleveEdgeFilter},
		},
		bleveHanAna: {
			"type":          custom.Name,
			"tokenizer":     whitespace.Name,
			"token_filters": []string{bleveHanFilter},
		},
	} {
		if err := indexMapping.AddCustomAnalyzer(name, config); err != nil {
			return nil, fmt.Errorf("search: add bleve analyzer %q: %w", name, err)
		}
	}
	document := mapping.NewDocumentMapping()
	addField := func(name, analyzer string, store bool) error {
		field := &mapping.FieldMapping{
			Type:     "text",
			Analyzer: analyzer,
			Store:    store,
			Index:    true,
		}
		document.AddFieldMappingsAt(name, field)
		return nil
	}
	addStored := func(name string) {
		document.AddFieldMappingsAt(name, &mapping.FieldMapping{
			Type:  "text",
			Store: true,
			Index: false,
		})
	}
	addStored(fieldPath)
	addStored(fieldRevision)
	addStored(fieldSource)
	for _, field := range []struct {
		name     string
		analyzer string
	}{
		{fieldID, keyword.Name},
		{fieldPathEN, en.AnalyzerName},
		{fieldPathEdge, bleveEdgeAna},
		{fieldPathHanNG, bleveHanAna},
		{fieldTitleEN, en.AnalyzerName},
		{fieldTitleEdge, bleveEdgeAna},
		{fieldTitleHanNG, bleveHanAna},
		{fieldBodyEN, en.AnalyzerName},
		{fieldBodyHanNG, bleveHanAna},
		{fieldMetaEN, en.AnalyzerName},
		{fieldMetaHanNG, bleveHanAna},
	} {
		if err := addField(field.name, field.analyzer, false); err != nil {
			return nil, err
		}
	}
	indexMapping.DefaultMapping = document
	indexMapping.AddDocumentMapping("_default", document)
	if err := indexMapping.Validate(); err != nil {
		return nil, fmt.Errorf("search: validate bleve mapping: %w", err)
	}
	return indexMapping, nil
}
