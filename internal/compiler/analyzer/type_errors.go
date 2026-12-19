package analyzer

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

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
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		parts = append(parts, name+" "+typeText(fields[name]))
	}
	return "struct { " + strings.Join(parts, ", ") + " }"
}

func unionTypeText(tags map[string]*ts.Expr) string {
	if len(tags) == 0 {
		return "union {}"
	}
	parts := make([]string, 0, len(tags))
	for _, name := range slices.Sorted(maps.Keys(tags)) {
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
}
