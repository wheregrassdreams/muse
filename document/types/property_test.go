package types

import (
	"slices"
	"testing"
)

func TestPropertyKindSpellings(t *testing.T) {
	want := []struct {
		kind PropertyKind
		name string
	}{
		{KindUnknown, "unknown"},
		{KindText, "text"},
		{KindDate, "date"},
		{KindNumber, "number"},
		{KindList, "list"},
		{KindSelect, "select"},
		{KindCheckbox, "checkbox"},
	}
	for _, tc := range want {
		if got := tc.kind.String(); got != tc.name {
			t.Errorf("PropertyKind(%d).String() = %q, want %q", tc.kind, got, tc.name)
		}
	}
	if got := PropertyKind(200).String(); got != "unknown" {
		t.Errorf("unknown kind String() = %q, want unknown", got)
	}
}

func TestParsePropertyKindMapsFrontmatterSpellings(t *testing.T) {
	cases := map[string]PropertyKind{
		"text":       KindText,
		"Text":       KindText,
		" date ":     KindDate,
		"number":     KindNumber,
		"list":       KindList,
		"select":     KindSelect,
		"bool":       KindCheckbox,
		"boolean":    KindCheckbox,
		"checkbox":   KindCheckbox,
		"structure":  KindUnknown,
		"":           KindUnknown,
		"future-new": KindUnknown,
	}
	for input, want := range cases {
		if got := ParsePropertyKind(input); got != want {
			t.Errorf("ParsePropertyKind(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestPropertySetKeepsInsertionOrderAndOverwritesInPlace(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: "b", Kind: KindText, Text: "one"})
	set.Set(Property{Key: "a", Kind: KindNumber, Number: 2})
	set.Set(Property{Key: "c", Kind: KindCheckbox, Bool: true})
	set.Set(Property{Key: "b", Kind: KindText, Text: "two"})

	if got := set.Len(); got != 3 {
		t.Fatalf("Len() = %d, want 3", got)
	}
	if got, want := set.Keys(), []string{"b", "a", "c"}; !slices.Equal(got, want) {
		t.Errorf("Keys() = %v, want %v", got, want)
	}
	property, ok := set.Get("b")
	if !ok || property.Text != "two" {
		t.Errorf("Get(b) = %+v, %v; want the overwritten value", property, ok)
	}
	if _, ok := set.Get("missing"); ok {
		t.Error("Get(missing) reported a property")
	}

	all := set.All()
	if len(all) != 3 || all[0].Key != "b" || all[1].Key != "a" || all[2].Key != "c" {
		t.Errorf("All() = %+v, want keys b, a, c", all)
	}
}

func TestPropertySetDelete(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: "a", Kind: KindText, Text: "1"})
	set.Set(Property{Key: "b", Kind: KindText, Text: "2"})
	set.Set(Property{Key: "c", Kind: KindText, Text: "3"})

	set.Delete("b")
	if got, want := set.Keys(), []string{"a", "c"}; !slices.Equal(got, want) {
		t.Errorf("Keys() after deleting b = %v, want %v", got, want)
	}
	if set.Len() != 2 {
		t.Errorf("Len() after delete = %d, want 2", set.Len())
	}

	set.Delete("b")
	set.Delete("missing")
	if got, want := set.Keys(), []string{"a", "c"}; !slices.Equal(got, want) {
		t.Errorf("deleting a missing key changed Keys() to %v, want %v", got, want)
	}

	set.Set(Property{Key: "b", Kind: KindText, Text: "again"})
	if got, want := set.Keys(), []string{"a", "c", "b"}; !slices.Equal(got, want) {
		t.Errorf("re-added key order = %v, want %v", got, want)
	}
}

func TestPropertySetZeroValueIsUsable(t *testing.T) {
	var set PropertySet
	if set.Len() != 0 {
		t.Errorf("zero Len() = %d, want 0", set.Len())
	}
	if set.Keys() != nil {
		t.Errorf("zero Keys() = %v, want nil", set.Keys())
	}
	if set.All() != nil {
		t.Errorf("zero All() = %v, want nil", set.All())
	}
	if _, ok := set.Get("x"); ok {
		t.Error("zero Get reported a property")
	}
	set.Delete("x")
	clone := set.Clone()
	if clone.Len() != 0 {
		t.Errorf("cloned zero set Len() = %d, want 0", clone.Len())
	}
}

func TestPropertySetClonesListsDeeply(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: "tags", Kind: KindList, List: []string{"one", "two"}})

	clone := set.Clone()
	clonedTags, ok := clone.Get("tags")
	if !ok {
		t.Fatal("clone lost tags")
	}
	clonedTags.List[0] = "changed"
	clone.Set(clonedTags)

	original, _ := set.Get("tags")
	if original.List[0] != "one" {
		t.Errorf("mutating the clone changed the original: %v", original.List)
	}

	original.List[1] = "mutated"
	set.Set(original)
	clonedAgain, _ := clone.Get("tags")
	if clonedAgain.List[1] != "two" {
		t.Errorf("mutating the original changed the clone: %v", clonedAgain.List)
	}
}

