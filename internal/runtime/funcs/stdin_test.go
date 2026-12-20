package funcs

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// newPipeStdin returns a StdinReader over a fresh pipe and the pipe's writer,
// standing in for process stdin.
func newPipeStdin(t *testing.T) (*runtime.StdinReader, *os.File) {
	t.Helper()

	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		t.Fatalf("Pipe() error = %v", err)
	}
	t.Cleanup(func() {
		_ = pipeW.Close()
		_ = pipeR.Close()
	})
	return runtime.NewStdinReader(pipeR), pipeW
}

// startScanln runs a Scanln node over stdin and returns its channels.
func startScanln(
	t *testing.T,
	stdin *runtime.StdinReader,
) (map[string]chan runtime.OrderedMsg, map[string]chan runtime.OrderedMsg, func(), <-chan struct{}) {
	t.Helper()

	rio, inChans, outChans := newIO([]string{"sig"}, []string{"res", "err"})
	handler, err := scanln{stdin: stdin}.Create(rio, nil)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	cancel, done := runHandler(handler)
	return inChans, outChans, cancel, done
}

// signal sends one sig message to a node.
func signal(t *testing.T, inChans map[string]chan runtime.OrderedMsg) {
	t.Helper()

	sendInOrder(t, inChans, []string{"sig"}, map[string]messages.Msg{"sig": emptyStruct()})
}

func TestScanlnReadsLinesThenEOF(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	inChans, outChans, cancel, done := startScanln(t, stdin)
	defer waitForHandler(t, cancel, done)

	if _, err := pipeW.WriteString("3\n  4  \n"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := pipeW.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	signal(t, inChans)
	assertOutputEquals(t, outChans, "res", messages.NewStringMsg("3"), nil)
	signal(t, inChans)
	assertOutputEquals(t, outChans, "res", messages.NewStringMsg("4"), nil)
	signal(t, inChans)
	assertOutputEquals(t, outChans, "err", errFromString("EOF"), nil)
}

func TestScanlnReportsEmptyLine(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	inChans, outChans, cancel, done := startScanln(t, stdin)
	defer waitForHandler(t, cancel, done)

	if _, err := pipeW.WriteString("\n"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}

	signal(t, inChans)
	assertOutputEquals(t, outChans, "err", errFromString("unexpected newline"), nil)
}

// TestScanlnStopsWhileWaitingForInput checks that a Scanln node blocked on
// stdin returns within 1s of its run being cancelled.
func TestScanlnStopsWhileWaitingForInput(t *testing.T) {
	t.Parallel()

	stdin, _ := newPipeStdin(t)
	inChans, _, cancel, done := startScanln(t, stdin)

	signal(t, inChans)
	time.Sleep(50 * time.Millisecond)
	waitForHandler(t, cancel, done)
}

// TestReadAllFileStdinStopsWhileWaitingForInput checks the same for
// io.ReadAllFile on the stdin handle.
func TestReadAllFileStdinStopsWhileWaitingForInput(t *testing.T) {
	t.Parallel()

	stdin, _ := newPipeStdin(t)
	store := runtime.NewFileHandles()
	_, _, outChans := newIO(nil, []string{"res", "handle", "err"})
	resOut := mustSingleOutport(t, outChans, "res")
	handleOut := mustSingleOutport(t, outChans, "handle")
	errOut := mustSingleOutport(t, outChans, "err")

	cancel, done := runHandler(func(ctx context.Context) {
		fileReadAllHandle{stdin: stdin}.handleFileMessage(
			ctx,
			store,
			runtime.OrderedMsg{Msg: messages.NewIntMsg(runtime.StdinFileHandleID)},
			resOut,
			handleOut,
			errOut,
		)
	})

	time.Sleep(50 * time.Millisecond)
	waitForHandler(t, cancel, done)
}

func TestReadAllFileStdinReadsToEOF(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	store := runtime.NewFileHandles()
	_, _, outChans := newIO(nil, []string{"res", "handle", "err"})

	if _, err := pipeW.WriteString("all\nof it"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := pipeW.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	ok := fileReadAllHandle{stdin: stdin}.handleFileMessage(
		t.Context(),
		store,
		runtime.OrderedMsg{Msg: messages.NewIntMsg(runtime.StdinFileHandleID)},
		mustSingleOutport(t, outChans, "res"),
		mustSingleOutport(t, outChans, "handle"),
		mustSingleOutport(t, outChans, "err"),
	)
	if !ok {
		t.Fatal("handleFileMessage() returned false")
	}
	assertOutputEquals(t, outChans, "res", messages.NewBytesMsg([]byte("all\nof it")), nil)
	assertOutputEquals(t, outChans, "handle", messages.NewIntMsg(runtime.StdinFileHandleID), nil)
}
