package funcs_test

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	ruleErrPortType          = "err-port-type"
	ruleNoBlockingWithoutCtx = "no-blocking-without-ctx"
	ruleImmutableMessages    = "immutable-messages"
	ruleNoResAndErrSamePath  = "no-res-and-err-same-branch"
	ruleResliceWithoutClear  = "reslice-without-clear"
	ruleNoFmtSprintHotPath   = "no-fmt-sprint-hot-path"
	ruleNoReflect            = "no-reflect"
	ruleMissingCauses        = "missing-causes"

	messagesPkgPath = "github.com/nevalang/neva/internal/runtime/messages"
	runtimePkgPath  = "github.com/nevalang/neva/internal/runtime"
	funcsPkgPath    = "github.com/nevalang/neva/internal/runtime/funcs"
)

// violation represents a single static-analysis finding in internal/runtime/funcs.
type violation struct {
	file    string
	rule    string
	message string
	line    int
}

func (v violation) String() string {
	return fmt.Sprintf("%s:%d [%s] %s", v.file, v.line, v.rule, v.message)
}

type localImporter struct {
	fallback types.Importer
	pkgs     map[string]*types.Package
	mu       sync.Mutex
}

func (l *localImporter) Import(path string) (*types.Package, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if pkg, ok := l.pkgs[path]; ok {
		return pkg, nil
	}
	pkg, err := l.fallback.Import(path)
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", path, err)
	}
	l.pkgs[path] = pkg
	return pkg, nil
}

type checkedPkg struct {
	pkg   *types.Package
	fset  *token.FileSet
	info  *types.Info
	files []*ast.File
}

type cachedDeps struct {
	imp      *localImporter
	err      error
	messages checkedPkg
	runtime  checkedPkg
}

var (
	runtimeDepsOnce sync.Once
	runtimeDeps     cachedDeps
)

// loadRuntimeDeps parses and type-checks internal/runtime/messages and
// internal/runtime once per test binary and shares a single stdlib importer
// cache so identical stdlib types (such as context.Context) have the same
// *types.Package identity across packages and parallel test snippets.
func loadRuntimeDeps() (*cachedDeps, error) {
	runtimeDepsOnce.Do(func() {
		imp := &localImporter{
			fallback: importer.Default(),
			pkgs:     make(map[string]*types.Package),
		}

		msgPkg, msgFset, msgFiles, msgInfo, err := typeCheckDir("../messages", messagesPkgPath, imp)
		if err != nil {
			runtimeDeps.err = fmt.Errorf("type-check messages: %w", err)
			return
		}
		imp.pkgs[messagesPkgPath] = msgPkg
		runtimeDeps.messages = checkedPkg{
			pkg:   msgPkg,
			fset:  msgFset,
			files: msgFiles,
			info:  msgInfo,
		}

		rtPkg, rtFset, rtFiles, rtInfo, err := typeCheckDir("..", runtimePkgPath, imp)
		if err != nil {
			runtimeDeps.err = fmt.Errorf("type-check runtime: %w", err)
			return
		}
		imp.pkgs[runtimePkgPath] = rtPkg
		runtimeDeps.runtime = checkedPkg{
			pkg:   rtPkg,
			fset:  rtFset,
			files: rtFiles,
			info:  rtInfo,
		}
		runtimeDeps.imp = imp
	})

	return &runtimeDeps, runtimeDeps.err
}

func typeCheckDir(
	dir string,
	pkgPath string,
	imp types.Importer,
) (*types.Package, *token.FileSet, []*ast.File, *types.Info, error) {
	buildPkg, err := build.Default.ImportDir(dir, 0)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("import dir %s: %w", dir, err)
	}

	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(buildPkg.GoFiles))
	for _, name := range buildPkg.GoFiles {
		fullPath := filepath.Join(dir, name)
		file, parseErr := parser.ParseFile(fset, fullPath, nil, 0)
		if parseErr != nil {
			return nil, nil, nil, nil, fmt.Errorf("parse %s: %w", fullPath, parseErr)
		}
		files = append(files, file)
	}

	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	conf := types.Config{Importer: imp}
	pkg, err := conf.Check(pkgPath, fset, files, info)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("type-check %s: %w", pkgPath, err)
	}

	return pkg, fset, files, info, nil
}

