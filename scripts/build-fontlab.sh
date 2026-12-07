#!/bin/sh
# Builds the development tool that compares document faces in a live window.
#
#   sh scripts/build-fontlab.sh [out.exe]
#
# A normal build takes native/fontlab/stub.go and has no lab in it at all; this
# one adds -tags fontlab, which swaps the stub for the real package: the
# candidate faces are embedded. The rows themselves register into the Style
# Lab panel, so the build also mounts -tags stylelab and the switches are under
# View → Style Lab. Its binary is deliberately bigger and separately named, so
# a lab build cannot be mistaken for the one people run.
#
# The faces themselves are fetched, not committed: run
# `sh native/fontlab/fonts/fetch.sh` once before the first lab build.
set -eu

repo=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
out=${1:-$repo/out/Muse-fontlab.exe}
case "$out" in
  /*) ;;
  *) out="$repo/$out" ;;
esac

if ! ls "$repo"/native/fontlab/fonts/*.ttf >/dev/null 2>&1; then
  echo "build-fontlab: no faces in native/fontlab/fonts; run native/fontlab/fonts/fetch.sh first" >&2
  exit 1
fi

mkdir -p "$(dirname -- "$out")"
cd "$repo"
exec env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -C native -tags fontlab,stylelab -o "$out" ./cmd/muse-native
