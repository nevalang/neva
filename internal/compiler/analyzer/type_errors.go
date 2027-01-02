package analyzer

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// This file turns typed type-system failures (ts.Error) into user-facing
// diagnostics, following docs/developer/compiler-errors.md. The type system
// only reports what failed; the analyzer knows which sender, receiver, node or
// constant was involved, so the words are written here.

const recursionNote = "A type can refer to itself only through a base type such as `list` or `dict`, " +
	"or through `maybe`."

// typeErrorChain returns the ts.Error values of err from the outermost one to
// the most specific one, following Cause links through any wrappers.
func typeErrorChain(err error) []*ts.Error {
	var chain []*ts.Error
	for err != nil {
		var tsErr *ts.Error
		if !errors.As(err, &tsErr) {
			break
		}
		chain = append(chain, tsErr)
		err = tsErr.Cause
	}
	return chain
}

// bestMeta picks the most specific known location among chain[:upTo+1],
// preferring errors closer to the failure, and falls back to the given one.
func bestMeta(chain []*ts.Error, upTo int, fallback *core.Meta) core.Meta {
	for i := upTo; i >= 0; i-- {
		if hasMeta(&chain[i].Meta) {
			return chain[i].Meta
		}
	}
	return *fallback
}

// typeResolutionError words a failure to resolve a type expression: an
// undefined type, a wrong number of type arguments, a type argument that a type
// parameter doesn't accept, or a recursive definition. The location is the most
// specific expression the type system reported, or fallback when it reported
// none.
func typeResolutionError(err error, fallback *core.Meta) *compiler.Error {
	chain := typeErrorChain(err)

	// The most specific resolution failure wins. Mismatch kinds below it only
	// explain why a type argument was rejected.
	picked := -1
	for i, tsErr := range chain {
		if isResolutionKind(tsErr.Kind) {
			picked = i
		}
	}
	if picked < 0 {
		return internalTypeError(fallback, "unexpected type error: %v", err)
	}

	meta := bestMeta(chain, picked, fallback)
	result := &compiler.Error{Meta: &meta}
	if !describeResolutionFailure(result, chain, picked) {
		return internalTypeError(&meta, "invalid type expression: %v", err)
	}
	return result
}

// describeResolutionFailure fills the text of result for chain[picked] and
// reports false for kinds that can't be caused by a user's program.
func describeResolutionFailure(result *compiler.Error, chain []*ts.Error, picked int) bool {
	cause := chain[picked]

	switch cause.Kind { //nolint:exhaustive // Other kinds are not caused by a user's program.
	case ts.ErrScope:
		result.Message = fmt.Sprintf("type %#q is not defined", cause.Name)
	case ts.ErrInstArgsCount:
		result.Message = fmt.Sprintf(
			"type %#q takes %s, but %d were given",
			cause.Name, plural(cause.WantCount, "type argument"), cause.GotCount,
		)
		result.Note = "A generic type needs one type argument for each of its type parameters."
	case ts.ErrIncompatArg:
		describeIncompatibleArg(result, cause)
	case ts.ErrDirectRecursion:
		result.Message = fmt.Sprintf("type %#q refers to itself directly", cause.Name)
		result.Note = recursionNote
	case ts.ErrIndirectRecursion, ts.ErrUnclassifiedRecursion:
		result.Message = fmt.Sprintf("type %#q refers to itself through other types", cause.Name)
		result.Note = recursionNote
	case ts.ErrParamDuplicate:
		describeDuplicateParam(result, chain[:picked], cause)
	default:
		return false
	}

	return true
}

// describeDuplicateParam words a repeated type parameter name; outer holds the
// failures around it, which know the type that declares the parameters.
func describeDuplicateParam(result *compiler.Error, outer []*ts.Error, cause *ts.Error) {
	result.Message = fmt.Sprintf("type parameter %#q is declared more than once", cause.Name)
	for _, step := range outer {
		if step.Kind == ts.ErrInvalidDef {
			result.Message = fmt.Sprintf(
				"type %#q declares type parameter %#q more than once", step.Name, cause.Name,
			)
		}
	}
	result.Note = "Type parameter names must be unique within one type."
}

