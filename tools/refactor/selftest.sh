#!/bin/sh
# selftest.sh -- end-to-end regression tests for tools/refactor.
#
# Builds the helpers into a temporary bin dir, creates throwaway git modules
# under mktemp -d, exercises batch rename, rollback, move-pkg --pkgname,
# rename-module, rename-ident and merge-pkg, and cleans everything up.
# It never touches the real repository and needs only git, go, python3 and
# gopls (gopls-dependent cases are skipped when gopls is absent).
set -eu

HERE=$(cd "$(dirname "$0")" && pwd)
TMP=$(mktemp -d "${TMPDIR:-/tmp}/refactor-selftest.XXXXXX")
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
export REFACTOR_BIN="$TMP/bin"
export GOWORK=off
export CGO_ENABLED=0
mkdir -p "$REFACTOR_BIN"

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); printf 'ok %d - %s\n' "$PASS" "$1"; }
fail() { FAIL=$((FAIL + 1)); printf 'not ok - %s\n' "$1"; }
assert_eq() { # desc got want
  if [ "$2" = "$3" ]; then pass "$1"; else fail "$1 (got [$2], want [$3])"; fi
}
assert_file_eq() { # desc file expected
  if diff -u "$3" "$2" >/dev/null 2>&1; then pass "$1"; else fail "$1"; diff -u "$3" "$2" | head -20; fi
}
assert_contains() { # desc file text
  if grep -qF "$3" "$2"; then pass "$1"; else fail "$1 ($2 lacks [$3])"; fi
}
assert_not_contains() { # desc file text
  if grep -qF "$3" "$2"; then fail "$1 ($2 still has [$3])"; else pass "$1"; fi
}
assert_exists() { if [ -e "$2" ]; then pass "$1"; else fail "$1 ($2 missing)"; fi; }
assert_absent() { if [ -e "$2" ]; then fail "$1 ($2 still exists)"; else pass "$1"; fi; }

mkrepo() { # name -> path
  d="$TMP/$1"
  mkdir -p "$d"
  (cd "$d" && git init -q && git config user.email selftest@example.com && git config user.name selftest) ||
    { echo "git init failed" >&2; exit 1; }
  printf '%s\n' "$d"
}

run_ok() { # desc command...
  desc=$1; shift
  if "$@" >"$TMP/out.log" 2>"$TMP/err.log"; then
    pass "$desc"
  else
    fail "$desc"
    sed 's/^/    /' "$TMP/err.log" | head -20
  fi
}
run_fail() { # desc command...
  desc=$1; shift
  if "$@" >"$TMP/out.log" 2>"$TMP/err.log"; then
    fail "$desc (unexpected success)"
    sed 's/^/    /' "$TMP/out.log" | head -20
  else
    pass "$desc"
  fi
}
# ---------- build helpers ----------
if ! (cd "$HERE" && go build -o "$REFACTOR_BIN/rename-driver" ./cmd/rename-driver) >"$TMP/build.log" 2>&1; then
  echo "cannot build rename-driver" >&2
  cat "$TMP/build.log" >&2
  exit 1
fi
if ! (cd "$HERE" && go build -o "$REFACTOR_BIN/pkg-symbols" ./cmd/pkg-symbols) >"$TMP/build.log" 2>&1; then
  echo "cannot build pkg-symbols" >&2
  cat "$TMP/build.log" >&2
  exit 1
fi
DRIVER="$REFACTOR_BIN/rename-driver"
HAVE_GOPLS=0
if command -v "${GOPLS:-gopls}" >/dev/null 2>&1; then HAVE_GOPLS=1; fi

echo "== rename-driver: two renames in one file (regression for S5a corruption) =="
if [ "$HAVE_GOPLS" = 1 ]; then
  d=$(mkrepo rename-batch)
  cat > "$d/go.mod" <<'EOF'
module example.com/fix

go 1.27.3
EOF
  cat > "$d/main.go" <<'EOF'
package main

func AlphaBeta() { Alpha(); Beta() }
func Alpha()      {}
func Beta()       {}

func main() { AlphaBeta() }
EOF
  cp "$d/main.go" "$d/main.orig"
  cat > "$d/renames.tsv" <<'EOF'
