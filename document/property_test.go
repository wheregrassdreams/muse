package document

import "testing"

func TestPropertyReExportsKeepTheDocumentSpelling(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: FieldTitle, Kind: KindText, Text: "Hello"})
	set.Set(Property{Key: "nested", Kind: KindUnknown})

	if set.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", set.Len())
	}
	property, ok := set.Get(FieldTitle)
	if !ok || property.DisplayValue() != "Hello" {
		t.Errorf("Get(title) = %+v, %v; want Hello", property, ok)
	}
	if got := set.Keys(); len(got) != 2 || got[0] != FieldTitle || got[1] != "nested" {
		t.Errorf("Keys() = %v, want [title nested]", got)
	}

	if FieldCreatedAt != "created_at" || FieldUpdatedAt != "updated_at" {
		t.Errorf("timestamp constants = %q, %q", FieldCreatedAt, FieldUpdatedAt)
	}
	if FieldType != "type" {
		t.Errorf("FieldType = %q, want type", FieldType)
	}
	if CategoryText != "text" || CategoryImage != "image" {
		t.Errorf("category constants = %q, %q", CategoryText, CategoryImage)
	}

	var definition FieldDefinition = FieldDefinition{Key: "status", Kind: KindSelect, Multiple: true}
	if definition.Kind.String() != "select" {
		t.Errorf("FieldDefinition.Kind = %v, want select", definition.Kind)
	}
}

func TestPropertyPolicyReExportsMatchDocumentTypes(t *testing.T) {
	if got := CanonicalPropertyKey("last modified date"); got != "updated_at" {
		t.Errorf("CanonicalPropertyKey(last modified date) = %q, want updated_at", got)
	}
	if !IsCoreProperty("tags") || IsCoreProperty("status") {
		t.Errorf("IsCoreProperty did not delegate to document/types")
	}
	if !IsManagedProperty("created") || IsManagedProperty("tags") {
		t.Errorf("IsManagedProperty did not delegate to document/types")
	}
	if !OmitFromSummary("title") || OmitFromSummary("tags") {
		t.Errorf("OmitFromSummary did not delegate to document/types")
	}
	if !IsSecondaryProperty("last opened date") || IsSecondaryProperty("tags") {
		t.Errorf("IsSecondaryProperty did not delegate to document/types")
	}
}
