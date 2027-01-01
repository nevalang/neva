package funcs_test

import (
	"go/ast"
	"go/types"
)

// --- Rule: missing-causes ---

type funcDeclBody struct {
	fn   *types.Func
	body *ast.BlockStmt
}

// collectFuncsReceivingInput computes the set of package-local functions that
// receive at least one OrderedMsg from a runtime inport (directly or via
// another package-local helper). Returned function literals (such as Create's
// returned handler closure) are excluded from the enclosing function's own
// receive set.
func collectFuncsReceivingInput(files []*ast.File, info *types.Info) map[*types.Func]bool {
	decls := collectFuncDeclBodies(files, info)
	receives := make(map[*types.Func]bool)

	for _, entry := range decls {
		if bodyHasDirectReceive(entry.body, info) {
			receives[entry.fn] = true
		}
	}

	// Propagate through package-local helper calls until fixed point.
	for propagateReceivingFuncs(decls, info, receives) {
	}

	return receives
}

func collectFuncDeclBodies(files []*ast.File, info *types.Info) []funcDeclBody {
	var decls []funcDeclBody
	for _, file := range files {
		for _, decl := range file.Decls {
			funcDecl, ok := decl.(*ast.FuncDecl)
			if !ok || funcDecl.Body == nil {
				continue
			}
			fn, ok := info.Defs[funcDecl.Name].(*types.Func)
			if !ok {
				continue
			}
			decls = append(decls, funcDeclBody{fn: fn, body: funcDecl.Body})
		}
	}
	return decls
}

func propagateReceivingFuncs(
	decls []funcDeclBody,
	info *types.Info,
	receives map[*types.Func]bool,
) bool {
	changed := false
	for _, entry := range decls {
		if receives[entry.fn] {
			continue
		}
		if bodyCallsAny(entry.body, info, receives) {
			receives[entry.fn] = true
			changed = true
		}
	}
	return changed
}

func (a *analyzerCtx) checkMissingCauses(file *ast.File) {
	for _, decl := range file.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok || funcDecl.Body == nil {
			continue
		}
		a.checkMissingCausesInFunc(funcDecl.Type, funcDecl.Body, false)
	}
}

func (a *analyzerCtx) checkMissingCausesInFunc(
	funcType *ast.FuncType,
	body *ast.BlockStmt,
	parentHasInput bool,
) {
	hasInput := parentHasInput ||
		hasOrderedMsgParam(funcType, a.info) ||
		bodyHasDirectReceive(body, a.info) ||
		bodyCallsAny(body, a.info, a.funcReceivesInput)

	returnedLiterals := collectReturnedFuncLiterals(body)

	ast.Inspect(body, func(node ast.Node) bool {
		if lit, isFuncLit := node.(*ast.FuncLit); isFuncLit {
			nestedParentHasInput := hasInput
			if returnedLiterals[lit] {
				nestedParentHasInput = false
			}
			a.checkMissingCausesInFunc(lit.Type, lit.Body, nestedParentHasInput)
			return false
		}

		if !hasInput {
			return true
		}

		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		if methodName, missing := a.isMissingCausesSendCall(call); missing {
			a.report(
				call.Pos(),
				ruleMissingCauses,
				methodName+" called with 0 causes in function that receives input; pass received OrderedMsg causes",
			)
		}
		return true
	})
}

func (a *analyzerCtx) isMissingCausesSendCall(call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Send" && sel.Sel.Name != "SendAll") {
		return "", false
	}
	if !a.isRuntimeOutportType(a.info.TypeOf(sel.X)) {
		return "", false
	}

	fn := a.calledFunc(call)
	if fn == nil {
		return "", false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || !sig.Variadic() || sig.Params().Len() < 2 {
		return "", false
	}

	fixedArgs := sig.Params().Len() - 1
	if len(call.Args) > fixedArgs {
		return "", false
	}

	// SingleOutport.Send(ctx, orderedMsg) and ArrayOutport.SendAll(ctx, orderedMsg)
	// forward an OrderedMsg directly; runtime.newOrderedMsg automatically uses it
	// as the sole cause when no explicit causes are passed.
	msgArg := call.Args[fixedArgs-1]
	if isOrderedMsgType(a.info.TypeOf(msgArg)) {
		return "", false
	}

	return sel.Sel.Name, true
}

