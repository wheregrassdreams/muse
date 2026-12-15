#!/bin/sh
# Production line-budget and root-file guard for internal/shell
# (docs/shell-design.md §1 rule 6 and §3).
#
# Default is report mode: prints actual/limit/headroom per package owner and
# lists root production files outside the frozen target file set, but exits 0.
# --check fails on any over-budget package or non-target root production file.
# It becomes part of scripts/check-architecture.sh when S7 reaches the budget.
#
# Production counting follows the design: Go files in the default build
# (build-tagged e2e harness excluded), *_test.go excluded.
set -eu
cd "$(dirname "$0")/.."

MODE=report
case "${1:-}" in
  --report|"") ;;
  --check) MODE=check ;;
  *) echo "usage: $0 [--report|--check]" >&2; exit 2 ;;
esac

fail=0
allowed_root=' app.go app_types.go wire_hosts.go wire_features.go wire_documents.go render.go render_main.go render_panel.go render_overlays.go render_chrome.go input.go menu.go run.go harness_e2e.go '

# Emit "<owner> <lines>" for every production file.
emit_files() {
  find internal/shell -name '*.go' ! -name '*_test.go' ! -path 'internal/shell/harness_e2e.go' -print | sort |
  while IFS= read -r f; do
    rel=${f#internal/shell/}
    case "$rel" in
      */*)
        top=${rel%%/*}
        if [ "$top" = features ]; then
          rest=${rel#features/}
          key="features/${rest%%/*}"
        else
          key=$top
        fi
        ;;
      *) key=root ;;
    esac
    lines=$(wc -l < "$f" | tr -d ' ')
    printf '%s %s\n' "$key" "$lines"
  done
}

echo "shell-budgets: $MODE (production Go files, tests and e2e harness excluded)"
echo
printf '%-22s %8s %8s %9s\n' owner actual limit headroom
emit_files | awk '{ sum[$1] += $2 } END { for (k in sum) print k, sum[k] }' | sort |
while read -r owner actual; do
  case "$owner" in
    root) limit=5000 ;;
    contract) limit=200 ;;
    layout) limit=1500 ;;
    chrome) limit=600 ;;
    sidebar) limit=4000 ;;
    overlay) limit=1500 ;;
    window) limit=4000 ;;
    noteeditor) limit=2500 ;;
    features/tabs) limit=6000 ;;
    features/*) limit=3000 ;;
    *) limit=0 ;;
  esac
  headroom=$((limit - actual))
  printf '%-22s %8d %8d %9d\n' "$owner" "$actual" "$limit" "$headroom"
  if [ "$limit" -eq 0 ]; then
    echo "shell-budgets: no budget is defined for package owner '$owner'" >&2
    fail=1
  elif [ "$actual" -gt "$limit" ]; then
    echo "shell-budgets: over budget: $owner is $actual lines, limit $limit" >&2
    fail=1
  fi
done

echo
echo "shell-budgets: root production files outside the frozen target file set:"
bad_root=0
for f in internal/shell/*.go; do
  [ -f "$f" ] || continue
  case "$f" in *_test.go) continue ;; esac
  base=${f##*/}
  case "$allowed_root" in
    *" $base "*) ;;
    *) echo "  $f"; bad_root=1; fail=1 ;;
  esac
done
if [ "$bad_root" -eq 0 ]; then
  echo "  (none)"
fi

if [ "$MODE" = check ] && [ "$fail" -ne 0 ]; then
  echo "shell-budgets: FAILED" >&2
  exit 1
fi
if [ "$MODE" = report ]; then
  echo "shell-budgets: report complete (not enforcing)"
else
  echo "shell-budgets: ok"
fi
