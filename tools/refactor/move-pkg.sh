#!/bin/sh
# move-pkg.sh [--apply] [--pkgname NEWNAME] OLD_DIR NEW_DIR
#
# Move a package directory and rewrite every reference to it.
#
#   OLD_DIR/NEW_DIR  repo-relative directory paths (e.g. nativeui/internal/scrollcheck)
#   --pkgname N      rename the package clause to N whenever the moved
#                    production package is not already named N (the old
#                    directory basename is irrelevant); rewrites qualifiers
#                    in every importing file too. Works for the common case
#                    package name != old directory name.
#
# What it does:
#   1. git mv OLD_DIR NEW_DIR
#   2. rewrite import paths  "<module>/OLD_DIR"  ->  "<module>/NEW_DIR"
#      (also sub-packages OLD_DIR/... and go.mod/go.work occurrences)
#   3. with --pkgname: rewrite  package X -> package N  in the moved dir
#      (X == old basename) and qualifiers  X. -> N.  in importing files,
#      keeping existing import aliases intact and refusing files where N
#      collides with an existing identifier or a differently-named package
#      imported in the same file (those are listed and left for --pkgname
#      follow-up with an alias).
#   4. gofmt -w on touched files, then acceptance: gofmt -l clean,
#      CGO_ENABLED=0 go build ./..., go vet ./...
#
# DRY RUN is the default: prints the plan, hit counts and the collision
# analysis without touching anything.
#
# Run from the repo root (or anywhere inside; paths are repo-relative).
set -eu

APPLY=0
PKGNAME=""
while [ $# -gt 0 ]; do
  case "$1" in
    --apply) APPLY=1; shift ;;
    --pkgname) PKGNAME=$2; shift 2 ;;
    *) break ;;
  esac