# two targets on the same line; the second used to hit a stale gopls offset
main.go:3:20:AlphaLong
main.go:3:29:BetaLong
EOF
  (cd "$d" && "$DRIVER" -root "$d" -list renames.tsv) >"$TMP/out.log" 2>"$TMP/err.log" &&
    pass "batch dry run exits 0" || { fail "batch dry run exits 0"; cat "$TMP/err.log"; }
  assert_file_eq "dry run changes nothing" "$d/main.go" "$d/main.orig"
  if (cd "$d" && "$DRIVER" -root "$d" -list renames.tsv -apply -rollback-on-error) >"$TMP/out.log" 2>"$TMP/err.log"; then
    pass "batch apply exits 0"
  else
    fail "batch apply exits 0"
    cat "$TMP/err.log"
  fi
  cat > "$TMP/expected-rename.go" <<'EOF'
package main

func AlphaBeta() { AlphaLong(); BetaLong() }
func AlphaLong()      {}
func BetaLong()       {}

func main() { AlphaBeta() }
EOF
  assert_file_eq "same-file batch rename is not corrupted" "$d/main.go" "$TMP/expected-rename.go"
  assert_not_contains "no doubled identifier" "$d/main.go" "AlphaLongAlpha"
  run_ok "same-file batch result compiles" sh -c "cd '$d' && go build ./..."

  echo "== rename-driver: --rollback-on-error restores earlier renames =="
  d=$(mkrepo rename-rollback)
  printf 'module example.com/fix\n\ngo 1.27.3\n' > "$d/go.mod"
  cat > "$d/main.go" <<'EOF'
package main

func AlphaBeta() { Alpha(); Beta() }
func Alpha()      {}
func Beta()       {}

func main() { AlphaBeta() }
EOF
  cp "$d/main.go" "$d/main.orig"
  # line 4 (Beta) is processed first and succeeds; line 3 then fails because
  # 1bad is not a valid Go identifier.
  printf 'main.go:4:6:BetaLong\nmain.go:3:20:1bad\n' > "$d/renames.tsv"
  run_fail "invalid second rename fails" sh -c "cd '$d' && '$DRIVER' -root '$d' -list renames.tsv -apply -rollback-on-error"
  assert_file_eq "rollback restores the file byte for byte" "$d/main.go" "$d/main.orig"
else
  echo "skip - gopls not found"
fi

echo "== move-pkg.sh --pkgname when package name != old directory name =="
d=$(mkrepo move-pkg)
mkdir -p "$d/features/dialogs/document"
printf 'module example.com/fix\n\ngo 1.27.3\n' > "$d/go.mod"
cat > "$d/features/dialogs/document/document.go" <<'EOF'
package documentdialogs

func Open() string { return "open" }
EOF
cat > "$d/features/dialogs/document/document_test.go" <<'EOF'
package documentdialogs_test

import (
	"testing"

	"example.com/fix/features/dialogs/document"
)

func TestOpen(t *testing.T) {
	if documentdialogs.Open() == "" {
		t.Fatal("empty")
	}
}
EOF
cat > "$d/main.go" <<'EOF'
package main

import "example.com/fix/features/dialogs/document"

func main() { _ = documentdialogs.Open() }
EOF
cat > "$d/alias.go" <<'EOF'
package main

import doc "example.com/fix/features/dialogs/document"

func aliasUse() string { return doc.Open() }
EOF
cat > "$d/alias2.go" <<'EOF'
package main

import documentdialogs "example.com/fix/features/dialogs/document"

func alias2Use() string { return documentdialogs.Open() }
EOF
cat > "$d/alias3.go" <<'EOF'
package main

import dialogs "example.com/fix/features/dialogs/document"

func alias3Use() string { return dialogs.Open() }
EOF
(cd "$d" && git add -A && git commit -qm base)
cp "$d/main.go" "$d/main.orig"
run_ok "move-pkg dry run" sh -c "cd '$d' && sh '$HERE/move-pkg.sh' features/dialogs/document features/dialog"
assert_not_contains "dry run leaves the clause alone" "$d/features/dialogs/document/document.go" "package dialogs"
assert_file_eq "dry run leaves importers alone" "$d/main.go" "$d/main.orig"
run_ok "move-pkg --pkgname apply" sh -c "cd '$d' && sh '$HERE/move-pkg.sh' --apply --pkgname dialogs features/dialogs/document features/dialog"
assert_contains "production package clause renamed" "$d/features/dialog/document.go" "package dialogs"
assert_contains "external test package follows the rename" "$d/features/dialog/document_test.go" "package dialogs_test"
assert_contains "import path rewritten" "$d/main.go" '"example.com/fix/features/dialog"'
assert_contains "qualifier rewritten" "$d/main.go" "dialogs.Open()"
assert_not_contains "old qualifier is gone" "$d/main.go" "documentdialogs."
assert_contains "explicit alias preserved" "$d/alias.go" 'import doc "example.com/fix/features/dialog"'
assert_contains "aliased qualifier untouched" "$d/alias.go" "doc.Open()"
assert_contains "single-line alias import preserved" "$d/alias2.go" 'import documentdialogs "example.com/fix/features/dialog"'
assert_contains "package-named alias qualifier untouched" "$d/alias2.go" "documentdialogs.Open()"
assert_contains "alias equal to the new name is not a collision" "$d/alias3.go" 'import dialogs "example.com/fix/features/dialog"'
assert_contains "new-name alias qualifier untouched" "$d/alias3.go" "dialogs.Open()"
run_ok "moved package builds and tests" sh -c "cd '$d' && go build ./... && go test ./..."

