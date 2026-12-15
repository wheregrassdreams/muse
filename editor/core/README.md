# editor/core — headless editor engine

This tree is the source-text and Markdown engine behind the public `editor/`
facade and Tarn's rich editor implementation (`internal/editor`). It was moved
in-tree from `github.com/wheregrassdreams/muse-editor` at commit
`bb0197db6cf4` so a clean build needs no private module credentials.

Only the packages Tarn uses are included:

- `text/` — UTF-8 buffer, sessions, transactions, history, Vim/Helix input,
  layout and navigation indices;
- `markdown/` — source-preserving Markdown parsing, syntax, editing plans,
  inline/paragraph/table/diagram helpers and render support;
- `testdata/commonmark/spec.json` — the CommonMark conformance fixture.

The structured block engine (`editor` root package, `block/`, `markdown` codec
root package) was intentionally left out: Tarn does not import it, and keeping
it would add a second, unused document model.

## Boundary

This engine is headless. Within Tarn it may import only its own `editor/core/...`
packages; it must not import other Tarn packages, `internal/*`, or MyGo. External
pure-Go dependencies are limited to `gse`, `goldmark`, `go-text/typesetting` and
`tuios.dev/sketch`. `scripts/check-editor-architecture.sh` enforces this.

## License

The repository root `LICENSE` (MIT) covers this tree. The vendored parser under
`markdown/syntax/internal/incremental` keeps its own MIT license file.