done
[ $# -eq 2 ] || { echo "usage: $0 [--apply] [--pkgname NEWNAME] OLD_DIR NEW_DIR" >&2; exit 2; }
OLD_DIR=$1; NEW_DIR=$2

ROOT=$(git rev-parse --show-toplevel)
cd "$ROOT"

[ -d "$OLD_DIR" ] || { echo "no such dir: $OLD_DIR" >&2; exit 2; }
[ "$OLD_DIR" != "$NEW_DIR" ] || exit 2
if [ -e "$NEW_DIR" ]; then echo "refusing: $NEW_DIR already exists" >&2; exit 1; fi

# module path: nearest go.mod walking up from OLD_DIR
DIR="$OLD_DIR"
while [ "$DIR" != "." ] && [ ! -f "$DIR/go.mod" ]; do DIR=$(dirname "$DIR"); done
[ -f "$DIR/go.mod" ] || { echo "no go.mod above $OLD_DIR" >&2; exit 2; }
MOD=$(sed -n 's/^module \([^ ]*\)$/\1/p' "$DIR/go.mod")

OLD_BASE=$(basename "$OLD_DIR")
NEW_BASE=$(basename "$NEW_DIR")

# import paths are module-relative: strip the go.mod dir prefix
OLD_MP=${OLD_DIR#"$DIR"/}
NEW_MP=${NEW_DIR#"$DIR"/}

# current package clause(s) in the moved dir: exactly one production package
# in the non-test files. *_test.go may declare that package or its external
# test package PKG_test; a package-clause rename follows both.
PROD_GO=$(find "$OLD_DIR" -maxdepth 1 -name '*.go' ! -name '*_test.go' | sort)
PKGS=$(grep -h '^package ' $PROD_GO 2>/dev/null | awk '{print $2}' | sort -u)
NPKGS=$(echo "$PKGS" | wc -l | tr -d ' ')
[ "$NPKGS" = 1 ] || { echo "refusing: $OLD_DIR holds multiple packages: $PKGS" >&2; exit 2; }
PKG=$(echo "$PKGS" | head -1)
TESTPKGS=$(grep -h '^package ' "$OLD_DIR"/*_test.go 2>/dev/null | awk '{print $2}' | sort -u)
for TP in $TESTPKGS; do
  [ "$TP" = "$PKG" ] || [ "$TP" = "${PKG}_test" ] || {
    echo "refusing: $OLD_DIR test package $TP is neither $PKG nor ${PKG}_test" >&2; exit 2; }
done

WANT_PKG=$PKG
if [ -n "$PKGNAME" ]; then WANT_PKG=$PKGNAME; fi
# Rename the clause whenever the requested name differs from the package the
# moved production files currently declare.  The old test (NEW_BASE !=
# OLD_BASE && PKG == OLD_BASE) silently skipped the rename for packages whose
# name already differed from their directory (e.g. documentdialogs in
# features/dialogs/document); that bug required a manual sed afterwards.
DO_PKG=0
[ -n "$PKGNAME" ] && [ "$PKG" != "$WANT_PKG" ] && DO_PKG=1

# ---- reference inventory ----
GOFILES=$(git ls-files '*.go')
# import-path hits: "<MOD>/OLD_DIR" and "<MOD>/OLD_DIR/..."
REF_FILES=$(echo "$GOFILES" | xargs grep -lE "\"${MOD}/${OLD_MP}(/|\")" 2>/dev/null || true)
REF_COUNT=$(echo "$REF_FILES" | xargs grep -hoE "\"${MOD}/${OLD_MP}(/|\")" 2>/dev/null | wc -l)
MOVED_HITS=$(grep -rhoE "\"${MOD}/${OLD_MP}(/|\")" "$OLD_DIR" 2>/dev/null | wc -l)

echo "== move-pkg $OLD_DIR -> $NEW_DIR ($( [ "$APPLY" = 1 ] && echo APPLY || echo DRY-RUN)) =="
echo "module: $MOD   package: $PKG -> $WANT_PKG (clause rename: $([ $DO_PKG = 1 ] && echo yes || echo no))"
echo "import-path refs: $REF_COUNT in $(echo $REF_FILES | wc -w | tr -d ' ') files (moved-dir self refs: $MOVED_HITS)"

# alias of an import path in a file; empty means unaliased. Handles both
# `import alias "path"` and the block form `alias "path"`, and does not
# mistake the import keyword for an alias.
import_alias() {
  awk -v p="\"$2\"" '
    $0 ~ ("^[[:space:]]*import[[:space:]]+" p "([[:space:]]*//.*)?[[:space:]]*$") { next }
    $0 ~ ("^[[:space:]]*" p "([[:space:]]*//.*)?[[:space:]]*$") { next }
    $0 ~ ("^[[:space:]]*import[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]+" p "([[:space:]]*//.*)?[[:space:]]*$") {
      line=$0; sub(/^[[:space:]]*import[[:space:]]+/,"",line); split(line,a,/[[:space:]]+/); print a[1]; exit
    }
    $0 ~ ("^[[:space:]]*[A-Za-z_][A-Za-z0-9_]*[[:space:]]+" p "([[:space:]]*//.*)?[[:space:]]*$") {
      line=$0; sub(/^[[:space:]]*/,"",line); split(line,a,/[[:space:]]+/); print a[1]; exit
    }' "$1"
}

# ---- collision analysis for the package-clause rename ----
CONFLICTS=0
if [ $DO_PKG = 1 ]; then
  for f in $REF_FILES; do
    # an import aliased WANT_PKG (any path other than the one being moved)
    # would capture the new qualifier
    OTHER_ALIAS=$(grep -E "^[[:space:]]*(import[[:space:]]+)?${WANT_PKG}[[:space:]]+\"" "$f" 2>/dev/null |
      grep -vF "\"${MOD}/${OLD_MP}\"" || true)
    if [ -n "$OTHER_ALIAS" ]; then
      echo "COLLISION: $f imports a package aliased '$WANT_PKG'"; CONFLICTS=1
    fi
    # an unaliased import whose path basename is WANT_PKG, excluding the
    # package being moved
    OTHER_PKG=$(grep -E "^[[:space:]]*(import[[:space:]]+)?\"[^\"]*/${WANT_PKG}\"" "$f" 2>/dev/null |
      grep -vF "\"${MOD}/${OLD_MP}\"" || true)
    if [ -n "$OTHER_PKG" ]; then
      echo "COLLISION: $f imports a package named $WANT_PKG (unaliased)"; CONFLICTS=1
    fi
    # a top-level declaration of WANT_PKG in the importing file
    if git grep -qE "(func|type|var|const)[[:space:]]+${WANT_PKG}\\b" -- "$f"; then
      echo "COLLISION: $f declares its own '$WANT_PKG' identifier"; CONFLICTS=1
    fi
  done
  # alias detection: files whose import of OLD_DIR has an alias keep their alias
  ALIASED=0
  for f in $REF_FILES; do
    if [ -n "$(import_alias "$f" "$MOD/$OLD_MP")" ]; then
      ALIASED=$((ALIASED + 1))
    fi
  done
  echo "importing files with an explicit alias (qualifier untouched): $ALIASED"
  [ $CONFLICTS = 1 ] && [ $APPLY = 1 ] && { echo "refusing --apply due to collisions above" >&2; exit 1; }
fi

if [ "$APPLY" != 1 ]; then
  echo "per-file refs (first 20):"
  [ -n "$REF_FILES" ] && echo "$REF_FILES" | xargs grep -cE "\"${MOD}/${OLD_MP}(/|\")" 2>/dev/null | grep -v ':0$' | head -20
  echo "acceptance --apply would run: gofmt -l clean, go build ./..., go vet ./..."
  exit 0
fi

# ---- apply ----
git mv "$OLD_DIR" "$NEW_DIR"

# Re-grep after the move: paths inside the moved dir changed (sub-package
# self-refs), so the pre-move list is stale for those files.
REF_APPLY=$(git ls-files '*.go' | xargs grep -lE "\"${MOD}/${OLD_MP}(/|\")" 2>/dev/null || true)
if [ -n "$REF_APPLY" ]; then
  echo "$REF_APPLY" | xargs sed -i -E "s@\"${MOD}/${OLD_MP}@\"${MOD}/${NEW_MP}@g"
fi
# go.mod / go.work (replace directives referencing the moved path)
for f in $(git ls-files '*go.mod' '*go.work'); do
  grep -qE "${MOD}/${OLD_MP}" "$f" 2>/dev/null && sed -i -E "s@${MOD}/${OLD_MP}@${MOD}/${NEW_MP}@g" "$f"
done

if [ $DO_PKG = 1 ]; then
  # Keep a trailing line comment if there is one; only the package name moves.
  find "$NEW_DIR" -name '*.go' -exec sed -i -E \
    -e "s@^package[[:space:]]+${PKG}([[:space:]]*(//.*)?)\$@package ${WANT_PKG}\1@" \
    -e "s@^package[[:space:]]+${PKG}_test([[:space:]]*(//.*)?)\$@package ${WANT_PKG}_test\1@" {} +
  if [ -n "$REF_APPLY" ]; then
    # rewrite qualifiers X. -> WANT. except in files that import OLD_DIR with an alias
    for f in $REF_APPLY; do
      if [ -n "$(import_alias "$f" "$MOD/$NEW_MP")" ]; then
        continue # aliased import: qualifier is the alias
      fi
      sed -i -E "s@\b${PKG}\.@${WANT_PKG}.@g" "$f"
    done
  fi
fi

# ---- acceptance ----
[ -n "$REF_APPLY" ] && gofmt -w $REF_APPLY
gofmt -w $(find "$NEW_DIR" -name '*.go')
UNFMT=$(gofmt -l . 2>/dev/null | grep -v '^\.mygo' | head -5 || true)
[ -n "$UNFMT" ] && { echo "gofmt unformatted: $UNFMT"; exit 1; }
LEFT=$(git ls-files '*.go' | xargs grep -nE "\"${MOD}/${OLD_MP}(/|\")" 2>/dev/null | wc -l)
[ "$LEFT" -gt 0 ] && { echo "residual old import paths: $LEFT"; exit 1; }
echo "residual old import paths: 0, gofmt clean"
# build/vet must run from the module dir: from a go.work root ./... matches nothing
cd "$DIR"
CGO_ENABLED=0 go build ./... || { echo "FAIL: go build" >&2; exit 1; }
echo "go build: OK"
CGO_ENABLED=0 go vet ./... || { echo "FAIL: go vet" >&2; exit 1; }
echo "go vet: OK"
echo "DONE: moved $OLD_DIR -> $NEW_DIR ($REF_COUNT refs rewritten$( [ $DO_PKG = 1 ] && echo ", package clause -> $WANT_PKG" ))."
