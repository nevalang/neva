package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

const (
	mainSignatureNote = "`Main` is the entry point of the program: it has one inport `start` " +
		"and one outport `stop`, both of type `any`."
	mainSignatureHelp = "`def Main(start any) (stop any)`"
)

// mainSignatureError builds an error about the signature of `Main`.
func mainSignatureError(message string, meta *core.Meta) *compiler.Error {
	return &compiler.Error{
		Message: message,
		Note:    mainSignatureNote,
		Help:    []string{"declare it as " + mainSignatureHelp},
		Meta:    meta,
	}
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeMainComponent(cmp src.Component, scope src.Scope) *compiler.Error {
	if len(cmp.TypeParams.Params) != 0 {
		return &compiler.Error{
			Message: "component `Main` has type parameters",
			Note:    mainSignatureNote,
			Help:    []string{"remove the type parameters: " + mainSignatureHelp},
			Meta:    &cmp.TypeParams.Meta,
		}
	}

	if err := a.analyzeMainFlowIO(cmp.IO); err != nil {
		return compiler.Error{Meta: &cmp.Interface.Meta}.Wrap(err)
	}

	if err := a.analyzeMainComponentNodes(cmp.Nodes, scope); err != nil {
		return compiler.Error{Meta: &cmp.Meta}.Wrap(err)
	}

	return nil
}

//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeMainFlowIO(io src.IO) *compiler.Error {
	if len(io.In) != 1 {
		return mainSignatureError(fmt.Sprintf("component `Main` has %d inports", len(io.In)), &io.Meta)
	}
	if len(io.Out) != 1 {
		return mainSignatureError(fmt.Sprintf("component `Main` has %d outports", len(io.Out)), &io.Meta)
	}

	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	enterInport, ok := io.In["start"]
	if !ok {
		return mainSignatureError("component `Main` has no inport `start`", &io.Meta)
	}

	if err := a.analyzeMainComponentPort("inport", "start", enterInport); err != nil {
		return err
	}

	exitOutport, ok := io.Out["stop"]
	if !ok {
		return mainSignatureError("component `Main` has no outport `stop`", &io.Meta)
	}

	if err := a.analyzeMainComponentPort("outport", "stop", exitOutport); err != nil {
		return compiler.Error{Meta: &exitOutport.Meta}.Wrap(err)
	}

	return nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeMainComponentPort(kind, name string, port src.Port) *compiler.Error {
	if port.IsArray {
		return mainSignatureError(fmt.Sprintf("%s %#q of component `Main` is an array port", kind, name), &port.Meta)
	}
	if !(src.Scope{}).IsTopType(port.TypeExpr) {
		return mainSignatureError(
			fmt.Sprintf("%s %#q of component `Main` has type %#q", kind, name, port.TypeExpr.String()),
			&port.Meta,
		)
	}
	return nil
}

func (Analyzer) analyzeMainComponentNodes(
	nodes map[string]src.Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
) *compiler.Error {
	for _, nodeName := range keysBySourceOrder(nodes, metaOfNode) {
		node := nodes[nodeName]
		if _, err := scope.GetComponent(node.EntityRef); err != nil {
			return &compiler.Error{
				Message: err.Error(),
				Meta:    &node.EntityRef.Meta,
			}
		}
	}
	return nil
}