func analyzeRuntimePackages(funcsDir string) ([]violation, error) {
	deps, err := loadRuntimeDeps()
	if err != nil {
		return nil, err
	}

	_, funcsFset, funcsFiles, funcsInfo, err := typeCheckDir(funcsDir, funcsPkgPath, deps.imp)
	if err != nil {
		return nil, err
	}

	rtViolations := runRulesForPkg(runtimePkgPath, "runtime", deps.runtime.fset, deps.runtime.files, deps.runtime.info)
	msgViolations := runRulesForPkg(messagesPkgPath, "messages", deps.messages.fset, deps.messages.files, deps.messages.info)
	funcsViolations := runRulesForPkg(funcsPkgPath, "funcs", funcsFset, funcsFiles, funcsInfo)

	all := make([]violation, 0, len(rtViolations)+len(msgViolations)+len(funcsViolations))
	all = append(all, rtViolations...)
	all = append(all, msgViolations...)
	all = append(all, funcsViolations...)

	sortViolations(all)
	return all, nil
}

func analyzeSnippetInPkg(pkgPath, src string) ([]violation, error) {
	deps, err := loadRuntimeDeps()
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "snippet.go", src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse snippet: %w", err)
	}

	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	conf := types.Config{Importer: deps.imp}
	if _, err := conf.Check(pkgPath, fset, []*ast.File{file}, info); err != nil {
		return nil, fmt.Errorf("type-check snippet: %w", err)
	}

	return runRulesForPkg(pkgPath, "", fset, []*ast.File{file}, info), nil
}

type analyzerCtx struct {
	fset              *token.FileSet
	info              *types.Info
	errPorts          map[types.Object]bool
	funcReceivesInput map[*types.Func]bool
	pkgPath           string
	pkgPrefix         string
	violations        []violation
}

func (a *analyzerCtx) report(pos token.Pos, rule, msg string) {
	position := a.fset.Position(pos)
	fileName := filepath.Base(position.Filename)
	if a.pkgPrefix != "" {
		fileName = a.pkgPrefix + "/" + fileName
	}
	a.violations = append(a.violations, violation{
		file:    fileName,
		line:    position.Line,
		rule:    rule,
		message: msg,
	})
}

func runRulesForPkg(
	pkgPath string,
	pkgPrefix string,
	fset *token.FileSet,
	files []*ast.File,
	info *types.Info,
) []violation {
	ctx := &analyzerCtx{
		fset:      fset,
		info:      info,
		pkgPath:   pkgPath,
		pkgPrefix: pkgPrefix,
	}
	if pkgPath == funcsPkgPath {
		ctx.errPorts = collectErrOutports(files, info)
		ctx.funcReceivesInput = collectFuncsReceivingInput(files, info)
	}

	for _, file := range files {
		if pkgPath == funcsPkgPath {
			ctx.checkBlockingCalls(file)
			ctx.checkErrPortTyping(file)
			ctx.checkResAndErrSameBranch(file)
			ctx.checkMissingCauses(file)
		}
		if pkgPath != messagesPkgPath {
			ctx.checkMessageImmutability(file)
		}
		if pkgPath == funcsPkgPath || pkgPath == messagesPkgPath {
			ctx.checkNoReflect(file)
		}
		ctx.checkResliceWithoutClear(file)
		ctx.checkNoFmtSprintHotPath(file)
	}

	sortViolations(ctx.violations)
	return ctx.violations
}

func sortViolations(violations []violation) {
	slices.SortFunc(violations, func(left, right violation) int {
		if c := strings.Compare(left.file, right.file); c != 0 {
			return c
		}
		if left.line != right.line {
			return left.line - right.line
		}
		return strings.Compare(left.rule, right.rule)
	})
}

// collectErrOutports identifies objects that represent an "err" runtime outport,
// either by origin (Out.Single("err")) or by parameter/field naming.
func collectErrOutports(files []*ast.File, info *types.Info) map[types.Object]bool {
	errPorts := make(map[types.Object]bool)

	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			if assign, ok := node.(*ast.AssignStmt); ok {
				markErrPortAssign(assign, errPorts, info)
			}
			return true
		})
	}

	return errPorts
}

