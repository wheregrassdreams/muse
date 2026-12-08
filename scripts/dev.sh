#!/bin/sh
# Runs Muse from source. The binary is signed with a stable identity so macOS
# keeps permission grants (files and folders, screen recording) across
# rebuilds.
set -eu
# This branch iterates on looks, not on the search engine: build without cgo and
# take the pure-Go search backend, which keeps a rebuild to pure compilation.
# The SDK stamp in common.sh is what gives the window macOS 27's chrome — only
# the 15.1 SDK is installed here, so the stamp stands in for it.
export CGO_ENABLED="${CGO_ENABLED-0}"
export TARN_SEARCH_BACKEND="${TARN_SEARCH_BACKEND-bleve}"
cd "$(dirname "$0")/.."
. scripts/common.sh

out="$muse_root/.mygo/dev/Tarn"
muse_build_signed "$out"

# Tarn resolves its resources relative to the working directory.
cd "$muse_root"
exec "$out" "$@"
