package parser

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/nevalang/neva/internal/compiler"
	generated "github.com/nevalang/neva/internal/compiler/parser/generated"
	"github.com/nevalang/neva/pkg/core"
)

// CustomErrorListener turns ANTLR syntax errors into compiler errors that
// follow docs/developer/compiler-errors.md. ANTLR's own wording (mismatched
// input, extraneous input, expecting {...}) is never shown to the user.
type CustomErrorListener struct {
	*antlr.DefaultErrorListener
	Errors []*compiler.Error
}

// Names of ANTLR tokens, as they appear in the generated vocabulary.
const (
	tokIdentifier = "IDENTIFIER"
	tokNewline    = "NEWLINE"
	tokEOF        = "<EOF>"
	tokDash3      = "'---'"
	tokArrow      = "'->'"
	tokLBrace     = "'{'"
	tokRBrace     = "'}'"
	tokLParen     = "'('"
	tokRParen     = "')'"
	tokComma      = "','"
	tokEq         = "'='"
	tokDef        = "'def'"
	tokDollar     = "'$'"
)

func (c *CustomErrorListener) SyntaxError(
	recognizer antlr.Recognizer,
	offendingSymbol any,
	line, column int,
	msg string,
	_ antlr.RecognitionException,
) {
	var diag *compiler.Error
	if parser, ok := recognizer.(antlr.Parser); ok {
		offending, _ := offendingSymbol.(antlr.Token) //nolint:errcheck // a missing symbol is handled as nil.
		diag = describeParserError(parser, offending, msg)
	} else {
		diag = describeLexerError(msg)
	}

	diag.Meta = &core.Meta{
		Start: core.Position{Line: line, Column: column},
	}
	if token, ok := offendingSymbol.(antlr.Token); ok && token.GetTokenType() != antlr.TokenEOF {
		diag.Meta.Text = token.GetText()
	}
	c.Errors = append(c.Errors, diag)
}

// describeLexerError words a character sequence that is not a valid token.
// msg looks like "token recognition error at: '<text>'", where text starts at
// the offending character.
func describeLexerError(msg string) *compiler.Error {
	text := msg
	if _, rest, ok := strings.Cut(msg, "token recognition error at: '"); ok {
		text = strings.TrimSuffix(rest, "'")
	}

	if strings.HasPrefix(text, "'") {
		return &compiler.Error{
			Message: "string literal is not closed",
			Note:    "A string literal is written between single quotes: `'text'`.",
			Help:    []string{"add the closing `'`"},
		}
	}

	char, _ := utf8.DecodeRuneInString(text)
	if char == '"' {
		return &compiler.Error{
			Message: "unexpected character `\"`",
			Note:    "Neva strings are written between single quotes.",
			Help:    []string{"use single quotes: `'text'`"},
		}
	}
	if char == ';' {
		return &compiler.Error{
			Message: "unexpected character `;`",
			Note:    "Neva has no statement terminators: a statement ends at the end of its line.",
			Help:    []string{"remove `;`"},
		}
	}
	if char == utf8.RuneError || text == "" {
		return &compiler.Error{Message: "unexpected character"}
	}
	return &compiler.Error{Message: fmt.Sprintf("unexpected character %#q", string(char))}
}

// syntaxProblem is what a parser error looks like after ANTLR's wording is
// stripped: where the parser was, what it saw, and what it could have accepted.
type syntaxProblem struct {
	parser    antlr.Parser
	offending antlr.Token
	prev      antlr.Token
	ctx       antlr.RuleContext
	missing   string   // set when ANTLR says a single token is missing
	expected  []string // ANTLR names, such as "'->'" or "IDENTIFIER"
}

func describeParserError(parser antlr.Parser, offending antlr.Token, msg string) *compiler.Error {
	problem := syntaxProblem{
		parser:    parser,
		offending: offending,
		ctx:       parser.GetParserRuleContext(),
	}
	if offending != nil {
		problem.prev = previousToken(parser, offending)
	}
	if expected := parser.GetExpectedTokens(); expected != nil {
		for _, interval := range expected.GetIntervals() {
			for t := interval.Start; t < interval.Stop; t++ {
				problem.expected = append(problem.expected, tokenName(parser, t))
			}
		}
	}
	if rest, ok := strings.CutPrefix(msg, "missing "); ok {
		problem.missing, _, _ = strings.Cut(rest, " at ")
	}

	if offending == nil {
		return &compiler.Error{Message: "unexpected input"}
	}

	for _, rule := range []func(*syntaxProblem) *compiler.Error{
		syntaxMissingReceiver,
		syntaxDash3,
		syntaxMissingDash3,
		syntaxUnclosedBracket,
		syntaxImport,
		syntaxTopLevel,
		syntaxDeclarationName,
		syntaxPorts,
		syntaxMissingToken,
	} {
		if diag := rule(&problem); diag != nil {
			return diag
		}
	}

	return syntaxFallback(&problem)
}

