#!/bin/sh
# Run `go build`/`go test` for this worktree on a remote SSH host.
#
# The current working tree (including uncommitted changes) is synced to a
# scratch directory on the remote host, then Go runs there with CGO_ENABLED=0.
# The remote copy is never a git checkout: only files are copied, no history.
#
# Usage:
#   tools/test-remote.sh                      # sync + `go build ./...`
#   tools/test-remote.sh ./internal/shell/... -count=1
#   tools/test-remote.sh --heavy              # app + editor + ui tests
#   tools/test-remote.sh --heavy -run TestFoo
#   tools/test-remote.sh --no-vendor ./internal/shell/features/backlinks
#
# Because a scratch host usually has no outbound network, dependencies are
# vendored locally (`go mod vendor`, ~110 MB) and shipped with the tree; the
# remote run uses -mod=vendor and GOPROXY=off. Pass --no-vendor to use the
# host's own module cache/network instead.
#
# Environment:
#   REMOTE_HOST     SSH host (default: moon)
#   REMOTE_ROOT     scratch dir on host (default: /tmp/tarn-remote-<uid>)
#   REMOTE_GO       remote go binary (default: go)
#   REMOTE_GOFLAGS  extra GOFLAGS for the remote run (default: unset)
#   REMOTE_GOPROXY  GOPROXY for the remote run (default: off with vendor)
#   REMOTE_P        -p build parallelism (default: 4 on a small host)
#   REMOTE_SYNC     auto|rsync|tar transport (default: auto)
#
# Exit status mirrors the remote Go command. Remote output is streamed and
# also kept in a local log whose path is printed at the end. Two runs must not
# share the same REMOTE_ROOT at the same time.

set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)

REMOTE_HOST=${REMOTE_HOST:-moon}
REMOTE_ROOT=${REMOTE_ROOT:-/tmp/tarn-remote-$(id -u)}
REMOTE_GO=${REMOTE_GO:-go}
REMOTE_GOFLAGS=${REMOTE_GOFLAGS:-}
REMOTE_GOPROXY=${REMOTE_GOPROXY:-}
REMOTE_P=${REMOTE_P:-4}

LOG_BASE=${TMPDIR:-/tmp}
LOG_DIR=${LOG_BASE%/}/tarn-remote-logs
LOG_FILE="$LOG_DIR/$(date +%Y%m%d-%H%M%S).log"

usage() {
    sed -n '2,/^$/p' "$0" | sed 's/^# \{0,1\}//'
}

heavy=0
use_vendor=1
while [ $# -gt 0 ]; do
    case "$1" in
        --heavy) heavy=1; shift ;;
        --no-vendor) use_vendor=0; shift ;;
        -h|--help) usage; exit 0 ;;
        --) shift; break ;;
        -*) break ;;   # go flag or package arg: stop option parsing
        *) break ;;
    esac
done

