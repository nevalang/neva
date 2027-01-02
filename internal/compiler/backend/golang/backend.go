package golang

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"github.com/nevalang/neva/internal"
	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	"github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/golang"
	pkgos "github.com/nevalang/neva/pkg/os"
)

// NevaDebug controls optional language-developer checks configured via
// NEVADEBUG. The zero value disables every check and emits no debug code.
type NevaDebug struct {
	// GraphWiring makes the Go backend emit runtime/debug_validation.go and
	// invoke runtime.DebugValidation, which enforces strict 1-to-1 channel wiring
	// on the generated program graph before starting the program.
	GraphWiring bool
	// MsgImmutability hashes composite messages on Send and verifies on Receive
	// that no code mutated the payload in transit.
	MsgImmutability bool
	// GoroutineLeaks verifies that all node goroutines exit within a short grace
	// period after program cancellation.
	GoroutineLeaks bool
	// PortTypes makes the Go backend emit ReflectType descriptors and call
	// runtime.EnablePortTypeValidation to validate every sent message against
	// its outport's declared Neva type.
	PortTypes bool
}

// HasRuntimeChecks reports whether any NevaDebugMonitor runtime check
// (msg_immutability or goroutine_leaks) is enabled.
func (d NevaDebug) HasRuntimeChecks() bool {
	return d.MsgImmutability || d.GoroutineLeaks
}

type Backend struct {
	externalRuntimePath string
	nevaDebug           NevaDebug
}

var (
	ErrExecTmpl       = errors.New("execute template")
	ErrUnknownMsgType = errors.New("unknown msg type")
)

func (b Backend) EmitExecutable(dst string, program *ir.Program, trace bool) error {
	prog := optimizeProgram(program)

	addrToChanVar, chanVarNames := b.buildPortChanMap(prog.Connections, prog.Funcs)
	funcCalls, err := b.buildFuncCalls(prog.Funcs, addrToChanVar)
	if err != nil {
		return err
	}

	funcmap := template.FuncMap{
		"getPortChanNameByAddr": func(path string, port string) string {
			addr := ir.PortAddr{Path: path, Port: port}
			v, ok := addrToChanVar[addr]
			if !ok {
				panic(fmt.Sprintf("port chan not found: %v", addr))
			}
			return v
		},
	}

	tmpl, err := template.New("tpl.go").Funcs(funcmap).Parse(mainGoTemplate)
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return err
	}

	var portTypeDefs []templatePortTypeDef
	var portTypeEntries []templatePortTypeEntry
	if b.nevaDebug.PortTypes {
		portTypeDefs, portTypeEntries, err = b.buildPortTypeData(prog.PortTypes)
		if err != nil {
			return err
		}
	}

	tplData := templateData{
		CompilerVersion:    pkg.Version,
		ChanVarNames:       chanVarNames,
		FuncCalls:          funcCalls,
		PortTypeDefs:       portTypeDefs,
		PortTypeEntries:    portTypeEntries,
		UsesConfigMessages: usesConfigMessages(funcCalls) || len(portTypeEntries) > 0,
		Trace:              trace,
		TraceComment:       prog.Comment,
		NevaDebug:          b.nevaDebug,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, tplData); err != nil {
		return errors.Join(ErrExecTmpl, err)
	}

	files := map[string][]byte{
		"main.go": buf.Bytes(),
		"go.mod":  []byte("module github.com/nevalang/neva/internal\n\ngo 1.27"),
	}

	if err := b.insertRuntimeFiles(files, nil); err != nil {
		return err
	}

	//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	return pkgos.SaveFilesToDir(dst, files)
}

// usesConfigMessages reports whether generated main.go refers to messages through a
// runtime-function config literal. Go rejects an unused import, and programs
// whose configs are all nil do not otherwise need the messages package.
func usesConfigMessages(calls []templateFuncCall) bool {
	for _, call := range calls {
		if strings.Contains(call.Config, "messages.") {
			return true
		}
	}
	return false
}

