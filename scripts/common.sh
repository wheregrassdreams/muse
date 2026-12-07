#!/bin/sh
# Shared paths and build helpers for Muse's local scripts.
# Source this file; it is not meant to run on its own:
#
#   . "$(dirname "$0")/common.sh"
set -eu

muse_scripts_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
muse_root=$(CDPATH= cd -- "$muse_scripts_dir/.." && pwd)
. "$muse_scripts_dir/signing.sh"

muse_generate() {
  sh "$muse_scripts_dir/generate.sh"
}

# muse_go_build <output>
# Builds cmd/muse-native without regenerating locale code. Outputs are absolute
# so callers cannot accidentally depend on their current directory. The _muse_
# prefix keeps helper variables from overwriting a caller's own globals.
muse_go_build() {
  _muse_out=$1
  case "$_muse_out" in
    /*) ;;
    *) _muse_out="$muse_root/$_muse_out" ;;
  esac
  mkdir -p "$(dirname -- "$_muse_out")"
  sh "$muse_scripts_dir/go.sh" build -C "$muse_root/native" -o "$_muse_out" ./cmd/muse-native
}

# muse_build <output>
# Regenerates MyGo artifacts, then builds the app.
muse_build() {
  muse_generate
  muse_go_build "$1"
}

# muse_sign <binary>
# Signs with the stable local identity so macOS keeps TCC grants across builds.
muse_sign() {
  _muse_sign_path=$1
  _muse_identity=$(mygo_sign_identity)
  if [ -n "$_muse_identity" ] && command -v codesign >/dev/null 2>&1; then
    codesign --force --sign "$_muse_identity" --timestamp=none "$_muse_sign_path"
  elif [ "$(uname -s)" = Darwin ]; then
    echo "warning: no Apple Development identity found; Muse is unsigned," >&2
    echo "         so macOS asks for permissions again after every rebuild." >&2
  fi
}

# muse_sdk_stamp <binary>
# AppKit picks the window chrome from the SDK a binary was linked against, not
# from the system it runs on. The Tantivy build links through the Command Line
# Tools' SDK, which is older than the system, so the window would keep the older
# look; restamp the binary to the running system's SDK.
muse_sdk_stamp() {
  [ "$(uname -s)" = Darwin ] || return 0
  command -v vtool >/dev/null 2>&1 || return 0
  _muse_sys=$(sw_vers -productVersion)
  case "$_muse_sys" in
    1[0-9].*|2[0-5].*) return 0 ;;
  esac
  _muse_minos=$(vtool -show-build "$1" 2>/dev/null | awk '/minos/{print $2; exit}')
  _muse_tmp="$1.sdk"
  if vtool -set-build-version macos "${_muse_minos:-13.0}" "$_muse_sys" -replace \
      -output "$_muse_tmp" "$1" >/dev/null 2>&1; then
    mv "$_muse_tmp" "$1"
  fi
  rm -f "$_muse_tmp"
}

muse_build_signed() {
  muse_build "$1"
  muse_sdk_stamp "$1"
  muse_sign "$1"
}
