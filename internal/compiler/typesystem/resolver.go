package typesystem

import (
	"errors"
	"fmt"
	"sort"

	"github.com/nevalang/neva/pkg/core"
)

var (
	ErrInvalidExpr        = errors.New("expression must be valid in order to be resolved")
	ErrScope              = errors.New("can't get type def from scope by ref")
	ErrScopeUpdate        = errors.New("scope update")
	ErrInstArgsCount      = errors.New("wrong number of type arguments")
	ErrIncompatArg        = errors.New("argument is not subtype of the parameter's contraint")
	ErrUnresolvedArg      = errors.New("can't resolve argument")
	ErrConstr             = errors.New("can't resolve constraint")
	ErrUnionUnresolvedEl  = errors.New("can't resolve union element")
	ErrRecFieldUnresolved = errors.New("can't resolve struct field")
	ErrInvalidDef         = errors.New("invalid definition")
	ErrTerminator         = errors.New("recursion terminator")
)

// Resolver transforms expression it into a form where all references it contains points to resolved expressions.
type Resolver struct {
	validator  exprValidator       // Check if expression invalid before resolving it
	checker    subtypeChecker      // Compare arguments with constraints
	terminator recursionTerminator // Don't stuck in a loop
}

//go:generate mockgen -source $GOFILE -destination mocks_test.go -package ${GOPACKAGE}_test
type (
	exprValidator interface {
		Validate(expr Expr) error
		ValidateDef(def Def) error
	}
	subtypeChecker interface {
		Check(sub Expr, sup Expr, params TerminatorParams) error
	}
	recursionTerminator interface {
		ShouldTerminate(trace Trace, scope Scope) (bool, error)
	}
	Scope interface {
		GetType(ref core.EntityRef) (Def, Scope, error)
		IsTopType(expr Expr) bool
	}
)

// ResolveExpr resolves the given expression using only global scope.
//
//nolint:gocritic // Expr is a value object throughout the resolver API.
func (r Resolver) ResolveExpr(expr Expr, scope Scope) (Expr, error) {
	return r.resolveExpr(expr, scope, map[string]Def{}, nil)
}

// ResolveExprWithFrame works like ResolveExpr but allows to pass local scope.
func (r Resolver) ResolveExprWithFrame(
	//nolint:gocritic // Expr is a value object throughout the resolver API.
	expr Expr,
	frame map[string]Def,
	scope Scope,
) (Expr, error) {
	return r.resolveExpr(expr, scope, frame, nil)
}

// ResolveExprsWithFrame works like ResolveExprWithFrame but for a list of expressions.
func (r Resolver) ResolveExprsWithFrame(
	exprs []Expr,
	frame map[string]Def,
	scope Scope,
) ([]Expr, error) {
	resolvedExprs := make([]Expr, 0, len(exprs))
	for i := range exprs {
		resolvedExpr, err := r.resolveExpr(exprs[i], scope, frame, nil)
		if err != nil {
			return nil, err
		}
		resolvedExprs = append(resolvedExprs, resolvedExpr)
	}
	return resolvedExprs, nil
}

// ResolveParams resolves every constraint in given parameter list.
func (r Resolver) ResolveParams(
	params []Param,
	scope Scope,
) (
	[]Param, // resolved parameters
	map[string]Def, // resolved frame `paramName:resolvedConstr`
	error,
) {
	result := make([]Param, 0, len(params))
	frame := make(map[string]Def, len(params))
	for i := range params {
		param := &params[i]
		resolved, err := r.resolveExpr(param.Constr, scope, frame, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("resolve expr: %w", err)
		}
		frame[param.Name] = Def{BodyExpr: &resolved}
		result = append(result, Param{
			Name:   param.Name,
			Constr: resolved,
		})
	}
	return result, frame, nil
}

// IsSubtypeOf resolves both `sub` and `sup` expressions
// and returns error if `sub` is not subtype of `sup`.
//
//nolint:gocritic // Expr is a value object throughout the resolver API.
func (r Resolver) IsSubtypeOf(sub, sup Expr, scope Scope) error {
	resolvedSub, err := r.resolveExpr(sub, scope, nil, nil)
	if err != nil {
		return fmt.Errorf("resolve sub expr: %w", err)
	}
	resolvedSup, err := r.resolveExpr(sup, scope, nil, nil)
	if err != nil {
		return fmt.Errorf("resolve sup expr: %w", err)
	}
	//nolint:wrapcheck // The checker error is the user-facing subtype diagnostic.
	return r.checker.Check(
		resolvedSub,
		resolvedSup,
		TerminatorParams{Scope: scope},
	)
}

