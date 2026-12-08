package types

import (
	"strconv"
	"strings"
)

// PropertyKind is the value type a property carries. It is deliberately
// small: the UI picks an editor from the kind, while YAML spelling and
// validation stay in document/frontmatter.
type PropertyKind uint8

const (
	// KindUnknown is the zero value. It also stands for authored structures
	// (mappings, aliases) that have no lossless flat representation.
	KindUnknown PropertyKind = iota
	KindText
	KindDate
	KindNumber
	KindList
	KindSelect
	KindCheckbox
)

// String returns the stable spelling used by the model and tests.
func (k PropertyKind) String() string {
	switch k {
	case KindText:
		return "text"
	case KindDate:
		return "date"
	case KindNumber:
		return "number"
	case KindList:
		return "list"
	case KindSelect:
		return "select"
	case KindCheckbox:
		return "checkbox"
	default:
		return "unknown"
	}
}

// ParsePropertyKind maps the authored frontmatter kind strings onto the
// property model. A structure or an unrecognised future kind becomes
// KindUnknown; callers decide whether to skip it or surface it.
func ParsePropertyKind(kind string) PropertyKind {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "text", "string":
		return KindText
	case "date":
		return KindDate
	case "number", "int", "float":
		return KindNumber
	case "list", "array":
		return KindList
	case "select", "enum":
		return KindSelect
	case "checkbox", "bool", "boolean":
		return KindCheckbox
	default:
		return KindUnknown
	}
}

// Property is one typed value in a PropertySet. Text carries Text, Select and
// Date values: a date keeps the author's literal spelling rather than being
// converted to time.Time here. For Number and Checkbox, Text keeps the
// author's original scalar spelling while Number and Bool carry the parsed
// value. List carries multiple values, both for KindList and for a
// multi-valued Select (a field whose FieldDefinition has Multiple set). Only
// the field selected by Kind is meaningful.
type Property struct {
	Key    string
	Kind   PropertyKind
	Text   string
	Number float64
	Bool   bool
	List   []string
	// Editable reports whether the authored representation can be rewritten
	// without losing comments, anchors, or structure. It is presentation
	// policy copied from the parsed frontmatter field; managed keys remain
	// read-only in property projections.
	Editable bool
}

// DisplayValue renders the value a read-only surface shows. Formatting that
// depends on locale or user preferences belongs in the presentation layer.
func (p Property) DisplayValue() string {
	switch p.Kind {
	case KindNumber:
		return strconv.FormatFloat(p.Number, 'f', -1, 64)
	case KindCheckbox:
		return strconv.FormatBool(p.Bool)
	}
	// KindList and a multi-valued Select both keep their values in List.
	if len(p.List) > 0 {
		return strings.Join(p.List, ", ")
	}
	return p.Text
}

// IsStructure reports the modeled form of an authored mapping or alias.
// KindUnknown is the only structure signal the property model keeps; callers
// that need to skip or surface a structure share this predicate rather than
// repeating the kind comparison.
func (p Property) IsStructure() bool {
	return p.Kind == KindUnknown
}

// PropertyCaps is the capability set the property UI derives from one
// property. Keeping the expressions here means presentation surfaces consume
// one answer instead of recombining Editable with core-property policy.
type PropertyCaps struct {
	Edit, Remove, Pin, Hide, Reorder bool
}

// Caps reports what the property UI may do with this property. The catalog is
// reserved for future relation and field-definition policy; today the built-in
// rules below apply whether it is nil or populated. A structure is not
// special-cased: whether it can be edited is already carried by Editable, and
// structures are never core keys.
func (p Property) Caps(catalog *FieldCatalog) PropertyCaps {
	edit := p.Editable
	structural := edit && !IsCoreProperty(p.Key)
	return PropertyCaps{
		Edit:    edit,
		Remove:  structural,
		Pin:     edit,
		Hide:    edit,
		Reorder: structural,
	}
}

// Clone returns a copy whose list can be mutated independently.
func (p Property) Clone() Property {
	if p.List != nil {
		p.List = append([]string{}, p.List...)
	}
	return p
}

// PropertySet is the UI's only property entity: YAML exists below it in
// document/frontmatter and vault, never above it. The zero value is ready to
// use. Keys keep insertion order, and setting an existing key replaces its
// value in place. Keys are stored verbatim; CanonicalPropertyKey owns the
// semantic spelling shared by projection, editing, and summary policy.
type PropertySet struct {
	keys   []string
	values map[string]Property
}

// Get returns a copy of the property stored under key, including a copy of its
// list, so callers cannot mutate the set through the returned value.
func (s *PropertySet) Get(key string) (Property, bool) {
	if s == nil {
		return Property{}, false
	}
	property, ok := s.values[key]
	if !ok {
		return Property{}, false
	}
	return property.Clone(), true
}

// Set adds a property or replaces the value of an existing key. An empty key
// is ignored. The stored list is copied so later mutation of the argument does
// not affect the set.
func (s *PropertySet) Set(property Property) {
	if s == nil || property.Key == "" {
		return
	}
	if s.values == nil {
		s.values = make(map[string]Property)
	}
	if _, exists := s.values[property.Key]; !exists {
		s.keys = append(s.keys, property.Key)
	}
	s.values[property.Key] = property.Clone()
}