// syntaxMissingReceiver handles a connection that ends right after `->`.
func syntaxMissingReceiver(problem *syntaxProblem) *compiler.Error {
	if problem.prev == nil || tokenName(problem.parser, problem.prev.GetTokenType()) != tokArrow {
		return nil
	}
	return &compiler.Error{
		Message: "connection has no receiver after `->`",
		Note:    "A connection is written `sender -> receiver`, and the receiver starts on the line of the arrow.",
		Help:    []string{"write a receiver after the arrow: `-> :stop` or `-> node:port`"},
	}
}

// syntaxDash3 handles `---` where no node can precede it.
func syntaxDash3(problem *syntaxProblem) *compiler.Error {
	if tokenName(problem.parser, problem.offending.GetTokenType()) != tokDash3 {
		return nil
	}
	return &compiler.Error{
		Message: "unexpected `---`",
		Note:    "`---` separates the nodes of a component from its connections, so it must follow at least one node.",
		Help: []string{
			"remove `---` if the component has no nodes",
			"declare the nodes above `---`: `name Component`",
		},
	}
}

// syntaxMissingDash3 handles a node list that is not followed by `---`.
func syntaxMissingDash3(problem *syntaxProblem) *compiler.Error {
	if !inNodeList(problem.ctx) {
		return nil
	}
	return &compiler.Error{
		Message: "missing `---` after the nodes",
		Note:    "A component lists its nodes first, then `---`, then its connections.",
		Help:    []string{"add `---` on its own line after the last node"},
	}
}

// inNodeList reports whether the parser stopped at the end of a node
// declaration or between node declarations of a component body.
func inNodeList(ctx antlr.RuleContext) bool {
	for ctx != nil {
		switch ctx.(type) {
		case generated.ICompNodesDefContext:
			return true
		case generated.INodeInstContext, generated.ICompNodeDefContext, generated.ICompNodesDefBodyContext:
			parent, ok := ctx.GetParent().(antlr.RuleContext)
			if !ok {
				return false
			}
			ctx = parent
		default:
			return false
		}
	}
	return false
}

// syntaxUnclosedBracket handles a file that ends inside an open `{`, `(` or `[`.
func syntaxUnclosedBracket(problem *syntaxProblem) *compiler.Error {
	if problem.offending.GetTokenType() != antlr.TokenEOF {
		return nil
	}
	open, line := lastOpenBracket(problem.parser, problem.offending)
	if open == "" {
		return nil
	}
	closer := map[string]string{"{": "}", "(": ")", "[": "]"}[open]
	return &compiler.Error{
		Message: fmt.Sprintf("missing %#q before the end of file", closer),
		Note:    fmt.Sprintf("Every %#q needs a matching %#q, and the one on line %d is still open.", open, closer, line),
		Help:    []string{fmt.Sprintf("add %#q to close it", closer)},
	}
}

// syntaxImport handles the two common import block mistakes.
func syntaxImport(problem *syntaxProblem) *compiler.Error {
	if _, ok := problem.ctx.(generated.IImportStmtContext); !ok {
		return nil
	}
	switch {
	case has(problem.expected, tokLBrace) && !has(problem.expected, tokRBrace):
		return &compiler.Error{
			Message: fmt.Sprintf("unexpected %s after `import`, expected `{`", describeToken(problem.offending)),
			Note:    "Imports are written as a block, one import per line.",
			Help:    []string{"wrap the imports in braces: `import { fmt }`"},
		}
	case tokenName(problem.parser, problem.offending.GetTokenType()) == tokComma:
		return &compiler.Error{
			Message: "unexpected `,` in the import block",
			Note:    "Imports are separated by new lines, not by commas.",
			Help:    []string{"put each import on its own line"},
		}
	default:
		return nil
	}
}

