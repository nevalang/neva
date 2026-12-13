# Idiomatic Neva

This page describes how Neva programs and the standard library are meant to be
designed. The [style guide](./style_guide.md) covers formatting and naming;
this page covers the decisions behind an API or a network. It grows as new
idioms are settled.

## The Graph Is The Meaning Of A Program

A Neva program is a graph of nodes and connections. The graph defines what the
program does: which data goes where, and which work may happen at the same
time. It does not define how the program is executed.

The compiler may execute the graph differently, as long as the program still
behaves in a way the graph allows. It already removes component boundaries and
intermediate connections, and future versions may merge chains of nodes into a
single unit of execution. Text and the visual editor always show the graph as
written.

This has three consequences:

- Design components and networks by what the data means, not by what a
  connection costs today. Message cost belongs to the current implementation,
  and lowering it is the job of the compiler and runtime.
- The standard library does not ship twin components that differ only in cost,
  such as the same operation for a list and for a stream kept only because one
  of them is faster.
- Concurrency is part of the meaning. Nodes that do not depend on each other
  may run at the same time, so a program must not rely on an order that its
  graph does not enforce. For example, `[a, b] -> :stop` stops on whichever
  message comes first; to stop after both, make one wait for the other, for
  instance with `Lock`.

## Neva Is Self-Sufficient

Any program, including a performance-sensitive one, should be writable in Neva.
If ordinary work requires Go, that is a defect of the language or its standard
library, not an expected workflow.

Neva also has lower-level tools. Everyone should know they exist, but they are
not the default way to write code:

- Native components, Go implementations declared with
  [`#extern`](./book/directives.md#extern), are for standard-library and
  library authors, and for users who understand the trade-offs. They are also
  a last-resort optimization where a Neva network is impractical.
- Packages with mutable and unsafe APIs are planned as a middle ground between
  immutable Neva and Go, for the places where the default model is not enough.
