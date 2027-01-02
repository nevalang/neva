# Compiler

The compiler turns a resolved multi-module source build into an executable Go
program or an interop library. Its implementation is under
`internal/compiler/`:

```text
internal/compiler/
|- parser/                ANTLR grammar, generated parser, and AST construction.
|- analyzer/              Name, graph, port, and type validation.
|- typesystem/            Type resolution, compatibility, and subtyping.
|- desugarer/             Lowers validated source-level conveniences.
|- ir/                    Backend-neutral program representation.
|- irgen/                 Expands component graphs into IR connections and calls.
`- backend/
   |- golang/             Emits generated Go and the embedded runtime.
   `- ir/                 Emits inspectable JSON, YAML, DOT, Mermaid, or ThreeJS IR.
```

The [architecture page](./architecture.md) shows the surrounding build flow.
User documentation owns public language semantics; this page records the
implementation boundaries that preserve them.

## Pipeline

```text
builder -> parser -> analyzer -> desugarer -> IR generator -> backend
```

`Compiler.Compile` first asks the builder for a resolved module graph, then
parses every module into an AST build. The analyzer validates that source build;
the desugarer then lowers validated source constructs. Executable compilation
generates IR rooted at `Main`. Library compilation generates a separate IR
program for each interopable exported component. The compiler generates the IR
once and passes it to each requested output target. For example, `neva run
--emit-ir` serializes the same program it passes to the native backend.

Analyze before desugaring. This keeps diagnostics in the user's source terms
and prevents lowering unchecked constructs. IR generation consumes an analyzed,
desugared build; it must not parse source syntax or recreate source-level type
rules.

## Parser and Analysis

The parser produces structured AST data. Do not leave a syntax-level
mini-language encoded in strings for later stages to parse again. When syntax
changes, update the grammar and generated parser artifacts together and run the
parser smoke tests.

Compiler directives follow the same boundary. `pkg/ast` owns the finite
directive vocabulary and directive-specific argument nodes, while the parser
rejects unknown names and malformed argument shapes. It preserves source order,
duplicates, and source locations rather than collapsing directives into a map.
The analyzer then owns semantic rules such as declaration placement,
cardinality, compatible combinations, scope lookup, and type resolution.
Lowering and backends consume those validated AST values; they must not split
or reparse directive strings.

The analyzer owns graph correctness: entities resolve in their lexical/module
scope, connections refer to valid compatible ports, and type expressions are
resolved through `typesystem/`. Some standard-library directives are compiler
contracts rather than ordinary library calls. For example, struct selectors and
directives such as `#extern`, `#bind`, and `#autoports` require analysis that
cannot be expressed solely in Neva source. Keep that knowledge explicit and
narrowly scoped; do not disguise it as a component-specific language exception.

Builtin `If` and `Switch` are two such contracts. An unconnected node outport is
normally legal, and the desugarer discards it with `Del`. For `If` that would
silently drop every message taking the unwired branch, so
`analyzer/if_branches.go` requires both `:then` and `:else` to be connected (an
explicit `Del` is allowed). For `Switch` that would silently drop unmatched
messages, so `analyzer/switch_else.go` requires `:else` to be connected unless
the type argument resolves to a union and every tag has a case slot fed by
exactly one tag-only constant. Constant references count; a case with a payload,
fan-in, or a non-constant sender doesn't.

The analyzer also rejects unused imports and unused private entities
(`analyzer/unused.go`). It runs per package after every entity has been
analyzed, walks the source AST rather than resolved types, and mirrors the
`src.Scope` lookup rules: an unqualified name is local when the package declares
it, and a type parameter shadows an entity of the same name. When the language
gains a new kind of entity reference, extend that walk as well.

`#bind_type(TypeExpr)` is a generic static-metadata contract of the same kind.
It is allowed once on an `#extern` component only, and the analyzer checks its
argument with each type parameter's constraint. At each native call, IR
generation instantiates the expression with that node's type arguments and
writes one ordinary `std/reflect.Type`-shaped message to `ir.FuncCall.Msg`. It
is mutually exclusive with the node-level `#bind` configuration producer. The
compiler does not know the eventual consumer (such as a JSON codec), and
generated Go carries only the message value rather than importing the Neva
`reflect` package.

## Type Arguments of Nodes

The analyzer checks node type arguments in their resolved form: named types
expanded into their bodies, and a generic component's type parameters replaced
by their constraints. Inside `Wrap<T>`, the node `Trace<T>` is checked as
`Trace<any>`. The analyzed component that later stages receive keeps each node's
type arguments as written instead. Names are kept because a name is what lets
a later stage describe a recursive type finitely. Type parameters are kept as
symbolic references created by `typesystem.ReferTypeParams`; source code cannot
spell them, and the resolver keeps them as is in every scope. A stage that
needs a type argument's structure, such as `#autoports` for its struct fields,
resolves it through the type system. Inside a generic component, it first
replaces the parameters with their constraints, as the analyzer does.

