// Package editor is the public, host-independent facade over the editor core.
//
// E1 exposes the source-first editing surface from
// docs/editor-independent-design.md §7.3:
//
//	ed := editor.New("# title\n\nbody", editor.Options{})
//	defer ed.Close()
//	el := editor.View(ed, editor.Options{})
//
// The core implementation still lives in internal/editor. The facade keeps
// that internal package private: every exported identifier here describes the
// editor in public types (MyGo's ui/style/transfer and standard library types
// only). Hosts that need a persistence or shell adapter use
// internal/shell/noteeditor, not this package.
//
// Options are grouped into Behavior, Theme, Text, Assets, Links and Host. The
// zero value is valid and produces a usable editor. E1 maps the subset the
// current core accepts directly; the rest is deliberately left for the
// follow-up phases instead of silently accepting unused fields:
//
//   - E2 (theme/text injection): core still reads colors and typography from
//     ui.Current().Theme(), and most UI strings from the global i18n package.
//     Theme only maps the page card radius; Text only maps Placeholder and
//     Label. Colors, heading scale, code tokens and translatable labels wait
//     for the provider pass.
//   - E3 (ports): ImageCache/LocalFiles/Clipboard and Host callbacks are
//     mapped where their signatures are already public. Preview payloads are
//     converted to public DiagramPreview/TablePreview values. Outline/sidebar
//     callbacks, the shell-owned Header/Edge hooks and block Capabilities are
//     not exposed yet; they belong to the host adapter/E6 split.
//   - E4 (domain extensions): wiki-link suggestion details (vault/links),
//     link-target resolution state (internal/editor/blocks/inline), quick-open
//     ranking and file-kind resolution (Code is a direct core option for now)
//     need public contracts before they can move into the facade.
package editor
