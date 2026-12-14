#!/bin/sh
# rename-ident.sh [--apply] --strategy sed|gofmt|gopls|gorename
#                 [--scope DIR] [--list FILE] OLD NEW
#
# Identifier rename, three strategies:
#
#   sed      word-boundary sed on tracked .go files + gofmt. Fast, but hits
#            every occurrence of the word: fields, methods, selector
#            suffixes, literal keys. Only safe when the word is globally
#            unique to the identifier (check with count-idents first).
#   gofmt    gofmt -r 'OLD -> NEW'. Rewrites EXPRESSIONS only: it renames
#            references but NOT declarations (type/func/method/field decls
#            are not expressions), so it breaks the build unless the
#            declaration is renamed separately. Also rewrites struct-literal
#            KEYS of any struct, not just the target one. Measure before use.
#   gopls    type-safe rename via the LSP (cmd/rename-driver). Needs a
#            compiling tree. OLD NEW are located by declaration position:
#            pass --list with lines <file>:<line>:<col>:<newname> (1-based,
#            col at identifier start, UTF-16 units as gopls counts them) OR
#            pass OLD NEW and let --find locate
#            a unique top-level `type/func/var/const OLD` declaration in
#            --scope DIR. Refuses if the declaration is not unique.
#   gorename same as gopls but shells out to the classic x/tools gorename
#            binary (bin/gorename). Needs a compiling tree too.
#
# DRY RUN default: prints counts and sample diffs, writes nothing.
# --apply writes. Acceptance after apply: gofmt -l clean + (optional
# --check-build) CGO_ENABLED=0 go build ./... && go vet ./... from --scope
# dir's module root. Run from the repo root.
set -eu

APPLY=0
STRATEGY=""
SCOPE=""
LIST=""
FIND=0
CHECKBUILD=0
DRIVER=""
GORENAME=""
while [ $# -gt 0 ]; do
  case "$1" in
    --apply) APPLY=1; shift ;;
    --strategy) STRATEGY=$2; shift 2 ;;
    --scope) SCOPE=$2; shift 2 ;;
    --list) LIST=$2; shift 2 ;;
    --find) FIND=1; shift ;;
    --check-build) CHECKBUILD=1; shift ;;
    --driver) DRIVER=$2; shift 2 ;;
    --gorename) GORENAME=$2; shift 2 ;;
    -*) echo "unknown flag: $1" >&2; exit 2 ;;
    *) break ;;
  esac
done
[ -n "$STRATEGY" ] || { echo "usage: $0 --strategy sed|gofmt|gopls|gorename [--scope DIR] OLD NEW | --list FILE" >&2; exit 2; }
ROOT=$(git rev-parse --show-toplevel)
cd "$ROOT"
HERE=$(cd "$(dirname "$0")" && pwd)
BIN=${REFACTOR_BIN:-"$HERE/bin"}

if [ -n "$LIST" ]; then
  # batch mode: strategy + optional build check; list carries pairs
  PAIRS=$(grep -vE '^(#|$)' "$LIST" | wc -l)
  echo "== rename-ident batch strategy=$STRATEGY ($( [ "$APPLY" = 1 ] && echo APPLY || echo DRY-RUN)) list=$LIST ($PAIRS pairs) =="
