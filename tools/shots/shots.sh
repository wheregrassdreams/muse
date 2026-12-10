#!/bin/sh
# Renders the app in a fixed set of scenes at one or more revisions and writes
# a contact sheet that puts each revision's scene beside the base revision's.
#
#   sh tools/shots/shots.sh HEAD
#   sh tools/shots/shots.sh HEAD~2 HEAD~1 HEAD --base origin/main
#
# Each revision is checked out into a detached temporary worktree under
# native/.mygo/shots/worktrees, wired to the local module mirrors the way
# scripts/worktree.sh does, and this checkout's native/nativeui/shots_test.go
# is copied in before the test runs, so a revision that predates the test still
# renders. The worktree is removed again whether the run succeeds or fails.
#
# Screenshots are only comparable on the machine that made them. Pango lays
# text out with the fonts that machine has, so Linux and Windows differ, and so
# do two machines with different fonts, hinting or DPI. Use this to see what a
# change did to this machine's pixels, not to reproduce a Windows window pixel
# for pixel.
#
# Environment:
#   TARN_DEPS        module mirror directory (default: the checkout's go.work,
#                    then any sibling worktree that has native/.mygo/deps)
#   TARN_SHOT_TEST_ARGS extra args passed to the test run
set -eu

cd "$(dirname "$0")/../.."
. scripts/common.sh

usage() {
  sed -n '2,23p' "$0" | sed 's/^# \{0,1\}//'
}

base=HEAD~1
revs=
while [ "$#" -gt 0 ]; do
  case "$1" in
    --base)
      [ "$#" -ge 2 ] || { echo "shots: --base needs a revision" >&2; exit 2; }
      base=$2
      shift 2
      ;;
    --base=*)
      base=${1#*=}
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      echo "shots: unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
    *)
      revs="$revs
$1"
      shift
      ;;
  esac
done
if [ -z "$revs" ]; then
  usage >&2
  exit 2
fi

out="$muse_root/out/shots"
worktrees="$muse_root/.mygo/shots/worktrees"
work=$(mktemp -d "${TMPDIR:-/tmp}/tarn-shots.XXXXXX")
mkdir -p "$out" "$worktrees"
cleanup_file="$work/cleanup"
: > "$cleanup_file"
cleanup() {
  status=$?
  [ -f "$cleanup_file" ] || return 0
  while IFS= read -r wt; do
    [ -n "$wt" ] || continue
    case "$wt" in
      "$worktrees"/*) ;;
      *) continue ;;
    esac
    git -C "$muse_root" worktree remove --force "$wt" >/dev/null 2>&1 || \
      rm -rf -- "$wt"
  done < "$cleanup_file"
  git -C "$muse_root" worktree prune >/dev/null 2>&1 || true
  rm -rf -- "$work"
  return "$status"
}
trap cleanup EXIT INT TERM HUP

# find_deps mirrors scripts/worktree.sh: TARN_DEPS wins, then this checkout's
# own mirrors, then the paths this checkout's go.work already points at, then
# any sibling worktree that has fetched them.
find_deps() {
  if [ -n "${TARN_DEPS:-}" ]; then
    printf '%s\n' "$TARN_DEPS"
    return 0
  fi
  if [ -d "$muse_root/.mygo/deps/muse-editor-src" ] && [ -d "$muse_root/.mygo/deps/mygo-src" ]; then
    printf '%s\n' "$muse_root/.mygo/deps"
    return 0
  fi
  if [ -f "$muse_root/go.work" ]; then
    editor=$(awk '$1 == "replace" && $2 == "github.com/wheregrassdreams/muse-editor" && $3 == "=>" { print $4 }' "$muse_root/go.work" | tail -n 1)
    if [ -n "$editor" ] && [ -d "$editor" ] && [ -d "$(dirname "$editor")/mygo-src" ]; then
      printf '%s\n' "$(dirname "$editor")"
      return 0
    fi
  fi
  for tree in $(git -C "$muse_root" worktree list --porcelain | awk '$1 == "worktree" { print $2 }'); do
    if [ -d "$tree/.mygo/deps/muse-editor-src" ] && [ -d "$tree/.mygo/deps/mygo-src" ]; then
      printf '%s\n' "$tree/.mygo/deps"
      return 0
    elif [ -d "$tree/native/.mygo/deps/muse-editor-src" ] && [ -d "$tree/native/.mygo/deps/mygo-src" ]; then
      printf '%s\n' "$tree/native/.mygo/deps"
      return 0
    fi
  done
  return 1
}

deps=$(find_deps) || {
  echo "shots: no local module mirrors under .mygo/deps" >&2
  echo "       build once in a checkout that is online enough to fetch them," >&2
  echo "       or set TARN_DEPS to that checkout's .mygo/deps." >&2
  exit 1
}

if [ ! -f "$muse_root/internal/shell/shots_test.go" ]; then
  echo "shots: internal/shell/shots_test.go is missing" >&2
  exit 1
fi

safe_name() {
  printf '%s' "$1" | tr -c 'A-Za-z0-9._-' '-' | sed 's/--*/-/g; s/^-//; s/-$//'
}

