#!/usr/bin/env bash
# Reads changed file paths (one per line) on stdin and prints "true" when
# installer_tests must run, "false" otherwise.
set -euo pipefail

needs=false
while IFS= read -r path; do
	[ -z "$path" ] && continue
	case "$path" in
	scripts/install* | scripts/china/* | .github/workflows/test.yml | scripts/ci/*)
		needs=true
		;;
	esac
done

echo "$needs"
