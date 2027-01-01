package golang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nevalang/neva/internal/compiler/ir"
)

func newMinimalDebugValidationProgram() *ir.Program {
	return &ir.Program{
		Connections: map[ir.PortAddr]ir.PortAddr{
			{Path: "in", Port: "start"}: {Path: "out", Port: "stop"},
		},
	}
}

func TestEmitExecutableDebugValidationEnabled(t *testing.T) {
	t.Parallel()

	dst := t.TempDir()
	backend := NewBackend("", NevaDebug{GraphWiring: true})
	if err := backend.EmitExecutable(dst, newMinimalDebugValidationProgram(), false); err != nil {
		t.Fatalf("EmitExecutable failed: %v", err)
	}

	mainBytes, err := os.ReadFile(filepath.Join(dst, "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if !strings.Contains(string(mainBytes), "runtime.DebugValidation(rprog)") {
		t.Fatalf("expected main.go to call runtime.DebugValidation(rprog)")
	}

	debugBytes, err := os.ReadFile(filepath.Join(dst, "runtime", "debug_validation.go"))
	if err != nil {
		t.Fatalf("read runtime/debug_validation.go: %v", err)
	}
	if !strings.Contains(string(debugBytes), "func DebugValidation(prog Program)") {
		t.Fatalf("expected runtime/debug_validation.go to define DebugValidation")
	}
}

func TestEmitExecutableDebugValidationDisabled(t *testing.T) {
	t.Parallel()

	dst := t.TempDir()
	backend := NewBackend("", NevaDebug{})
	if err := backend.EmitExecutable(dst, newMinimalDebugValidationProgram(), false); err != nil {
		t.Fatalf("EmitExecutable failed: %v", err)
	}

	mainBytes, err := os.ReadFile(filepath.Join(dst, "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if strings.Contains(string(mainBytes), "DebugValidation") {
		t.Fatalf("did not expect main.go to reference DebugValidation when disabled")
	}

	if _, err := os.Stat(filepath.Join(dst, "runtime", "debug_validation.go")); !os.IsNotExist(err) {
		t.Fatalf("expected runtime/debug_validation.go to be omitted when disabled, stat err: %v", err)
	}
}
