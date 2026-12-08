#!/bin/sh
# rename-module.sh OLD NEW — rename the Go module path everywhere.
#
# Rewrites:
#   go.mod      module line + replace directives naming OLD
#   go.work     replace directives naming OLD (use lines name dirs, not paths)
#   *.go        import paths "OLD/..." and "OLD"
#
# Default is DRY RUN: prints per-file counts, a total, sample diffs, and the
# exact acceptance checks that --apply would run. Nothing is written.
# --apply writes the changes, then runs: gofmt -l (must be empty) and
# CGO_ENABLED=0 go build ./... as acceptance, plus a git grep residue check.
#
# Usage: rename-module.sh [--apply] OLD NEW   (run from repo/module root)
set -eu

APPLY=0
case "${1-}" in
  --apply) APPLY=1; shift ;;
esac
[ $# -eq 2 ] || { echo "usage: $0 [--apply] OLD NEW" >&2; exit 2; }
OLD=$1; NEW=$2

command -v git >/dev/null || { echo "git required" >&2; exit 2; }

# Files that carry the module path. go.mod / go.work plus tracked .go files.
GOMODS=$(git ls-files '*go.mod' '*go.work' 2>/dev/null || true)
GOFILES=$(git ls-files '*.go')

# ---------- counting (shared by both modes) ----------
mod_hits() {
  # occurrences of OLD as a whole path segment (dot/slash/quote/space bounded)
  { [ -n "$GOMODS" ] && grep -hoE "(^|[/.\"[:space:]])${OLD}([/.\"[:space:]]|$)" $GOMODS | wc -l; } 2>/dev/null || echo 0
}
go_hits() {
  # occurrences of "OLD/... or "OLD" inside .go files (import strings etc.)
  echo "$GOFILES" | xargs grep -hoE "\"${OLD}(/|\")" 2>/dev/null | wc -l
}
go_files_hit() {
  echo "$GOFILES" | xargs grep -lE "\"${OLD}(/|\")" 2>/dev/null | wc -l
}

TOTAL_MOD=$(mod_hits)
TOTAL_GO=$(go_hits)
TOTAL_FILES=$(go_files_hit)
echo "== rename-module $OLD -> $NEW ($( [ "$APPLY" = 1 ] && echo APPLY || echo DRY-RUN)) =="
echo "go.mod/go.work hits:      $TOTAL_MOD"
echo ".go import-string hits:   $TOTAL_GO in $TOTAL_FILES files"
echo

if [ "$APPLY" != 1 ]; then
  # ---------- dry run: per-file counts + sample diffs ----------
  echo "per-file counts (first 20):"
  echo "$GOFILES" | xargs grep -cE "\"${OLD}(/|\")" 2>/dev/null | grep -v ':0$' | head -20
  echo
  echo "sample diffs (first 3 changed files):"
  shown=0
  for f in $(echo "$GOFILES" | xargs grep -lE "\"${OLD}(/|\")" 2>/dev/null | head -3); do
    sed -E "s@\"${OLD}/@\"${NEW}/@g; s@\"${OLD}\"@\"${NEW}\"@g" "$f" > "/tmp/rename-module-sample.$$" || continue
    diff -u "$f" "/tmp/rename-module-sample.$$" | head -15
    shown=$((shown+1))
  done
  rm -f "/tmp/rename-module-sample.$$"
  [ "$shown" = 0 ] && echo "(none)"
  echo
  echo "acceptance that --apply would run:"
  echo "  git grep -nE '\"${OLD}(/|\")' -- '*.go'   # must be empty"
  echo "  gofmt -l .                                # must be empty"
  echo "  CGO_ENABLED=0 go build ./..."
  exit 0
fi

# ---------- apply ----------
die() { echo "FAIL: $*" >&2; exit 1; }

for f in $GOMODS; do
  sed -i -E "s@(^|[/.\"[:space:]])${OLD}([/.\"[:space:]]|$)@\1${NEW}\2@g" "$f"
done
# .go files: only touch quoted path strings, so prose comments survive.
echo "$GOFILES" | xargs sed -i -E "s@\"${OLD}/@\"${NEW}/@g; s@\"${OLD}\"@\"${NEW}\"@g"

# Path lengths changed, so some import blocks may now be out of sort order.
# gofmt is the mechanical fix; refusal to hand-edit stays intact.
echo "$GOFILES" | xargs gofmt -w

# ---------- acceptance ----------
LEFT=$(git grep -nE "\"${OLD}(/|\")" -- '*.go' | wc -l) || LEFT=0
[ "$LEFT" -gt 0 ] && { echo "residual import occurrences: $LEFT"; git grep -nE "\"${OLD}(/|\")" -- '*.go' | head -10; die "residuals remain"; }
echo "residual imports: 0"

UNFMT=$(gofmt -l . 2>/dev/null | grep -v '^\.mygo' | head -5 || true)
[ -n "$UNFMT" ] && die "gofmt reports unformatted files: $UNFMT"
echo "gofmt -l: clean"

echo "running CGO_ENABLED=0 go build ./... ..."
CGO_ENABLED=0 go build ./... || die "go build failed"
echo "go build: OK"
echo "DONE: $TOTAL_GO occurrences across $TOTAL_FILES files (+$TOTAL_MOD module files) rewritten."
