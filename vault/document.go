package vault

import (
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/document/types"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultlinks "github.com/wheregrassdreams/tarn/vault/links"
)

// Document is the one public business entity for a vault note. The index
// record behind it is storage: callers project this value instead of reading
// the index directly. Source is the complete source snapshot; UI surfaces
// should prefer Body for display, while the editor and migration use cases may
// consume Source. Properties are parsed once at index time, and Links is a
// detached copy.
type Document struct {
	Path, Title string
	Type        types.NoteType
	Properties  document.PropertySet
	// Source is the full Markdown source. Editor and migration use cases may
	// consume it; read-only UI surfaces use Body.
	Source               string
	Links                []vaultlinks.Link
	CreatedAt, UpdatedAt string
	Archived             bool
	Revision             document.Revision
	bodyStart            int
}

// Body returns the Markdown body without a leading YAML frontmatter block. A
// document without frontmatter, or an out-of-range offset, falls back to the
// whole source so a malformed record never truncates what the user sees.
func (d Document) Body() string {
	if d.bodyStart > 0 && d.bodyStart <= len(d.Source) {
		return d.Source[d.bodyStart:]
	}
	return d.Source
}

// documentFromRecord projects one index storage record onto the public
// business entity. Pointer-free strings are immutable, so only the property
// set and the links slice need a deep copy.
func documentFromRecord(r vaultindex.Record) Document {
	noteType := types.NoteType(r.Type)
	if noteType == "" {
		noteType = types.DefaultNoteType
	}
	return Document{
		Path:       r.Path,
		Title:      r.Title,
		Type:       noteType,
		Properties: r.Properties.Clone(),
		Source:     r.Source,
		Links:      append([]vaultlinks.Link(nil), r.Links...),
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
		Archived:   r.Archived,
		Revision:   r.Revision,
		bodyStart:  r.BodyStart,
	}
}
