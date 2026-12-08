package properties

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"muse/document/frontmatter"
	"muse/locales"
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
	Projection   frontmatter.InspectorProjection
	Preferences  map[string]FieldPreference
	System       []SystemProperty
	LastOpened   string
	Backlinks    []BacklinkSource
}

// ProjectViewModel converts a domain projection into display-ready panel
// fields. Frontmatter parsing and grouping policy remain owned by
// document/frontmatter; this package owns labels, value formatting, field
// capabilities, summary sizing, and the final presentation shape.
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
			Key: "system-last-opened", Label: locales.PropertyLastOpenedDate(), Value: input.LastOpened,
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
	add("media-name", locales.PropertyFileName(), filepath.Base(facts.Path), "file-text", Text)
	if facts.Width > 0 && facts.Height > 0 {
		add("media-dimensions", locales.PropertyDimensions(),
			fmt.Sprintf("%d × %d", facts.Width, facts.Height), "image", Text)
	}
	add("media-format", locales.PropertyFormat(), strings.ToUpper(facts.Format), "file", Text)
	if facts.Size > 0 {
		add("media-size", locales.PropertyFileSize(), formatSize(facts.Size), "file", Text)
	}
	if !facts.CreatedAt.IsZero() {
		add("media-created", locales.PropertyCreationDate(),
			locales.PropertyDateTime(facts.CreatedAt.Local()), "calendar", Date)
	}
	add("media-path", locales.PropertyPath(), facts.Path, "folder", Text)
	for _, source := range input.Backlinks {
		model.Backlinks = append(model.Backlinks, Backlink{
			Path: source.Path, Label: backlinkLabel(source.Path), Offset: source.Offset, Count: source.Count,
		})
	}
	model.BacklinkCount = len(model.Backlinks)
	return model
}

func projectField(field frontmatter.Field, preference FieldPreference) Field {
	core := frontmatter.IsCoreKey(field.Key)
	projected := Field{
		Key: field.Key, Label: propertyLabel(field.Key), Value: field.Value,
		DisplayValue: frontmatter.DisplayValue(field), Kind: fieldKind(field.Kind),
		Editable: field.Editable, Removable: field.Editable && !core,
		Pinned: preference.Pinned, Hidden: preference.Hidden,
		CanPin: field.Editable, CanHide: field.Editable,
		CanReorder: field.Editable && !core,
	}
	if field.Kind == "list" {
		for _, tag := range strings.Split(field.Value, ",") {
			if tag = strings.TrimSpace(tag); tag != "" {
				projected.Tags = append(projected.Tags, tag)
			}
		}
	}
	return projected
}

func fieldKind(kind string) FieldKind {
	switch kind {
	case "list":
		return List
	case "bool":
		return Boolean
	case "number":
		return Number
	case "date":
		return Date
	case "structure":
		return Structure
	default:
		return Text
	}
}

func moveCapabilities(fields []frontmatter.Field, preferences map[string]FieldPreference) (map[string]bool, map[string]bool) {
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
	switch frontmatter.CanonicalKey(key) {
	case "type":
		return locales.PropertyTypeFieldLabel()
	case "tags":
		return locales.PropertyTagsFieldLabel()
	case "created_at":
		return locales.PropertyCreationDate()
	case "updated_at":
		return locales.PropertyModifiedDate()
	case "last_opened":
		return locales.PropertyLastOpenedDate()
	case "status":
		return locales.PropertyStatusFieldLabel()
	case "aliases":
		return locales.PropertyAliasesFieldLabel()
	case "date":
		return locales.PropertyDateFieldLabel()
	default:
		return key
	}
}

func systemPropertyLabel(key string) string {
	switch key {
	case SystemPropertyFileName:
		return locales.PropertyFileName()
	case SystemPropertyPath:
		return locales.PropertyPath()
	case SystemPropertyWordCount:
		return locales.PropertyWordCountLabel()
	case SystemPropertyCreatedAt:
		return locales.PropertyCreationDate()
	case SystemPropertyFileSize:
		return locales.PropertyFileSize()
	case SystemPropertyUpdatedAt:
		return locales.PropertyModifiedDate()
	default:
		return key
	}
}

func backlinkLabel(source string) string {
	return strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}