// Delete removes a property. Deleting a missing key is a no-op.
func (s *PropertySet) Delete(key string) {
	if s == nil {
		return
	}
	if _, exists := s.values[key]; !exists {
		return
	}
	delete(s.values, key)
	for i, existing := range s.keys {
		if existing == key {
			s.keys = append(s.keys[:i], s.keys[i+1:]...)
			break
		}
	}
}

// Len reports how many properties the set holds.
func (s *PropertySet) Len() int {
	if s == nil {
		return 0
	}
	return len(s.keys)
}

// Keys returns the keys in insertion order. The returned slice is a copy.
func (s *PropertySet) Keys() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.keys...)
}

// List returns the values of one property, matching its key
// case-insensitively. A list-kind property returns a copy of its authored
// items; any other kind splits the authored text on commas, which is how
// legacy scalar tags and aliases were written. A missing key returns nil.
func (s *PropertySet) List(key string) []string {
	if s == nil || len(s.keys) == 0 {
		return nil
	}
	want := strings.TrimSpace(key)
	for _, existing := range s.keys {
		if !strings.EqualFold(strings.TrimSpace(existing), want) {
			continue
		}
		property, ok := s.values[existing]
		if !ok {
			return nil
		}
		if property.Kind == KindList {
			return append([]string{}, property.List...)
		}
		value := property.Text
		if value == "" {
			value = property.DisplayValue()
		}
		var values []string
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				values = append(values, item)
			}
		}
		return values
	}
	return nil
}

// All returns every property in insertion order. Lists are copied so the
// caller cannot mutate the set through the result.
func (s *PropertySet) All() []Property {
	if s == nil || len(s.keys) == 0 {
		return nil
	}
	out := make([]Property, 0, len(s.keys))
	for _, key := range s.keys {
		if property, ok := s.values[key]; ok {
			out = append(out, property.Clone())
		}
	}
	return out
}

// Clone returns an independent copy. Values, including lists, can be mutated
// on either side without affecting the other.
func (s *PropertySet) Clone() PropertySet {
	var out PropertySet
	if s == nil {
		return out
	}
	out.keys = append([]string(nil), s.keys...)
	if s.values != nil {
		out.values = make(map[string]Property, len(s.values))
		for key, property := range s.values {
			out.values[key] = property.Clone()
		}
	}
	return out
}

// The system fields are maintained by the document lifecycle, so they are not
// part of a user-defined schema. The ecosystem-facing keys keep the bare names
// (decision 21-1); timestamps keep the canonical spellings already authored by
// frontmatter.
const (
	FieldTitle     = "title"
	FieldType      = "type"
	FieldCreatedAt = "created_at"
	FieldUpdatedAt = "updated_at"
)

// IsSystemField reports whether key names a system field. Only the canonical
// spellings count; legacy aliases such as "created" are canonicalised by
// CanonicalPropertyKey, which is the one owner of that mapping.
func IsSystemField(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case FieldTitle, FieldType, FieldCreatedAt, FieldUpdatedAt:
		return true
	default:
		return false
	}
}

// CanonicalPropertyKey maps accepted user spellings to the semantic property
// key. The authored key itself is preserved when updating existing
// frontmatter; projection and summary policy compare canonical keys so legacy
// spellings behave consistently.
func CanonicalPropertyKey(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "type":
		return "type"
	case "tags":
		return "tags"
	case "created", "created_at", "creation date":
		return "created_at"
	case "updated", "modified", "modified_at", "last_modified", "last modified date":
		return "updated_at"
	case "last_opened", "last opened date":
		return "last_opened"
	case "status":
		return "status"
	case "aliases":
		return "aliases"
	case "date":
		return "date"
	default:
		return strings.ToLower(strings.TrimSpace(key))
	}
}

// IsCoreProperty reports properties with schema-managed deletion and edit
// behavior. Core properties are always projected, even when the source is
// missing them.
func IsCoreProperty(key string) bool {
	switch CanonicalPropertyKey(key) {
	case "type", "tags", "aliases", "created_at", "updated_at":
		return true
	default:
		return false
	}
}

// IsManagedProperty reports timestamps maintained by document lifecycle
// operations. They are projected but never editable through the property UI.
func IsManagedProperty(key string) bool {
	switch CanonicalPropertyKey(key) {
	case "created_at", "updated_at":
		return true
	default:
		return false
	}
}

// OmitFromSummary lists metadata keys that remain available in YAML but are
// intentionally not rendered in the compact document header.
func OmitFromSummary(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "title", "created by", "created_by", "createdby", "last modified by", "modified_by", "links":
		return true
	default:
		return false
	}
}

// IsSecondaryProperty groups infrequently used timestamps in the collapsed
// hidden section while retaining their authored frontmatter values.
func IsSecondaryProperty(key string) bool {
	switch CanonicalPropertyKey(key) {
	case "updated_at", "last_opened":
		return true
	default:
		return false
	}
}
