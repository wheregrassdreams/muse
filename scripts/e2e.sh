#!/bin/sh
# Run black-box end-to-end tests (build tag `e2e`) from the repository root.
# Extra arguments are passed to `go test`, for example:
#   sh scripts/e2e.sh -run TestVaultSessionFlow -v
set -eu
cd "$(dirname "$0")/.."
exec env CGO_ENABLED=0 go test -tags=e2e -count=1 -p 1 ./e2e/... "$@"