func TestPropertySetCopiesListsOnSetGetAndAll(t *testing.T) {
	input := []string{"a"}
	var set PropertySet
	set.Set(Property{Key: "tags", Kind: KindList, List: input})
	input[0] = "outside"

	stored, _ := set.Get("tags")
	if stored.List[0] != "a" {
		t.Errorf("Set retained the caller's list: %v", stored.List)
	}
	stored.List[0] = "changed"
	again, _ := set.Get("tags")
	if again.List[0] != "a" {
		t.Errorf("Get exposed the stored list: %v", again.List)
	}

	all := set.All()
	all[0].List[0] = "changed-through-all"
	last, _ := set.Get("tags")
	if last.List[0] != "a" {
		t.Errorf("All exposed the stored list: %v", last.List)
	}
}

func TestPropertyDisplayValue(t *testing.T) {
	cases := []struct {
		property Property
		want     string
	}{
		{Property{Kind: KindText, Text: "hello"}, "hello"},
		{Property{Kind: KindDate, Text: "2024-01-02"}, "2024-01-02"},
		{Property{Kind: KindSelect, Text: "draft"}, "draft"},
		{Property{Kind: KindNumber, Number: 4.5}, "4.5"},
		{Property{Kind: KindCheckbox, Bool: true}, "true"},
		{Property{Kind: KindList, List: []string{"a", "b"}}, "a, b"},
		{Property{Kind: KindSelect, List: []string{"a", "b"}}, "a, b"},
	}
	for _, tc := range cases {
		if got := tc.property.DisplayValue(); got != tc.want {
			t.Errorf("%v DisplayValue() = %q, want %q", tc.property.Kind, got, tc.want)
		}
	}
}

func TestSystemFieldClassification(t *testing.T) {
	for _, key := range []string{"title", "type", "created_at", "updated_at", " Title ", "CREATED_AT"} {
		if !IsSystemField(key) {
			t.Errorf("IsSystemField(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"tags", "aliases", "status", "date", "created", "modified", ""} {
		if IsSystemField(key) {
			t.Errorf("IsSystemField(%q) = true, want false", key)
		}
	}
	if FieldTitle != "title" || FieldType != "type" || FieldCreatedAt != "created_at" || FieldUpdatedAt != "updated_at" {
		t.Errorf("system field spellings changed: %q %q %q %q", FieldTitle, FieldType, FieldCreatedAt, FieldUpdatedAt)
	}
}

func TestPropertySetListReadsCaseInsensitiveAndCopies(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: "Tags", Kind: KindList, List: []string{"work", "urgent"}})
	set.Set(Property{Key: "aliases", Kind: KindText, Text: "One, Two ,, Three"})

	if got, want := set.List("tags"), []string{"work", "urgent"}; !slices.Equal(got, want) {
		t.Fatalf("List(tags) = %v, want %v", got, want)
	}
	got := set.List("TAGS")
	got[0] = "mutated"
	if values := set.List("tags"); values[0] != "work" {
		t.Fatalf("List returned an aliased list: %v", values)
	}
	if got, want := set.List("aliases"), []string{"One", "Two", "Three"}; !slices.Equal(got, want) {
		t.Fatalf("List(aliases) = %v, want %v", got, want)
	}
	if got := set.List("missing"); got != nil {
		t.Fatalf("List(missing) = %v, want nil", got)
	}
	var empty PropertySet
	if got := empty.List("tags"); got != nil {
		t.Fatalf("zero List(tags) = %v, want nil", got)
	}
}

func TestPropertySetListFallsBackToDisplayValue(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: "done", Kind: KindCheckbox, Bool: true})
	set.Set(Property{Key: "count", Kind: KindNumber, Number: 3})

	if got, want := set.List("done"), []string{"true"}; !slices.Equal(got, want) {
		t.Fatalf("List(done) = %v, want %v", got, want)
	}
	if got, want := set.List("count"), []string{"3"}; !slices.Equal(got, want) {
		t.Fatalf("List(count) = %v, want %v", got, want)
	}
}