// declarationHints maps keywords from other languages to what Neva uses.
var declarationHints = map[string]string{ //nolint:gochecknoglobals // read-only table.
	"func":      "def",
	"fn":        "def",
	"fun":       "def",
	"function":  "def",
	"component": "def",
	"comp":      "def",
	"let":       "const",
	"var":       "const",
}

// syntaxTopLevel handles tokens that cannot start a declaration.
func syntaxTopLevel(problem *syntaxProblem) *compiler.Error {
	if _, ok := problem.ctx.(generated.IProgContext); !ok {
		if _, isStmt := problem.ctx.(generated.IStmtContext); !isStmt || !has(problem.expected, tokDef) {
			return nil
		}
	}

	text := problem.offending.GetText()
	switch name := tokenName(problem.parser, problem.offending.GetTokenType()); {
	case name == tokRBrace || name == tokRParen:
		return &compiler.Error{
			Message: fmt.Sprintf("unexpected %s, there is nothing to close", describeToken(problem.offending)),
			Note:    "Every closing bracket must match an opening one.",
			Help:    []string{"remove " + describeToken(problem.offending)},
		}
	case name == tokIdentifier && declarationHints[text] != "":
		hint := declarationHints[text]
		diag := &compiler.Error{
			Message: fmt.Sprintf("unexpected %s, Neva has no such declaration", describeToken(problem.offending)),
			Note:    "A file contains only `import`, `type`, `interface`, `const` and `def` declarations.",
		}
		if hint == "def" {
			diag.Help = []string{"declare a component with `def`: `def Main(start any) (stop any) { ... }`"}
		} else {
			diag.Help = []string{"declare a constant with `const`: `const name type = value`"}
		}
		return diag
	default:
		return &compiler.Error{
			Message: fmt.Sprintf("unexpected %s, expected a declaration", describeToken(problem.offending)),
			Note:    "A file contains only `import`, `type`, `interface`, `const` and `def` declarations.",
		}
	}
}

// syntaxDeclarationName handles a keyword that is not followed by a name.
func syntaxDeclarationName(problem *syntaxProblem) *compiler.Error {
	nameExpected := len(problem.expected) == 1 && problem.expected[0] == tokIdentifier || problem.missing == tokIdentifier
	if !nameExpected || problem.prev == nil {
		return nil
	}

	var keyword, example string
	switch tokenName(problem.parser, problem.prev.GetTokenType()) {
	case tokDef:
		keyword, example = "def", "def Main(start any) (stop any)"
	case "'type'":
		keyword, example = "type", "type Id int"
	case "'const'":
		keyword, example = "const", "const answer int = 42"
	case "'interface'":
		keyword, example = "interface", "interface Pass(data any) (data any)"
	default:
		return nil
	}
	return &compiler.Error{
		Message: fmt.Sprintf("missing name after %#q", keyword),
		Note:    "Every declaration has a name.",
		Help:    []string{fmt.Sprintf("write the name right after %#q: %#q", keyword, example)},
	}
}

// syntaxPorts handles broken port lists of a component or interface header.
func syntaxPorts(problem *syntaxProblem) *compiler.Error {
	_, inPorts := problem.ctx.(generated.IPortsDefContext)
	_, inHeader := problem.ctx.(generated.IInterfaceDefContext)
	if !inPorts && !inHeader {
		return nil
	}
	offendingName := tokenName(problem.parser, problem.offending.GetTokenType())

	switch {
	case has(problem.expected, tokLParen) && offendingName == tokLBrace:
		return &compiler.Error{
			Message: "missing port list before `{`",
			Note:    "A component declares inports and outports: `def Name(inports) (outports) { ... }`.",
			Help:    []string{"add the port list, `()` if there are none: `def Main(start any) (stop any) {`"},
		}
	case has(problem.expected, tokRParen) && has(problem.expected, tokComma):
		diag := &compiler.Error{
			Message: fmt.Sprintf("unexpected %s in the port list, expected `,` or `)`", describeToken(problem.offending)),
			Note:    "Ports are separated by `,` and the list is closed with `)`.",
		}
		if offendingName == tokLBrace {
			diag.Help = []string{"close the port list with `)` before `{`"}
		}
		return diag
	default:
		return nil
	}
}

