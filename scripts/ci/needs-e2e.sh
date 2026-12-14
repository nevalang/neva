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
	# Documentation and editor or agent configuration.
	*.md | .codex/* | .vscode/* | assets/*) ;;
	# Lint, formatting, and local tooling; the lint workflow covers them.
	.github/workflows/lint.yml | .github/workflows/fuzz.yml) ;;
	Makefile | lefthook.yml | .golangci.yml | _typos.toml | .gitignore | .env.example) ;;
	# Installers; covered by the installer tests.
	scripts/install* | scripts/china/* | scripts/hooks/*) ;;
	# Go unit tests and their fixtures; covered by the unit job.
	internal/*_test.go | pkg/*_test.go | cmd/*_test.go | internal/*/testdata/*) ;;
	*) needs=true ;;
	esac
done

echo "$needs"
