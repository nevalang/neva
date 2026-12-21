// Package analyzer implements source code static semantic analysis.
// It's important to keep errors as human-readable as possible
// because they are what end-user is facing when something goes wrong.
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
package analyzer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/nevalang/neva/internal/compiler"
	ts "github.com/nevalang/neva/internal/compiler/typesystem"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

type Analyzer struct {
	resolver ts.Resolver
}

// AnalyzeBuild analyzes a build. When mainPkgName is non-empty,
// analyzer treats the build as an executable entry. When mainPkgName is empty,
// analyzer only analyzes the build as a library.
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) Analyze(build src.Build, mainPkgName string) (src.Build, *compiler.Error) {
	if mainPkgName == "" {
		return a.analyzeBuild(build)
	}

	meta := core.Meta{
		Location: core.Location{
			ModRef:  build.EntryModRef,
			Package: mainPkgName,
		},
	}

	entryMod, ok := build.Modules[build.EntryModRef]
	if !ok {
		internal := compiler.NewInternalError("entry module %#q is missing from the build", build.EntryModRef)
		internal.Meta = &meta
		return src.Build{}, internal
	}

	if _, ok := entryMod.Packages[mainPkgName]; !ok {
		return src.Build{}, &compiler.Error{
			Message: fmt.Sprintf("package %#q is not found in %s", mainPkgName, moduleName(build.EntryModRef)),
			Note:    mainPkgNote + " It must be a package of the current module.",
			Help:    []string{"pass the path of a package that defines `Main`: `neva run <package>`"},
			Meta:    &meta,
		}
	}

	scope := src.NewScope(build, meta.Location)

	if err := a.mainSpecificPkgValidation(mainPkgName, entryMod, scope); err != nil {
		return src.Build{}, compiler.Error{Meta: &meta}.Wrap(err)
	}

	analyzedBuild, err := a.analyzeBuild(build)
	if err != nil {
		return src.Build{}, compiler.Error{Meta: &meta}.Wrap(err)
	}

	return analyzedBuild, nil
}

func (a Analyzer) analyzeBuild(build src.Build) (src.Build, *compiler.Error) {
	analyzedMods := make(map[core.ModuleRef]src.Module, len(build.Modules))

	for _, modRef := range sortedModRefs(build) {
		mod := build.Modules[modRef]
		if err := a.semverCheck(mod, modRef); err != nil {
			return src.Build{}, err
		}

		analyzedPkgs, err := a.analyzeModule(modRef, build)
		if err != nil {
			return src.Build{}, err
		}

		analyzedMods[modRef] = src.Module{
			Manifest: mod.Manifest,
			Packages: analyzedPkgs,
		}
	}

	return src.Build{
		EntryModRef: build.EntryModRef,
		Modules:     analyzedMods,
	}, nil
}

