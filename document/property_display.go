package document

import (
	"strings"
	"time"

	notedate "github.com/wheregrassdreams/tarn/document/date"
	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// DisplayPropertyValue formats a presentable value derived from a property.
// The authored spelling is kept for text, date, and list values; type and
// status get their localized labels, and a structure keeps the source-only
// marker because it has no lossless flat representation.
func DisplayPropertyValue(property Property) string {
	if propertyIsStructure(property) {
		return i18n.PropertyStructureSourceOnly()
	}
	value := strings.TrimSpace(propertyDisplayText(property))
	switch types.CanonicalPropertyKey(property.Key) {
	case "type":
		if strings.EqualFold(value, "note") {
			return i18n.PropertyDefaultNoteType()
		}
	case "status":
		switch strings.ToLower(value) {
		case "draft":
			return i18n.PropertyStatusDraft()
		case "done":
			return i18n.PropertyStatusDone()
		case "in_progress":
			return i18n.PropertyStatusInProgress()
		}
	}
	if property.Kind == KindDate || IsDateProperty(property.Key) {
		return FormatDateValue(value)
	}
	return value
}

// IsDateProperty reports the semantic keys whose values are dates and are
// rendered with the shared date formatter.
func IsDateProperty(key string) bool {
	switch types.CanonicalPropertyKey(key) {
	case "date", "created_at", "updated_at", "last_opened":
		return true
	default:
		return false
	}
}

// FormatDateValue renders a date or date-time literal with the shared date
// format. An unparsable value is returned trimmed, unchanged.
func FormatDateValue(value string) string {
	parsed, precision, err := notedate.Parse(value)
	if err != nil {
		return strings.TrimSpace(value)
	}
	if precision == notedate.Date {
		year, month, day := parsed.Date()
		return i18n.PropertyDate(time.Date(year, month, day, 0, 0, 0, 0, time.Local))
	}
	return i18n.PropertyDateTime(parsed.In(time.Local))
}

// propertyDisplayText returns the authored text the display layer formats.
// Lists keep their joined spelling, matching the parsed field's Value.
func propertyDisplayText(property Property) string {
	if property.Kind == KindList || (property.Kind == KindSelect && len(property.List) > 0) {
		return strings.Join(property.List, ", ")
	}
	if property.Kind == KindNumber || property.Kind == KindCheckbox {
		if strings.TrimSpace(property.Text) != "" {
			return property.Text
		}
		return property.DisplayValue()
	}
	return property.Text
}