IR generation expands one concrete use of a component at a time. Before it
descends into a subnode, it replaces the parent's parameter references with
the parent's type arguments, so every node it reaches has concrete type
arguments. A generic root, such as a library export, has no caller to choose
its type arguments: Go callers pass any message. IR generation instantiates it
with each type parameter's constraint, the view the analyzer checked it with.
This is pure substitution: IR generation does not re-check type arguments.

A `std/reflect.Type` message is a finite graph. Its builder gives a named type
an index before it expands the type's declaration, so a recursive reference
becomes a back-edge. It looks up each reference in the package where that
reference was written, because instantiation combines expressions from several
packages into one type. For the same reason, a named type's key is built from
the declarations its name and type arguments resolve to, not from their
spelling: `Box<Error>` written in two packages can mean two types.

`typesystem.Expr.String` is for diagnostics only. Compare types with
`Expr.Equal`, which compares kinds, references with their arguments, struct
fields and union tags with their payloads, and ignores source positions. On
resolved expressions, which is where the analyzer compares types, a remaining
reference is a base type, a type parameter or a recursive back-edge.

## IR Generation

`irgen.Generator` recursively expands an exported root component. For each
native `#extern` node it emits an IR function call with its addressed input and
output ports and configuration message. For an ordinary Neva component it
walks the validated network, tracks the ports actually used by every subnode,
and recursively emits the component graph. The result is `ir.Program`, a list
of function calls plus a connection map between concrete port addresses.

IR generation may rely on analyzer invariants. An impossible cross-stage state
is an internal error, not a user diagnostic: report it with
`compiler.NewInternalError`. `Compiler.Compile` and the workspace scanner also
recover panics and report them as internal errors. Conversely, a malformed user
program must fail in parser or analyzer with `*compiler.Error` before it reaches
IR generation. The content of those errors follows the
[compiler error policy](./compiler-errors.md).

## Backends

The Go backend graph-reduces intermediate connections, assigns channel
variables to the remaining port addresses, generates runtime-function calls,
and writes a standalone Go module with the required runtime files. It supports
both executable output and exported library wrappers. Backends treat their IR
input as read-only. The Go backend simplifies a local copy of the graph.

For `native` and `wasm` targets, `neva build --pgo` forwards `-pgo` to
`go build` to enable Go profile-guided optimization (PGO):

```shell
neva build --pgo=cpu.pprof my_awesome_project/src
```

`--pgo` accepts a path to a `.pprof` / `.pgo` CPU profile file, `auto`, or
`off`. For `--target=go`, pass `-pgo` directly when running `go build` on the
generated Go module.

Library exports carry their declaration scope so the Go backend can resolve
named port types before choosing wrapper field types and message conversions.

The IR backend is an inspection backend, not a separate lowering path: it
serializes the same `ir.Program` as JSON, YAML, DOT, Mermaid, or ThreeJS. Use it
to inspect graph lowering or support visualization tooling without conflating
that representation with generated Go.

## Compiler Philosophy and Verification Tiers

The compiler does not expose flags to weaken static checks or select
optimization levels (no `-O0`/`-O2`, no strictness profiles). Every build
applies full static analysis and full safe optimizations by default.

Checks are split into three tiers by who can violate an invariant and what
checking it costs:

1. **Always-on production safety.** Static compiler rules plus cheap, exact
   runtime checks that protect user code from undefined behavior or silent
   corruption: checked integer arithmetic, division by zero, out-of-range
   float-to-int conversions, bounds checks, panic traces, and run-owned file
   cleanup. These checks cannot be disabled.
