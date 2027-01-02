package irgen

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler/ir"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// Options configures IR generation. The zero value produces a normal IR program
// without verification metadata.
type Options struct {
	PortTypes      bool
	StreamProtocol bool
}

type Generator struct {
	options Options
}

// WithOptions returns a copy of the generator configured with opts.
func (g Generator) WithOptions(opts Options) Generator {
	g.options = opts
	return g
}

type (
	nodeContext struct {
		portsUsage portsUsage
		path       []string
		node       src.Node
	}

	portsUsage struct {
		in  map[relPortAddr]struct{}
		out map[relPortAddr]struct{}
	}

	relPortAddr struct {
		Idx  *uint8
		Port string
	}
)

func (g Generator) Generate(
	build src.Build,
	mainPkgName string,
) (*ir.Program, error) {
	return g.GenerateForComponent(
		build,
		mainPkgName,
		"Main",
	)
}

// GenerateForComponent builds IR for a given exported component as the root.
// it maps all component inports to the program start payload and all outports
// to the program stop payload, enabling call/return semantics.
func (g Generator) GenerateForComponent(
	build src.Build,
	pkgName string,
	componentName string,
) (*ir.Program, error) {
	// prepare root node context for the target component with ports usage
	scope := src.NewScope(build, core.Location{
		ModRef:   build.EntryModRef,
		Package:  pkgName,
		Filename: "", // file is initially unknown
	})
	entity, loc, err := scope.Entity(core.EntityRef{
		Pkg:  "",
		Name: componentName,
	})
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	// entry point is expected to be not overloaded
	version := entity.Component[0]

	// in and out ports of the root node are expected to be used by runtime
	inUsage := make(map[relPortAddr]struct{}, len(version.IO.In))
	for inName := range version.IO.In {
		inUsage[relPortAddr{Port: inName}] = struct{}{}
	}
	outUsage := make(map[relPortAddr]struct{}, len(version.IO.Out))
	for outName := range version.IO.Out {
		outUsage[relPortAddr{Port: outName}] = struct{}{}
	}

	// A generic root has no caller to choose its type arguments: Go callers of
	// a library export pass any message. It is instantiated with each type
	// parameter's constraint, the same view the analyzer checked it with.
	rootTypeArgs := make([]ts.Expr, len(version.TypeParams.Params))
	for i := range version.TypeParams.Params {
		rootTypeArgs[i] = version.TypeParams.Params[i].Constr
	}

	rootNodeCtx := nodeContext{
		path: []string{},
		node: src.Node{
			EntityRef: core.EntityRef{
				Pkg:  "", // package in reference is empty because entity is local
				Name: componentName,
			},
			TypeArgs: rootTypeArgs,
			Meta:     core.Meta{Location: loc},
		},
		portsUsage: portsUsage{
			in:  inUsage,
			out: outUsage,
		},
	}

	result := &ir.Program{
		Connections: map[ir.PortAddr]ir.PortAddr{},
		Funcs:       []ir.FuncCall{},
		Comment: buildProgramComment(
			build.EntryModRef.Path,
			build.EntryModRef.Version,
			pkgName,
		),
	}
	if g.options.StreamProtocol {
		result.StreamPorts = map[ir.PortAddr]struct{}{}
	}
	if g.options.PortTypes {
		result.PortTypes = map[ir.PortAddr]*ir.Message{}
		if err := g.collectRootInportTypes(version, rootTypeArgs, scope.Relocate(loc), result); err != nil {
			return nil, err
		}
	}

	g.processNode(rootNodeCtx, scope, result)

	return &ir.Program{
		Connections: result.Connections,
		PortTypes:   result.PortTypes,
		StreamPorts: result.StreamPorts,
		Funcs:       result.Funcs,
		Comment:     result.Comment,
	}, nil
}

func buildProgramComment(modulePath, moduleVersion, mainPackage string) string {
	return fmt.Sprintf(
		"// module=%s@%s main=%s compiler=%s",
		modulePath,
		moduleVersion,
		mainPackage,
		pkg.Version,
	)
}

