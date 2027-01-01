#!/usr/bin/env bash
# Reads changed file paths (one per line) on stdin and prints "true" when
# neva-fmt-check must run, "false" when no changed path can affect Neva source
# files or the `neva fmt` implementation.
#
# Uses a conservative skip-list: any *.neva file or any unmatched path defaults
# to "true" so new formatter/CLI/parser packages are never silently skipped.
set -euo pipefail

needs=false
while IFS= read -r path; do
	[ -z "$path" ] && continue
	case "$path" in
	# Any Neva source file can affect neva-fmt-check.
	*.neva) needs=true ;;
	# Documentation, editor/agent configuration, and repo metadata.
	*.md | .codex/* | .vscode/* | assets/* | .cursorignore | LICENSE | _typos.toml | .github/ISSUE_TEMPLATE/*) ;;
	# Workflows and Go-only linter/tooling configs unrelated to neva-fmt-check.
	.github/workflows/test.yml | .github/workflows/fuzz.yml | .golangci.yml | .golangci-lint-version | lefthook.yml | .gitignore) ;;
	# Pure installer and local git-hook scripts.
	scripts/install* | scripts/china/* | scripts/hooks/*) ;;
	# Go test files are never compiled by `go run ./cmd/neva fmt -check`.
	*_test.go) ;;
	# Non-Neva files in e2e/examples/benchmarks do not affect `neva fmt`.
	e2e/*.go | examples/*.go | benchmarks/*.go) ;;
	e2e/*/neva.yml | examples/*/neva.yml | benchmarks/*/neva.yml | examples/neva.yml | benchmarks/neva.yml) ;;
	# Runtime and post-parser compiler stages do not affect `neva fmt`.
	internal/runtime/* | internal/compiler/analyzer/* | internal/compiler/desugarer/* | internal/compiler/irgen/* | internal/compiler/backend/*) ;;
	*) needs=true ;;
	esac
done

echo "$needs"
