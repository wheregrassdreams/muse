package properties

import (
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/document"
)

func TestProjectViewModelOwnsDisplayProjection(t *testing.T) {
	input := ProjectionInput{
		Title:        "Properties",
		DocumentType: "note",
		Projection: document.PropertyProjection{
			Ordered: []document.Property{
				{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}, Editable: true},
				{Key: "status", Kind: document.KindText, Text: "draft", Editable: true},
			},
			Visible: []document.Property{
				{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}, Editable: true},
				{Key: "status", Kind: document.KindText, Text: "draft", Editable: true},
			},
			Summary: []document.Property{
				{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}, Editable: true},
				{Key: "status", Kind: document.KindText, Text: "draft", Editable: true},
				{Key: "date", Kind: document.KindDate, Text: "2026-11-16", Editable: true},
				{Key: "aliases", Kind: document.KindList, List: []string{"a"}, Editable: true},
				{Key: "updated_at", Kind: document.KindDate, Text: "today", Editable: false},
				{Key: "custom", Kind: document.KindText, Text: "x", Editable: true},
			},
		},
		Preferences: map[string]FieldPreference{
			"tags":   {Pinned: true},
			"status": {Pinned: true},
		},
		System: []SystemProperty{
			{Key: "created-at", Value: "2026-01-01"},
			{Key: "path", Value: "/vault/Plan.md"},
		},
		LastOpened: "2026-11-16 12:00",
		Backlinks:  []BacklinkSource{{Path: "Projects/Plan.md", Offset: 42, Count: 2}},
	}

	model := ProjectViewModel(input)
	if model.Title != "Properties" || model.DocumentType != "note" || len(model.Fields) != 2 {
		t.Fatalf("base projection = %+v", model)
	}
	if model.Fields[0].Kind != document.KindList || len(model.Fields[0].Tags) != 2 || !model.Fields[1].CanMoveUp {
		t.Fatalf("field projection = %+v", model.Fields)
	}
	if model.MoreCount != 2 || len(model.Summary) != 5 {
		t.Fatalf("summary projection = %d fields, MoreCount=%d", len(model.Summary), model.MoreCount)
	}
	if len(model.SystemFields) != 1 || model.SystemFields[0].Key != "system-path" {
		t.Fatalf("system fields = %+v", model.SystemFields)
	}
	if len(model.HiddenFields) != 1 || model.HiddenFields[0].Key != "system-last-opened" {
		t.Fatalf("last-opened field = %+v", model.HiddenFields)
	}
	if model.BacklinkCount != 1 || model.Backlinks[0].Label != "Plan" || model.Backlinks[0].Offset != 42 {
		t.Fatalf("backlinks = %+v count=%d", model.Backlinks, model.BacklinkCount)
	}
}

func TestProjectViewModelStopsAtProjectionError(t *testing.T) {
	model := ProjectViewModel(ProjectionInput{Title: "Properties", Error: "invalid frontmatter"})
	if model.Error != "invalid frontmatter" || len(model.Fields) != 0 || len(model.Backlinks) != 0 {
		t.Fatalf("error projection = %+v", model)
	}
}

func TestProjectFieldKeepsAuthoredNumberAndCheckboxSpelling(t *testing.T) {
	model := ProjectViewModel(ProjectionInput{
		Title: "Properties",
		Projection: document.PropertyProjection{Visible: []document.Property{
			{Key: "amount", Kind: document.KindNumber, Text: "1.50", Number: 1.5, Editable: true},
			{Key: "enabled", Kind: document.KindCheckbox, Text: "TRUE", Bool: true, Editable: true},
			{Key: "count", Kind: document.KindNumber, Number: 2, Editable: true},
		}},
	})
	fields := make(map[string]Field, len(model.Fields))
	for _, field := range model.Fields {
		fields[field.Key] = field
	}
	for _, tc := range []struct{ key, value, displayValue string }{
		{"amount", "1.50", "1.50"},
		{"enabled", "TRUE", "TRUE"},
		{"count", "2", "2"},
	} {
		field, ok := fields[tc.key]
		if !ok {
			t.Fatalf("%s missing from the projection: %+v", tc.key, model.Fields)
		}
		if field.Value != tc.value || field.DisplayValue != tc.displayValue {
			t.Errorf("%s = value %q display %q, want %q/%q", tc.key, field.Value, field.DisplayValue, tc.value, tc.displayValue)
		}
	}
}

