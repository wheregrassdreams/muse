#!/bin/sh
# Runs Muse from source. The binary is signed with a stable identity so macOS
# keeps permission grants (files and folders, screen recording) across
# rebuilds.
set -eu
# This branch is the style lab: the panel and the spacing guides live behind
# the stylelab tag, so a dev run here carries it unless asked otherwise.
MUSE_TAGS="${MUSE_TAGS-stylelab}"
export MUSE_TAGS
# This branch iterates on looks, not on the search engine: build without cgo and
# take the pure-Go search backend, which keeps a rebuild to pure compilation.
# The SDK stamp in common.sh is what gives the window macOS 27's chrome — only
# the 15.1 SDK is installed here, so the stamp stands in for it.
export CGO_ENABLED="${CGO_ENABLED-0}"
export MUSE_SEARCH_BACKEND="${MUSE_SEARCH_BACKEND-bleve}"
cd "$(dirname "$0")/.."
. scripts/common.sh

out="$muse_root/native/.mygo/dev/Muse"
muse_build_signed "$out"

# Muse resolves its resources relative to the working directory.
cd "$muse_root/native"
exec "$out" "$@"