func markErrPortAssign(assign *ast.AssignStmt, errPorts map[types.Object]bool, info *types.Info) {
	if len(assign.Lhs) == 0 || len(assign.Rhs) != 1 {
		return
	}
	if !isErrPortAcquisition(assign.Rhs[0], errPorts, info) {
		return
	}
	ident, ok := assign.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}
	if obj := info.ObjectOf(ident); obj != nil {
		errPorts[obj] = true
	}
}

func isErrPortAcquisition(expr ast.Expr, errPorts map[types.Object]bool, info *types.Info) bool {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		if ident, ok := unary.X.(*ast.Ident); ok {
			return errPorts[info.ObjectOf(ident)]
		}
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return errPorts[info.ObjectOf(ident)]
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Single" {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && lit.Value == `"err"`
}

func (a *analyzerCtx) isErrOutportExpr(expr ast.Expr) bool {
	if !a.isRuntimeOutportType(a.info.TypeOf(expr)) {
		return false
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		if a.errPorts[a.info.ObjectOf(typed)] {
			return true
		}
		return isErrPortName(typed.Name)
	case *ast.SelectorExpr:
		if a.errPorts[a.info.ObjectOf(typed.Sel)] {
			return true
		}
		return isErrPortName(typed.Sel.Name)
	default:
		return false
	}
}

func isErrPortName(name string) bool {
	lower := strings.ToLower(name)
	return lower == "errout" || strings.HasSuffix(lower, "errout")
}

func (a *analyzerCtx) isRuntimeOutportType(typ types.Type) bool {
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
	return name == "SingleOutport" || name == "ArrayOutport"
}

func (a *analyzerCtx) sendCallReceiver(call *ast.CallExpr) (ast.Expr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Send" {
		return nil, false
	}
	if !a.isRuntimeOutportType(a.info.TypeOf(sel.X)) {
		return nil, false
	}
	return sel.X, true
}

// --- Rule 1: Error port typing ---

func (a *analyzerCtx) checkErrPortTyping(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		body := funcBody(node)
		if body == nil {
			return true
		}
		a.checkErrPortTypingInBody(body)
		return true
	})
}

func (a *analyzerCtx) checkErrPortTypingInBody(body *ast.BlockStmt) {
	assigned := collectLocalAssignments(body, a.info)

	ast.Inspect(body, func(node ast.Node) bool {
		// Skip nested function literals; they are checked in their own pass.
		if _, isFuncLit := node.(*ast.FuncLit); isFuncLit {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		recv, ok := a.sendCallReceiver(call)
		if !ok || !a.isErrOutportExpr(recv) {
			return true
		}
		msgArg := call.Args[1]
		if !a.isValidErrMsgExpr(msgArg, assigned) {
			a.report(
				msgArg.Pos(),
				ruleErrPortType,
				"value sent to err outport must be constructed via errFromErr, errFromString, messages.NewError, or an error helper",
			)
		}
		return true
	})
}

func collectLocalAssignments(body *ast.BlockStmt, info *types.Info) map[types.Object]ast.Expr {
	assigned := make(map[types.Object]ast.Expr)
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isFuncLit := node.(*ast.FuncLit); isFuncLit {
			return false
		}
		assign, ok := node.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != len(assign.Rhs) {
			return true
		}
		for idx, lhs := range assign.Lhs {
			ident, ok := lhs.(*ast.Ident)
			if !ok {
				continue
			}
			if obj := info.ObjectOf(ident); obj != nil {
				assigned[obj] = assign.Rhs[idx]
			}
		}
		return true
	})
	return assigned
}

func (a *analyzerCtx) isValidErrMsgExpr(expr ast.Expr, assigned map[types.Object]ast.Expr) bool {
	if !a.isAllowedErrType(a.info.TypeOf(expr)) {
		return false
	}

	switch typed := expr.(type) {
	case *ast.CallExpr:
		return a.isAllowedErrConstructorCall(typed)
	case *ast.Ident:
		obj := a.info.ObjectOf(typed)
		if rhs, ok := assigned[obj]; ok {
			return a.isValidErrMsgExpr(rhs, assigned)
		}
		return true
	default:
		return false
	}
}

