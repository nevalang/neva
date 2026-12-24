# Tutorial

Welcome to a tour of the Neva programming language. This tutorial will introduce you to Nevalang through a series of guided examples.

1. [Welcome](#welcome)
   - [What kind of language is this?](#what-kind-of-language-is-this)
   - [Installation](#installation)
   - [Hello, World!](#hello-world)
   - [Compiling programs](#compiling-programs)
   - [Command-line help](#command-line-help)
2. [Core Concepts](#core-concepts)
   - [Components](#components)
   - [Messages and Basic Types](#messages-and-basic-types)
   - [Constants](#constants)
   - [Modules and Packages](#modules-and-packages)
   - [Imports and Visibility](#imports-and-visibility)
3. [Dataflow Basics](#dataflow)
   - [Chained Connections](#chained-connections)
   - [Multiple Ports](#multiple-ports)
   - [Fan-In/Fan-Out](#fan-infan-out)
   - [Binary Operators](#binary-operators)
   - [Ternary Operator](#ternary-operator)
   - [Switch](#switch)

## Welcome

### What Kind of Language is This?

Nevalang is a general-purpose programming language that uses dataflow instead of control flow, lacking variables and functions, and expressing programs through pure message passing with nodes, connections, and ports. It is implicitly parallel, meaning all nodes operate in parallel by default, eliminating the need for threads, coroutines, or async-await, which simplifies some tasks while complicating others.

Influenced by functional programming, Nevalang embraces immutability and higher-order components, disallowing data mutation and shared state. It is a compiled, strongly statically-typed, garbage-collected language, sharing Go's abstraction level but aligning more with Rust's strictness. Using Go as a backend, it supports all Go targets, including WASM and cross-compiled machine code.

### Installation

#### Requirements

Make sure you have [Go compiler](https://go.dev/dl/) installed.

#### Via Shell Script

For Mac OS and Linux:

```shell
curl -sSL https://raw.githubusercontent.com/nevalang/neva/main/scripts/install.sh | bash
```

The script installs `neva` into `~/.local/bin` by default. Ensure that
directory is in your `PATH`, then restart your terminal or VS Code. To choose
another user-writable destination, set `NEVA_INSTALL_DIR` before running it.

If your device is connected to a chinese network:

```shell
curl -sSL https://raw.githubusercontent.com/nevalang/neva/main/scripts/china/install.sh | bash
```

For Windows (see [issue](https://github.com/nevalang/neva/issues/499) with Windows Defender, try manual download from [releases](https://github.com/nevalang/neva/releases) if installation won't work):

```batch
curl -o installer.bat -sSL https://raw.githubusercontent.com/nevalang/neva/main/scripts/install.bat && installer.bat
```

#### From Source

Here's how you can build Nevalang for all supported platforms

```
git clone github.com/nevalang/neva
cd neva
make build
```

After building is finished, pick the one for your architecture and put it in your `PATH`. The rest of the binaries can be removed.

If you don't have Make or you only want to build for your platform, open the `Makefile` in the root of the repository and check what the `build` command does. For example, to build for Mac OS, the instruction is `GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o neva-darwin-amd64 ./cmd/neva`

#### Testing

After installation is finished, you should be able to run the `neva` CLI from your terminal

```shell
neva version
```

It should emit something like `0.41.0`

### Hello, World!

Once you've installed the neva-cli, you are able to use the `new` command to scaffold new Nevalang projects

```shell
neva new my_awesome_project
```

If you already have a boilerplate repository, you can pass it with the `--template` flag. Any remote Git repository can be used, and you can append a revision with `@` to pick a specific branch, tag, or commit. For example:

```shell
neva new --template=github.com/example/neva-template@stable awesome_project
```

The CLI will clone the repository, optionally checking out the requested revision, and copy its contents into the target directory without the Git metadata.

Each new project contains a Hello World program, so we can just run it

```shell
neva run my_awesome_project/src
```

You should see the following output:

```shell
Hello, World!
```

If you open `my_awesome_project/src/main.neva` with your favorite IDE, you'll see this:

```neva
import {
	fmt
	runtime
}

// main prints a greeting and propagates failures to the runtime panic node.
def Main(start any) (stop any) {
        println fmt.Println<string>
        panic runtime.Panic
        ---
        :start -> 'Hello, World!' -> println
        println:res -> :stop
        println:err -> panic
}
```

Congratulations, you have just compiled and executed your first Nevalang program!

### Compiling Programs

As mentioned, `neva run` builds and runs the executable, then cleans up by removing the temporary binary. This is useful for development, but for production, we usually prefer separate compilation and execution. You can achieve this with the `neva build` command.

```neva
neva build my_awesome_project/src
```

This will produce an `output` file in the directory where neva-cli was executed, typically the project's root. Let's run our executable.

```shell
./output
```

Once again you should see `Hello, World!`.

> Execute `neva build --help` to learn more - how to compile to Go, WASM or how to do cross-compilation e.g. compile linux binaries in windows.

For `native` and `wasm` targets, you can pass a Go CPU profile to enable
profile-guided optimization (PGO):

```shell
neva build --pgo=cpu.pprof my_awesome_project/src
```

`--pgo` accepts a path to a `.pprof` / `.pgo` CPU profile file, `auto`, or
`off`. For `--target=go`, pass `-pgo` directly when running `go build` on the
generated Go module.

### Command-Line Help

Run `neva --help` to see the available commands, and append `--help` to a
command to see its options. During development, `neva run` builds and runs a
project; use `neva build` when you need a standalone executable.

The formatter handles file-local syntax and layout only. It does not resolve
modules, type-check, or change program meaning. Rules that need semantic
information belong to the linter or an explicit refactoring.

### Editor and developer tools

Neva developer tools are standalone `neva-*` executables. Once a tool is
installed on your `PATH`, the CLI provides a consistent entry point for it:

```shell
neva tool lsp
```

The command above proxies standard input, output, errors, arguments and exit
status to `neva-lsp`. This keeps the compiler independent of individual tools:
the same mechanism works for a future `neva-view` or another `neva-*` command.
Install each tool using its own documented release method.

## Core Concepts

### Components

Components are the basic building blocks in Nevalang. Let's look at the simplest possible Nevalang program:

```neva
def Main(start any) (stop any) {
    :start -> :stop
}
```

This program defines a `Main` component with:

- An input port `start` that accepts any type
- An output port `stop` that outputs any type
- A connection `->` that passes messages from `start` to `stop`

When this program runs:

1. Runtime sends a message to `start`
2. Message flows through the connection to `stop`
3. Program terminates

Most components do more interesting work by using nodes to process data:

```neva
import {
    fmt
}

def Main(start any) (stop any) {
    println fmt.Println<string>
    ---
    :start -> println
    [println:res, println:err] -> :stop
}
```

The `---` separator divides the component into two sections:

- Above: Node declarations (components used)
- Below: Network connections (data flow)

This program:

1. Creates a node `println` using `fmt.Println`
2. Sends the message from `start` to `println` to print it
3. Prints `{}` (start message) and terminates

### Messages and Basic Types

Back to hello world:

```neva
import {
    fmt
}

def Main(start any) (stop any) {
    println fmt.Println<string>
    ---
    :start -> 'Hello, World!' -> println
    [println:res, println:err] -> :stop
}
```

We sent `'Hello, World!'` to the `println` node. This is a string message literal, one of Nevalang's basic literal types.

```neva
// `bool` - Boolean values: true or false
true -> println   // prints: true
false -> println  // prints: false

// `int` - 64-bit signed integer numbers
42 -> println    // prints: 42
-100 -> println  // prints: -100

// `float` - 64-bit floating-point numbers
3.14 -> println    // prints: 3.14
-0.5 -> println    // prints: -0.5

// `string` - UTF-8 encoded text
'Hello!' -> println              // prints: Hello!
'Numbers: 123' -> println        // prints: Numbers: 123
'Special chars: @#$' -> println  // prints: Special chars: @#$
```

These primitive types are the basis for sending messages between nodes. We'll cover complex types later.

For raw binary payloads, Nevalang also has `bytes` type. It has no direct literal syntax; use explicit converters (for example `bytes.FromString`) when needed.

### Constants

Nevalang has no variables, only constants. Constants allow you to reuse values across your program. They must have explicit types and be known at compile-time. A constant's value cannot change during execution. Define constants using the `const` keyword:

```neva
const is_active bool = true
const age int = 25
const pi float = 3.14
const greeting string = 'Hello!'
```

Use `$` to prefix a constant in a network:

```neva
const greeting string = 'Hello!'

def Main(start any) (stop any) {
    println fmt.Println<string>
    ---
    :start -> $greeting -> println
    [println:res, println:err] -> :stop
}
```

### Modules and Packages

Here's the structure of our Hello World project:

```
my_awesome_project/
├── src/
│   └── main.neva
└── neva.yaml
```

This structure introduces two fundamental concepts in Nevalang: modules and packages.

#### Modules

A module is a set of packages with a manifest file (`neva.yaml`). When we created our project with `neva new`, it generated a basic module with the following manifest file:

```yaml
neva: 0.41.0
```

This defines the Nevalang version for our project. As your project grows, you can include dependencies on third-party modules here.

#### Packages

A package is a directory with `.neva` files. In our Hello World example, the `src` package is our _main_ package, used as the compilation entry point with `neva run my_awesome_project/src` or `neva build my_awesome_project/src`. The main package must include a `Main` component, which serves as the program's entry point. Here's our Hello World program:

```neva
import {
    fmt
}

def Main(start any) (stop any) {
   println fmt.Println<string>
   ---
   :start -> 'Hello, World!' -> println
   [println:res, println:err] -> :stop
}
```

- Importing the `fmt` package from the standard library
- Defining the `Main` component in the entry package
- Using `fmt.Println` from the imported package

Let's add a `utils` package with helper components:

```
my_awesome_project/
├── src/
│   ├── main.neva
│   └── utils/
│       └── utils.neva
└── neva.yaml
```

Let's add a string utility `Greet` that receives a `data` string, prefixes it with `"Hello, "` and sends to `res` output port. We'll use binary expression `('Hello, ' + :data)` to concatenate strings:

```neva
// src/utils/utils.neva
pub def Greet(data string) (res string) { // new component
	('Hello, ' + :data) -> :res
}

// src/main.neva
import {
	fmt
	@:src/utils // new import
}

def Main(start any) (stop any) {
	greet utils.Greet // new node
	println fmt.Println<string>
	---
	:start -> 'World' -> greet -> println
	[println:res, println:err] -> :stop // new connection
}
```

Notice how we can have multiple imports:

- `fmt` from the standard library for printing
- `@:src/utils` from our local module (`@` is module name, `:` separates module/package)

This modular structure keeps your code organized and reusable as your projects grow.

### Imports and Visibility

In `utils`, we used `pub` keyword:

```neva
// src/utils/utils.neva
pub def Greet(data string) (res string) {
    ('Hello, ' + :data) -> :res
}
```

The `pub` keyword makes `Greet` public for imports. Without `pub`, `Greet` is private, causing compilation failure. This system encapsulates package details while defining the public API.

Let's show how components in the same package are used. Updated project structure:

```
my_awesome_project/
├── src/
│   ├── main.neva
│   ├── exclaim.neva
│   └── utils/
│       └── utils.neva
└── neva.yaml
```

Add a component in `exclaim.neva` to add exclamation marks to strings:

```neva
def AddExclamation(data string) (res string) {
    (:data + '!!!') -> :res
}
```

We can use `Greet` (import needed) and `AddExclamation` (no import needed) in our `src/main.neva`:

```neva
import {
    fmt
    @:src/utils
}

def Main(start any) (stop any) {
    greet utils.Greet
    exclaim AddExclamation  // same package, no import needed
    println fmt.Println<string>
    ---
    :start -> 'World' -> greet -> exclaim -> println
    [println:res, println:err] -> :stop
}
```

Output:

```
Hello, World!!!
```

## Dataflow

### Chained Connections

Nodes send and receive messages through ports. Each port is referenced with a `:` prefix followed by its name:

```neva
def Main(start any) (stop any) {
    :start -> :stop
}
```

We refer to input ports as "inports" and output ports as "outports". In this example, we connect the `start` inport with the `stop` outport. This single inport/outport pattern is also seen in `utils.Greet`:

```neva
// src/utils/utils.neva

pub def Greet(data string) (res string) {
    ('Hello, ' + :data) -> :res
}
```

This allowed us to chain nodes together:

```neva
:start -> 'World' -> greet -> println
```

When chaining nodes, we actually reference their ports implicitly. The chain could be written more verbosely as:

```neva
:start -> 'World' -> greet:data
greet:res -> println:data
```

Both versions are equivalent, but the chained syntax is preferred for readability.

### Multiple Ports

Let's look at components with multiple ports. A component can have any number of inports and outports. Here's another component we can add to `src/utils/utils.neva`:

```neva
pub def Concat(prefix string, suffix string) (res string) {
    (:prefix + :suffix) -> :res
}
```

Components must use all their ports within their network. For example, if we remove `:suffix`, the program won't compile:

```neva
def Concat(prefix string, suffix string) (res string) {
    :prefix -> :res // ERROR: suffix inport is not used
}
```

When using nodes with multiple inports, we can't use chain syntax because compiler won't know which port to use. Instead, we must specify ports explicitly:

```neva
import {
    fmt
    @:src/utils
}

def Main(start any) (stop any) {
    concat utils.Concat
    println fmt.Println<string>
    ---
    :start -> 'Hello, ' -> concat:prefix
    'World' -> concat:suffix
    concat -> println
    [println:res, println:err] -> :stop
}
```

Notice that we can omit `concat:res ->` and write just `concat ->` since `Concat` has one outport.

Let's add a `debug` outport to `Concat`:

```neva
pub def Concat(prefix string, suffix string) (res string, debug string) {
    (:prefix + :suffix) -> :res
    'Debug: concatenating strings' -> :debug
}
```

Unlike self outports, we can ignore node outports we don't need (like `concat:debug`), but we must now specify `concat:res` explicitly since `concat` has multiple outports:

```neva
import {
    fmt
    @:src/utils
}

def Main(start any) (stop any) {
    concat utils.Concat
    println fmt.Println<string>
    ---
    :start -> 'Hello, ' -> concat:prefix
    'World' -> concat:suffix
    concat:res -> println
    [println:res, println:err] -> :stop // concat:debug is not used
}
```

### Fan-In/Fan-Out

Sometimes we need to handle multiple senders or receivers. While we've primarily used one-to-one connections (pipelines), Nevalang also supports many-to-one (fan-in) and one-to-many (fan-out) connections.

#### Fan-In

Fan-in allows multiple senders to connect to a single receiver using square brackets on the sender side. The receiver processes messages in FIFO (first in, first out) order, based on when senders emit their messages.

Let's explore this using `strconv.Atoi` from the standard library, which converts strings to integer numbers:

```neva
// strconv package
pub def Atoi(data string) (res int, err error)
```

Note that it has an `err` outport of type `error`. While we can usually ignore node outports as long as we use at least one, the `err` port is special - we must always handle potential errors. You may have already seen the fan-in pattern with `Println` earlier, since it also may return an error. But let's take a look into another example.

Let's try converting `'42'` to `42` and print both the result and any potential errors:

```neva
import {
    fmt
    strconv
}

def Main(start any) (stop any) {
    parse strconv.Atoi
    println fmt.Println<any>
    ---
    :start -> '42' -> parse
    [parse:res, parse:err] -> println
    [println:res, println:err] -> :stop // fan-in
}
```

The fan-in connection `[parse:res, parse:err] -> println` connects both outports to the `println` receiver. Running this produces:

```
42
```

The output is consistent because `'42'` is a valid integer string. In this case, only `parse:res` sends a message while `parse:err` remains silent. With error ports, only one will ever fire - either the success result or the error.

If we try an invalid number:

```neva
:start -> 'forty two' -> parse
[parse:res, parse:err] -> println
```

We'll see:

```
parsing "forty two": invalid syntax
```

Now only the `parse:err` port fires, demonstrating the exclusive nature of success and error outputs.

#### Fan-Out

Fan-out allows a single sender to connect with multiple receivers using square brackets on the receiver side. Each receiver gets an identical message. The sender blocks until all receivers process the message, meaning the connection speed is limited by the slowest receiver.

Let's add a component to `src/utils/utils.neva` that receives two strings, parses them as integers, and returns their sum as a result if successful, or an error otherwise:

```neva
import {
    strconv
}

// ...existing code...

pub def AddIntStrings(left string, right string) (res int, err error) {
    parse_left strconv.Atoi
    parse_right strconv.Atoi
    ---
    :left -> parse_left
    :right -> parse_right
    [parse_left:err, parse_right:err] -> :err // fan-in with error propagation
    (parse_left:res + parse_right:res) -> :res
}
```

Key points:

1. We create two instances of `strconv.Atoi` to process both connections - `parse_left` for `:left` and `parse_right` for `:right`
2. We use fan-in to connect both error outputs to our `:err` port for error propagation

Now let's update `src/main.neva` to add `'21'` to itself using our new `utils.AddIntStrings`. We'll need to send `'21'` to both input ports simultaneously using fan-out:

```neva
import {
    fmt
    @:src/utils
}

def Main(start any) (stop any) {
    add utils.AddIntStrings
    println fmt.Println<any>
    ---
    :start -> '21' -> [add:left, add:right] // chain + fan-out
    [add:res, add:err] -> println //fan-in
    [println:res, println:err] -> :stop // fan-in
}
```

Note that we can use both fan-out (`'21' -> [...]`) and fan-in (`[add:res, add:err] -> ...`) in the same network. Running this program outputs:

```
42
```

This works because `'21'` is a valid integer string and `21 + 21` equals `42`. If we try an invalid input:

```neva
:start -> 'twenty one' -> [add:left, add:right]
```

We get:

```
parsing "twenty one": invalid syntax
```

The error from `strconv.Atoi` propagates through `utils.AddIntStrings` up to `Main`, demonstrating proper error handling.

### Binary Operators

We've already seen binary expressions e.g. in `utils.Greet`:

```neva
// src/utils/utils.neva
pub def Greet(data string) (res string) {
	('Hello, ' + :data) -> :res
}
```

A binary expression consists of a left operand, operator, and right operand. In this case, `'Hello, '` is the left operand and `:data` is the right operand. When both operands are ready, the operator transforms the data and sends the result forward.

Both operands must share the same type, and the operator must support that type. For example, string concatenation works (`'Hello, ' + 'World'`), but adding an integer to a string (`21 + '21'`) will fail compilation. Nevalang is strongly typed with no implicit conversions.

Operands can be any senders e.g. ports, constants, even other binary expressions. Let's add one more utility component to our `src/utils/utils.neva`:

```neva
pub def TriangleArea(b int, h int) (res int) {
    ((:b * :h) / 2) -> :res
}
```

Here, `(:b * :h)` is a binary expression used as the left operand of another binary expression. The calculation proceeds once both `:b` and `:h` are ready. We can test it by changing content in `src/main.neva`

```neva
import {
    fmt
    @:src/utils
}

def Main(start any) (stop any) {
    area utils.TriangleArea
    println fmt.Println<any>
    ---
    :start -> [
        10 -> area:b,
        20 -> area:h
    ]
    area -> println
    [println:res, println:err] -> :stop
}
```

Outputs:

```neva
100
```

Nevalang supports these binary operators:

```neva
// arithmetic
(5 + 3) -> println // addition: 8
(5 - 3) -> println // subtraction: 2
(5 * 3) -> println // multiplication: 15
(6 / 2) -> println // division: 3
(7 % 3) -> println // modulo: 1
(2 ** 3) -> println // power: 8

// comparison
(5 == 5) -> println // equal: true
(5 != 3) -> println // not equal: true
(5 > 3) -> println // greater than: true
(5 < 8) -> println // less than: true
(5 >= 5) -> println // greater or equal: true
(5 <= 8) -> println // less or equal: true

// logic
(true && true) -> println // AND: true
(true || false) -> println // OR: true

// bitwise
(5 & 3) -> println // AND: 1
(5 | 3) -> println // OR: 7
(5 ^ 3) -> println // XOR: 6
```

### Ternary Operator

Ternary operator allows to select between two sources based on a condition, using the syntax `(if ? then : else) -> receiver`. Operator waits for all operands, selects the message and sends it downstream. Let's add one more component to `src/utils/utils.neva`:

```neva
pub def FormatBool(data bool) (res string) {
    (:data ? 'true' : 'false') -> :res
}
```

All three operands can be any valid senders (ports, literals, constants, expressions, etc.), as long as "if" sends a `bool` and "then/else" are compatible with the receiver. Let's update our `src/main.neva` and use our new utility components to see how a more complex ternary operator looks:

```neva
import {
    fmt
    @:src/utils
}

def Main(start any) (stop any) {
    println fmt.Println
    area utils.TriangleArea
    format utils.FormatBool
    ---
    :start -> [
        20 -> area:b,
        10 -> area:h
    ]
    (area > 50) -> format
    ((format == 'true') ? 'Big' : 'Small') -> println
    [println:res, println:err] -> :stop
}
```

Outputs:

```
Big
```

This example calculates a triangle's area (base=20, height=10), checks if it's larger than 50, and prints either "Big" or "Small" accordingly. While contrived, it demonstrates how the ternary operator can be used in more complex scenarios.

### Switch

A selector chooses which value to send to a fixed destination. A
[`Switch` node](./book/networks.md#switch) chooses the destination. It compares
its input against the case values once they all arrive, sends it through the
first matching slot, and uses `:else` when no case matches.

This program reads a name. It sends `Alice` through the uppercase branch,
`Bob` through the lowercase branch, and any other name to `runtime.Panic`.

```neva
import {
	fmt
	runtime
	strings
}

def Main(start any) (stop any) {
	read fmt.Scanln
	switch Switch<string>
	upper strings.ToUpper
	lower strings.ToLower
	println fmt.Println<string>
	panic runtime.Panic
	---
	:start -> [
		read:sig,
		'Alice' -> switch:case[0],
		'Bob' -> switch:case[1],
	]
	read:res -> switch:data
	switch:case[0] -> upper
	switch:case[1] -> lower
	[
		upper,
		lower,
	] -> println
	println:res -> :stop
	[
		read:err,
		switch:else,
		println:err,
	] -> panic
}
```

Each numbered input supplies a pattern for the output with the same number.
The fan-in before `println` joins the two successful routes. To send one case
to several destinations, put a fan-out on that case's output. To send multiple
case values to the same destination, give each value its own slot and join
those outputs with a fan-in.

For boolean routing, use `If` or `Switch<bool>` with `true` on a case input
and the false route on `:else`. For several independent conditions, use a
`Switch<bool>` with `true` on `:data` and one condition per numbered case
input. The first matching slot gives those conditions their priority.

A `Switch` can leave `:else` unwired. In that case unmatched messages are
discarded. Wire it whenever the program needs a fallback.
