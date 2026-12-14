#!/bin/sh
# merge-pkg.sh [--apply] [--pkgname NAME] [--no-build]
#              [--rename-file OLD.go NEW.go]...
#              [--rename-symbol OLD NEW]...
#              SRC_DIR DEST_DIR
#
# Merge the package in SRC_DIR into the *existing* package in DEST_DIR.
#
#   dry run (default)  print the plan, import/qualifier counts, same-name
#                      merges and symbol conflicts; change nothing.
#   --apply            rewrite the source package clause to the destination
#                      package name, rewrite import paths and qualifiers in
#                      the rest of the module, then `git mv` the files into
#                      DEST_DIR. If a source file has the same basename as a
#                      destination file, both are merged with
#                      merge-go-files.py instead of overwriting.
#   --pkgname N        target package name. It must equal the package already
#                      declared in DEST_DIR; renaming the destination package
#                      is out of scope (run move-pkg.sh --pkgname N first).
#   --rename-file O N  send source file O (basename) to destination basename
#                      N instead of merging on a name collision.
#   --rename-symbol O N
#                      rename a source top-level declaration O to N with
#                      gopls *before* moving/merging, so a collision with the
#                      destination package is resolved across the whole
#                      module. Only a unique single func/type/var/const or
#                      method declaration is supported.
#   --no-build         skip the final go build/go vet acceptance.
#
# Limits (see README): only one directory level (no sub-packages), only Go
# files, the destination package name is fixed, and imports of both source
# and destination in the same file are only handled when their aliases match
# (missed aliases are refused, never silently overwritten).
set -eu

usage() {
  echo "usage: $0 [--apply] [--pkgname NAME] [--no-build]" >&2
  echo "          [--rename-file OLD NEW]... [--rename-symbol OLD NEW]..." >&2
  echo "          SRC_DIR DEST_DIR" >&2
  exit 2
}
die() { echo "merge-pkg: $*" >&2; exit 1; }

APPLY=0
PKGNAME=""
NOBUILD=0
TMPD=$(mktemp -d "${TMPDIR:-/tmp}/merge-pkg.XXXXXX")
trap 'rm -rf "$TMPD"' EXIT HUP INT TERM
FILEMAP="$TMPD/filemap"; : > "$FILEMAP"
SYMMAP="$TMPD/symmap"; : > "$SYMMAP"
SRCPLAN="$TMPD/srcplan"; : > "$SRCPLAN"

while [ $# -gt 0 ]; do
  case "$1" in
    --apply) APPLY=1; shift ;;
    --pkgname) [ $# -ge 2 ] || usage; PKGNAME=$2; shift 2 ;;
    --rename-file)
      [ $# -ge 3 ] || usage
      case "$2" in */*|"") die "--rename-file OLD must be a basename" ;; esac
      case "$3" in */*|"") die "--rename-file NEW must be a basename" ;; esac
      printf '%s %s\n' "$2" "$3" >> "$FILEMAP"
      shift 3 ;;
    --rename-symbol)
      [ $# -ge 3 ] || usage
      printf '%s %s\n' "$2" "$3" >> "$SYMMAP"
      shift 3 ;;
    --no-build) NOBUILD=1; shift ;;
    -*) echo "unknown flag: $1" >&2; usage ;;
    *) break ;;
  esac
done
[ $# -eq 2 ] || usage
SRC_DIR=${1%/}
DEST_DIR=${2%/}
[ -n "$SRC_DIR" ] && [ -n "$DEST_DIR" ] || usage

ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || die "not inside a git worktree"
cd "$ROOT"
HERE=$(cd "$(dirname "$0")" && pwd)
BIN=${REFACTOR_BIN:-"$HERE/bin"}

[ -d "$SRC_DIR" ] || die "no such source dir: $SRC_DIR"
[ -d "$DEST_DIR" ] || die "no such destination dir: $DEST_DIR"
[ "$SRC_DIR" != "$DEST_DIR" ] || die "source and destination are the same"
case "$SRC_DIR/" in "$DEST_DIR/"*) die "source is inside destination" ;; esac
case "$DEST_DIR/" in "$SRC_DIR/"*) die "destination is inside source" ;; esac

