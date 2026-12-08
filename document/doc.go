// Package document owns durable document identity, source, typed properties,
// revisions, and the save/merge lifecycle.
//
// It does not own the editor buffer, rendering, localization, or export
// formats: those belong to the editor, the UI, and internal/exporter.
// Frontmatter and YAML stay inside this package and never cross its public
// boundary.
package document
