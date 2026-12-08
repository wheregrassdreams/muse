package properties

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// DocumentKind is what a projection describes. The panel renders the model it
// receives; the host picks the projector from the registered document type, so
// the view never branches on a path or an extension.
type DocumentKind uint8

const (
	NoDocument DocumentKind = iota
	NoteDocument
	MediaDocument
)

// FieldPreference is the presentation-relevant subset of persisted property
// preferences. The host loads and saves the complete preference record.
type FieldPreference struct {
	Pinned bool
	Hidden bool
	Order  int
}

// SystemProperty is a host-collected system value. The panel supplies its
// localized label and turns it into a display field.
type SystemProperty struct {
	Key, Value string
}

const (
	SystemPropertyFileName  = "file-name"
	SystemPropertyPath      = "path"
	SystemPropertyWordCount = "word-count"
	SystemPropertyCreatedAt = "created-at"
	SystemPropertyFileSize  = "file-size"
	SystemPropertyUpdatedAt = "updated-at"
)

// BacklinkSource is a host-collected reverse-link result. Label formatting is
// presentation policy and is applied by ProjectViewModel.
type BacklinkSource struct {
	Path   string
	Offset int
	Count  int
}

// ProjectionInput contains the document projection and system snapshots
// needed to build a complete properties-panel view model. It performs no I/O
// and does not retain caller-owned mutable state.
type ProjectionInput struct {
	Title        string
	Error        string
	DocumentType string
	Projection   document.PropertyProjection
	Preferences  map[string]FieldPreference
	System       []SystemProperty
	LastOpened   string
	Backlinks    []BacklinkSource
}

// ProjectViewModel converts a domain projection into display-ready panel
// fields. Property parsing and grouping policy remain owned by the document
// package; this package owns labels, value formatting, field capabilities,
// summary sizing, and the final presentation shape.
func ProjectViewModel(input ProjectionInput) ViewModel {
	model := ViewModel{Title: input.Title, Error: input.Error, DocumentType: input.DocumentType}
	if input.Error != "" {
		return model
	}

	moveUp, moveDown := moveCapabilities(input.Projection.Ordered, input.Preferences)
	for _, field := range input.Projection.Visible {
		model.Fields = append(model.Fields, projectField(field, input.Preferences[field.Key]))
	}
	for _, field := range input.Projection.Hidden {
		model.HiddenFields = append(model.HiddenFields, projectField(field, input.Preferences[field.Key]))
	}
	for i := range model.Fields {
		field := &model.Fields[i]
		if field.CanReorder {
			field.CanMoveUp, field.CanMoveDown = moveUp[field.Key], moveDown[field.Key]
		}
	}
	for i := range model.HiddenFields {
		field := &model.HiddenFields[i]
		if field.CanReorder {
			field.CanMoveUp, field.CanMoveDown = moveUp[field.Key], moveDown[field.Key]
		}
	}
	for i, field := range input.Projection.Summary {
		if i >= 5 {
			break
		}
		model.Summary = append(model.Summary, projectField(field, input.Preferences[field.Key]))
	}
	if len(input.Projection.Summary) > 4 {
		model.MoreCount = len(input.Projection.Summary) - 4
	}
	for _, system := range input.System {
		if system.Key == SystemPropertyCreatedAt || system.Key == SystemPropertyUpdatedAt {
			continue
		}
		model.SystemFields = append(model.SystemFields, Field{
			Key: "system-" + system.Key, Label: systemPropertyLabel(system.Key),
			Value: system.Value, DisplayValue: system.Value, Kind: Text, System: true,
		})
	}
	if input.LastOpened != "" {
		model.HiddenFields = append(model.HiddenFields, Field{
			Key: "system-last-opened", Label: i18n.PropertyLastOpenedDate(), Value: input.LastOpened,
			DisplayValue: input.LastOpened, Kind: Date, System: true,
		})
	}
	for _, source := range input.Backlinks {
		model.Backlinks = append(model.Backlinks, Backlink{
			Path: source.Path, Label: backlinkLabel(source.Path), Offset: source.Offset, Count: source.Count,
		})
	}
	model.BacklinkCount = len(model.Backlinks)
	return model
}

// MediaFacts are the file facts a media document shows instead of frontmatter.
// Collection stays with the host; the projector owns labels, value formatting
// and row order.
type MediaFacts struct {
	Path          string
	Width, Height int
	Format        string
	Size          int64
	CreatedAt     time.Time
	ModifiedAt    time.Time
}

// MediaProjectionInput is a complete media projection: the document facts and
// its backlinks. A picture has no authored properties, so there is no
// Projection, no YAML source and no hidden field set.
type MediaProjectionInput struct {
	Title        string
	DocumentType string
	Facts        MediaFacts
	Backlinks    []BacklinkSource
}