func (a *analyzerCtx) isAllowedErrType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	named, ok := typ.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	if named.Obj().Pkg().Path() != messagesPkgPath {
		return false
	}
	name := named.Obj().Name()
	return name == "StructMsg" || name == "Msg"
}

func (a *analyzerCtx) isAllowedErrConstructorCall(call *ast.CallExpr) bool {
	fn := a.calledFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	pkgPath := fn.Pkg().Path()
	name := fn.Name()

	if pkgPath == messagesPkgPath {
		return name == "NewError" || strings.HasPrefix(name, "NewError")
	}
	if pkgPath == funcsPkgPath {
		lower := strings.ToLower(name)
		return strings.Contains(lower, "err")
	}
	return false
}

// --- Rule 2: No blocking calls without ctx ---

func (a *analyzerCtx) checkBlockingCalls(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := a.calledFunc(call)
		if fn == nil || fn.Pkg() == nil {
			return true
		}
		if reason, forbidden := isBlockingCallWithoutCtx(fn); forbidden {
			a.report(call.Pos(), ruleNoBlockingWithoutCtx, reason)
		}
		return true
	})
}

func isBlockingCallWithoutCtx(fn *types.Func) (string, bool) {
	pkgPath := fn.Pkg().Path()
	name := fn.Name()

	switch pkgPath {
	case "fmt":
		if strings.HasPrefix(name, "Scan") {
			return fmt.Sprintf("blocking call fmt.%s ignores context cancellation", name), true
		}
	case "time":
		if name == "Sleep" {
			return "blocking call time.Sleep ignores context cancellation; use time.NewTimer with select on ctx.Done()", true
		}
	case "net/http":
		if name == "Get" || name == "Post" || name == "Head" || name == "PostForm" {
			return fmt.Sprintf("blocking call http.%s ignores context cancellation; use http.NewRequestWithContext", name), true
		}
	}
	return "", false
}

// --- Rule 3: Immutability of messages slices/maps ---

func (a *analyzerCtx) checkMessageImmutability(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		body := funcBody(node)
		if body == nil {
			return true
		}
		a.checkImmutabilityInBody(body)
		return true
	})
}

func (a *analyzerCtx) checkImmutabilityInBody(body *ast.BlockStmt) {
	tainted := a.collectTaintedVars(body)

	ast.Inspect(body, func(node ast.Node) bool {
		if _, isFuncLit := node.(*ast.FuncLit); isFuncLit {
			return false
		}
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			a.checkIndexAssignments(stmt, tainted)
		case *ast.IncDecStmt:
			if idx, ok := stmt.X.(*ast.IndexExpr); ok && a.isTaintedExpr(idx.X, tainted) {
				a.report(stmt.Pos(), ruleImmutableMessages, "mutating element of slice/map obtained from messages accessor")
			}
		case *ast.CallExpr:
			a.checkMutatingCall(stmt, tainted)
		}
		return true
	})
}

func (a *analyzerCtx) collectTaintedVars(body *ast.BlockStmt) map[types.Object]bool {
	tainted := make(map[types.Object]bool)

	// Run two passes so simple alias chains (b := a) are resolved even if
	// encountered out of order or in loops.
	for range 2 {
		ast.Inspect(body, func(node ast.Node) bool {
			if _, isFuncLit := node.(*ast.FuncLit); isFuncLit {
				return false
			}
			assign, ok := node.(*ast.AssignStmt)
			if !ok {
				return true
			}
			a.propagateTaintFromAssign(assign, tainted)
			return true
		})
	}

	return tainted
}

func (a *analyzerCtx) propagateTaintFromAssign(assign *ast.AssignStmt, tainted map[types.Object]bool) {
	if len(assign.Rhs) == 1 && len(assign.Lhs) >= 1 {
		if a.isTaintedExpr(assign.Rhs[0], tainted) {
			a.markTaintedIdent(assign.Lhs[0], tainted)
		}
		return
	}

	if len(assign.Lhs) != len(assign.Rhs) {
		return
	}
	for idx, rhs := range assign.Rhs {
		if a.isTaintedExpr(rhs, tainted) {
			a.markTaintedIdent(assign.Lhs[idx], tainted)
		}
	}
}

