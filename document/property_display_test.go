package document

import (
	"testing"

	"github.com/wheregrassdreams/tarn/internal/i18n"
)

func TestDisplayPropertyValueMatchesLegacyFormatting(t *testing.T) {
	cases := []struct {
		name     string
		property Property
		want     string
	}{
		{"default note type", Property{Key: "type", Kind: KindText, Text: "note"}, i18n.PropertyDefaultNoteType()},
		{"custom type", Property{Key: "type", Kind: KindText, Text: "journal"}, "journal"},
		{"draft status", Property{Key: "status", Kind: KindText, Text: "draft"}, i18n.PropertyStatusDraft()},
		{"done status", Property{Key: "status", Kind: KindText, Text: "done"}, i18n.PropertyStatusDone()},
		{"in progress status", Property{Key: "status", Kind: KindText, Text: "in_progress"}, i18n.PropertyStatusInProgress()},
		{"other status", Property{Key: "status", Kind: KindText, Text: "blocked"}, "blocked"},
		{"date key", Property{Key: "created_at", Kind: KindText, Text: "2026-01-02"}, FormatDateValue("2026-01-02")},
		{"date kind", Property{Key: "due", Kind: KindDate, Text: "2026-01-02"}, FormatDateValue("2026-01-02")},
		{"structure", Property{Key: "config", Kind: KindUnknown}, i18n.PropertyStructureSourceOnly()},
		{"plain text", Property{Key: "custom", Kind: KindText, Text: "  hello  "}, "hello"},
		{"list", Property{Key: "tags", Kind: KindList, List: []string{"one", "two"}}, "one, two"},
		{"authored number", Property{Key: "amount", Kind: KindNumber, Text: "1.50", Number: 1.5}, "1.50"},
		{"normalized number fallback", Property{Key: "amount", Kind: KindNumber, Number: 1.5}, "1.5"},
		{"authored checkbox", Property{Key: "enabled", Kind: KindCheckbox, Text: "TRUE", Bool: true}, "TRUE"},
		{"normalized checkbox fallback", Property{Key: "enabled", Kind: KindCheckbox, Bool: true}, "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DisplayPropertyValue(tc.property); got != tc.want {
				t.Errorf("DisplayPropertyValue(%+v) = %q, want %q", tc.property, got, tc.want)
			}
		})
	}
}

func TestIsDatePropertyUsesCanonicalKeys(t *testing.T) {
	for _, key := range []string{"date", "created", "created_at", "updated", "last opened date", " due "} {
		want := key != " due "
		if got := IsDateProperty(key); got != want {
			t.Errorf("IsDateProperty(%q) = %v, want %v", key, got, want)
		}
	}
	if got := FormatDateValue("  not a date "); got != "not a date" {
		t.Errorf("FormatDateValue(invalid) = %q, want the trimmed source", got)
	}
}
