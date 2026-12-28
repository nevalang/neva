#!/usr/bin/env bash
# Reads changed file paths (one per line) on stdin and prints "true" when
# govulncheck must run on a pull request, "false" otherwise.
# Pushes to main always run govulncheck (enforced in lint.yml).
set -euo pipefail

needs=false
while IFS= read -r path; do
	[ -z "$path" ] && continue
	case "$path" in
	go.mod | go.sum | .github/workflows/lint.yml | scripts/ci/*)
		needs=true
		;;
	esac
done

echo "$needs"
