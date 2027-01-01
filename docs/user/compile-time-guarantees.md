# Safety guarantees

How does each language handle common failure classes? Each mark describes the
strongest guarantee for ordinary code that contains the bug, from compile-time
rejection down to fail-fast panics or silent failures.

This table covers **domain-independent failure classes**—bugs in types, null
values, bounds, overflow, ignored errors, channel or stream protocols, data
races, resources, and deadlocks. Preventing them does not depend on
application-specific business logic, unlike full functional correctness or
dependent-type specifications.

- ✅ **Prevented at compile time**: the compiler rejects every program with the
  bug, and the only way around it is a construct whose purpose is to opt out,
  such as `unsafe`, `unwrap`, `let _ =`, an explicit `Del`, or a type assertion.
- ☑️ **Prevented at compile time with known gaps**: the compiler enforces a
  rule against the bug, but a documented gap lets some ordinary code without an
  opt-out bypass it.
- ⚠️ **Warned at compile time**: the program compiles, but the compiler or the
  official toolchain checker warns on the common form of the bug.
- 🚀 **Fail-fast at startup**: the program compiles, but fails immediately on
  program start before processing data.
- 🛑 **Fail-fast at run time**: the program compiles, but panics loudly with a
  trace or error instead of silently corrupting data.
- ❌ **Silent corruption, UB, hang, or leak**: the program compiles and
  continues running with wrong data, a data race, a deadlock, or a resource
  leak.

The marks follow these rules:

- A mark captures the full practical safety tier—from compile-time prevention
  through fail-fast startup or run-time panics down to silent failure.
- A mark follows the weakest ordinary form that the language or its standard
  library offers. For example, Rust's `m[key]` panics on an absent key (`🛑`),
  so a checked `get` does not raise the mark; Go's closed channels panic on send
  but silently return a zero value on receive, so the weaker form (`❌`) applies.
- A check that covers only compile-time constants does not change the mark.
- Only the official toolchain counts: the compiler and its checker, such as
  `rustc`'s default lints and `go vet`. Third-party linters do not.
- The scope is safe Rust, Go without `unsafe` or cgo, and Neva without native
  Go code. The Rust column uses standard-library channels.

The [language comparison](./comparison.md) covers programming style and
deployment.