//nolint:gocyclo // Export emission spans multiple steps; refactor later.
//nolint:cyclop,funlen,gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (b Backend) EmitLibrary(dst string, exports []compiler.LibraryExport, trace bool) error { //nolint:cyclop,funlen,gocognit,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	exportList := make([]exportTemplateData, 0, len(exports))

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, export := range exports {
		prog := optimizeProgram(export.Program)
		addrToChanVar, chanVarNames := b.buildPortChanMap(prog.Connections, prog.Funcs)
		funcCalls, err := b.buildFuncCalls(prog.Funcs, addrToChanVar)
		if err != nil {
			return err
		}

		// Map fields
		frame := export.Component.TypeParams.ToFrame()
		inFields, err := b.mapFields(export.Component.IO.In, export.Scope, frame)
		if err != nil {
			return fmt.Errorf("map input fields for %s: %w", export.Name, err)
		}
		outFields, err := b.mapFields(export.Component.IO.Out, export.Scope, frame)
		if err != nil {
			return fmt.Errorf("map output fields for %s: %w", export.Name, err)
		}

		// Look up start/stop chans
		var inPortName string
		for name := range export.Component.IO.In {
			inPortName = name
			break
		}
		var outPortName string
		for name := range export.Component.IO.Out {
			outPortName = name
			break
		}

		startAddr := ir.PortAddr{Path: "in", Port: inPortName}
		stopAddr := ir.PortAddr{Path: "out", Port: outPortName}
		startChan, ok := addrToChanVar[startAddr]
		if !ok {
			return fmt.Errorf("start port chan not found for %s (port: %s)", export.Name, inPortName)
		}
		stopChan, ok := addrToChanVar[stopAddr]
		if !ok {
			return fmt.Errorf("stop port chan not found for %s (port: %s)", export.Name, outPortName)
		}

		var portTypeDefs []templatePortTypeDef
		var portTypeEntries []templatePortTypeEntry
		if b.nevaDebug.PortTypes {
			portTypeDefs, portTypeEntries, err = b.buildPortTypeData(prog.PortTypes)
			if err != nil {
				return err
			}
		}

		exportList = append(exportList, exportTemplateData{
			Name:            export.Name,
			InFields:        inFields,
			OutFields:       outFields,
			ChanVarNames:    chanVarNames,
			FuncCalls:       funcCalls,
			PortTypeDefs:    portTypeDefs,
			PortTypeEntries: portTypeEntries,
			Trace:           trace,
			TraceComment:    prog.Comment,
			StartPortChan:   startChan,
			StopPortChan:    stopChan,
			NevaDebug:       b.nevaDebug,
		})
	}

	funcmap := template.FuncMap{
		"getPortChanNameByAddr": func(path string, port string) string {
			return "ERROR_SHOULD_NOT_BE_CALLED"
		},
		// getMsgFromGo generates Go code that converts a raw Go value (passed from outside)
		// into a messages.Msg which is understandable by Neva runtime.
		// For example, if we have a Go int variable "x", we want to generate "messages.NewIntMsg(x)".
		// If the type is not a primitive, we assume it's already a messages.Msg (e.g. StructMsg, ListMsg)
		// and perform a type assertion.
		"getMsgFromGo": func(prefix, field, typeName string) string {
			switch typeName {
			case "int":
				return fmt.Sprintf("messages.NewIntMsg(int64(%s.%s))", prefix, field)
			case "string":
				return fmt.Sprintf("messages.NewStringMsg(%s.%s)", prefix, field)
			case "[]byte":
				return fmt.Sprintf("messages.NewBytesMsg(%s.%s)", prefix, field)
			case "bool":
				return fmt.Sprintf("messages.NewBoolMsg(%s.%s)", prefix, field)
			case "float64":
				return fmt.Sprintf("messages.NewFloatMsg(%s.%s)", prefix, field)
			case "messages.StructMsg", "messages.UnionMsg":
				return prefix + "." + field
			default:
				return fmt.Sprintf("%s.%s.(messages.Msg)", prefix, field)
			}
		},
		// getGoFromMsg generates Go code that converts a messages.Msg (received from Neva runtime)
		// back into a raw Go value.
		// For example, if we have a Neva IntMsg, we want to extract the underlying int64.
		// If the type is not a primitive (e.g. struct, list), we return the messages.Msg as is,
		// allowing the caller to handle complex structures.
		"getGoFromMsg": func(msgVar, typeName string) string {
			switch typeName {
			case "int":
				return fmt.Sprintf("int(%s.Int())", msgVar)
			case "string":
				//nolint:perfsprint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				return fmt.Sprintf("%s.Str()", msgVar)
			case "[]byte":
				//nolint:perfsprint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				return fmt.Sprintf("%s.Bytes()", msgVar)
			case "bool":
				//nolint:perfsprint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				return fmt.Sprintf("%s.Bool()", msgVar)
			case "float64":
				//nolint:perfsprint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				return fmt.Sprintf("%s.Float()", msgVar)
			case "messages.StructMsg":
				return msgVar + ".Struct()"
			case "messages.UnionMsg":
				return msgVar + ".Union()"
			default:
				return msgVar
			}
		},
	}

	// Calculate runtime import path
	goModRootPath, err := golang.FindModulePath(dst)
	if err != nil {
		return fmt.Errorf("find module path: %w", err)
	}

	// Handle runtime import path
	var runtimeImportPath string
	if b.externalRuntimePath != "" {
		runtimeImportPath, err = golang.FindModulePath(b.externalRuntimePath)
		if err != nil {
			return fmt.Errorf("resolve external runtime import path: %w", err)
		}
	} else {
		// Default to the runtime inside the module
		runtimeImportPath = filepath.Join(goModRootPath, "runtime")
	}

	tmpl, err := template.New("exports.go").Funcs(funcmap).Parse(libraryGoTemplate)
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return err
	}

	tplData := libraryTemplateData{
		CompilerVersion:   pkg.Version,
		Exports:           exportList,
		RuntimeImportPath: runtimeImportPath,
		PackageName:       filepath.Base(dst),
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, tplData); err != nil {
		return errors.Join(ErrExecTmpl, err)
	}

	files := map[string][]byte{
		"exports.go": buf.Bytes(),
	}

	// If we are NOT using an external runtime (default behavior), we must copy the runtime source code
	// into the generated package. We also need to rewrite the imports inside those copied files
	// so they refer to the local copy (e.g. "my/gen/pkg/runtime") instead of the original module.
	if b.externalRuntimePath == "" {
		replacements := map[string]string{
			"github.com/nevalang/neva/internal/runtime": runtimeImportPath,
		}

		if err := b.insertRuntimeFiles(files, replacements); err != nil {
			return err
		}
	}

	//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	return pkgos.SaveFilesToDir(dst, files)
}

