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
src/main.neva:7:1: error: outport println:err is not connected
  note: Neva doesn't allow dropping errors: every :err outport must be handled.
  help: connect it (println:err -> ...)
  help: or add '?' to the node to pass the error to the parent's :err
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
