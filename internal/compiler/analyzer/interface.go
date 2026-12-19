package analyzer

import (
	"errors"
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

var (
	ErrInterfaceTypeParams = errors.New("cannot resolve interface type parameters")
)

type analyzeInterfaceParams struct {
	// owner names the entity in errors, e.g. "component `Foo`" or "interface `Bar`".
	// Every caller sets it.
	owner              string
	allowEmptyInports  bool
	allowEmptyOutports bool
}

func (a Analyzer) analyzeInterface(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	iface src.Interface,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	params analyzeInterfaceParams,
) (src.Interface, *compiler.Error) {
	resolvedParams, err := a.analyzeTypeParams(iface.TypeParams.Params, scope)
	if err != nil {
		return src.Interface{}, compiler.Error{
			Message: ErrInterfaceTypeParams.Error(),
			Meta:    &iface.Meta,
		}.Wrap(err)
	}

	resolvedIO, err := a.analyzeIO(resolvedParams, iface.IO, scope, params)
	if err != nil {
		return src.Interface{}, compiler.Error{
			Message: ErrInterfaceTypeParams.Error(),
			Meta:    &iface.Meta,
		}.Wrap(err)
	}

	typeParams := src.TypeParams{
		Params: resolvedParams,
		Meta:   iface.TypeParams.Meta,
	}

	return src.Interface{
		TypeParams: typeParams,
		IO:         resolvedIO,
		Meta:       iface.Meta,
	}, nil
}

// portsRequiredError reports a component or interface without inports or outports.
// The owner names it as the user wrote it, e.g. "component `Foo`".
func portsRequiredError(owner, portKind string, meta *core.Meta) *compiler.Error {
	return &compiler.Error{
		Message: fmt.Sprintf("%s has no %ss", owner, portKind),
		Note:    "A component or an interface must have at least one inport and one outport.",
		Help:    []string{fmt.Sprintf("declare an %s, for example `(data any)`", portKind)},
		Meta:    meta,
	}
}

func (a Analyzer) analyzeIO(
	typeParams []ts.Param,
	//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	io src.IO,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	params analyzeInterfaceParams,
) (src.IO, *compiler.Error) {
	if !params.allowEmptyInports && len(io.In) == 0 {
		return src.IO{}, portsRequiredError(params.owner, "inport", &io.Meta)
	}

	if !params.allowEmptyOutports && len(io.Out) == 0 {
		return src.IO{}, portsRequiredError(params.owner, "outport", &io.Meta)
	}

	resolvedIn, err := a.analyzePorts(typeParams, io.In, scope)
	if err != nil {
		return src.IO{}, compiler.Error{
			Message: "Invalid inports",
			Meta:    &io.Meta,
		}.Wrap(err)
	}

	resolvedOut, err := a.analyzePorts(typeParams, io.Out, scope)
	if err != nil {
		return src.IO{}, compiler.Error{
			Message: "Invalid outports",
			Meta:    &io.Meta,
		}.Wrap(err)
	}

	return src.IO{
		In:  resolvedIn,
		Out: resolvedOut,
	}, nil
}

func (a Analyzer) analyzePorts(
	params []ts.Param,
	ports map[string]src.Port,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) (map[string]src.Port, *compiler.Error) {
	resolvedPorts := make(map[string]src.Port, len(ports))
	for _, name := range keysBySourceOrder(ports, metaOfPort) {
		port := ports[name]
		resolvedPort, err := a.analyzePort(params, port, scope)
		if err != nil {
			return nil, compiler.Error{
				Meta: &port.Meta,
			}.Wrap(err)
		}
		resolvedPorts[name] = resolvedPort
	}
	return resolvedPorts, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzePort(params []ts.Param, port src.Port, scope src.Scope) (src.Port, *compiler.Error) {
	// TODO https://github.com/nevalang/neva/issues/507
	resolvedDef, err := a.analyzeType(
		ts.Def{
			Params:   params,
			BodyExpr: &port.TypeExpr,
		},
		scope, analyzeTypeDefParams{allowEmptyBody: false},
	)
	if err != nil {
		return src.Port{}, compiler.Error{
			Meta: &port.Meta,
		}.Wrap(err)
	}

	return src.Port{
		TypeExpr: *resolvedDef.BodyExpr,
		Meta:     port.Meta,
		Order:    port.Order,
		IsArray:  port.IsArray,
	}, nil
}

//nolint:gocritic // value receiver mirrors map value type used by keysBySourceOrder.
func metaOfPort(p src.Port) core.Meta { return p.Meta }