// CheckArgsCompatibility resolves args
// and params and then checks their compatibility.
func (r Resolver) CheckArgsCompatibility(args []Expr, params []Param, scope Scope) error {
	if len(args) != len(params) {
		return fmt.Errorf(
			"count of arguments mismatch count of parameters, want %d got %d",
			len(params),
			len(args),
		)
	}

	for i := range params {
		arg := args[i]
		param := params[i]

		resolvedSub, err := r.resolveExpr(arg, scope, nil, nil)
		if err != nil {
			return fmt.Errorf("resolve arg expr: %w", err)
		}

		resolvedSup, err := r.resolveExpr(param.Constr, scope, nil, nil)
		if err != nil {
			return fmt.Errorf("resolve param constr expr: %w", err)
		}

		if err := r.checker.Check(
			resolvedSub,
			resolvedSup,
			TerminatorParams{Scope: scope},
		); err != nil {
			//nolint:wrapcheck // The checker error is the user-facing subtype diagnostic.
			return err
		}
	}

	return nil
}

// resolveExpr turns one expression into another where all references point to native types.
// It's a recursive process where each step starts with validation. Invalid expression always leads to error.
// For inst expr it checks compatibility between args and params and returns error if some constraint isn't satisfied.
// Then it updates scope by adding params of ref type with resolved args as values to allow substitution later.
// Then it checks whether base type of current ref type is native type to terminate with nil err and resolved expr.
// For non-native types process starts from the beginning with updated scope. New scope will contain values for params.
// For lit exprs logic is the this:
// for struct and union apply recursion for it's every field/element.
//
//nolint:gocritic // Expr is a value object throughout the resolver API.
func (r Resolver) resolveExpr(
	expr Expr, // expression to be resolved
	scope Scope, // global scope
	frame map[string]Def, // local scope
	trace *Trace, // how did we get here
) (Expr, error) {
	if err := r.validator.Validate(expr); err != nil {
		return Expr{}, fmt.Errorf("%w: %w", ErrInvalidExpr, err)
	}

	if expr.Lit != nil {
		return r.resolveLitExpr(&expr, scope, frame, trace)
	}

	return r.resolveInstExpr(&expr, scope, frame, trace)
}

func (r Resolver) resolveLitExpr(
	expr *Expr,
	scope Scope,
	frame map[string]Def,
	trace *Trace,
) (Expr, error) {
	switch expr.Lit.Type() {
	case EmptyLitType:
		return Expr{}, fmt.Errorf("%w: empty literal", ErrInvalidExpr)
	case UnionLitType:
		return r.resolveUnionLitExpr(expr, scope, frame, trace)
	case StructLitType:
		return r.resolveStructLitExpr(expr, scope, frame, trace)
	default:
		return Expr{}, fmt.Errorf("%w: unknown literal type", ErrInvalidExpr)
	}
}

func (r Resolver) resolveUnionLitExpr(
	expr *Expr,
	scope Scope,
	frame map[string]Def,
	trace *Trace,
) (Expr, error) {
	resolvedUnion := make(map[string]*Expr, len(expr.Lit.Union))
	keys := make([]string, 0, len(expr.Lit.Union))
	for unionElName := range expr.Lit.Union {
		keys = append(keys, unionElName)
	}
	sort.Strings(keys)
	for _, unionElName := range keys {
		unionEl := expr.Lit.Union[unionElName]
		if unionEl == nil {
			resolvedUnion[unionElName] = nil
			continue
		}
		resolvedEl, err := r.resolveExpr(*unionEl, scope, frame, trace)
		if err != nil {
			return Expr{}, fmt.Errorf("%w: %w", ErrUnionUnresolvedEl, err)
		}
		resolvedUnion[unionElName] = &resolvedEl
	}

	return Expr{Lit: &LitExpr{Union: resolvedUnion}}, nil
}

func (r Resolver) resolveStructLitExpr(
	expr *Expr,
	scope Scope,
	frame map[string]Def,
	trace *Trace,
) (Expr, error) {
	resolvedStruct := make(map[string]Expr, len(expr.Lit.Struct))
	for field := range expr.Lit.Struct {
		// We create new trace with virtual ref "struct" (it's safe because it's reserved word).
		// Otherwise recursive definitions (e.g. error -> maybe<error>) will be direct recursion for terminator.
		newTrace := Trace{
			prev: trace,
			cur:  core.EntityRef{Name: "struct"},
		}
		resolvedFieldExpr, err := r.resolveExpr(expr.Lit.Struct[field], scope, frame, &newTrace)
		if err != nil {
			return Expr{}, fmt.Errorf("%w: %s: %w", ErrRecFieldUnresolved, field, err)
		}
		resolvedStruct[field] = resolvedFieldExpr
	}

	return Expr{Lit: &LitExpr{Struct: resolvedStruct}}, nil
}

