# Safety guarantees

Which bugs does each language prevent before a program runs? The markers
describe the protection for each case.

- ✅ **Prevented** by a language rule or a compiler error.
- ⚠️ **Qualified** by a known gap, a warning, or an explicit run-time check.
- ○ **Possible** in a program that compiles.

The Rust column covers safe Rust and uses standard-library channels. The
[language comparison](./comparison.md) covers programming style and deployment.

| Bug or failure | Neva | Go | Rust |
| --- | --- | --- | --- |
| Incompatible typed assignment or connection | ⚠️ Connection types are checked, with [known compiler bugs](#known-type-checking-bugs-in-neva). | ✅ Assignments and channel sends must use assignable types. | ✅ Assignments and channel sends must use compatible types. |
| Null pointer dereference | ✅ Neva source has no pointer values or `null`. Use `maybe<T>` to model an optional value. | ○ A pointer can be `nil`. Dereferencing it panics. | ✅ Safe references cannot be null. Use `Option<T>` to model an optional value. |
| Missing dictionary or map key | ⚠️ The dictionary lookup API reports a missing key on `:err`. | ○ `m[key]` yields the value type's zero value when the key is absent. Use `value, ok := m[key]` to check presence. | ⚠️ `HashMap::get` returns `Option`. Indexing a map with an absent key panics. |
| Out-of-bounds sequence index | ⚠️ Neva has no direct list-indexing syntax. `lists.At` checks the index at run time and reports failure on its required `:err` path. | ⚠️ An invalid array or slice index panics at run time. Constant indices can be rejected at compile time. | ⚠️ An invalid array or slice index can panic. `get` checks the index and returns `Option`. |
| Ignored error result | ⚠️ A node's `:err` must be connected or propagated with `?`. A graph can discard the error explicitly or lose that obligation at a component boundary. | ○ An `error` result can be discarded without a diagnostic from the compiler. | ⚠️ An unused `Result` normally causes a warning. The caller can explicitly discard it. |
| Omitted branch | ○ A `Switch` may leave `:else` unwired, which discards unmatched messages. [Coverage of union tags](https://github.com/nevalang/neva/issues/202) is unchecked. | ○ A switch can omit cases and its default branch. | ✅ A [`match` must be exhaustive](https://doc.rust-lang.org/book/ch06-02-match.html). A wildcard covers all remaining values. |
| Message path with a missing endpoint | ⚠️ The compiler requires node inputs, component outputs, and node error outputs to be wired. It allows some node result outputs to remain unused. | ○ A channel can be created and used without a goroutine on the other end. | ○ Either channel endpoint can remain unused. Once the peer is dropped, send or receive reports disconnection. |
| Send after close or receive after the channel drains | ⚠️ Neva code cannot close a graph connection. A stream's `Open`, `Data`, and `Close` values still follow a run-time protocol, which the compiler does not verify. | ○ Sending to a closed channel or closing it again panics. Receiving from a drained, closed channel returns the zero value and `ok == false`. | ⚠️ After disconnection, sends fail and receives return an error once buffered messages drain. |
| Data race on shared memory | ✅ Neva nodes exchange immutable values. Native Go code is responsible for preserving immutability and synchronizing its own state. | ○ Shared mutable memory is allowed. The [optional race detector](https://go.dev/doc/articles/race_detector) checks executed paths. | ✅ Safe Rust [rules out data races](https://doc.rust-lang.org/nomicon/races.html). |
| Result depends on event order | ○ Independent messages can arrive in different orders. A graph can explicitly synchronize them. | ○ Concurrent operations can run in different orders. | ○ Ownership rules still allow behavior that depends on the order of events. |
| Deadlock or stalled input | ○ A wired input may never receive a message. A feedback cycle can deadlock while waiting for its first value. | ○ Channel operations and locks can wait indefinitely. | ○ Channel operations and locks can wait indefinitely. |
| Non-termination | ○ A graph may keep processing messages indefinitely. | ○ A program can keep running indefinitely. | ○ A program can keep running indefinitely. |
| Resource leak | ○ A graph can leave a file handle open. Its lifetime is managed by the graph or by the API that owns it. | ○ A program must manage resources such as open files and blocked goroutines. | ○ Destructors usually release resources when ownership ends. Safe code can still keep a resource alive, for example in an [`Rc` reference cycle](https://doc.rust-lang.org/book/ch15-06-reference-cycles.html). |
| Unbounded memory growth | ○ Built-in connections apply backpressure. A node can still accumulate state as it processes more input. | ○ Built-in channel buffers have a fixed capacity. Application queues and other state can grow. | ○ The standard library offers both unbounded channels and bounded `sync_channel`. Program state can grow even with bounded queues. |
| Integer overflow at run time | ○ Built-in integer addition wraps. Adding 1 to the largest `int` gives the smallest `int`. | ○ Run-time integer addition also wraps for a given integer width. Overflowing typed constant expressions are rejected. | ⚠️ Cargo's default debug profile checks overflow and panics. Its default release profile wraps on addition. Explicit checked and wrapping operations are available. |

## Known type-checking bugs in Neva

- A constant declared as `list<int>` can contain a string element. The compiler
  currently misses the mismatch inside the literal. [Issue #1273.](https://github.com/nevalang/neva/issues/1273)
- A connection can accept a struct with `items: list<Item>` even when the
  sender's `Item.id` is `int` and the receiver expects `string`.
  [Issue #1274.](https://github.com/nevalang/neva/issues/1274)
- A dependency can accept a component with the wrong port types or port names.
  [Issue #435.](https://github.com/nevalang/neva/issues/435)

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
operation finishes. [Rust channel capacities.](https://doc.rust-lang.org/std/sync/mpsc/)

**Overflow.** For a signed 64-bit integer, wrapping addition sends
`9223372036854775807 + 1` to `-9223372036854775808`. This is the behavior
of Neva's built-in addition and Go's run-time `int64` addition. Rust can
make overflow a panic, an explicit result, or a wrapped value.
[Go integer overflow.](https://go.dev/ref/spec#Integer_overflow)
[Rust overflow settings.](https://doc.rust-lang.org/cargo/reference/profiles.html#overflow-checks)
