# Language comparison

Neva builds programs from nodes connected by a dataflow graph. Go and Rust
are useful comparisons for native programs and concurrency. Erlang, Elixir,
and Gleam show a related message-passing model on the BEAM.

| Feature | Neva | Go | Rust | Erlang / Elixir | Gleam |
| --- | --- | --- | --- | --- | --- |
| Program structure | Components and explicit dataflow graphs | Functions and imperative control flow | Functions, expressions, traits, and pattern matching | Functional code and pattern matching | Functional code and pattern matching |
| Concurrency | Nodes run concurrently and synchronize through their connections | Goroutines, channels, and shared memory | Threads and channels, or tasks on an async executor | Lightweight processes, mailboxes, and OTP supervision | OTP actors and supervision on the BEAM |
| Communication topology | The compiler sees the graph's connections | Code creates channels and passes them between goroutines | Code creates channels and passes endpoints between threads or tasks | Processes send to addresses resolved at run time | Programs use typed actor APIs on the BEAM and obtain actor addresses at run time |
| Type system | Static, with structural compatibility | Static, with named types and structural interface satisfaction | Static, with nominal user-defined types and trait constraints | Erlang is dynamically typed. Elixir is introducing gradual typing. | Static, with type inference and algebraic data types |
| Memory management | Garbage-collected by the Go runtime | Garbage-collected | Ownership and borrowing, with optional reference counting | Per-process garbage collection on the BEAM | Garbage collection provided by the target runtime |
| Streaming | Streams are values routed through the graph, with standard components for mapping, filtering, and joining | Channels and library abstractions such as `io.Reader` | Iterators, async streams, channels, and ecosystem libraries | Process messaging and ecosystem libraries | Iterators and ecosystem libraries, plus actor messaging on the BEAM |
| Build and deployment | Builds a native executable through Go | Builds native executables for supported targets | Builds native executables for supported targets | Compiles to BEAM bytecode and deploys with the BEAM runtime | Targets the BEAM or JavaScript |

For compiler checks, run-time failures, and known gaps, see
[Safety guarantees](./compile-time-guarantees.md).

Language references: [Go specification](https://go.dev/ref/spec),
[The Rust Programming Language](https://doc.rust-lang.org/book/),
[Erlang processes](https://www.erlang.org/doc/system/ref_man_processes.html),
[Elixir's gradual type system](https://hexdocs.pm/elixir/gradual-set-theoretic-types.html),
and [Gleam](https://gleam.run/).