moddir_of() {
  d=$1
  while [ "$d" != "." ] && [ "$d" != "/" ] && [ ! -f "$d/go.mod" ]; do d=$(dirname "$d"); done
  [ -f "$d/go.mod" ] && printf '%s\n' "$d"
}
SRC_MODDIR=$(moddir_of "$SRC_DIR") || die "no go.mod above $SRC_DIR"
DEST_MODDIR=$(moddir_of "$DEST_DIR") || die "no go.mod above $DEST_DIR"
[ "$SRC_MODDIR" = "$DEST_MODDIR" ] || die "source and destination are in different modules"
MODDIR=$SRC_MODDIR
[ "$MODDIR" != "$SRC_DIR" ] || die "refusing to merge a module root"
MOD=$(sed -n 's/^module[[:space:]]\{1,\}\([^[:space:]]*\)$/\1/p' "$MODDIR/go.mod")
[ -n "$MOD" ] || die "cannot read module path from $MODDIR/go.mod"
SRC_MP=${SRC_DIR#"$MODDIR"/}
DEST_MP=${DEST_DIR#"$MODDIR"/}

# ---- inventory ----
SRC_FILES=$(git ls-files -- "$SRC_DIR" | awk -v p="$SRC_DIR/" 'index($0,p)==1' | sort)
[ -n "$SRC_FILES" ] || die "no tracked files under $SRC_DIR"
UNTRACKED=$(git ls-files --others --exclude-standard -- "$SRC_DIR" | awk -v p="$SRC_DIR/" 'index($0,p)==1')
[ -z "$UNTRACKED" ] || die "untracked files under $SRC_DIR: $(echo "$UNTRACKED" | head -3)"
NESTED=$(printf '%s\n' "$SRC_FILES" | awk -v p="$SRC_DIR/" 'index($0,p)==1 && index(substr($0,length(p)+1),"/") {print; exit}')
[ -z "$NESTED" ] || die "source has sub-directories ($NESTED); merge one package directory at a time"
for f in $SRC_FILES; do
  case "$f" in *.go) ;; *) die "non-Go file in source: $f (move it by hand)" ;; esac
  [ -f "$f" ] || die "tracked source file is missing: $f"
done
# Ignored/untracked files would be left behind by git mv; refuse rather than
# silently leaving a half-moved directory.
for f in $(find "$SRC_DIR" -mindepth 1 -maxdepth 1 ! -type d -print 2>/dev/null); do
  printf '%s\n' "$SRC_FILES" | grep -qxF "$f" ||
    die "untracked or ignored file in source: $f (move it by hand)"
done

DEST_ALL=$(git ls-files -- "$DEST_DIR" | awk -v p="$DEST_DIR/" 'index($0,p)==1' | sort)
DEST_NESTED=$(printf '%s\n' "$DEST_ALL" | awk -v p="$DEST_DIR/" 'index($0,p)==1 && index(substr($0,length(p)+1),"/") {print; exit}')
[ -z "$DEST_NESTED" ] || die "destination has sub-directories/packages ($DEST_NESTED); merge into a single package dir"

: > "$TMPD/srcprod"
: > "$TMPD/srctest"
: > "$TMPD/destprod"
: > "$TMPD/desttest"
for f in $SRC_FILES; do
  case "$f" in *_test.go) echo "$f" >> "$TMPD/srctest" ;; *) echo "$f" >> "$TMPD/srcprod" ;; esac
done
for f in $DEST_ALL; do
  case "$f" in *.go) case "$f" in *_test.go) echo "$f" >> "$TMPD/desttest" ;; *) echo "$f" >> "$TMPD/destprod" ;; esac ;; esac
done

pkgs_of() {
  if [ -s "$1" ]; then
    # shellcheck disable=SC2046
    grep -h '^package[[:space:]]' $(cat "$1") | awk '{print $2}' | sort -u
  fi
}
SRC_PKGS=$(pkgs_of "$TMPD/srcprod")
SRC_NP=$(printf '%s\n' "$SRC_PKGS" | grep -c . || true)
[ "$SRC_NP" = 1 ] || die "source production files declare $SRC_NP packages (want 1): $(echo "$SRC_PKGS" | tr '\n' ' ')"
SRC_PKG=$(printf '%s\n' "$SRC_PKGS" | head -1)
for tp in $(pkgs_of "$TMPD/srctest"); do
  [ "$tp" = "$SRC_PKG" ] || [ "$tp" = "${SRC_PKG}_test" ] ||
    die "source test package $tp is neither $SRC_PKG nor ${SRC_PKG}_test"