func (a *analyzerCtx) markTaintedIdent(expr ast.Expr, tainted map[types.Object]bool) {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return
	}
	if obj := a.info.ObjectOf(ident); obj != nil {
		tainted[obj] = true
	}
}

func (a *analyzerCtx) isTaintedExpr(expr ast.Expr, tainted map[types.Object]bool) bool {
	switch typed := expr.(type) {
	case *ast.Ident:
		return tainted[a.info.ObjectOf(typed)]
	case *ast.SliceExpr:
		return a.isTaintedExpr(typed.X, tainted)
	case *ast.ParenExpr:
		return a.isTaintedExpr(typed.X, tainted)
	case *ast.CallExpr:
		if len(typed.Args) == 1 {
			if tv, ok := a.info.Types[typed.Fun]; ok && tv.IsType() {
				return a.isTaintedExpr(typed.Args[0], tainted)
			}
		}
		return a.isMessagesContainerAccessorCall(typed)
	default:
		return false
	}
}

func (a *analyzerCtx) isMessagesContainerAccessorCall(call *ast.CallExpr) bool {
	fn := a.calledFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	if fn.Pkg().Path() != messagesPkgPath {
		return false
	}
	if fn.Name() == "MarshalJSON" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Results().Len() == 0 {
		return false
	}
	firstRes := sig.Results().At(0).Type().Underlying()
	_, isSlice := firstRes.(*types.Slice)
	_, isMap := firstRes.(*types.Map)
	return isSlice || isMap
}

func (a *analyzerCtx) checkIndexAssignments(stmt *ast.AssignStmt, tainted map[types.Object]bool) {
	for _, lhs := range stmt.Lhs {
		idx, ok := lhs.(*ast.IndexExpr)
		if !ok {
			continue
		}
		if a.isTaintedExpr(idx.X, tainted) {
			a.report(stmt.Pos(), ruleImmutableMessages, "direct index assignment on slice/map obtained from messages accessor")
		}
	}
}

func (a *analyzerCtx) checkMutatingCall(call *ast.CallExpr, tainted map[types.Object]bool) {
	if len(call.Args) == 0 {
		return
	}

	if ident, ok := call.Fun.(*ast.Ident); ok {
		if builtin, ok := a.info.Uses[ident].(*types.Builtin); ok {
			name := builtin.Name()
			if (name == "delete" || name == "clear" || name == "copy") && a.isTaintedExpr(call.Args[0], tainted) {
				a.report(
					call.Pos(),
					ruleImmutableMessages,
					fmt.Sprintf("builtin %s mutates slice/map obtained from messages accessor", name),
				)
			}
			return
		}
	}

	fn := a.calledFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return
	}
	if isMutatingStdlibFunc(fn) && a.isTaintedExpr(call.Args[0], tainted) {
		a.report(
			call.Pos(),
			ruleImmutableMessages,
			fmt.Sprintf("call to %s.%s mutates slice/map obtained from messages accessor", fn.Pkg().Name(), fn.Name()),
		)
	}
}

var mutatingStdlibFuncs = map[string]map[string]bool{
	"slices": {
		"Sort":           true,
		"SortFunc":       true,
		"SortStableFunc": true,
		"Reverse":        true,
		"Replace":        true,
		"Insert":         true,
		"Delete":         true,
		"DeleteFunc":     true,
		"Compact":        true,
		"CompactFunc":    true,
	},
	"sort": {
		"Slice":       true,
		"SliceStable": true,
		"Sort":        true,
		"Stable":      true,
		"Ints":        true,
		"Float64s":    true,
		"Strings":     true,
	},
	"maps": {
		"DeleteFunc": true,
		"Copy":       true,
	},
}

func isMutatingStdlibFunc(fn *types.Func) bool {
	return mutatingStdlibFuncs[fn.Pkg().Path()][fn.Name()]
}

// --- Rule 4: No sending both res and err in the same branch ---

type sendState struct {
	sentErr    bool
	sentNonErr bool
}

func (s sendState) merge(other sendState) sendState {
	return sendState{
		sentErr:    s.sentErr || other.sentErr,
		sentNonErr: s.sentNonErr || other.sentNonErr,
	}
}

type sendKind int

