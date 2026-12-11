package properties

import (
	"sort"
	"strings"

	doctypes "github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/document"
)

// PropertyPreference contains backend-neutral per-property presentation
// choices consumed by the document properties policy. Persistence and UI
// schemas live outside document/doctypes.
type PropertyPreference struct {
	Pinned bool
	Hidden bool
	Order  int
}

// PropertyProjection applies document-property policy without producing a UI
// view model. The caller remains responsible for labels, localized display
// fields, controls, and converting these groups into presentation doctypes.
type PropertyProjection struct {
	Core    []document.Property
	Ordered []document.Property
	Visible []document.Property
	Hidden  []document.Property
	Summary []document.Property
}

// coreProperty describes one projected core property. An authored property
// replaces the synthesized value while keeping its own spelling.
type coreProperty struct {
	key      string
	kind     doctypes.PropertyKind
	fallback string
}

var coreProperties = []coreProperty{
	{key: "type", kind: doctypes.KindText, fallback: "note"},
	{key: "tags", kind: doctypes.KindList},
	{key: "aliases", kind: doctypes.KindList},
	{key: "created_at", kind: doctypes.KindDate},
	{key: "updated_at", kind: doctypes.KindDate},
}

// ProjectProperties selects core properties, applies the default/user
// ordering, groups secondary or hidden properties, and derives compact-summary
// properties. Preferences are keyed by authored property name to preserve
// existing settings. Every returned property owns its list, so callers can
// mutate projections without changing the set or each other.
func ProjectProperties(properties document.PropertySet, preferences map[string]PropertyPreference) PropertyProjection {
	authored := properties.All()
	projection := PropertyProjection{
		Core:    corePropertiesOf(authored),
		Ordered: cloneProperties(authored),
	}
	sort.SliceStable(projection.Ordered, func(i, j int) bool {
		left, right := projection.Ordered[i], projection.Ordered[j]
		leftPreference, rightPreference := preferences[left.Key], preferences[right.Key]
		if leftPreference.Pinned != rightPreference.Pinned {
			return leftPreference.Pinned
		}
		leftHasOrder, rightHasOrder := leftPreference.Order > 0, rightPreference.Order > 0
		if leftHasOrder != rightHasOrder {
			return leftHasOrder
		}
		if leftHasOrder && leftPreference.Order != rightPreference.Order {
			return leftPreference.Order < rightPreference.Order
		}
		if !leftHasOrder {
			leftRank, rightRank := propertyDefaultRank(left.Key), propertyDefaultRank(right.Key)
			if leftRank != rightRank {
				return leftRank < rightRank
			}
		}
		return false
	})

	for _, property := range projection.Core {
		if propertyIsHidden(property.Key, preferences) {
			projection.Hidden = append(projection.Hidden, property.Clone())
		} else {
			projection.Visible = append(projection.Visible, property.Clone())
		}
	}
	for _, property := range projection.Ordered {
		if doctypes.OmitFromSummary(property.Key) || doctypes.IsCoreProperty(property.Key) {
			continue
		}
		if propertyIsHidden(property.Key, preferences) {
			projection.Hidden = append(projection.Hidden, property.Clone())
		} else {
			projection.Visible = append(projection.Visible, property.Clone())
		}
	}
	for _, property := range projection.Ordered {
		preference := preferences[property.Key]
		if doctypes.OmitFromSummary(property.Key) || strings.EqualFold(property.Key, "type") || preference.Hidden {
			continue
		}
		if doctypes.IsSecondaryProperty(property.Key) && !preference.Pinned {
			continue
		}
		if !propertyIsStructure(property) && propertyValueEmpty(property) {
			continue
		}
		projection.Summary = append(projection.Summary, property.Clone())
	}
	return projection
}

// corePropertiesOf projects the schema keys in stable order. Missing type has
// the read-only presentation fallback "note"; it is not written to source
// here. Creation and update timestamps are managed by document lifecycle
// operations. An authored key keeps its spelling, and managed keys stay
// read-only even when the authored field was editable.
func corePropertiesOf(authored []document.Property) []document.Property {
	out := make([]document.Property, 0, len(coreProperties))
	for _, core := range coreProperties {
		property := document.Property{
			Key:      core.key,
			Kind:     core.kind,
			Editable: !doctypes.IsManagedProperty(core.key),
		}
		for _, existing := range authored {
			if doctypes.CanonicalPropertyKey(existing.Key) == core.key {
				property = existing.Clone()
				break
			}
		}
		if core.fallback != "" && propertyValueEmpty(property) {
			property.Text = core.fallback
		}
		if doctypes.IsManagedProperty(property.Key) {
			property.Editable = false
		}
		out = append(out, property)
	}
	return out
}

func propertyIsHidden(key string, preferences map[string]PropertyPreference) bool {
	return preferences[key].Hidden || doctypes.IsSecondaryProperty(key)
}

func propertyDefaultRank(key string) int {
	switch strings.ToLower(key) {
	case "tags":
		return 0
	case "status":
		return 1
	case "date":
		return 2
	case "aliases":
		return 3
	default:
		return 10
	}
}

// propertyIsStructure reports the modeled form of an authored mapping or
// alias. doctypes.KindUnknown is the only structure signal the property model keeps.
func propertyIsStructure(property document.Property) bool {
	return property.Kind == doctypes.KindUnknown
}

// propertyValueEmpty mirrors the parsed field's empty-value rule: an empty
// list or empty authored text. Numbers and checkboxes always render, so a zero
// value is not empty.
func propertyValueEmpty(property document.Property) bool {
	switch property.Kind {
	case doctypes.KindList, doctypes.KindSelect:
		return len(property.List) == 0 && strings.TrimSpace(property.Text) == ""
	case doctypes.KindNumber, doctypes.KindCheckbox:
		return false
	default:
		return strings.TrimSpace(property.Text) == ""
	}
}

// cloneProperties returns independent copies of values and their lists.
func cloneProperties(properties []document.Property) []document.Property {
	if properties == nil {
		return nil
	}
	out := make([]document.Property, len(properties))
	for i, property := range properties {
		out[i] = property.Clone()
	}
	return out
}