html_escape() {
  printf '%s' "$1" | sed 's/&/\&amp;/g; s/</\&lt;/g; s/>/\&gt;/g; s/"/\&quot;/g'
}

# render <label> <sha> <dir> builds the revision in a fresh worktree and runs
# only TestShots with TARN_SHOT_DIR pointed at dir.
render() {
  label=$1
  sha=$2
  dir=$3
  wt="$worktrees/$sha-$$"
  printf '%s\n' "$wt" >> "$cleanup_file"
  rm -rf -- "$wt"
  git -C "$muse_root" worktree add --detach "$wt" "$sha" >/dev/null
  cat > "$wt/go.work" <<EOF
go 1.27.3

use .

replace github.com/wheregrassdreams/muse-editor => $deps/muse-editor-src

replace github.com/egoist/mygo => $deps/mygo-src
EOF
  # The shot test moved from internal/app to internal/shell in P6.4; older
  # revisions still keep it under internal/app, so mirror the revision.
  if [ -d "$wt/internal/shell" ]; then
    shots_dir=internal/shell
  else
    shots_dir=internal/app
  fi
  cp "$muse_root/internal/shell/shots_test.go" "$wt/$shots_dir/shots_test.go"
  rm -rf -- "$dir"
  mkdir -p "$dir"
  say "rendering $label ($sha)"
  render_log="$work/render-$sha.log"
  status_file="$work/render-$sha.status"
  rm -f "$status_file"
  { ( cd "$wt" && \
      TARN_SHOT_DIR="$dir" TARN_SEARCH_BACKEND=bleve \
      sh "$wt/scripts/go.sh" test "./$shots_dir" -run '^TestShots$' -count=1 ${TARN_SHOT_TEST_ARGS:-} ) 2>&1; \
    printf '%s\n' "$?" > "$status_file"; } | tee "$render_log"
  status=$(cat "$status_file")
  if [ "$status" -ne 0 ]; then
    echo "shots: rendering $label failed" >&2
    return 1
  fi
  if grep -q 'text will not show' "$render_log"; then
    echo "shots: Pango could not be loaded, so the screenshots have no text" >&2
    echo "       install Pango/cairo/fontconfig, or set LD_LIBRARY_PATH to them" >&2
    return 1
  fi
  if ! ls "$dir"/*.png >/dev/null 2>&1; then
    echo "shots: $label wrote no screenshots" >&2
    return 1
  fi
}

say() { printf '%s\n' "$*"; }

base_sha=$(git -C "$muse_root" rev-parse --verify "$base^{commit}") || {
  echo "shots: unknown base revision: $base" >&2
  exit 1
}
base_label=$base
base_safe=$(safe_name "$base_label")
[ -n "$base_safe" ] || base_safe=base
base_dir="$out/$base_safe"
pairs="$work/pairs"
printf '%s\t%s\t%s\t%s\n' "$base_label" "$base_safe" "$base_sha" "$base_dir" >> "$pairs"
render "$base_label" "$base_sha" "$base_dir"

# One line per requested revision: label, directory, sha. A revision already
# rendered (the base, or repeated on the command line) reuses its directory
# instead of building the same tree twice.
rev_list="$work/revs"
printf '%s\n' "$revs" > "$rev_list"
while IFS= read -r rev; do
  [ -n "$rev" ] || continue
  sha=$(git -C "$muse_root" rev-parse --verify "$rev^{commit}") || {
    echo "shots: unknown revision: $rev" >&2
    exit 1
  }
  existing=$(awk -F '\t' -v sha="$sha" '$3 == sha { print $4; exit }' "$pairs")
  label=$rev
  safe=$(safe_name "$label")
  [ -n "$safe" ] || safe=rev
  if [ -n "$existing" ]; then
    dir=$existing
  else
    dir="$out/$safe"
    render "$label" "$sha" "$dir"
  fi
  printf '%s\t%s\t%s\t%s\n' "$label" "$safe" "$sha" "$dir" >> "$pairs"
done < "$rev_list"

# Build the diff helper once; it is standard library only, so it does not need
# the app's go.work or the mirrors.
diffbin="$work/shotsdiff"
( cd "$muse_root" && GOWORK=off go build -o "$diffbin" ./tools/shots/shotsdiff.go ) || {
  echo "shots: building tools/shots/shotsdiff.go failed" >&2
  exit 1
}

sheet="$out/index.html"
summary="$work/summary"
: > "$summary"
base_label_html=$(html_escape "$base_label")
base_sha_short=$(printf '%s' "$base_sha" | cut -c1-12)
{
  cat <<EOF
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Muse visual diff</title>
<style>
  :root { color-scheme: light dark; --line: #8884; --muted: #888; }
  body { margin: 0 auto; max-width: 1600px; padding: 24px; font: 15px/1.5 system-ui, sans-serif; }
  h1 { font-size: 22px; margin: 0 0 4px; }
  h2 { font-size: 18px; margin: 36px 0 4px; }
  h3 { font-size: 15px; margin: 20px 0 8px; font-weight: 600; }
  p.note { color: var(--muted); margin: 0 0 16px; }
  code { font-family: ui-monospace, monospace; }
  .pair { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; align-items: start; }
  figure { margin: 0; min-width: 0; }
  figure img { display: block; width: 100%; height: auto; border: 1px solid var(--line); border-radius: 6px; }
  figcaption { color: var(--muted); font-size: 13px; padding-top: 4px; overflow-wrap: anywhere; }
  .pct { color: var(--muted); font-weight: 400; margin-left: 8px; }
  .same { color: #2a7d4f; }
  .diff { color: #b05200; }
</style>
</head>
<body>
<h1>Muse visual diff</h1>
<p class="note">Base <code>$base_label_html</code> ($base_sha_short). Each scene is rendered at 1400×900 by the real <code>App.View</code>. Compare revisions on this machine only: Pango, the fonts, hinting and DPI decide the pixels, so a Linux and a Windows run will not match.</p>
EOF

  # Every requested revision's section: base's scene on the left, the
  # revision's same scene on the right, scene name and pixel difference above.
  sed -n '2,$p' "$pairs" > "$work/revs-pairs"
  while IFS='	' read -r label safe sha dir; do
    [ -n "$label" ] || continue
    scenes="$work/scenes-$sha"
    for f in "$base_dir"/*.png "$dir"/*.png; do
      [ -f "$f" ] || continue
      basename "$f" .png
    done | sort -u > "$scenes"
    diff_file="$work/diff-$sha.tsv"
    "$diffbin" "$base_dir" "$dir" > "$diff_file" || exit 1
    label_html=$(html_escape "$label")
    sha_short=$(printf '%s' "$sha" | cut -c1-12)
    cat <<EOF
<section>
<h2>$label_html <span class="pct">($sha_short)</span></h2>
EOF
    while IFS= read -r scene; do
      [ -n "$scene" ] || continue
      pct=$(awk -F '	' -v s="$scene" '$1 == s { print $2; exit }' "$diff_file")
      [ -n "$pct" ] || pct=100.00
      class=diff
      if [ "$pct" = "0.00" ]; then class=same; fi
      base_shot="$base_safe/$scene.png"
      rev_shot="$safe/$scene.png"
      base_caption="$base_label_html"
      rev_caption="$label_html"
      [ -f "$base_dir/$scene.png" ] || base_caption="missing in base"
      [ -f "$dir/$scene.png" ] || rev_caption="missing in $label"
      cat <<EOF
<article>
<h3>$scene <span class="pct $class">$pct% pixels differ</span></h3>
<div class="pair">
<figure><img src="$base_shot" alt="$scene at $base_label_html"><figcaption>$base_caption (base)</figcaption></figure>
<figure><img src="$rev_shot" alt="$scene at $label_html"><figcaption>$rev_caption</figcaption></figure>
</div>
</article>
EOF
      printf '%-28s %7s%%\n' "$scene" "$pct" >> "$summary"
    done < "$scenes"
    printf '</section>\n'
  done < "$work/revs-pairs"

  cat <<EOF
</body>
</html>
EOF
} > "$sheet"

cat "$summary"
say "shots: $out"
say "sheet: $sheet"
