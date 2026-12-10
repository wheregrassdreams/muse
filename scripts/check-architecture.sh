#!/bin/sh
# Architecture guard: layering plus the public-package boundary.
# Known exception until P6.7 removes it: platform implements the internal
# workspace store, so it currently imports internal/core/workspace.
set -eu
cd "$(dirname "$0")/.."

sh scripts/check-layering.sh

violations=$(go list -f '{{.ImportPath}} {{join .Imports " "}}' ./document/... ./vault/... ./search/... ./platform/... 2>/dev/null |
    grep -E 'tarn/internal/' |
    grep -v -E '^github.com/wheregrassdreams/tarn/platform .*tarn/internal/core/workspace|^github.com/wheregrassdreams/tarn/document .*tarn/internal/events|^github.com/wheregrassdreams/tarn/document/frontmatter .*tarn/internal/i18n|^github.com/wheregrassdreams/tarn/vault .*tarn/internal/markdown/images' || true)
if [ -n "$violations" ]; then
    echo "architecture: public packages must not import internal:" >&2
    echo "$violations" >&2
    exit 1
fi
echo "architecture: ok (known public->internal exceptions: platform/workspace, document/events, frontmatter/i18n, vault/markdown-images)"