func optimizeProgram(prog *ir.Program) ir.Program {
	optimized := *prog
	// Reduction creates a new connection map. Collapse edits the function list
	// and replaces port lists, so it needs its own function slice as well.
	optimized.Connections = ir.GraphReduction(prog.Connections)
	optimized.Funcs = slices.Clone(prog.Funcs)
	ir.CollapseTrivialNodes(&optimized)
	return optimized
}

//nolint:cyclop,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (b Backend) mapFields(ports map[string]ast.Port, scope ts.Scope, frame map[string]ts.Def) ([]fieldTemplateData, error) {
	fields := make([]fieldTemplateData, 0, len(ports))
	terminator := ts.Terminator{}
	resolver := ts.MustNewResolver(ts.Validator{}, ts.MustNewSubtypeChecker(terminator), terminator)
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for name, port := range ports {
		typeExpr, err := resolver.ResolveExprWithFrame(port.TypeExpr, frame, scope)
		if err != nil {
			return nil, fmt.Errorf("resolve type of port %s: %w", name, err)
		}
		goType := "messages.Msg" // Default to messages.Msg interface for complex types
		if typeExpr.Inst != nil {
			switch typeExpr.Inst.Ref.Name {
			case "int":
				goType = "int"
			case "string":
				goType = "string"
			case "bytes":
				goType = "[]byte"
			case "bool":
				goType = "bool"
			case "float":
				goType = "float64"
			case "list":
				goType = "[]messages.Msg"
			case "dict":
				goType = "map[string]messages.Msg"
			}
		} else if typeExpr.Lit != nil {
			switch {
			case typeExpr.Lit.Struct != nil:
				goType = "messages.StructMsg"
			case typeExpr.Lit.Union != nil:
				goType = "messages.UnionMsg"
			}
		}

		fields = append(fields, fieldTemplateData{
			Name: Title(name),
			Type: goType,
			Port: name,
		})
	}
	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Name < fields[j].Name
	})
	return fields, nil
}

