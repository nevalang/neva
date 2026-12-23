package funcs

import (
	"context"
	"fmt"
	"os"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type panicker struct{}

func (p panicker) Create(
	runtimeIO runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	msgIn, err := runtimeIO.In.Single("data")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		panicMsg, ok := msgIn.Receive(ctx)
		if !ok {
			return
		}

		panicProgram(ctx, runtimeIO, fmt.Sprint(panicMsg), panicMsg)
	}, nil
}

// panicProgram is the single implementation of a Neva panic, shared by Panic and
// runtime functions that fail at run time (e.g. integer overflow): it prints
// "panic: <message>" and the dataflow trace of each cause to stderr, then
// terminates the program with exit code 1.
func panicProgram(ctx context.Context, runtimeIO runtime.IO, message string, causes ...runtime.OrderedMsg) {
	if _, err := fmt.Fprintln(os.Stderr, "panic:", message); err != nil {
		panic(err)
	}

	for _, cause := range causes {
		writeTerminationTrace("panic cause dataflow trace", runtimeIO, cause)
	}

	runtime.Terminate(ctx, 1)
}
