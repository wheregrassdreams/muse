#!/bin/sh
# Architecture guard: layering plus the public-package boundary.
# Each public -> internal import is checked as its own edge so one known
# exception cannot hide the others.
set -eu
cd "$(dirname "$0")/.."

sh scripts/check-layering.sh

edges=$(go list -f '{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}' \
    ./document/... ./vault/... ./search/... ./platform/... 2>/dev/null |
    awk '$2 ~ /tarn\/internal\//')
# Known exception until platform's workspace store moves to DTOs.
violations=$(printf '%s\n' "$edges" |
    grep -v -E '^github.com/wheregrassdreams/tarn/platform github.com/wheregrassdreams/tarn/internal/(core/workspace|agent)$' || true)
if [ -n "$violations" ]; then
    echo "architecture: public packages must not import internal:" >&2
    printf '%s\n' "$violations" >&2
    exit 1
fi
echo "architecture: ok (known platform workspace/agent edges)"
