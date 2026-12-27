package funcs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// fileCapture is a test node placed after file_open. It records the *os.File
// behind the received handle, waits for release, then either forwards the
// handle to the program stop port or terminates the run with exitCode.
type fileCapture struct {
	files    chan<- *os.File
	release  <-chan struct{}
	exitCode int
}

// Create implements runtime.FuncCreator for the test node.
func (c fileCapture) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	handleIn, err := rio.In.Single("handle")
	if err != nil {
		return nil, fmt.Errorf("resolve handle inport: %w", err)
	}
	resOut, err := rio.Out.Single("res")
	if err != nil {
		return nil, fmt.Errorf("resolve res outport: %w", err)
	}

	return func(ctx context.Context) {
		handleMsg, ok := handleIn.Receive(ctx)
		if !ok {
			return
		}
		file, err := runtime.FileHandlesFromContext(ctx).Get(handleMsg.Int())
		if err != nil {
			panic(err)
		}
		c.files <- file
		if c.release != nil {
			<-c.release
		}
		if c.exitCode != 0 {
			runtime.Terminate(ctx, c.exitCode)
			return
		}
		resOut.Send(ctx, handleMsg.Msg, handleMsg)
	}, nil
}

// openAndLeakProgram builds start -> file_open -> capture -> stop. The graph
// never closes the opened handle, like a program that drops ReadAllFile:handle.
func openAndLeakProgram() runtime.Program {
	tracer := runtime.NewTracer()
	interceptor := runtime.NoEffectInterceptor{}
	startToOpen := make(chan runtime.OrderedMsg, 1)
	openToCapture := make(chan runtime.OrderedMsg)
	openErr := make(chan runtime.OrderedMsg)
	captureToStop := make(chan runtime.OrderedMsg)

	return runtime.Program{
		Start: runtime.NewSingleOutport(tracer, runtime.PortAddr{Path: "prog", Port: "start"}, interceptor, startToOpen),
		Stop:  runtime.NewSingleInport(tracer, captureToStop, runtime.PortAddr{Path: "prog", Port: "stop"}, interceptor),
		FuncCalls: []runtime.FuncCall{
			{
				Ref: "file_open",
				IO: runtime.IO{
					In: runtime.NewInports(map[string]runtime.Inport{
						"filename": runtime.NewInport(nil, runtime.NewSingleInport(
							tracer, startToOpen, runtime.PortAddr{Path: "open/in", Port: "filename"}, interceptor,
						)),
					}),
					Out: runtime.NewOutports(map[string]runtime.Outport{
						"res": runtime.NewOutport(runtime.NewSingleOutport(
							tracer, runtime.PortAddr{Path: "open/out", Port: "res"}, interceptor, openToCapture,
						), nil),
						"err": runtime.NewOutport(runtime.NewSingleOutport(
							tracer, runtime.PortAddr{Path: "open/out", Port: "err"}, interceptor, openErr,
						), nil),
					}),
				},
			},
			{
				Ref: "capture",
				IO: runtime.IO{
					In: runtime.NewInports(map[string]runtime.Inport{
						"handle": runtime.NewInport(nil, runtime.NewSingleInport(
							tracer, openToCapture, runtime.PortAddr{Path: "capture/in", Port: "handle"}, interceptor,
						)),
					}),
					Out: runtime.NewOutports(map[string]runtime.Outport{
						"res": runtime.NewOutport(runtime.NewSingleOutport(
							tracer, runtime.PortAddr{Path: "capture/out", Port: "res"}, interceptor, captureToStop,
						), nil),
					}),
				},
			},
		},
	}
}

// registryWithCapture returns the stdlib registry plus the capture test node.
func registryWithCapture(capture fileCapture) map[string]runtime.FuncCreator {
	registry := NewRegistry()
	registry["capture"] = capture
	return registry
}

// assertFileClosed fails unless file was closed by the runtime.
func assertFileClosed(t *testing.T, file *os.File) {
	t.Helper()

	if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("Stat() after run error = %v, want os.ErrClosed", err)
	}
}

func TestCallClosesFilesOpenedByTheRun(t *testing.T) {
	t.Parallel()

	path := writeTempFile(t, "hello")
	files := make(chan *os.File, 1)
	registry := registryWithCapture(fileCapture{files: files})

	res, exitCode, err := runtime.Call(context.Background(), openAndLeakProgram(), registry, messages.NewStringMsg(path))
	if err != nil || exitCode != 0 {
		t.Fatalf("Call() = (%v, %d, %v), want success", res, exitCode, err)
	}

	assertFileClosed(t, <-files)
}

func TestCallClosesFilesWhenTheRunExitsWithCode(t *testing.T) {
	t.Parallel()

	path := writeTempFile(t, "hello")
	files := make(chan *os.File, 1)
	registry := registryWithCapture(fileCapture{files: files, exitCode: 3})

	_, exitCode, err := runtime.Call(context.Background(), openAndLeakProgram(), registry, messages.NewStringMsg(path))
	if err != nil || exitCode != 3 {
		t.Fatalf("Call() = (%d, %v), want exit code 3", exitCode, err)
	}

	assertFileClosed(t, <-files)
}

// TestConcurrentCallsOwnTheirFiles runs several Calls that all hold an open
// file at the same time. Each run reads its own file before it ends, so a run
// that closed another run's file would fail the read, and every file must be
// closed once its Call returns.
func TestConcurrentCallsOwnTheirFiles(t *testing.T) {
	t.Parallel()

	const calls = 16
	path := writeTempFile(t, "hello")
	files := make(chan *os.File, calls)
	release := make(chan struct{})
	registry := registryWithCapture(fileCapture{files: files, release: release})

	var wg sync.WaitGroup
	errs := make(chan error, calls)
	for range calls {
		wg.Go(func() {
			_, exitCode, err := runtime.Call(context.Background(), openAndLeakProgram(), registry, messages.NewStringMsg(path))
			if err != nil || exitCode != 0 {
				errs <- errors.Join(err, errors.New("call failed"))
			}
		})
	}

	opened := make([]*os.File, 0, calls)
	for range calls {
		opened = append(opened, <-files)
	}
	for _, file := range opened {
		data, err := io.ReadAll(file)
		if err != nil || string(data) != "hello" {
			t.Fatalf("ReadAll() while all runs are open = (%q, %v), want hello", data, err)
		}
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	for _, file := range opened {
		assertFileClosed(t, file)
	}
}
