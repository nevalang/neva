package analyzer

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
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

//nolint:gocritic // Meta is a small value object throughout the analyzer.
func hasMeta(meta core.Meta) bool {
	return meta.Start.Line != 0
}

// bestMeta picks the most specific known location among chain[:upTo+1],
// preferring errors closer to the failure, and falls back to the given one.
//
//nolint:gocritic // Meta is a small value object throughout the analyzer.
func bestMeta(chain []*ts.Error, upTo int, fallback core.Meta) core.Meta {
	for i := upTo; i >= 0; i-- {
		if hasMeta(chain[i].Meta) {
			return chain[i].Meta
		}
	}
	return fallback
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

func upperFirst(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[size:]
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// exprString renders a type, where nil stands for "no type", i.e. any.
func exprString(expr *ts.Expr) string {
	if expr == nil {
		return "any"
	}
	return typeText(*expr)
}

// typeText renders a resolved type the way it is written in the source, so
// that a struct is `struct { age int }` and not just its braces.
//
//nolint:gocritic // Expr is a value object throughout the type system.
func typeText(expr ts.Expr) string {
	switch {
	case expr.Inst != nil:
		return instTypeText(expr.Inst)
	case expr.Lit != nil && expr.Lit.Struct != nil:
		return structTypeText(expr.Lit.Struct)
	case expr.Lit != nil && expr.Lit.Union != nil:
		return unionTypeText(expr.Lit.Union)
	}
	return expr.String()
}

func instTypeText(inst *ts.InstExpr) string {
	if len(inst.Args) == 0 {
		return inst.Ref.String()
	}
	args := make([]string, 0, len(inst.Args))
	for i := range inst.Args {
		args = append(args, typeText(inst.Args[i]))
	}
	return fmt.Sprintf("%s<%s>", inst.Ref.String(), strings.Join(args, ", "))
}

func structTypeText(fields map[string]ts.Expr) string {
	if len(fields) == 0 {
		return "struct {}"
	}
	parts := make([]string, 0, len(fields))
	for _, name := range sortedKeys(fields) {
		parts = append(parts, name+" "+typeText(fields[name]))
	}
	return "struct { " + strings.Join(parts, ", ") + " }"
}

func unionTypeText(tags map[string]*ts.Expr) string {
	if len(tags) == 0 {
		return "union {}"
	}
	parts := make([]string, 0, len(tags))
	for _, name := range sortedKeys(tags) {
		if payload := tags[name]; payload != nil {
			parts = append(parts, name+" "+typeText(*payload))
		} else {
			parts = append(parts, name)
		}
	}
	return "union { " + strings.Join(parts, ", ") + " }"
}

// typeResolutionError words a failure to resolve a type expression: an
// undefined type, a wrong number of type arguments, a type argument that a type
// parameter doesn't accept, or a recursive definition. The location is the most
// specific expression the type system reported, or fallback when it reported
// none.
//
//nolint:gocritic // Meta is a small value object throughout the analyzer.
func typeResolutionError(err error, fallback core.Meta) *compiler.Error {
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
		return internalTypeError(meta, "invalid type expression: %v", err)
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

//nolint:gocritic // Meta is a small value object throughout the analyzer.
func internalTypeError(meta core.Meta, format string, args ...any) *compiler.Error {
	result := compiler.NewInternalError(format, args...)
	if hasMeta(meta) {
		result.Meta = &meta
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
		return typeResolutionError(err, ctx.meta)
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
			ctx.from, typeText(ctx.fromType), verb, ctx.to, typeText(ctx.toType),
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
// they differ: a struct field, a union tag, or a type argument.
type mismatchStep struct {
	name    string
	isField bool
	isTag   bool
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
			path = append(path, mismatchStep{})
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
			parts = append(parts, "the type argument")
			idx++
		}
	}
	slices.Reverse(parts)
	return strings.Join(parts, " of ")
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
	for _, name := range sortedKeys(want.Lit.Struct) {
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
	for _, name := range sortedKeys(got.Lit.Union) {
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
