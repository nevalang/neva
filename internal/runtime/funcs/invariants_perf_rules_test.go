package funcs_test

import (
	"go/ast"
	"go/constant"
	"go/types"
	"path/filepath"
	"strings"
)

// --- Rule A: reslice-without-clear ---

type sliceRefKey struct {
	base  types.Object
	field types.Object
}

func (a *analyzerCtx) checkResliceWithoutClear(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.BlockStmt:
			a.checkResliceInStmtList(typed.List)
		case *ast.CaseClause:
			a.checkResliceInStmtList(typed.Body)
		case *ast.CommClause:
			a.checkResliceInStmtList(typed.Body)
		}
		return true
	})
}

func (a *analyzerCtx) checkResliceInStmtList(stmts []ast.Stmt) {
	cleared := make(map[sliceRefKey]bool)

	for _, stmt := range stmts {
		if a.recordClearCall(stmt, cleared) {
			continue
		}
		if assign, ok := stmt.(*ast.AssignStmt); ok {
			a.checkResliceAssign(assign, cleared)
			continue
		}
		if isCompoundStmt(stmt) {
			clear(cleared)
		}
	}
}

func (a *analyzerCtx) recordClearCall(stmt ast.Stmt, cleared map[sliceRefKey]bool) bool {
	exprStmt, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := exprStmt.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	ident, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := a.info.Uses[ident].(*types.Builtin)
	if !ok || builtin.Name() != "clear" {
		return false
	}
	if key, ok := a.sliceRefKeyOf(call.Args[0]); ok {
		cleared[key] = true
	}
	return true
}

func (a *analyzerCtx) checkResliceAssign(assign *ast.AssignStmt, cleared map[sliceRefKey]bool) {
	for _, rhs := range assign.Rhs {
		a.checkResliceExpr(rhs, cleared)
	}
	for _, lhs := range assign.Lhs {
		if idx, ok := lhs.(*ast.IndexExpr); ok {
			if key, ok := a.sliceRefKeyOf(idx.X); ok {
				delete(cleared, key)
			}
			continue
		}
		if key, ok := a.sliceRefKeyOf(lhs); ok {
			delete(cleared, key)
		}
	}
}

func (a *analyzerCtx) checkResliceExpr(expr ast.Expr, cleared map[sliceRefKey]bool) {
	sliceExpr, ok := unwrapParens(expr).(*ast.SliceExpr)
	if !ok || !a.isZeroLenReslice(sliceExpr) {
		return
	}
	typ := a.info.TypeOf(sliceExpr.X)
	if typ == nil {
		return
	}
	sliceType, ok := typ.Underlying().(*types.Slice)
	if !ok {
		return
	}
	if !containsPointer(sliceType.Elem(), make(map[types.Type]bool)) {
		return
	}
	if key, ok := a.sliceRefKeyOf(sliceExpr.X); ok && cleared[key] {
		return
	}
	a.report(
		sliceExpr.Pos(),
		ruleResliceWithoutClear,
		"reslicing pointer-containing slice to [:0] without clear(s) retains references in the backing array",
	)
}

func (a *analyzerCtx) isZeroLenReslice(sliceExpr *ast.SliceExpr) bool {
	if sliceExpr.High == nil || !a.isZeroIntExpr(sliceExpr.High) {
		return false
	}
	return sliceExpr.Low == nil || a.isZeroIntExpr(sliceExpr.Low)
}

func (a *analyzerCtx) isZeroIntExpr(expr ast.Expr) bool {
	tv, ok := a.info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return false
	}
	val, exact := constant.Int64Val(tv.Value)
	return exact && val == 0
}

func (a *analyzerCtx) sliceRefKeyOf(expr ast.Expr) (sliceRefKey, bool) {
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if obj := a.info.ObjectOf(typed); obj != nil {
			return sliceRefKey{base: obj}, true
		}
	case *ast.SelectorExpr:
		baseIdent, ok := unwrapParens(typed.X).(*ast.Ident)
		if !ok {
			return sliceRefKey{}, false
		}
		baseObj := a.info.ObjectOf(baseIdent)
		fieldObj := a.info.ObjectOf(typed.Sel)
		if baseObj != nil && fieldObj != nil {
			return sliceRefKey{base: baseObj, field: fieldObj}, true
		}
	}
	return sliceRefKey{}, false
}

