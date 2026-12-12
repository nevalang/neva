package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/nevalang/neva/internal/compiler"
	generated "github.com/nevalang/neva/internal/compiler/parser/generated"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

func (s *treeShapeListener) validateImportStmt(actx *generated.ImportStmtContext) *compiler.Error {
	if s.importCount == 0 {
		s.importCount++
		return nil
	}

	return &compiler.Error{
		Message: "file must contain at most one import statement",
		Meta: &core.Meta{
			Text: actx.GetText(),
			Start: core.Position{
				Line:   actx.GetStart().GetLine(),
				Column: actx.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   actx.GetStop().GetLine(),
				Column: actx.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}
}

// validateImportDef rejects explicit std:builtin imports (also under an alias):
// the compiler injects that import into every file itself.
func (s *treeShapeListener) validateImportDef(imp *src.Import) *compiler.Error {
	if imp.Module != "std" || imp.Package != "builtin" {
		return nil
	}

	meta := imp.Meta
	meta.Location = s.loc

	return &compiler.Error{
		Message: "Explicit import of std:builtin is not allowed: " +
			"builtin entities are available in every file implicitly, remove this import",
		Meta: &meta,
	}
}

func (s *treeShapeListener) parseImport(actx generated.IImportDefContext) (src.Import, string) {
	path := actx.ImportPath()
	pkgName := path.ImportPathPkg().GetText()

	var modName string
	if path.ImportPathMod() != nil {
		modName = path.ImportPathMod().GetText()
	} else {
		modName = "std"
	}

	var alias string
	if tmp := actx.ImportAlias(); tmp != nil {
		alias = tmp.GetText()
	} else {
		parts := strings.Split(pkgName, "/")
		alias = parts[len(parts)-1]
	}

	return src.Import{
		Module:  modName,
		Package: pkgName,
		Meta: core.Meta{
			Text: actx.GetText(),
			Start: core.Position{
				Line:   actx.GetStart().GetLine(),
				Column: actx.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   actx.GetStop().GetLine(),
				Column: actx.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}, alias
}

func (s *treeShapeListener) parseTypeParams(
	params generated.ITypeParamsContext,
) (src.TypeParams, *compiler.Error) {
	if params == nil || params.TypeParamList() == nil {
		return src.TypeParams{}, nil
	}

	typeParams := params.TypeParamList().AllTypeParam()
	result := make([]ts.Param, 0, len(typeParams))
	for _, typeParam := range typeParams {
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		v, err := s.parseTypeExpr(typeParam.TypeExpr())
		if err != nil {
			return src.TypeParams{}, err
		}
		result = append(result, ts.Param{
			Name:   typeParam.IDENTIFIER().GetText(),
			Constr: v,
		})
	}

	return src.TypeParams{
		Params: result,
		Meta: core.Meta{
			Text: params.GetText(),
			Start: core.Position{
				Line:   params.GetStart().GetLine(),
				Column: params.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   params.GetStop().GetLine(),
				Column: params.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}, nil
}

func (s *treeShapeListener) parseTypeExpr(expr generated.ITypeExprContext) (ts.Expr, *compiler.Error) {
	// TODO remove support for this
	if expr == nil {
		return ts.Expr{
			Inst: &ts.InstExpr{
				Ref: core.EntityRef{Name: "any"},
			},
			Meta: core.Meta{
				Text:     "any",
				Location: s.loc,
			},
		}, nil
	}

	meta := &core.Meta{
		Text: expr.GetText(),
		Start: core.Position{
			Line:   expr.GetStart().GetLine(),
			Column: expr.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   expr.GetStop().GetLine(),
			Column: expr.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	var result *ts.Expr
	//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	if instExpr := expr.TypeInstExpr(); instExpr != nil {
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		v, err := s.parseTypeInstExpr(instExpr)
		if err != nil {
			return ts.Expr{}, &compiler.Error{
				Message: err.Error(),
				Meta:    meta,
			}
		}
		result = v
	} else if litExpr := expr.TypeLitExpr(); litExpr != nil {
		v, err := s.parseLitExpr(litExpr)
		if err != nil {
			return ts.Expr{}, err
		}
		result = v
	} else {
		return ts.Expr{}, &compiler.Error{
			Message: "Missing type expression",
			Meta: &core.Meta{
				Text: expr.GetText(),
				Start: core.Position{
					Line:   expr.GetStart().GetLine(),
					Column: expr.GetStart().GetLine(),
				},
				Stop: core.Position{
					Line:   expr.GetStop().GetLine(),
					Column: expr.GetStop().GetLine(),
				},
				Location: s.loc,
			},
		}
	}

	result.Meta = s.getTypeExprMeta(expr)

	return *result, nil
}

func (s *treeShapeListener) getTypeExprMeta(expr generated.ITypeExprContext) core.Meta {
	var text string
	if text = expr.GetText(); text == "" {
		text = "any "
	}

	start := expr.GetStart()
	stop := expr.GetStop()
	meta := core.Meta{
		Text: text,
		Start: core.Position{
			Line:   start.GetLine(),
			Column: start.GetColumn(),
		},
		Stop: core.Position{
			Line:   stop.GetLine(),
			Column: stop.GetColumn(),
		},
		Location: s.loc,
	}
	return meta
}

func (s *treeShapeListener) parseLitExpr(litExpr generated.ITypeLitExprContext) (*ts.Expr, *compiler.Error) {
	unionExpr := litExpr.UnionTypeExpr()
	structExpr := litExpr.StructTypeExpr()

	switch {
	case unionExpr != nil:
		return s.parseUnionExpr(unionExpr)
	case structExpr != nil:
		return s.parseStructExpr(structExpr)
	}

	return nil, &compiler.Error{
		Message: "Unknown literal type",
		Meta: &core.Meta{
			Text: litExpr.GetText(),
			Start: core.Position{
				Line:   litExpr.GetStart().GetLine(),
				Column: litExpr.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   litExpr.GetStop().GetLine(),
				Column: litExpr.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}
}

func (s *treeShapeListener) parseUnionExpr(unionExpr generated.IUnionTypeExprContext) (*ts.Expr, *compiler.Error) {
	fields := unionExpr.UnionFields()
	if fields == nil {
		return &ts.Expr{
			Lit: &ts.LitExpr{
				Union: make(map[string]*ts.Expr),
			},
			Meta: core.Meta{
				Text: unionExpr.GetText(),
				Start: core.Position{
					Line:   unionExpr.GetStart().GetLine(),
					Column: unionExpr.GetStart().GetColumn(),
				},
				Stop: core.Position{
					Line:   unionExpr.GetStop().GetLine(),
					Column: unionExpr.GetStop().GetColumn(),
				},
				Location: s.loc,
			},
		}, nil
	}

	unionFields := fields.AllUnionField()
	parsedTags := make(map[string]*ts.Expr)

	for _, field := range unionFields {
		tagName := field.IDENTIFIER().GetText()
		var tagType *ts.Expr

		if field.TypeExpr() != nil {
			tmp, err := s.parseTypeExpr(field.TypeExpr())
			if err != nil {
				return nil, err
			}
			tagType = &tmp
		} else {
			// Tag without type expression
			tagType = nil
		}

		parsedTags[tagName] = tagType
	}

	return &ts.Expr{
		Lit: &ts.LitExpr{
			Union: parsedTags,
		},
		Meta: core.Meta{
			Text: unionExpr.GetText(),
			Start: core.Position{
				Line:   unionExpr.GetStart().GetLine(),
				Column: unionExpr.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   unionExpr.GetStop().GetLine(),
				Column: unionExpr.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}, nil
}

func (s *treeShapeListener) parseStructExpr(
	structExpr generated.IStructTypeExprContext,
) (*ts.Expr, *compiler.Error) {
	result := ts.Expr{
		Lit: &ts.LitExpr{
			Struct: map[string]ts.Expr{},
		},
	}

	structFields := structExpr.StructFields()
	if structFields == nil {
		return &result, nil
	}

	fields := structExpr.StructFields().AllStructField()
	result.Lit.Struct = make(map[string]ts.Expr, len(fields))

	for _, field := range fields {
		fieldName := field.IDENTIFIER().GetText()
		v, err := s.parseTypeExpr(field.TypeExpr())
		if err != nil {
			return nil, err
		}
		result.Lit.Struct[fieldName] = v
	}

	result.Meta = core.Meta{
		Text: structExpr.GetText(),
		Start: core.Position{
			Line:   structExpr.GetStart().GetLine(),
			Column: structExpr.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   structExpr.GetStop().GetLine(),
			Column: structExpr.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	return &result, nil
}

func (s *treeShapeListener) parseTypeInstExpr(instExpr generated.ITypeInstExprContext) (*ts.Expr, *compiler.Error) {
	parsedRef, err := s.parseEntityRef(instExpr.EntityRef())
	if err != nil {
		return nil, &compiler.Error{
			Message: err.Error(),
			Meta: &core.Meta{
				Text: instExpr.GetText(),
				Start: core.Position{
					Line:   instExpr.GetStart().GetLine(),
					Column: instExpr.GetStart().GetColumn(),
				},
				Stop: core.Position{
					Line:   instExpr.GetStop().GetLine(),
					Column: instExpr.GetStop().GetColumn(),
				},
				Location: s.loc,
			},
		}
	}

	result := ts.Expr{
		Inst: &ts.InstExpr{
			Ref: parsedRef,
		},
	}

	args := instExpr.TypeArgs()
	if args == nil {
		return &result, nil
	}

	argExprs := args.AllTypeExpr()
	parsedArgs := make([]ts.Expr, 0, len(argExprs))
	for _, arg := range argExprs {
		v, err := s.parseTypeExpr(arg)
		if err != nil {
			return nil, err
		}
		parsedArgs = append(parsedArgs, v)
	}
	result.Inst.Args = parsedArgs

	result.Meta = core.Meta{
		Text: instExpr.GetText(),
		Start: core.Position{
			Line:   instExpr.GetStart().GetLine(),
			Column: instExpr.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   instExpr.GetStop().GetLine(),
			Column: instExpr.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	return &result, nil
}

func (s *treeShapeListener) parseEntityRef(expr generated.IEntityRefContext) (core.EntityRef, *compiler.Error) {
	meta := core.Meta{
		Text: expr.GetText(),
		Start: core.Position{
			Line:   expr.GetStart().GetLine(),
			Column: expr.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   expr.GetStart().GetLine(),
			Column: expr.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	parts := strings.Split(expr.GetText(), ".")
	if len(parts) > 2 {
		return core.EntityRef{}, &compiler.Error{
			Message: fmt.Sprintf("Invalid entity reference %v", expr.GetText()),
			Meta:    &meta,
		}
	}

	if len(parts) == 1 {
		return core.EntityRef{
			Name: parts[0],
			Meta: meta,
		}, nil
	}

	return core.EntityRef{
		Pkg:  parts[0],
		Name: parts[1],
		Meta: meta,
	}, nil
}

func (s *treeShapeListener) parsePorts(
	in []generated.IPortDefContext,
) (map[string]src.Port, *compiler.Error) {
	parsedInports := map[string]src.Port{}
	for order, port := range in {
		single := port.SinglePortDef()
		arr := port.ArrayPortDef()

		var (
			//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			id       antlr.TerminalNode
			typeExpr generated.ITypeExprContext
			isArr    bool
		)
		if single != nil {
			isArr = false
			id = single.IDENTIFIER()
			typeExpr = single.TypeExpr()
		} else {
			isArr = true
			id = arr.IDENTIFIER()
			typeExpr = arr.TypeExpr()
		}

		var portName string
		if id != nil {
			portName = id.GetText()
		}

		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		v, err := s.parseTypeExpr(typeExpr)
		if err != nil {
			return nil, err
		}
		parsedInports[portName] = src.Port{
			IsArray:  isArr,
			TypeExpr: v,
			Order:    order,
			Meta: core.Meta{
				Text: port.GetText(),
				Start: core.Position{
					Line:   port.GetStart().GetLine(),
					Column: port.GetStart().GetColumn(),
				},
				Stop: core.Position{
					Line:   port.GetStop().GetLine(),
					Column: port.GetStop().GetColumn(),
				},
				Location: s.loc,
			},
		}
	}

	return parsedInports, nil
}

func (s *treeShapeListener) parseInterfaceDef(
	actx generated.IInterfaceDefContext,
) (src.Interface, *compiler.Error) {
	if actx == nil {
		panic("internal invariant violated: missing interface definition context")
	}

	parsedTypeParams, err := s.parseTypeParams(actx.TypeParams())
	if err != nil {
		return src.Interface{}, err
	}

	inPortsDef := actx.InPortsDef()
	if inPortsDef == nil || inPortsDef.PortsDef() == nil {
		panic("internal invariant violated: missing in ports definition in interface")
	}
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	in, err := s.parsePorts(inPortsDef.PortsDef().AllPortDef())
	if err != nil {
		return src.Interface{}, err
	}

	outPortsDef := actx.OutPortsDef()
	if outPortsDef == nil || outPortsDef.PortsDef() == nil {
		panic("internal invariant violated: missing out ports definition in interface")
	}
	out, err := s.parsePorts(outPortsDef.PortsDef().AllPortDef())
	if err != nil {
		return src.Interface{}, err
	}

	meta := core.Meta{
		Text: actx.GetText(),
		Start: core.Position{
			Line:   actx.GetStart().GetLine(),
			Column: actx.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   actx.GetStop().GetLine(),
			Column: actx.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	return src.Interface{
		TypeParams: parsedTypeParams,
		IO: src.IO{
			In:   in,
			Out:  out,
			Meta: meta,
		},
		Meta: meta,
	}, nil
}

//nolint:funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s *treeShapeListener) parseNodes(
	actx generated.ICompNodesDefBodyContext,
	isRootLevel bool,
) (map[string]src.Node, *compiler.Error) {
	result := map[string]src.Node{}
	missingAliasCounter := 0
	nodeLines := map[int]struct{}{}

	for _, node := range actx.AllCompNodeDef() {
		line := node.GetStart().GetLine()
		if _, exists := nodeLines[line]; exists {
			return nil, &compiler.Error{
				Message: "only one node declaration is allowed per line",
				Meta: &core.Meta{
					Text:     node.GetText(),
					Start:    core.Position{Line: line, Column: node.GetStart().GetColumn()},
					Stop:     core.Position{Line: node.GetStop().GetLine(), Column: node.GetStop().GetColumn()},
					Location: s.loc,
				},
			}
		}
		nodeLines[line] = struct{}{}

		nodeInst := node.NodeInst()

		directives, err := s.parseCompilerDirectives(node.CompilerDirectives())
		if err != nil {
			return nil, err
		}

		parsedRef, err := s.parseEntityRef(nodeInst.EntityRef())
		if err != nil {
			return nil, &compiler.Error{
				Message: err.Error(),
				Meta: &core.Meta{
					Text: node.GetText(),
					Start: core.Position{
						Line:   node.GetStart().GetLine(),
						Column: node.GetStart().GetColumn(),
					},
					Stop: core.Position{
						Line:   node.GetStop().GetLine(),
						Column: node.GetStop().GetColumn(),
					},
					Location: s.loc,
				},
			}
		}

		var typeArgs []ts.Expr
		if args := nodeInst.TypeArgs(); args != nil {
			v, err := s.parseTypeExprs(args.AllTypeExpr())
			if err != nil {
				return nil, err
			}
			typeArgs = v
		}

		var errGuard bool
		if nodeInst.ErrGuard() != nil {
			errGuard = true
		}

		var deps map[string]src.Node
		if diArgs := nodeInst.NodeDIArgs(); diArgs != nil {
			v, err := s.parseNodes(diArgs.CompNodesDefBody(), false)
			if err != nil {
				return nil, err
			}
			deps = v
		}

		id := node.IDENTIFIER()
		var nodeName string
		if id != nil {
			nodeName = id.GetText()
		} else if isRootLevel {
			// Keep parser permissive: analyzer reports missing node names as semantic errors.
			// Use component-scoped placeholder names to avoid map key collisions between unnamed nodes.
			missingAliasCounter++
			nodeName = src.MissingNodeName(missingAliasCounter)
		}

		result[nodeName] = src.Node{
			Directives: directives,
			EntityRef:  parsedRef,
			TypeArgs:   typeArgs,
			ErrGuard:   errGuard,
			DIArgs:     deps,
			Meta: core.Meta{
				Text: node.GetText(),
				Start: core.Position{
					Line:   node.GetStart().GetLine(),
					Column: node.GetStart().GetColumn(),
				},
				Stop: core.Position{
					Line:   node.GetStop().GetLine(),
					Column: node.GetStop().GetColumn(),
				},
				Location: s.loc,
			},
		}
	}

	return result, nil
}

func (s *treeShapeListener) parseTypeExprs(
	in []generated.ITypeExprContext,
) ([]ts.Expr, *compiler.Error) {
	result := make([]ts.Expr, 0, len(in))

	for _, expr := range in {
		v, err := s.parseTypeExpr(expr)
		if err != nil {
			return nil, err
		}
		result = append(result, v)
	}

	return result, nil
}

func (s *treeShapeListener) parsePortAddr(
	expr generated.IPortAddrContext,
	fallbackNode string,
) (src.PortAddr, *compiler.Error) {
	meta := core.Meta{
		Text: expr.GetText(),
		Start: core.Position{
			Line:   expr.GetStart().GetLine(),
			Column: expr.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   expr.GetStart().GetLine(),
			Column: expr.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	if expr.ArrPortAddr() == nil &&
		expr.SinglePortAddr() == nil &&
		expr.LonelySinglePortAddr() == nil &&
		expr.LonelyArrPortAddr() == nil {
		return src.PortAddr{}, &compiler.Error{
			Message: fmt.Sprintf("Invalid port address %v", expr.GetText()),
			Meta:    &meta,
		}
	}

	if expr.LonelyArrPortAddr() != nil {
		idxStr := expr.LonelyArrPortAddr().PortAddrIdx()
		withoutSquareBraces := strings.Trim(idxStr.GetText(), "[]")

		idxUint8, err := s.parsePortAddrIdx(withoutSquareBraces, meta)
		if err != nil {
			return src.PortAddr{}, err
		}

		return src.PortAddr{
			Node: expr.LonelyArrPortAddr().PortAddrNode().GetText(),
			Port: "",
			Idx:  idxUint8,
			Meta: meta,
		}, nil
	}

	if expr.LonelySinglePortAddr() != nil {
		return src.PortAddr{
			Node: expr.LonelySinglePortAddr().PortAddrNode().GetText(),
			Port: "",
			// Idx:  &idxUint8,
			Meta: meta,
		}, nil
	}

	if expr.SinglePortAddr() != nil {
		return s.parseSinglePortAddr(fallbackNode, expr.SinglePortAddr(), meta)
	}

	idxStr := expr.ArrPortAddr().PortAddrIdx()
	withoutSquareBraces := strings.Trim(idxStr.GetText(), "[]")

	idxUint8, err := s.parsePortAddrIdx(withoutSquareBraces, meta)
	if err != nil {
		return src.PortAddr{}, err
	}

	nodeName := fallbackNode
	if n := expr.ArrPortAddr().PortAddrNode(); n != nil {
		nodeName = n.GetText()
	}

	return src.PortAddr{
		Idx:  idxUint8,
		Node: nodeName,
		Port: expr.ArrPortAddr().PortAddrPort().GetText(),
		Meta: meta,
	}, nil
}

func (s *treeShapeListener) parsePortAddrIdx(
	idxText string,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	meta core.Meta,
) (*uint8, *compiler.Error) {
	if idxText == "*" {
		return arrayBypassIdxPointer(), nil
	}

	idxUint, err := strconv.ParseUint(idxText, 10, 8)
	if err != nil {
		return nil, &compiler.Error{
			Message: err.Error(),
			Meta:    &meta,
		}
	}
	if idxUint == uint64(src.ArrayBypassIdx) {
		return nil, &compiler.Error{
			Message: "Index 255 is reserved by the compiler to represent array-bypass [*]; maximum allowed index is 254",
			Meta:    &meta,
		}
	}

	idxUint8 := uint8(idxUint)
	return &idxUint8, nil
}

func arrayBypassIdxPointer() *uint8 {
	idx := src.ArrayBypassIdx
	return &idx
}

func (s *treeShapeListener) parseSinglePortAddr(
	fallbackNode string,
	expr generated.ISinglePortAddrContext,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	meta core.Meta,
) (src.PortAddr, *compiler.Error) {
	nodeName := fallbackNode
	if n := expr.PortAddrNode(); n != nil {
		nodeName = n.GetText()
	}

	return src.PortAddr{
		Node: nodeName,
		Port: expr.PortAddrPort().GetText(),
		Meta: meta,
	}, nil
}

func (s *treeShapeListener) parseConstSenderLiteral(
	lit generated.IConstLitContext,
) (src.Const, *compiler.Error) {
	meta := core.Meta{
		Text: lit.GetText(),
		Start: core.Position{
			Line:   lit.GetStart().GetLine(),
			Column: lit.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   lit.GetStop().GetLine(),
			Column: lit.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	parsedMsg, err := s.parseMessage(lit)
	if err != nil {
		return src.Const{}, err
	}

	parsedConst := src.Const{
		Value: src.ConstValue{
			Message: &parsedMsg,
		},
		Meta: meta,
	}

	switch {
	case lit.Bool_() != nil:
		parsedConst.TypeExpr.Inst = &ts.InstExpr{
			Ref: core.EntityRef{Name: "bool"},
		}
	case lit.INT() != nil:
		parsedConst.TypeExpr.Inst = &ts.InstExpr{
			Ref: core.EntityRef{Name: "int"},
		}
	case lit.FLOAT() != nil:
		parsedConst.TypeExpr.Inst = &ts.InstExpr{
			Ref: core.EntityRef{Name: "float"},
		}
	case lit.STRING() != nil:
		parsedConst.TypeExpr.Inst = &ts.InstExpr{
			Ref: core.EntityRef{Name: "string"},
		}
	case lit.UnionLit() != nil:
		parsedUnionType, err := s.parseTypeInstExpr(lit.UnionLit().TypeInstExpr())
		if err != nil {
			return src.Const{}, err
		}
		parsedConst.TypeExpr = *parsedUnionType
	}

	return parsedConst, nil
}

//nolint:gocyclo // Parsing literals requires many grammar branches.
//nolint:cyclop,funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s *treeShapeListener) parseMessage( //nolint:cyclop,funlen,gocognit,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	constVal generated.IConstLitContext,
) (src.MsgLiteral, *compiler.Error) {
	msg := src.MsgLiteral{
		Meta: core.Meta{
			Text: constVal.GetText(),
			Start: core.Position{
				Line:   constVal.GetStart().GetLine(),
				Column: constVal.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   constVal.GetStop().GetLine(),
				Column: constVal.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}

	switch {
	case constVal.Bool_() != nil:
		boolVal := constVal.Bool_().GetText()
		if boolVal != "true" && boolVal != "false" {
			return src.MsgLiteral{}, &compiler.Error{
				Message: fmt.Sprintf("Invalid boolean value %v", boolVal),
				Meta: &core.Meta{
					Text: constVal.GetText(),
					Start: core.Position{
						Line:   constVal.GetStart().GetLine(),
						Column: constVal.GetStart().GetColumn(),
					},
					Stop: core.Position{
						Line:   constVal.GetStop().GetLine(),
						Column: constVal.GetStop().GetColumn(),
					},
					Location: s.loc,
				},
			}
		}
		msg.Bool = new(boolVal == "true")
	case constVal.INT() != nil:
		parsedInt, err := strconv.ParseInt(constVal.INT().GetText(), 10, 64)
		if err != nil {
			return src.MsgLiteral{}, &compiler.Error{
				Message: err.Error(),
				Meta: &core.Meta{
					Text: constVal.GetText(),
					Start: core.Position{
						Line:   constVal.GetStart().GetLine(),
						Column: constVal.GetStart().GetColumn(),
					},
					Stop: core.Position{
						Line:   constVal.GetStop().GetLine(),
						Column: constVal.GetStop().GetColumn(),
					},
					Location: s.loc,
				},
			}
		}
		intVal := int(parsedInt)
		if constVal.MINUS() != nil {
			intVal = -intVal
		}
		msg.Int = &intVal
	case constVal.FLOAT() != nil:
		parsedFloat, err := strconv.ParseFloat(constVal.FLOAT().GetText(), 64)
		if err != nil {
			return src.MsgLiteral{}, &compiler.Error{
				Message: err.Error(),
				Meta: &core.Meta{
					Text: constVal.GetText(),
					Start: core.Position{
						Line:   constVal.GetStart().GetLine(),
						Column: constVal.GetStart().GetColumn(),
					},
					Stop: core.Position{
						Line:   constVal.GetStop().GetLine(),
						Column: constVal.GetStop().GetColumn(),
					},
					Location: s.loc,
				},
			}
		}
		if constVal.MINUS() != nil {
			parsedFloat = -parsedFloat
		}
		msg.Float = &parsedFloat
	case constVal.STRING() != nil:
		msg.Str = new(
			strings.Trim(
				strings.ReplaceAll(
					constVal.STRING().GetText(),
					"\\n",
					"\n",
				),
				"'",
			),
		)
	case constVal.UnionLit() != nil:
		parsedUnionType, err := s.parseTypeInstExpr(constVal.UnionLit().TypeInstExpr())
		if err != nil {
			return src.MsgLiteral{}, err
		}
		msg.Union = &src.UnionLiteral{
			EntityRef: parsedUnionType.Inst.Ref,
			TypeArgs:  parsedUnionType.Inst.Args,
			Tag:       constVal.UnionLit().IDENTIFIER().GetText(),
		}
		if wrapped := constVal.UnionLit().ConstLit(); wrapped != nil {
			parsedUnionData, err := s.parseMessage(wrapped)
			if err != nil {
				return src.MsgLiteral{}, err
			}
			msg.Union.Data = &src.ConstValue{
				Message: &parsedUnionData,
			}
		}
	case constVal.ListLit() != nil:
		listItems := constVal.ListLit().ListItems()
		if listItems == nil { // empty list []
			msg.List = []src.ConstValue{}
			return msg, nil
		}
		items := listItems.AllCompositeItem()
		msg.List = make([]src.ConstValue, 0, len(items))
		for _, item := range items {
			constant := src.Const{
				Meta: core.Meta{
					Text: item.GetText(),
					Start: core.Position{
						Line:   item.GetStart().GetLine(),
						Column: item.GetStart().GetLine(),
					},
					Stop: core.Position{
						Line:   item.GetStop().GetLine(),
						Column: item.GetStop().GetLine(),
					},
					Location: s.loc,
				},
			}
			if item.EntityRef() != nil {
				parsedRef, err := s.parseEntityRef(item.EntityRef())
				if err != nil {
					return src.MsgLiteral{}, err
				}
				constant.Value.Ref = &parsedRef
			} else {
				parsedConstValue, err := s.parseMessage(item.ConstLit())
				if err != nil {
					return src.MsgLiteral{}, err
				}
				constant.Value.Message = &parsedConstValue
			}
			msg.List = append(msg.List, constant.Value)
		}
	case constVal.StructLit() != nil:
		fields := constVal.StructLit().StructValueFields()
		if fields == nil { // empty struct {}
			msg.DictOrStruct = map[string]src.ConstValue{}
			return msg, nil
		}
		fieldValues := fields.AllStructValueField()
		msg.DictOrStruct = make(map[string]src.ConstValue, len(fieldValues))
		for _, field := range fieldValues {
			if field.IDENTIFIER() == nil {
				panic("field.GetText()")
			}
			name := field.IDENTIFIER().GetText()
			if field.CompositeItem().EntityRef() != nil {
				parsedRef, err := s.parseEntityRef(field.CompositeItem().EntityRef())
				if err != nil {
					return src.MsgLiteral{}, err
				}
				msg.DictOrStruct[name] = src.ConstValue{
					Ref: &parsedRef,
				}
			} else {
				value, err := s.parseMessage(field.CompositeItem().ConstLit())
				if err != nil {
					return src.MsgLiteral{}, err
				}
				msg.DictOrStruct[name] = src.ConstValue{
					Message: &value,
				}
			}
		}
	default:
		panic("unknown const: " + constVal.GetText())
	}

	return msg, nil
}

// parseCompilerDirectives preserves directive order for semantic analysis.
func (s *treeShapeListener) parseCompilerDirectives(
	actx generated.ICompilerDirectivesContext,
) (src.Directives, *compiler.Error) {
	if actx == nil {
		return nil, nil
	}

	directives := actx.AllCompilerDirective()
	result := make(src.Directives, 0, len(directives))
	for _, directive := range directives {
		parsed, err := s.parseCompilerDirective(directive)
		if err != nil {
			return nil, err
		}
		result = append(result, parsed)
	}

	return result, nil
}

// parseCompilerDirective builds the typed AST variant for one known directive.
func (s *treeShapeListener) parseCompilerDirective(
	directive generated.ICompilerDirectiveContext,
) (src.Directive, *compiler.Error) {
	meta := core.Meta{
		Text: directive.GetText(),
		Start: core.Position{
			Line:   directive.GetStart().GetLine(),
			Column: directive.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   directive.GetStop().GetLine(),
			Column: directive.GetStop().GetColumn(),
		},
		Location: s.loc,
	}
	name := directive.IDENTIFIER().GetText()
	arg := directive.CompilerDirectiveArg()

	switch src.DirectiveKind(name) {
	case src.DirectiveKindExtern:
		ref, err := s.parseDirectiveRef(name, arg, &meta)
		if err != nil {
			return src.Directive{}, err
		}
		return src.Directive{
			Extern: &src.ExternDirective{Ref: ref.Name},
			Meta:   meta,
		}, nil
	case src.DirectiveKindBind:
		ref, err := s.parseDirectiveRef(name, arg, &meta)
		if err != nil {
			return src.Directive{}, err
		}
		return src.Directive{
			Bind: &src.BindDirective{ConstRef: ref},
			Meta: meta,
		}, nil
	case src.DirectiveKindAutoports:
		if arg != nil {
			return src.Directive{}, &compiler.Error{
				Message: "#autoports does not accept an argument",
				Meta:    &meta,
			}
		}
		return src.Directive{
			Autoports: &src.AutoportsDirective{},
			Meta:      meta,
		}, nil
	case src.DirectiveKindBindType:
		if arg == nil {
			return src.Directive{}, &compiler.Error{
				Message: "#bind_type requires a type expression",
				Meta:    &meta,
			}
		}
		typeExpr, err := s.parseTypeExpr(arg.TypeExpr())
		if err != nil {
			return src.Directive{}, err
		}
		return src.Directive{
			BindType: &src.BindTypeDirective{TypeExpr: typeExpr},
			Meta:     meta,
		}, nil
	default:
		return src.Directive{}, &compiler.Error{
			Message: "unknown compiler directive #" + name,
			Meta:    &meta,
		}
	}
}

// parseDirectiveRef parses the local identifier accepted by #extern and #bind.
func (s *treeShapeListener) parseDirectiveRef(
	name string,
	arg generated.ICompilerDirectiveArgContext,
	directiveMeta *core.Meta,
) (core.EntityRef, *compiler.Error) {
	if arg == nil {
		return core.EntityRef{}, &compiler.Error{
			Message: "#" + name + " requires an identifier argument",
			Meta:    directiveMeta,
		}
	}

	typeExpr := arg.TypeExpr()
	instExpr := typeExpr.TypeInstExpr()
	if instExpr == nil || instExpr.TypeArgs() != nil || instExpr.EntityRef().LocalEntityRef() == nil {
		return core.EntityRef{}, &compiler.Error{
			Message: "#" + name + " requires an identifier argument",
			Meta:    directiveMeta,
		}
	}

	ref, err := s.parseEntityRef(instExpr.EntityRef())
	if err != nil {
		return core.EntityRef{}, err
	}
	ref.Meta = s.getTypeExprMeta(typeExpr)

	return ref, nil
}

func (s *treeShapeListener) parseTypeDef(
	actx generated.ITypeDefContext,
) (src.Entity, *compiler.Error) {
	if actx == nil {
		panic("internal invariant violated: missing type definition context")
	}

	var body *ts.Expr
	if expr := actx.TypeExpr(); expr != nil {
		typeExpr, err := s.parseTypeExpr(expr)
		if err != nil {
			return src.Entity{}, err
		}
		body = &typeExpr
	}

	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	v, err := s.parseTypeParams(actx.TypeParams())
	if err != nil {
		return src.Entity{}, err
	}

	return src.Entity{
		Kind: src.TypeEntity,
		Type: ts.Def{
			Params:   v.Params,
			BodyExpr: body,
			// CanBeUsedForRecursiveDefinitions: body == nil,
			Meta: core.Meta{
				Text: actx.GetText(),
				Start: core.Position{
					Line:   actx.GetStart().GetLine(),
					Column: actx.GetStart().GetColumn(),
				},
				Stop: core.Position{
					Line:   actx.GetStop().GetLine(),
					Column: actx.GetStop().GetColumn(),
				},
				Location: s.loc,
			},
		},
	}, nil
}

func (s *treeShapeListener) parseConstDef(
	actx generated.IConstDefContext,
) (src.Entity, *compiler.Error) {
	if actx == nil {
		panic("internal invariant violated: missing const definition context")
	}

	constLit := actx.ConstLit()
	entityRef := actx.EntityRef()

	if constLit == nil && entityRef == nil {
		panic("constVal == nil && entityRef == nil")
	}

	meta := core.Meta{
		Text: actx.GetText(),
		Start: core.Position{
			Line:   actx.GetStart().GetLine(),
			Column: actx.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   actx.GetStop().GetLine(),
			Column: actx.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	parsedTypeExpr, err := s.parseTypeExpr(actx.TypeExpr())
	if err != nil {
		return src.Entity{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &meta,
		}
	}

	parsedConst := src.Const{
		TypeExpr: parsedTypeExpr,
		Meta:     meta,
	}

	if entityRef != nil {
		parsedRef, err := s.parseEntityRef(entityRef)
		if err != nil {
			return src.Entity{}, &compiler.Error{
				Message: err.Error(),
				Meta:    &meta,
			}
		}
		parsedConst.Value.Ref = &parsedRef
		return src.Entity{
			Kind:  src.ConstEntity,
			Const: parsedConst,
		}, nil
	}

	parsedMsgLit, err := s.parseMessage(constLit)
	if err != nil {
		return src.Entity{}, &compiler.Error{
			Message: err.Error(),
			Meta:    &meta,
		}
	}

	parsedConst = src.Const{
		TypeExpr: parsedTypeExpr,
		Value: src.ConstValue{
			Message: &parsedMsgLit,
		},
		Meta: meta,
	}

	return src.Entity{
		Kind:  src.ConstEntity,
		Const: parsedConst,
	}, nil
}

func (s *treeShapeListener) parseCompDef(
	actx generated.ICompDefContext,
) (src.Component, *compiler.Error) {
	if actx == nil {
		panic("internal invariant violated: missing component definition context")
	}

	ifaceDef := actx.InterfaceDef()
	if ifaceDef == nil {
		panic("internal invariant violated: missing component interface definition")
	}

	parsedInterfaceDef, err := s.parseInterfaceDef(ifaceDef)
	if err != nil {
		return src.Component{}, err
	}

	body := actx.CompBody()

	meta := core.Meta{
		Text: actx.GetText(),
		Start: core.Position{
			Line:   actx.GetStart().GetLine(),
			Column: actx.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   actx.GetStop().GetLine(),
			Column: actx.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	if body == nil {
		return src.Component{
			Interface: parsedInterfaceDef,
			Meta:      meta,
		}, nil
	}

	parsedConnections := []src.Connection{}
	connections := body.ConnDefList()
	if connections != nil {
		parsedNet, err := s.parseConnections(connections)
		if err != nil {
			return src.Component{}, err
		}
		parsedConnections = parsedNet
	}

	nodesDef := body.CompNodesDef()
	if nodesDef == nil {
		return src.Component{
			Interface: parsedInterfaceDef,
			Net:       parsedConnections,
			Meta:      meta,
		}, nil
	}

	parsedNodes, err := s.parseNodes(nodesDef.CompNodesDefBody(), true)
	if err != nil {
		return src.Component{}, err
	}

	return src.Component{
		Interface: parsedInterfaceDef,
		Nodes:     parsedNodes,
		Net:       parsedConnections,
		Meta:      meta,
	}, nil
}

func (s *treeShapeListener) parseConnections(actx generated.IConnDefListContext) ([]src.Connection, *compiler.Error) {
	allConnDefs := actx.AllConnDef()
	parsedConns := make([]src.Connection, 0, len(allConnDefs))

	for _, connDef := range allConnDefs {
		parsedConnection, err := s.parseConnection(connDef)
		if err != nil {
			return nil, err
		}
		parsedConns = append(parsedConns, parsedConnection)
	}

	return parsedConns, nil
}

func (s *treeShapeListener) parseConnection(connDef generated.IConnDefContext) (src.Connection, *compiler.Error) {
	meta := core.Meta{
		Text: connDef.GetText(),
		Start: core.Position{
			Line:   connDef.GetStart().GetLine(),
			Column: connDef.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   connDef.GetStop().GetLine(),
			Column: connDef.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	return s.parseConnDef(connDef, meta)
}

func (s *treeShapeListener) parseConnDef(
	actx generated.IConnDefContext,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	meta core.Meta,
) (src.Connection, *compiler.Error) {
	if actx == nil {
		return src.Connection{}, &compiler.Error{
			Message: "missing connection definition",
			Meta:    &meta,
		}
	}

	parsedSenderSide, err := s.parseSenderSide(actx.SenderSide())
	if err != nil {
		return src.Connection{}, err
	}

	parsedReceiverSide, err := s.parseReceiverSide(actx.ReceiverSide())
	if err != nil {
		return src.Connection{}, err
	}

	return src.Connection{
		Senders:   parsedSenderSide,
		Receivers: parsedReceiverSide,
		Meta:      meta,
	}, nil
}

func (s *treeShapeListener) parseSenderSide(
	actx generated.ISenderSideContext,
) ([]src.ConnectionSender, *compiler.Error) {
	if actx == nil {
		return nil, &compiler.Error{
			Message: "missing sender side",
			Meta: &core.Meta{
				Location: s.loc,
			},
		}
	}

	singleSender := actx.SingleSenderSide()
	mulSenders := actx.MultipleSenderSide()

	meta := core.Meta{
		Text: actx.GetText(),
		Start: core.Position{
			Line:   actx.GetStart().GetLine(),
			Column: actx.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   actx.GetStop().GetLine(),
			Column: actx.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	if singleSender == nil && mulSenders == nil {
		return nil, &compiler.Error{
			Message: "Connection must have at least one sender side",
			Meta:    &meta,
		}
	}

	toParse := []generated.ISingleSenderSideContext{}
	if singleSender != nil {
		toParse = append(toParse, singleSender)
	} else {
		toParse = mulSenders.AllSingleSenderSide()
		if len(toParse) == 1 {
			return nil, &compiler.Error{
				Message: "Multiple sender expression must contain at least two senders",
				Meta:    &meta,
			}
		}
	}

	parsedSenders := []src.ConnectionSender{}
	for _, senderSide := range toParse {
		parsedSide, err := s.parseSingleSender(senderSide)
		if err != nil {
			return nil, err
		}
		parsedSenders = append(parsedSenders, parsedSide)
	}

	return parsedSenders, nil
}

func (s *treeShapeListener) parseSingleReceiverSide(
	actx generated.ISingleReceiverSideContext,
) (src.ConnectionReceiver, *compiler.Error) {
	portAddr := actx.PortAddr()
	chainedConn := actx.ChainedNormConn()

	meta := core.Meta{
		Text: actx.GetText(),
		Start: core.Position{
			Line:   actx.GetStart().GetLine(),
			Column: actx.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   actx.GetStop().GetLine(),
			Column: actx.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	switch {
	case chainedConn != nil:
		return s.parseChainedConnExpr(chainedConn, meta)
	case portAddr != nil:
		return s.parsePortAddrReceiver(portAddr)
	default:
		return src.ConnectionReceiver{}, &compiler.Error{
			Message: "missing receiver side",
			Meta:    &meta,
		}
	}
}

func (s *treeShapeListener) parseChainedConnExpr(
	actx generated.IChainedNormConnContext,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	connMeta core.Meta,
) (src.ConnectionReceiver, *compiler.Error) {
	parsedConn, err := s.parseConnDef(actx.ConnDef(), connMeta)
	if err != nil {
		return src.ConnectionReceiver{}, err
	}

	return src.ConnectionReceiver{
		ChainedConnection: &parsedConn,
		Meta:              connMeta,
	}, nil
}

func (s *treeShapeListener) parseReceiverSide(
	actx generated.IReceiverSideContext,
) ([]src.ConnectionReceiver, *compiler.Error) {
	if actx == nil {
		return nil, &compiler.Error{
			Message: "missing receiver side",
			Meta: &core.Meta{
				Location: s.loc,
			},
		}
	}

	singleReceiverSide := actx.SingleReceiverSide()
	multipleReceiverSide := actx.MultipleReceiverSide()

	meta := core.Meta{
		Text: actx.GetText(),
		Start: core.Position{
			Line:   actx.GetStart().GetLine(),
			Column: actx.GetStart().GetColumn(),
		},
		Stop: core.Position{
			Line:   actx.GetStop().GetLine(),
			Column: actx.GetStop().GetColumn(),
		},
		Location: s.loc,
	}

	switch {
	case singleReceiverSide != nil:
		parsedSingleReceiver, err := s.parseSingleReceiverSide(singleReceiverSide)
		if err != nil {
			return nil, err
		}
		return []src.ConnectionReceiver{parsedSingleReceiver}, nil
	case multipleReceiverSide != nil:
		return s.parseMultipleReceiverSides(multipleReceiverSide)
	default:
		return nil, &compiler.Error{
			Message: "missing receiver side",
			Meta:    &meta,
		}
	}
}

func (s *treeShapeListener) parseMultipleReceiverSides(
	multipleSides generated.IMultipleReceiverSideContext,
) (
	[]src.ConnectionReceiver,
	*compiler.Error,
) {
	allSingleReceiverSides := multipleSides.AllSingleReceiverSide()
	parsedReceivers := make([]src.ConnectionReceiver, 0, len(allSingleReceiverSides))

	for _, receiverSide := range allSingleReceiverSides {
		parsedReceiver, err := s.parseSingleReceiverSide(receiverSide)
		if err != nil {
			return nil, err
		}
		parsedReceivers = append(parsedReceivers, parsedReceiver)
	}

	return parsedReceivers, nil
}

//nolint:cyclop,funlen,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s *treeShapeListener) parseSingleSender(
	senderSide generated.ISingleSenderSideContext,
) (src.ConnectionSender, *compiler.Error) {
	structSelectors := senderSide.StructSelectors()
	portSender := senderSide.PortAddr()
	constRefSender := senderSide.SenderConstRef()
	constLitSender := senderSide.ConstLit()

	if portSender == nil &&
		constRefSender == nil &&
		constLitSender == nil &&
		structSelectors == nil {
		return src.ConnectionSender{}, &compiler.Error{
			Message: "Sender side is missing in connection",
			Meta: &core.Meta{
				Text: senderSide.GetText(),
				Start: core.Position{
					Line:   senderSide.GetStart().GetLine(),
					Column: senderSide.GetStart().GetColumn(),
				},
				Stop: core.Position{
					Line:   senderSide.GetStop().GetLine(),
					Column: senderSide.GetStop().GetColumn(),
				},
				Location: s.loc,
			},
		}
	}

	var senderSidePortAddr *src.PortAddr
	if portSender != nil {
		parsedPortAddr, err := s.parsePortAddr(portSender, "in")
		if err != nil {
			return src.ConnectionSender{}, err
		}
		senderSidePortAddr = &parsedPortAddr
	}

	var constant *src.Const
	if constRefSender != nil {
		parsedEntityRef, err := s.parseEntityRef(constRefSender.EntityRef())
		if err != nil {
			return src.ConnectionSender{}, err
		}
		constant = &src.Const{
			Value: src.ConstValue{
				Ref: &parsedEntityRef,
			},
		}
	}

	if constLitSender != nil {
		parsedConstSender, err := s.parseConstSenderLiteral(constLitSender)
		if err != nil {
			return src.ConnectionSender{}, err
		}
		constant = &parsedConstSender
	}

	var senderSelectors []string
	if structSelectors != nil {
		for _, id := range structSelectors.AllIDENTIFIER() {
			senderSelectors = append(senderSelectors, id.GetText())
		}
	}

	parsedSender := src.ConnectionSender{
		PortAddr:       senderSidePortAddr,
		Const:          constant,
		StructSelector: senderSelectors,
		Meta: core.Meta{
			Text: senderSide.GetText(),
			Start: core.Position{
				Line:   senderSide.GetStart().GetLine(),
				Column: senderSide.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   senderSide.GetStop().GetLine(),
				Column: senderSide.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}

	return parsedSender, nil
}

func (s *treeShapeListener) parsePortAddrReceiver(
	singleReceiver generated.IPortAddrContext,
) (
	src.ConnectionReceiver,
	*compiler.Error,
) {
	portAddr, err := s.parsePortAddr(singleReceiver, "out")
	if err != nil {
		return src.ConnectionReceiver{}, err
	}

	return src.ConnectionReceiver{
		PortAddr: &portAddr,
		Meta: core.Meta{
			Text: singleReceiver.GetText(),
			Start: core.Position{
				Line:   singleReceiver.GetStart().GetLine(),
				Column: singleReceiver.GetStart().GetColumn(),
			},
			Stop: core.Position{
				Line:   singleReceiver.GetStop().GetLine(),
				Column: singleReceiver.GetStop().GetColumn(),
			},
			Location: s.loc,
		},
	}, nil
}
