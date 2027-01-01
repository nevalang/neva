package runtime

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/nevalang/neva/internal/runtime/messages"
)

//nolint:gochecknoglobals // global monotonic counter shared by all runtime outports.
var counter atomic.Uint64

type FuncCreator interface {
	Create(IO, messages.Msg) (func(context.Context), error)
}

func Run(ctx context.Context, prog Program, registry map[string]FuncCreator) (int, error) {
	_, exitCode, err := call(ctx, prog, registry, messages.NewStructMsg(nil))
	return exitCode, err
}

// Call runs a single request-response round-trip using program Start/Stop.
// It sends the provided input to Start, waits for one message on Stop,
// then cancels and waits for all handlers to finish.
//
//nolint:ireturn,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func Call(ctx context.Context, prog Program, registry map[string]FuncCreator, input messages.Msg) (messages.Msg, int, error) {
	orderedOut, exitCode, err := call(ctx, prog, registry, input)
	if err != nil || exitCode != 0 {
		return nil, exitCode, err
	}
	return orderedOut.Msg, 0, nil
}

// call executes one runtime round-trip and returns the stop-port envelope.
func call(
	ctx context.Context,
	prog Program,
	registry map[string]FuncCreator,
	input messages.Msg,
) (OrderedMsg, int, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	ctx = contextWithCancelFunc(ctx, cancel)
	// Files opened by this run belong to it and are closed when it ends.
	fileHandles := NewFileHandles()
	ctx = contextWithFileHandles(ctx, fileHandles)

	runFuncs, err := deferFuncCalls(prog.FuncCalls, registry)
	if err != nil {
		cancel(nil)
		return OrderedMsg{}, 0, err
	}

	stopResult := make(chan OrderedMsg)
	go func() {
		out, _ := prog.Stop.Receive(ctx)
		cancel(nil) // normal termination
		stopResult <- out
	}()

	funcsFinished := make(chan struct{})
	go func() {
		runFuncs(ctx) // blocks until context is cancelled
		close(funcsFinished)
	}()

	prog.Start.Send(ctx, input)

	<-funcsFinished
	// Every node has returned, so no node can still use a file closed here.
	fileHandles.closeRemaining()
	// The stop receiver runs outside the node handlers and can still be
	// finishing the receive when the graph has no handlers.
	out := <-stopResult

	if exitCode, ok := programExitCodeFromCause(context.Cause(ctx)); ok {
		return OrderedMsg{}, exitCode, nil
	}

	return out, 0, nil
}

func deferFuncCalls(
	funcCalls []FuncCall,
	registry map[string]FuncCreator,
) (func(ctx context.Context), error) {
	handlers, err := createHandlers(funcCalls, registry)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		wg := sync.WaitGroup{}
		for i := range handlers {
			routine := handlers[i]
			wg.Go(func() {
				routine(ctx)
			})
		}
		wg.Wait()
	}, nil
}

func createHandlers(
	funcCalls []FuncCall,
	registry map[string]FuncCreator,
) ([]func(context.Context), error) {
	funcs := make([]func(context.Context), len(funcCalls))

	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	for i, call := range funcCalls {
		creator, ok := registry[call.Ref]
		if !ok {
			return nil, fmt.Errorf("func creator not found: %v", call.Ref)
		}

		handler, err := creator.Create(call.IO, call.Config)
		if err != nil {
			return nil, fmt.Errorf("%v: %w", call.Ref, err)
		}

		funcs[i] = handler
	}

	return funcs, nil
}