# Work out what to run. No arguments means "just prove it builds"; tests are
# never run implicitly.
run_kind=build
if [ "$heavy" -eq 1 ]; then
    run_kind=test
    if [ $# -eq 0 ]; then
        set -- ./internal/shell/... ./internal/editor/... ./internal/ui/... -count=1
    else
        set -- ./internal/shell/... ./internal/editor/... ./internal/ui/... "$@"
    fi
elif [ $# -gt 0 ]; then
    run_kind=test
else
    set -- ./...
fi

# Single-quote a value for a remote POSIX shell.
shq() {
    printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}

die() {
    printf 'test-remote: %s\n' "$*" >&2
    exit 2
}

case "$REMOTE_ROOT" in
    /tmp/*|/var/tmp/*|"$HOME"/*) ;;
    *) die "REMOTE_ROOT must live under /tmp, /var/tmp or \$HOME (got '$REMOTE_ROOT')" ;;
esac

command -v ssh >/dev/null 2>&1 || die "ssh not found locally"
[ -d "$REPO_ROOT" ] || die "repo root not found: $REPO_ROOT"

started_at=$(date +%s)
printf '==> %s (%s)\n' "remote $REMOTE_HOST" "$run_kind"

# --- Preflight: one round trip for identity, tooling and free space.
info=$(ssh -o BatchMode=yes -o ConnectTimeout=10 "$REMOTE_HOST" \
    'printf "os=%s arch=%s\n" "$(uname -s)" "$(uname -m)"
     printf "go=%s\n" "$(go version 2>/dev/null || echo missing)"
     printf "rsync=%s\n" "$(command -v rsync >/dev/null 2>&1 && echo yes || echo no)"
     printf "tar=%s\n" "$(command -v tar >/dev/null 2>&1 && echo yes || echo no)"
     printf "free_kb=%s\n" "$(df -Pk "$HOME" | awk "NR==2 {print \$4}")"' 2>&1) ||
    die "cannot SSH to $REMOTE_HOST (BatchMode). Check ~/.ssh/config or Tailscale reachability."

echo "$info" | sed 's/^/    /'
remote_go=$(printf '%s\n' "$info" | sed -n 's/^go=//p')
case "$remote_go" in
    missing|"") die "go not found on $REMOTE_HOST" ;;
esac

free_kb=$(printf '%s\n' "$info" | sed -n 's/^free_kb=//p')
if [ -n "$free_kb" ] && [ "$free_kb" -lt 2097152 ]; then
    printf 'test-remote: warning: only %s MB free on %s\n' "$((free_kb / 1024))" "$REMOTE_HOST" >&2
fi

if [ "$heavy" -eq 1 ]; then
    cat <<'EOF'
    --heavy: app + editor + ui test trees (76 packages, 71 with tests).
    Expect minutes of compile/test time, a few GB of GOCACHE, and ~2-4 GB of
    RAM. m1/moon has 8 GB and already swaps, so keep -p at 4, run one heavy
    job at a time, and prefer splitting by package tree if it thrashes.
EOF
fi

# --- Pick the transport once so the worktree and vendor tree agree.
remote_has_rsync=$(printf '%s\n' "$info" | sed -n 's/^rsync=//p')
use_rsync=0
case "${REMOTE_SYNC:-auto}" in
    auto)
        if command -v rsync >/dev/null 2>&1 && [ "$remote_has_rsync" = yes ]; then
            use_rsync=1
        fi
        ;;
    rsync)
        command -v rsync >/dev/null 2>&1 || die "REMOTE_SYNC=rsync but local rsync is missing"
        [ "$remote_has_rsync" = yes ] || die "REMOTE_SYNC=rsync but remote rsync is missing"
        use_rsync=1
        ;;
    tar) use_rsync=0 ;;
    *) die "REMOTE_SYNC must be auto, rsync or tar (got '$REMOTE_SYNC')" ;;
esac

# --- Sync the worktree (not .git) to the remote scratch directory.
if [ "$use_rsync" -eq 1 ]; then
    printf '==> rsync worktree -> %s:%s\n' "$REMOTE_HOST" "$REMOTE_ROOT"
    rsync -a --delete \
        --exclude '.git/' \
        --exclude '.archify/' \
        --exclude '.mygo/' \
        --exclude 'node_modules/' \
        --exclude 'dist/' \
        --exclude 'out/' \
        --exclude 'build/' \
        --exclude 'vendor/' \
        --exclude '.remote-logs/' \
        --exclude '*.test' \
        --exclude '.DS_Store' \
        "$REPO_ROOT/" "$REMOTE_HOST:$REMOTE_ROOT/" ||
        die "rsync failed"
else
    printf '==> tar stream -> %s:%s\n' "$REMOTE_HOST" "$REMOTE_ROOT"
    # Wipe the scratch tree first so deleted files cannot linger.
    ssh -o BatchMode=yes "$REMOTE_HOST" "rm -rf $(shq "$REMOTE_ROOT") && mkdir -p $(shq "$REMOTE_ROOT")" ||
        die "cannot prepare $REMOTE_ROOT"
    tar -C "$REPO_ROOT" -cf - \
        --exclude './.git' --exclude './.archify' --exclude './.mygo' \
        --exclude './node_modules' --exclude './dist' --exclude './out' \
        --exclude './build' --exclude './.remote-logs' \
        --exclude './vendor' \
        --exclude '*.test' --exclude '.DS_Store' . |
        ssh -o BatchMode=yes "$REMOTE_HOST" "tar -xf - -C $(shq "$REMOTE_ROOT")" ||
        die "tar sync failed"
fi

# --- Vendor dependencies locally and ship them. Remote scratch hosts often
# have no internet; a vendor tree makes the remote run self-contained.
VENDOR_DIR=${TMPDIR:-/tmp}/tarn-remote-vendor
if [ "$use_vendor" -eq 1 ]; then
    if ! command -v go >/dev/null 2>&1; then
        printf 'test-remote: warning: local go not found, skipping vendor\n' >&2
        use_vendor=0
    else
        printf '==> go mod vendor (local, for offline remote build)\n'
        rm -rf "$VENDOR_DIR"
        mkdir -p "$VENDOR_DIR"
        if ! (cd "$REPO_ROOT" && go mod vendor -o "$VENDOR_DIR" >/dev/null); then
            printf 'test-remote: warning: go mod vendor failed, using remote module cache\n' >&2
            use_vendor=0
        else
            if [ "$use_rsync" -eq 1 ]; then
                rsync -a --delete "$VENDOR_DIR/" "$REMOTE_HOST:$REMOTE_ROOT/vendor/" ||
                    die "vendor rsync failed"
            else
                tar -C "$VENDOR_DIR" -cf - . |
                    ssh -o BatchMode=yes "$REMOTE_HOST" \
                        "rm -rf $(shq "$REMOTE_ROOT/vendor") && mkdir -p $(shq "$REMOTE_ROOT/vendor") && tar -xf - -C $(shq "$REMOTE_ROOT/vendor")" ||
                    die "vendor tar sync failed"
            fi
        fi
    fi
fi
if [ "$use_vendor" -eq 1 ]; then
    REMOTE_GOFLAGS="-mod=vendor${REMOTE_GOFLAGS:+ $REMOTE_GOFLAGS}"
    [ -n "$REMOTE_GOPROXY" ] || REMOTE_GOPROXY=off
else
    # A stale vendor/ tree from an earlier run must not shadow the module cache.
    case " $REMOTE_GOFLAGS " in
        *" -mod="*) ;;
        *) REMOTE_GOFLAGS="-mod=mod${REMOTE_GOFLAGS:+ $REMOTE_GOFLAGS}" ;;
    esac
fi

# --- Build the remote command. Arguments are quoted individually so flags
# like -run 'Test Foo' survive.
mkdir -p "$LOG_DIR"

remote_cmd="cd $(shq "$REMOTE_ROOT") || exit 3
printf '[remote] %s\\n' \"\$($(shq "$REMOTE_GO") version)\"
t0=\$(date +%s)
CGO_ENABLED=0"
if [ -n "$REMOTE_GOFLAGS" ]; then
    remote_cmd="$remote_cmd GOFLAGS=$(shq "$REMOTE_GOFLAGS")"
fi
if [ -n "$REMOTE_GOPROXY" ]; then
    remote_cmd="$remote_cmd GOPROXY=$(shq "$REMOTE_GOPROXY")"
fi
remote_cmd="$remote_cmd $(shq "$REMOTE_GO") $run_kind -p $REMOTE_P"
for arg in "$@"; do
    remote_cmd="$remote_cmd $(shq "$arg")"
done
remote_cmd="$remote_cmd
rc=\$?
t1=\$(date +%s)
printf '[remote] exit=%s elapsed=%ss\\n' \"\$rc\" \"\$((t1 - t0))\"
exit \$rc"

printf '==> %s %s -p %s %s\n' "$REMOTE_GO" "$run_kind" "$REMOTE_P" "$*"
printf '==> log: %s\n' "$LOG_FILE"

# Keep the pipeline's status where the shell supports pipefail (bash/dash with
# pipefail); the log always has the remote exit line either way.
if (set -o pipefail) 2>/dev/null; then
    set -o pipefail
fi

rc=0
ssh -o BatchMode=yes -o ConnectTimeout=10 "$REMOTE_HOST" "$remote_cmd" 2>&1 | tee "$LOG_FILE" || rc=$?

# `tee` can mask a failing remote command on shells without pipefail.
if [ "$rc" -eq 0 ] && ! grep -q '^\[remote\] exit=0 ' "$LOG_FILE"; then
    rc=1
fi

elapsed=$(( $(date +%s) - started_at ))
if [ "$rc" -ne 0 ]; then
    printf '==> FAILED (rc=%s, %ss total). Full log: %s\n' "$rc" "$elapsed" "$LOG_FILE" >&2
    printf '==> Last lines:\n' >&2
    tail -n 30 "$LOG_FILE" >&2 || true
else
    printf '==> OK (%ss total). Log: %s\n' "$elapsed" "$LOG_FILE"
fi
exit "$rc"
