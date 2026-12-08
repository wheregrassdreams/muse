package document

import (
	"errors"
	"strings"

	"github.com/wheregrassdreams/tarn/document/frontmatter"
)

// PropertiesSnapshot is the read-only data facts for the properties panel.
// Properties is empty when the source has no frontmatter or the frontmatter is
// malformed; Error carries the same message the panel previously showed. Body
// is the source after the frontmatter block, and Facts are the detached text
// and file facts the system rows render.
type PropertiesSnapshot struct {
	Properties PropertySet
	YAMLSource string
	Valid      bool
	Error      string
	Body       string
	Facts      InspectorSnapshot
}

// ParseErr reports why the source's frontmatter did not parse. A valid
// snapshot returns nil, so callers can branch on the error instead of keeping
// Valid and Error in sync. An invalid snapshot with no message still returns a
// non-nil error: that state previously could not distinguish itself from a
// valid one.
func (s PropertiesSnapshot) ParseErr() error {
	if s.Valid {
		return nil
	}
	if strings.TrimSpace(s.Error) == "" {
		return errors.New("invalid frontmatter")
	}
	return errors.New(s.Error)
}

// InspectProperties parses a source into the UI-facing property model without
// reading file metadata. It is the property-only entry point; callers that also
// need the body and file facts use InspectDocument so the source parses once.
func InspectProperties(source string) PropertiesSnapshot {
	return InspectDocument(source, "", nil)
}

// InspectDocument centralizes source parsing and metadata reads for document
// inspection. One frontmatter parse supplies the authored properties, the
// authored YAML block, the body after the frontmatter, and the detached facts
// the properties panel and status rows show.
func InspectDocument(source, path string, reader MetadataReader) PropertiesSnapshot {
	parsed := frontmatter.Parse(source)
	body := source
	if parsed.Err == nil && parsed.End > 0 && parsed.End <= len(body) {
		body = body[parsed.End:]
	}
	snapshot := PropertiesSnapshot{
		Properties: parsed.Properties(),
		YAMLSource: frontmatter.YAMLSource(source),
		Valid:      parsed.Err == nil,
		Body:       body,
		Facts:      Inspect(source, body, path, reader),
	}
	if parsed.Err != nil {
		snapshot.Error = parsed.Err.Error()
	}
	return snapshot
}

// ValidFrontmatter reports whether the source's frontmatter parses without an
// error. A document without a frontmatter block is valid.
func ValidFrontmatter(source string) bool {
	return frontmatter.Parse(source).Err == nil
}

// DocumentTitle derives the display title from the first body H1, falling back
// to the file name.
func DocumentTitle(source, path string) string {
	return frontmatter.Title(source, path)
}

// TextStatistics is a backend-neutral projection of text facts used by the
// status bar and document inspector.
type TextStatistics struct {
	Characters int
	Words      int
	Lines      int
}

// AnalyzeText computes the application's text-counting convention: Unicode
// runes excluding whitespace for Characters, Fields for Words, and newline
// separators plus one for Lines.
func AnalyzeText(source string) TextStatistics {
	statistics := TextStatistics{Lines: strings.Count(source, "\n") + 1, Words: len(strings.Fields(source))}
	for _, r := range source {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			continue
		}
		statistics.Characters++
	}
	return statistics
}

// InspectorSnapshot collects the data facts for the document properties UI.
// The caller supplies bodySource because frontmatter parsing and range policy
// belong to the document format adapter.
type InspectorSnapshot struct {
	Text        TextStatistics
	BodyWords   int
	Metadata    FileMetadata
	HasMetadata bool
}

// Inspect collects the detached text and file facts for a document from an
// already-separated body. Callers that also need properties use
// InspectDocument, which parses once and supplies the body.
func Inspect(source, bodySource, path string, reader MetadataReader) InspectorSnapshot {
	snapshot := InspectorSnapshot{
		Text:      AnalyzeText(source),
		BodyWords: len(strings.Fields(bodySource)),
	}
	if reader != nil {
		if metadata, err := reader.ReadMetadata(path); err == nil {
			snapshot.Metadata = metadata
			snapshot.HasMetadata = true
		}
	}
	return snapshot
}
