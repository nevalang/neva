package parser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nevalang/neva/pkg/core"
)

// TestParser_SyntaxErrors pins the user-facing text and position of the most
// common syntax mistakes. The text follows docs/developer/compiler-errors.md:
// no ANTLR vocabulary, and a help line wherever the fix is certain.
//
//nolint:maintidx // a table of cases: its size is the point.
func TestParser_SyntaxErrors(t *testing.T) {
	const (
		dashesNote = "`---` separates the nodes of a component from its connections, " +
			"so it must follow at least one node."
		arrowNote    = "A connection is written `sender -> receiver`."
		declNote     = "A file contains only `import`, `type`, `interface`, `const` and `def` declarations."
		receiverNote = "A connection is written `sender -> receiver`, " +
			"and the receiver starts on the line of the arrow."
		receiverHelp = "write a receiver after the arrow: `-> :stop` or `-> node:port`"
	)

	tests := []struct {
		name    string
		source  string
		message string
		note    string
		help    []string
		pos     core.Position
	}{
		{
			name:    "stray separator after connections",
			source:  "def Main(start any) (stop any) {\n\t:start -> :stop\n\t---\n}\n",
			pos:     core.Position{Line: 3, Column: 1},
			message: "unexpected `---`",
			note:    dashesNote,
			help: []string{
				"remove `---` if the component has no nodes",
				"declare the nodes above `---`: `name Component`",
			},
		},
		{
			name:    "stray separator before connections",
			source:  "def Main(start any) (stop any) {\n\t---\n\t:start -> :stop\n}\n",
			pos:     core.Position{Line: 2, Column: 1},
			message: "unexpected `---`",
			note:    dashesNote,
			help: []string{
				"remove `---` if the component has no nodes",
				"declare the nodes above `---`: `name Component`",
			},
		},
		{
			name:    "missing separator before connections",
			source:  "def Main(start any) (stop any) {\n\tp Pass<any>\n\t:start -> p -> :stop\n}\n",
			pos:     core.Position{Line: 3, Column: 1},
			message: "missing `---` after the nodes",
			note:    "A component lists its nodes first, then `---`, then its connections.",
			help:    []string{"add `---` on its own line after the last node"},
		},
		{
			name:    "nodes without separator and connections",
			source:  "def Main(start any) (stop any) {\n\ta A\n}\n",
			pos:     core.Position{Line: 2, Column: 4},
			message: "missing `---` after the nodes",
			note:    "A component lists its nodes first, then `---`, then its connections.",
			help:    []string{"add `---` on its own line after the last node"},
		},
		{
			name:    "missing closing brace",
			source:  "def Main(start any) (stop any) {\n\t:start -> :stop\n",
			pos:     core.Position{Line: 3, Column: 0},
			message: "missing `}` before the end of file",
			note:    "Every `{` needs a matching `}`, and the one on line 1 is still open.",
			help:    []string{"add `}` to close it"},
		},
		{
			name:    "missing closing brace of a struct type",
			source:  "type T struct {\n\ta int\n",
			pos:     core.Position{Line: 3, Column: 0},
			message: "missing `}` before the end of file",
			note:    "Every `{` needs a matching `}`, and the one on line 1 is still open.",
			help:    []string{"add `}` to close it"},
		},
		{
			name:    "missing closing brace of an import block",
			source:  "import {\n\tfmt\n",
			pos:     core.Position{Line: 3, Column: 0},
			message: "missing `}` before the end of file",
			note:    "Every `{` needs a matching `}`, and the one on line 1 is still open.",
			help:    []string{"add `}` to close it"},
		},
		{
			name:    "missing closing parenthesis",
			source:  "def Main(start any, stop any {\n\t:start -> :stop\n}\n",
			pos:     core.Position{Line: 1, Column: 29},
			message: "unexpected `{` in the port list, expected `,` or `)`",
			note:    "Ports are separated by `,` and the list is closed with `)`.",
			help:    []string{"close the port list with `)` before `{`"},
		},
		{
			name:    "extra closing brace",
			source:  "def Main(start any) (stop any) {\n\t:start -> :stop\n}\n}\n",
			pos:     core.Position{Line: 4, Column: 0},
			message: "unexpected `}`, there is nothing to close",
			note:    "Every closing bracket must match an opening one.",
			help:    []string{"remove `}`"},
		},
		{
			name:    "missing arrow",
			source:  "def Main(start any) (stop any) {\n\t:start :stop\n}\n",
			pos:     core.Position{Line: 2, Column: 8},
			message: "connection is missing `->`",
			note:    arrowNote,
			help:    []string{"write `->` between the sender and the receiver"},
		},
		{
			name:    "fat arrow",
			source:  "def Main(start any) (stop any) {\n\t:start => :stop\n}\n",
			pos:     core.Position{Line: 2, Column: 8},
			message: "unexpected `=` in a connection, expected `->`",
			note:    arrowNote,
			help:    []string{"write `->` between the sender and the receiver"},
		},
		{
			name:    "arrow without receiver",
			source:  "def Main(start any) (stop any) {\n\t:start ->\n}\n",
			pos:     core.Position{Line: 2, Column: 10},
			message: "connection has no receiver after `->`",
			note:    receiverNote,
			help:    []string{receiverHelp},
		},
		{
			name:    "arrow without receiver at the end of file",
			source:  "def Main(start any) (stop any) {\n\ta A\n\t---\n\t:start ->",
			pos:     core.Position{Line: 4, Column: 10},
			message: "connection has no receiver after `->`",
			note:    receiverNote,
			help:    []string{receiverHelp},
		},
		{
			name:    "comma in import block",
			source:  "import { fmt, runtime }\n",
			pos:     core.Position{Line: 1, Column: 12},
			message: "unexpected `,` in the import block",
			note:    "Imports are separated by new lines, not by commas.",
			help:    []string{"put each import on its own line"},
		},
		{
			name:    "import without braces",
			source:  "import fmt\n",
			pos:     core.Position{Line: 1, Column: 7},
			message: "unexpected `fmt` after `import`, expected `{`",
			note:    "Imports are written as a block, one import per line.",
			help:    []string{"wrap the imports in braces: `import { fmt }`"},
		},
		{
			name:    "unterminated string in a constant",
			source:  "const s string = 'abc\n",
			pos:     core.Position{Line: 1, Column: 17},
			message: "string literal is not closed",
			note:    "A string literal is written between single quotes: `'text'`.",
			help:    []string{"add the closing `'`"},
		},
		{
			name:    "unterminated string in a connection",
			source:  "def Main(start any) (stop any) {\n\t'abc -> :stop\n}\n",
			pos:     core.Position{Line: 2, Column: 1},
			message: "string literal is not closed",
			note:    "A string literal is written between single quotes: `'text'`.",
			help:    []string{"add the closing `'`"},
		},
		{
			name:    "double quoted string",
			source:  "const s string = \"abc\"\n",
			pos:     core.Position{Line: 1, Column: 17},
			message: "unexpected character `\"`",
			note:    "Neva strings are written between single quotes.",
			help:    []string{"use single quotes: `'text'`"},
		},
		{
			name:    "semicolon",
			source:  "def Main(start any) (stop any) {\n\t:start -> :stop;\n}\n",
			pos:     core.Position{Line: 2, Column: 16},
			message: "unexpected character `;`",
			note:    "Neva has no statement terminators: a statement ends at the end of its line.",
			help:    []string{"remove `;`"},
		},
		{
			name:    "func instead of def",
			source:  "func Main(start any) (stop any) {\n\t:start -> :stop\n}\n",
			pos:     core.Position{Line: 1, Column: 0},
			message: "unexpected `func`, Neva has no such declaration",
			note:    declNote,
			help:    []string{"declare a component with `def`: `def Main(start any) (stop any) { ... }`"},
		},
		{
			name:    "component instead of def",
			source:  "component Main(start any) (stop any) {\n}\n",
			pos:     core.Position{Line: 1, Column: 0},
			message: "unexpected `component`, Neva has no such declaration",
			note:    declNote,
			help:    []string{"declare a component with `def`: `def Main(start any) (stop any) { ... }`"},
		},
		{
			name:    "let instead of const",
			source:  "let x int = 1\n",
			pos:     core.Position{Line: 1, Column: 0},
			message: "unexpected `let`, Neva has no such declaration",
			note:    declNote,
			help:    []string{"declare a constant with `const`: `const name type = value`"},
		},
		{
			name:    "unknown top-level word",
			source:  "hello\n",
			pos:     core.Position{Line: 1, Column: 0},
			message: "unexpected `hello`, expected a declaration",
			note:    declNote,
		},
		{
			name:    "missing component name",
			source:  "def (start any) (stop any) {\n}\n",
			pos:     core.Position{Line: 1, Column: 4},
			message: "missing name after `def`",
			note:    "Every declaration has a name.",
			help:    []string{"write the name right after `def`: `def Main(start any) (stop any)`"},
		},
		{
			name:    "missing type name",
			source:  "type\n",
			pos:     core.Position{Line: 1, Column: 4},
			message: "missing name after `type`",
			note:    "Every declaration has a name.",
			help:    []string{"write the name right after `type`: `type Id int`"},
		},
		{
			name:    "component without port lists",
			source:  "def Main {\n}\n",
			pos:     core.Position{Line: 1, Column: 9},
			message: "missing port list before `{`",
			note:    "A component declares inports and outports: `def Name(inports) (outports) { ... }`.",
			help:    []string{"add the port list, `()` if there are none: `def Main(start any) (stop any) {`"},
		},
		{
			name:    "component without outports",
			source:  "def Main(start any) {\n}\n",
			pos:     core.Position{Line: 1, Column: 20},
			message: "missing port list before `{`",
			note:    "A component declares inports and outports: `def Name(inports) (outports) { ... }`.",
			help:    []string{"add the port list, `()` if there are none: `def Main(start any) (stop any) {`"},
		},
		{
			name:    "constant without equals sign",
			source:  "const x int 5\n",
			pos:     core.Position{Line: 1, Column: 12},
			message: "constant is missing `=`",
			note:    "A constant is declared as `const name type = value`.",
			help:    []string{"write `=` before the value"},
		},
		{
			name:    "constant without type",
			source:  "const x = 5\n",
			pos:     core.Position{Line: 1, Column: 8},
			message: "unexpected `=`, expected a type",
		},
		{
			name:    "modifier without declaration",
			source:  "pub x\n",
			pos:     core.Position{Line: 1, Column: 4},
			message: "unexpected `x`, expected a declaration",
			note:    declNote,
		},
		{
			name:    "two nodes on one line",
			source:  "def Main(start any) (stop any) {\n\ta A b B\n\t---\n\t:start -> :stop\n}\n",
			pos:     core.Position{Line: 2, Column: 5},
			message: "line 2 declares more than one node",
			note:    "Each node is declared on its own line.",
			help:    []string{"move this node to a new line"},
		},
		{
			name:    "port index out of range",
			source:  "def Main() () {\n\ta[300] -> b[0]\n}\n",
			pos:     core.Position{Line: 2, Column: 1},
			message: "port index `300` is out of range",
			note:    "Array port indexes are integers from 0 to 254.",
		},
		{
			name:    "integer out of range",
			source:  "const x int = 99999999999999999999\n",
			pos:     core.Position{Line: 1, Column: 14},
			message: "integer `99999999999999999999` is out of range",
			note:    "An `int` is a 64-bit signed integer.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := New().ParseFiles(
				location.ModRef,
				location.Package,
				map[string][]byte{location.Filename: []byte(test.source)},
			)

			require.NotNil(t, err)
			require.Equal(t, test.message, err.Message)
			require.Equal(t, test.note, err.Note)
			require.Equal(t, test.help, err.Help)
			require.NotNil(t, err.Meta)
			require.Equal(t, test.pos, err.Meta.Start)
			require.Equal(t, location, err.Meta.Location)
		})
	}
}