done

DEST_PKGS=$(pkgs_of "$TMPD/destprod")
DEST_NP=$(printf '%s\n' "$DEST_PKGS" | grep -c . || true)
[ "$DEST_NP" = 1 ] || die "destination production files declare $DEST_NP packages (want 1): $(echo "$DEST_PKGS" | tr '\n' ' ')"
DEST_PKG=$(printf '%s\n' "$DEST_PKGS" | head -1)
for tp in $(pkgs_of "$TMPD/desttest"); do
  [ "$tp" = "$DEST_PKG" ] || [ "$tp" = "${DEST_PKG}_test" ] ||
    die "destination test package $tp is neither $DEST_PKG nor ${DEST_PKG}_test"
done

TARGET_PKG=${PKGNAME:-$DEST_PKG}
[ "$TARGET_PKG" = "$DEST_PKG" ] ||
  die "destination already declares package $DEST_PKG; --pkgname $TARGET_PKG would rename it (unsupported; use move-pkg.sh --pkgname first)"

# ---- per-file destination plan ----
while read -r old new; do
  [ -n "$old" ] || continue
  found=0
  for f in $SRC_FILES; do [ "$(basename "$f")" = "$old" ] && found=1; done
  [ "$found" = 1 ] || die "--rename-file $old: no source file with that basename"
done < "$FILEMAP"

: > "$TMPD/targets"
: > "$TMPD/merge"
: > "$TMPD/move"
for f in $SRC_FILES; do
  base=$(basename "$f")
  tgt=$base
  while read -r old new; do
    [ -n "$old" ] || continue
    [ "$base" = "$old" ] && tgt=$new
  done < "$FILEMAP"
  case "$tgt" in *.go) ;; *) die "destination name for $base must end in .go" ;; esac
  printf '%s\n' "$tgt" >> "$TMPD/targets"
  if [ -e "$DEST_DIR/$tgt" ]; then
    [ "$tgt" = "$base" ] || die "destination $DEST_DIR/$tgt already exists; pick another --rename-file name"
    printf '%s\t%s\n' "$f" "$tgt" >> "$TMPD/merge"
  else
    printf '%s\t%s\n' "$f" "$tgt" >> "$TMPD/move"
  fi
done
DUP_TARGETS=$(sort "$TMPD/targets" | uniq -d)
[ -z "$DUP_TARGETS" ] || die "several source files map to the same destination name: $DUP_TARGETS"

# merge-go-files.py concatenates whole bodies, so build constraints would end
# up after the package clause. Refuse to auto-merge those files.
while IFS="$(printf '\t')" read -r s t; do
  if grep -qE '^//go:build|^// \+build' "$s" "$DEST_DIR/$t"; then
    die "$s / $DEST_DIR/$t have build constraints; use --rename-file to move the source file under a new name"
  fi
done < "$TMPD/merge"

# ---- references ----
GOFILES=$(git ls-files '*.go')
REF_FILES=$(printf '%s\n' "$GOFILES" | xargs grep -lE "\"${MOD}/${SRC_MP}(/|\")" 2>/dev/null || true)
REF_COUNT=$(printf '%s\n' "$GOFILES" | xargs grep -hoE "\"${MOD}/${SRC_MP}(/|\")" 2>/dev/null | wc -l | tr -d ' ')

# alias of an import path in a file; empty means unaliased (or absent)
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
import_single_line() {
  grep -qE "^[[:space:]]*import[[:space:]]+\"$2\"" "$1"
}

# Files importing both source and destination need their two imports folded
# into one. Only merge them when the aliases agree; otherwise refuse.
BOTH_FILES="$TMPD/both"; : > "$BOTH_FILES"
for f in $REF_FILES; do
  if grep -qE "\"${MOD}/${DEST_MP}(/|\")" "$f"; then
    echo "$f" >> "$BOTH_FILES"
    ao=$(import_alias "$f" "$MOD/$SRC_MP")
    ad=$(import_alias "$f" "$MOD/$DEST_MP")
    if [ -n "$ao" ] || [ -n "$ad" ]; then
      [ -n "$ao" ] && [ -n "$ad" ] && [ "$ao" = "$ad" ] ||
        die "$f imports $SRC_DIR and $DEST_DIR with different aliases; merge the imports by hand"
    fi
    os=$(import_single_line "$f" "$MOD/$SRC_MP" && echo yes || echo no)
    ds=$(import_single_line "$f" "$MOD/$DEST_MP" && echo yes || echo no)
    [ "$os" = "$ds" ] || die "$f imports the two packages in different declaration forms; merge the imports by hand"
  fi
