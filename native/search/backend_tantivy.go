//go:build tantivy

package search

import (
	"encoding/json"
	"fmt"
	"strings"

	tantivy "github.com/anyproto/tantivy-go"
)

// tantivyBackend is the cgo/Rust engine. It is built only with `-tags
// tantivy`; the default build uses the pure-Go bleve fallback.
type tantivyBackend struct {
	engine *tantivy.TantivyContext
}

func newBackend() backend { return &tantivyBackend{} }

func (b *tantivyBackend) name() string { return "tantivy" }

func (b *tantivyBackend) open(dir string) error {
	engine, err := openTantivyEngine(dir)
	if err != nil {
		return err
	}
	b.engine = engine
	return nil
}

func (b *tantivyBackend) apply(docs []Document, deleteIDs []string) error {
	native := make([]*tantivy.Document, 0, len(docs))
	ids := make([]string, 0, len(docs)+len(deleteIDs))
	ids = append(ids, deleteIDs...)
	for _, input := range docs {
		d := input // shallow copy; Source and metadata strings remain caller-owned.
		if d.Revision == "" {
			d.Revision = sourceDigest(d.Source)
		}
		doc, err := makeNativeDocument(b.engine, d)
		if err != nil {
			for _, pending := range native {
				pending.Free()
			}
			return err
		}
		native = append(native, doc)
		ids = append(ids, d.ID)
	}
	if _, err := b.engine.BatchAddAndDeleteDocumentsWithOpstamp(native, fieldID, ids); err != nil {
		return fmt.Errorf("search: apply Tantivy batch: %w", err)
	}
	return nil
}

func (b *tantivyBackend) reload() error {
	if err := b.engine.ReloadReader(); err != nil {
		return fmt.Errorf("search: reload committed index: %w", err)
	}
	return nil
}

func (b *tantivyBackend) search(text string, limit int) ([]storedHit, error) {
	result, err := b.engine.SearchJson(tantivy.NewSearchContextBuilder().
		SetQueryFromJson(ptrQuery(buildTextQuery(text))).
		SetDocsLimit(uintptr(limit)).Build())
	if err != nil {
		return nil, fmt.Errorf("search: execute Tantivy query: %w", err)
	}
	defer result.Free()
	return readSearchHits(result, b.engine)
}

func (b *tantivyBackend) fetch(ids []string) ([]storedHit, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	qb := tantivy.NewQueryBuilder()
	terms := qb.NestedBuilder()
	for _, id := range ids {
		terms.Query(tantivy.Should, fieldID, id, tantivy.TermQuery, 1)
	}
	qb.BooleanQuery(tantivy.Must, terms, 1)
	result, err := b.engine.SearchJson(tantivy.NewSearchContextBuilder().
		SetQueryFromJson(ptrQuery(qb.Build())).
		SetDocsLimit(uintptr(len(ids))).Build())
	if err != nil {
		return nil, fmt.Errorf("search: read stored snapshots: %w", err)
	}
	defer result.Free()
	return readSearchHits(result, b.engine)
}

func (b *tantivyBackend) close() error { return b.engine.Close() }

func (b *tantivyBackend) recoverable(err error) bool { return isRecoverableOpenError(err) }

