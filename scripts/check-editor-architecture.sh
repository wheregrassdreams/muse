#!/bin/sh
# Editor independence guard (E0, docs/editor-independent-design.md §7.6).
#
# The editor implementation (`internal/editor`) and the public facade
# (`editor/`) must never import the shell or the application wiring. Those
# packages belong to the host adapter (`internal/shell/noteeditor`), not to
# the editor core. The script also prints the allowed Tarn UI/domain edges the
# editor still depends on so that the independence debt stays visible until
# E4/E7 remove it.
set -eu
cd "$(dirname "$0")/.."

tmp=${TMPDIR:-/tmp}/editor-architecture.$$
trap 'rm -f "$tmp.imports" "$tmp.allowed"' EXIT
mkdir -p "${tmp%/*}"

patterns="./internal/editor/..."
if [ -d editor ]; then
    patterns="$patterns ./editor/..."
fi

go list -f '{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}{{range .TestImports}}{{$p}} {{.}}{{"\n"}}{{end}}{{range .XTestImports}}{{$p}} {{.}}{{"\n"}}{{end}}' $patterns >"$tmp.imports"

forbidden=$(awk '
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\/internal\/(shell|application)(\/|$)/ { print }
' "$tmp.imports" | sort -u)
if [ -n "$forbidden" ]; then
    echo "editor-architecture: forbidden imports (internal/shell, internal/application):" >&2
    printf '%s\n' "$forbidden" >&2
    exit 1
fi
echo "editor-architecture: ok (internal/editor and editor/ have no internal/shell or internal/application imports)"

# Tarn edges other than the editor's own packages. MyGo and muse-editor are
# allowed library dependencies and are not part of this debt report.
awk '
    $1 ~ /^github\.com\/wheregrassdreams\/tarn\/internal\/editor(\/|$)/ &&
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\// &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/internal\/editor(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/editor(\/|$)/ {
        print $1, $2
    }
' "$tmp.imports" | sort -u >"$tmp.allowed"

echo "editor-architecture: allowed Tarn UI/domain edges used by internal/editor:"
if [ -s "$tmp.allowed" ]; then
    while read -r from to; do
        short_from=${from#github.com/wheregrassdreams/tarn/}
        short_to=${to#github.com/wheregrassdreams/tarn/}
        case "$short_to" in
            internal/ui/*) kind=ui ;;
            internal/*)    kind=internal ;;
            *)             kind=domain ;;
        esac
        printf '  %-42s -> %-38s [%s]\n' "$short_from" "$short_to" "$kind"
    done <"$tmp.allowed"
    awk '
        {
            to = $2
            sub(/^github\.com\/wheregrassdreams\/tarn\//, "", to)
            if (to ~ /^internal\/ui\//) { ui[to] = 1; uiedges++ }
            else if (to ~ /^internal\//) { internal[to] = 1; internaledges++ }
            else { domain[to] = 1; domainedges++ }
        }
        END {
            printf "  summary: %d UI package(s) (%d edge(s)), %d domain package(s) (%d edge(s)), %d other internal package(s) (%d edge(s))\n",
                length(ui), uiedges, length(domain), domainedges, length(internal), internaledges
        }
    ' "$tmp.allowed"
else
    echo "  (none)"
fi