done

# ---- qualifier collisions ----
# After the move the old import is spelled with the destination path. A file
# that also imports another package named $DEST_PKG, or declares that name
# locally, would stop compiling; refuse before touching the tree.
COLLISIONS=0
if [ "$SRC_PKG" != "$DEST_PKG" ]; then
  for f in $REF_FILES; do
    ao=$(import_alias "$f" "$MOD/$SRC_MP")
    [ -n "$ao" ] && continue # import is aliased: qualifier is unchanged
    if ! grep -qE "\"${MOD}/${DEST_MP}(/|\")" "$f"; then
      if grep -qE "^[[:space:]]*(import[[:space:]]+)?${DEST_PKG}[[:space:]]+\"" "$f"; then
        echo "COLLISION: $f imports another package aliased '$DEST_PKG'" >&2
        COLLISIONS=1
      fi
      if grep -qE "^[[:space:]]*(import[[:space:]]+)?\"[^\"]*/${DEST_PKG}\"" "$f"; then
        echo "COLLISION: $f imports an unaliased package named '$DEST_PKG'" >&2
        COLLISIONS=1
      fi
    fi
    if git grep -qE "(func|type|var|const)[[:space:]]+${DEST_PKG}\\b" -- "$f"; then
      echo "COLLISION: $f declares its own '$DEST_PKG' identifier" >&2
      COLLISIONS=1
    fi
  done
  [ "$COLLISIONS" = 0 ] || die "refusing: qualifier collisions above"
fi

# ---- symbol conflicts ----
SYMBOLS="$BIN/pkg-symbols"
if [ ! -x "$SYMBOLS" ] || [ "$HERE/cmd/pkg-symbols/main.go" -nt "$SYMBOLS" ]; then
  mkdir -p "$BIN"
  (cd "$HERE" && GOWORK=off CGO_ENABLED=0 go build -o "$SYMBOLS" ./cmd/pkg-symbols) ||
    die "cannot build pkg-symbols"
fi
SYMS_SRC=$("$SYMBOLS" "$SRC_DIR") || die "pkg-symbols failed on $SRC_DIR"
SYMS_DST=$("$SYMBOLS" "$DEST_DIR") || die "pkg-symbols failed on $DEST_DIR"
# Predict the effect of --rename-symbol before touching the tree.
if [ -s "$SYMMAP" ]; then
  SYMS_SRC=$(printf '%s\n' "$SYMS_SRC" | awk -F '\t' -v OFS='\t' -v mapfile="$SYMMAP" '
    BEGIN { while ((getline line < mapfile) > 0) { split(line,a," "); m[a[1]]=a[2] } }
    { if ($4 in m) $4=m[$4]; print }')
fi
printf '%s\n' "$SYMS_DST" > "$TMPD/dst.syms"
printf '%s\n' "$SYMS_SRC" > "$TMPD/src.syms"
CONFLICTS="$TMPD/conflicts"
: > "$CONFLICTS"
awk -F '\t' -v srcp="$SRC_PKG" -v dstp="$DEST_PKG" -v srct="${SRC_PKG}_test" -v dstt="${DEST_PKG}_test" '
  NR==FNR {
    if ($1==dstp || $1==dstt) {
      key = ($2=="method") ? "method:"$3":"$4 : "top:"$4
      if (!(key in seen)) seen[key]=$5
    }
    next
  }
  {
    if ($1==srcp) target=dstp
    else if ($1==srct) target=dstt
    else next
    if ($4=="_") next
    if ($2=="func" && $4=="init") next
    key = ($2=="method") ? "method:"$3":"$4 : "top:"$4
    if (key in seen) print $2 "\t" $4 "\t" $5 "\t" seen[key]
  }' "$TMPD/dst.syms" "$TMPD/src.syms" > "$CONFLICTS"
NCONFLICTS=$(grep -c . "$CONFLICTS" || true)

# ---- symbol rename plan (validated even in dry run) ----
if [ -s "$SYMMAP" ]; then
  while read -r old new; do
    [ -n "$old" ] || continue
    case "$old" in *[!A-Za-z0-9_]*|[0-9]*) die "--rename-symbol $old: not a Go identifier" ;; esac
    case "$new" in *[!A-Za-z0-9_]*|[0-9]*) die "--rename-symbol $new: not a Go identifier" ;; esac
    [ "$old" != "$new" ] || die "--rename-symbol $old: old and new names are the same"
    nodecl=$(grep -HnE "^(func|type|var|const)[[:space:]]+${old}\b|^func[[:space:]]*\([^)]*\)[[:space:]]+${old}\b" \
      $(cat "$TMPD/srcprod") 2>/dev/null || true)
    n=$(printf '%s\n' "$nodecl" | grep -c . || true)
    [ "$n" = 1 ] || die "--rename-symbol $old: expected one declaration in $SRC_DIR, found $n"
    hit=$(printf '%s\n' "$nodecl" | head -1)
    f=$(printf '%s\n' "$hit" | cut -d: -f1)
    l=$(printf '%s\n' "$hit" | cut -d: -f2)
    col=$(awk -v name="$old" -v line="$l" 'NR==line {
      for (i=1; i<=length($0)-length(name)+1; i++)
        if (substr($0,i,length(name))==name &&
            (i==1 || substr($0,i-1,1) !~ /[A-Za-z0-9_]/) &&
            (i+length(name)>length($0) || substr($0,i+length(name),1) !~ /[A-Za-z0-9_]/)) { print i; exit }
    }' "$f")
    [ -n "$col" ] || die "--rename-symbol $old: cannot locate column in $f:$l"
    printf '%s %s %s %s %s\n' "$old" "$new" "$f" "$l" "$col" >> "$SRCPLAN"
  done < "$SYMMAP"