// Title capitalizes the first letter of the string.
// strings.Title is deprecated.
func Title(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

//nolint:cyclop,funlen,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (b Backend) buildFuncCalls(
	funcs []ir.FuncCall,
	addrToChanVar map[ir.PortAddr]string,
) ([]templateFuncCall, error) {
	result := make([]templateFuncCall, 0, len(funcs))

	type localPortAddr struct{ Path, Port string }
	type arrPortSlot struct {
		ch  string
		idx uint8
	}

	for _, call := range funcs {
		funcInports := make(map[string]string, len(call.IO.In))
		funcOutports := make(map[string]string, len(call.IO.Out))

		arrInportsToCreate := make(map[localPortAddr][]arrPortSlot)
		arrOutportsToCreate := make(map[localPortAddr][]arrPortSlot)

		// handle input ports
		for _, irAddr := range call.IO.In {
			chanVar, ok := addrToChanVar[irAddr]
			if !ok {
				return nil, fmt.Errorf("inport not found: %v", irAddr)
			}

			runtimeAddr := localPortAddr{
				Path: irAddr.Path,
				Port: irAddr.Port,
			}

			if irAddr.IsArray {
				arrInportsToCreate[runtimeAddr] = append(arrInportsToCreate[runtimeAddr], arrPortSlot{
					idx: irAddr.Idx,
					ch:  chanVar,
				})
			} else {
				funcInports[irAddr.Port] = fmt.Sprintf(
					"runtime.NewInport(nil, runtime.NewSingleInport(%s, runtime.PortAddr{Path: %q, Port: %q}, interceptor))",
					chanVar,
					irAddr.Path,
					irAddr.Port,
				)
			}
		}

		// handle output ports
		for _, irAddr := range call.IO.Out {
			chanVar, ok := addrToChanVar[irAddr]
			if !ok {
				panic(fmt.Sprintf("outport not found: %v", irAddr))
			}

			runtimeAddr := localPortAddr{
				Path: irAddr.Path,
				Port: irAddr.Port,
			}

			if irAddr.IsArray {
				arrOutportsToCreate[runtimeAddr] = append(arrOutportsToCreate[runtimeAddr], arrPortSlot{
					idx: irAddr.Idx,
					ch:  chanVar,
				})
			} else {
				funcOutports[irAddr.Port] = fmt.Sprintf(
					"runtime.NewOutport(runtime.NewSingleOutport(runtime.PortAddr{Path: %q, Port: %q}, interceptor, %s), nil)",
					irAddr.Path,
					irAddr.Port,
					chanVar,
				)
			}
		}

		// create array inports
		for addr, slots := range arrInportsToCreate {
			sort.Slice(slots, func(i, j int) bool {
				return slots[i].idx < slots[j].idx
			})

			chans := make([]string, len(slots))
			for i, slot := range slots {
				chans[i] = slot.ch
			}

			funcInports[addr.Port] = fmt.Sprintf(
				"runtime.NewInport(runtime.NewArrayInport([]<-chan runtime.OrderedMsg{%s}, "+
					"runtime.PortAddr{Path: %q, Port: %q}, interceptor), nil)",
				strings.Join(chans, ", "),
				addr.Path,
				addr.Port,
			)
		}

		// create array outports
		for addr, slots := range arrOutportsToCreate {
			sort.Slice(slots, func(i, j int) bool {
				return slots[i].idx < slots[j].idx
			})

			chans := make([]string, len(slots))
			for i, slot := range slots {
				chans[i] = slot.ch
			}

			funcOutports[addr.Port] = fmt.Sprintf(
				"runtime.NewOutport(nil, runtime.NewArrayOutport("+
					"runtime.PortAddr{Path: %q, Port: %q}, "+
					"interceptor, []chan<- runtime.OrderedMsg{%s}))",
				addr.Path,
				addr.Port,
				strings.Join(chans, ", "),
			)
		}

		config := "nil"
		if call.Msg != nil {
			var err error
			config, err = b.getMessageString(call.Msg)
			if err != nil {
				panic(err)
			}
		}

		result = append(result, templateFuncCall{
			Ref:    call.Ref,
			Config: config,
			IO: templateIO{
				In:  funcInports,
				Out: funcOutports,
			},
		})
	}

	return result, nil
}

