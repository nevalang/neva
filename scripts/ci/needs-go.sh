#!/usr/bin/env bash
# Reads changed file paths (one per line) on stdin and prints "true" when Go
# checks (unit_tests, golangci, gofix-check) must run, "false" when every
# changed path cannot affect Go compilation, linting, or unit tests.
#
# Note: std/** is embedded into the Go binary via //go:embed and internal/**
# and pkg/** contain .neva fixtures used by unit tests, so only non-std .neva
# files under e2e/, examples/, and benchmarks/ are skipped.
#
# Any unmatched path defaults to "true" (conservative).
set -euo pipefail

needs=false
while IFS= read -r path; do
	[ -z "$path" ] && continue
	case "$path" in
	# Documentation, editor/agent configuration, and repo metadata.
	*.md | .codex/* | .vscode/* | assets/* | .cursorignore | LICENSE | _typos.toml | .github/ISSUE_TEMPLATE/*) ;;
	# Fuzz workflow does not affect unit_tests, golangci, or gofix-check.
	.github/workflows/fuzz.yml) ;;
	# Pure installer and local git-hook scripts.
	scripts/install* | scripts/china/* | scripts/hooks/*) ;;
	# Non-std Neva sources and manifests tested by e2e_tests and neva-fmt-check,
	# not by unit_tests, golangci, or gofix-check. Go test files under these
	# directories intentionally fall through so golangci and gofix-check run.
	e2e/*.neva | examples/*.neva | benchmarks/*.neva) ;;
	e2e/*/neva.yml | examples/*/neva.yml | benchmarks/*/neva.yml | examples/neva.yml | benchmarks/neva.yml) ;;
	*) needs=true ;;
	esac
done

echo "$needs"
