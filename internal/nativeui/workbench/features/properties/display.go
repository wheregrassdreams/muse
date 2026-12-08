package properties

import (
	"strings"
	"time"

	"github.com/wheregrassdreams/tarn/document"
	notedate "github.com/wheregrassdreams/tarn/document/date"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// displayPropertyValue formats a presentable value derived from a property.
// The authored spelling is kept for text, date, and list values; type and
// status get their localized labels, and a structure keeps the source-only
// marker because it has no lossless flat representation.
func displayPropertyValue(property document.Property) string {
	if property.Kind == document.KindUnknown {
		return i18n.PropertyStructureSourceOnly()
	}
	value := strings.TrimSpace(displayPropertyText(property))
	switch document.CanonicalPropertyKey(property.Key) {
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
	if property.Kind == document.KindDate || isDateProperty(property.Key) {
		return formatDateValue(value)
	}
	return value
}

// isDateProperty reports the semantic keys whose values are dates and are
// rendered with the shared date formatter.
func isDateProperty(key string) bool {
	switch document.CanonicalPropertyKey(key) {
	case "date", "created_at", "updated_at", "last_opened":
		return true
	default:
		return false
	}
}

// formatDateValue renders a date or date-time literal with the shared date
// format. An unparsable value is returned trimmed, unchanged.
func formatDateValue(value string) string {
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

// displayPropertyText returns the authored text the display layer formats.
// Lists keep their joined spelling, matching the parsed field's Value.
func displayPropertyText(property document.Property) string {
	if property.Kind == document.KindList || (property.Kind == document.KindSelect && len(property.List) > 0) {
		return strings.Join(property.List, ", ")
	}
	if property.Kind == document.KindNumber || property.Kind == document.KindCheckbox {
		if strings.TrimSpace(property.Text) != "" {
			return property.Text
		}
		return property.DisplayValue()
	}
	return property.Text
}
