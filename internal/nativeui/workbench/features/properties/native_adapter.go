package properties

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	documentapp "github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"github.com/wheregrassdreams/tarn/document/types"
	"github.com/wheregrassdreams/tarn/internal/config"
	"github.com/wheregrassdreams/tarn/internal/i18n"
)

// NativePorts supplies the desktop-specific facts and typed workflow route
// needed to compose the properties feature. The feature owns projection and
// preference adaptation; document mutations remain application use cases.
type NativePorts struct {
	Configuration config.Repository
	CurrentPath   func() string
	Document      func() (path, source string)
	Metadata      documentapp.MetadataReader
	// MediaDimensions reads a media file's intrinsic size from its header. A
	// picture's dimensions are a document fact, not a decode: the host may
	// cache the answer.
	MediaDimensions func(path string) (width, height int, ok bool)
	Backlinks       func(path string) []BacklinkSource
	Route           ActionPort
	Invalidate      func()
}

type NativeAdapter struct{ ports NativePorts }

func NewNativeHost(ports NativePorts) *Host {
	adapter := &NativeAdapter{ports: ports}
	return NewHost(Ports{
		CurrentPath: ports.CurrentPath,
		Project:     adapter.Project,
		Preferences: adapter,
		Route:       ports.Route,
		Invalidate:  ports.Invalidate,
	})
}

func (a *NativeAdapter) Project(preferences map[string]FieldPreference) Projection {
	if a == nil || a.ports.Document == nil {
		return Projection{}
	}
	path, source := a.ports.Document()
	if path == "" {
		return Projection{}
	}
	// The registered type decides the projector. A picture is not “a note that
	// failed the Markdown test”; it is the media surface, and its facts are
	// filesystem facts rather than frontmatter.
	if tp := types.TypeOfPath(path); tp != nil && tp.Surface == types.MediaSurface {
		return a.projectMedia(path)
	}
	markdown := types.IsMarkdownPath(path)
	projection := Projection{Markdown: markdown, FrontmatterValid: true}
	if !markdown {
		projection.Model = ProjectViewModel(ProjectionInput{Title: i18n.PropertyTitle()})
		return projection
	}
	projection.Kind = NoteDocument

	snapshot := documentapp.InspectDocumentProperties(source, path, a.ports.Metadata)
	parsed := snapshot.Frontmatter
	projection.YAMLSource = snapshot.YAMLSource
	projection.FrontmatterValid = parsed.Err == nil
	input := ProjectionInput{Title: i18n.PropertyTitle(), Preferences: preferences}
	if parsed.Err != nil {
		input.Error = parsed.Err.Error()
		projection.Model = ProjectViewModel(input)
		return projection
	}
	frontmatterPreferences := make(map[string]frontmatter.FieldPreference, len(preferences))
	for key, preference := range preferences {
		frontmatterPreferences[key] = frontmatter.FieldPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	input.DocumentType = frontmatter.DocumentType(parsed)
	input.Projection = frontmatter.ProjectInspector(parsed.Fields, frontmatterPreferences)
	input.Projection.Summary = metadataHeaderFields(input.Projection.Summary, frontmatterPreferences)
	input.System = systemProperties(path, snapshot.Facts)
	if !frontmatter.HasField(parsed, "last_opened") {
		input.LastOpened = i18n.PropertyDateTime(time.Now())
	}
	if a.ports.Backlinks != nil {
		input.Backlinks = a.ports.Backlinks(path)
	}
	projection.Model = ProjectViewModel(input)
	return projection
}

func (a *NativeAdapter) projectMedia(path string) Projection {
	facts := MediaFacts{
		Path:   path,
		Format: strings.TrimPrefix(strings.ToUpper(filepath.Ext(path)), "."),
	}
	if a.ports.Metadata != nil {
		if metadata, err := a.ports.Metadata.ReadMetadata(path); err == nil {
			facts.Size = metadata.Size
			facts.CreatedAt = metadata.CreatedAt
			facts.ModifiedAt = metadata.ModifiedAt
		}
	} else if info, err := os.Stat(path); err == nil {
		// A fixture, or a host that wired its metadata reader after this port
		// was built, still gets the two facts a stat can answer. The modified
		// time stands in for creation rather than showing an empty row.
		facts.Size = info.Size()
		facts.CreatedAt = info.ModTime()
		facts.ModifiedAt = info.ModTime()
	}
	if a.ports.MediaDimensions != nil {
		if width, height, ok := a.ports.MediaDimensions(path); ok {
			facts.Width, facts.Height = width, height
		}
	}
	input := MediaProjectionInput{
		Title:        i18n.MediaDocumentType(),
		DocumentType: i18n.MediaDocumentType(),
		Facts:        facts,
	}
	if a.ports.Backlinks != nil {
		input.Backlinks = a.ports.Backlinks(path)
	}
	return Projection{
		Kind:             MediaDocument,
		FrontmatterValid: true,
		Model:            ProjectMediaViewModel(input),
	}
}

func metadataHeaderFields(fields []frontmatter.Field, preferences map[string]frontmatter.FieldPreference) []frontmatter.Field {
	selected := make([]frontmatter.Field, 0, len(fields))
	for _, field := range fields {
		if frontmatter.CanonicalKey(field.Key) == "tags" || preferences[field.Key].Pinned {
			selected = append(selected, field)
		}
	}
	return selected
}

func (a *NativeAdapter) Load(path string) (map[string]FieldPreference, error) {
	if a == nil || a.ports.Configuration == nil {
		return nil, ErrUnavailable
	}
	stored, err := a.ports.Configuration.LoadDocumentPropertyPreferences(path)
	if err != nil {
		return nil, err
	}
	fields := make(map[string]FieldPreference, len(stored.Fields))
	for key, preference := range stored.Fields {
		fields[key] = FieldPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	return fields, nil
}

func (a *NativeAdapter) Save(path string, fields map[string]FieldPreference) error {
	if a == nil || a.ports.Configuration == nil {
		return ErrUnavailable
	}
	stored := config.DocumentPropertyPreferences{Fields: make(map[string]config.FieldDisplayPreference, len(fields))}
	for key, preference := range fields {
		stored.Fields[key] = config.FieldDisplayPreference{Pinned: preference.Pinned, Hidden: preference.Hidden, Order: preference.Order}
	}
	return a.ports.Configuration.SaveDocumentPropertyPreferences(path, stored)
}

func systemProperties(path string, snapshot documentapp.InspectorSnapshot) []SystemProperty {
	properties := []SystemProperty{
		{Key: SystemPropertyFileName, Value: filepath.Base(path)},
		{Key: SystemPropertyPath, Value: path},
		{Key: SystemPropertyWordCount, Value: i18n.PropertyWordCount(snapshot.Text.Characters, snapshot.BodyWords)},
	}
	if snapshot.HasMetadata {
		metadata := snapshot.Metadata
		if !metadata.CreatedAt.IsZero() {
			properties = append(properties, SystemProperty{Key: SystemPropertyCreatedAt, Value: i18n.PropertyDateTime(metadata.CreatedAt.Local())})
		}
		properties = append(properties,
			SystemProperty{Key: SystemPropertyFileSize, Value: formatSize(metadata.Size)},
			SystemProperty{Key: SystemPropertyUpdatedAt, Value: i18n.PropertyDateTime(metadata.ModifiedAt.Local())},
		)
	}
	return properties
}

func formatSize(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	case size < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(size)/(1024*1024*1024))
	}
}