func internalTypeError(meta *core.Meta, format string, args ...any) *compiler.Error {
	result := compiler.NewInternalError(format, args...)
	if hasMeta(meta) {
		result.Meta = meta
	}
	return result
}

func isResolutionKind(kind ts.ErrorKind) bool {
	switch kind { //nolint:exhaustive // Other kinds wrap these or describe mismatches.
	case ts.ErrScope,
		ts.ErrInstArgsCount,
		ts.ErrIncompatArg,
		ts.ErrDirectRecursion,
		ts.ErrIndirectRecursion,
		ts.ErrUnclassifiedRecursion,
		ts.ErrParamDuplicate,
		ts.ErrInvalidExpr,
		ts.ErrExprMustBeInstOrLit,
		ts.ErrCounter,
		ts.ErrSwapRun:
		return true
	}
	return false
}

// describeIncompatibleArg words a type argument that its type parameter
// rejects. cause.Cause holds the reason, if any.
func describeIncompatibleArg(result *compiler.Error, cause *ts.Error) {
	result.Message = fmt.Sprintf(
		"type argument %#q doesn't fit type parameter %#q",
		exprString(cause.Got),
		cause.Name,
	)
	result.Note = fmt.Sprintf("Type parameter %#q accepts only %#q.", cause.Name, exprString(cause.Want))

	if detail := mismatchDetail(typeErrorChain(cause.Cause), "the argument", "the parameter"); detail != "" {
		result.Note += " " + upperFirst(detail) + "."
	}
}

// mismatchContext describes one value of a type offered where another type is
// required, such as a sender and a receiver.
type mismatchContext struct {
	fromType    ts.Expr // Type of the value that is offered.
	toType      ts.Expr // Type that is required.
	from, to    string  // Source text of the two sides, without quotes.
	fromNoun    string  // For notes, e.g. "the sender". Defaults to that.
	toNoun      string  // For notes, e.g. "the receiver". Defaults to that.
	verb        string  // What is done with the value, e.g. "sent to". Defaults to that.
	contextNote string  // Sentence appended to the note, for context only the caller knows.
	meta        core.Meta
}

// typeMismatchError words a failed compatibility check, such as
// `'hi'` (`string`) can't be sent to `println:data` (`int`). When err is not a
// mismatch (for example, a type in it is undefined) it is worded as a type
// resolution error instead.
func typeMismatchError(err error, ctx *mismatchContext) *compiler.Error {
	chain := typeErrorChain(err)
	if len(chain) == 0 || !isMismatchKind(chain[len(chain)-1].Kind) {
		return typeResolutionError(err, &ctx.meta)
	}

	fromNoun, toNoun, verb := ctx.fromNoun, ctx.toNoun, ctx.verb
	if fromNoun == "" {
		fromNoun = "the sender"
	}
	if toNoun == "" {
		toNoun = "the receiver"
	}
	if verb == "" {
		verb = "sent to"
	}

	meta := ctx.meta
	result := &compiler.Error{
		Meta: &meta,
		Message: fmt.Sprintf(
			"%#q (%#q) can't be %s %#q (%#q)",
			ctx.from, ctx.fromType.String(), verb, ctx.to, ctx.toType.String(),
		),
	}

	if detail := mismatchDetail(chain, fromNoun, toNoun); detail != "" {
		result.Note = upperFirst(detail) + "."
	}
	if ctx.contextNote != "" {
		result.Note = strings.TrimSpace(result.Note + " " + ctx.contextNote)
	}

	return result
}

func isMismatchKind(kind ts.ErrorKind) bool {
	switch kind { //nolint:exhaustive // Only mismatch kinds matter here.
	case ts.ErrDiffKinds, ts.ErrDiffRefs, ts.ErrArgsCount, ts.ErrArgNotSubtype,
		ts.ErrStructLen, ts.ErrStructField, ts.ErrStructNoField, ts.ErrUnionArg,
		ts.ErrUnionsLen, ts.ErrUnionTagNotFound, ts.ErrUnionTagPayload,
		ts.ErrUnions, ts.ErrDiffLitTypes:
		return true
	}
	return false
}

