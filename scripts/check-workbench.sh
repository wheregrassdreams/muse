#!/bin/sh
# Dependency guard for internal/shell/workbench (docs/workbench-roadmap.md W4).
#
# workbench is the window assembly host, not a feature container. It may depend
# on the allowed host packages, the design system and public packages, but never
# on feature or editor implementations. Only production imports are checked:
# workbench tests may still import feature packages to build fixtures.
#
# Allowed shell dependencies: layout, chrome, sidebarhost, overlay, contract
# (and their subpackages). Everything under internal/ui and all public packages
# are allowed as well.
set -eu

cd "$(dirname "$0")/.."

pkg_root=$(go list -f '{{.ImportPath}}' ./internal/shell/workbench) || {
    echo "workbench: go list ./internal/shell/workbench failed" >&2
    exit 1
}
module=${pkg_root%/internal/shell/workbench}

packages=$(go list -f '{{.Dir}}|{{.ImportPath}}|{{join .Imports " "}}' ./internal/shell/workbench/...) || {
    echo "workbench: go list ./internal/shell/workbench/... failed" >&2
    exit 1
}

fail=0

# find_file DIR IMPORT: print the production file importing IMPORT, if any.
find_file() {
    for file in "$1"/*.go; do
        case "$file" in
            *_test.go) continue ;;
        esac
        if grep -qF "\"$2\"" "$file"; then
            printf '%s' "${file#"$PWD"/}"
            return 0
        fi
    done
}

# report PACKAGE DIR IMPORT REASON
report() {
    file=$(find_file "$2" "$3")
    if [ -n "$file" ]; then
        printf 'workbench: %s: %s imports %s (%s)\n' "$1" "$file" "$3" "$4" >&2
    else
        printf 'workbench: %s imports %s (%s)\n' "$1" "$3" "$4" >&2
    fi
    fail=1
}

while IFS='|' read -r dir pkg imports; do
    # shellcheck disable=SC2086 # import paths are space-separated by go list
    for imp in $imports; do
        case "$imp" in
            "$module/internal/shell/features" | "$module/internal/shell/features/"*)
                report "$pkg" "$dir" "$imp" "feature implementation"
                ;;
            "$module/internal/shell/editor" | "$module/internal/shell/editor/"*)
                report "$pkg" "$dir" "$imp" "editor implementation"
                ;;
            "$module/internal/shell")
                report "$pkg" "$dir" "$imp" "shell root"
                ;;
            "$module/internal/shell/"*)
                rel=${imp#"$module/internal/shell/"}
                case "$rel" in
                    layout | layout/* | chrome | chrome/* | \
                        sidebarhost | sidebarhost/* | overlay | overlay/* | \
                        contract | contract/*)
                        ;;
                    *)
                        report "$pkg" "$dir" "$imp" "not an allowed shell package"
                        ;;
                esac
                ;;
        esac
    done
done <<EOF
$packages
EOF

if [ "$fail" -ne 0 ]; then
    echo "workbench: internal/shell/workbench must not import internal/shell/features/* or internal/shell/editor/*" >&2
    echo "workbench: allowed shell dependencies are layout, chrome, sidebarhost, overlay and contract" >&2
    exit 1
fi

count=$(printf '%s\n' "$packages" | grep -c . || true)
echo "workbench: ok ($count package(s), no feature/editor imports)"