echo "== rename-module.sh dry run + apply =="
d=$(mkrepo rename-module)
mkdir -p "$d/pkg"
printf 'module example.com/old\n\ngo 1.27.3\n' > "$d/go.mod"
printf 'package pkg\n\nfunc Value() int { return 1 }\n' > "$d/pkg/pkg.go"
cat > "$d/main.go" <<'EOF'
package main

import "example.com/old/pkg"

func main() { _ = pkg.Value() }
EOF
(cd "$d" && git add -A && git commit -qm base)
cp "$d/go.mod" "$d/go.mod.orig"
run_ok "rename-module dry run" sh -c "cd '$d' && sh '$HERE/rename-module.sh' example.com/old example.com/new"
assert_file_eq "rename-module dry run leaves go.mod alone" "$d/go.mod" "$d/go.mod.orig"
run_ok "rename-module apply" sh -c "cd '$d' && sh '$HERE/rename-module.sh' --apply example.com/old example.com/new"
assert_contains "module line rewritten" "$d/go.mod" "module example.com/new"
assert_contains "import path rewritten" "$d/main.go" '"example.com/new/pkg"'
run_ok "renamed module builds" sh -c "cd '$d' && go build ./..."

echo "== rename-ident.sh sed dry run + apply =="
d=$(mkrepo rename-ident)
printf 'module example.com/fix\n\ngo 1.27.3\n' > "$d/go.mod"
cat > "$d/main.go" <<'EOF'
package main

var Quiet = 1

func main() { _ = Quiet }
EOF
(cd "$d" && git add -A && git commit -qm base)
cp "$d/main.go" "$d/main.orig"
run_ok "rename-ident dry run" sh -c "cd '$d' && sh '$HERE/rename-ident.sh' --strategy sed Quiet Muted"
assert_file_eq "rename-ident dry run changes nothing" "$d/main.go" "$d/main.orig"
run_ok "rename-ident apply" sh -c "cd '$d' && sh '$HERE/rename-ident.sh' --apply --strategy sed Quiet Muted"
assert_contains "identifier renamed" "$d/main.go" "var Muted = 1"
assert_not_contains "old identifier gone" "$d/main.go" "Quiet"
run_ok "renamed fixture builds" sh -c "cd '$d' && go build ./..."

echo "== merge-pkg.sh: move + same-name merge + qualifier/import rewrite =="
d=$(mkrepo merge-pkg)
mkdir -p "$d/chrome" "$d/titlebar"
printf 'module example.com/fix\n\ngo 1.27.3\n' > "$d/go.mod"
cat > "$d/chrome/chrome.go" <<'EOF'
package chrome

type Frame struct{ Name string }
EOF
cat > "$d/chrome/widget.go" <<'EOF'
package chrome

type FrameWidget struct{ Name string }
EOF
cat > "$d/titlebar/widget.go" <<'EOF'
package titlebar

type Widget struct{ Title string }

func NewWidget(s string) Widget { return Widget{Title: s} }
EOF
cat > "$d/titlebar/extra.go" <<'EOF'
package titlebar

func Extra() string { return "extra" }
EOF
cat > "$d/main.go" <<'EOF'
package main

import (
	"example.com/fix/chrome"
	"example.com/fix/titlebar"
)

func main() {
	_ = chrome.Frame{}
	_ = titlebar.NewWidget("t")
	_ = titlebar.Extra()
}
EOF
cat > "$d/aliased.go" <<'EOF'
package main

import tb "example.com/fix/titlebar"

