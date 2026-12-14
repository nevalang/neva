# Compiler Errors

Compiler errors are the main way users and LLMs learn the rules of Neva. An
error should be as easy to grasp as one from Rust or Elm: it says what
happened, where, which language rule was broken, and, when the fix is clear,
what to do instead.

This page owns the content of an error. How errors are printed (source
snippets, carets) and how their locations are tracked is
[#782](https://github.com/nevalang/neva/issues/782); error codes are
[#1227](https://github.com/nevalang/neva/issues/1227); reporting several errors
per run is [#1232](https://github.com/nevalang/neva/issues/1232).

## Anatomy

```text
src/main.neva:7:1: error: outport `println:err` is not connected
  note: Neva doesn't allow dropping errors: every `:err` outport must be handled.
  help: connect it: `println:err -> ...`
  help: add `?` to the node to pass the error to the parent's `:err`
```

| Part | Field | Content |
| --- | --- | --- |
| Location | `Meta` | Where it happened. Points at the exact token, not the enclosing node. Not part of the text. |
| Headline | `Message` | What happened, in the user's terms. Impersonal, as in Rust. No compiler internals such as entity, ref, subtype, or scope. |
| `note:` | `Note` | The language rule in one sentence, so the reader learns the language. Omitted when the headline already states the rule. |
| `help:` | `Help` | One line per concrete fix, only when the check has enough data to be sure. Unknown names get a "did you mean" suggestion. |

## Principles

- **Write the text where the rule is checked.** Lower layers such as the type
  system and scope lookup return typed data (`ts.Error` with a kind), not user
  text. The analyzer adds the context it knows: which port, node, or constant
  the problem is in.
- **Keep the text independent of rendering.** A message must read well in the
  CLI, in an editor through the language server, and next to a future source
  snippet. Location comes from `Meta`, not from the text.
- **Apply the same rules to every stage.** Parser errors follow this policy
  too. The headline does not name the compiler stage and does not link to
  documentation.

## Wording

1. **The headline states the fact, not the failed check.**

   ```text
   before: unhandled error: println:err
   after:  outport `println:err` is not connected

   before: Index for non-array port
   after:  port `println:data` is not an array port and can't be indexed
   ```

2. **Name the kind of the thing, and quote source text exactly as written, in
   backticks.** Names, port addresses, types, and code to write all go in
   backticks.

   ```text
   before: entity not found: Printn
   after:  component `Printn` is not defined in package `fmt`

   before: can't get type def from scope by ref: entity not found: Foo
   after:  type `Foo` is not defined
   ```

3. **Use only terms from the user documentation**, such as component, node,
   port, inport, outport, sender, receiver, connection, and entity. Compiler
   vocabulary such as ref, scope, def, frame, kind, subtype, supertype, or Go
   type names does not belong in an error.

   ```text
   before: Incompatible types: u -> .age: subtype struct is missing field of supertype: age
   after:  struct type `User` has no field `age`
   ```

4. **For a type mismatch, show both sides with their types.**

   ```text
   before: Incompatible types: "hi" -> println: subtype instance must have same ref as supertype: got string, want int
   after:  `'hi'` (`string`) can't be sent to `println:data` (`int`)
   ```

5. **Form of each part.** The headline is lowercase and has no final period.
   `note:` is one full sentence that states the general rule. `help:` is
   imperative and lowercase, shows the code to write where possible, and has
   one line per alternative without a leading "or".

6. **A compiler bug is not the user's mistake.** An impossible internal state,
   including a panic, is reported as an internal compiler error and never
   worded as a problem in the program:

   ```text
   error: internal compiler error: <what broke>
     note: this is a bug in the Neva compiler, not in your program.
     help: report it with the program that triggered it
   ```