// ProjectMediaViewModel builds the panel's media model. Every row is
// read-only: there is no frontmatter to reorder, pin or hide. The rows are the
// same 32 DIP row language as a note's, with the registered mark carried per
// field so the view never picks an icon from the document kind.
func ProjectMediaViewModel(input MediaProjectionInput) ViewModel {
	model := ViewModel{
		Title:        input.Title,
		DocumentType: input.DocumentType,
		Media:        true,
	}
	add := func(key, label, value, icon string, kind FieldKind) {
		if strings.TrimSpace(value) == "" {
			return
		}
		model.Fields = append(model.Fields, Field{
			Key: key, Label: label, Value: value, DisplayValue: value,
			Kind: kind, Icon: icon, System: true,
		})
	}
	facts := input.Facts
	add("media-name", i18n.PropertyFileName(), filepath.Base(facts.Path), "file-text", Text)
	if facts.Width > 0 && facts.Height > 0 {
		add("media-dimensions", i18n.PropertyDimensions(),
			fmt.Sprintf("%d × %d", facts.Width, facts.Height), "image", Text)
	}
	add("media-format", i18n.PropertyFormat(), strings.ToUpper(facts.Format), "file", Text)
	if facts.Size > 0 {
		add("media-size", i18n.PropertyFileSize(), formatSize(facts.Size), "file", Text)
	}
	if !facts.CreatedAt.IsZero() {
		add("media-created", i18n.PropertyCreationDate(),
			i18n.PropertyDateTime(facts.CreatedAt.Local()), "calendar", Date)
	}
	add("media-path", i18n.PropertyPath(), facts.Path, "folder", Text)
	for _, source := range input.Backlinks {
		model.Backlinks = append(model.Backlinks, Backlink{
			Path: source.Path, Label: backlinkLabel(source.Path), Offset: source.Offset, Count: source.Count,
		})
	}
	model.BacklinkCount = len(model.Backlinks)
	return model
}

func projectField(property document.Property, preference FieldPreference) Field {
	core := document.IsCoreProperty(property.Key)
	projected := Field{
		Key: property.Key, Label: propertyLabel(property.Key), Value: authoredValue(property),
		DisplayValue: document.DisplayPropertyValue(property), Kind: fieldKind(property.Kind),
		Editable: property.Editable, Removable: property.Editable && !core,
		Pinned: preference.Pinned, Hidden: preference.Hidden,
		CanPin: property.Editable, CanHide: property.Editable,
		CanReorder: property.Editable && !core,
	}
	if property.Kind == document.KindList {
		projected.Tags = append(projected.Tags, property.List...)
	}
	return projected
}

// authoredValue keeps the value the author wrote rather than its localized
// display form: a list is joined for the single-line row, and a numeric or
// boolean scalar keeps its authored spelling when the source carried one.
func authoredValue(property document.Property) string {
	switch property.Kind {
	case document.KindList:
		return strings.Join(property.List, ", ")
	case document.KindNumber, document.KindCheckbox:
		if strings.TrimSpace(property.Text) != "" {
			return property.Text
		}
		return property.DisplayValue()
	default:
		return property.Text
	}
}

func fieldKind(kind document.PropertyKind) FieldKind {
	switch kind {
	case document.KindList:
		return List
	case document.KindCheckbox:
		return Boolean
	case document.KindNumber:
		return Number
	case document.KindDate:
		return Date
	case document.KindUnknown:
		return Structure
	default:
		return Text
	}
}

func moveCapabilities(fields []document.Property, preferences map[string]FieldPreference) (map[string]bool, map[string]bool) {
	moveUp := make(map[string]bool, len(fields))
	moveDown := make(map[string]bool, len(fields))
	for i, field := range fields {
		if i > 0 && preferences[fields[i-1].Key].Pinned == preferences[field.Key].Pinned {
			moveUp[field.Key] = true
		}
		if i+1 < len(fields) && preferences[fields[i+1].Key].Pinned == preferences[field.Key].Pinned {
			moveDown[field.Key] = true
		}
	}
	return moveUp, moveDown
}

func propertyLabel(key string) string {
	switch document.CanonicalPropertyKey(key) {
	case "type":
		return i18n.PropertyTypeFieldLabel()
	case "tags":
		return i18n.PropertyTagsFieldLabel()
	case "created_at":
		return i18n.PropertyCreationDate()
	case "updated_at":
		return i18n.PropertyModifiedDate()
	case "last_opened":
		return i18n.PropertyLastOpenedDate()
	case "status":
		return i18n.PropertyStatusFieldLabel()
	case "aliases":
		return i18n.PropertyAliasesFieldLabel()
	case "date":
		return i18n.PropertyDateFieldLabel()
	default:
		return key
	}
}

func systemPropertyLabel(key string) string {
	switch key {
	case SystemPropertyFileName:
		return i18n.PropertyFileName()
	case SystemPropertyPath:
		return i18n.PropertyPath()
	case SystemPropertyWordCount:
		return i18n.PropertyWordCountLabel()
	case SystemPropertyCreatedAt:
		return i18n.PropertyCreationDate()
	case SystemPropertyFileSize:
		return i18n.PropertyFileSize()
	case SystemPropertyUpdatedAt:
		return i18n.PropertyModifiedDate()
	default:
		return key
	}
}

func backlinkLabel(source string) string {
	return strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}
