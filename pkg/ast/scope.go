package ast

import (
	"errors"
	"fmt"

	"github.com/nevalang/neva/pkg"
	"github.com/nevalang/neva/pkg/core"
	ts "github.com/nevalang/neva/pkg/typesystem"
)

// NewScope returns a new scope with a given location
func NewScope(build Build, location core.Location) Scope {
	return Scope{
		loc:   location,
		build: build,
	}
}

// Scope is entity reference resolver
//

type Scope struct {
	build Build
	loc   core.Location
}

// Location returns a location of the current scope
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) Location() *core.Location {
	return &s.loc
}

// Relocate returns a new scope with a given location
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) Relocate(location core.Location) Scope {
	return Scope{
		loc:   location,
		build: s.build,
	}
}

// IsTopType returns true if expr is a top type (any)
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) IsTopType(expr ts.Expr) bool {
	if expr.Inst == nil {
		return false
	}
	if expr.Inst.Ref.Name != "any" {
		return false
	}
	return expr.Inst.Ref.Pkg == "" || expr.Inst.Ref.Pkg == "builtin"
}

// GetType returns type definition by reference
//
//nolint:gocritic,ireturn // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetType(ref core.EntityRef) (ts.Def, ts.Scope, error) {
	entity, location, err := s.entity(ref)
	if err != nil {
		return ts.Def{}, nil, err
	}
	return entity.Type, s.Relocate(location), nil
}

// Entity returns entity by reference
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) Entity(entityRef core.EntityRef) (Entity, core.Location, error) {
	return s.entity(entityRef)
}

// BuiltinEntity returns the entity with the given name from std/builtin, if present.
//
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) BuiltinEntity(name string) (Entity, bool) {
	stdMod, hasStd := s.build.Modules[core.ModuleRef{Path: "std", Version: pkg.Version}]
	if !hasStd {
		return Entity{}, false
	}
	builtinPkg, hasBuiltin := stdMod.Packages["builtin"]
	if !hasBuiltin {
		return Entity{}, false
	}
	entity, _, found := builtinPkg.Entity(name)
	return entity, found
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetConst(entityRef core.EntityRef) (Const, core.Location, error) {
	entity, loc, err := s.entity(entityRef)
	if err != nil {
		return Const{}, core.Location{}, err
	}

	if entity.Kind != ConstEntity {
		return Const{}, core.Location{}, &LookupError{
			Kind:  LookupWrongKind,
			Name:  entityRef.Name,
			Pkg:   entityRef.Pkg,
			Found: entity.Kind,
		}
	}

	return entity.Const, loc, nil
}

// TODO rename to GetComponents
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetComponent(entityRef core.EntityRef) ([]Component, error) { //nolint:gocritic,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	entity, _, err := s.entity(entityRef)
	if err != nil {
		return nil, err
	}

	if entity.Kind != ComponentEntity {
		return nil, &LookupError{
			Kind:  LookupWrongKind,
			Name:  entityRef.Name,
			Pkg:   entityRef.Pkg,
			Found: entity.Kind,
		}
	}

	return entity.Component, nil
}

// entity is an algorithm that resolves entity reference based on scope's location
//
//nolint:cyclop,funlen,gocognit,gocritic,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) entity(entityRef core.EntityRef) (Entity, core.Location, error) {
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	curMod, ok := s.build.Modules[s.loc.ModRef]
	if !ok {
		return Entity{}, core.Location{}, fmt.Errorf("module not found: %v", s.loc.ModRef)
	}

	curPkg := curMod.Packages[s.loc.Package]
	if !ok {
		return Entity{}, core.Location{}, fmt.Errorf("package not found: %v", s.loc.Package)
	}

	if entityRef.Pkg == "" { // local reference (current package or builtin)
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		entity, fileName, ok := curPkg.Entity(entityRef.Name)
		if ok {
			return entity, core.Location{
				ModRef:   s.loc.ModRef,
				Package:  s.loc.Package,
				Filename: fileName,
			}, nil
		}

		return builtinEntity(s.build.Modules, entityRef.Name, curPkg)
	}

	curFile, ok := curPkg[s.loc.Filename]
	if !ok {
		return Entity{}, core.Location{}, fmt.Errorf("file not found: %v", s.loc.Filename)
	}

	pkgImport, ok := curFile.Imports[entityRef.Pkg]
	if !ok {
		aliases := make([]Candidate, 0, len(curFile.Imports))
		for alias := range curFile.Imports {
			aliases = append(aliases, Candidate{Name: alias})
		}
		return Entity{}, core.Location{}, &LookupError{
			Kind:       LookupUnknownImport,
			Name:       entityRef.Pkg,
			Candidates: sortCandidates(aliases),
		}
	}

	var (
		mod    Module
		modRef core.ModuleRef
	)
	if pkgImport.Module == "@" {
		modRef = s.loc.ModRef // FIXME s.Location.ModRef is where we are now (e.g. std)
		mod = curMod
	} else {
		modRef, ok = curMod.Manifest.Deps[pkgImport.Module]
		if !ok {
			panic(fmt.Errorf("dependency module not found: %v (module key: %v, available deps: %v)", modRef, pkgImport.Module, curMod.Manifest.Deps))
		}
		depMod, ok := s.build.Modules[modRef]
		if !ok {
			return Entity{}, core.Location{}, fmt.Errorf("dependency module not found: %v", modRef)
		}
		mod = depMod
	}

	ref := core.EntityRef{
		Pkg:  pkgImport.Package,
		Name: entityRef.Name,
	}

	entity, fileName, err := mod.Entity(ref)
	if err != nil {
		// Module.Entity knows the package by its path, but the user wrote an import
		// alias: report the alias as written, and for a missing package, the path
		// that the alias imports.
		if lookupErr, ok := errors.AsType[*LookupError](err); ok {
			lookupErr.Pkg = entityRef.Pkg
			if lookupErr.Kind == LookupUnknownPackage {
				lookupErr.Name = pkgImport.Package
			}
		}
		return Entity{}, core.Location{}, err
	}

	if !entity.IsPublic {
		return Entity{}, core.Location{}, &LookupError{
			Kind:  LookupNotPublic,
			Name:  entityRef.Name,
			Pkg:   entityRef.Pkg,
			Found: entity.Kind,
		}
	}

	return entity, core.Location{
		ModRef:   modRef,
		Package:  pkgImport.Package,
		Filename: fileName,
	}, nil
}

