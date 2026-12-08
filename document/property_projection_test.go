package document

import (
	"reflect"
	"testing"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

// assertEquivalentProjection compares groups from the Property projection with
// the legacy Field projection. Keys, editability, and display values must all
// agree; display values also cover localization and date formatting.
func assertEquivalentProjection(t *testing.T, got []Property, want []frontmatter.Field) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("projected %d properties, legacy projected %d fields: got %v, want %v",
			len(got), len(want), propertyKeys(got), fieldKeys(want))
	}
	for i := range want {
		if got[i].Key != want[i].Key {
			t.Fatalf("property %d key = %q, want %q (got %v, want %v)",
				i, got[i].Key, want[i].Key, propertyKeys(got), fieldKeys(want))
		}
		if got[i].Editable != want[i].Editable {
			t.Errorf("%q editable = %v, want %v", got[i].Key, got[i].Editable, want[i].Editable)
		}
		if value, wantValue := DisplayPropertyValue(got[i]), frontmatter.DisplayValue(want[i]); value != wantValue {
			t.Errorf("%q display value = %q, want %q", got[i].Key, value, wantValue)
		}
	}
}

func propertyKeys(properties []Property) []string {
	keys := make([]string, len(properties))
	for i, property := range properties {
		keys[i] = property.Key
	}
	return keys
}

func fieldKeys(fields []frontmatter.Field) []string {
	keys := make([]string, len(fields))
	for i, field := range fields {
		keys[i] = field.Key
	}
	return keys
}

func TestProjectPropertiesMatchesLegacyInspectorProjection(t *testing.T) {
	const source = `---
type: note
tags: [work, urgent]
aliases: [memo]
created: 2026-01-02
created_at: 2026-01-02
updated_at: 2026-02-03
last_opened: 2026-02-04
title: Legacy title
status: draft
date: 2026-03-04
custom: hidden value
pinned_extra: pinned
config:
  key: value
empty:
---
# Body
`
	parsed := frontmatter.Parse(source)
	if parsed.Err != nil {
		t.Fatalf("fixture did not parse: %v", parsed.Err)
	}
	preferences := map[string]PropertyPreference{
		"custom":       {Hidden: true},
		"pinned_extra": {Pinned: true},
		"aliases":      {Order: 1},
		"status":       {Order: 2},
		"last_opened":  {Pinned: true},
	}
	frontmatterPreferences := map[string]frontmatter.FieldPreference{
		"custom":       {Hidden: true},
		"pinned_extra": {Pinned: true},
		"aliases":      {Order: 1},
		"status":       {Order: 2},
		"last_opened":  {Pinned: true},
	}

	got := ProjectProperties(parsed.Properties(), preferences)
	want := frontmatter.ProjectInspector(parsed.Fields, frontmatterPreferences)

	assertEquivalentProjection(t, got.Core, want.Core)
	assertEquivalentProjection(t, got.Ordered, want.Ordered)
	assertEquivalentProjection(t, got.Visible, want.Visible)
	assertEquivalentProjection(t, got.Hidden, want.Hidden)
	assertEquivalentProjection(t, got.Summary, want.Summary)

	if gotKeys, wantKeys := propertyKeys(got.Core), []string{"type", "tags", "aliases", "created", "updated_at"}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("core keys = %v, want %v", gotKeys, wantKeys)
	}
	if got.Core[3].Editable {
		t.Error("legacy created key must remain read-only because it is managed")
	}
	if gotKeys, wantKeys := propertyKeys(got.Ordered), []string{
		"last_opened", "pinned_extra", "aliases", "status", "tags", "date",
		"type", "created", "created_at", "updated_at", "title", "custom", "config", "empty",
	}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("ordered keys = %v, want %v", gotKeys, wantKeys)
	}
	if gotKeys, wantKeys := propertyKeys(got.Visible), []string{
		"type", "tags", "aliases", "created", "pinned_extra", "status", "date", "config", "empty",
	}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("visible keys = %v, want %v", gotKeys, wantKeys)
	}
	if gotKeys, wantKeys := propertyKeys(got.Hidden), []string{"updated_at", "last_opened", "custom"}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("hidden keys = %v, want %v", gotKeys, wantKeys)
	}
	// created_at is canonically core, so the ordered/secondary pass skips it
	// even though core selected the authored "created" spelling. It still
	// appears in Summary, matching the legacy projection exactly.
	if gotKeys, wantKeys := propertyKeys(got.Summary), []string{
		"last_opened", "pinned_extra", "aliases", "status", "tags", "date",
		"created", "created_at", "config",
	}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("summary keys = %v, want %v", gotKeys, wantKeys)
	}
}