func (a Analyzer) analyzeModule(modRef core.ModuleRef, build src.Build) (map[string]src.Package, *compiler.Error) {
	if modRef != build.EntryModRef && modRef.Version == "" {
		return nil, &compiler.Error{
			Message: fmt.Sprintf("dependency module %#q has no version", modRef),
			Note:    "Every dependency must be pinned to a version.",
			Meta: &core.Meta{
				Location: core.Location{
					ModRef: modRef,
				},
			},
		}
	}

	location := core.Location{ModRef: modRef}
	mod := build.Modules[modRef]

	if len(mod.Packages) == 0 {
		return nil, &compiler.Error{
			Message: moduleName(modRef) + " has no packages",
			Note:    "A module consists of packages: directories with `.neva` files.",
			Meta: &core.Meta{
				Location: location,
			},
		}
	}

	pkgsCopy := make(map[string]src.Package, len(mod.Packages))
	//nolint:exptostd // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	maps.Copy(pkgsCopy, mod.Packages)

	for _, pkgName := range slices.Sorted(maps.Keys(pkgsCopy)) {
		pkg := pkgsCopy[pkgName]
		scope := src.NewScope(build, core.Location{
			ModRef:  modRef,
			Package: pkgName,
		})

		resolvedPkg, err := a.analyzePkg(pkg, scope)
		if err != nil {
			return nil, compiler.Error{
				Meta: &core.Meta{
					Location: core.Location{
						Package: pkgName,
					},
				},
			}.Wrap(err)
		}

		pkgsCopy[pkgName] = resolvedPkg
	}

	return pkgsCopy, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzePkg(pkg src.Package, scope src.Scope) (src.Package, *compiler.Error) {
	if len(pkg) == 0 {
		return nil, &compiler.Error{
			Message: fmt.Sprintf("package %#q has no files", scope.Location().Package),
			Note:    "A package consists of one or more `.neva` files.",
			Meta: &core.Meta{
				Location: *scope.Location(),
			},
		}
	}

	// preallocate
	analyzedFiles := make(map[string]src.File, len(pkg))
	for _, fileName := range slices.Sorted(maps.Keys(pkg)) {
		file := pkg[fileName]
		if err := validateFileImports(file.Imports); err != nil {
			return nil, err
		}
		analyzedFiles[fileName] = src.File{
			Imports:  file.Imports,
			Entities: make(map[string]src.Entity, len(file.Entities)),
		}
	}

	for result := range pkg.Entities() {
		relocatedScope := scope.Relocate(core.Location{
			ModRef:   scope.Location().ModRef,
			Package:  scope.Location().Package,
			Filename: result.FileName,
		})

		analyzedEntity, err := a.analyzeEntity(result.EntityName, result.Entity, relocatedScope)
		if err != nil {
			return nil, compiler.Error{
				Meta: result.Entity.Meta(),
			}.Wrap(err)
		}

		analyzedFiles[result.FileName].Entities[result.EntityName] = analyzedEntity
	}

	// Usage is checked on the source package after every entity is valid,
	// so references are known to resolve and diagnostics stay in source terms.
	if err := validateUnused(pkg); err != nil {
		return nil, err
	}

	return analyzedFiles, nil
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) analyzeEntity(entityName string, entity src.Entity, scope src.Scope) (src.Entity, *compiler.Error) {
	resolvedEntity := src.Entity{
		IsPublic: entity.IsPublic,
		Kind:     entity.Kind,
	}

	isStd := scope.Location().ModRef.Path == "std"
	isBuiltin := isBuiltinLocation(scope.Location())

	if err := validateBuiltinShadowing(entityName, &entity, &scope, isBuiltin); err != nil {
		return src.Entity{}, err
	}

	if err := validateEntityComments(entityName, &entity); err != nil {
		return src.Entity{}, err
	}

	switch entity.Kind {
	case src.TypeEntity:
		resolvedTypeDef, err := a.analyzeType(
			entity.Type,
			scope,
			analyzeTypeDefParams{allowEmptyBody: isStd, name: entityName},
		)
		if err != nil {
			meta := entity.Type.Meta
			return src.Entity{}, compiler.Error{
				Meta: &meta,
			}.Wrap(err)
		}
		resolvedEntity.Type = resolvedTypeDef
	case src.ConstEntity:
		resolvedConst, err := a.analyzeConst(entity.Const, scope)
		if err != nil {
			meta := entity.Const.Meta
			return src.Entity{}, compiler.Error{
				Meta: &meta,
			}.Wrap(err)
		}
		resolvedEntity.Const = resolvedConst
	case src.InterfaceEntity:
		resolvedInterface, err := a.analyzeInterface(
			entity.Interface,
			scope,
			analyzeInterfaceParams{
				owner:              "interface `" + entityName + "`",
				allowEmptyInports:  false,
				allowEmptyOutports: false,
			})
		if err != nil {
			meta := entity.Interface.Meta
			return src.Entity{}, compiler.Error{
				Meta: &meta,
			}.Wrap(err)
		}
		resolvedEntity.Interface = resolvedInterface
	case src.ComponentEntity:
		analyzedVersions, err := a.analyzeComponentVersions(entityName, entity.Component, &scope, isBuiltin)
		if err != nil {
			return src.Entity{}, err
		}
		resolvedEntity.Component = analyzedVersions
	default:
		internal := compiler.NewInternalError("entity %#q has unknown kind `%v`", entityName, entity.Kind)
		internal.Meta = entity.Meta()
		return src.Entity{}, internal
	}

	return resolvedEntity, nil
}

// analyzeComponentVersions analyzes every component declared under one entity name.
// Only the builtin package may declare several of them.
func (a Analyzer) analyzeComponentVersions(
	entityName string,
	versions []src.Component,
	scope *src.Scope,
	isBuiltin bool,
) ([]src.Component, *compiler.Error) {
	if err := validateComponentOverloading(entityName, versions, isBuiltin); err != nil {
		return nil, err
	}
	analyzedVersions := make([]src.Component, 0, len(versions))
	//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for _, component := range versions {
		analyzedComponent, err := a.analyzeComponent(entityName, component, *scope)
		if err != nil {
			return nil, compiler.Error{
				Meta: &component.Meta,
			}.Wrap(err)
		}
		analyzedVersions = append(analyzedVersions, analyzedComponent)
	}
	return analyzedVersions, nil
}

