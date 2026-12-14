# tools/refactor — batch rename tooling for the tarn reorg

Everything in the reorg plan that touches more than a couple of files goes
through these scripts (plan 约定: "所有批量改动必须用 tools/refactor 脚本或
gopls"). All scripts default to **dry run** and only write with `--apply`.
Run them from the worktree root; they `cd` to the repo root themselves and
run build/vet acceptance from the module dir (`native/` today, repo root
after P3).

Machine facts these numbers were measured on: go1.27.3 linux/amd64 (WSL2),
no gcc (all builds `CGO_ENABLED=0`), 16-way parallel build. Measurements in
`/tmp/rename-lab` (a throwaway copy of `native/` made at baseline 6c2cf0c3,
plus a lab-only 2-line stub for the then-unfixed engine mirror gap) and on
the real tree in read-only diff mode.

## Tools

| tool | what it does | phase |
|---|---|---|
| `rename-module.sh OLD NEW` | rewrite module path in go.mod module line, replace directives, go.work, and every `"OLD/..."` import | P3 |
| `move-pkg.sh [--pkgname N] OLD NEW` | `git mv` a package dir, rewrite import paths (incl. sub-packages and self-refs), optionally rewrite `package` clause + qualifiers, with alias preservation and collision refusal; supports a `PKG` + `PKG_test` directory | P3/P4/P5 |
| `merge-pkg.sh [--apply] ... SRC DEST` | merge a package directory into an **existing** package: `git mv`, same-name merge via `merge-go-files.py`, package/import/qualifier rewrite, symbol-conflict refusal with optional gopls `--rename-symbol` | P4/P5 |
| `rename-ident.sh --strategy sed\|gofmt\|gopls\|gorename OLD NEW` | identifier rename, 4 strategies, dry-run default | P6 |
| `renames-p6.tsv` | plan decision-14 rename table with measured counts and risk class | P6 |
| `cmd/rename-driver` | gopls LSP driver: single rename or `file:line:col:newname` batch list; same-file batches are grouped/ordered and use fresh overlay text; prints diffs or applies; `-rollback-on-error` | P6 |
| `cmd/count-idents` | syntax census: how many of a word's occurrences are type/func/method/field/key/selector/plain | P6 planning |
| `cmd/pkg-symbols` | top-level declaration/method inventory used by `merge-pkg.sh` for collision checks | P4/P5 |
| `selftest.sh` | isolated temp-module regression suite for all of the above (no dependency on the real shell tree) | — |
| `bin/` | built tools (gitignored; scripts rebuild `rename-driver` if its `-version` is stale) | — |

### rename-module.sh

```
tools/refactor/rename-module.sh muse github.com/wheregrassdreams/tarn      # dry run: counts + sample diffs
tools/refactor/rename-module.sh --apply muse github.com/wheregrassdreams/tarn
```

Only rewrites quoted path strings in `.go` files (`"OLD/`, `"OLD"`) so prose
and non-import identifiers survive; go.mod/go.work lines get segment-boundary
rewrites (`muse-editor` etc. are NOT matched — the engine module path is
preserved, as P3 requires). After apply it runs `gofmt -w` on rewritten
files (path-length changes can unsort an import block), then acceptance:
residue `git grep` must be 0, `gofmt -l` clean, `CGO_ENABLED=0 go build ./...`.

Measured (lab apply, full module): **1590 import occurrences in 643 files +
go.mod rewritten, 0 residuals, build green in 8.2 s wall** (dry run on the
real tree: 0.13 s). Known residual strings it deliberately does not touch
(P3 does these separately, by hand or a dedicated list): `MUSE_*` env vars,
`muse-vault-item` binary name, `"muse-images"` temp-dir string, macOS bundle
id, comments.

### move-pkg.sh

```
tools/refactor/move-pkg.sh internal/testutil/scrollcheck internal/testutil/scrollchecktmp
tools/refactor/move-pkg.sh --apply --pkgname scrollchecktmp OLD NEW   # + package clause & qualifiers
```

Handles: plain moves, moves with sub-packages (re-greps after `git mv`
because moved files' own paths change), aliased imports (`domain
"muse/document"` keeps its alias, qualifier untouched), and refuses to apply
when the new package name would collide with an existing import alias, an
unaliased same-name package, or a local declaration in any importing file.
Acceptance: gofmt clean, 0 residual old import paths, `go build` + `go vet`.

`--pkgname N` semantics: whenever the moved production package is **not
already named N**, rewrite the `package` clause and every unaliased
qualifier. The old directory basename is irrelevant. External test files
declaring `PKG_test` follow to `N_test`; internal `PKG` test files become
`N`. Example: `features/dialogs/document` declares `documentdialogs`; moving
it with `--pkgname dialogs` now works without a follow-up `sed`.

`move-pkg.sh` still refuses an existing target directory. To merge into an
existing package use `merge-pkg.sh` below.

Measured (lab): scrollcheck → scrollchecktmp and back, with `--pkgname` both
ways: apply 3.3 s incl. build+vet, round trip byte-identical to baseline.
document/ → documenttmp/ (dir with 3 sub-packages, 106 refs in 91 files,
9 aliased imports): apply 7.0 s, build+vet green, round trip byte-identical.
For P4/P5 prefer one `move-pkg.sh` call per package at a time; the cost is
dominated by build+vet (~3 s warm, ~7 s cold), not by rewriting.

### merge-pkg.sh

```
tools/refactor/merge-pkg.sh titlebar chrome                       # dry run: plan + conflicts
tools/refactor/merge-pkg.sh --apply titlebar chrome               # move/merge for real
tools/refactor/merge-pkg.sh --apply \
    --rename-file widget.go titlebar_widget.go \
    --rename-symbol Shared TitlebarShared titlebar chrome
```

What it does, in order:

1. Validates one source package, one destination package, one module, one
   directory level, Go files only, and a clean per-file destination plan.
2. Reports import-path hits, same-name files, qualifier collisions and
   top-level symbol conflicts before touching anything. Same-name Go files
   are merged with `merge-go-files.py` (destination declaration + source
   declaration in one file) instead of being overwritten.
3. With `--apply`: optionally renames a conflicting source symbol through
   gopls (`--rename-symbol OLD NEW`), rewrites the source package clause to
   the destination package name, rewrites `"<module>/SRC"` to
   `"<module>/DEST"` plus unaliased `SRC.` qualifiers, folds duplicate
   imports in files that imported both packages, then `git mv`s or merges
   every file and removes the empty source directory.
4. Acceptance: `gofmt -l` clean, 0 residual old import paths, then
   `CGO_ENABLED=0 go build ./...` + `go vet ./...` unless `--no-build`.

Limitations (deliberate for this version):

* destination package name is fixed by the destination files; `--pkgname N`
  is accepted only when it equals that name (rename the destination package
  with `move-pkg.sh --pkgname` first);
* no subdirectories/sub-packages, no non-Go files, no generated-code merge;
* same-name merge is syntactic (`merge-go-files.py`): imports are unioned and
  bodies concatenated. Top-level `func/type/var/const` and method conflicts
  are detected and refused, but field-level/struct-tag/init-order subtleties
  need a human review;
* files importing both packages are folded only when their aliases agree
  (both unaliased or the same alias) and the two imports use the same
  declaration form (both in an import block or both single-line); otherwise
  they are refused;
* same-name files carrying `//go:build` / `// +build` constraints are refused
  for auto-merge (the concatenation would put the constraint after the
  package clause); use `--rename-file` for those;
* `--rename-symbol` supports one unique top-level `func/type/var/const` or
  method declaration; rename other symbols with `rename-driver` first;
* no automatic rollback: if `--apply` fails after changes, inspect
  `git status`/`git diff` and restore with git.

### Batch rename with rename-driver

```
tools/refactor/rename-driver -root . -list renames.tsv -apply -rollback-on-error
```

Each list line is `file:line:col:newname`; line and column are 1-based and
refer to the **original** file. Columns are UTF-16 code units, the same unit
LSP/gopls uses (ASCII columns are unchanged). Blank lines and `#` comments
are allowed.

Several entries may target the same file. The driver groups them per file,
processes each file from its end towards its start, sends the real updated
text to gopls (`didChange`) after every rename, and shifts the byte offsets
of all pending targets by every applied edit. A length change therefore
cannot make the next rename hit the wrong identifier; duplicate offsets and
renames that would swallow another pending target are rejected. Cross-file
edits are tracked as well.

`-rollback-on-error` snapshots every file before the first write and
restores all of them if any rename fails. Without it the driver commits
rename by rename: a failure leaves earlier successful renames on disk and
exits 1. Use `-rollback-on-error` for batch lists you cannot easily re-run.

Dry run and `-diff` evaluate every target against the untouched file (they
show each planned rename independently); `-apply` is the mode that carries
the shifting offsets from one same-file rename to the next.

### rename-ident.sh strategies and when each is safe

```
tools/refactor/rename-ident.sh --strategy sed Quiet Muted
tools/refactor/rename-ident.sh --apply --strategy sed --check-build Quiet Muted
tools/refactor/rename-ident.sh --strategy gopls --find --scope internal/editor/render Snapshot View
tools/refactor/rename-ident.sh --strategy gopls --apply --check-build --list renames.txt   # file:line:col:newname lines
```

* **sed** — `sed -E 's/\bOLD\b/NEW/g'` over tracked files, then `gofmt -w`.
  Fast and *textually consistent* (it renames field decls, method decls and
  literal keys too, so a concept rename can stay self-consistent), but it
  cannot tell objects apart. Safe only when every occurrence of the word is
  the concept you mean. Always pre-check with `count-idents`.
* **gofmt -r `'OLD -> NEW'`** — AST-level but position-agnostic: measured to
  rename declarations, method names, literal keys and qualified refs exactly
  like sed, minus comments and strings. NOT the safe middle ground I
  expected before measuring; treat as "sed without comment noise". Breaks
  the build the same way sed does (see numbers below).
* **gopls** (default choice for anything ambiguous) — drives `gopls serve`
  over stdio via `cmd/rename-driver`. Position-based: `--find` locates the
  unique top-level decl of OLD in `--scope`, or feed a batch list of
  `file:line:col:newname` lines. Cross-package refs, aliases and shadowing
  are handled by the type checker. Requires a compiling tree. Dry run
  prints exact edit ranges; `--apply` writes, `--check-build` adds
  build+vet acceptance.
* **gorename** (x/tools classic) — installed fine
  (`go install golang.org/x/tools/cmd/gorename@latest` → v0.1.0-deprecated,
  built with go1.27.3), but **measured broken on this tree**: renaming
  `render.Snapshot` reported "Renamed 3 occurrences in 2 files in 1
  package" and missed both cross-package references in
  `render_host.go`, leaving the build broken. Do not use; the gopls driver
  replaced it. Kept in the script only for comparison.

## Measured numbers

Census (`count-idents`, baseline 6c2cf0c3; each `*ast.Ident` = one sed hit;
"risky" = role sed cannot distinguish from the intended identifier):

| identifier | total hits | risky | decls of the word |
|---|---|---|---|
| Snapshot | 797 | 611 | 14 top-level types (+3 local), 27 methods, 12 fields, 13 keys |
| Session | 666 | 460 | 8 types, 13 keys, 443 selectors |
| Host | 321 | 121 | 16 types, **69 literal keys**, 3 fields |
| Place | 119 | 66 | **3 distinct types**, 2 funcs, 4 methods |
| Eyebrow | 29 | 28 | no decls; 2 fields + 3 keys + 22 selectors |
| Band | 12 | 12 | no decls at all (fields/keys/sels only) |
| Ghost | 5 | 5 | 1 field + 4 selectors |
| Quiet | 2 | 2 | 1 func + 1 selector (unique word) |
| Corridor | 0 | 0 | not in this module (engine-side or already renamed) |

Strategy timings (lab unless noted; apply timings include gofmt+build+vet):

| approach | measured |
|---|---|
| rename-module dry run, real tree | 0.13 s for 1590 hits in 643 files |
| rename-module apply, full module | 8.2 s wall, build green, 0 residuals |
| move-pkg apply, small pkg (+build/vet) | 3.3 s; round trip = baseline |
| move-pkg apply, 106 refs / 91 files / 3 sub-pkgs | 7.0 s; build+vet green |
| sed rewrite alone | ~0.05 s for 4–6 occurrences; ~0.3 s for 1204-file gofmt -r pass |
| sed apply + build acceptance (Quiet) | 4.1 s |
| gofmt -r dry pass over 1204 files | 0.27 s, 554 edits |
| gopls single rename, cold server | 1.4–11.2 s (first load dominates) |
| gopls rename, warm session | 0.17–0.45 s per rename |
| gopls batch: 5 same-named Snapshot types | 2.4 s total, 12 files, 45+/45− lines, one clean diff, build+vet green |
| gorename single rename | 10.5 s AND wrong result (see above) |

False positives, measured on the lab:

* unscoped `sed \bSnapshot\b` — rewrote all 596 tracked occurrences (14
  types, 27 methods, fields, keys, comments) and left **3 compile errors**
  (`undefined: tablemodel.View`: refs into the engine module, which sed
  cannot rename). "Almost green" is the trap: everything repo-internal is
  consistent, but 14 distinct types collapse into one name and engine refs
  break.
* scope-limited sed on `editor/render` — 4 in-package hits, missed the 2
  `render.Snapshot` refs in `render_host.go` → **2 compile errors**.
* `gofmt -r 'Snapshot -> View'` — 554 edits; same 3 engine errors; comments
  preserved; compound names (`ModelCatalogSnapshot`) preserved; field
  declarations renamed (i.e. NOT safer than sed in the way often claimed).
* `gopls` on the same `render.Snapshot` → View — exactly 3 files / 6 edits,
  cross-package refs included, other 14 same-named types untouched, single
  balanced diff, build+vet green. On the real tree (read-only dry run):
  same 3 files / 6 edits in 1.9 s.

Also measured during tool debugging (worth remembering): a naive
`case "$f" in "$SCOPE"*)` scope filter leaks into sibling paths
(`render*` matched `render_host.go`); the shipped filter is
path-segment-safe. And `go build ./...` from a go.work root matches
nothing — build acceptance always runs from the module dir.

## Recommendations per plan phase

* **P3 (module path, ~1600 occurrences)** — `rename-module.sh --apply`, one
  shot; verify with the script's built-in acceptance + full test run. Do
  the `MUSE_*` / binary-name / data-dir strings as a reviewed list
  afterwards (the dry run already prints what it will and won't touch).
* **P4/P5 (package moves)** — `move-pkg.sh` per package, with `--pkgname`
  whenever the package clause should change (the directory basename is not
  the criterion any more); when the destination package already exists use
  `merge-pkg.sh`. Let the collision refusal force alias decisions one
  package at a time. Keep each apply + build+vet as the commit unit.
* **P6 identifier renames** — decide per word by risk class:
  * `sed` (or gofmt -r if you dislike comment edits) **only** for words
    that mean the same thing at every occurrence and have no decls of the
    same name elsewhere: measured safe-class = `Quiet` (2 hits),
    `Corridor` (nothing here), and concept-uniform `Eyebrow`, `Band`,
    `Ghost` (risky-count is high but the *meaning* is uniform — sed's
    field/key/method renames are then desired, and gofmt -w cleans up).
  * `gopls` via `rename-driver` for every word that names distinct objects:
    `Snapshot` (14 types — **the plan says 7, recount before executing**),
    `Place` (3 distinct types), `Session`, `Host`. Batch them in one
    driver session per package (~0.2–0.5 s per rename warm, single clean
    diff per rename, build+vet per batch). Full driver binary + `--find`
    workflow shipped; gopls is already on PATH (devel, go1.27.3).
  * `gorename`: do not use — measured to miss cross-package refs.
* **Plan adjustments suggested by these measurements**
  1. Decision 14 undercounts `Snapshot` (7 → 14 top-level decls). Before
     P6, pick per-package target names for all 14 and record them in
     `renames-p6.tsv`.
  2. `Band` and `Ghost` have no type declarations in this module — they are
     field/key/selector words; treat them as concept renames (sed-class),
     not type renames.
  3. `Corridor` does not exist in this repo at baseline; confirm whether it
     lives in the engine module before scheduling it.
  4. Sed/gofmt renames that cross into engine-qualified packages
     (`tablemodel.Snapshot`) must be excluded from sed scope or the engine
     module path must be renamed first — measured 3 build errors otherwise.

## KNOWN ISSUES

These are the current, intentional limits. They are the first things to check
when a refactor step goes wrong.

* **`sed` is only for concept-uniform renames; gopls is for ambiguous
  identifiers.** `sed` rewrites every textual occurrence (declarations,
  fields, literal keys, comments) and cannot tell distinct objects apart.
  Use it only when every occurrence means the same thing; use
  `rename-driver`/gopls whenever a name denotes several types or objects.
  `gorename` is measured broken on this tree (misses cross-package refs) and
  must not be used.
* **`move-pkg.sh` cannot merge into an existing directory.** It refuses an
  existing `NEW_DIR`. Use `merge-pkg.sh` for titlebar→chrome-style moves.
* **`move-pkg.sh --pkgname N` only renames the package when its current
  clause differs from N.** It preserves explicit import aliases, refuses
  qualifier collisions, and follows `PKG`/`PKG_test`. It does not rewrite
  references that go through an alias (they are already correct).
* **`merge-pkg.sh` is a single-package, single-directory merge.** No
  sub-packages, no non-Go files, destination package name fixed, no
  automatic rollback. Same-name files are concatenated by the syntactic
  `merge-go-files.py`; symbol conflicts and same-name build constraints are
  refused, but struct fields and init order are not analysed. Files importing
  both the source and destination are folded only when their import aliases
  agree; differing aliases are refused rather than guessed.
* **`--rename-symbol` is intentionally narrow.** It requires exactly one
  top-level `func/type/var/const` or method declaration of the old name in
  the source package, located by grep, then hands it to gopls. Multiple
  declarations must be renamed with `rename-driver` first.
* **`rename-driver` needs a type-checking tree.** A missing dependency or
  compile error makes gopls return an error, not edits. Batch list
  coordinates refer to the original file; duplicate offsets and renames
  that would swallow another pending target are rejected. Without
  `-rollback-on-error`, successful renames before a failure stay written.
  Paths containing `:` are not supported by the `file:line:col:name` list
  format.
* **`merge-go-files.py` is syntactic.** It unions imports and concatenates
  bodies; duplicate declarations are a compile error, and blank-line/comment
  layout is normalised by `gofmt` afterwards. Passing the destination as
  both `OUT` and first input is supported (needed for same-name merges).
* **`bin/` is a build cache.** Scripts rebuild `rename-driver` when its
  `-version` does not match the source (the checked-in binary may be old).
  Set `REFACTOR_BIN=/some/dir` to keep test builds out of the worktree.
* **`go build ./...` from a go.work root matches nothing.** Acceptance
  always runs from the module directory, as the scripts do.

## Reproducing the binaries

`bin/` is gitignored. `rename-driver`, `count-idents` and `pkg-symbols`
rebuild with:

```
cd tools/refactor && CGO_ENABLED=0 go build -o bin/rename-driver ./cmd/rename-driver
cd tools/refactor && CGO_ENABLED=0 go build -o bin/count-idents ./cmd/count-idents
cd tools/refactor && CGO_ENABLED=0 go build -o bin/pkg-symbols ./cmd/pkg-symbols
```

`rename-ident.sh` and `merge-pkg.sh` build what they need automatically.
`rename-driver -version` prints `rename-driver/3`; scripts rebuild when they
see anything else, so a stale checked-in binary is never silently used. To
build into a throwaway directory (as `selftest.sh` does), set
`REFACTOR_BIN=/some/dir`.

gorename, if ever needed for comparison:
`GOBIN=tools/refactor/bin CGO_ENABLED=0 go install golang.org/x/tools/cmd/gorename@latest`.

## selftest.sh

`tools/refactor/selftest.sh` builds the helpers into a temporary bin dir,
creates throwaway git modules with `mktemp -d`, and exercises:

1. two renames in the same file through `rename-driver -list` (the S5a
   regression: stale gopls text + original columns used to produce doubled
   identifiers), plus `-rollback-on-error`;
2. `move-pkg.sh --pkgname` when the package name differs from the old
   directory name, including the `_test` package and an aliased import;
3. `rename-module.sh` and `rename-ident.sh` dry run + apply;
4. `merge-pkg.sh` moves, same-name `merge-go-files.py` merge, duplicate
   import folding, qualifier rewrite, symbol-conflict refusal and
   `--rename-symbol` resolution;
5. `sh -n` for every script and the syntax/build checks for the Go tools.

It needs `git`, `go`, `python3` and `gopls`; gopls-dependent cases are
skipped when gopls is absent. Run it from anywhere:

```
tools/refactor/selftest.sh
```

## merge-go-files.py

`python3 tools/refactor/merge-go-files.py OUT.go IN1.go IN2.go ...` merges same-package Go files: one package clause, unioned imports, bodies concatenated in argument order. `OUT` may also appear as an input so an existing destination file can be merged with incoming files. Run `gofmt`/`go build` after; the script is syntactic and does not type-check.