//nolint:cyclop,funlen,gocognit,gocyclo,maintidx // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (b Backend) getMessageString(msg *ir.Message) (string, error) {
	switch msg.Type {
	case ir.MsgTypeBool:
		return fmt.Sprintf("messages.NewBoolMsg(%v)", msg.Bool), nil
	case ir.MsgTypeInt:
		return fmt.Sprintf("messages.NewIntMsg(%v)", msg.Int), nil
	case ir.MsgTypeFloat:
		return fmt.Sprintf("messages.NewFloatMsg(%v)", msg.Float), nil
	case ir.MsgTypeString:
		return fmt.Sprintf(`messages.NewStringMsg(%q)`, msg.String), nil
	case ir.MsgTypeBytes:
		return fmt.Sprintf("messages.NewBytesMsg([]byte(%q))", string(msg.Bytes)), nil
	case ir.MsgTypeUnion:
		if msg.Union.Data == nil {
			return fmt.Sprintf(`messages.NewUnionMsg(%q, nil)`, msg.Union.Tag), nil
		}
		payload, err := b.getMessageString(msg.Union.Data)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("messages.NewUnionMsg(%q, %s)", msg.Union.Tag, payload), nil
	case ir.MsgTypeList:
		if typedList, ok := scalarListCtor(msg.List); ok {
			return typedList, nil
		}

		elements := make([]string, len(msg.List))
		for idx := range msg.List {
			value := msg.List[idx]
			el, err := b.getMessageString(&value)
			if err != nil {
				return "", err
			}
			elements[idx] = el
		}
		return fmt.Sprintf("messages.NewListMsg([]messages.Msg{%s})", strings.Join(elements, ", ")), nil
	case ir.MsgTypeDict:
		if typedDict, ok := scalarDictCtor(msg.DictOrStruct); ok {
			return typedDict, nil
		}

		keyValuePairs := make([]string, 0, len(msg.DictOrStruct))
		//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for k, v := range msg.DictOrStruct {
			value := v
			el, err := b.getMessageString(&value)
			if err != nil {
				return "", err
			}
			keyValuePairs = append(keyValuePairs, fmt.Sprintf(`%q: %s`, k, el))
		}
		return fmt.Sprintf("messages.NewDictMsg(map[string]messages.Msg{%s})", strings.Join(keyValuePairs, ", ")), nil
	case ir.MsgTypeStruct:
		fields := make([]string, 0, len(msg.DictOrStruct))
		//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		for k, v := range msg.DictOrStruct {
			value := v
			el, err := b.getMessageString(&value)
			if err != nil {
				return "", err
			}
			fields = append(fields, fmt.Sprintf("messages.NewStructField(%q, %s)", k, el))
		}
		return fmt.Sprintf("messages.NewStructMsg([]messages.StructField{%s})", strings.Join(fields, ", ")), nil
	}
	return "", fmt.Errorf("%w: %v", ErrUnknownMsgType, msg.Type)
}

