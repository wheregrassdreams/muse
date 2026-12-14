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

# Feature views under shell must not reach back into the shell root or the
# window package: the dependency runs shell -> features, never the reverse.
# (application must not import shell either, checked above.)
if imports ./internal/shell/features/... | grep -E 'tarn/internal/shell( |$)|tarn/internal/shell/window( |$)'; then
    echo "layering: internal/shell/features must not import the shell root or window" >&2
    fail=1
fi

# window is the window assembly host, not a feature container: it must not
# import feature/editor implementations (docs/shell-design.md §5).
if ! sh scripts/check-window.sh; then
    echo "layering: window dependency boundary failed" >&2
    fail=1
fi

if [ "$fail" -ne 0 ]; then
    exit 1
fi
echo "layering: ok"
