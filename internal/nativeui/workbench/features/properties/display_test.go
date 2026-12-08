package properties

import (
	"testing"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

func TestDisplayPropertyValueMatchesLegacyFormatting(t *testing.T) {
	cases := []struct {
		name     string
		property document.Property
		want     string
	}{
		{"default note type", document.Property{Key: "type", Kind: document.KindText, Text: "note"}, i18n.PropertyDefaultNoteType()},
		{"custom type", document.Property{Key: "type", Kind: document.KindText, Text: "journal"}, "journal"},
		{"draft status", document.Property{Key: "status", Kind: document.KindText, Text: "draft"}, i18n.PropertyStatusDraft()},
		{"done status", document.Property{Key: "status", Kind: document.KindText, Text: "done"}, i18n.PropertyStatusDone()},
		{"in progress status", document.Property{Key: "status", Kind: document.KindText, Text: "in_progress"}, i18n.PropertyStatusInProgress()},
		{"other status", document.Property{Key: "status", Kind: document.KindText, Text: "blocked"}, "blocked"},
		{"date key", document.Property{Key: "created_at", Kind: document.KindText, Text: "2026-01-02"}, formatDateValue("2026-01-02")},
		{"date kind", document.Property{Key: "due", Kind: document.KindDate, Text: "2026-01-02"}, formatDateValue("2026-01-02")},
		{"structure", document.Property{Key: "config", Kind: document.KindUnknown}, i18n.PropertyStructureSourceOnly()},
		{"plain text", document.Property{Key: "custom", Kind: document.KindText, Text: "  hello  "}, "hello"},
		{"list", document.Property{Key: "tags", Kind: document.KindList, List: []string{"one", "two"}}, "one, two"},
		{"authored number", document.Property{Key: "amount", Kind: document.KindNumber, Text: "1.50", Number: 1.5}, "1.50"},
		{"normalized number fallback", document.Property{Key: "amount", Kind: document.KindNumber, Number: 1.5}, "1.5"},
		{"authored checkbox", document.Property{Key: "enabled", Kind: document.KindCheckbox, Text: "TRUE", Bool: true}, "TRUE"},
		{"normalized checkbox fallback", document.Property{Key: "enabled", Kind: document.KindCheckbox, Bool: true}, "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := displayPropertyValue(tc.property); got != tc.want {
				t.Errorf("displayPropertyValue(%+v) = %q, want %q", tc.property, got, tc.want)
			}
		})
	}
}

func TestIsDatePropertyUsesCanonicalKeys(t *testing.T) {
	for _, key := range []string{"date", "created", "created_at", "updated", "last opened date", " due "} {
		want := key != " due "
		if got := isDateProperty(key); got != want {
			t.Errorf("isDateProperty(%q) = %v, want %v", key, got, want)
		}
	}
	if got := formatDateValue("  not a date "); got != "not a date" {
		t.Errorf("formatDateValue(invalid) = %q, want the trimmed source", got)
	}
}
