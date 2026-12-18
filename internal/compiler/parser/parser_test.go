package parser

import (
	"os"
	"strings"
	"testing"

	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

var location = core.Location{
	ModRef: core.ModuleRef{
		Path:    "test",
		Version: "1",
	},
	Package:  "test",
	Filename: "test",
}

func TestParser_ParseFile_StructSelectorsWithLonelyChain(t *testing.T) {
	text := []byte(`
		def C1() () {
			userSender -> .pet.name -> println -> :stop
		}`,
	)
	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	net := got.Entities["C1"].Component[0].Net
	require.Equal(t, 1, len(net))

	conn := net[0]
	require.Equal(t, "userSender", conn.Senders[0].PortAddr.Node)
	require.Equal(t, "", conn.Senders[0].PortAddr.Port)

	chain := conn.Receivers[0].ChainedConnection
	require.Equal(t, "pet", chain.Senders[0].StructSelector[0])
	require.Equal(t, "name", chain.Senders[0].StructSelector[1])

	secondChain := chain.Receivers[0].ChainedConnection
	require.Equal(t, "println", secondChain.Senders[0].PortAddr.Node)
	require.Equal(t, "", secondChain.Senders[0].PortAddr.Port)

	chainEnd := secondChain.Receivers[0].PortAddr
	require.Equal(t, "stop", chainEnd.Port)
}

func TestParser_ParseFile_SingleSenderMultipleExpressionRejected(t *testing.T) {
	text := []byte(`
		def C1() () {
			[foo] -> bar
		}`,
	)

	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)

	require.Empty(t, got.Entities)
	require.NotNil(t, err)
	require.Contains(t, err.Message, "list of senders has only one sender")
}

// List, dict and struct literals have no type of their own, so they must not reach
// the analyzer as senders; the diagnostic points users to constant references.
func TestParser_ParseFile_ComplexLiteralSendersRejected(t *testing.T) {
	tests := []struct {
		name string
		conn string
		text string
	}{
		{name: "dict or struct", conn: ":start -> { a: 1 } -> foo", text: "{a:1}"},
		{name: "empty struct", conn: ":start -> {} -> foo", text: "{}"},
		{name: "empty list", conn: ":start -> [] -> foo", text: "[]"},
		{name: "list inside fan-in", conn: "[[1], [2, 3]] -> foo", text: "[1]"},
		{name: "standalone", conn: "{ name: 'Bob' } -> foo", text: "{name:'Bob'}"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			text := []byte("def C1() () {\n\t" + test.conn + "\n}")

			p := New()
			_, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)

			require.NotNil(t, err)
			require.Equal(t, "list, dict and struct literals can't be used as senders", err.Message)
			require.Equal(t, []string{
				"declare it: `const name type = <literal>`",
				"send it by name: `$name -> ...`",
			}, err.Help)
			require.NotNil(t, err.Meta)
			require.Equal(t, test.text, err.Meta.Text)
		})
	}
}

