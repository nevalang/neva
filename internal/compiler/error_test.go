package compiler

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nevalang/neva/pkg/core"
)

// The rendered error follows the anatomy in docs/developer/compiler-errors.md.
func TestErrorRendersAllParts(t *testing.T) {
	t.Parallel()

	err := &Error{
		Meta: &core.Meta{
			Location: core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "main", Filename: "main"},
			Start:    core.Position{Line: 7, Column: 1},
		},
		Message: "outport `println:err` is not connected",
		Note:    "Neva doesn't allow dropping errors: every `:err` outport must be handled.",
		Help: []string{
			"connect it: `println:err -> ...`",
			"add `?` to the node to pass the error to the parent's `:err`",
		},
	}

	require.Equal(t, "main/main.neva:7:1: error: outport `println:err` is not connected\n"+
		"  note: Neva doesn't allow dropping errors: every `:err` outport must be handled.\n"+
		"  help: connect it: `println:err -> ...`\n"+
		"  help: add `?` to the node to pass the error to the parent's `:err`", err.Error())
}

// Only the deepest error of a wrapped chain is rendered.
func TestErrorRendersDeepest(t *testing.T) {
	t.Parallel()

	err := Error{Message: "outer"}.Wrap(&Error{Message: "inner", Help: []string{"fix it"}})

	require.Equal(t, "error: inner\n  help: fix it", err.Error())
}

// A recovered panic becomes an internal compiler error that names the panic site.
func TestNewInternalErrorFromPanic(t *testing.T) {
	t.Parallel()

	var err *Error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = NewInternalErrorFromPanic(recovered)
			}
		}()
		panicForTest()
	}()

	require.NotNil(t, err)
	require.Contains(t, err.Message, "internal compiler error: boom (at compiler.panicForTest, error_test.go:")
	require.Equal(t, "this is a bug in the Neva compiler, not in your program.", err.Note)
	require.Equal(t, []string{"report it with the program that triggered it"}, err.Help)
}

func panicForTest() {
	panic("boom")
}

// A location without a source position, such as a package, is printed alone.
func TestErrorRendersLocationWithoutPosition(t *testing.T) {
	t.Parallel()

	err := &Error{
		Meta:    &core.Meta{Location: core.Location{ModRef: core.ModuleRef{Path: "@"}, Package: "app"}},
		Message: "component `Main` is not defined in package `app`",
	}

	require.Equal(t, "app: error: component `Main` is not defined in package `app`", err.Error())
}
