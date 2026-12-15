# Building from a fresh clone

A clone of this repo is all you need on disk. The Go module lives at the repo
root; the editor engine is in-tree under `editor/core`, and MyGo is an ordinary
module version in `go.mod`, so there is no `go.work` to recreate, no private
module, and no path to edit.

## 1. What is involved

| repo | visibility | how it arrives |
| --- | --- | --- |
| `github.com/wheregrassdreams/muse` (this fork; upstream `CarlOpenLab/muse`) | public | `git clone` |
| `github.com/egoist/mygo` | public | module, `require` in `go.mod` |
| `editor/core/` (text/Markdown engine) | in this repo | ordinary packages in the root module |

The editor engine was moved in-tree from the former private
`github.com/wheregrassdreams/muse-editor` module. It is now the `editor/core/...`
package tree and is covered by the same build, tests, and architecture guards
as the rest of the repo.

## 2. Toolchain

- Go 1.27.3 or newer (`go.mod`).
- CGO with a C compiler for the default Tantivy search build. macOS: Xcode
  command line tools. Linux: `musl-gcc` (see [tantivy search](tantivy-search.md)).
- The pinned Tantivy static library; `scripts/go.sh` (and therefore
  `dev.sh` / `build.sh` / `test.sh`) downloads and checksums it on first use
  into `.mygo/tantivy/<version>/<platform>/`.

Nothing else: no Node, no pnpm, no frontend build.

## 3. Build

```bash
git clone git@github.com:wheregrassdreams/muse.git
cd muse

sh scripts/dev.sh          # run from source, signed
sh scripts/build.sh        # build out/Tarn
```

`sh scripts/go.sh <go args>` is the same toolchain without the editor wiring:
it sets `CC=/usr/bin/clang`, `SDKROOT` and the Tantivy `CGO_LDFLAGS`. The
module can also be checked with a plain `go` from the repo root:

```bash
GOWORK=off go build ./...
GOWORK=off go test ./internal/shell/workbench/
```

The default `-mod=readonly` is enough: `go.sum` carries the hashes of every
module in the graph, all of them public.

The pure-Go search fallback needs no C compiler at all:

```bash
TARN_SEARCH_BACKEND=bleve sh scripts/go.sh build ./cmd/tarn
```

## 4. `go.work` is local dev wiring only

A working checkout may keep an untracked root `go.work` that points MyGo at a
local patched source tree:

```
go 1.27.3

use .

replace github.com/egoist/mygo => /Users/<you>/code/projects/mygo
```

That file is for the person editing MyGo and the app at the same time. It is
never committed, and a build must never need it: run with `GOWORK=off` to prove
the module graph stands on its own. Editor-engine changes are ordinary commits
under `editor/core/` and need no replacement or separate tagging step.

## 5. Checking a fresh clone

Export exactly what git tracks — no `go.work`, no untracked files — and build
against a cold module cache so nothing seeded locally can help:

```bash
git archive HEAD | tar -x -C /tmp/muse-fresh
cd /tmp/muse-fresh
GOMODCACHE=/tmp/muse-fresh-modcache \
GOWORK=off go build ./...
```

`cmd/tarn` is the only executable; it links against the Tantivy static library
when the default `tantivy` build tag is on. Use `scripts/go.sh`, `dev.sh` or
`build.sh` on a machine where a bare `go` cannot find the platform C toolchain.

## 6. Headless tests on Linux

MyGo's Linux text shaping loads Pango/Cairo/GLib through `dlopen`. On NixOS, or
on a machine where those libraries live outside the default loader path, use the
wrapper:

```bash
sh tools/headless/test.sh ./internal/shell/...
```

It derives the library paths from the installed Pango and leaves normal
`go test` usable elsewhere. See [tools/headless/README.md](../tools/headless/README.md).
