#!/usr/bin/env bash
# Reads changed file paths (one per line) on stdin and prints "true" when the
# e2e job (e2e modules, examples, benchmark compilation) must run, "false"
# when every change is covered by other jobs.
#
# A path that matches no pattern below needs e2e. Keep the list conservative:
# a missing pattern only costs CI time, a wrong one hides regressions.
set -euo pipefail

needs=false
while IFS= read -r path; do
	[ -z "$path" ] && continue
	case "$path" in
	# Documentation, editor/agent configuration, and repo metadata.
	*.md | .codex/* | .vscode/* | assets/* | .cursorignore | LICENSE | _typos.toml | .github/ISSUE_TEMPLATE/*) ;;
	# Lint, formatting, fuzzing, and local tooling; covered by lint/local tools.
	# Makefile is intentionally NOT skipped because e2e_tests runs `make test-e2e-race`.
	.github/workflows/lint.yml | .github/workflows/fuzz.yml) ;;
	lefthook.yml | .golangci.yml | .golangci-lint-version | .gitignore | .env.example) ;;
	# Installers and local git hooks; covered by installer_tests or local tooling.
	scripts/install* | scripts/china/* | scripts/hooks/*) ;;
	# Go unit tests and non-embedded fixtures; covered by unit_tests.
	# internal/runtime is embedded via //go:embed, so only non-runtime testdata is skipped.
	internal/*_test.go | pkg/*_test.go | cmd/*_test.go | internal/compiler/*/testdata/* | pkg/formatter/testdata/*) ;;
	*) needs=true ;;
	esac
done

echo "$needs"