//nolint:cyclop,funlen,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (g Generator) processNode(
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	nodeCtx nodeContext,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	scope src.Scope,
	result *ir.Program,
) {
	entity, location, err := scope.
		Relocate(nodeCtx.node.Meta.Location).
		Entity(nodeCtx.node.EntityRef)
	if err != nil {
		panic(err)
	}

	components := entity.Component
	inportAddrs := g.insertAndReturnInports(nodeCtx)   // for inports we only use parent context because all inports are used
	outportAddrs := g.insertAndReturnOutports(nodeCtx) //  for outports we use both parent context and component's interface

	runtimeFuncRef, version := g.getFuncRef(components, nodeCtx.node)
	if g.options.StreamProtocol {
		componentScope := scope.Relocate(location)
		collectStreamPorts(version.IO.In, componentScope, inportAddrs, result.StreamPorts)
		collectStreamPorts(version.IO.Out, componentScope, outportAddrs, result.StreamPorts)
	}

	if runtimeFuncRef != "" {
		g.emitFuncCall(
			runtimeFuncRef,
			nodeCtx.node,
			version,
			inportAddrs,
			outportAddrs,
			scope,
			scope.Relocate(location),
			result,
		)
		return
	}

	// We use network as a source of true about how subnodes ports instead subnodes interface definitions.
	// We cannot rely on them because there's no information about how many array slots are used (in case of array ports).
	// On the other hand, we believe network has everything we need because program' correctness is verified by analyzer.
	subnodesPortsUsage := g.processNetwork(
		version.Net,
		&scope,
		nodeCtx,
		result,
	)

	// Analyzed nodes refer to this component's type parameters symbolically.
	// Instantiate them with the arguments of this concrete use of the component.
	typeArgs := typeArgsWithConstraints(version.TypeParams.Params, nodeCtx.node.TypeArgs)

	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for subnodeName, subnode := range version.Nodes {
		subnode = instantiateNode(subnode, typeArgs)

		nodePortsUsage, ok := subnodesPortsUsage[subnodeName]
		if !ok {
			panic(fmt.Errorf("node usage not found: %v", subnodeName))
		}

		// TODO e2e test
		// sometimes DI nodes are drilled down
		// example: `handler Pass<T>{handler IHandler<T>}`
		// our component is used like this `Parent{handler FilterOdd<T>}`
		// Parent.handler is not interface, but its component has interface
		// It needs our DI nodes, so we merge our DI with node's DI
		//nolint:nestif // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		if len(nodeCtx.node.DIArgs) > 0 {
			if subnode.DIArgs == nil {
				subnode.DIArgs = make(map[string]src.Node)
			}
			//nolint:gocritic,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			for k, ourDIarg := range nodeCtx.node.DIArgs {
				// FIXME HOC with drilled di arg can't resolve ref to it
				// because it resolves it with its own location
				// rather than with the location, where drilled DI arg was first passed

				// FIXME handle case when DI args drilled anonymously
				// e.g. when we pass Filter{Predicate} so Split{Predicate} works
				// and predicate is k="" figure out by desugarer
				// to do so, we need to take first Split's DI param name and use it instead of k
				// Analyzer probably must check where it's possible to use anonymous DI args and where not
				// without explicit names we would have to traverse all component tree down to the leaf
				// that uses actual dependency, to get its DI name
				// so anonymous DI args are only possible without DI drilling.

				// if sub-node doesn't have DI arg, we just add it
				existing, exists := subnode.DIArgs[k]
				if !exists {
					subnode.DIArgs[k] = ourDIarg
					continue
				}

				// if sub-node has DI arg, we check if it's interface
				// we must relocate scope to the component's location because existing.EntityRef
				// is a local reference (Pkg="") that needs to be resolved in the component's package
				kind, err := scope.Relocate(location).GetEntityKind(existing.EntityRef)
				if err != nil {
					panic(err)
				}

				// if it's interface, we replace it with our DI arg
				// that's how we can drill DI arguments down to composite components
				if kind == src.InterfaceEntity {
					subnode.DIArgs[k] = ourDIarg
				}
			}
		}

		subNodeCtx := nodeContext{
			path:       append(nodeCtx.path, subnodeName),
			portsUsage: nodePortsUsage,
			node:       subnode,
		}

		var scopeToUse src.Scope
		if injectedSubnode, isDISubnode := nodeCtx.node.DIArgs[subnodeName]; isDISubnode {
			subNodeCtx.node = injectedSubnode
			scopeToUse = scope
		} else {
			scopeToUse = scope.Relocate(location)
		}

		g.processNode(subNodeCtx, scopeToUse, result)
	}
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Generator) insertAndReturnInports(nodeCtx nodeContext) []ir.PortAddr {
	inports := make([]ir.PortAddr, 0, len(nodeCtx.portsUsage.in))

	// in valid program all inports are used, so it's safe to depend on nodeCtx and not use component's IO
	// actually we can't use IO because we need to know how many slots are used
	for relAddr := range nodeCtx.portsUsage.in {
		absAddr := ir.PortAddr{
			Path: joinNodePath(nodeCtx.path, "in"),
			Port: relAddr.Port,
		}
		if relAddr.Idx != nil {
			absAddr.IsArray = true
			absAddr.Idx = *relAddr.Idx
		}
		inports = append(inports, absAddr)
	}

	sortPortAddrs(inports)

	return inports
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (Generator) insertAndReturnOutports(nodeCtx nodeContext) []ir.PortAddr {
	outports := make([]ir.PortAddr, 0, len(nodeCtx.portsUsage.out))

	// In a valid (desugared) program all outports are used so it's safe to depend on nodeCtx and not use component's IO.
	// Actually we can't use IO because we need to know how many slots are used.
	for addr := range nodeCtx.portsUsage.out {
		irAddr := ir.PortAddr{
			Path: joinNodePath(nodeCtx.path, "out"),
			Port: addr.Port,
		}
		if addr.Idx != nil {
			irAddr.IsArray = true
			irAddr.Idx = *addr.Idx
		}
		outports = append(outports, irAddr)
	}

	sortPortAddrs(outports)

	return outports
}

func New() Generator {
	return Generator{}
}