const (
	sendNone sendKind = iota
	sendErr
	sendNonErr
)

func (a *analyzerCtx) checkResAndErrSameBranch(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		body := funcBody(node)
		if body == nil {
			return true
		}
		a.walkStmtList(body.List, sendState{}, 0)
		return true
	})
}

func (a *analyzerCtx) walkStmtList(stmts []ast.Stmt, state sendState, loopDepth int) (sendState, bool) {
	cur := state
	for _, stmt := range stmts {
		next, falls := a.walkStmt(stmt, cur, loopDepth)
		if !falls {
			return next, false
		}
		cur = next
	}
	return cur, true
}

func (a *analyzerCtx) walkStmt(stmt ast.Stmt, state sendState, loopDepth int) (sendState, bool) {
	switch typed := stmt.(type) {
	case *ast.ReturnStmt:
		for _, res := range typed.Results {
			state = a.recordExprSends(res, state)
		}
		return state, false
	case *ast.BranchStmt:
		return state, false
	case *ast.ExprStmt:
		return a.recordExprSends(typed.X, state), true
	case *ast.BlockStmt:
		return a.walkStmtList(typed.List, state, loopDepth)
	case *ast.IfStmt:
		return a.walkIfStmt(typed, state, loopDepth)
	case *ast.LabeledStmt:
		return a.walkStmt(typed.Stmt, state, loopDepth)
	default:
		return a.walkLoopOrSwitchStmt(stmt, state, loopDepth)
	}
}

func (a *analyzerCtx) walkLoopOrSwitchStmt(stmt ast.Stmt, state sendState, loopDepth int) (sendState, bool) {
	switch typed := stmt.(type) {
	case *ast.ForStmt:
		return a.walkLoop(typed.Body, state, loopDepth)
	case *ast.RangeStmt:
		return a.walkLoop(typed.Body, state, loopDepth)
	case *ast.SwitchStmt:
		return a.walkCaseClauses(typed.Body.List, state, loopDepth)
	case *ast.TypeSwitchStmt:
		return a.walkCaseClauses(typed.Body.List, state, loopDepth)
	case *ast.SelectStmt:
		return a.walkCommClauses(typed.Body.List, state, loopDepth)
	default:
		return state, true
	}
}

func (a *analyzerCtx) walkIfStmt(stmt *ast.IfStmt, state sendState, loopDepth int) (sendState, bool) {
	if stmt.Else == nil {
		if kind, negated, pos, ok := a.condSendKind(stmt.Cond); ok {
			return a.walkSendGuardIf(stmt.Body, state, loopDepth, kind, negated, pos)
		}
	}

	thenState, thenFalls := a.walkStmtList(stmt.Body.List, state, loopDepth)
	elseState, elseFalls := state, true
	if stmt.Else != nil {
		elseState, elseFalls = a.walkStmt(stmt.Else, state, loopDepth)
	}

	if !thenFalls && !elseFalls {
		return sendState{}, false
	}
	var merged sendState
	if thenFalls {
		merged = merged.merge(thenState)
	}
	if elseFalls {
		merged = merged.merge(elseState)
	}
	return merged, true
}

func (a *analyzerCtx) walkSendGuardIf(
	body *ast.BlockStmt,
	state sendState,
	loopDepth int,
	kind sendKind,
	negated bool,
	pos token.Pos,
) (sendState, bool) {
	if negated {
		// `if !port.Send(...) { return }`: body runs when send failed (ctx done);
		// fallthrough runs when send succeeded.
		_, _ = a.walkStmtList(body.List, state, loopDepth)
		return a.applySend(state, kind, pos), true
	}

	// `if port.Send(...) { return }`: body runs when send succeeded;
	// fallthrough runs when send failed (ctx done).
	bodyState := a.applySend(state, kind, pos)
	bodyOut, bodyFalls := a.walkStmtList(body.List, bodyState, loopDepth)
	if bodyFalls {
		return state.merge(bodyOut), true
	}
	return state, true
}

