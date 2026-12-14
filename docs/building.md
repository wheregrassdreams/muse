# Building from a fresh clone

A clone of this repo is all you need on disk. The Go module lives at the repo
root; the editor engine (`muse-editor`) and MyGo are ordinary module versions,
not sibling checkouts, so there is no `go.work` to recreate and no path to edit.

## 1. What is involved

| repo | visibility | how it arrives |
| --- | --- | --- |
| `github.com/wheregrassdreams/muse` (this fork; upstream `CarlOpenLab/muse`) | public | `git clone` |
| `github.com/egoist/mygo` | public | module, `require` in `go.mod` |
| `github.com/wheregrassdreams/muse-editor` | **private** | module, `require` in `go.mod` |

The last one is the text/Markdown engine the editor is built on. It is private,
which is the only reason a build needs credentials (§3).

## 2. Toolchain

- Go 1.27.3 or newer (`go.mod`).
- CGO with a C compiler. macOS: Xcode command line tools. Linux: `musl-gcc`
  (see [tantivy search](tantivy-search.md)).
- The pinned Tantivy static library; `scripts/go.sh` (and therefore
  `dev.sh` / `build.sh` / `test.sh`) downloads and checksums it on first use
  into `.mygo/tantivy/<version>/<platform>/`.

Nothing else: no Node, no pnpm, no frontend build.

## 3. Credentials for the private engine

```bash
export GOPRIVATE='github.com/wheregrassdreams/*'
```

`GOPRIVATE` keeps the module off `proxy.golang.org` and `sum.golang.org` — a
private module has no public checksum to check — and lets the `go` command fetch
it directly from GitHub with your own git credentials. An SSH key with read
access to `wheregrassdreams/muse-editor` is the intended setup; an HTTPS token
plus a credential helper works too. Prove it before building:

```bash
git ls-remote git@github.com:wheregrassdreams/muse-editor.git
```

Without it the graph fails to resolve at `github.com/wheregrassdreams/muse-editor`
with a git permission error (`unknown revision`, 403, or a disabled terminal
prompt), not with a compile error.

## 4. Build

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
GOPRIVATE='github.com/wheregrassdreams/*' GOWORK=off go build ./...
GOPRIVATE='github.com/wheregrassdreams/*' GOWORK=off go test ./internal/shell/workbench/
```

The default `-mod=readonly` is enough: `go.sum` carries both hashes of every
module in the graph, including the private engine's.

The pure-Go search fallback needs no C compiler at all:

```bash
TARN_SEARCH_BACKEND=bleve sh scripts/go.sh build ./cmd/tarn
```

## 5. `go.work` is local dev wiring only

A working checkout may keep an untracked root `go.work` that points the engine
at a local source tree:

```
go 1.27.3

use .

replace github.com/wheregrassdreams/muse-editor => /Users/<you>/code/projects/muse-editor
```

That file is for the person editing the engine and the app at the same time. It
is never committed, and a build must never need it: run with `GOWORK=off` to
prove the module graph stands on its own. `go.work` only affects commands run
inside this checkout, so its replaces cannot leak into `go.mod`.

To ship an engine change:

```bash
# in the engine repo: commit, then
git tag -a v0.2.0-muse.1 -m "..." && git push origin v0.2.0-muse.1
# in this repo:
GOPRIVATE='github.com/wheregrassdreams/*' go get github.com/wheregrassdreams/muse-editor@v0.2.0-muse.1
```

`go get` writes the new `require` and both `go.sum` lines; the tag on the remote
is the contract, and the local `go.work` replace keeps pointing at your working
copy if you have one.

## 6. Checking a fresh clone

Export exactly what git tracks — no `go.work`, no untracked files — and build
against a cold module cache so nothing seeded locally can help:

```bash
git archive HEAD | tar -x -C /tmp/muse-fresh
cd /tmp/muse-fresh
GOPRIVATE='github.com/wheregrassdreams/*' \
GOMODCACHE=/tmp/muse-fresh-modcache \
GOWORK=off go build ./...
```

`cmd/tarn` is the only executable; it links against the Tantivy static library
when the default `tantivy` build tag is on. Use `scripts/go.sh`, `dev.sh` or
`build.sh` on a machine where a bare `go` cannot find the platform C toolchain.

## 7. Headless tests on Linux

MyGo's Linux text shaping loads Pango/Cairo/GLib through `dlopen`. On NixOS, or
on a machine where those libraries live outside the default loader path, use the
wrapper:

```bash
sh tools/headless/test.sh ./internal/shell/...
```

It derives the library paths from the installed Pango and leaves normal
`go test` usable elsewhere. See [tools/headless/README.md](../tools/headless/README.md).