func isBuiltinLocation(loc *core.Location) bool {
	return loc.ModRef.Path == "std" && loc.Package == "builtin"
}

// validateBuiltinShadowing rejects top-level declarations outside std/builtin
// that have the same name as an exported entity in std/builtin.
func validateBuiltinShadowing(
	entityName string,
	entity *src.Entity,
	scope *src.Scope,
	isBuiltin bool,
) *compiler.Error {
	if isBuiltin {
		return nil
	}

	builtinEntity, ok := scope.BuiltinEntity(entityName)
	if !ok || !builtinEntity.IsPublic {
		return nil
	}

	kind := declarationNoun(entity.Kind)
	return &compiler.Error{
		Message: fmt.Sprintf(
			"%s %#q shadows a builtin %s",
			kind,
			entityName,
			declarationNoun(builtinEntity.Kind),
		),
		Note: "Names from the builtin package are available in every package and can't be shadowed.",
		Help: []string{fmt.Sprintf("rename %s %#q", kind, entityName)},
		Meta: entity.Meta(),
	}
}

// validateComponentOverloading rejects overloaded components outside std/builtin.
// Overloading is a builtin facility, as in Go; every other package declares one
// component per name.
func validateComponentOverloading(entityName string, versions []src.Component, isBuiltin bool) *compiler.Error {
	if isBuiltin || len(versions) < 2 {
		return nil
	}

	return &compiler.Error{
		Message: fmt.Sprintf("component %#q is declared %d times", entityName, len(versions)),
		Note:    "Only the builtin package allows several components with the same name.",
		Help:    []string{"give each component its own name"},
		Meta:    &versions[1].Meta,
	}
}

func MustNew(resolver ts.Resolver) Analyzer {
	return Analyzer{resolver: resolver}
}

// sortedModRefs returns module refs in deterministic order:
// entry module first, then the rest by path and version.
func sortedModRefs(build src.Build) []core.ModuleRef {
	refs := slices.Collect(maps.Keys(build.Modules))
	slices.SortFunc(refs, func(left, right core.ModuleRef) int {
		if leftEntry, rightEntry := left == build.EntryModRef, right == build.EntryModRef; leftEntry != rightEntry {
			if leftEntry {
				return -1
			}
			return 1
		}
		return cmp.Or(
			cmp.Compare(left.Path, right.Path),
			cmp.Compare(left.Version, right.Version),
		)
	})
	return refs
}