else
  [ $# -eq 2 ] || { echo "need OLD NEW (or --list FILE)" >&2; exit 2; }
  OLD=$1; NEW=$2
  echo "== rename-ident $OLD -> $NEW strategy=$STRATEGY ($( [ "$APPLY" = 1 ] && echo APPLY || echo DRY-RUN))$( [ -n "$SCOPE" ] && echo " scope=$SCOPE") =="
fi

# module dir for build/vet acceptance (walk up from scope or cwd)
if [ -n "$SCOPE" ]; then
  MDIR="$SCOPE"; while [ "$MDIR" != "/" ] && [ ! -f "$MDIR/go.mod" ]; do MDIR=$(dirname "$MDIR"); done
else
  MDIR="$PWD"; while [ "$MDIR" != "/" ] && [ ! -f "$MDIR/go.mod" ]; do MDIR=$(dirname "$MDIR"); done
fi
[ -f "$MDIR/go.mod" ] || MDIR=native   # worktree convention: module under native/
[ -f "$MDIR/go.mod" ] || { echo "no go.mod found; cannot run build acceptance" >&2; exit 2; }
echo "module dir: $MDIR"

case "$STRATEGY" in
  sed)
    # scope filter: path-segment safe (dir tree, not prefix)
    filter() { if [ -n "$SCOPE" ]; then S="${SCOPE%/}"; while read f; do case "$f" in "$S"/*|"$S") echo "$f";; esac; done; else cat; fi; }
    FILES=$(git ls-files '*.go' | filter)
    [ -n "$LIST" ] && { echo "batch sed needs OLD NEW pairs inline; use one call per pair" >&2; exit 2; }
    # count + samples
    HITS=$(printf '%s\n' "$FILES" | xargs grep -hoE "\b${OLD}\b" 2>/dev/null | wc -l)
    NF=$(printf '%s\n' "$FILES" | xargs grep -lE "\b${OLD}\b" 2>/dev/null | wc -l)
    echo "occurrences: $HITS in $NF files"
    if [ "$APPLY" != 1 ]; then
      printf '%s\n' "$FILES" | xargs grep -cE "\b${OLD}\b" 2>/dev/null | grep -v ':0$' | head -10
      echo "sample contexts:"
      printf '%s\n' "$FILES" | xargs grep -nE "\b${OLD}\b" 2>/dev/null | head -8
      exit 0
    fi
    printf '%s\n' "$FILES" | xargs sed -i -E "s@\b${OLD}\b@${NEW}@g"
    printf '%s\n' "$FILES" | xargs gofmt -w
    ;;
  gofmt)
    [ -n "$LIST" ] && { echo "batch gofmt needs OLD NEW inline" >&2; exit 2; }
    filter() { if [ -n "$SCOPE" ]; then S="${SCOPE%/}"; while read f; do case "$f" in "$S"/*|"$S") echo "$f";; esac; done; else cat; fi; }
    FILES=$(git ls-files '*.go' | filter)
    echo "gofmt -r '$OLD -> $NEW' over $(printf '%s\n' "$FILES" | wc -l) files"
    if [ "$APPLY" != 1 ]; then
      printf '%s\n' "$FILES" | xargs gofmt -r "$OLD -> $NEW" -d 2>/dev/null | grep -cE '^[-+][^-+]' || true
      printf '%s\n' "$FILES" | xargs gofmt -r "$OLD -> $NEW" -d 2>/dev/null | grep -E '^[-][^-+]' | head -8
      echo "NOTE: gofmt -r rewrites expressions only; declarations keep the old name."
      exit 0
    fi
    printf '%s\n' "$FILES" | xargs gofmt -r "$OLD -> $NEW" -w
    ;;
  gopls)
    [ -z "$DRIVER" ] && DRIVER="$BIN/rename-driver"
    if [ ! -x "$DRIVER" ] ||
       { [ "$DRIVER" = "$BIN/rename-driver" ] && [ "$("$DRIVER" -version 2>/dev/null || true)" != "rename-driver/3" ]; }; then
      mkdir -p "$BIN"
      (cd "$HERE" && CGO_ENABLED=0 GOFLAGS= GOWORK=off go build -o "$BIN/rename-driver" ./cmd/rename-driver)
    fi
    if [ -n "$LIST" ]; then
      $DRIVER -root "$MDIR" -list "$LIST" $([ $APPLY = 1 ] && echo -apply) $([ $CHECKBUILD = 0 ] && echo -v)
    else
      [ $FIND = 1 ] || { echo "gopls strategy: pass --find (locate unique decl in --scope) or --list" >&2; exit 2; }
      POS=$(grep -rnE "^(type|func|var|const)[[:space:]]+${OLD}\b|func \([^)]+\) ${OLD}\b" "$SCOPE" --include='*.go' | grep -v '_test.go')
      N=$(echo "$POS" | grep -c . || true)
      [ "$N" = 1 ] || { echo "decl not unique ($N found):"; echo "$POS"; exit 1; }
      F=$(echo "$POS" | cut -d: -f1)
      L=$(echo "$POS" | cut -d: -f2)
      COL=$(awk -v line="$L" 'NR==line { match($0, "\\<'"$OLD"'\\>"); print RSTART }' "$F")
      echo "found: $F:$L:$COL"
      $DRIVER -root "$MDIR" -file "$F" -line "$L" -col "$COL" -new "$NEW" $([ $APPLY = 1 ] && echo -apply) $([ $CHECKBUILD = 1 ] || echo -v)
    fi
    ;;
  gorename)
    [ -n "$GORENAME" ] || GORENAME="$BIN/gorename"
    [ -x "$GORENAME" ] || { echo "gorename not found at $GORENAME (see README install)" >&2; exit 2; }
    # NOTE: measured unreliable on this tree (see README): it missed
    # cross-package references for render.Snapshot. Kept for comparison.
    byteoff() { awk -v line="$2" -v col="$3" 'NR<line{t+=length($0)+1} NR==line{t+=col-1} END{print t}' "$1"; }
    do_gorename() {
      F=$1; L=$2; C=$3; N=$4
      OFF=$(byteoff "$F" "$L" "$C")
      echo "-- $F:$L:$C -> $N (byte $OFF)"
      (cd "$MDIR" && CGO_ENABLED=0 "$GORENAME" -offset "\"$F\":#$OFF" -to "$N" $([ $APPLY != 1 ] && echo -d)) || echo "   gorename FAILED"
    }
    if [ -n "$LIST" ]; then
      while IFS=: read -r F L C N; do
        case "$F" in ''|'#'*) continue ;; esac
        do_gorename "$F" "$L" "$C" "$N"
      done < "$LIST"
    else
      [ $FIND = 1 ] || { echo "gorename: pass --find or --list" >&2; exit 2; }
      POS=$(grep -rnE "^(type|func|var|const)[[:space:]]+${OLD}\b|func \([^)]+\) ${OLD}\b" "$SCOPE" --include='*.go' | grep -v '_test.go')
      N=$(echo "$POS" | grep -c . || true)
      [ "$N" = 1 ] || { echo "decl not unique ($N found):"; echo "$POS"; exit 1; }
      F=$(echo "$POS" | cut -d: -f1)
      L=$(echo "$POS" | cut -d: -f2)
      COL=$(awk -v line="$L" 'NR==line { match($0, "\\<'"$OLD"'\\>"); print RSTART }' "$F")
      do_gorename "$F" "$L" "$COL" "$NEW"
    fi
    ;;
  *) echo "unknown strategy $STRATEGY" >&2; exit 2 ;;
esac

# ---- acceptance ----
if [ "$APPLY" = 1 ]; then
  UNFMT=$(gofmt -l . 2>/dev/null | grep -v '^\.mygo' | head -5 || true)
  [ -n "$UNFMT" ] && { echo "gofmt unformatted: $UNFMT"; exit 1; }
  echo "gofmt -l: clean"
  if [ "$CHECKBUILD" = 1 ]; then
    cd "$MDIR"
    CGO_ENABLED=0 go build ./... || { echo "FAIL: go build" >&2; exit 1; }
    echo "go build: OK"
    CGO_ENABLED=0 go vet ./... || { echo "FAIL: go vet" >&2; exit 1; }
    echo "go vet: OK"
  fi
fi
echo DONE
