#!/bin/sh
# Architecture guard: layering plus the public-package boundary.
# Every public package must stay free of internal/* imports.
set -eu
cd "$(dirname "$0")/.."

sh scripts/check-layering.sh
# The internal/shell design is frozen (docs/shell-design.md). An unauthorized
# edit must fail the architecture check, not pass silently.
sh scripts/check-shell-design.sh

edges=$(go list -f '{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}' \
    ./document/... ./vault/... ./search/... ./platform/... \
    ./config/... ./i18n/... ./cache/... ./workspace/... ./events/... \
    ./typography/... ./markdown/... ./agent/... 2>/dev/null |
    awk '$2 ~ /tarn\/internal\//')
if [ -n "$edges" ]; then
    echo "architecture: public packages must not import internal:" >&2
    printf '%s\n' "$edges" >&2
    exit 1
fi
echo "architecture: ok (public packages have no internal imports)"
