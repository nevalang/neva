---
name: "go"
description: "Use for Go changes in Neva: authoring, refactoring, debugging, or review."
---

# Go

Use this skill for changes touching `*.go`. Read the matching developer
documentation named by `AGENTS.md` before editing.

## Rules

- Follow idiomatic Go as described by [Effective Go](https://go.dev/doc/effective_go),
  the Go documentation, and established repository patterns.
- Source of truth for style and APIs: `.golangci.yml`, `go.mod`, and existing
  code patterns.
- Treat `go.mod` as the version ceiling for Go features and stdlib APIs.
- Prefer modern Go idioms available in the target version over legacy patterns.
- Return early to keep control flow flat. Prefer straightforward code and
  standard-library primitives over clever abstractions.
- Always run `gofmt` on changed Go files.
- Respect active lints.
- Never add file-wide or package-wide `nolint` directives. If suppression is
  unavoidable, keep it narrowly scoped to the exact line/rule and add a short
  justification.
- Prefer `Makefile` targets for standard checks when applicable.
- Do not add helper functions or methods unless they abstract at least two
  meaningful operations or remove real complexity.
- Never ignore errors, including assignment to `_`. Either return an error
  (wrapping when useful) or handle it locally; do not report an error and then
  continue as though it were handled.
- Add at least 1-2 lines of doc comments to every Go function and exported type,
  including test functions (`Test*`), explaining what it does or what it tests.
- Start every new or non-trivial Go file with a 2-3 sentence header comment
  (before `package`, separated by a blank line so it is not treated as a
  package doc comment) explaining what the file owns and why.

## Runtime

- For `internal/runtime/funcs/**`, follow
  `docs/developer/runtime-functions.md`.
