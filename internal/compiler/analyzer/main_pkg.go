package analyzer

import (
	"fmt"

	"github.com/nevalang/neva/internal/compiler"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

const mainPkgNote = "The package passed to `neva run` or `neva build` is the entry point of the program."

// declarationNoun names the kind of an entity the way the user documentation does.
func declarationNoun(kind src.EntityKind) string {
	switch kind {
	case src.ComponentEntity:
		return "component"
	case src.InterfaceEntity:
		return "interface"
	case src.TypeEntity:
		return "type"
	case src.ConstEntity:
		return "constant"
	default:
		return "entity"
	}
}

//nolint:gocritic // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (a Analyzer) mainSpecificPkgValidation(mainPkgName string, mod src.Module, scope src.Scope) *compiler.Error {
	mainPkg := mod.Packages[mainPkgName]

	location := core.Location{
		ModRef:  scope.Location().ModRef,
		Package: mainPkgName,
	}

	entityMain, filename, ok := mainPkg.Entity("Main")
	if !ok {
		return &compiler.Error{
			Message: fmt.Sprintf("component `Main` is not defined in package %#q", mainPkgName),
			Note:    mainPkgNote + " It must define a component `Main`.",
			Help:    []string{"add " + mainSignatureHelp + " with a network to the package"},
			Meta: &core.Meta{
				Location: location,
			},
		}
	}

	location.Filename = filename

	if entityMain.Kind != src.ComponentEntity {
		return &compiler.Error{
			Message: fmt.Sprintf("`Main` is a %s, not a component", declarationNoun(entityMain.Kind)),
			Note:    mainPkgNote + " Its `Main` must be a component.",
			Meta:    entityMain.Meta(),
		}
	}

	scope = scope.Relocate(location)

	if err := validateComponentOverloading("Main", entityMain.Component, false); err != nil {
		return err
	}

	mainComponent := entityMain.Component[0]

	if entityMain.IsPublic {
		return &compiler.Error{
			Message: "component `Main` is exported with `pub`",
			Note:    "The entry point of the program can't be exported.",
			Help:    []string{"remove `pub` from the declaration of `Main`"},
			Meta:    &mainComponent.Meta,
		}
	}

	if err := a.analyzeMainComponent(mainComponent, scope); err != nil {
		return compiler.Error{
			Meta: &mainComponent.Meta,
		}.Wrap(err)
	}

	for result := range mainPkg.Entities() {
		if result.Entity.IsPublic {
			return &compiler.Error{
				Message: fmt.Sprintf(
					"%s %#q is exported with `pub`",
					declarationNoun(result.Entity.Kind), result.EntityName,
				),
				Note: mainPkgNote + " It can't export entities.",
				Help: []string{fmt.Sprintf("remove `pub` from the declaration of %#q", result.EntityName)},
				Meta: result.Entity.Meta(),
			}
		}
	}

	return nil
}
