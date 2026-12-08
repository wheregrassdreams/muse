package frontmatter

import (
	"strconv"
	"strings"

	"github.com/wheregrassdreams/tarn/document/types"
)

// Properties projects the parsed fields onto the UI-visible property model.
// It does not change Parse's output. Text, select, date, number and checkbox
// values keep the authored spelling; dates are not converted to time.Time
// here, and a numeric or boolean scalar also carries its parsed value. A
// structure (mapping or alias) has no lossless flat value, so it is kept as
// KindUnknown with Text holding the source value when one exists; the
// properties panel still shows its "source only" row, and the presentation
// layer decides how to draw an Unknown property. A malformed document yields
// an empty set.
func (d Parsed) Properties() types.PropertySet {
	var set types.PropertySet
	if d.Err != nil {
		return set
	}
	for i, field := range d.Fields {
		kind := types.ParsePropertyKind(field.Kind)
		property := types.Property{Key: field.Key, Kind: kind, Editable: field.Editable}
		switch kind {
		case types.KindList:
			property.List = d.listValue(i, field)
		case types.KindNumber:
			property.Text = field.Value
			number, err := strconv.ParseFloat(strings.TrimSpace(field.Value), 64)
			if err != nil {
				property.Kind = types.KindText
				property.Text = field.Value
				break
			}
			property.Number = number
		case types.KindCheckbox:
			property.Text = field.Value
			value, err := strconv.ParseBool(strings.TrimSpace(field.Value))
			if err != nil {
				property.Kind = types.KindText
				property.Text = field.Value
				break
			}
			property.Bool = value
		default:
			// Text, Date, Select and Unknown all keep their authored value.
			property.Text = field.Value
		}
		set.Set(property)
	}
	return set
}

// listValue keeps list items exact when the YAML node is available. Field
// joins list items with ", " for display, which would split an authored item
// such as "two, three"; a manually constructed Parsed has no node, so it falls
// back to that joined spelling.
func (d Parsed) listValue(index int, field Field) []string {
	if d.root != nil && index*2+1 < len(d.root.Content) {
		if values := metadataList(d.root.Content[index*2+1]); values != nil {
			return values
		}
		return nil
	}
	var values []string
	for _, item := range strings.Split(field.Value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			values = append(values, item)
		}
	}
	return values
}