func TestParser_ParseFile_PortlessArrPortAddr(t *testing.T) {
	text := []byte(`
		def C1() () {
			foo[0] -> bar[1]
		}
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.Equal(t, true, err == nil)

	net := got.Entities["C1"].Component[0].Net
	conn := net[0]

	// foo[0]->
	require.Equal(t, "foo", conn.Senders[0].PortAddr.Node)
	require.Equal(t, "", conn.Senders[0].PortAddr.Port)
	require.Equal(t, new(uint8(0)), conn.Senders[0].PortAddr.Idx)

	// ->bar[1]
	require.Equal(t, "bar", conn.Receivers[0].PortAddr.Node)
	require.Equal(t, "", conn.Receivers[0].PortAddr.Port)
	require.Equal(t, new(uint8(1)), conn.Receivers[0].PortAddr.Idx)
}

func TestParser_ParseFile_RejectsMultipleImportStatements(t *testing.T) {
	p := New()

	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(`
		import {
			fmt
		}

		import {
			streams
		}
	`))

	require.NotNil(t, err)
	require.Equal(t, "file has more than one `import` block", err.Message)
	require.Equal(t, []string{"move these imports into the first `import` block"}, err.Help)
}

func TestParser_ParseFile_AllowsCompactImportBlock(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		valid bool
	}{
		{
			name:  "single import is accepted",
			text:  "import { fmt }",
			valid: true,
		},
		{
			name: "one import per line is accepted",
			text: `import {
				fmt
				runtime
			}`,
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New()

			_, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(tt.text))

			if tt.valid {
				require.Nil(t, err)
				return
			}

			require.Error(t, err)
		})
	}
}

func TestParser_ParseFile_RejectsCommaSeparatedImports(t *testing.T) {
	p := New()

	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(`
		import { fmt, runtime }
	`))

	require.NotNil(t, err)
}

func TestParser_ParseFile_RejectsImportsWithoutNewlineSeparator(t *testing.T) {
	p := New()

	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(`
		import { first second third }
	`))

	require.NotNil(t, err)
}

func TestParser_ParseFile_RejectsCommaSeparatedNodes(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{
			name: "component body",
			text: `
				def C1() () {
					first First, second Second
					---
					first -> second
				}
			`,
		},
		{
			name: "dependency injection",
			text: `
				def C1() () {
					parent Parent{first First, second Second}
					---
				}
			`,
		},
		{
			name: "without separator",
			text: `
				def C1() () {
					first First second Second
					---
					first -> second
				}
			`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New()

			_, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(tt.text))

			require.NotNil(t, err)
		})
	}
}

func TestParser_ParseFile_ArrayBypassIdx(t *testing.T) {
	text := []byte(`
		def C1() () {
			foo[*] -> bar[*]
		}
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	net := got.Entities["C1"].Component[0].Net
	conn := net[0]

	require.Equal(t, arrayBypassIdxPointer(), conn.Senders[0].PortAddr.Idx)
	require.Equal(t, arrayBypassIdxPointer(), conn.Receivers[0].PortAddr.Idx)
}

func TestParser_ParseFile_ReservedArrayBypassIdx(t *testing.T) {
	text := []byte(`
		def C1() () {
			foo[255] -> bar[0]
		}
	`)

	p := New()

	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.NotNil(t, err)
	require.Equal(t, "port index `255` is reserved", err.Message)
	require.Contains(t, err.Note, "range from 0 to 254")
}

func TestParser_ParseFile_LonelyPorts(t *testing.T) {
	text := []byte(`
		def C1() () {
			:port -> lonely
			lonely -> :port
		}
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	// 1) :port -> lonely
	// 2) lonely -> :port
	net := got.Entities["C1"].Component[0].Net
	require.Equal(t, 2, len(net))

	// 1) :port -> lonely
	receiverPortAddr := net[0].Receivers[0].PortAddr
	require.Equal(t, "lonely", receiverPortAddr.Node)
	require.Equal(t, "", receiverPortAddr.Port)

	// 2) lonely -> :port
	senderPortAddr := net[1].Senders[0].PortAddr
	require.Equal(t, "lonely", senderPortAddr.Node)
	require.Equal(t, "", senderPortAddr.Port)
}

func TestParser_ParseFile_PortOrder(t *testing.T) {
	text := []byte(`
		def Range(from int, to int) (res int, err error) {}
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	io := got.Entities["Range"].Component[0].IO
	require.Equal(t, 0, io.In["from"].Order)
	require.Equal(t, 1, io.In["to"].Order)
	require.Equal(t, 0, io.Out["res"].Order)
	require.Equal(t, 1, io.Out["err"].Order)
}

func TestParser_ParseFile_ChainedConnections(t *testing.T) {
	text := []byte(`
		def C1() () { :foo -> n1:p1 -> :bar }
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	net := got.Entities["C1"].Component[0].Net
	require.Equal(t, 1, len(net))
	conn := net[0]

	sender := conn.Senders[0].PortAddr
	require.Equal(t, "in", sender.Node)
	require.Equal(t, "foo", sender.Port)

	chain := conn.Receivers[0].ChainedConnection
	chainSender := chain.Senders[0].PortAddr
	require.Equal(t, "n1", chainSender.Node)
	require.Equal(t, "p1", chainSender.Port)

	chainReceiver := chain.Receivers[0].PortAddr
	require.Equal(t, "out", chainReceiver.Node)
	require.Equal(t, "bar", chainReceiver.Port)

	require.Greater(t, chain.Meta.Start.Line, 0)
	require.Greater(t, chain.Meta.Stop.Line, 0)
}

func TestParser_ParseFile_ChainedConnectionsWithConstants(t *testing.T) {
	tests := []struct {
		check func(t *testing.T, net []src.Connection)
		name  string
		text  string
	}{
		{
			name: "const ref in chain",
			text: `
				const greeting string = 'hello'
				def C1() () {
					:start -> $greeting -> :stop
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				require.Equal(t, "in", conn.Senders[0].PortAddr.Node)
				require.Equal(t, "start", conn.Senders[0].PortAddr.Port)

				chain := conn.Receivers[0].ChainedConnection
				require.NotNil(t, chain.Senders[0].Const)
				require.Equal(t, "greeting", chain.Senders[0].Const.Value.Ref.Name)
				require.Equal(t, "out", chain.Receivers[0].PortAddr.Node)
				require.Equal(t, "stop", chain.Receivers[0].PortAddr.Port)
			},
		},
		{
			name: "message literal in chain",
			text: `
				def C1() () {
					:start -> 'hello' -> :stop
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				require.Equal(t, "in", conn.Senders[0].PortAddr.Node)
				require.Equal(t, "start", conn.Senders[0].PortAddr.Port)

				chain := conn.Receivers[0].ChainedConnection
				require.NotNil(t, chain.Senders[0].Const)
				require.Equal(t, "hello", *chain.Senders[0].Const.Value.Message.Str)
				require.Equal(t, "out", chain.Receivers[0].PortAddr.Node)
				require.Equal(t, "stop", chain.Receivers[0].PortAddr.Port)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New()

			got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(tt.text))
			require.Nil(t, err)

			net := got.Entities["C1"].Component[0].Net
			tt.check(t, net)
		})
	}
}

func TestParser_ParseFile_Comments(t *testing.T) {
	text := []byte(`
	// comment
	`)

	p := New()

	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)
}

func TestParser_ParseFile_EntityComments(t *testing.T) {
	text := []byte(`
		// Processes payload.
		// Stable behavior.
		//
		// @inport start Trigger signal.
		// @inport data Input payload.
		//
		// @outport res Processed result.
		// @outport err Processing error.
		//
		// @example :start -> process:start
		// @example 'hello' -> process:data
		// @custom owned-by-ai-cli
		def Process(start any, data string) (res string, err error)
	`)

	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.Nil(t, err)

	entity := got.Entities["Process"]
	require.NotNil(t, entity.Comments)
	require.Equal(t, []string{"Processes payload.\nStable behavior."}, entity.Comments.TextBlocks)
	require.Equal(t, []string{"start Trigger signal.", "data Input payload."}, portTagTexts(entity.Comments.Inports))
	require.Equal(t, []string{"res Processed result.", "err Processing error."}, portTagTexts(entity.Comments.Outports))
	require.Equal(t, []string{":start -> process:start", "'hello' -> process:data"}, entity.Comments.Examples)
	require.Len(t, entity.Comments.Tags, 1)
	require.Equal(t, "custom", entity.Comments.Tags[0].Name)
	require.Equal(t, "owned-by-ai-cli", entity.Comments.Tags[0].Value)
}

func TestParser_ParseFile_EntityCommentsBlankLineNotAttached(t *testing.T) {
	text := []byte(`
		// Not attached due to blank line.

		def Process(start any) (stop any)
	`)

	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.Nil(t, err)
	require.Nil(t, got.Entities["Process"].Comments)
}

func TestParser_ParseFile_EntityCommentsKeepPortTagsAsWritten(t *testing.T) {
	text := []byte(`
// Transforms one message.
//
// @inport _ Receives the message to transform.
//   @inport missing does-not-exist
// @outport _ Sends the transformed message.
def Process(start any) (stop any)
`)

	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	comments := got.Entities["Process"].Comments
	require.Equal(t, []string{"_ Receives the message to transform.", "missing does-not-exist"}, portTagTexts(comments.Inports))
	require.Equal(t, []string{"_ Sends the transformed message."}, portTagTexts(comments.Outports))

	missing := comments.Inports[1].Meta
	require.Equal(t, "@inport missing does-not-exist", missing.Text)
	require.Equal(t, core.Position{Line: 5, Column: 5}, missing.Start)
	require.Equal(t, core.Position{Line: 5, Column: 35}, missing.Stop)
	require.Equal(t, location.Filename, missing.Location.Filename)
}

func TestParser_ParseFile_EntityCommentsPortTagWithoutName(t *testing.T) {
	text := []byte(`
// @inport
def Process(start any) (stop any)
`)

	p := New()
	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.NotNil(t, err)
	require.Equal(t, "`@inport` tag has no port name", err.Message)
	require.Equal(t, 2, err.Meta.Start.Line)
	require.Equal(t, 3, err.Meta.Start.Column)
}

func portTagTexts(tags []src.PortTag) []string {
	texts := make([]string, 0, len(tags))
	for i := range tags {
		texts = append(texts, strings.TrimSpace(tags[i].Port+" "+tags[i].Description))
	}
	return texts
}

func TestParser_ParseFile_Directives(t *testing.T) {
	text := []byte(`
		#extern(d1)
		def C1() ()

		#extern(d2)
		def C2() () {
			#bind(d3)
			n1 C1

			#bind(d4)
			n2 C1
			---
		}

		#autoports
		def C3() ()

		#extern(d5)
		#autoports
		def C4() ()
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	d1, ok := got.Entities["C1"].Component[0].Directives.Find(src.DirectiveKindExtern)
	require.True(t, ok)
	require.Equal(t, "d1", d1.Extern.Ref)

	c2 := got.Entities["C2"].Component

	d2, ok := c2[0].Directives.Find(src.DirectiveKindExtern)
	require.True(t, ok)
	require.Equal(t, "d2", d2.Extern.Ref)

	d3, ok := c2[0].Nodes["n1"].Directives.Find(src.DirectiveKindBind)
	require.True(t, ok)
	require.Equal(t, "d3", d3.Bind.ConstRef.Name)

	d4, ok := c2[0].Nodes["n2"].Directives.Find(src.DirectiveKindBind)
	require.True(t, ok)
	require.Equal(t, "d4", d4.Bind.ConstRef.Name)

	c3 := got.Entities["C3"].Component
	require.True(t, c3[0].Directives.Has(src.DirectiveKindAutoports))

	c4 := got.Entities["C4"].Component
	d5, ok := c4[0].Directives.Find(src.DirectiveKindExtern)
	require.Equal(t, true, ok)
	require.Equal(t, "d5", d5.Extern.Ref)
	require.True(t, c4[0].Directives.Has(src.DirectiveKindAutoports))
}

// TestParser_ParseFile_BindTypeDirective verifies nested type expressions and source metadata.
func TestParser_ParseFile_BindTypeDirective(t *testing.T) {
	text := []byte("#bind_type(list<T>)\ndef C<T>() ()\n\n" +
		"#bind_type(struct { value list<T> })\ndef D<T>() ()\n")

	got, err := New().parseFile(
		location.ModRef,
		location.Package,
		location.Filename,
		text,
	)
	require.Nil(t, err)

	directive, ok := got.Entities["C"].Component[0].Directives.Find(src.DirectiveKindBindType)
	require.True(t, ok)
	require.NotNil(t, directive.BindType)
	require.Equal(t, "list", directive.BindType.TypeExpr.Inst.Ref.Name)
	require.Len(t, directive.BindType.TypeExpr.Inst.Args, 1)
	require.Equal(t, "T", directive.BindType.TypeExpr.Inst.Args[0].Inst.Ref.Name)
	require.Equal(t, core.Position{Line: 1, Column: 0}, directive.Meta.Start)
	require.Equal(t, location, directive.Meta.Location)
	require.Equal(t, core.Position{Line: 1, Column: 11}, directive.BindType.TypeExpr.Meta.Start)

	structDirective, ok := got.Entities["D"].Component[0].Directives.Find(src.DirectiveKindBindType)
	require.True(t, ok)
	require.NotNil(t, structDirective.BindType.TypeExpr.Lit)
	field := structDirective.BindType.TypeExpr.Lit.Struct["value"]
	require.Equal(t, "list", field.Inst.Ref.Name)
	require.Equal(t, "T", field.Inst.Args[0].Inst.Ref.Name)
}

// TestParser_ParseFile_DirectiveDuplicatesArePreserved verifies source-order retention.
func TestParser_ParseFile_DirectiveDuplicatesArePreserved(t *testing.T) {
	text := []byte("#extern(first)\n#extern(second)\ndef C() ()\n")

	got, err := New().parseFile(
		location.ModRef,
		location.Package,
		location.Filename,
		text,
	)
	require.Nil(t, err)

	directives := got.Entities["C"].Component[0].Directives
	require.Len(t, directives, 2)
	require.Equal(t, "first", directives[0].Extern.Ref)
	require.Equal(t, "second", directives[1].Extern.Ref)
	require.Equal(t, 2, directives[1].Meta.Start.Line)
}

// TestParser_ParseFile_InvalidDirectiveSyntax verifies directive-specific parse diagnostics.
func TestParser_ParseFile_InvalidDirectiveSyntax(t *testing.T) {
	tests := map[string]struct {
		source  string
		message string
	}{
		"unknown directive": {
			source:  "#unknown\ndef C() ()\n",
			message: "unknown directive `#unknown`",
		},
		"missing identifier": {
			source:  "#extern\ndef C() ()\n",
			message: "directive `#extern` needs a name",
		},
		"non-identifier argument": {
			source:  "#bind(list<int>)\ndef C() ()\n",
			message: "directive `#bind` needs a name",
		},
		"unexpected autoports argument": {
			source:  "#autoports(value)\ndef C() ()\n",
			message: "directive `#autoports` has an argument",
		},
		"missing type expression": {
			source:  "#bind_type()\ndef C() ()\n",
			message: "unexpected `)`, expected a type",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := New().parseFile(
				location.ModRef,
				location.Package,
				location.Filename,
				[]byte(test.source),
			)
			require.NotNil(t, err)
			require.Contains(t, err.Message, test.message)
		})
	}
}

func TestParser_ParseFile_IONodes(t *testing.T) {
	text := []byte(`
		def C1(start any) (stop any) {
			:start -> :stop
		}
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	conn := got.Entities["C1"].Component[0].Net[0]

	sender := conn.Senders[0].PortAddr.Node
	require.Equal(t, "in", sender)

	receiver := conn.Receivers[0].PortAddr.Node
	require.Equal(t, "out", receiver)
}

func TestParser_ParseFile_AnonymousNodes(t *testing.T) {
	text := []byte(`
		def C1(start any) (stop any) {
			Scanner
			Printer<int>
			---
		}
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.True(t, err == nil)

	nodes := got.Entities["C1"].Component[0].Nodes

	_, hasScannerPlaceholder := nodes[src.MissingNodeName(1)]
	require.Equal(t, true, hasScannerPlaceholder)

	_, hasPrinterPlaceholder := nodes[src.MissingNodeName(2)]
	require.Equal(t, true, hasPrinterPlaceholder)
}

func TestParser_ParseFile_TaggedUnionTypeExpr(t *testing.T) {
	tests := []struct {
		check func(t *testing.T, got src.File)
		name  string
		text  string
	}{
		{
			name: "simple union",
			text: `
				type Input union {
					Int int
					None
				}
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				unionType := got.Entities["Input"].Type.BodyExpr.Lit.Union
				require.NotNil(t, unionType)

				// Check Int tag with value
				intTag := unionType["Int"]
				require.NotNil(t, intTag)
				require.Equal(t, "int", intTag.Inst.Ref.Name)

				// Check None tag without value
				noneTag, ok := unionType["None"]
				require.True(t, ok)
				require.Nil(t, noneTag)
			},
		},
		{
			name: "multiline union",
			text: `
				type Result union {
					Ok int
					Err string
				}
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				unionType := got.Entities["Result"].Type.BodyExpr.Lit.Union
				require.NotNil(t, unionType)

				// Check Ok tag with int value
				okTag := unionType["Ok"]
				require.NotNil(t, okTag)
				require.Equal(t, "int", okTag.Inst.Ref.Name)

				// Check Err tag with string value
				errTag := unionType["Err"]
				require.NotNil(t, errTag)
				require.Equal(t, "string", errTag.Inst.Ref.Name)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New()
			got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(tt.text))
			require.Nil(t, err)
			tt.check(t, got)
		})
	}
}

func TestParser_RejectsCommaSeparatedUnionFields(t *testing.T) {
	t.Parallel()

	p := New()
	_, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(`
		type Result union { Ok int, Err string }
	`))
	require.Error(t, err)
}

