# Testing

- `internal/**` unit tests validate implementation-level behavior.
- `e2e/**` contains isolated Neva modules with Go harnesses for language and
  standard-library regressions.
- `examples/**` are executable user-facing documentation; all examples belong
  to one module and must compile together.
- `internal/runtime/**/*_bench_test.go` measures native runtime functions and
  runtime primitives in isolation.
- `benchmarks/**` measure explicit language-level and composed runtime
  performance questions.

`make test-unit` and the unit CI job run non-e2e packages with Go's race
detector and a shuffled test order. `-count=1` prevents cached results; Go
prints the shuffle seed so an order-dependent failure can be reproduced.
The e2e job also runs `make test-e2e-race` on a focused set of graphs covering
fan-out, collections, stream joins, and file-handle lifetimes. The target needs
a C toolchain. It passes `GOFLAGS=-race` through the Neva CLI to the Go
build of each generated program, so the detector sees their runtime activity.
The full e2e and examples run uses ordinary `go test`.

Run the smallest meaningful scope while iterating, then widen validation when a
change crosses compiler, runtime, or public standard-library boundaries.
Generated tests should carry a short intent comment. Runtime benchmarks never
substitute for unit tests.

## Fuzzing

Fuzz targets turn a parser or runtime boundary's safety invariant into a
repeatable regression test. Their seed corpus runs with ordinary `go test` and
therefore in unit CI; mutation-based fuzzing is a bounded local investigation,
not a per-push CI job.

It sends arbitrary Neva source through parsing and semantic tree construction.
The invariant is that malformed input produces a diagnostic, never a panic.
To run mutation-based fuzzing during an investigation, use the standard Go
test command with a bounded duration, for example
`go test ./internal/compiler/parser -fuzz=FuzzParserParseFiles -fuzztime=5m`.
GitHub Actions runs the same target weekly and on manual dispatch; it does not
run on every pull request. When Go finds a failure it saves a minimized
reproducer under the target package's `testdata/fuzz/`; the scheduled job also
uploads that directory as an artifact. Commit the reproducer with the fix so
normal unit tests retain the regression case.

## E2E and Examples

Each `e2e/` package is an independent Neva module. Run focused e2e packages
while iterating; use a broader e2e run when the change crosses module or
standard-library boundaries.

`e2e.Run` executes the CLI with `NEVADEBUG=graph_wiring=1`, so every e2e and
example program also checks that its generated graph is fully connected. A
dangling channel prints a `[DEBUG]` line to stdout and fails tests that assert
the output. A test that sets `NEVADEBUG` itself, for example with
`t.Setenv`, overrides the default. Benchmarks always build with `NEVADEBUG`
empty, because the check changes the measured program.

`examples/` is one module. A single example run still requires all examples to
compile, so examples must remain readable, deterministic where their topology
requires it, and suitable as user documentation.

CI runs the e2e job on every push to `main`. On a pull request it skips the job
when every changed path is covered by other jobs: documentation, lint and local
tooling configuration, installers, and Go unit tests with their fixtures.
`scripts/ci/needs-e2e.sh` owns that list; a path it does not know runs e2e.

## Benchmarks

Benchmarks have three tiers:

- `atomic`: one primary component under test;
- `simple`: a small composition for one focused scenario;
- `complex`: a multi-domain, more realistic pipeline.

Keep the layout flat by tier:
`benchmarks/<tier>/<pkg>_<component>[_<context>]/main.neva`. Support wiring is
allowed only when necessary to make a standalone program valid and should be
documented.

Every timed iteration runs one process, and process start alone costs about
15 ms, far more than one message through a component. An atomic benchmark
therefore runs its component once per stream item: `Main` sends
`const items int` integers from `streams.Range` through `streams.Map` and waits
for the stream to close, and a handler `Op` holds the component under test. The
harness reads `items` and reports `ns/item` next to the per-process `ns/op`.
`atomic/streams_map` runs the same loop with a pass-through handler. After
every timed run of another `streams.Map`-based per-item program, the harness
runs `streams_map` with the timer stopped and reports the difference as
`net-ns/item`, the cost of the component itself. Alternating the two runs
cancels drift in machine load; comparing `ns/item` of separate benchmarks does
not, and on a busy machine the loop alone drifts by tens of microseconds per
item between benchmarks. `Map` sends the next item only after the handler
answers, so `net-ns/item` is the latency the component adds to an item, not a
throughput figure.

A program without `items`, such as `atomic/startup_noop` and the `simple`
tier, measures one whole run.

CI runs `TestBenchmarksCompile` in the e2e job, so every change checks that
all benchmark programs still compile (to Go source, without the Go build or
timed runs). Timed runs stay explicit:
`go test -run '^$' -bench RuntimeE2E ./benchmarks/`.