func isRecoverableOpenError(err error) bool {
	s := strings.ToLower(err.Error())
	for _, marker := range []string{"schema does not match", "version mismatch", "incompatible version", "corrupt index", "failed to deserialize", "invalid meta.json"} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

func openTantivyEngine(dir string) (*tantivy.TantivyContext, error) {
	builder, err := tantivy.NewSchemaBuilder()
	if err != nil {
		return nil, fmt.Errorf("create schema builder: %w", err)
	}
	add := func(name string, stored, isText, fast bool, option int, tokenizer string) error {
		return builder.AddTextField(name, stored, isText, fast, option, tokenizer)
	}
	for _, field := range []struct {
		name               string
		stored, text, fast bool
		option             int
		tokenizer          string
	}{
		{fieldID, true, false, true, tantivy.IndexRecordOptionBasic, tantivy.TokenizerRaw},
		{fieldPath, true, false, true, tantivy.IndexRecordOptionBasic, tantivy.TokenizerRaw},
		{fieldPathEN, false, true, false, tantivy.IndexRecordOptionWithFreqsAndPositions, tantivy.TokenizerSimple},
		{fieldPathEdge, false, true, false, tantivy.IndexRecordOptionWithFreqs, tantivy.TokenizerEdgeNgram},
		{fieldPathHanNG, false, true, false, tantivy.IndexRecordOptionWithFreqs, tantivy.TokenizerNgram},
		{fieldRevision, true, false, true, tantivy.IndexRecordOptionBasic, tantivy.TokenizerRaw},
		{fieldSource, true, false, false, tantivy.IndexRecordOptionBasic, tantivy.TokenizerRaw},
		{fieldTitleEN, false, true, false, tantivy.IndexRecordOptionWithFreqsAndPositions, tantivy.TokenizerSimple},
		{fieldTitleEdge, false, true, false, tantivy.IndexRecordOptionWithFreqs, tantivy.TokenizerEdgeNgram},
		{fieldTitleHanNG, false, true, false, tantivy.IndexRecordOptionWithFreqs, tantivy.TokenizerNgram},
		{fieldBodyEN, false, true, false, tantivy.IndexRecordOptionWithFreqsAndPositions, tantivy.TokenizerSimple},
		{fieldBodyHanNG, false, true, false, tantivy.IndexRecordOptionWithFreqs, tantivy.TokenizerNgram},
		{fieldMetaEN, false, true, false, tantivy.IndexRecordOptionWithFreqsAndPositions, tantivy.TokenizerSimple},
		{fieldMetaHanNG, false, true, false, tantivy.IndexRecordOptionWithFreqs, tantivy.TokenizerNgram},
	} {
		if err := add(field.name, field.stored, field.text, field.fast, field.option, field.tokenizer); err != nil {
			return nil, fmt.Errorf("add schema field %q: %w", field.name, err)
		}
	}
	schema, err := builder.BuildSchema()
	if err != nil {
		return nil, fmt.Errorf("build schema: %w", err)
	}
	engine, err := tantivy.NewTantivyContextWithSchema(dir, schema)
	if err != nil {
		return nil, err
	}
	registrations := []struct {
		name string
		run  func() error
	}{
		{tantivy.TokenizerSimple, func() error { return engine.RegisterTextAnalyzerSimple(tantivy.TokenizerSimple, 100, tantivy.English) }},
		{tantivy.TokenizerNgram, func() error { return engine.RegisterTextAnalyzerNgram(tantivy.TokenizerNgram, 1, ngramMax, false) }},
		{tantivy.TokenizerRaw, func() error { return engine.RegisterTextAnalyzerRaw(tantivy.TokenizerRaw) }},
		{tantivy.TokenizerEdgeNgram, func() error { return engine.RegisterTextAnalyzerEdgeNgram(tantivy.TokenizerEdgeNgram, 1, 32, 256) }},
	}
	for _, registration := range registrations {
		if err := registration.run(); err != nil {
			_ = engine.Close()
			return nil, fmt.Errorf("register %s tokenizer: %w", registration.name, err)
		}
	}
	return engine, nil
}

func makeNativeDocument(engine *tantivy.TantivyContext, d Document) (*tantivy.Document, error) {
	doc := tantivy.NewDocument()
	add := func(field, value string) error { return doc.AddField(value, engine, field) }
	for _, f := range []struct{ field, value string }{
		{fieldID, d.ID}, {fieldPath, d.Path}, {fieldPathEN, d.Path}, {fieldPathEdge, d.Path}, {fieldPathHanNG, hanOnly(d.Path)}, {fieldRevision, d.Revision}, {fieldSource, d.Source},
		{fieldTitleEN, d.Title}, {fieldTitleEdge, d.Title},
		{fieldBodyEN, d.Source},
		{fieldTitleHanNG, hanOnly(d.Title)}, {fieldBodyHanNG, hanOnly(d.Source)},
	} {
		if err := add(f.field, f.value); err != nil {
			doc.Free()
			return nil, fmt.Errorf("search: index %s for %q: %w", f.field, d.ID, err)
		}
	}
	metaValues := append(append([]string(nil), d.Metadata.Aliases...), d.Metadata.Tags...)
	metaValues = append(metaValues, string(d.Metadata.Type), d.Metadata.CreatedAt, d.Metadata.UpdatedAt)
	meta := strings.Join(metaValues, "\n")
	for _, f := range []struct{ field, value string }{{fieldMetaEN, meta}, {fieldMetaHanNG, hanOnly(meta)}} {
		if err := add(f.field, f.value); err != nil {
			doc.Free()
			return nil, fmt.Errorf("search: index %s metadata for %q: %w", f.field, d.ID, err)
		}
	}
	return doc, nil
}

func buildTextQuery(query string) tantivy.FinalQuery {
	qb := tantivy.NewQueryBuilder()
	terms := qb.NestedBuilder().
		Query(tantivy.Should, fieldTitleEN, query, tantivy.PhrasePrefixQuery, 14.0).
		Query(tantivy.Should, fieldTitleEdge, query, tantivy.EveryTermQuery, 10.0).
		Query(tantivy.Should, fieldPathEN, query, tantivy.PhrasePrefixQuery, 10.0).
		Query(tantivy.Should, fieldPathEdge, query, tantivy.EveryTermQuery, 8.0).
		Query(tantivy.Should, fieldBodyEN, query, tantivy.PhrasePrefixQuery, 1.0).
		Query(tantivy.Should, fieldMetaEN, query, tantivy.PhrasePrefixQuery, 4.0)
	if hanQuery := hanOnly(query); hanQuery != "" {
		terms.Query(tantivy.Should, fieldTitleHanNG, hanQuery, tantivy.EveryTermQuery, 8.0).
			Query(tantivy.Should, fieldPathHanNG, hanQuery, tantivy.EveryTermQuery, 6.0).
			Query(tantivy.Should, fieldBodyHanNG, hanQuery, tantivy.EveryTermQuery, 0.75).
			Query(tantivy.Should, fieldMetaHanNG, hanQuery, tantivy.EveryTermQuery, 3.0)
	}
	qb.BooleanQuery(tantivy.Must, terms, 1.0)
	return qb.Build()
}

// ptrQuery exists to keep QueryBuilder construction readable at the call site.
func ptrQuery(q tantivy.FinalQuery) *tantivy.FinalQuery { return &q }

func readSearchHits(result *tantivy.SearchResult, engine *tantivy.TantivyContext) ([]storedHit, error) {
	size, err := result.GetSize()
	if err != nil {
		return nil, fmt.Errorf("search: read Tantivy result size: %w", err)
	}
	hits := make([]storedHit, 0, size)
	fields := []string{fieldID, fieldPath, fieldRevision, fieldSource}
	for n := uint64(0); n < size; n++ {
		doc, err := result.Get(n)
		if err != nil {
			return nil, fmt.Errorf("search: load Tantivy result %d: %w", n, err)
		}
		var hit storedHit
		_, convertErr := tantivy.ToModel(doc, engine, fields, func(raw string) (struct{}, error) {
			return struct{}{}, json.Unmarshal([]byte(raw), &hit)
		})
		doc.Free()
		if convertErr != nil {
			return nil, fmt.Errorf("search: decode Tantivy result %d: %w", n, convertErr)
		}
		hit.Score = safeScore(hit.Score)
		hits = append(hits, hit)
	}
	return hits, nil
}