// scalarListCtor generates typed runtime constructor for homogeneous scalar list literals.
// Mixed or non-scalar element lists are intentionally handled by the untyped list ctor.
func scalarListCtor(list []ir.Message) (string, bool) {
	if len(list) == 0 {
		return "", false
	}

	sameType := list[0].Type
	for i := 1; i < len(list); i++ {
		if list[i].Type != sameType {
			return "", false
		}
	}

	values := make([]string, len(list))

	build := func(
		convert func(ir.Message) string,
		ctorFmt string,
	) (string, bool) {
		for i := range list {
			values[i] = convert(list[i])
		}
		return fmt.Sprintf(ctorFmt, strings.Join(values, ", ")), true
	}

	// Only scalar homogeneous lists are typed in this fast-path.
	//nolint:exhaustive
	switch sameType {
	case ir.MsgTypeBool:
		return build(func(m ir.Message) string { return strconv.FormatBool(m.Bool) }, "messages.NewListBoolMsg([]bool{%s})")
	case ir.MsgTypeInt:
		return build(func(m ir.Message) string { return strconv.FormatInt(m.Int, 10) }, "messages.NewListIntMsg([]int64{%s})")
	case ir.MsgTypeFloat:
		return build(func(m ir.Message) string { return fmt.Sprintf("%v", m.Float) }, "messages.NewListFloatMsg([]float64{%s})")
	case ir.MsgTypeString:
		return build(func(m ir.Message) string { return fmt.Sprintf("%q", m.String) }, "messages.NewListStringMsg([]string{%s})")
	default:
		return "", false
	}
}

// scalarDictCtor generates typed runtime constructor for homogeneous scalar dict literals.
// Mixed or non-scalar values are intentionally handled by the untyped dict ctor.
func scalarDictCtor(dict map[string]ir.Message) (string, bool) {
	if len(dict) == 0 {
		return "", false
	}

	var (
		sameType ir.MsgType
		hasType  bool
		values   = make([]string, 0, len(dict))
	)

	for key := range dict {
		value := dict[key]
		if !hasType {
			sameType = value.Type
			hasType = true
		}
		if value.Type != sameType {
			return "", false
		}
		entry, ok := scalarDictEntryCtor(key, &value, sameType)
		if !ok {
			return "", false
		}
		values = append(values, entry)
	}

	return scalarDictRootCtor(sameType, values)
}

func scalarDictEntryCtor(key string, value *ir.Message, sameType ir.MsgType) (string, bool) {
	//nolint:exhaustive // typed fast-path handles scalar dict values only.
	switch sameType {
	case ir.MsgTypeBool:
		return fmt.Sprintf("%q: %v", key, value.Bool), true
	case ir.MsgTypeInt:
		return fmt.Sprintf("%q: %v", key, value.Int), true
	case ir.MsgTypeFloat:
		return fmt.Sprintf("%q: %v", key, value.Float), true
	case ir.MsgTypeString:
		return fmt.Sprintf("%q: %q", key, value.String), true
	default:
		return "", false
	}
}

func scalarDictRootCtor(sameType ir.MsgType, values []string) (string, bool) {
	joined := strings.Join(values, ", ")
	//nolint:exhaustive // typed fast-path handles scalar dict values only.
	switch sameType {
	case ir.MsgTypeBool:
		return fmt.Sprintf("messages.NewDictBoolMsg(map[string]bool{%s})", joined), true
	case ir.MsgTypeInt:
		return fmt.Sprintf("messages.NewDictIntMsg(map[string]int64{%s})", joined), true
	case ir.MsgTypeFloat:
		return fmt.Sprintf("messages.NewDictFloatMsg(map[string]float64{%s})", joined), true
	case ir.MsgTypeString:
		return fmt.Sprintf("messages.NewDictStringMsg(map[string]string{%s})", joined), true
	default:
		return "", false
	}
}

