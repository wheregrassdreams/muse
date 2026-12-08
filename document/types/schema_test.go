package types

import (
	"slices"
	"testing"
)

func TestCategorySpellings(t *testing.T) {
	cases := map[Category]string{
		CategoryText:  "text",
		CategoryImage: "image",
		CategoryAudio: "audio",
		CategoryVideo: "video",
		CategoryData:  "data",
	}
	for category, want := range cases {
		if got := category.String(); got != want {
			t.Errorf("Category(%q).String() = %q, want %q", category, got, want)
		}
	}
	if got := Category("").String(); got != "" {
		t.Errorf("zero Category String() = %q, want empty (zero value is allowed)", got)
	}
}

func TestBuiltInTypesCarryCategories(t *testing.T) {
	registry := NewRegistry()
	want := map[string]Category{
		"markdown": CategoryText,
		"text":     CategoryText,
		"media":    CategoryImage,
	}
	for id, category := range want {
		typ, ok := registry.ByID(id)
		if !ok || typ == nil {
			t.Fatalf("ByID(%q) not found", id)
		}
		if typ.Category != category {
			t.Errorf("ByID(%q).Category = %q, want %q", id, typ.Category, category)
		}
	}
	if typ, ok := registry.ByID("missing"); ok || typ != nil {
		t.Errorf("ByID(missing) = %+v, %v; want not found", typ, ok)
	}
	var nilRegistry *Registry
	if _, ok := nilRegistry.ByID("markdown"); ok {
		t.Error("nil registry reported a type")
	}
}

func TestByIDSeesReplacedBuiltIn(t *testing.T) {
	registry := NewRegistry()
	registry.Register(&Type{ID: "markdown", Name: "Custom Markdown", Category: CategoryData})
	typ, ok := registry.ByID("markdown")
	if !ok || typ.Name != "Custom Markdown" || typ.Category != CategoryData {
		t.Errorf("ByID(markdown) = %+v, %v; want the replacement", typ, ok)
	}
}

func TestFieldCatalogBuiltinsInRegistrationOrder(t *testing.T) {
	want := []FieldDefinition{
		{Key: FieldTitle, Kind: KindText, System: true},
		{Key: FieldType, Kind: KindText, System: true},
		{Key: FieldCreatedAt, Kind: KindDate, System: true},
		{Key: FieldUpdatedAt, Kind: KindDate, System: true},
		{Key: "tags", Kind: KindList, Multiple: true},
		{Key: "aliases", Kind: KindList, Multiple: true},
		{Key: "status", Kind: KindText},
		{Key: "date", Kind: KindDate},
		{Key: "query", Kind: KindText},
		{Key: "sort", Kind: KindSelect},
		{Key: "limit", Kind: KindNumber},
	}
	catalog := NewFieldCatalog()
	if got := catalog.Fields(); !slices.Equal(got, want) {
		t.Errorf("Fields() = %+v, want %+v", got, want)
	}

	for _, expected := range want {
		got, ok := catalog.Lookup(expected.Key)
		if !ok || got != expected {
			t.Errorf("Lookup(%q) = %+v, %v; want %+v", expected.Key, got, ok, expected)
		}
	}
	if _, ok := catalog.Lookup("missing"); ok {
		t.Error("Lookup(missing) found a field")
	}
}

func TestFieldCatalogRegisterReplacesInPlaceAndIgnoresEmptyKeys(t *testing.T) {
	catalog := NewFieldCatalog()
	base := len(catalog.Fields())

	catalog.Register(FieldDefinition{Key: " rating ", Kind: KindNumber})
	catalog.Register(FieldDefinition{Key: "rating", Kind: KindSelect, Multiple: true})
	catalog.Register(FieldDefinition{Key: "   ", Kind: KindText})

	fields := catalog.Fields()
	if len(fields) != base+1 {
		t.Fatalf("Fields() len = %d, want %d", len(fields), base+1)
	}
	last := fields[len(fields)-1]
	if last.Key != "rating" || last.Kind != KindSelect || !last.Multiple {
		t.Errorf("last field = %+v, want the replacement rating definition", last)
	}
	if got, ok := catalog.Lookup(" rating "); !ok || got.Kind != KindSelect {
		t.Errorf("Lookup(rating) = %+v, %v; want the replacement", got, ok)
	}
}

func TestDefaultSchemaUsesBuiltInsWhenDependenciesAreNil(t *testing.T) {
	schema := NewSchema(nil, nil)

	typ, ok := schema.Type("markdown")
	if !ok || typ == nil || typ.Category != CategoryText {
		t.Errorf("Type(markdown) = %+v, %v; want the built-in text type", typ, ok)
	}
	if _, ok := schema.Type("missing"); ok {
		t.Error("Type(missing) found a type")
	}

	tags, ok := schema.Field("tags")
	if !ok || tags.Kind != KindList || !tags.Multiple {
		t.Errorf("Field(tags) = %+v, %v; want a multiple list field", tags, ok)
	}
	if fields := schema.Fields(); len(fields) != 11 || fields[0].Key != FieldTitle {
		t.Errorf("Fields() = %+v, want the eleven built-in definitions in order", fields)
	}
}

func TestDefaultSchemaAcceptsInjectedRegistryAndCatalog(t *testing.T) {
	registry := NewRegistry()
	registry.Register(&Type{ID: "query", Name: "Custom Query", Category: CategoryData})
	catalog := NewFieldCatalog()
	catalog.Register(FieldDefinition{Key: "rating", Kind: KindNumber})

	schema := NewSchema(registry, catalog)
	typ, ok := schema.Type("query")
	if !ok || typ.Name != "Custom Query" || typ.Category != CategoryData {
		t.Errorf("Type(query) = %+v, %v; want the injected type", typ, ok)
	}
	if field, ok := schema.Field("rating"); !ok || field.Kind != KindNumber {
		t.Errorf("Field(rating) = %+v, %v; want the injected field", field, ok)
	}
	if field, ok := schema.Field("query"); !ok || field.Kind != KindText {
		t.Errorf("Field(query) = %+v, %v; want the built-in query field", field, ok)
	}
	if _, ok := schema.Field("tags"); !ok {
		t.Error("injected catalog lost the built-in tags field")
	}
	if len(schema.Fields()) != 12 {
		t.Errorf("Fields() len = %d, want 12 (eleven built-ins plus rating)", len(schema.Fields()))
	}
}

func TestBuiltInQueryTypeClaimsNoExtension(t *testing.T) {
	registry := NewRegistry()
	typ, ok := registry.ByID("query")
	if !ok || typ == nil {
		t.Fatal("ByID(query) not found")
	}
	if typ.Name != "Query" || typ.Category != CategoryText || typ.Parser != MarkdownParser ||
		!typ.Editable || typ.Surface != NoteSurface || typ.Icon != "search" {
		t.Fatalf("query type = %+v", typ)
	}
	if len(typ.Extensions) != 0 {
		t.Fatalf("query type claims extensions %v, want none", typ.Extensions)
	}
	// The query type must not change how Markdown files resolve.
	if md, ok := registry.Lookup(".md"); !ok || md.ID != "markdown" {
		t.Fatalf(".md -> %+v, %v; the query type changed extension resolution", md, ok)
	}
}
