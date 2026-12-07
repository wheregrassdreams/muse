#!/bin/sh
# Runs Muse on a copied multi-note vault with nested folders and image assets.
# The vault starts over on every launch, so edits are disposable.
#
#   sh scripts/play.sh              build, open it, rebuild and reopen on save
#   sh scripts/play.sh --build-only build it and leave the note ready
#   sh scripts/play.sh --once       build, open it once, stop with the window
#   sh scripts/play.sh --windows    cross-build Muse.exe and `open` that, for
#                                   the Windows side of a VM (same watch loop)
#   sh scripts/play.sh --stylelab   build with the Style Lab mounted (fonts,
#                                   icons and tab close in one panel); combine
#                                   it with --windows for the comparison exe
#
# --stylelab builds into the same output path as a plain run, so the two
# builds replace each other rather than sitting side by side.
#
# A rebuild is a new binary, so the window closes and opens again; the window
# keeps its place (window-state.json), so the note comes back where it was.
# The options pass through: MUSE_THEME=dark sh scripts/play.sh.
# Memory diagnostics are enabled by default for play runs: five-second Go/image
# cache snapshots, GC traces, a startup heap profile, and a second profile after
# the Go heap crosses 50 MiB under .mygo/play/diagnostics.
# Set MUSE_MEMORY_DIAGNOSTICS=0 to disable snapshots or override
# MUSE_MEMORY_PROFILE_PATH to choose another heap profile location.
set -eu
# Same defaults as dev.sh: no cgo, pure-Go search, and the SDK stamp that gives
# the window macOS 27's chrome (only the 15.1 SDK is installed here). Override
# any of them from the environment, e.g. CGO_ENABLED=1 sh scripts/play.sh.
export CGO_ENABLED="${CGO_ENABLED-0}"
export MUSE_SEARCH_BACKEND="${MUSE_SEARCH_BACKEND-bleve}"
cd "$(dirname "$0")/.."
. scripts/common.sh

out=native/.mygo/play
diagnostics_abs=$(pwd)/$out/diagnostics
diagnostics_log=$diagnostics_abs/play.log
memory_profile=${MUSE_MEMORY_PROFILE_PATH:-$diagnostics_abs/heap.pprof}
fixture=native/testdata/vault-fixture
vault_abs=$(pwd)/$out/vault
cache_abs=$(pwd)/$out/cache
note_abs=$vault_abs/Home.md
mode=watch
# target=native builds for this host; target=windows cross-builds the exe the
# VM runs. MUSE_PLAY_TARGET is the same switch without the flag.
target=${MUSE_PLAY_TARGET:-native}
# This branch is the style lab, so the panel is mounted unless --plain asks for
# a shipped feature set.
plain=0
for arg in "$@"; do
  case "$arg" in
    --windows) target=windows ;;
    --build-only|--once) mode=$arg ;;
    --plain) plain=1 ;;
  esac
done
# go.sh reads MUSE_TAGS from the environment to add -tags stylelab.
if [ "$plain" -eq 0 ]; then
  MUSE_TAGS=${MUSE_TAGS:+$MUSE_TAGS,}stylelab,fontlab
fi
export MUSE_TAGS="${MUSE_TAGS:-}"

# A fresh copy for every launch: the fixture vault is fixed test input, not a
# note library to keep. Edits made in it are gone when the window opens again.
reset() {
  mkdir -p "$out"
  rm -rf "$vault_abs"
  mkdir -p "$vault_abs"
  cp -R "$fixture"/. "$vault_abs"/
}

build() {
  # The window runs from the very file this is about to rewrite. On WSL the
  # write is not blocked by the running process, and the running app's code
  # pages change under it: it then dies with a corrupted symbol table. Close
  # the window before saving, or let this script stop it first.
  if [ "$target" = windows ] && tasklist.exe 2>/dev/null | grep -qi 'Muse.exe'; then
    echo "warning: a Muse.exe is still running; rebuilding under it corrupts that window" >&2
  fi
  if [ "$target" = windows ]; then
    # bleve is the pure-Go backend, so the exe cross-builds here without a C
    # toolchain, and the host's own signing means nothing to it.
    MUSE_SEARCH_BACKEND=bleve GOOS=windows GOARCH=amd64 \
      muse_go_build "$muse_root/$out/Muse.exe"
    return 0
  fi
  muse_go_build "$muse_root/$out/Muse"
  muse_sign "$muse_root/$out/Muse"
}

# wsl names its kernel; there a Windows exe is a local binary that runs with
# the environment and the pid of an ordinary child.
is_wsl() {
  case "$(uname -r)" in
    *[Mm]icrosoft*|*WSL*) return 0 ;;
  esac
  return 1
}