func (a *analyzerCtx) walkLoop(body *ast.BlockStmt, state sendState, loopDepth int) (sendState, bool) {
	if loopDepth == 0 {
		// Top-level message processing loop: each iteration handles a fresh input.
		_, _ = a.walkStmtList(body.List, sendState{}, loopDepth+1)
		return state, true
	}

	// Nested loop (e.g. draining a stream): sends inside the loop remain visible
	// after the loop finishes.
	out, _ := a.walkStmtList(body.List, state, loopDepth+1)
	return state.merge(out), true
}

func (a *analyzerCtx) walkCaseClauses(clauses []ast.Stmt, state sendState, loopDepth int) (sendState, bool) {
	var (
		merged     sendState
		anyFalls   bool
		hasDefault bool
	)
	for _, clause := range clauses {
		cc, ok := clause.(*ast.CaseClause)
		if !ok {
			continue
		}
		if cc.List == nil {
			hasDefault = true
		}
		out, falls := a.walkStmtList(cc.Body, state, loopDepth)
		if falls {
			anyFalls = true
			merged = merged.merge(out)
		}
	}
	if !hasDefault {
		anyFalls = true
		merged = merged.merge(state)
	}
	return merged, anyFalls
}

func (a *analyzerCtx) walkCommClauses(clauses []ast.Stmt, state sendState, loopDepth int) (sendState, bool) {
	var (
		merged   sendState
		anyFalls bool
	)
	for _, clause := range clauses {
		cc, ok := clause.(*ast.CommClause)
		if !ok {
			continue
		}
		out, falls := a.walkStmtList(cc.Body, state, loopDepth)
		if falls {
			anyFalls = true
			merged = merged.merge(out)
		}
	}
	return merged, anyFalls
}

func (a *analyzerCtx) condSendKind(cond ast.Expr) (sendKind, bool, token.Pos, bool) {
	if unary, ok := cond.(*ast.UnaryExpr); ok && unary.Op == token.NOT {
		if call, ok := unary.X.(*ast.CallExpr); ok {
			if kind := a.classifySendCall(call); kind != sendNone {
				return kind, true, call.Pos(), true
			}
		}
	}
	if call, ok := cond.(*ast.CallExpr); ok {
		if kind := a.classifySendCall(call); kind != sendNone {
			return kind, false, call.Pos(), true
		}
	}
	return sendNone, false, token.NoPos, false
}

func (a *analyzerCtx) recordExprSends(expr ast.Expr, state sendState) sendState {
	ast.Inspect(expr, func(node ast.Node) bool {
		if _, isFuncLit := node.(*ast.FuncLit); isFuncLit {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if kind := a.classifySendCall(call); kind != sendNone {
			state = a.applySend(state, kind, call.Pos())
		}
		return true
	})
	return state
}

func (a *analyzerCtx) classifySendCall(call *ast.CallExpr) sendKind {
	recv, ok := a.sendCallReceiver(call)
	if !ok {
		return sendNone
	}
	if a.isErrOutportExpr(recv) {
		return sendErr
	}
	return sendNonErr
}

func (a *analyzerCtx) applySend(state sendState, kind sendKind, pos token.Pos) sendState {
	switch kind {
	case sendErr:
		if state.sentNonErr {
			a.report(pos, ruleNoResAndErrSamePath, "sends to both a non-err outport and err outport in the same branch")
		}
		state.sentErr = true
	case sendNonErr:
		if state.sentErr {
			a.report(pos, ruleNoResAndErrSamePath, "sends to both err outport and a non-err outport in the same branch")
		}
		state.sentNonErr = true
	case sendNone:
	}
	return state
}

// --- Shared AST / go/types helpers ---

func funcBody(node ast.Node) *ast.BlockStmt {
	switch typed := node.(type) {
	case *ast.FuncDecl:
		return typed.Body
	case *ast.FuncLit:
		return typed.Body
	default:
		return nil
	}
}

func (a *analyzerCtx) calledFunc(call *ast.CallExpr) *types.Func {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if fn, ok := a.info.Uses[fun].(*types.Func); ok {
			return fn
		}
		return nil
	case *ast.SelectorExpr:
		if sel, ok := a.info.Selections[fun]; ok {
			if fn, ok := sel.Obj().(*types.Func); ok {
				return fn
			}
			return nil
		}
		if fn, ok := a.info.Uses[fun.Sel].(*types.Func); ok {
			return fn
		}
		return nil
	default:
		return nil
	}
}