| Bug or failure | Neva | Go | Rust |
| --- | --- | --- | --- |
| Incompatible typed assignment or connection | ✅ Constant values, graph connections, and injected component interfaces must match their declared types. | ✅ Assignments and channel sends must use assignable types. | ✅ Assignments and channel sends must use compatible types. |
| Null pointer dereference | ✅ Neva source has no pointer values or `null`. Use `maybe<T>` to model an optional value. | 🛑 A pointer can be `nil`. Dereferencing it panics at run time. | ✅ Safe references cannot be null. Use `Option<T>` to model an optional value. |
| Missing dictionary or map key | ✅ `dicts.Get` reports a missing key on `:err`, which must be connected. | ❌ `m[key]` silently yields the value type's zero value when the key is absent. Use `value, ok := m[key]` to check presence. | 🛑 Indexing a map with an absent key panics at run time. `HashMap::get` returns `Option`, but nothing requires it. |
| Out-of-bounds sequence index | ✅ Neva has no direct list-indexing syntax. `lists.At` checks the index at run time and reports failure on its required `:err` path. `Slice` clamps its bounds to the sequence instead of failing. | 🛑 An invalid array or slice index panics at run time. Only a negative constant index or a constant index past the end of an array is rejected at compile time. | 🛑 An invalid array, slice, or `Vec` index panics at run time. Only a constant index past the end of an array is rejected at compile time. `get` checks the index and returns `Option`. |
| Ignored error result | ☑️ A node's `:err` must be connected or propagated with `?`. A graph can discard the error explicitly. A wrapper component that forwards the error through an ordinary output removes that obligation for its caller ([#1286](https://github.com/nevalang/neva/issues/1286)). | ❌ An `error` result can be discarded without a diagnostic from the compiler or `go vet`. | ⚠️ An unused `Result` causes the default `unused_must_use` warning. The caller can explicitly discard it. |
| Omitted branch | ❌ `If` requires both `:then` and `:else` to be wired. A `Switch` may leave `:else` unwired, which discards unmatched messages. [PR #1312](https://github.com/nevalang/neva/pull/1312) makes `Switch` require it. [Coverage of union tags](https://github.com/nevalang/neva/issues/202) is unchecked. | ❌ A switch can omit cases and its default branch. | ✅ A [`match` must be exhaustive](https://doc.rust-lang.org/book/ch06-02-match.html). A wildcard covers all remaining values. |
| Message path with a missing endpoint | ✅ The compiler requires node inputs, component inputs and outputs, and node error outputs to be wired. An unwired node result is discarded, so its sender never waits for a receiver. | ❌ A channel can be created and used without a goroutine on the other end. | ❌ Either channel endpoint can remain unused. Once the peer is dropped, send or receive reports disconnection. |
| Send after close or receive after the channel drains | ❌ Neva code cannot close a graph connection. A stream's `Open`, `Data`, and `Close` values still follow a run-time protocol, which the compiler does not verify. | ❌ Sending to a closed channel or closing it again panics, but receiving from a drained, closed channel silently returns the zero value (with `ok == false`). | ✅ A channel has no close operation: it disconnects when the `Receiver` or every `Sender` is dropped, and a dropped endpoint cannot be used. After disconnection, sends fail and receives return an error once buffered messages drain. |
| Data race on shared memory | ✅ Neva nodes exchange immutable values. | ❌ Shared mutable memory is allowed. The [optional race detector](https://go.dev/doc/articles/race_detector) checks executed paths at run time. | ✅ Safe Rust [rules out data races](https://doc.rust-lang.org/nomicon/races.html). |
| Result depends on event order | ❌ Independent messages can arrive in different orders. A graph can explicitly synchronize them. | ❌ Concurrent operations can run in different orders. | ❌ Ownership rules still allow behavior that depends on the order of events. |
| Deadlock or stalled input | ❌ A wired input may never receive a message. A feedback cycle can deadlock while waiting for its first value. | ❌ Channel operations and locks can wait indefinitely. | ❌ Channel operations and locks can wait indefinitely. |
| Non-termination | ❌ A graph may keep processing messages indefinitely. | ❌ A program can keep running indefinitely. | ❌ A program can keep running indefinitely. |
| Resource leak | ❌ A handle from `io.Open` or `io.Create` stays open until the graph sends it to `io.Close` or the run ends, and nothing checks that the graph closes it. `io.ReadAll` and `io.WriteAll` close their file themselves. | ❌ A program must manage resources such as open files and blocked goroutines. | ☑️ Destructors release resources when ownership ends. Safe code can still leak, for example through an [`Rc` reference cycle](https://doc.rust-lang.org/book/ch15-06-reference-cycles.html) or [`mem::forget`](https://doc.rust-lang.org/std/mem/fn.forget.html). |
| Unbounded memory growth | ❌ Built-in connections apply backpressure. A node can still accumulate state as it processes more input. | ❌ Built-in channel buffers have a fixed capacity. Application queues and other state can grow. | ❌ The standard library offers both unbounded channels and bounded `sync_channel`. Program state can grow even with bounded queues. |
| Integer overflow at run time | ❌ The compiler does not check it. Built-in integer addition wraps: adding 1 to the largest `int` gives the smallest `int`. [PR #1307](https://github.com/nevalang/neva/pull/1307) makes it panic loudly at run time (`🛑`). | ❌ Run-time integer addition wraps for a given integer width. Overflowing typed constant expressions are rejected at compile time. | ❌ The default `arithmetic_overflow` lint rejects only overflow it can compute at compile time. Cargo's default debug profile panics at run time, but its default release profile wraps silently. Explicit checked and wrapping operations are available. |

A typed assignment and an operation on that value have different failure
modes. For example, Go can type-check an integer sent to a channel and still
panic if the channel is closed at run time. A one-result Go type assertion
also panics when the dynamic type does not match. In Rust a downcast through
`Any` reports failure explicitly. [Go specification.](https://go.dev/ref/spec)
[Rust `Any`.](https://doc.rust-lang.org/std/any/trait.Any.html)

## How to read the run-time cases

**Missing values.** Neva's [`maybe<T>`](./book/types.md#maybet) and Rust's
`Option<T>` put absence in the value's type. A message containing `None`
can still arrive on an edge. Rust's `unwrap` panics on `None`. A branch that
sends nothing is a question of progress. In Go, a missing map entry can look
like a present entry containing `0` or `""` when the presence result is
ignored. A nil map can be read,
but writing to it panics. [Go map indexing.](https://go.dev/ref/spec#Index_expressions)

**Error routing.** Connecting `:err` requires an explicit destination, such
as propagation, recovery, or a deliberate discard with `Del`. The compiler
currently tracks the port name. A wrapper that forwards the error through an
ordinary output can make it optional for its caller.
[Issue #1286.](https://github.com/nevalang/neva/issues/1286)

**Progress and ordering.** A filtered value or an unselected branch can
legitimately produce no message. A graph stalls when another node still waits
for that message. A graph can also remain active forever while messages
continue to move. In Go, a direct send to or receive from a nil channel blocks
forever. A data race involves concurrent access to the same memory, with at
least one write and no synchronization. A race between events concerns which
action wins, even when both messages are immutable. [Go channel operations.](https://go.dev/ref/spec#Receive_operator)
[Neva network rules.](./book/networks.md)
[Neva progress analysis.](https://github.com/nevalang/neva/issues/1281)

**Resources and buffering.** Backpressure limits the rate of handoffs. Any
stage that keeps every item while waiting for a stream to finish can still
grow without bound. Incremental processing or an explicit bound limits that
growth. APIs with scoped resource ownership can release a handle when its
operation finishes. The Neva runtime closes file handles that are still open
when the program ends. [Rust channel capacities.](https://doc.rust-lang.org/std/sync/mpsc/)

**Overflow.** For a signed 64-bit integer, wrapping addition sends
`9223372036854775807 + 1` to `-9223372036854775808`. This is the behavior
of Neva's built-in addition and Go's run-time `int64` addition. Rust can
make overflow a panic, an explicit result, or a wrapped value.
[Go integer overflow.](https://go.dev/ref/spec#Integer_overflow)
[Rust overflow settings.](https://doc.rust-lang.org/cargo/reference/profiles.html#overflow-checks)