func (b Backend) insertRuntimeFiles(files map[string][]byte, replacements map[string]string) error {
	//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	return fs.WalkDir(
		internal.Efs,
		"runtime",
		func(path string, dirEntry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if dirEntry.IsDir() {
				return nil
			}
			if !b.nevaDebug.GraphWiring &&
				(path == "runtime/debug_validation.go" || path == "runtime/debug_validation_test.go") {
				return nil
			}

			//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			bb, err := internal.Efs.ReadFile(path)
			if err != nil {
				//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
				return err
			}

			if replacements != nil {
				s := string(bb)
				for old, replacement := range replacements {
					s = strings.ReplaceAll(s, old, replacement)
				}
				bb = []byte(s)
			}

			files[path] = bb
			return nil
		},
	)
}

// buildPortChanMap gives every port address a channel. Connected ports share
// one. A runtime-function port can also have no connection: when the program
// root is itself a runtime function, its ports are the program's start and stop
// ports, and the caller sends and receives on that channel directly.
func (b Backend) buildPortChanMap(
	connections map[ir.PortAddr]ir.PortAddr,
	funcs []ir.FuncCall,
) (map[ir.PortAddr]string, []string) {
	portsCount := len(connections) * 2
	varNames := make([]string, 0, portsCount)
	addrToChanVar := make(map[ir.PortAddr]string, portsCount)

	for senderAddr, receiverAddr := range connections {
		channelName := fmt.Sprintf(
			"%s_to_%s",
			b.chanVarNameFromPortAddr(senderAddr),
			b.chanVarNameFromPortAddr(receiverAddr),
		)
		addrToChanVar[senderAddr] = channelName
		addrToChanVar[receiverAddr] = channelName
		varNames = append(varNames, channelName)
	}

	for i := range funcs {
		for _, addrs := range [][]ir.PortAddr{funcs[i].IO.In, funcs[i].IO.Out} {
			for _, addr := range addrs {
				if _, ok := addrToChanVar[addr]; ok {
					continue
				}
				channelName := b.chanVarNameFromPortAddr(addr)
				addrToChanVar[addr] = channelName
				varNames = append(varNames, channelName)
			}
		}
	}

	return addrToChanVar, varNames
}

func (b Backend) chanVarNameFromPortAddr(addr ir.PortAddr) string {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	var s string
	if addr.IsArray {
		s = fmt.Sprintf("%s_%s_%d", addr.Path, addr.Port, addr.Idx)
	} else {
		s = fmt.Sprintf("%s_%s", addr.Path, addr.Port)
	}
	return handleSpecialChars(s)
}

func (b Backend) buildPortTypeData(
	portTypes map[ir.PortAddr]*ir.Message,
) ([]templatePortTypeDef, []templatePortTypeEntry, error) {
	if len(portTypes) == 0 {
		return nil, nil, nil
	}

	addrs := make([]ir.PortAddr, 0, len(portTypes))
	for addr := range portTypes {
		addrs = append(addrs, addr)
	}
	sort.Slice(addrs, func(i, j int) bool {
		if addrs[i].Path != addrs[j].Path {
			return addrs[i].Path < addrs[j].Path
		}
		return addrs[i].Port < addrs[j].Port
	})

	exprToVar := make(map[string]string, len(addrs))
	defs := make([]templatePortTypeDef, 0, len(addrs))
	entries := make([]templatePortTypeEntry, 0, len(addrs))

	for _, addr := range addrs {
		expr, err := b.getMessageString(portTypes[addr])
		if err != nil {
			return nil, nil, fmt.Errorf("emit port type for %s: %w", addr.String(), err)
		}
		varName, exists := exprToVar[expr]
		if !exists {
			varName = fmt.Sprintf("portType%d", len(defs))
			exprToVar[expr] = varName
			defs = append(defs, templatePortTypeDef{
				VarName: varName,
				Expr:    expr,
			})
		}
		entries = append(entries, templatePortTypeEntry{
			Path:    addr.Path,
			Port:    addr.Port,
			VarName: varName,
		})
	}

	return defs, entries, nil
}

// NewBackend constructs a Go code-generation backend with optional external
// runtime import path and NEVADEBUG instrumentation settings.
func NewBackend(runtimeImportPath string, nevaDebug NevaDebug) Backend {
	return Backend{
		externalRuntimePath: runtimeImportPath,
		nevaDebug:           nevaDebug,
	}
}
