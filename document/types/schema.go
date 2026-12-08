package types

import "strings"

// Category is the flat coarse classification of a document type. It drives
// defaults such as the mark icon, preview strategy (thumbnail, waveform,
// player) and indexing behaviour (binary content skips full-text indexing).
// It is not a type hierarchy: image, audio and video are independent types
// that happen to share a category.
type Category string

const (
	CategoryText  Category = "text"
	CategoryImage Category = "image"
	CategoryAudio Category = "audio"
	CategoryVideo Category = "video"
	CategoryData  Category = "data"
)

// String returns the category's stable spelling. The zero value is allowed and
// renders empty; a type may leave Category unset until a surface needs it.
func (c Category) String() string { return string(c) }

// FieldDefinition is one entry in the shared field catalog. Types compose
// field definitions by reference; there is no field or type inheritance.
// System fields (title, type, created_at, updated_at) are maintained by the
// document lifecycle and are not offered as user-defined schema.
type FieldDefinition struct {
	Key      string
	Kind     PropertyKind
	Multiple bool
	System   bool
}

// FieldCatalog holds globally defined fields in registration order. Types pick
// the fields they use by key, so a field is defined once for the whole app.
type FieldCatalog struct {
	order []string
	defs  map[string]FieldDefinition
}

// NewFieldCatalog returns a catalog with the built-in fields registered. Those
// are the system fields plus the ecosystem-common keys (tags, aliases, status,
// date) that keep their bare names for interoperability (decision 21-1).
func NewFieldCatalog() *FieldCatalog {
	catalog := &FieldCatalog{defs: make(map[string]FieldDefinition)}
	for _, field := range []FieldDefinition{
		{Key: FieldTitle, Kind: KindText, System: true},
		{Key: FieldType, Kind: KindText, System: true},
		{Key: FieldCreatedAt, Kind: KindDate, System: true},
		{Key: FieldUpdatedAt, Kind: KindDate, System: true},
		{Key: "tags", Kind: KindList, Multiple: true},
		{Key: "aliases", Kind: KindList, Multiple: true},
		{Key: "status", Kind: KindText},
		{Key: "date", Kind: KindDate},
		// A query document defines a collection: "query" is the expression,
		// "sort" its order, and "limit" how many results it keeps.
		{Key: "query", Kind: KindText},
		{Key: "sort", Kind: KindSelect},
		{Key: "limit", Kind: KindNumber},
	} {
		catalog.Register(field)
	}
	return catalog
}

// Register adds a field or replaces its definition. Replacing keeps the
// field's original position in Fields. An empty key is ignored.
func (c *FieldCatalog) Register(field FieldDefinition) {
	if c == nil {
		return
	}
	key := strings.TrimSpace(field.Key)
	if key == "" {
		return
	}
	field.Key = key
	if c.defs == nil {
		c.defs = make(map[string]FieldDefinition)
	}
	if _, exists := c.defs[key]; !exists {
		c.order = append(c.order, key)
	}
	c.defs[key] = field
}

// Lookup resolves a field definition by key.
func (c *FieldCatalog) Lookup(key string) (FieldDefinition, bool) {
	if c == nil {
		return FieldDefinition{}, false
	}
	field, ok := c.defs[strings.TrimSpace(key)]
	return field, ok
}

// Fields returns the definitions in registration order. The returned slice is
// a copy, so callers may keep or modify it freely.
func (c *FieldCatalog) Fields() []FieldDefinition {
	if c == nil {
		return nil
	}
	out := make([]FieldDefinition, 0, len(c.order))
	for _, key := range c.order {
		if field, ok := c.defs[key]; ok {
			out = append(out, field)
		}
	}
	return out
}

// Schema is the read-only port through which a vault asks what a type or field
// means. It is defined here but not wired yet: the default implementation
// composes the document/types registry with the shared field catalog, and a
// vault registry (decision 22) can provide another implementation later.
type Schema interface {
	Type(id string) (*Type, bool)
	Field(key string) (FieldDefinition, bool)
	Fields() []FieldDefinition
}

// DefaultSchema composes a type registry and a field catalog. Either
// dependency may be nil, in which case the built-in default is used, so a
// standalone vault works without supplying a schema.
type DefaultSchema struct {
	registry *Registry
	fields   *FieldCatalog
}

// NewSchema returns the default schema over the supplied registry and catalog.
// Nil arguments select the built-in registry and field catalog.
func NewSchema(registry *Registry, fields *FieldCatalog) *DefaultSchema {
	if registry == nil {
		registry = builtins
	}
	if fields == nil {
		fields = builtinFields
	}
	return &DefaultSchema{registry: registry, fields: fields}
}

// Type resolves a document type by its stable identifier.
func (s *DefaultSchema) Type(id string) (*Type, bool) {
	if s == nil || s.registry == nil {
		return nil, false
	}
	return s.registry.ByID(id)
}

// Field resolves one field definition by key.
func (s *DefaultSchema) Field(key string) (FieldDefinition, bool) {
	if s == nil {
		return FieldDefinition{}, false
	}
	return s.fields.Lookup(key)
}

// Fields returns the catalog in registration order.
func (s *DefaultSchema) Fields() []FieldDefinition {
	if s == nil {
		return nil
	}
	return s.fields.Fields()
}

// builtinFields is the default catalog used by a standalone vault.
var builtinFields = NewFieldCatalog()
