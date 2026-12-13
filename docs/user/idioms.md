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

## Values And Streams

Data in Neva is either a value or a stream:

- A value (`list`, `dict`, `string`, `struct`) is data available as a whole at
  one moment. It can be stored, passed on, indexed, measured, and concatenated.
- A stream is data whose elements arrive over time: input, events, or a
  generated or infinite sequence.

Two questions decide which one a component works with:

1. Do the elements arrive over time? Then they form a stream.
2. Does the operation do something with each element, such as mapping,
   filtering, folding, or a side effect? Then it takes a stream.

Otherwise it is an operation on a value, like `Len`, `lists.At`, or
`lists.Concat`. For example, `strings.Split` returns a `list<string>`: the
string is already whole, and its parts are often used by index or by count. A
fold such as `streams.Reduce` or `strings.Join` takes a stream, because it
processes every element.

Moving between the two is always explicit. To process a list element by
element, put a converter node into the chain instead of looking for a list
version of a stream component, for example `split -> from_list -> join`, where
`from_list` is a `streams.FromList` node.

Higher-order components such as `streams.Map`, `streams.Filter`,
`streams.Reduce`, and `streams.ForEach` take a stream because they run a
handler node for every element; Neva has no loops or recursion to do that
inside a component.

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
