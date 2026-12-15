// Package editor is the public, host-independent facade over the editor core.
//
// E1 exposes the source-first editing surface from
// docs/editor-independent-design.md §7.3:
//
//	ed := editor.New("# title\n\nbody", editor.Options{})
//	defer ed.Close()
//	el := editor.View(ed, editor.Options{})
//
// The headless engine it builds on is the in-tree editor/core/... tree
// (text and markdown packages); the interactive editor implementation lives
// in internal/editor. The facade keeps those implementation packages private:
// every exported identifier here describes the editor in public types (MyGo's
// ui/style/transfer and standard library types only). Hosts that need a
// persistence or shell adapter use internal/shell/noteeditor, not this package.
//
// Options are grouped into Behavior, Theme, Text, Assets, Links and Host. The
// zero value is valid and produces a usable editor.
//
// Theme and Text are injected through the core's provider contract: every
// color, heading scale entry, radius, code token and UI string can be replaced
// without touching global state, while a zero field falls back to the window
// theme or the core's self-contained labels so existing hosts render unchanged.
// The rest of the core surface is mapped as follows:
//
//   - E3 (ports): ImageCache/LocalFiles/Clipboard and Host callbacks are
//     mapped where their signatures are already public. Preview payloads are
//     converted to public DiagramPreview/TablePreview values. Outline/sidebar
//     callbacks, the shell-owned Header/Edge hooks and block Capabilities are
//     not exposed yet; they belong to the host adapter/E6 split.
//   - E4 (domain extensions): SourceFilter, WikiLinkProvider, LinkResolver,
//     SuggestionRanker and FileKindResolver are public contracts in
//     editor/ports (re-exported here). The core imports none of Tarn's
//     vault/search/document/i18n packages; the shell supplies the concrete
//     vault, quick-open, file-kind, frontmatter and i18n-backed Text adapters.
//     Zero ports keep the facade usable with degraded domain features.
//   - E5 (MyGo reuse): Diff wraps MyGo's DiffView for AI proposals and
//     history diffs (split/unified, inline highlights, context folding and an
//     editable new side), and Source wraps MyGo's code editor (Buffer, State,
//     View) for source mode and code files with syntax highlighting, folds,
//     keymap bindings and the built-in find bar. Markdown WYSIWYG stays with
//     this editor's core, not MyGo's line editor.
//   - E6 (surface split): the core exposes View, DrawPageChrome and Dispose;
//     the shell noteeditor adapter implements the pane hosting contract. The
//     core Editor is a controller over embedded editorState (parsed document,
//     selection presentation and feature caches) and editorView (frame,
//     layout, scroll, caret and pointer state).
package editor
