#!/bin/sh
# Go with Muse's pinned native search library; accepts the normal go arguments.
set -eu
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
# The Tantivy backend stays the default for the scripts. The pure-Go bleve
# fallback is selected explicitly with MUSE_SEARCH_BACKEND=bleve, which also
# drops CGO so any machine can cross-compile.
if [ "${MUSE_SEARCH_BACKEND:-tantivy}" = bleve ]; then
  export CGO_ENABLED=0
  exec go "$@"
fi
if [ "${CGO_ENABLED:-1}" = 0 ]; then
  echo "Muse's Tantivy search requires CGO_ENABLED=1; use MUSE_SEARCH_BACKEND=bleve for the pure-Go fallback." >&2
  exit 1
fi
native_search_lib=$(sh "$repo_root/scripts/prepare-tantivy.sh")
export CGO_ENABLED=1
export CGO_LDFLAGS="\"-L$native_search_lib\" ${CGO_LDFLAGS:-}"
# A Nix-provided clang on macOS may not find the system SDK libraries.
if [ "$(uname -s)" = Darwin ] && [ "${GOOS:-darwin}" = darwin ]; then
  export CC="${CC:-/usr/bin/clang}"
  export SDKROOT="${SDKROOT:-$(xcrun --show-sdk-path)}"
fi
export GOFLAGS="${GOFLAGS:-} -tags=tantivy"
exec go "$@"
