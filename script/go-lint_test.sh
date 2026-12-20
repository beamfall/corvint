#!/bin/sh
set -eu

# Runs the real `make go-lint` recipe, with this repository's .golangci.yml re-pinned to the fixture's
# own base commit, over a fixture module (GSL-V0-002 to GSL-V0-005). Nine cases: a finding on
# a base-commit line passes, and so does a finding in a changed test file; a finding on a changed line
# fails naming it, as does a bare `//nolint:gosec` or a gosec `#nosec` annotation (case 8); an explained
# `//nolint:gosec // reason` passes; a finding in a changed `_windows.go` file fails through the
# GOOS=windows run the host run cannot see; and a finding in an untracked package under a dot-directory,
# which `./...` skips, fails. A failing run does not stop later platforms reporting (case 9, GSL-V0-004).

source_root=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd -P)
test_root=$(mktemp -d "${TMPDIR:-/tmp}/corvint-go-lint-test.XXXXXX")
cleanup() { rm -rf "$test_root"; }
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

repo=$test_root/repo
# The caller's git configuration (signing, hooks) must not reach the fixture's commit.
GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM
mkdir -p "$repo/pkg"
printf 'module example.test/fixture\n\ngo 1.27.0\n' > "$repo/go.mod"
read_file() { printf 'package pkg\n\nimport "os"\n\nfunc %s(p string) ([]byte, error) {\n\treturn os.ReadFile(p)%s\n}\n' "$1" "${2-}"; }
read_file Old > "$repo/pkg/old.go"

git -C "$repo" init -q
git -C "$repo" config user.email fixture@example.test
git -C "$repo" config user.name Fixture
git -C "$repo" add -A
git -C "$repo" commit -qm base
base=$(git -C "$repo" rev-parse HEAD)
sed "s/^\([[:space:]]*new-from-rev:\).*/\1 $base/" "$source_root/.golangci.yml" > "$repo/.golangci.yml"
grep -q "new-from-rev: $base\$" "$repo/.golangci.yml" || { echo "FAIL: could not re-pin new-from-rev in the fixture config" >&2; exit 1; }

failures=0
run_lint() { make --no-print-directory -C "$repo" -f "$source_root/Makefile" go-lint > "$test_root/out" 2>&1; }
expect_pass() {
  if ! run_lint; then echo "FAIL: $1: go-lint failed" >&2; cat "$test_root/out" >&2; failures=$((failures + 1)); fi
}
expect_fail() {
  if run_lint; then echo "FAIL: $1: go-lint passed" >&2; failures=$((failures + 1)); return; fi
  grep -q "$2" "$test_root/out" || { echo "FAIL: $1: output does not name $2" >&2; cat "$test_root/out" >&2; failures=$((failures + 1)); }
}

expect_pass "1 base-commit finding"

read_file InTest > "$repo/pkg/new_test.go"
expect_pass "2 changed test file"
rm -f "$repo/pkg/new_test.go"

read_file New > "$repo/pkg/new.go"
expect_fail "3 changed line" "pkg/new.go:6.*G304"

read_file New ' //nolint:gosec' > "$repo/pkg/new.go"
expect_fail "4 bare nolint" "pkg/new.go:6.*nolintlint"

read_file New ' // #nosec G304 -- gosec annotation, not policed by nolintlint' > "$repo/pkg/new.go"
expect_fail "8 gosec #nosec annotation" "pkg/new.go:6.*G304"

read_file New ' //nolint:gosec // the fixture path is trusted' > "$repo/pkg/new.go"
expect_pass "5 explained nolint"
rm -f "$repo/pkg/new.go"

read_file Win > "$repo/pkg/new_windows.go"
expect_fail "6 windows-only file" "pkg/new_windows.go:6.*G304"
rm -f "$repo/pkg/new_windows.go"

mkdir -p "$repo/.tool"
read_file Dot | sed 's/^package pkg$/package tool/' > "$repo/.tool/new.go"
expect_fail "7 dot-directory package" ".tool/new.go:6.*G304"

# The host run already fails on the dot-directory finding; the windows run must still report its own.
read_file Win > "$repo/pkg/new_windows.go"
expect_fail "9 later platforms still report after an earlier failure" "pkg/new_windows.go:6.*G304"

if [ "$failures" -ne 0 ]; then echo "go-lint test: $failures case(s) failed" >&2; exit 1; fi
echo "go-lint test: 9 cases passed"