func TestParser_ParseFile_TaggedUnionConstLiteral(t *testing.T) {
	tests := []struct {
		check func(t *testing.T, got src.File)
		name  string
		text  string
	}{
		{
			name: "union with value",
			text: `
				const c0 Input = Input::Int(42)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c0"].Const.Value.Message.Union
				require.Equal(t, "", union.EntityRef.Pkg)
				require.Equal(t, "Input", union.EntityRef.Name)
				require.Equal(t, "Int", union.Tag)
				require.Equal(t, 42, *union.Data.Message.Int)
			},
		},
		{
			name: "union without value",
			text: `
				const c1 pkg.Input = pkg.Input::None
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c1"].Const.Value.Message.Union
				require.Equal(t, "pkg", union.EntityRef.Pkg)
				require.Equal(t, "Input", union.EntityRef.Name)
				require.Equal(t, "None", union.Tag)
				require.Nil(t, got.Entities["c1"].Const.Value.Message.Int)
			},
		},
		{
			name: "imported union with value",
			text: `
				const c2 pkg.Input = pkg.Input::Int(100)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c2"].Const.Value.Message.Union
				require.Equal(t, "pkg", union.EntityRef.Pkg)
				require.Equal(t, "Input", union.EntityRef.Name)
				require.Equal(t, "Int", union.Tag)
				require.Equal(t, 100, *union.Data.Message.Int)
			},
		},
		{
			name: "nested union const value",
			text: "const c3 Input = Input::Nested(Input::Int(7))",
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c3"].Const.Value.Message.Union
				require.Equal(t, "", union.EntityRef.Pkg)
				require.Equal(t, "Input", union.EntityRef.Name)
				require.Equal(t, "Nested", union.Tag)

				nestedUnion := union.Data.Message.Union
				require.Equal(t, "", nestedUnion.EntityRef.Pkg)
				require.Equal(t, "Input", nestedUnion.EntityRef.Name)
				require.Equal(t, "Int", nestedUnion.Tag)
				require.Equal(t, 7, *nestedUnion.Data.Message.Int)
			},
		},
		{
			name: "tag-only",
			text: `
				type U union { Empty }
				const c4 U = U::Empty
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c4"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Empty", union.Tag)
				require.Nil(t, union.Data)
			},
		},
		{
			name: "wraps int positive",
			text: `
				type U union { Int int }
				const c5 U = U::Int(42)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c5"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Int", union.Tag)
				require.Equal(t, 42, *union.Data.Message.Int)
			},
		},
		{
			name: "wraps int negative",
			text: `
				type U union { Int int }
				const c6 U = U::Int(-7)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c6"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Int", union.Tag)
				require.Equal(t, -7, *union.Data.Message.Int)
			},
		},
		{
			name: "wraps float positive",
			text: `
				type U union { Float float }
				const c7 U = U::Float(1.5)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c7"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Float", union.Tag)
				require.InEpsilon(t, 1.5, *union.Data.Message.Float, 0.0001)
			},
		},
		{
			name: "wraps float negative",
			text: `
				type U union { Float float }
				const c8 U = U::Float(-2.25)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c8"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Float", union.Tag)
				require.InEpsilon(t, -2.25, *union.Data.Message.Float, 0.0001)
			},
		},
		{
			name: "wraps string",
			text: `
				type U union { Str string }
				const c9 U = U::Str('hello')
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c9"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Str", union.Tag)
				require.Equal(t, "hello", *union.Data.Message.Str)
			},
		},
		{
			name: "wraps bool true",
			text: `
				type U union { Flag bool }
				const c10 U = U::Flag(true)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c10"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Flag", union.Tag)
				require.Equal(t, true, *union.Data.Message.Bool)
			},
		},
		{
			name: "wraps bool false",
			text: `
				type U union { Flag bool }
				const c11 U = U::Flag(false)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c11"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Flag", union.Tag)
				require.Equal(t, false, *union.Data.Message.Bool)
			},
		},
		{
			name: "const ref to union const",
			text: `
				type U union { A }
				const c0 U = U::A
				const c1 U = c0
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				ref := got.Entities["c1"].Const.Value.Ref
				require.NotNil(t, ref)
				require.Equal(t, "c0", ref.Name)
			},
		},
		{
			name: "sender const tag-only",
			text: `
				type U union { Empty }
				const c12 U = U::Empty
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c12"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Empty", union.Tag)
				require.Nil(t, union.Data)
			},
		},
		{
			name: "sender const with int",
			text: `
				type U union { Int int }
				const c13 U = U::Int(5)
			`,
			check: func(t *testing.T, got src.File) {
				t.Helper()
				union := got.Entities["c13"].Const.Value.Message.Union
				require.Equal(t, "U", union.EntityRef.Name)
				require.Equal(t, "Int", union.Tag)
				require.Equal(t, 5, *union.Data.Message.Int)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New()
			got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(tt.text))
			require.Nil(t, err)
			tt.check(t, got)
		})
	}
}

func TestParser_ParseFile_UnionLiteralConstSenders(t *testing.T) {
	tests := []struct {
		check func(t *testing.T, net []src.Connection)
		name  string
		text  string
	}{
		{
			name: "generic tag-only keeps instantiated union type",
			text: `
				type U<T> union { A T }
				def C1<T>() () {
					U<T>::A -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				typeExpr := net[0].Senders[0].Const.TypeExpr
				require.NotNil(t, typeExpr.Inst)
				require.Equal(t, "U", typeExpr.Inst.Ref.Name)
				require.Len(t, typeExpr.Inst.Args, 1)
				require.Equal(t, "T", typeExpr.Inst.Args[0].Inst.Ref.Name)
			},
		},
		{
			name: "direct tag-only",
			text: `
				type U union { A }
				def C1() () {
					U::A -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.NotNil(t, senderUnion)
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "A", senderUnion.Tag)
				require.Nil(t, senderUnion.Data)
			},
		},
		{
			name: "direct int positive",
			text: `
				type U union { I int }
				def C1() () {
					U::I(7) -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "I", senderUnion.Tag)
				require.Equal(t, 7, *senderUnion.Data.Message.Int)
			},
		},
		{
			name: "direct int negative",
			text: `
				type U union { I int }
				def C1() () {
					U::I(-3) -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "I", senderUnion.Tag)
				require.Equal(t, -3, *senderUnion.Data.Message.Int)
			},
		},
		{
			name: "direct float positive",
			text: `
				type U union { F float }
				def C1() () {
					U::F(1.25) -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "F", senderUnion.Tag)
				require.InEpsilon(t, 1.25, *senderUnion.Data.Message.Float, 0.0001)
			},
		},
		{
			name: "direct float negative",
			text: `
				type U union { F float }
				def C1() () {
					U::F(-2.5) -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "F", senderUnion.Tag)
				require.InEpsilon(t, -2.5, *senderUnion.Data.Message.Float, 0.0001)
			},
		},
		{
			name: "direct string",
			text: `
				type U union { S string }
				def C1() () {
					U::S('hi') -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "S", senderUnion.Tag)
				require.Equal(t, "hi", *senderUnion.Data.Message.Str)
			},
		},
		{
			name: "direct bool true",
			text: `
				type U union { B bool }
				def C1() () {
					U::B(true) -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "B", senderUnion.Tag)
				require.Equal(t, true, *senderUnion.Data.Message.Bool)
			},
		},
		{
			name: "direct bool false",
			text: `
				type U union { B bool }
				def C1() () {
					U::B(false) -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				senderUnion := conn.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "B", senderUnion.Tag)
				require.Equal(t, false, *senderUnion.Data.Message.Bool)
			},
		},
		{
			name: "chained tag-only",
			text: `
				type U union { A }
				def C1() () {
					:start -> U::A -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				chain := conn.Receivers[0].ChainedConnection
				senderUnion := chain.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "A", senderUnion.Tag)
			},
		},
		{
			name: "chained with string",
			text: `
				type U union { S string }
				def C1() () {
					:start -> U::S('ok') -> receiver
				}
			`,
			check: func(t *testing.T, net []src.Connection) {
				t.Helper()
				conn := net[0]
				chain := conn.Receivers[0].ChainedConnection
				senderUnion := chain.Senders[0].Const.Value.Message.Union
				require.Equal(t, "U", senderUnion.EntityRef.Name)
				require.Equal(t, "S", senderUnion.Tag)
				require.Equal(t, "ok", *senderUnion.Data.Message.Str)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New()
			got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(tt.text))
			require.Nil(t, err)
			net := got.Entities["C1"].Component[0].Net
			tt.check(t, net)
		})
	}
}

func TestParser_ParseFile_ConnectionSendersConstRefAndPortAddr(t *testing.T) {
	text := `
		type U union { A }
		const c0 U = U::A
		def C1() (out any) {
			a Pass<any>
			---
			$c0 -> a
			a -> :out
			a:res -> :out
		}
	`

	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(text))
	require.Nil(t, err)

	net := got.Entities["C1"].Component[0].Net
	require.Len(t, net, 3)

	constSender := net[0].Senders[0].Const
	require.NotNil(t, constSender)
	require.NotNil(t, constSender.Value.Ref)
	require.Equal(t, "c0", constSender.Value.Ref.Name)

	implicitPortSender := net[1].Senders[0].PortAddr
	require.NotNil(t, implicitPortSender)
	require.Equal(t, "a", implicitPortSender.Node)
	require.Equal(t, "", implicitPortSender.Port)

	explicitPortSender := net[2].Senders[0].PortAddr
	require.NotNil(t, explicitPortSender)
	require.Equal(t, "a", explicitPortSender.Node)
	require.Equal(t, "res", explicitPortSender.Port)
}

func TestParser_ParseFile_ImagePNGConnections(t *testing.T) {
	text, err := os.ReadFile("../../../examples/image_png/main.neva")
	require.NoError(t, err)

	p := New()
	got, parseErr := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.Nil(t, parseErr)

	net := got.Entities["Main"].Component[0].Net
	require.NotEmpty(t, net)

	var foundStreamJustChain bool
	var foundErrFanIn bool

	for _, conn := range net {
		if len(conn.Senders) == 1 && conn.Senders[0].PortAddr.Node == "newPixel" &&
			conn.Senders[0].PortAddr.Port == "" {
			require.NotNil(t, conn.Receivers[0].ChainedConnection)
			justChain := conn.Receivers[0].ChainedConnection
			require.Equal(t, "just", justChain.Senders[0].PortAddr.Node)
			require.Equal(t, "", justChain.Senders[0].PortAddr.Port)

			require.NotNil(t, justChain.Receivers[0].PortAddr)
			require.Equal(t, "new", justChain.Receivers[0].PortAddr.Node)
			require.Equal(t, "", justChain.Receivers[0].PortAddr.Port)
			foundStreamJustChain = true
		}

		if len(conn.Senders) == 3 && len(conn.Receivers) == 1 &&
			conn.Receivers[0].PortAddr.Node == "printErr" {
			require.Equal(t, "new", conn.Senders[0].PortAddr.Node)
			require.Equal(t, "encode", conn.Senders[1].PortAddr.Node)
			require.Equal(t, "writeAll", conn.Senders[2].PortAddr.Node)
			require.Equal(t, "err", conn.Senders[0].PortAddr.Port)
			require.Equal(t, "err", conn.Senders[1].PortAddr.Port)
			require.Equal(t, "err", conn.Senders[2].PortAddr.Port)
			foundErrFanIn = true
		}
	}

	require.True(t, foundStreamJustChain)
	require.True(t, foundErrFanIn)
}

func TestTreeShapeListener_ParseReceiverSide_NilContextReturnsCompilerError(t *testing.T) {
	listener := treeShapeListener{loc: location}

	receivers, err := listener.parseReceiverSide(nil)
	require.Nil(t, receivers)
	require.NotNil(t, err)
	require.Equal(t, "internal compiler error: connection has no receiver side", err.Message)
	require.NotNil(t, err.Meta)
	require.Equal(t, location, err.Meta.Location)
}

func TestParser_ParseFile_StructLiteralTrailingComma(t *testing.T) {
	text := `
		const user User = { name: 'Ada', }
	`

	p := New()
	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(text))
	require.Nil(t, err)

	fields := got.Entities["user"].Const.Value.Message.DictOrStruct
	require.Equal(t, "Ada", *fields["name"].Message.Str)
}

func TestParser_ParseFile_ListLiteralTrailingComma(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{
			name: "trailing comma",
			text: "const nums list<int> = [1, 2,]",
		},
		{
			name: "final item before closing delimiter",
			text: "const nums list<int> = [\n1,\n2\n]",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := New()
			got, err := p.parseFile(location.ModRef, location.Package, location.Filename, []byte(test.text))
			require.Nil(t, err)

			items := got.Entities["nums"].Const.Value.Message.List
			require.Len(t, items, 2)
		})
	}
}

func TestParser_ParseFile_OverloadedComponentDefinitions(t *testing.T) {
	text := []byte(`
		#extern(v1)
		pub def Add(left int, right int) (res int)
		#extern(v2)
		pub def Add(left float, right float) (res float)
		#extern(v3)
		pub def Add(left string, right string) (res string)
	`)

	p := New()

	got, err := p.parseFile(location.ModRef, location.Package, location.Filename, text)
	require.Nil(t, err)

	entity, ok := got.Entities["Add"]
	require.True(t, ok)
	require.Equal(t, src.ComponentEntity, entity.Kind)
	require.Equal(t, 3, len(entity.Component))

	// check extern directives preserved and inputs match
	v1, ok := entity.Component[0].Directives.Find(src.DirectiveKindExtern)
	require.True(t, ok)
	require.Equal(t, "v1", v1.Extern.Ref)
	require.Equal(t, "int", entity.Component[0].IO.In["left"].TypeExpr.Inst.Ref.Name)
	require.Equal(t, "int", entity.Component[0].IO.In["right"].TypeExpr.Inst.Ref.Name)

	v2, ok := entity.Component[1].Directives.Find(src.DirectiveKindExtern)
	require.True(t, ok)
	require.Equal(t, "v2", v2.Extern.Ref)
	require.Equal(t, "float", entity.Component[1].IO.In["left"].TypeExpr.Inst.Ref.Name)
	require.Equal(t, "float", entity.Component[1].IO.In["right"].TypeExpr.Inst.Ref.Name)

	v3, ok := entity.Component[2].Directives.Find(src.DirectiveKindExtern)
	require.True(t, ok)
	require.Equal(t, "v3", v3.Extern.Ref)
	require.Equal(t, "string", entity.Component[2].IO.In["left"].TypeExpr.Inst.Ref.Name)
	require.Equal(t, "string", entity.Component[2].IO.In["right"].TypeExpr.Inst.Ref.Name)
}