# The editor resolves its resources from its own directory, so it starts
# there; exec keeps the pid the one to stop.
launch() {
  if [ "$target" = windows ]; then
    exe=$muse_root/$out/Muse.exe
    mkdir -p "$diagnostics_abs"
    if is_wsl; then
      # WSL runs the exe itself, and WSLENV's /p translates the vault paths
      # into the \\wsl.localhost form the Windows process can open; the pid is
      # ours to stop. The cache stays on the Windows side: an index written
      # across the 9p boundary is slower than rebuilding it.
      # A window the last run left behind keeps its vault open: the reset
      # below wipes that vault, and the stale app may then crash reading it.
      if tasklist.exe 2>/dev/null | grep -qi 'Muse.exe'; then
        echo "warning: another Muse.exe is running; close it (taskkill /F /IM Muse.exe) if this window looks stale" >&2
      fi
      echo "opening $exe"
      ( cd native && \
          WSLENV="${WSLENV:+$WSLENV:}MUSE_WORKSPACE/p:MUSE_OPEN/p" \
          MUSE_WORKSPACE="$vault_abs" \
          MUSE_OPEN="$note_abs" \
          exec "$exe" ) >> "$diagnostics_log" 2>&1 &
      pid=$!
      return 0
    fi
    # Elsewhere `open` hands the exe to the Windows host. It starts its own
    # process tree, so there is no child to hold; it also cannot carry MUSE_*
    # over, so that window keeps the vault it had last.
    echo "opening $exe"
    open -n "$exe"
    pid=
    return 0
  fi
  mkdir -p "$diagnostics_abs"
  if [ "$diagnostics_log_started" = 0 ]; then
    : > "$diagnostics_log"
    rm -f "$memory_profile.high"
    diagnostics_log_started=1
  fi
  printf '\n--- Muse play launch %s ---\n' "$(date '+%Y-%m-%d %H:%M:%S %z')" >> "$diagnostics_log"
  if [ "${MUSE_MEMORY_DIAGNOSTICS:-1}" = 1 ]; then
    echo "memory diagnostics enabled; log: $diagnostics_log; heap profiles: $memory_profile and $memory_profile.high"
  else
    echo "memory diagnostics disabled (MUSE_MEMORY_DIAGNOSTICS=$MUSE_MEMORY_DIAGNOSTICS); log: $diagnostics_log"
  fi
  ( cd native && \
      MUSE_WORKSPACE="$vault_abs" \
      MUSE_OPEN="$note_abs" \
      MUSE_CACHE_DIR="${MUSE_CACHE_DIR:-$cache_abs}" \
      MUSE_MEMORY_DIAGNOSTICS="${MUSE_MEMORY_DIAGNOSTICS:-1}" \
      MUSE_MEMORY_PROFILE_PATH="$memory_profile" \
      GODEBUG="${GODEBUG:-gctrace=1}" \
      exec ./.mygo/play/Muse ) >> "$diagnostics_log" 2>&1 &
  pid=$!
}

# The files whose change means a rebuild; the fixture is one of them, so
# editing it brings the note back with what was written.
sources() {
  find native/app native/application native/agent native/config native/document native/editor native/events \
    native/locales native/markdown native/nativeui native/platform native/search native/theme native/ui \
    native/vault native/workspace native/cmd "$fixture" \
    -newer "$1" \( -name '*.go' -o -name '*.md' -o -name '*.png' -o -name '*.jpg' -o -name '*.jpeg' -o -name '*.gif' -o -name '*.webp' \) -print -quit 2>/dev/null
}

pid=
diagnostics_log_started=0
stop() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
    pid=
    return 0
  fi
  if [ "$target" = windows ]; then
    # Best effort: a window `open` started is not our child, so it is killed by
    # name. If it misses, the next build opens beside it.
    pkill -f 'Muse\.exe' 2>/dev/null || true
  fi
}

reset
build
if [ "$mode" = --build-only ]; then
  echo "vault ready: $vault_abs"
  exit 0
fi

launch
if [ "$mode" = --once ]; then
  if [ -n "$pid" ]; then
    wait "$pid"
  else
    echo "opened the exe; --once does not track that window"
  fi
  exit 0
fi

stamp=$(mktemp)
trap 'stop; rm -f "$stamp"; exit 0' INT TERM
echo "watching native/**/*.go and $fixture — save a file to reopen the note"
while :; do
  sleep 0.4
  if [ -z "$(sources "$stamp")" ]; then
    # The window closing is the end of the session. A window `open` started
    # elsewhere is not ours to watch, so only a tracked pid ends the loop.
    [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null && exit 0
    continue
  fi
  touch "$stamp"
  echo "change seen — rebuilding"
  stop
  if ! build; then
    echo "build failed — save again once it is fixed" >&2
    continue
  fi
  reset
  launch
done