// mismatchStep is one level between the compared types and the place where
// they differ: a struct field, a union tag, or a type argument of a base type
// such as `list`, whose name is in baseType.
type mismatchStep struct {
	name     string
	baseType string
	isField  bool
	isTag    bool
}

// mismatchPath collects the levels the checker descended through, outermost first.
func mismatchPath(wrappers []*ts.Error) []mismatchStep {
	var path []mismatchStep
	for _, step := range wrappers {
		switch step.Kind { //nolint:exhaustive // Other kinds don't add to the path.
		case ts.ErrStructField:
			path = append(path, mismatchStep{name: step.Name, isField: true})
		case ts.ErrUnions:
			path = append(path, mismatchStep{name: step.Name, isTag: true})
		case ts.ErrArgNotSubtype:
			path = append(path, mismatchStep{baseType: step.Name})
		}
	}
	return path
}

// describePath reads a path from its innermost level outwards, as in
// "field `age` of tag `Some`". Consecutive struct fields read as `user.age`.
func describePath(path []mismatchStep) string {
	var parts []string
	for idx := 0; idx < len(path); {
		step := path[idx]
		switch {
		case step.isField:
			names := []string{}
			for ; idx < len(path) && path[idx].isField; idx++ {
				names = append(names, path[idx].name)
			}
			parts = append(parts, fmt.Sprintf("field %#q", strings.Join(names, ".")))
		case step.isTag:
			parts = append(parts, fmt.Sprintf("tag %#q", step.name))
			idx++
		default:
			parts = append(parts, typeArgumentPart(step.baseType))
			idx++
		}
	}
	slices.Reverse(parts)
	return strings.Join(parts, " of ")
}

// typeArgumentPart names a type argument the way users think of it: the
// elements of a list, the values of a dict, or a type argument otherwise.
func typeArgumentPart(baseType string) string {
	switch baseType {
	case "list":
		return "the list elements"
	case "dict":
		return "the dict values"
	case "":
		return "the type argument"
	}
	return fmt.Sprintf("the type argument of %#q", baseType)
}

// mismatchDetail explains the deepest reason of a compatibility failure in one
// clause, or returns "" when the two types shown in the headline already say
// everything (a plain difference at the top level).
func mismatchDetail(chain []*ts.Error, fromNoun, toNoun string) string {
	if len(chain) == 0 {
		return ""
	}

	leaf := chain[len(chain)-1]
	path := mismatchPath(chain[:len(chain)-1])

	sentence := leafSentence(leaf, fromNoun, toNoun)
	if sentence == "" && len(path) > 0 {
		// Different types somewhere inside: the headline can't show where.
		sentence = fmt.Sprintf(
			"%s has %#q, but %s expects %#q",
			fromNoun, exprString(leaf.Got), toNoun, exprString(leaf.Want),
		)
	}
	if sentence == "" || len(path) == 0 {
		return sentence
	}

	return fmt.Sprintf("in %s, %s", describePath(path), sentence)
}