func aliasedUse() string { return tb.Extra() }
EOF
(cd "$d" && git add -A && git commit -qm base)
cp "$d/main.go" "$d/main.orig"
run_ok "merge-pkg dry run" sh -c "cd '$d' && sh '$HERE/merge-pkg.sh' titlebar chrome"
assert_exists "dry run leaves source dir" "$d/titlebar"
assert_file_eq "dry run leaves importer alone" "$d/main.go" "$d/main.orig"
run_ok "merge-pkg apply" sh -c "cd '$d' && sh '$HERE/merge-pkg.sh' --apply titlebar chrome"
assert_absent "source dir removed after apply" "$d/titlebar"
assert_exists "same-name file merged in place" "$d/chrome/widget.go"
assert_contains "destination declaration survives merge" "$d/chrome/widget.go" "type FrameWidget"
assert_contains "source declaration merged in" "$d/chrome/widget.go" "type Widget struct"
assert_contains "moved file gets destination package" "$d/chrome/extra.go" "package chrome"
assert_contains "import path rewritten" "$d/main.go" '"example.com/fix/chrome"'
assert_eq "duplicate import folded to one" "$(grep -c 'example.com/fix/chrome' "$d/main.go")" "1"
assert_contains "source qualifier rewritten" "$d/main.go" "chrome.NewWidget"
assert_not_contains "old qualifier gone" "$d/main.go" "titlebar."
assert_contains "single-line alias import follows the merge" "$d/aliased.go" 'import tb "example.com/fix/chrome"'
assert_contains "aliased qualifier untouched" "$d/aliased.go" "tb.Extra()"
run_ok "merged package builds" sh -c "cd '$d' && go build ./..."

echo "== merge-pkg.sh: symbol conflict is refused, then resolved with --rename-symbol =="
if [ "$HAVE_GOPLS" = 1 ]; then
  d=$(mkrepo merge-conflict)
  mkdir -p "$d/chrome" "$d/titlebar"
  printf 'module example.com/fix\n\ngo 1.27.3\n' > "$d/go.mod"
  printf 'package chrome\n\ntype Widget struct{ FrameName string }\n' > "$d/chrome/chrome.go"
  printf 'package titlebar\n\ntype Widget struct{ Title string }\n' > "$d/titlebar/titlebar.go"
  cat > "$d/main.go" <<'EOF'
package main

import "example.com/fix/titlebar"

func main() { _ = titlebar.Widget{Title: "t"} }
EOF
  (cd "$d" && git add -A && git commit -qm base)
  run_fail "conflicting symbol refuses apply" sh -c "cd '$d' && sh '$HERE/merge-pkg.sh' --apply titlebar chrome"
  assert_exists "refused merge leaves source dir" "$d/titlebar"
  assert_absent "refused merge writes nothing" "$d/chrome/titlebar.go"
  run_ok "conflict resolved by --rename-symbol dry run" sh -c "cd '$d' && sh '$HERE/merge-pkg.sh' --rename-symbol Widget TitlebarWidget titlebar chrome"
  run_ok "conflict resolved by --rename-symbol apply" sh -c "cd '$d' && sh '$HERE/merge-pkg.sh' --apply --rename-symbol Widget TitlebarWidget titlebar chrome"
  assert_contains "destination type kept" "$d/chrome/chrome.go" "type Widget struct"
  assert_contains "source type renamed" "$d/chrome/titlebar.go" "type TitlebarWidget struct"
  assert_contains "importer uses merged package" "$d/main.go" "chrome.TitlebarWidget"
  run_ok "renamed merged package builds" sh -c "cd '$d' && go build ./..."
else
  echo "skip - gopls not found"
fi

echo "== static checks =="
for f in "$HERE"/*.sh; do
  if sh -n "$f"; then pass "sh -n $(basename "$f")"; else fail "sh -n $(basename "$f")"; fi
done
if python3 -c 'compile(open("'"$HERE"'/merge-go-files.py").read(), "merge-go-files.py", "exec")'; then
  pass "merge-go-files.py parses"
else
  fail "merge-go-files.py parses"
fi
if (cd "$HERE" && go build ./...) >"$TMP/build.log" 2>&1; then
  pass "tools/refactor builds"
else
  fail "tools/refactor builds"
  cat "$TMP/build.log"
fi

echo
echo "passed: $PASS  failed: $FAIL"
[ "$FAIL" -eq 0 ] || exit 1
