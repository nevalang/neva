# Compile-time guarantees

What can still go wrong after a program compiles? This comparison covers stock
Neva, Go, and safe Rust. It distinguishes compiler errors from warnings,
runtime checks, and conventions.

| Bug class | Neva | Go | Rust |
| --- | --- | --- | --- |
| Incompatible values | The compiler checks sender and receiver types at each connection. Known gaps include [composite constants](https://github.com/nevalang/neva/issues/1273), [nested field types](https://github.com/nevalang/neva/issues/1274), and [dependency injection](https://github.com/nevalang/neva/issues/435). | The compiler checks value assignments, including channel sends. A dynamic type assertion can still fail at runtime. | The compiler checks assignments and channel sends. A downcast through `Any` can still fail at runtime. |
| Missing value | Use `maybe<T>` with `Some` and `None` to represent absence. | Pointers and some other types can be `nil`. Dereferencing a nil pointer panics at runtime. | Use `Option<T>` to represent absence. Unwrapping `None` panics at runtime. |
| Ignored error | The compiler requires a node's `:err` outport to be connected or propagated with `?`. The graph can still route the error to a component that discards it. | A caller can discard an `error` result. | An unused `Result` triggers a warning by default. A caller can explicitly discard it. |
| Missing branch | A switch expression requires a default branch. A low-level `Switch` node can still leave its `:else` output unwired. | A switch may omit both cases and a default. | The compiler checks that a [`match` is exhaustive](https://doc.rust-lang.org/book/ch06-02-match.html). |
| Unconnected ports | The compiler checks node inputs, component outputs, and node error outputs. A node with multiple result outputs can leave some unused. Connected edges can still carry zero messages at runtime. | A compiler-valid channel can have no sender or no receiver. | A compiler-valid channel can have no sender or no receiver. |
| Shared-memory data race | Neva code has no shared mutable message variables. The Go runtime and native components must preserve value immutability. Race-detector tests cover the executions they exercise. | Shared mutable memory is allowed. The optional [race detector](https://go.dev/doc/articles/race_detector) checks executions at runtime. | Safe Rust rules out data races. [Logical races](https://doc.rust-lang.org/nomicon/races.html), where behavior depends on execution order, can still occur. |
| Deadlock, stalled graph, or non-termination | All ports can be wired and execution can still get stuck or run forever. For example, a feedback loop can wait for data no node can produce. | Compiling does not guarantee that threads make progress or finish. | Compiling does not guarantee that threads make progress or finish. |
| Resource leaks or growing memory use | A node can retain resources or collect a stream indefinitely. `streams.Product` collects both inputs before emitting pairs. | Goroutines, resources, and queues can outlive their intended use. | Safe Rust can still leak resources or accumulate an unbounded queue. |
| Out-of-bounds list or array access | `lists.At` reports an invalid index via `:err` at runtime. | Runtime array and slice indexing panics on an invalid index. | Array and slice indexing panics on an invalid index. `get` returns an `Option`. |
| Integer overflow at runtime | Built-in integer addition wraps on overflow. | [Integer arithmetic](https://go.dev/ref/spec#Integer_overflow) can wrap. | Built-in arithmetic can panic or wrap, depending on [overflow-check settings](https://doc.rust-lang.org/reference/expressions/operator-expr.html#overflow). |

Neva's [types](./book/types.md) describe which values can cross an edge. Its
[networks](./book/networks.md) describe how those edges connect. Those are separate
from a stream's protocol: `stream<T>` permits `Open`, `Data`, and `Close` as
values, while their order and number are properties of the running graph.