2. **User-facing runtime sanitizers (`--sanitize`, tracked in #1348).** Strictly
   for ordinary Neva users checking their own graph behavior: heavier or
   heuristic runtime detectors (`port_deadlock`, `stream_protocol`) for
   mistakes user Neva code can make. They are off by default in production
   builds to preserve performance and must be supported on both
   `neva build --sanitize` and `neva run --sanitize`, so users can enable,
   select, or disable sanitizers during `neva run`.
3. **Tooling checks (`NEVADEBUG`).** Strictly for language, runtime, and `std`
   developers as well as authors of `unsafe` `Neva -> Go` FFI, who operate on
   the runtime side of the `unsafe` boundary (analogous to `GODEBUG`/`checkptr`
   in Go or `miri` in Rust). These cover invariants that safe Neva code cannot
   violate on its own (`graph_wiring`, `msg_immutability`, `goroutine_leaks`,
   `port_types`, and cross-stage desugar/IR verifiers). They incur zero
   overhead when disabled and run in compiler and e2e test suites. See
   [Environment Variables](#environment-variables) for active `NEVADEBUG`
   settings.

## Environment Variables

The CLI has no behavior flags for compiler developers. Developer switches go
in `NEVADEBUG`, which works like Go's `GODEBUG`: a comma-separated list of
`key=value` settings with values `0` or `1`, where a later setting overrides an
earlier one. An unknown key or value fails the command, so a typo cannot leave
a check disabled. Add a new switch as a key in `internal/cli/nevadebug.go`, not
as a flag or a separate variable.

| Setting | Effect |
| --- | --- |
| `graph_wiring=1` | The Go backend emits `runtime/debug_validation.go` and calls `runtime.DebugValidation` before the program starts. It checks strict 1-to-1 channel wiring (no nil channels, no duplicate senders or receivers on a channel, no unconnected channels, and no duplicate port addresses) and panics with diagnostics if any invariant is violated. Applies to `neva run`, `neva build` (`go`, `native`, and `wasm` targets), and `neva install`. |
| `msg_immutability=1` | Hashes composite messages (`list`, `dict`, `struct`, `union`, `bytes`) on `Send` and verifies the hash on `Receive` via `runtime.Interceptor`. Panics with a `[DEBUG]` diagnostic if any backing storage was mutated in transit. |
| `goroutine_leaks=1` | After program cancellation, waits up to `runtime.DefaultLeakGracePeriod` for all node goroutines to exit and fails with a `[DEBUG]` report listing any leaked node paths and function refs. |
| `port_types=1` | IR generation lowers every non-`any` outport's declared Neva type into a `std/reflect.Type` descriptor and the Go backend calls `runtime.EnablePortTypeValidation` before the program starts. Every `Send` checks the dynamic `messages.Msg` value against its port's declared type and panics with the port address, expected type, and actual type on mismatch. Applies to `neva run`, `neva build` (`go`, `native`, and `wasm` targets), and `neva install`. |

All `NEVADEBUG` checks are opt-in at compile time: when disabled (the default `NEVADEBUG=""`), the Go backend emits no debug monitor, wrapper, port type descriptors, or checks, so normal builds incur zero runtime overhead.

For example: `NEVADEBUG=graph_wiring=1,msg_immutability=1,goroutine_leaks=1,port_types=1 neva run src`.

The CLI also reads these environment variables:

| Variable | Read by | Use |
| --- | --- | --- |
| `GOOS`, `GOARCH` | `run`, `build`, `install` | Saved and restored around compilation. The CLI sets them to the host or to `--target-os`/`--target-arch`, and the native backend reads `GOOS` to name a Windows `.exe`. |
| `GOBIN`, `GOPATH` | `install` | Install directory: `$GOBIN`, then `$GOPATH/bin`, then `~/go/bin`. |
| `HOME` (`USERPROFILE` on Windows) | builder, `install` | Home directory for `~/neva` (standard library, dependencies, and lock file) and the `~/go/bin` fallback. |

The Go toolchain that builds the generated module inherits the rest of the
environment, so variables such as `GOFLAGS` apply to that build.

## Logical And Physical Graph

The source graph is the program's meaning; the generated graph is only one way
to execute it (see [Declarative Nature](../user/book/about.md#declarative-nature)). Lowering may change the
shape of the graph: IR generation inlines components, and the Go backend
removes intermediate connections. Future passes, such as merging chains of
native nodes into one goroutine, follow the same contract:

- every execution of the transformed program must be an execution the source
  graph allows;
- a transformation must not introduce a deadlock, for example by merging nodes
  on a cycle;
- the source graph stays what users see in text, the visual editor, and
  diagnostics. Debug builds may disable a transformation that hides it.

Merging nodes is only worth it where a connection costs more than the work it
separates, and it is only safe where no observable concurrency is lost. A merge
candidate is therefore a linear chain of native nodes whose runtime functions
are known to be pure and non-blocking. Never merge across a blocking function
(I/O, network, timers), a fan-in, a fan-out, or a cycle. A native function
without that knowledge, including user Go interop, is treated as blocking.
Because IR generation inlines every Neva component, user components benefit
without annotations of their own.

The standard library must not work around execution cost with duplicate APIs;
fix the cost in the compiler or runtime instead.

## Type-System Changes

Before changing grammar, AST, analyzer, or type-system code, create a minimal
reproducer and establish which existing language invariant it violates. Check
whether the requested behavior is already expressible by an existing type,
union, component, or standard-library contract. Do not introduce a special
case for a component when a general language rule is the actual model.