fi

echo "== merge-pkg $SRC_DIR -> $DEST_DIR ($( [ "$APPLY" = 1 ] && echo APPLY || echo DRY-RUN)) =="
echo "module: $MOD   package: $SRC_PKG -> $DEST_PKG"
echo "files: $(printf '%s\n' "$SRC_FILES" | grep -c .) (moves $(grep -c . "$TMPD/move" || true), same-name merges $(grep -c . "$TMPD/merge" || true))"
echo "import-path refs: $REF_COUNT in $(printf '%s\n' "$REF_FILES" | grep -c . || true) files"
if [ -s "$TMPD/merge" ]; then
  echo "same-name merges (merge-go-files.py):"
  while IFS="$(printf '\t')" read -r s t; do echo "  $s + $DEST_DIR/$t -> $DEST_DIR/$t"; done < "$TMPD/merge"
fi
if [ -s "$TMPD/move" ]; then
  echo "moves:"
  while IFS="$(printf '\t')" read -r s t; do echo "  $s -> $DEST_DIR/$t"; done < "$TMPD/move"
fi
if [ -s "$SRCPLAN" ]; then
  echo "symbol renames (gopls):"
  while read -r old new f l col; do echo "  $old -> $new at $f:$l:$col"; done < "$SRCPLAN"
fi
if [ "$NCONFLICTS" -gt 0 ]; then
  echo "SYMBOL CONFLICTS (must be resolved with --rename-symbol):"
  while IFS="$(printf '\t')" read -r kind name srcfile dstfile; do
    echo "  $kind $name: $srcfile vs $dstfile"
  done < "$CONFLICTS"
  echo "refusing: $NCONFLICTS symbol conflict(s) remain" >&2
  exit 1
fi

if [ "$APPLY" != 1 ]; then
  echo "dry run: no files changed. Re-run with --apply to execute."
  if [ "$NOBUILD" = 1 ]; then
    echo "apply acceptance: gofmt -l clean, 0 residual old import paths, build/vet skipped (--no-build)"
  else
    echo "apply acceptance: gofmt -l clean, 0 residual old import paths, go build, go vet"
  fi
  exit 0
fi

# ---- apply: symbol renames first, while source and destination still compile ----
if [ -s "$SRCPLAN" ]; then
  DRIVER="$BIN/rename-driver"
  if [ ! -x "$DRIVER" ] || [ "$("$DRIVER" -version 2>/dev/null || true)" != "rename-driver/3" ]; then
    mkdir -p "$BIN"
    (cd "$HERE" && GOWORK=off CGO_ENABLED=0 go build -o "$DRIVER" ./cmd/rename-driver) ||
      die "cannot build rename-driver"
  fi
  while read -r old new f l col; do
    echo "gopls rename $old -> $new ($f:$l:$col)"
    "$DRIVER" -root "$MODDIR" -file "$f" -line "$l" -col "$col" -new "$new" -apply -rollback-on-error ||
      die "gopls rename $old -> $new failed"
  done < "$SRCPLAN"