// TestProjectFieldKeepsSelectAndUnknownKinds: the field carries the document
// model's kind unchanged. A select used to collapse to text here, which hid
// the difference from the writer; an unknown kind stays the read-only
// structure signal instead.
func TestProjectFieldKeepsSelectAndUnknownKinds(t *testing.T) {
	model := ProjectViewModel(ProjectionInput{
		Title: "Properties",
		Projection: document.PropertyProjection{Visible: []document.Property{
			{Key: "status", Kind: document.KindSelect, Text: "draft", Editable: true},
			{Key: "config", Kind: document.KindUnknown},
		}},
	})
	if len(model.Fields) != 2 {
		t.Fatalf("fields = %+v", model.Fields)
	}
	if got := model.Fields[0].Kind; got != document.KindSelect {
		t.Errorf("select field kind = %v, want %v", got, document.KindSelect)
	}
	if got := model.Fields[1].Kind; got != document.KindUnknown {
		t.Errorf("unknown field kind = %v, want %v", got, document.KindUnknown)
	}
}

// TestProjectMediaViewModelOwnsTheMediaRows: the media projection is its own
// per-type model. It carries the file facts, no frontmatter fields and no
// editable rows, and marks itself so the header does not offer note commands.
func TestProjectMediaViewModelOwnsTheMediaRows(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	model := ProjectMediaViewModel(MediaProjectionInput{
		Title:        "Media",
		DocumentType: "Media",
		Facts: MediaFacts{
			Path: "/vault/Attachments/landscape.webp", Width: 1600, Height: 900,
			Format: "webp", Size: 2 * 1024 * 1024, CreatedAt: created,
		},
		Backlinks: []BacklinkSource{{Path: "Home.md", Offset: 4, Count: 1}},
	})
	if !model.Media || model.Title != "Media" || model.DocumentType != "Media" {
		t.Fatalf("media model = %+v", model)
	}
	keys := make(map[string]Field, len(model.Fields))
	for _, field := range model.Fields {
		keys[field.Key] = field
		if field.Editable || field.CanPin || field.CanHide || field.CanReorder {
			t.Errorf("row %q is editable; a media document has no frontmatter", field.Key)
		}
		if field.Icon == "" {
			t.Errorf("row %q has no registered mark", field.Key)
		}
	}
	for _, key := range []string{"media-name", "media-dimensions", "media-format", "media-size", "media-created", "media-path"} {
		if _, ok := keys[key]; !ok {
			t.Errorf("media projection is missing %q: %+v", key, model.Fields)
		}
	}
	for _, noteKey := range []string{"type", "tags", "aliases", "status"} {
		if _, ok := keys[noteKey]; ok {
			t.Errorf("media projection leaked note field %q", noteKey)
		}
	}
	if got := keys["media-dimensions"].DisplayValue; got != "1600 × 900" {
		t.Errorf("dimensions = %q, want 1600 × 900", got)
	}
	if got := keys["media-format"].DisplayValue; got != "WEBP" {
		t.Errorf("format = %q, want WEBP", got)
	}
	if got := keys["media-size"].DisplayValue; got != "2.0 MB" {
		t.Errorf("size = %q, want 2.0 MB", got)
	}
	if model.BacklinkCount != 1 || model.Backlinks[0].Label != "Home" {
		t.Errorf("media backlinks = %+v count=%d", model.Backlinks, model.BacklinkCount)
	}
	if len(model.HiddenFields) != 0 || len(model.SystemFields) != 0 || len(model.Summary) != 0 {
		t.Errorf("media projection gained note groups: hidden=%v system=%v summary=%v",
			model.HiddenFields, model.SystemFields, model.Summary)
	}
}
