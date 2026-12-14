#!/bin/sh
# Freeze guard for docs/shell-design.md (docs/shell-design.md is the FROZEN
# internal/shell design; see its change-control section).
#
#   sh scripts/check-shell-design.sh            verify the design hash
#   sh scripts/check-shell-design.sh --update   owner-authorized relock
#
# The lock exists so an agent cannot quietly rewrite the design while
# implementing it. Only the owner may authorize a design change and run
# --update.
set -eu
cd "$(dirname "$0")/.."

design=docs/shell-design.md
lock=docs/shell-design.sha256

hash_file() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    else
        shasum -a 256 "$1" | awk '{print $1}'
    fi
}

if [ "${1:-}" = "--update" ]; then
    hash_file "$design" >"$lock"
    echo "shell-design: lock updated ($(cat "$lock"))"
    exit 0
fi

if [ ! -f "$design" ]; then
    echo "shell-design: $design is missing" >&2
    exit 1
fi
if [ ! -f "$lock" ]; then
    echo "shell-design: $lock is missing; run: sh scripts/check-shell-design.sh --update" >&2
    exit 1
fi

want=$(cat "$lock")
got=$(hash_file "$design")
if [ "$want" != "$got" ]; then
    echo "shell-design: docs/shell-design.md changed without owner authorization" >&2
    echo "shell-design: locked $want" >&2
    echo "shell-design: actual $got" >&2
    echo "shell-design: revert the design, or obtain owner authorization and run --update" >&2
    exit 1
fi
echo "shell-design: ok (frozen design unchanged)"
