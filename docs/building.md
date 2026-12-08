# Building from a fresh clone

A clone of this repo is all you need on disk. The editor engine and the MyGo
fork are ordinary Go module versions, not sibling checkouts, so there is no
`go.work` to recreate and no path to edit.

## 1. What to clone

| repo | visibility | how it arrives | version |
| --- | --- | --- | --- |
| `github.com/wheregrassdreams/muse` (this fork; upstream `CarlOpenLab/muse`) | public | `git clone` | the branch you are building |
| `github.com/wheregrassdreams/mygo` (fork of `egoist/mygo`) | public | module, via the `replace` in `native/go.mod` | the tag that `replace` names (currently `v0.10.0-muse.2`) |
| `github.com/wheregrassdreams/muse-editor` | **private** | module, via `require` in `native/go.mod` | `v0.1.0-muse.1` |

The last one is the text/markdown engine the editor is built on. It is private,
which is the only reason a build needs credentials (§3).

## 2. Toolchain

- Go 1.27.3 or newer (`native/go.mod`).
- CGO with a C compiler. macOS: Xcode command line tools. Linux: `musl-gcc`
  (see [tantivy search](tantivy-search.md)).
- The pinned Tantivy static library; `scripts/go.sh` (and therefore
  `dev.sh` / `build.sh` / `test.sh`) downloads and checksums it on first use
  into `native/.mygo/tantivy/<version>/<platform>/`.

Nothing else: no Node, no pnpm, no frontend build.

## 3. Credentials for the private engine

```bash
export GOPRIVATE='github.com/wheregrassdreams/*'
```

`GOPRIVATE` keeps the module off `proxy.golang.org` and `sum.golang.org` — a
private module has no public checksum to check — and lets the `go` command fetch
it directly from GitHub with your own git credentials. An SSH key with read
access to `wheregrassdreams/muse-editor` is the intended setup; an HTTPS token
plus `git config url."ssh://git@github.com/".insteadOf` (or a credential helper)
works too. Prove it before building:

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
sh scripts/build.sh        # build out/Muse
```

`sh scripts/go.sh <go args>` is the same toolchain without the editor: it sets
`CC=/usr/bin/clang`, `SDKROOT` and the Tantivy `CGO_LDFLAGS`. For a plain `go`
check of the module graph:

```bash
cd native
GOPRIVATE='github.com/wheregrassdreams/*' GOWORK=off go build ./...
GOPRIVATE='github.com/wheregrassdreams/*' GOWORK=off go test ./nativeui/workbench/features/tabs/
```

The default `-mod=readonly` is enough: `go.sum` carries both hashes of every
module in the graph, including the private engine's.

## 5. `native/go.work` is local dev wiring only

A working checkout may keep an untracked `native/go.work` that points the engine
and the MyGo fork at local source trees:

```
use (. /Users/<you>/code/projects/muse-editor)
replace github.com/wheregrassdreams/muse-editor v0.0.0 => /Users/<you>/code/projects/muse-editor
replace github.com/egoist/mygo => /Users/<you>/code/worktrees/mygo-muse
```

That file is for the person editing the engine and the app at the same time. It
is never committed, and a build must never need it: run with `GOWORK=off` to
prove the module graph stands on its own. `go.work` only affects commands run
inside `native/`, so its replaces cannot leak into `go.mod`.

To ship an engine change:

```bash
# in the engine repo: commit, then
git tag -a v0.2.0-muse.1 -m "..." && git push origin v0.2.0-muse.1
# in native/
GOPRIVATE='github.com/wheregrassdreams/*' go get github.com/wheregrassdreams/muse-editor@v0.2.0-muse.1
```

`go get` writes the new `require` and both `go.sum` lines; the tag on the remote
is the contract, and the local `go.work` replace keeps pointing at your working
copy if you have one.

## 6. Checking a fresh clone, and known failures

Export exactly what git tracks — no `go.work`, no untracked files — and build
against a cold module cache so nothing seeded locally can help:

```bash
git archive HEAD | tar -x -C /tmp/muse-fresh
cd /tmp/muse-fresh/native
GOPRIVATE='github.com/wheregrassdreams/*' \
GOMODCACHE=/tmp/muse-fresh-modcache \
GOWORK=off go build ./...
```

Measured on 2026-12-02 at `9c28417` (124 non-`cmd/` packages):

- **Compiles.** Every non-`cmd/` package builds from the cold cache; the
  private engine is fetched by `go` from the tag, hash and all.
- **`go test ./nativeui/workbench/features/tabs/` passes**, so a test binary
  resolves and links.
- **`go build ./...` still fails at link time for `cmd/muse-native` and
  `tools/searchbench`** with `ld: library not found for -lresolv`, because a bare
  `go` picked up the Nix `clang` without the macOS SDK. This is pre-existing and
  environmental: the same two errors appear on the tree before the engine was
  published, and they disappear with `CC=/usr/bin/clang
  SDKROOT=$(xcrun --show-sdk-path)` — after which `cmd/muse-native` links a
  95 MB binary. Use `scripts/go.sh`, `dev.sh` or `build.sh` and it never shows.
- The `library` / `quickopen` / `search/workspace` compile failures recorded in
  earlier notes do not reproduce on this branch, neither before nor after this
  change.
