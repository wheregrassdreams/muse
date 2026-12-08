#!/bin/sh
# Opens a sibling worktree for a branch and wires its go.work to the local
# module mirrors, so a fresh checkout builds without fetching the forks again.
#
#   sh scripts/worktree.sh ui/tabs-style
#   sh scripts/worktree.sh lab/tabs ui/redesign-20261128
#
# The branch is created from base (the current HEAD when omitted). The tree
# lands beside the checkout the command runs from, named muse-<branch>, with
# slashes turned into dashes. Nothing is committed or pushed: the branch is
# yours to work on, and the go.work stays untracked like every other one.
set -eu
cd "$(dirname "$0")/.."
. scripts/common.sh

branch=${1:-}
base=${2:-HEAD}
if [ -z "$branch" ]; then
  echo "usage: sh scripts/worktree.sh <branch> [base]" >&2
  exit 2
fi

# The trees beside this one drop the ui prefix: ui/glide is muse-glide. A lab
# branch keeps its prefix, so lab/tabs cannot shadow a ui/tabs tree.
slug=$(printf '%s' "${branch#ui/}" | tr '/' '-')
path=$(dirname "$muse_root")/muse-$slug

if [ -e "$path" ]; then
  echo "worktree path already exists: $path" >&2
  echo "pick another branch name, or remove that worktree first." >&2
  exit 1
fi

# The mirrors live under one checkout and every worktree points at them, the
# way the hand-made worktrees already do. A lab checkout often has none of its
# own, so this scans the worktrees for one that does: the primary is not
# necessarily the one that fetched them.
# TARN_DEPS names the mirror to use. They are snapshots, not a shared cache, so
# a checkout whose mygo matches your base may not be the one found by scanning.
#
# The current checkout's go.work is the best answer when it has the replaces:
# it is the exact snapshot this tree builds against, and a sibling checkout's
# native/.mygo/deps may be an older fetch (the primary is not necessarily the
# one that fetched the newest mirror). TARN_DEPS still wins over all of it.
editor_src=
mygo_src=
if [ -z "${TARN_DEPS:-}" ] && [ -f "$muse_root/go.work" ]; then
  editor_src=$(awk -F'=>' '/muse-editor[[:space:]]*=>/ {gsub(/^[ \t]+|[ \t]+$/, "", $2); print $2; exit}' "$muse_root/go.work")
  mygo_src=$(awk -F'=>' '/egoist\/mygo[[:space:]]*=>/ {gsub(/^[ \t]+|[ \t]+$/, "", $2); print $2; exit}' "$muse_root/go.work")
  [ -n "$editor_src" ] && [ -d "$editor_src" ] || editor_src=
  [ -n "$mygo_src" ] && [ -d "$mygo_src" ] || mygo_src=
fi
if [ -z "$editor_src" ] || [ -z "$mygo_src" ]; then
  deps=${TARN_DEPS:-$muse_root/.mygo/deps}
  if [ ! -d "$deps/muse-editor-src" ] || [ ! -d "$deps/mygo-src" ]; then
    deps=
    for tree in $(git -C "$muse_root" worktree list --porcelain | awk '$1 == "worktree" { print $2 }'); do
      if [ -d "$tree/.mygo/deps/muse-editor-src" ] && [ -d "$tree/.mygo/deps/mygo-src" ]; then
        deps=$tree/.mygo/deps
        break
      elif [ -d "$tree/native/.mygo/deps/muse-editor-src" ] && [ -d "$tree/native/.mygo/deps/mygo-src" ]; then
        deps=$tree/native/.mygo/deps
        break
      fi
    done
    if [ -z "$deps" ]; then
      echo "error: no checkout has the local mirrors under .mygo/deps" >&2
      echo "       build once in a checkout that is online enough to fetch them." >&2
      exit 1
    fi
  fi
  editor_src=$deps/muse-editor-src
  mygo_src=$deps/mygo-src
fi

git -C "$muse_root" worktree add -b "$branch" "$path" "$base"

cat > "$path/go.work" <<EOF
go 1.27.3

use .

replace github.com/wheregrassdreams/muse-editor => $editor_src

replace github.com/egoist/mygo => $mygo_src
EOF

echo "worktree: $path"
echo "branch:   $branch (from $base)"
echo "mirrors:  $editor_src"
echo "          $mygo_src"
echo "open:     cd $path && sh scripts/play.sh --windows"