func containsPointer(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true

	switch underlying := typ.Underlying().(type) {
	case *types.Pointer, *types.Interface, *types.Map, *types.Slice, *types.Chan, *types.Signature:
		return true
	case *types.Basic:
		kind := underlying.Kind()
		return kind == types.String || kind == types.UnsafePointer
	case *types.Array:
		return underlying.Len() > 0 && containsPointer(underlying.Elem(), seen)
	case *types.Struct:
		for field := range underlying.Fields() {
			if containsPointer(field.Type(), seen) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func isCompoundStmt(stmt ast.Stmt) bool {
	switch stmt.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.BlockStmt:
		return true
	default:
		return false
	}
}

func unwrapParens(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = paren.X
	}
}

// --- Rule B: no-fmt-sprint-hot-path ---

func (a *analyzerCtx) checkNoFmtSprintHotPath(file *ast.File) {
	for _, decl := range file.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok || funcDecl.Body == nil {
			continue
		}
		if isStringerOrErrorMethod(funcDecl) {
			continue
		}
		a.walkHotPathNode(funcDecl.Body, false)
	}
}

func isStringerOrErrorMethod(decl *ast.FuncDecl) bool {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return false
	}
	name := decl.Name.Name
	if name != "String" && name != "Error" {
		return false
	}
	if decl.Type.Params != nil && len(decl.Type.Params.List) != 0 {
		return false
	}
	if decl.Type.Results == nil || len(decl.Type.Results.List) != 1 {
		return false
	}
	resIdent, ok := decl.Type.Results.List[0].Type.(*ast.Ident)
	return ok && resIdent.Name == "string"
}

func (a *analyzerCtx) walkHotPathNode(node ast.Node, inColdContext bool) {
	if node == nil {
		return
	}
	ast.Inspect(node, func(cur ast.Node) bool {
		call, ok := cur.(*ast.CallExpr)
		if !ok {
			return true
		}
		if a.isColdFormatCall(call) {
			for _, arg := range call.Args {
				a.walkHotPathNode(arg, true)
			}
			return false
		}
		if !inColdContext && a.isFmtSprintCall(call) {
			a.report(
				call.Pos(),
				ruleNoFmtSprintHotPath,
				"fmt.Sprint* on runtime hot path allocates and uses reflection; use strconv/strings or defer formatting to error/String() paths",
			)
		}
		return true
	})
}

func (a *analyzerCtx) isBuiltinPanic(call *ast.CallExpr) bool {
	ident, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := a.info.Uses[ident].(*types.Builtin)
	return ok && builtin.Name() == "panic"
}

func (a *analyzerCtx) isColdFormatCall(call *ast.CallExpr) bool {
	if a.isBuiltinPanic(call) {
		return true
	}
	fn := a.calledFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "errors":
		return fn.Name() == "New"
	case messagesPkgPath:
		return strings.HasPrefix(fn.Name(), "NewError")
	case funcsPkgPath:
		return strings.Contains(strings.ToLower(fn.Name()), "err")
	default:
		return false
	}
}

func (a *analyzerCtx) isFmtSprintCall(call *ast.CallExpr) bool {
	fn := a.calledFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
		return false
	}
	switch fn.Name() {
	case "Sprint", "Sprintf", "Sprintln":
		return true
	default:
		return false
	}
}

// --- Rule C: no-reflect ---

func (a *analyzerCtx) checkNoReflect(file *ast.File) {
	fileName := filepath.Base(a.fset.Position(file.Package).Filename)
	if fileName == "reflection.go" || fileName == "reflection_test.go" {
		return
	}
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, `"`) == "reflect" {
			a.report(
				imp.Pos(),
				ruleNoReflect,
				"reflect package is forbidden in internal/runtime/funcs and internal/runtime/messages",
			)
		}
	}
}
