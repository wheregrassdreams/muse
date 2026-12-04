#!/bin/sh
# Runs Muse from source. The binary is signed with a stable identity so macOS
# keeps permission grants (files and folders, screen recording) across
# rebuilds.
set -eu
# This branch is the style lab: the panel and the spacing guides live behind
# the stylelab tag, so a dev run here carries it unless asked otherwise.
MUSE_TAGS="${MUSE_TAGS-stylelab}"
export MUSE_TAGS
cd "$(dirname "$0")/.."
. scripts/common.sh

out="$muse_root/native/.mygo/dev/Muse"
muse_build_signed "$out"

# Muse resolves its resources relative to the working directory.
cd "$muse_root/native"
exec "$out" "$@"
