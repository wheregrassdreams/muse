#!/bin/sh
# Headless Go test runner for MyGo/tarn on Linux.
#
# Ensures purego/dlopen can locate the Pango/Cairo/GLib/HarfBuzz/Fontconfig
# shared libraries needed by MyGo's Linux text shaping engine (pango_linux.go),
# then executes `CGO_ENABLED=0 go test` inside the Go module directory.
#
# Usage:
#   sh tools/headless/test.sh [go test args...]
#   (defaults to `./...` when no arguments are passed)
#
# Resolution order on Linux:
#   1. Local extracted libs under tools/headless/libs-root/ (Mode B fallback
#      for non-NixOS distros without sudo, e.g. `dpkg -x` into libs-root/).
#   2. NixOS /nix/store auto-closure: derives ABI-matched lib dirs from
#      libpangocairo-1.0.so.0 via ldd (only the libraries MyGo dlopens, never
#      prepending glibc).
#   3. System loader paths (standard Debian/Ubuntu/Fedora/macOS installs).

set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)

prepend_ld_path() {
    dir=$1
    [ -d "$dir" ] || return 0
    case ":${LD_LIBRARY_PATH:-}:" in
        *":$dir:"*) return 0 ;;
    esac
    if [ -n "${LD_LIBRARY_PATH:-}" ]; then
        LD_LIBRARY_PATH="$dir:$LD_LIBRARY_PATH"
    else
        LD_LIBRARY_PATH="$dir"
    fi
}

if [ "$(uname -s)" = "Linux" ]; then
    # 1. Local Mode B extraction root (if present).
    LIBS_ROOT="$SCRIPT_DIR/libs-root"
    if [ -d "$LIBS_ROOT" ]; then
        for sub in \
            "$LIBS_ROOT/usr/lib/x86_64-linux-gnu" \
            "$LIBS_ROOT/usr/lib/aarch64-linux-gnu" \
            "$LIBS_ROOT/usr/lib" \
            "$LIBS_ROOT/lib"
        do
            prepend_ld_path "$sub"
        done
        if [ -z "${FONTCONFIG_PATH:-}" ] && [ -d "$LIBS_ROOT/etc/fonts" ]; then
            FONTCONFIG_PATH="$LIBS_ROOT/etc/fonts"
            export FONTCONFIG_PATH
        fi
    fi

    # 2. NixOS /nix/store auto-closure (only when /nix/store exists and no
    #    libgobject-2.0.so.0 is already available in LD_LIBRARY_PATH).
    have_gobject=0
    OLD_IFS=$IFS
    IFS=:
    for d in ${LD_LIBRARY_PATH:-}; do
        if [ -f "$d/libgobject-2.0.so.0" ]; then
            have_gobject=1
            break
        fi
    done
    IFS=$OLD_IFS

    if [ "$have_gobject" -eq 0 ] && [ -d /nix/store ]; then
        pango_cairo=""
        for cand in /nix/store/*-pango-*/lib/libpangocairo-1.0.so.0; do
            if [ -f "$cand" ]; then
                pango_cairo=$cand
            fi
        done
        if [ -n "$pango_cairo" ]; then
            prepend_ld_path "$(dirname -- "$pango_cairo")"
            if command -v ldd >/dev/null 2>&1; then
                # Extract only the exact ABI-matched dirs MyGo dlopens (never glibc).
                nix_dirs=$(ldd "$pango_cairo" 2>/dev/null | awk '
                    $1 ~ /^(libgobject-2\.0|libglib-2\.0|libgio-2\.0|libpango-1\.0|libpangocairo-1\.0|libpangoft2-1\.0|libcairo|libharfbuzz|libfontconfig)\.so/ && $3 ~ /^\// {
                        path = $3
                        sub(/\/[^\/]+$/, "", path)
                        if (!seen[path]++) print path
                    }
                ')
                for d in $nix_dirs; do
                    prepend_ld_path "$d"
                done
            fi
        fi
    fi

    if [ -n "${LD_LIBRARY_PATH:-}" ]; then
        export LD_LIBRARY_PATH
    fi
fi

# Support both pre-P3 (native/go.mod) and post-P3 (repo-root go.mod) layouts.
if [ -f "$REPO_ROOT/native/go.mod" ]; then
    MOD_DIR="$REPO_ROOT/native"
else
    MOD_DIR="$REPO_ROOT"
fi

if [ "${HEADLESS_VERBOSE:-0}" = "1" ]; then
    printf 'headless: MOD_DIR=%s\n' "$MOD_DIR" >&2
    printf 'headless: LD_LIBRARY_PATH=%s\n' "${LD_LIBRARY_PATH:-}" >&2
    printf 'headless: FONTCONFIG_PATH=%s\n' "${FONTCONFIG_PATH:-}" >&2
fi

cd "$MOD_DIR"
export CGO_ENABLED=0

if [ "$#" -eq 0 ]; then
    exec go test ./...
else
    exec go test "$@"
fi
