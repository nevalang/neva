package funcs

import (
	"context"
	"io"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// int_arithmetic_panic_test.go checks that failed integer arithmetic terminates
// the program like runtime.Panic instead of wrapping or crashing the process.
// The tests replace os.Stderr, so they must not run in parallel.

// TestIntDivByZeroPanicsWithOperandTraces runs int_div on 10 / 0 and expects a
// Neva panic with a trace for each operand and exit code 1.
func TestIntDivByZeroPanicsWithOperandTraces(t *testing.T) {
	prog := binaryFuncProgram(t, "int_div", "div", messages.NewIntMsg(0))

	exitCode, stderr := callCapturingStderr(t, prog, messages.NewIntMsg(10))

	assertArithmeticPanic(t, exitCode, stderr, "panic: integer division by zero: 10 / 0\n", 2)
	for _, sink := range []string{"sink: div:left", "sink: div:right"} {
		if !strings.Contains(stderr, sink) {
			t.Fatalf("stderr has no %q trace:\n%s", sink, stderr)
		}
	}
}

// TestIntShiftByNegativeAmountPanics runs both shifts with a negative amount,
// which would otherwise crash the process with Go's "negative shift amount".
func TestIntShiftByNegativeAmountPanics(t *testing.T) {
	for _, test := range []struct{ ref, wantPanic string }{
		{ref: "int_bitwise_lsh", wantPanic: "panic: negative shift amount: 1 << -1\n"},
		{ref: "int_bitwise_rsh", wantPanic: "panic: negative shift amount: 1 >> -1\n"},
	} {
		t.Run(test.ref, func(t *testing.T) {
			prog := binaryFuncProgram(t, test.ref, "shift", messages.NewIntMsg(-1))

			exitCode, stderr := callCapturingStderr(t, prog, messages.NewIntMsg(1))

			assertArithmeticPanic(t, exitCode, stderr, test.wantPanic, 2)
		})
	}
}

// TestIntNegOfMinIntPanics runs int_neg on the minimum int, whose negation has
// no int64 representation.
func TestIntNegOfMinIntPanics(t *testing.T) {
	prog := unaryFuncProgram("int_neg", "neg")

	exitCode, stderr := callCapturingStderr(t, prog, messages.NewIntMsg(math.MinInt64))

	assertArithmeticPanic(t, exitCode, stderr, "panic: integer overflow: -(-9223372036854775808)\n", 1)
}

// TestIntFromFloatOutOfRangePanics runs int_from_float on values without an
// int64 result, whose Go conversion would differ between platforms.
func TestIntFromFloatOutOfRangePanics(t *testing.T) {
	for _, test := range []struct {
		wantPanic string
		value     float64
	}{
		{value: math.NaN(), wantPanic: "panic: float out of int range: NaN\n"},
		{value: math.Inf(-1), wantPanic: "panic: float out of int range: -Inf\n"},
		{value: 1e19, wantPanic: "panic: float out of int range: 1e+19\n"},
	} {
		t.Run(test.wantPanic, func(t *testing.T) {
			prog := unaryFuncProgram("int_from_float", "int")

			exitCode, stderr := callCapturingStderr(t, prog, messages.NewFloatMsg(test.value))

			assertArithmeticPanic(t, exitCode, stderr, test.wantPanic, 1)
		})
	}
}

// binaryFuncProgram builds a program whose start message feeds the left port of
// the runtime function ref, named node, while right is already waiting on its
// right port with its own trace.
func binaryFuncProgram(t *testing.T, ref, node string, right messages.Msg) runtime.Program {
	t.Helper()
	tracer := runtime.NewTracer()
	interceptor := runtime.NoEffectInterceptor{}
	startToLeft := make(chan runtime.OrderedMsg, 1)
	rightCh := make(chan runtime.OrderedMsg, 1)
	sendTracked(t, context.Background(), tracer, runtime.PortAddr{Path: "const/out", Port: "res"}, right, rightCh)

	return runtime.Program{
		Start: runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "prog", Port: "start"}, interceptor, startToLeft),
		Stop:  runtime.NewSingleInport(tracer, make(chan runtime.OrderedMsg), runtime.PortAddr{Path: "prog", Port: "stop"}, interceptor),
		FuncCalls: []runtime.FuncCall{{
			Ref: ref,
			IO: runtime.IO{
				In: runtime.NewInports(map[string]runtime.Inport{
					"left":  runtime.NewInport(nil, runtime.NewSingleInport(tracer, startToLeft, runtime.PortAddr{Path: node + "/in", Port: "left"}, interceptor)),
					"right": runtime.NewInport(nil, runtime.NewSingleInport(tracer, rightCh, runtime.PortAddr{Path: node + "/in", Port: "right"}, interceptor)),
				}),
				Out: runtime.NewOutports(map[string]runtime.Outport{
					"res": runtime.NewOutport(runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: node + "/out", Port: "res"}, interceptor, make(chan runtime.OrderedMsg, 1)), nil),
				}),
			},
		}},
	}
}

// unaryFuncProgram builds a program whose start message feeds the data port of
// the runtime function ref, named node.
func unaryFuncProgram(ref, node string) runtime.Program {
	tracer := runtime.NewTracer()
	interceptor := runtime.NoEffectInterceptor{}
	startToData := make(chan runtime.OrderedMsg, 1)

	return runtime.Program{
		Start: runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "prog", Port: "start"}, interceptor, startToData),
		Stop:  runtime.NewSingleInport(tracer, make(chan runtime.OrderedMsg), runtime.PortAddr{Path: "prog", Port: "stop"}, interceptor),
		FuncCalls: []runtime.FuncCall{{
			Ref: ref,
			IO: runtime.IO{
				In: runtime.NewInports(map[string]runtime.Inport{
					"data": runtime.NewInport(nil, runtime.NewSingleInport(tracer, startToData, runtime.PortAddr{Path: node + "/in", Port: "data"}, interceptor)),
				}),
				Out: runtime.NewOutports(map[string]runtime.Outport{
					"res": runtime.NewOutport(runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: node + "/out", Port: "res"}, interceptor, make(chan runtime.OrderedMsg, 1)), nil),
				}),
			},
		}},
	}
}

// callCapturingStderr runs prog with NewRegistry and returns its exit code and
// everything written to os.Stderr meanwhile.
func callCapturingStderr(t *testing.T, prog runtime.Program, startMsg messages.Msg) (int, string) {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}
	originalStderr := os.Stderr
	os.Stderr = writer
	defer func() { os.Stderr = originalStderr }()

	captured := make(chan string, 1)
	go func() {
		data, readErr := io.ReadAll(reader)
		if readErr != nil {
			data = append(data, "\nread stderr: "+readErr.Error()...)
		}
		captured <- string(data)
	}()

	_, exitCode, callErr := runtime.Call(context.Background(), prog, NewRegistry(), startMsg)
	_ = writer.Close()
	stderr := <-captured
	if callErr != nil {
		t.Fatalf("unexpected error: %v", callErr)
	}

	return exitCode, stderr
}

func assertArithmeticPanic(t *testing.T, exitCode int, stderr, wantPrefix string, wantTraces int) {
	t.Helper()
	if exitCode != 1 {
		t.Fatalf("exit code = %d, want 1; stderr:\n%s", exitCode, stderr)
	}
	if !strings.HasPrefix(stderr, wantPrefix) {
		t.Fatalf("stderr does not start with %q:\n%s", wantPrefix, stderr)
	}
	if got := strings.Count(stderr, "panic cause dataflow trace"); got != wantTraces {
		t.Fatalf("got %d cause traces, want %d:\n%s", got, wantTraces, stderr)
	}
}