fi

# ---- apply: package clauses ----
while read -r f; do
  sed -i -E \
    -e "s@^package[[:space:]]+${SRC_PKG}([[:space:]]*(//.*)?)\$@package ${DEST_PKG}\\1@" \
    -e "s@^package[[:space:]]+${SRC_PKG}_test([[:space:]]*(//.*)?)\$@package ${DEST_PKG}_test\\1@" "$f"
done < "$TMPD/srcprod"
while read -r f; do
  sed -i -E \
    -e "s@^package[[:space:]]+${SRC_PKG}([[:space:]]*(//.*)?)\$@package ${DEST_PKG}\\1@" \
    -e "s@^package[[:space:]]+${SRC_PKG}_test([[:space:]]*(//.*)?)\$@package ${DEST_PKG}_test\\1@" "$f"
done < "$TMPD/srctest"

# ---- apply: import paths, duplicate imports, qualifiers ----
if [ -n "$REF_FILES" ]; then
  # shellcheck disable=SC2086
  echo "$REF_FILES" | xargs sed -i -E "s@\"${MOD}/${SRC_MP}(/|\")@\"${MOD}/${DEST_MP}\\1@g"
fi

dedupe_import() {
  awk -v p="\"$2\"" '
    {
      t=$0; sub(/^[[:space:]]+/,"",t); sub(/[[:space:]]+$/,"",t)
      if (t ~ ("^import[[:space:]]+" p "$") || t ~ ("^([A-Za-z_][A-Za-z0-9_]*[[:space:]]+)?" p "$")) {
        if (seen[t]++) next
      }
      print
    }' "$1" > "$1.merge-pkg.tmp"
  mv "$1.merge-pkg.tmp" "$1"
}
while read -r f; do
  [ -n "$f" ] || continue
  dedupe_import "$f" "$MOD/$DEST_MP"
done < "$BOTH_FILES"

if [ "$SRC_PKG" != "$DEST_PKG" ]; then
  for f in $REF_FILES; do
    ao=$(import_alias "$f" "$MOD/$DEST_MP")
    [ -n "$ao" ] && continue # explicit alias: qualifier stays the alias
    sed -i -E "s@\b${SRC_PKG}\.@${DEST_PKG}.@g" "$f"
  done
fi

# ---- apply: move / merge ----
while IFS="$(printf '\t')" read -r s t; do
  git mv "$s" "$DEST_DIR/$t"
done < "$TMPD/move"
while IFS="$(printf '\t')" read -r s t; do
  python3 "$HERE/merge-go-files.py" "$DEST_DIR/$t" "$DEST_DIR/$t" "$s"
  git rm -q -f "$s"
done < "$TMPD/merge"
rmdir "$SRC_DIR" 2>/dev/null || true

# ---- gofmt + acceptance ----
for f in $REF_FILES; do [ -f "$f" ] && gofmt -w "$f"; done
find "$DEST_DIR" -maxdepth 1 -name '*.go' -exec gofmt -w {} +
UNFMT=$(gofmt -l . 2>/dev/null | grep -v '^\.mygo' | head -5 || true)
[ -n "$UNFMT" ] && { echo "gofmt unformatted: $UNFMT"; exit 1; }
LEFT=$(git ls-files '*.go' | xargs grep -nE "\"${MOD}/${SRC_MP}(/|\")" 2>/dev/null | wc -l | tr -d ' ')
[ "$LEFT" -gt 0 ] && { echo "residual old import paths: $LEFT"; exit 1; }
echo "residual old import paths: 0, gofmt clean"
if [ "$NOBUILD" = 0 ]; then
  (cd "$MODDIR" && CGO_ENABLED=0 go build ./...) || { echo "FAIL: go build" >&2; exit 1; }
  echo "go build: OK"
  (cd "$MODDIR" && CGO_ENABLED=0 go vet ./...) || { echo "FAIL: go vet" >&2; exit 1; }
  echo "go vet: OK"
fi
echo "DONE: merged $SRC_DIR into $DEST_DIR (package $DEST_PKG, $REF_COUNT refs rewritten)."