func collectReturnedFuncLiterals(body *ast.BlockStmt) map[*ast.FuncLit]bool {
	returned := make(map[*ast.FuncLit]bool)
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isFuncLit := node.(*ast.FuncLit); isFuncLit {
			return false
		}
		ret, ok := node.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, res := range ret.Results {
			if lit, ok := unwrapParens(res).(*ast.FuncLit); ok {
				returned[lit] = true
			}
		}
		return true
	})
	return returned
}

func bodyHasDirectReceive(body *ast.BlockStmt, info *types.Info) bool {
	returnedLiterals := collectReturnedFuncLiterals(body)
	found := false

	ast.Inspect(body, func(node ast.Node) bool {
		if found {
			return false
		}
		if lit, isFuncLit := node.(*ast.FuncLit); isFuncLit && returnedLiterals[lit] {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if isDirectReceiveCall(call, info) {
			found = true
			return false
		}
		return true
	})

	return found
}

func bodyCallsAny(body *ast.BlockStmt, info *types.Info, targets map[*types.Func]bool) bool {
	if len(targets) == 0 {
		return false
	}
	returnedLiterals := collectReturnedFuncLiterals(body)
	found := false

	ast.Inspect(body, func(node ast.Node) bool {
		if found {
			return false
		}
		if lit, isFuncLit := node.(*ast.FuncLit); isFuncLit && returnedLiterals[lit] {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if fn := calledFuncWithInfo(call, info); fn != nil && targets[fn] {
			found = true
			return false
		}
		return true
	})

	return found
}

func isDirectReceiveCall(call *ast.CallExpr, info *types.Info) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		switch sel.Sel.Name {
		case "Receive", "ReceiveAll", "Select":
			if isRuntimeInportType(info.TypeOf(sel.X)) {
				return true
			}
		}
	}

	fn := calledFuncWithInfo(call, info)
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	for res := range sig.Results().Variables() {
		if isOrderedOrSelectedMsgType(res.Type()) {
			return true
		}
	}
	return false
}

func hasOrderedMsgParam(funcType *ast.FuncType, info *types.Info) bool {
	if funcType == nil || funcType.Params == nil {
		return false
	}
	for _, field := range funcType.Params.List {
		if isOrderedOrSelectedMsgType(info.TypeOf(field.Type)) {
			return true
		}
	}
	return false
}

func isRuntimeInportType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	named, ok := typ.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	if named.Obj().Pkg().Path() != runtimePkgPath {
		return false
	}
	name := named.Obj().Name()
	return name == "SingleInport" || name == "ArrayInport"
}

func isOrderedMsgType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	named, ok := typ.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == runtimePkgPath && named.Obj().Name() == "OrderedMsg"
}

func isOrderedOrSelectedMsgType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	for {
		switch wrapped := typ.(type) {
		case *types.Pointer:
			typ = wrapped.Elem()
		case *types.Slice:
			typ = wrapped.Elem()
		default:
			named, ok := typ.(*types.Named)
			if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
				return false
			}
			if named.Obj().Pkg().Path() != runtimePkgPath {
				return false
			}
			name := named.Obj().Name()
			return name == "OrderedMsg" || name == "SelectedMsg"
		}
	}
}

func calledFuncWithInfo(call *ast.CallExpr, info *types.Info) *types.Func {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if fn, ok := info.Uses[fun].(*types.Func); ok {
			return fn
		}
		return nil
	case *ast.SelectorExpr:
		if sel, ok := info.Selections[fun]; ok {
			if fn, ok := sel.Obj().(*types.Func); ok {
				return fn
			}
			return nil
		}
		if fn, ok := info.Uses[fun.Sel].(*types.Func); ok {
			return fn
		}
		return nil
	default:
		return nil
	}
}
