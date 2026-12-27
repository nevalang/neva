#!/usr/bin/env bash
# Reads changed file paths (one per line) on stdin and prints "true" when code
# checks (lint, unit tests, installer tests) must run, "false" when every
# changed path is documentation or editor/agent/asset configuration.
#
# A path that matches no pattern below runs code checks. Keep the list
# conservative: a missing pattern only costs CI time, a wrong one hides
# regressions.
set -euo pipefail

needs=false
while IFS= read -r path; do
	[ -z "$path" ] && continue
	case "$path" in
	# Documentation and editor or agent configuration.
	*.md | .codex/* | .vscode/* | assets/*) ;;
	*) needs=true ;;
	esac
done

echo "$needs"
