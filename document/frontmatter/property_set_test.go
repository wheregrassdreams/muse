package frontmatter

import (
	"slices"
	"testing"

	"github.com/wheregrassdreams/tarn/document/types"
)

func TestPropertiesMapsFrontmatterKinds(t *testing.T) {
	source := `---
title: Hello
type: note
tags: [one, "two, three"]
aliases: [alias]
status: draft
rating: 4.5
published: true
due: 2024-05-06
nested:
  key: value
---
body
`
	properties := Parse(source).Properties()

	if got, want := properties.Keys(), []string{"title", "type", "tags", "aliases", "status", "rating", "published", "due", "nested"}; !slices.Equal(got, want) {
		t.Fatalf("Keys() = %v, want %v", got, want)
	}

	cases := []struct {
		key  string
		kind types.PropertyKind
	}{
		{"title", types.KindText},
		{"type", types.KindText},
		{"tags", types.KindList},
		{"aliases", types.KindList},
		{"status", types.KindText},
		{"rating", types.KindNumber},
		{"published", types.KindCheckbox},
		{"due", types.KindDate},
	}
	for _, tc := range cases {
		property, ok := properties.Get(tc.key)
		if !ok {
			t.Errorf("%s missing from the property set", tc.key)
			continue
		}
		if property.Kind != tc.kind {
			t.Errorf("%s kind = %v, want %v", tc.key, property.Kind, tc.kind)
		}
	}

	tags, _ := properties.Get("tags")
	if want := []string{"one", "two, three"}; !slices.Equal(tags.List, want) {
		t.Errorf("tags = %v, want %v (list items must keep authored commas)", tags.List, want)
	}
	rating, _ := properties.Get("rating")
	if rating.Number != 4.5 {
		t.Errorf("rating = %v, want 4.5", rating.Number)
	}
	published, _ := properties.Get("published")
	if !published.Bool {
		t.Error("published = false, want true")
	}
	due, _ := properties.Get("due")
	if due.Text != "2024-05-06" {
		t.Errorf("due = %q, want the authored date spelling", due.Text)
	}

	nested, ok := properties.Get("nested")
	if !ok {
		t.Fatal("a structure property must stay in the set so the panel can show its source-only row")
	}
	if nested.Kind != types.KindUnknown {
		t.Errorf("nested kind = %v, want unknown", nested.Kind)
	}
}

func TestPropertiesKeepsAuthoredNumberAndCheckboxSpelling(t *testing.T) {
	const source = "---\namount: 1.50\nenabled: TRUE\n---\nbody\n"
	properties := Parse(source).Properties()

	amount, ok := properties.Get("amount")
	if !ok || amount.Kind != types.KindNumber || amount.Number != 1.5 || amount.Text != "1.50" {
		t.Errorf("amount = %+v, %v; want number 1.5 with authored text 1.50", amount, ok)
	}
	enabled, ok := properties.Get("enabled")
	if !ok || enabled.Kind != types.KindCheckbox || !enabled.Bool || enabled.Text != "TRUE" {
		t.Errorf("enabled = %+v, %v; want true with authored text TRUE", enabled, ok)
	}
}

func TestPropertiesKeepsMappingAndAliasStructures(t *testing.T) {
	source := `---
base: &base
  key: value
copy: *base
---
body
`
	properties := Parse(source).Properties()
	for _, key := range []string{"base", "copy"} {
		property, ok := properties.Get(key)
		if !ok {
			t.Errorf("%s structure was dropped from the property set", key)
			continue
		}
		if property.Kind != types.KindUnknown {
			t.Errorf("%s kind = %v, want unknown", key, property.Kind)
		}
	}
}

func TestPropertiesSupportsSelectAndManuallyConstructedLists(t *testing.T) {
	parsed := Parsed{Fields: []Field{
		{Key: "state", Value: "open", Kind: "select"},
		{Key: "tags", Value: "one, two", Kind: "list"},
	}}
	properties := parsed.Properties()

	state, ok := properties.Get("state")
	if !ok || state.Kind != types.KindSelect || state.Text != "open" {
		t.Errorf("state = %+v, %v; want a select with the authored text", state, ok)
	}
	tags, ok := properties.Get("tags")
	if !ok || !slices.Equal(tags.List, []string{"one", "two"}) {
		t.Errorf("tags = %+v, %v; want the joined field split for a node-less Parsed", tags, ok)
	}
}

func TestPropertiesCarriesFieldEditability(t *testing.T) {
	const source = `---
title: Hello
tags: [one, two]
nested:
  key: value
---
body
`
	properties := Parse(source).Properties()
	for _, key := range []string{"title", "tags"} {
		property, ok := properties.Get(key)
		if !ok || !property.Editable {
			t.Errorf("%s = %+v, %v; want editable", key, property, ok)
		}
	}
	nested, ok := properties.Get("nested")
	if !ok || nested.Editable {
		t.Errorf("nested = %+v, %v; want non-editable structure", nested, ok)
	}
}

func TestKeyPolicyDelegatesToDocumentTypes(t *testing.T) {
	spellings := []string{
		"type", "tags", "created", "Created At", "creation date", "updated",
		"modified", "last modified date", "last_opened", "last opened date",
		"status", "aliases", "date", "custom", "", "  Mixed Case  ",
	}
	for _, key := range spellings {
		if got, want := CanonicalKey(key), types.CanonicalPropertyKey(key); got != want {
			t.Errorf("CanonicalKey(%q) = %q, want %q", key, got, want)
		}
		if got, want := IsCoreKey(key), types.IsCoreProperty(key); got != want {
			t.Errorf("IsCoreKey(%q) = %v, want %v", key, got, want)
		}
		if got, want := IsManagedKey(key), types.IsManagedProperty(key); got != want {
			t.Errorf("IsManagedKey(%q) = %v, want %v", key, got, want)
		}
		if got, want := OmitFromPropertySummary(key), types.OmitFromSummary(key); got != want {
			t.Errorf("OmitFromPropertySummary(%q) = %v, want %v", key, got, want)
		}
		if got, want := IsSecondaryProperty(key), types.IsSecondaryProperty(key); got != want {
			t.Errorf("IsSecondaryProperty(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestPropertiesOfBadYAMLIsEmpty(t *testing.T) {
	parsed := Parse("---\nfoo: [unclosed\n---\nbody\n")
	if parsed.Err == nil {
		t.Fatal("expected a YAML parse error")
	}
	if properties := parsed.Properties(); properties.Len() != 0 {
		t.Errorf("Properties() on bad YAML = %v, want empty", properties.Keys())
	}
}

func TestPropertiesWithoutFrontmatterIsEmpty(t *testing.T) {
	for _, source := range []string{"body only\n", "---\n---\nbody\n"} {
		if properties := Parse(source).Properties(); properties.Len() != 0 {
			t.Errorf("Properties(%q) = %v, want empty", source, properties.Keys())
		}
	}
}