// TestParser_SyntaxErrorsFollowPolicy checks the shape rules from
// docs/developer/compiler-errors.md on every syntax error above: no ANTLR
// vocabulary, a lowercase headline without a final period, a capitalized note
// that ends with a period, and imperative lowercase help.
func TestParser_SyntaxErrorsFollowPolicy(t *testing.T) {
	sources := []string{
		"def Main(start any) (stop any) {\n\t:start -> :stop\n\t---\n}\n",
		"def Main(start any) (stop any) {\n\tp Pass<any>\n\t:start -> p -> :stop\n}\n",
		"def Main(start any, stop any {\n}\n",
		"def Main(start any) (stop any) {\n\t:start :stop\n}\n",
		"import { fmt, runtime }\n",
		"const s string = 'abc\n",
		"func Main() () {\n}\n",
		"def Main {\n}\n",
		"type T struct {\n\ta int\n",
		"def Main(a any) (b any) {\n\t:a -> { x: 1 } -> :b\n}\n",
		"def Main(a any) (b any) {\n\t:a -> [:b\n}\n",
		"def Main(a any) (b any) {\n\ta A<int\n\t---\n}\n",
		"const x int = [1,\n",
	}
	forbidden := []string{
		"mismatched", "extraneous", "expecting", "no viable", "token recognition", "IDENTIFIER", "NEWLINE", "<EOF>",
	}

	for _, source := range sources {
		_, err := New().ParseFiles(
			location.ModRef,
			location.Package,
			map[string][]byte{location.Filename: []byte(source)},
		)
		require.NotNil(t, err, source)

		for _, word := range forbidden {
			require.NotContains(t, err.Message, word, source)
		}
		require.NotEmpty(t, err.Message, source)
		require.Equal(t, strings.ToLower(err.Message[:1]), err.Message[:1], source)
		require.False(t, strings.HasSuffix(err.Message, "."), source)
		if err.Note != "" {
			require.Equal(t, strings.ToUpper(err.Note[:1]), err.Note[:1], source)
			require.True(t, strings.HasSuffix(err.Note, "."), source)
		}
		for _, help := range err.Help {
			require.Equal(t, strings.ToLower(help[:1]), help[:1], source)
		}
	}
}