func (r Resolver) resolveInstExpr(
	expr *Expr,
	scope Scope,
	frame map[string]Def,
	trace *Trace,
) (Expr, error) {
	def, scopeWhereDefFound, err := r.getDef(expr.Inst.Ref, frame, scope)
	if err != nil {
		return Expr{}, err
	}

	if err := r.validator.ValidateDef(def); err != nil {
		return Expr{}, errors.Join(ErrInvalidDef, err)
	}

	if len(def.Params) != len(expr.Inst.Args) { // args must not be > than params to avoid bad case with constraint.
		return Expr{}, fmt.Errorf(
			"%w for '%v': want %d, got %d",
			ErrInstArgsCount,
			expr.Inst.Ref,
			len(def.Params),
			len(expr.Inst.Args),
		)
	}

	newTrace := Trace{
		prev: trace,
		cur:  expr.Inst.Ref, // FIXME t1
	}

	reachedRecursiveBackEdge, err := r.terminator.ShouldTerminate(newTrace, scope)
	if err != nil {
		return Expr{}, fmt.Errorf("%w: %w", ErrTerminator, err)
	} else if reachedRecursiveBackEdge {
		// Keep the reference instead of expanding its definition again. The
		// surrounding resolved type will point back to this recursive position.
		return *expr, nil
	}

	resolvedArgs, newFrame, err := r.resolveInstArgs(expr.Inst.Args, def.Params, scope, frame, &newTrace)
	if err != nil {
		return Expr{}, err
	}

	return r.resolveInstBaseOrBody(expr, &def, scopeWhereDefFound, newFrame, &newTrace, resolvedArgs)
}

func (r Resolver) resolveInstArgs(
	args []Expr,
	params []Param,
	scope Scope,
	frame map[string]Def,
	newTrace *Trace,
) ([]Expr, map[string]Def, error) {
	newFrame := make(map[string]Def, len(params))
	resolvedArgs := make([]Expr, 0, len(args))
	for i := range params { // resolve args and constrs and check their compatibility.
		param := &params[i]
		resolvedArg, err := r.resolveExpr(args[i], scope, frame, newTrace)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %w", ErrUnresolvedArg, err)
		}

		newFrame[param.Name] = Def{BodyExpr: &resolvedArg} // no params for generics.
		resolvedArgs = append(resolvedArgs, resolvedArg)

		// We pass newFrame because constr can refer to type parameters.
		resolvedConstr, err := r.resolveExpr(param.Constr, scope, newFrame, newTrace)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %w", ErrConstr, err)
		}

		terminatorParams := TerminatorParams{
			Scope:          scope,
			SubtypeTrace:   *newTrace,
			SupertypeTrace: *newTrace,
		}
		if err := r.checker.Check(resolvedArg, resolvedConstr, terminatorParams); err != nil {
			return nil, nil, fmt.Errorf("%w: %w", ErrIncompatArg, err)
		}
	}

	return resolvedArgs, newFrame, nil
}

func (r Resolver) resolveInstBaseOrBody(
	expr *Expr,
	def *Def,
	scopeWhereDefFound Scope,
	newFrame map[string]Def,
	newTrace *Trace,
	resolvedArgs []Expr,
) (Expr, error) {
	if def.BodyExpr == nil {
		return Expr{Inst: &InstExpr{Ref: expr.Inst.Ref, Args: resolvedArgs}}, nil
	}

	return r.resolveExpr(*def.BodyExpr, scopeWhereDefFound, newFrame, newTrace)
}

//nolint:ireturn // Scope is the resolver's intentionally abstract lookup context.
func (Resolver) getDef(
	//nolint:gocritic // EntityRef is a value object used as a scope lookup key.
	ref core.EntityRef,
	frame map[string]Def,
	scope Scope,
) (Def, Scope, error) {
	// A symbolic type-parameter reference is opaque: it resolves to itself in
	// every scope, like a body-less base type, until it is instantiated.
	if IsTypeParamRef(ref) {
		return Def{}, scope, nil
	}

	strRef := ref.String()
	def, exist := frame[strRef]
	if exist {
		return def, scope, nil
	}

	def, scope, err := scope.GetType(ref)
	if err != nil {
		return Def{}, nil, fmt.Errorf("%w: %w", ErrScope, err)
	}

	return def, scope, nil
}

func MustNewResolver(validator exprValidator, checker subtypeChecker, terminator recursionTerminator) Resolver {
	if validator == nil || checker == nil || terminator == nil {
		panic("all arguments must be not nil")
	}
	return Resolver{validator, checker, terminator}
}
