#!/bin/sh
# Package-layout guard for internal/shell (docs/shell-design.md §3, §5, §7).
#
# The design freezes the target tree and its vocabulary. This guard checks the
# tree at package granularity:
#
#   1. package name = directory name; the root package is `shell`.
#   2. every package lives inside the frozen tree: the root, plus
#      contract/layout/chrome/sidebar/overlay/window/noteeditor, plus
#      features/<feature> for the frozen feature list. `features/settings` may
#      be absent (it lands with S5b). A subpackage is only allowed under
#      features/*, where nested packages are part of the target tree.
#   3. no empty directories. A container directory that holds only
#      subpackages (such as features/) is fine.
#   4. no `*host` or `*_page` directory/package names, and no root
#      `internal/shell/*_adapter.go` files. The editor surface adapters
#      `noteeditor/editor_surface_adapter.go` and `noteeditor/native_adapter.go`
#      are part of the target tree and are intentionally not matched: the
#      adapter glob below applies to the root directory only.
#   5. Page is shell-disallowed vocabulary: no `Page*` type and no
#      `...Page...` function in layout/window/chrome/sidebar/overlay/contract
#      or in the root production files. noteeditor and internal/editor are the
#      editor/render layer, where Page is a real document page/paper, and are
#      excluded. The root production files keep one editor-surface helper,
#      `newTabPreviewPage`, which returns `*editor.Editor`; a root function whose
#      name ends in Page and whose signature names editor.* is editor wiring,
#      not shell Page, and is reported as an allowed exception, not a violation.
#
# The script is read-only and safe to run repeatedly.
#
#   sh scripts/check-shell-packages.sh
set -eu
cd "$(dirname "$0")/.."

fail=0

violation() {
    printf 'shell-packages: %s\n' "$*" >&2
    fail=1
}

allowed_top=' contract layout chrome sidebar overlay window noteeditor features '
allowed_features=' agent backlinks dialogs explorer linkpeek naviconpicker outline palette properties search settings tabs vaulthome viewer '

packages=$(go list -f '{{.Name}}|{{.Dir}}' ./internal/shell/...) || {
    echo "shell-packages: go list ./internal/shell/... failed" >&2
    exit 1
}

pkg_count=0
while IFS='|' read -r name dir; do
    [ -n "$dir" ] || continue
    pkg_count=$((pkg_count + 1))
    rel=${dir#"$PWD"/}
    base=${rel##*/}

    case "$name" in
        *host | *_page)
            violation "package $name in $rel: banned package name (*host / *_page)"
            ;;
    esac
    if [ "$name" != "$base" ]; then
        violation "package $name in $rel: package name must equal directory name '$base'"
    fi

    pkgrel=${rel#internal/shell}
    pkgrel=${pkgrel#/}
    case "$pkgrel" in
        '')
            # The root package: covered by the name = directory rule above.
            ;;
        features)
            violation "package $name in $rel: features/ is a container directory and must not hold a package"
            ;;
        features/*)
            feature=${pkgrel#features/}
            feature=${feature%%/*}
            case " $allowed_features " in
                *" $feature "*) ;;
                *) violation "package $name in $rel: feature '$feature' is outside the frozen target tree" ;;
            esac
            ;;
        */*)
            top=${pkgrel%%/*}
            violation "package $name in $rel: subpackage of '$top' is outside the frozen target tree"
            ;;
        *)
            case "$allowed_top" in
                *" $pkgrel "*)
                    ;;
                *) violation "package $name in $rel: '$pkgrel' is outside the frozen target tree" ;;
            esac
            ;;
    esac
done <<EOF
$packages
EOF

# Directories without a package can still violate the tree: ban empty ones and
# the banned naming schemes, whether or not they contain Go files.
dir_count=0
while IFS= read -r dir; do
    [ -n "$dir" ] || continue
    dir_count=$((dir_count + 1))
    base=${dir##*/}
    case "$base" in
        *host | *_page) violation "directory $dir: banned name (*host / *_page)" ;;
    esac
done <<EOF
$(find internal/shell -type d | sort)
EOF

while IFS= read -r dir; do
    [ -n "$dir" ] || continue
    violation "empty directory $dir"
done <<EOF
$(find internal/shell -type d -empty | sort)
EOF

# The root may not grow adapter files again (docs/shell-design.md §5). This glob
# is root-only on purpose: noteeditor's editor_surface_adapter.go and
# native_adapter.go are the allowed editor surface adapters.
for file in internal/shell/*_adapter.go; do
    [ -f "$file" ] || continue
    violation "file $file: root *_adapter.go is not allowed; move editor surface adapters to noteeditor/"
done

# Page is shell vocabulary only for editor/rendering. Scan production files in
# the root and the structural packages; noteeditor (and internal/editor) are the
# editor layer and are excluded.
page_violations=$(
    for file in internal/shell/*.go \
        internal/shell/layout/*.go \
        internal/shell/window/*.go \
        internal/shell/chrome/*.go \
        internal/shell/sidebar/*.go \
        internal/shell/overlay/*.go \
        internal/shell/contract/*.go; do
        [ -f "$file" ] || continue
        case "$file" in
            *_test.go) continue ;;
        esac
        awk '
            function has_page(name) {
                return (name ~ /(^|_)[Pp]age($|[A-Z0-9_])/ ||
                        name ~ /[a-z0-9][Pp]age($|[A-Z0-9_])/)
            }
            function root_file() {
                return (FILENAME ~ /^internal\/shell\/[^\/]+\.go$/)
            }
            /^[[:space:]]*type[[:space:]]*\([[:space:]]*$/ {
                in_types = 1
                depth = 0
                next
            }
            in_types {
                if (depth == 0 && $0 ~ /^[[:space:]]*\)[[:space:]]*$/) {
                    in_types = 0
                    next
                }
                if (depth == 0 && $0 !~ /^[[:space:]]*(\/\/|$)/) {
                    name = $1
                    sub(/\[.*/, "", name)
                    if (has_page(name)) {
                        printf "%s:%d: type %s is shell Page vocabulary\n", FILENAME, FNR, name
                    }
                }
                depth += gsub(/\{/, "{") - gsub(/\}/, "}")
                if (depth < 0) depth = 0
                next
            }
            /^[[:space:]]*type[[:space:]]+/ {
                name = $2
                if (name != "(") {
                    sub(/\[.*/, "", name)
                    if (has_page(name)) {
                        printf "%s:%d: type %s is shell Page vocabulary\n", FILENAME, FNR, name
                    }
                }
                next
            }
            /^[[:space:]]*func[[:space:]]+/ {
                line = $0
                rest = line
                sub(/^[[:space:]]*func[[:space:]]+/, "", rest)
                if (rest ~ /^\(/) {
                    sub(/^\([^)]*\)[[:space:]]*/, "", rest)
                }
                name = rest
                sub(/[^A-Za-z0-9_].*/, "", name)
                if (!has_page(name)) next
                if (root_file() && name ~ /[Pp]age$/ && line ~ /editor\./) next
                printf "%s:%d: func %s is shell Page vocabulary\n", FILENAME, FNR, name
            }
        ' "$file"
    done
)
while IFS= read -r line; do
    [ -n "$line" ] || continue
    violation "$line"
done <<EOF
$page_violations
EOF

if [ "$fail" -ne 0 ]; then
    echo "shell-packages: internal/shell layout violates the frozen tree in docs/shell-design.md" >&2
    exit 1
fi

echo "shell-packages: ok ($pkg_count package(s), $dir_count directories; target tree, names and empty dirs clean)"
echo "shell-packages: ok (no shell Page* type or ...Page... function outside the editor layer)"