// builtinEntity looks up a local name that the current package doesn't define
// in the builtin package of std.
func builtinEntity(modules map[core.ModuleRef]Module, name string, curPkg Package) (Entity, core.Location, error) {
	stdModRef := core.ModuleRef{Path: "std", Version: pkg.Version}
	stdMod, ok := modules[stdModRef]
	if !ok {
		return Entity{}, core.Location{}, fmt.Errorf("std module not found: %v", stdModRef)
	}

	entity, fileName, err := stdMod.Entity(core.EntityRef{Pkg: "builtin", Name: name})
	if err != nil {
		// A local name is looked up in the current package and then in builtin,
		// so suggestions come from both.
		if lookupErr, ok := errors.AsType[*LookupError](err); ok && lookupErr.Kind == LookupUnknownEntity {
			lookupErr.Candidates = sortCandidates(append(curPkg.candidates(false), lookupErr.Candidates...))
		}
		return Entity{}, core.Location{}, err
	}

	return entity, core.Location{
		ModRef:   stdModRef,
		Package:  "builtin",
		Filename: fileName,
	}, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetNodeIOByPortAddr(
	nodes map[string]Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr PortAddr,
) (IO, error) {
	node, ok := nodes[portAddr.Node]
	if !ok {
		return IO{}, fmt.Errorf("node '%s' not found", portAddr.Node)
	}

	entity, _, err := s.entity(node.EntityRef)
	if err != nil {
		return IO{}, fmt.Errorf("get entity: %w", err)
	}

	if entity.Kind == InterfaceEntity {
		return entity.Interface.IO, nil
	}

	if len(entity.Component) == 1 {
		return entity.Component[0].IO, nil
	} else if len(entity.Component) > 1 {
		return entity.Component[*node.OverloadIndex].IO, nil
	}

	return IO{}, errors.New("component not found")
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetFirstInportName(
	nodes map[string]Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr PortAddr,
) (string, error) {
	io, err := s.GetNodeIOByPortAddr(nodes, portAddr)
	if err != nil {
		return "", err
	}

	for inport := range io.In {
		return inport, nil
	}

	return "", errors.New("first inport not found")
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetEntityKind(entityRef core.EntityRef) (EntityKind, error) {
	entity, _, err := s.entity(entityRef)
	if err != nil {
		return "", err
	}

	return entity.Kind, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (s Scope) GetFirstOutportName(
	nodes map[string]Node,
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	portAddr PortAddr,
) (string, error) {
	io, err := s.GetNodeIOByPortAddr(nodes, portAddr)
	if err != nil {
		return "", err
	}

	for outport := range io.Out {
		return outport, nil
	}

	return "", errors.New("first outport not found")
}
