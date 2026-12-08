package document

// The property model lives in document/types because frontmatter already
// depends on that package, and the reverse edge (document → frontmatter →
// types) must not appear. The aliases below make the UI-facing spelling
// document.PropertySet available without a second definition; do not declare
// methods on them.

import "github.com/wheregrassdreams/tarn/document/types"

// Property is one typed value of a document property.
type Property = types.Property

// PropertySet is the UI's only property entity. It keeps insertion order and
// hides YAML entirely.
type PropertySet = types.PropertySet

// PropertyKind is the value type of a property.
type PropertyKind = types.PropertyKind

// FieldDefinition is one entry in the shared field catalog.
type FieldDefinition = types.FieldDefinition

// FieldCatalog is the shared field catalog.
type FieldCatalog = types.FieldCatalog

// Category is the flat coarse classification of a document type.
type Category = types.Category

// Schema is the read-only port that answers what a type or field means.
type Schema = types.Schema

// Property kinds.
const (
	KindUnknown  = types.KindUnknown
	KindText     = types.KindText
	KindDate     = types.KindDate
	KindNumber   = types.KindNumber
	KindList     = types.KindList
	KindSelect   = types.KindSelect
	KindCheckbox = types.KindCheckbox
)

// System fields, maintained by the document lifecycle.
const (
	FieldTitle     = types.FieldTitle
	FieldType      = types.FieldType
	FieldCreatedAt = types.FieldCreatedAt
	FieldUpdatedAt = types.FieldUpdatedAt
)

// Category values.
const (
	CategoryText  = types.CategoryText
	CategoryImage = types.CategoryImage
	CategoryAudio = types.CategoryAudio
	CategoryVideo = types.CategoryVideo
	CategoryData  = types.CategoryData
)

// CanonicalPropertyKey maps accepted user spellings to the semantic property
// key. UI and projection code share the definition without importing the
// frontmatter package.
func CanonicalPropertyKey(key string) string {
	return types.CanonicalPropertyKey(key)
}

// IsCoreProperty reports properties with schema-managed deletion and edit
// behavior. Core properties are always projected, even when the source is
// missing them.
func IsCoreProperty(key string) bool {
	return types.IsCoreProperty(key)
}

// IsManagedProperty reports timestamps maintained by document lifecycle
// operations. They are projected but never editable through the property UI.
func IsManagedProperty(key string) bool {
	return types.IsManagedProperty(key)
}

// OmitFromSummary lists metadata keys that remain available in YAML but are
// intentionally not rendered in the compact document header.
func OmitFromSummary(key string) bool {
	return types.OmitFromSummary(key)
}

// IsSecondaryProperty groups infrequently used timestamps in the collapsed
// hidden section while retaining their authored frontmatter values.
func IsSecondaryProperty(key string) bool {
	return types.IsSecondaryProperty(key)
}
