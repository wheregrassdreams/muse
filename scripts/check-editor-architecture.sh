#!/bin/sh
# Editor independence guard (E0/E4, docs/editor-independent-design.md §7.6).
#
# The editor implementation (`internal/editor`) and the public facade (`editor/`)
# must never import the shell or the application wiring, and after E4 must not
# import Tarn's migrated domain packages: document, vault, search, i18n, cache,
# platform or internal/copy. After E6a they must not import Tarn's pane hosting
# contract (`internal/ui/panes/hosting`): pane adaptation lives in the shell
# noteeditor adapter. The in-tree engine (`editor/core/...`) is headless: it
# may import only itself within Tarn and no MyGo package. Concrete domain
# adapters live in the shell root (`editor_ports.go`, `editor_text.go`). The
# script also prints the remaining allowed edges — Tarn's internal UI packages
# and the public markdown/images, markdown/render and typography libraries —
# so the independence debt stays visible until E7.
set -eu
cd "$(dirname "$0")/.."

tmp=${TMPDIR:-/tmp}/editor-architecture.$$
trap 'rm -f "$tmp.imports" "$tmp.allowed" "$tmp.forbidden" "$tmp.unexpected" "$tmp.core"' EXIT
mkdir -p "${tmp%/*}"

patterns="./internal/editor/..."
if [ -d editor ]; then
    patterns="$patterns ./editor/..."
fi

go list -f '{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}{{range .TestImports}}{{$p}} {{.}}{{"\n"}}{{end}}{{range .XTestImports}}{{$p}} {{.}}{{"\n"}}{{end}}' $patterns >"$tmp.imports"

# Migrated domain packages and the shell/application boundary.
awk '
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\/internal\/(shell|application)(\/|$)/ ||
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\/internal\/copy(\/|$)/ ||
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\/internal\/ui\/panes\/hosting(\/|$)/ ||
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\/(cache|document|i18n|platform|search|vault)(\/|$)/ { print }
' "$tmp.imports" | sort -u >"$tmp.forbidden"
if [ -s "$tmp.forbidden" ]; then
    echo "editor-architecture: forbidden imports (domain packages, internal/shell/application or pane hosting):" >&2
    cat "$tmp.forbidden" >&2
    exit 1
fi
echo "editor-architecture: ok (internal/editor and editor/ have no domain, internal/shell, internal/application or pane hosting imports)"

# The in-tree engine is headless: within Tarn it may import only editor/core
# packages (its own subpackages), and it must not import MyGo/UI packages.
awk '
    $1 ~ /^github\.com\/wheregrassdreams\/tarn\/editor\/core(\/|$)/ &&
    (($2 ~ /^github\.com\/wheregrassdreams\/tarn\// &&
      $2 !~ /^github\.com\/wheregrassdreams\/tarn\/editor\/core(\/|$)/) ||
     $2 ~ /^github\.com\/egoist\/mygo(\/|$)/) { print }
' "$tmp.imports" | sort -u >"$tmp.core"
if [ -s "$tmp.core" ]; then
    echo "editor-architecture: editor/core must stay headless (no Tarn packages outside editor/core, no MyGo):" >&2
    cat "$tmp.core" >&2
    exit 1
fi
echo "editor-architecture: ok (editor/core is headless: no other Tarn packages, no MyGo)"

# Allowlist every remaining Tarn edge. Own editor packages, the public facade
# and its port package, internal UI, and the public markdown/images,
# markdown/render (including math) and typography libraries are allowed.
awk '
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\// &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/internal\/editor(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/editor(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/internal\/ui(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/markdown\/images(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/markdown\/render(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/typography(\/|$)/ { print }
' "$tmp.imports" | sort -u >"$tmp.unexpected"
if [ -s "$tmp.unexpected" ]; then
    echo "editor-architecture: unexpected Tarn imports outside the allowed UI/public-library set:" >&2
    cat "$tmp.unexpected" >&2
    exit 1
fi

# Tarn edges other than the editor's own packages. MyGo and external
# libraries are allowed dependencies and are not part of this report.
awk '
    $1 ~ /^github\.com\/wheregrassdreams\/tarn\/internal\/editor(\/|$)/ &&
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\// &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/internal\/editor(\/|$)/ &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/editor(\/|$)/ {
        print $1, $2
    }
' "$tmp.imports" | sort -u >"$tmp.allowed"

echo "editor-architecture: allowed Tarn UI/public-library edges used by internal/editor:"
if [ -s "$tmp.allowed" ]; then
    while read -r from to; do
        short_from=${from#github.com/wheregrassdreams/tarn/}
        short_to=${to#github.com/wheregrassdreams/tarn/}
        case "$short_to" in
            internal/ui/*) kind=ui ;;
            markdown/images|markdown/images/*|markdown/render|markdown/render/*|typography|typography/*) kind=public-lib ;;
            *) kind=other ;;
        esac
        printf '  %-42s -> %-38s [%s]\n' "$short_from" "$short_to" "$kind"
    done <"$tmp.allowed"
    awk '
        {
            to = $2
            sub(/^github\.com\/wheregrassdreams\/tarn\//, "", to)
            if (to ~ /^internal\/ui\//) { ui[to] = 1; uiedges++ }
            else if (to ~ /^(markdown\/images|markdown\/render|typography)(\/|$)/) { lib[to] = 1; libedges++ }
            else { other[to] = 1; otheredges++ }
        }
        END {
            printf "  summary: %d UI package(s) (%d edge(s)), %d public library package(s) (%d edge(s)), %d other allowed package(s) (%d edge(s))\n",
                length(ui), uiedges, length(lib), libedges, length(other), otheredges
        }
    ' "$tmp.allowed"
else
    echo "  (none)"
fi

# The public facade may also import internal/editor and internal/editor/provider;
# print those expected edges separately without counting them as debt.
echo "editor-architecture: public facade edges:"
awk '
    $1 ~ /^github\.com\/wheregrassdreams\/tarn\/editor(\/|$)/ &&
    $2 ~ /^github\.com\/wheregrassdreams\/tarn\// &&
    $2 !~ /^github\.com\/wheregrassdreams\/tarn\/editor(\/|$)/ {
        print $1, $2
    }
' "$tmp.imports" | sort -u | while read -r from to; do
    short_from=${from#github.com/wheregrassdreams/tarn/}
    short_to=${to#github.com/wheregrassdreams/tarn/}
    printf '  %-42s -> %-38s [facade]\n' "$short_from" "$short_to"
done