func TestProjectPropertiesMatchesLegacyProjectionForMissingCore(t *testing.T) {
	const source = "---\nstatus: draft\ncustom: value\n---\nbody\n"
	parsed := frontmatter.Parse(source)
	got := ProjectProperties(parsed.Properties(), nil)
	want := frontmatter.ProjectInspector(parsed.Fields, nil)

	assertEquivalentProjection(t, got.Core, want.Core)
	assertEquivalentProjection(t, got.Ordered, want.Ordered)
	assertEquivalentProjection(t, got.Visible, want.Visible)
	assertEquivalentProjection(t, got.Hidden, want.Hidden)
	assertEquivalentProjection(t, got.Summary, want.Summary)

	if gotKeys, wantKeys := propertyKeys(got.Core), []string{"type", "tags", "aliases", "created_at", "updated_at"}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Fatalf("synthesized core keys = %v, want %v", gotKeys, wantKeys)
	}
	if got.Core[0].Text != "note" || !got.Core[0].Editable {
		t.Errorf("synthesized type = %+v, want editable note", got.Core[0])
	}
	if got.Core[1].Kind != KindList || len(got.Core[1].List) != 0 {
		t.Errorf("synthesized tags = %+v, want an empty list", got.Core[1])
	}
	if got.Core[3].Kind != KindDate || got.Core[3].Editable {
		t.Errorf("synthesized created_at = %+v, want a read-only date", got.Core[3])
	}
	if gotKeys, wantKeys := propertyKeys(got.Visible), []string{"type", "tags", "aliases", "created_at", "status", "custom"}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("visible keys = %v, want %v", gotKeys, wantKeys)
	}
	if gotKeys, wantKeys := propertyKeys(got.Hidden), []string{"updated_at"}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("hidden keys = %v, want %v", gotKeys, wantKeys)
	}
	if gotKeys, wantKeys := propertyKeys(got.Summary), []string{"status", "custom"}; !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("summary keys = %v, want %v", gotKeys, wantKeys)
	}
}

func TestProjectPropertiesMatchesLegacyProjectionWithoutFrontmatter(t *testing.T) {
	for name, source := range map[string]string{
		"no frontmatter": "body only\n",
		"empty block":    "---\n---\nbody\n",
		"bad yaml":       "---\nfoo: [unclosed\n---\nbody\n",
	} {
		t.Run(name, func(t *testing.T) {
			parsed := frontmatter.Parse(source)
			got := ProjectProperties(parsed.Properties(), nil)
			want := frontmatter.ProjectInspector(parsed.Fields, nil)
			assertEquivalentProjection(t, got.Core, want.Core)
			assertEquivalentProjection(t, got.Ordered, want.Ordered)
			assertEquivalentProjection(t, got.Visible, want.Visible)
			assertEquivalentProjection(t, got.Hidden, want.Hidden)
			assertEquivalentProjection(t, got.Summary, want.Summary)
		})
	}
}

func TestProjectPropertiesReturnsIndependentCopies(t *testing.T) {
	var set PropertySet
	set.Set(Property{Key: "tags", Kind: KindList, List: []string{"one", "two"}, Editable: true})
	preferences := map[string]PropertyPreference{"tags": {Pinned: true}}

	projection := ProjectProperties(set, preferences)

	groups := map[string][]Property{
		"core":    projection.Core,
		"ordered": projection.Ordered,
		"visible": projection.Visible,
		"summary": projection.Summary,
	}
	for name, group := range groups {
		found := false
		for i := range group {
			if group[i].Key == "tags" {
				found = true
			}
		}
		if !found {
			t.Fatalf("tags missing from the %s group", name)
		}
	}

	// Each returned group must own its list; mutating one must not touch the
	// set or another group.
	projection.Ordered[0].List[0] = "mutated"
	stored, ok := set.Get("tags")
	if !ok || !reflect.DeepEqual(stored.List, []string{"one", "two"}) {
		t.Fatalf("mutating a projection changed the set: %+v", stored)
	}
	if projection.Core[1].List[0] != "one" {
		t.Fatalf("projection groups share list storage: %v", projection.Core[1].List)
	}
	if projection.Visible[1].List[0] != "one" {
		t.Fatalf("visible shares list storage with ordered: %v", projection.Visible[1].List)
	}

	// The preference map is read once; later mutation must not reshape a
	// snapshot the caller already holds.
	preferences["tags"] = PropertyPreference{Hidden: true}
	if got := propertyKeys(projection.Visible); !reflect.DeepEqual(got, []string{"type", "tags", "aliases", "created_at"}) {
		t.Fatalf("the returned projection changed when its input preferences changed: %v", got)
	}
}
