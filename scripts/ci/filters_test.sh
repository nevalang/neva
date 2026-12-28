#!/usr/bin/env bash
# Verifies CI path filter scripts (scripts/ci/needs-*.sh) on representative
# file combinations.
set -euo pipefail

script_dir=$(cd "$(dirname "$0")" && pwd)
failures=0

assert_filters() {
	local name="$1"
	local paths="$2"
	local want_go="$3"
	local want_neva="$4"
	local want_e2e="$5"
	local want_installer="$6"
	local want_deps="$7"

	local got_go got_neva got_e2e got_installer got_deps
	got_go=$(printf '%s\n' "$paths" | bash "$script_dir/needs-go.sh")
	got_neva=$(printf '%s\n' "$paths" | bash "$script_dir/needs-neva.sh")
	got_e2e=$(printf '%s\n' "$paths" | bash "$script_dir/needs-e2e.sh")
	got_installer=$(printf '%s\n' "$paths" | bash "$script_dir/needs-installer.sh")
	got_deps=$(printf '%s\n' "$paths" | bash "$script_dir/needs-deps.sh")

	local want="go=$want_go neva=$want_neva e2e=$want_e2e installer=$want_installer deps=$want_deps"
	local got="go=$got_go neva=$got_neva e2e=$got_e2e installer=$got_installer deps=$got_deps"
	if [ "$got" != "$want" ]; then
		echo "FAIL [$name]:" >&2
		echo "  want: $want" >&2
		echo "  got:  $got" >&2
		failures=$((failures + 1))
	fi
}

#                          name                                       paths                                                go     neva   e2e    inst   deps
assert_filters "empty" "" false false false false false
assert_filters "docs-only" $'README.md\ndocs/user/guide.md\n.codex/skills/a.md\nassets/logo.png' false false false false false
assert_filters "std neva" "std/builtin/core.neva" true true true false false
assert_filters "e2e neva" "e2e/hello/main.neva" false true true false false
assert_filters "examples neva" "examples/hello/main.neva" false true true false false
assert_filters "benchmarks neva" "benchmarks/simple/main.neva" false true true false false
assert_filters "e2e go test" "e2e/hello/e2e_test.go" true false true false false
assert_filters "internal unit test" "internal/compiler/parser/parser_test.go" true false false false false
assert_filters "runtime func" "internal/runtime/funcs/add.go" true false true false false
assert_filters "runtime testdata (embedded)" "internal/runtime/testdata/fixture.txt" true false true false false
assert_filters "compiler parser" "internal/compiler/parser/parser.go" true true true false false
assert_filters "formatter code" "pkg/formatter/formatter.go" true true true false false
assert_filters "formatter testdata neva" "pkg/formatter/testdata/basic/input.neva" true true false false false
assert_filters "builder test fixture neva" "internal/builder/tests/testmod/do_nothing/main.neva" true true true false false
assert_filters "go.mod" "go.mod" true true true false true
assert_filters "go.sum" "go.sum" true true true false true
assert_filters "Makefile" "Makefile" true true true false false
assert_filters "installer script" "scripts/install.sh" false false false true false
assert_filters "china installer script" "scripts/china/install.sh" false false false true false
assert_filters "lint workflow" ".github/workflows/lint.yml" true true false false true
assert_filters "test workflow" ".github/workflows/test.yml" true false true true false
assert_filters "ci filter script" "scripts/ci/needs-go.sh" true true true true true
assert_filters "unknown top-level file" "new_config.toml" true true true false false
assert_filters "unknown top-level dir" "newdir/file.txt" true true true false false
assert_filters "docs + e2e neva" $'docs/guide.md\ne2e/hello/main.neva' false true true false false

if [ "$failures" -ne 0 ]; then
	echo "$failures filter test(s) failed" >&2
	exit 1
fi

echo "All CI path filter tests passed."
