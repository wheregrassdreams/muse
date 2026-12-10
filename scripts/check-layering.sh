#!/bin/sh
# Layering guard for the target architecture (docs/architecture-target.md).
#
# This is intentionally narrower than the old check-architecture.sh: it checks
# the direction between the new layers, not historical path strings. Public
# packages' remaining internal imports are reported by P6.7.
set -eu

cd "$(dirname "$0")/.."

fail=0

imports() {
    go list -f '{{.ImportPath}} {{join .Imports " "}}' "$@" 2>/dev/null
}

# internal/core is pure state and rules: no MyGo, no UI/shell/application.
if imports ./internal/core/... | grep -E 'github\.com/egoist/mygo|tarn/internal/(ui|shell|application|editor|boot)(/| |$)'; then
    echo "layering: internal/core must not import MyGo, ui, shell, application, editor or boot" >&2
    fail=1
fi

# internal/application is use cases and ports: no MyGo, no UI/shell/editor.
if [ -d internal/application ]; then
    if imports ./internal/application/... | grep -E 'github\.com/egoist/mygo|tarn/internal/(ui|shell|editor)(/| |$)'; then
        echo "layering: internal/application must not import MyGo, ui, shell or editor" >&2
        fail=1
    fi
fi

# internal/ui is the design system: no application/shell/core.
if imports ./internal/ui/... | grep -E 'tarn/internal/(application|shell|core)(/| |$)'; then
    echo "layering: internal/ui must not import application, shell or core" >&2
    fail=1
fi

# Feature views under shell must not own application use cases through the back
# door: shell may import application, but application must not import shell
# (checked above). Keep this placeholder for the P6.4 move.

if [ "$fail" -ne 0 ]; then
    exit 1
fi
echo "layering: ok"