// syntaxMissingToken handles ANTLR's "missing X at Y" where X is a single token.
func syntaxMissingToken(problem *syntaxProblem) *compiler.Error {
	want := problem.missing
	if want == "" && len(problem.expected) == 1 {
		want = problem.expected[0]
	}
	switch want {
	case tokArrow:
		diag := &compiler.Error{
			Message: "connection is missing `->`",
			Note:    "A connection is written `sender -> receiver`.",
		}
		if problem.missing == tokArrow {
			diag.Help = []string{"write `->` between the sender and the receiver"}
		} else {
			diag.Message = fmt.Sprintf("unexpected %s in a connection, expected `->`", describeToken(problem.offending))
			diag.Help = []string{"write `->` between the sender and the receiver"}
		}
		return diag
	case tokEq:
		return &compiler.Error{
			Message: "constant is missing `=`",
			Note:    "A constant is declared as `const name type = value`.",
			Help:    []string{"write `=` before the value"},
		}
	default:
		return nil
	}
}

// syntaxFallback words every error that has no dedicated message.
func syntaxFallback(problem *syntaxProblem) *compiler.Error {
	if problem.missing != "" {
		return &compiler.Error{
			Message: fmt.Sprintf("missing %s before %s", describeName(problem.missing), describeToken(problem.offending)),
		}
	}

	message := "unexpected " + describeToken(problem.offending)
	if expected := describeExpected(problem.expected); expected != "" {
		message += ", expected " + expected
	}
	return &compiler.Error{Message: message}
}

// describeToken words an offending token for a headline.
func describeToken(token antlr.Token) string {
	switch token.GetTokenType() {
	case antlr.TokenEOF:
		return "end of file"
	default:
		text := token.GetText()
		if text == "\n" || text == "\r\n" {
			return "end of line"
		}
		if len(text) > 30 {
			text = text[:30] + "..."
		}
		return fmt.Sprintf("%#q", text)
	}
}

// describeName words an ANTLR token name such as "'->'" or "IDENTIFIER".
func describeName(name string) string {
	switch name {
	case tokEOF:
		return "end of file"
	case tokIdentifier:
		return "a name"
	case tokNewline:
		return "a new line"
	case "INT":
		return "an integer"
	case "FLOAT":
		return "a float"
	case "STRING":
		return "a string"
	case "COMMENT":
		return "a comment"
	}
	if unquoted, ok := strings.CutPrefix(name, "'"); ok {
		return fmt.Sprintf("%#q", strings.TrimSuffix(unquoted, "'"))
	}
	return strings.ToLower(name)
}

// describeExpected lists what the parser could accept, when the list is short
// enough to be useful. Long sets (a whole statement or expression) are omitted.
func describeExpected(expected []string) string {
	// A type starts with `struct`, `union` or a name.
	if has(expected, "'struct'") && has(expected, "'union'") && has(expected, tokIdentifier) && len(expected) == 3 {
		return "a type"
	}
	if len(expected) == 0 || len(expected) > 4 {
		return ""
	}
	words := make([]string, 0, len(expected))
	for _, name := range expected {
		words = append(words, describeName(name))
	}
	if len(words) == 1 {
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1]
}

func has(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}

func tokenName(parser antlr.Parser, tokenType int) string {
	if tokenType == antlr.TokenEOF {
		return tokEOF
	}
	literals := parser.GetLiteralNames()
	if tokenType < len(literals) && literals[tokenType] != "" {
		return literals[tokenType]
	}
	symbolic := parser.GetSymbolicNames()
	if tokenType < len(symbolic) {
		return symbolic[tokenType]
	}
	return ""
}

//nolint:ireturn // the ANTLR token is only available as an interface.
func previousToken(parser antlr.Parser, token antlr.Token) antlr.Token {
	if token.GetTokenIndex() <= 0 {
		return nil
	}
	return parser.GetTokenStream().Get(token.GetTokenIndex() - 1)
}

// lastOpenBracket returns the innermost `{`, `(` or `[` that is still open
// before the given token, with its line.
func lastOpenBracket(parser antlr.Parser, until antlr.Token) (string, int) {
	type bracket struct {
		text string
		line int
	}
	var stack []bracket
	stream := parser.GetTokenStream()
	for i := range until.GetTokenIndex() {
		token := stream.Get(i)
		switch token.GetText() {
		case "{", "(", "[":
			if token.GetTokenType() != antlr.TokenEOF {
				stack = append(stack, bracket{token.GetText(), token.GetLine()})
			}
		case "}", ")", "]":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) == 0 {
		return "", 0
	}
	top := stack[len(stack)-1]
	return top.text, top.line
}