// leafSentence words the deepest failure when it carries more than "different
// types", or returns "".
func leafSentence(leaf *ts.Error, fromNoun, toNoun string) string {
	switch leaf.Kind { //nolint:exhaustive // Plain differences are worded by the caller.
	case ts.ErrStructNoField, ts.ErrStructLen:
		name := leaf.Name
		if leaf.Kind == ts.ErrStructLen {
			name = firstMissingField(leaf.Got, leaf.Want)
		}
		if name == "" {
			return ""
		}
		return fmt.Sprintf("%s's type has no field %#q, which %s requires", fromNoun, name, toNoun)
	case ts.ErrUnionTagNotFound, ts.ErrUnionsLen:
		name := leaf.Name
		if leaf.Kind == ts.ErrUnionsLen {
			name = firstExtraTag(leaf.Got, leaf.Want)
		}
		if name == "" {
			return ""
		}
		return fmt.Sprintf("tag %#q of %s's union doesn't exist in %s's union", name, fromNoun, toNoun)
	case ts.ErrUnionTagPayload:
		return fmt.Sprintf(
			"tag %#q carries no value in %s's union, but %s requires a value of type %#q",
			leaf.Name, fromNoun, toNoun, tagPayloadType(leaf.Want, leaf.Name),
		)
	case ts.ErrArgsCount:
		return fmt.Sprintf(
			"%#q has %s, but %#q has %d",
			exprString(leaf.Got), plural(leaf.GotCount, "type argument"),
			exprString(leaf.Want), leaf.WantCount,
		)
	}
	return ""
}

// firstMissingField returns the first field of want that got lacks.
func firstMissingField(got, want *ts.Expr) string {
	if got == nil || want == nil || got.Lit == nil || want.Lit == nil {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(want.Lit.Struct)) {
		if _, ok := got.Lit.Struct[name]; !ok {
			return name
		}
	}
	return ""
}

// firstExtraTag returns the first tag of got that want lacks.
func firstExtraTag(got, want *ts.Expr) string {
	if got == nil || want == nil || got.Lit == nil || want.Lit == nil {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(got.Lit.Union)) {
		if _, ok := want.Lit.Union[name]; !ok {
			return name
		}
	}
	return ""
}

func tagPayloadType(union *ts.Expr, tag string) string {
	if union == nil || union.Lit == nil {
		return "any"
	}
	return exprString(union.Lit.Union[tag])
}

// nodeTypeArgsError words a failure to apply a node's type arguments to the
// type parameters of the component or interface it instantiates.
func nodeTypeArgsError(err error, entityKind src.EntityKind, node *src.Node, params []ts.Param) *compiler.Error {
	chain := typeErrorChain(err)
	if len(chain) > 0 && chain[0].Kind == ts.ErrInstArgsCount && chain[0].Name == "" {
		return nodeTypeArgsCountError(chain[0], entityKind, node, params)
	}

	// A rejected type argument is located by its type parameter.
	fallback := firstMeta(node.EntityRef.Meta, node.Meta)
	if len(chain) > 0 && chain[0].Kind == ts.ErrIncompatArg {
		for i := range params {
			if params[i].Name == chain[0].Name && i < len(node.TypeArgs) {
				fallback = firstMeta(node.TypeArgs[i].Meta, fallback)
			}
		}
	}

	return typeResolutionError(err, &fallback)
}

// nodeTypeArgsCountError words a node that gives too few or too many type arguments.
func nodeTypeArgsCountError(
	cause *ts.Error,
	entityKind src.EntityKind,
	node *src.Node,
	params []ts.Param,
) *compiler.Error {
	word := "component"
	if entityKind == src.InterfaceEntity {
		word = "interface"
	}
	ref := node.EntityRef.String()
	got, want := cause.GotCount, cause.WantCount

	// Too many: point at the first extra argument. Otherwise at the name.
	meta := firstMeta(node.EntityRef.Meta, node.Meta)
	if got > want && want < len(node.TypeArgs) {
		meta = firstMeta(node.TypeArgs[want].Meta, meta)
	}

	names := make([]string, 0, len(params))
	for i := range params {
		names = append(names, params[i].Name)
	}

	return &compiler.Error{
		Message: fmt.Sprintf("%s %#q takes %s, but %d were given", word, ref, plural(want, "type argument"), got),
		Note:    fmt.Sprintf("A generic %s needs one type argument for each of its type parameters.", word),
		Help: []string{
			fmt.Sprintf("write the type arguments in angle brackets: `%s<%s>`", ref, strings.Join(names, ", ")),
		},
		Meta: &meta,
	}
}

// exprString renders a type, where nil stands for "no type", i.e. any.
func exprString(expr *ts.Expr) string {
	if expr == nil {
		return "any"
	}
	return expr.String()
}
