package compiler_test

import (
	"context"
	"testing"

	"github.com/nevalang/neva/internal/compiler"
	"github.com/nevalang/neva/internal/compiler/ir"
	"github.com/nevalang/neva/pkg/ast"
	"github.com/nevalang/neva/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestCompileSharesIRBetweenTargets(t *testing.T) {
	t.Parallel()

	pipeline := &recordingPipeline{}
	newTarget := func(dir string) compiler.Target {
		return compiler.Target{
			Dir: dir,
			Backend: executableBackend(func(dst string, program *ir.Program, trace bool) error {
				require.Equal(t, dir, dst)
				require.Same(t, &pipeline.program, program)
				require.True(t, trace)
				pipeline.steps = append(pipeline.steps, dst)
				return nil
			}),
		}
	}

	programCompiler := compiler.New(pipeline, pipeline, pipeline, pipeline, pipeline)
	require.NoError(t, programCompiler.Compile(t.Context(), compiler.CompilerInput{
		Targets:       []compiler.Target{newTarget("ir"), newTarget("native")},
		MainPkgPath:   "src",
		Mode:          compiler.ModeExecutable,
		EmitTraceFile: true,
	}))
	require.Equal(t, []string{"build", "parse", "analyze", "desugar", "generate", "ir", "native"}, pipeline.steps)
}

type recordingPipeline struct {
	program ir.Program
	steps   []string
}

func (p *recordingPipeline) Build(context.Context, string) (compiler.RawBuild, string, *compiler.Error) {
	p.steps = append(p.steps, "build")
	return compiler.RawBuild{}, ".", nil
}

func (p *recordingPipeline) ParseModules(map[core.ModuleRef]compiler.RawModule) (map[core.ModuleRef]ast.Module, *compiler.Error) {
	p.steps = append(p.steps, "parse")
	return nil, nil
}

func (p *recordingPipeline) Analyze(build ast.Build, _ string) (ast.Build, *compiler.Error) {
	p.steps = append(p.steps, "analyze")
	return build, nil
}

func (p *recordingPipeline) Desugar(build ast.Build) (ast.Build, error) {
	p.steps = append(p.steps, "desugar")
	return build, nil
}

func (p *recordingPipeline) Generate(ast.Build, string) (*ir.Program, error) {
	p.steps = append(p.steps, "generate")
	return &p.program, nil
}

func (*recordingPipeline) GenerateForComponent(ast.Build, string, string) (*ir.Program, error) {
	panic("unexpected library IR generation")
}

type executableBackend func(string, *ir.Program, bool) error

func (emit executableBackend) EmitExecutable(dst string, program *ir.Program, trace bool) error {
	return emit(dst, program, trace)
}

func (executableBackend) EmitLibrary(string, []compiler.LibraryExport, bool) error {
	panic("unexpected library emission")
}
