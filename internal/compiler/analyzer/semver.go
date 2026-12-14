package analyzer

import (
	"fmt"

	"github.com/Masterminds/semver/v3"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/pkg"
	src "github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
)

// semverCheck ensures that module is compatible with existing compiler
// by checking it's version against semver. It uses minor as major.
func (a Analyzer) semverCheck(mod src.Module, modRef core.ModuleRef) *compiler.Error {
	moduleVersion, semverErr := semver.NewVersion(mod.Manifest.LanguageVersion)
	if semverErr != nil {
		return &compiler.Error{
			Message: fmt.Sprintf(
				"`neva: %s` in the manifest of %s is not a valid version",
				mod.Manifest.LanguageVersion, moduleName(modRef),
			),
			Note: "The `neva:` field of the manifest must be a version like `1.2.3`.",
			Help: []string{fmt.Sprintf("set it to the version of your compiler: `neva: %s`", pkg.Version)},
		}
	}

	compilerVersion, semverErr := semver.NewVersion(pkg.Version)
	if semverErr != nil {
		return compiler.NewInternalError("compiler version %#q is not a valid version: %v", pkg.Version, semverErr)
	}

	// major versions should be strictly equal
	// if got major more than ours, then compatibility in that program is broken
	// and vice versa if got major less than ours
	if moduleVersion.Major() != compilerVersion.Major() {
		return incompatibleCompilerVersionError(modRef, mod.Manifest.LanguageVersion)
	}

	// if majors are equal, then minor should be less or equal
	// so we make sure module don't want any features we don't have
	if moduleVersion.Minor() > compilerVersion.Minor() {
		return incompatibleCompilerVersionError(modRef, mod.Manifest.LanguageVersion)
	}

	// at this point we sure we have same majors and got.Minor >= want.Minor

	// if module's minor is less than ours then we don't care about patches
	// because with newer minor we sure have all the patches of the previous one
	if moduleVersion.Minor() < compilerVersion.Minor() {
		// note that we don't fix previous minors and instead force to update
		return nil
	}

	// if we here then we sure than minors are equal (as well as majors)
	// this is the only case where we actually care about patches

	// it's ok if we have some patches that module doesn't rely on
	// but it's not ok if module a wants some patch we don't really have
	if moduleVersion.Patch() > compilerVersion.Patch() {
		return incompatibleCompilerVersionError(modRef, mod.Manifest.LanguageVersion)
	}

	// versions are strictly equal
	return nil
}

// moduleName describes a module for the user; the workspace module has the path `@`.
func moduleName(modRef core.ModuleRef) string {
	if modRef.Path == "@" {
		return "the workspace module"
	}
	return fmt.Sprintf("module `%v`", modRef)
}

func incompatibleCompilerVersionError(modRef core.ModuleRef, requiredVersion string) *compiler.Error {
	manifest := "the module manifest (neva.yaml or neva.yml)"
	if modRef.Path == "@" {
		manifest = "the workspace manifest (neva.yaml or neva.yml)"
	}

	return &compiler.Error{
		Message: fmt.Sprintf(
			"%s requires Neva %v, but the compiler is %v",
			moduleName(modRef), requiredVersion, pkg.Version,
		),
		Note: "A module needs a compiler of the same major version that is not older than the module's `neva:` version.",
		Help: []string{
			"update Neva: `neva upgrade`",
			"change the `neva:` version in " + manifest,
		},
	}
}
