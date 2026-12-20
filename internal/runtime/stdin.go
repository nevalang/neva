package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
)

// stdinChunkSize is the largest piece of input one Read call hands over.
const stdinChunkSize = 32 * 1024

// StdinReader serves one input stream to runtime functions so that a node
// waiting for input returns as soon as its run is cancelled.
//
// Go cannot interrupt a blocking Read on process stdin: a terminal or pipe has
// no read deadline, and Close does not wake the reader. So one goroutine owns
// every Read call and hands each chunk to the node that asks next, while nodes
// wait for that handoff in a select on their context. After a cancellation the
// goroutine may stay blocked in Read until input or EOF arrives; it keeps the
// chunk it then reads for the next request, so later runs in the same process
// continue from the same position.
type StdinReader struct {
	// src is the stream read by the single reader goroutine.
	src io.Reader
	// err is the terminal Read error, usually io.EOF. Once it is set the
	// reader goroutine has exited and no chunk will follow.
	err error
	// chunks hands one Read result at a time from the goroutine to a node.
	chunks chan stdinChunk
	// turn admits one node at a time. The holder owns pending and err.
	turn chan struct{}
	// pending holds bytes received but not yet returned, in stream order.
	pending []byte
	// startOnce starts the reader goroutine on the first request, so a program
	// that never reads stdin never consumes it.
	startOnce sync.Once
}

// stdinChunk is the result of one Read call on the source stream.
type stdinChunk struct {
	err  error
	data []byte
}

// NewStdinReader creates a reader over src. Production code uses Stdin; tests
// pass a pipe.
func NewStdinReader(src io.Reader) *StdinReader {
	return &StdinReader{
		src:    src,
		chunks: make(chan stdinChunk),
		turn:   make(chan struct{}, 1),
	}
}

// processStdin is the only reader of os.Stdin, because stdin is process-wide.
//
//nolint:gochecknoglobals // stdin is process-wide, so its single reader must be too.
var processStdin = NewStdinReader(os.Stdin)

// Stdin returns the process-wide reader of os.Stdin shared by every run.
func Stdin() *StdinReader {
	return processStdin
}

// ReadLine returns the next line including its trailing newline. The last
// line may lack one. It returns io.EOF when no input is left, and an error
// wrapping ctx.Err() when ctx is done first; the unread input then stays for
// the next request.
func (r *StdinReader) ReadLine(ctx context.Context) ([]byte, error) {
	if !r.acquire(ctx) {
		return nil, stopped(ctx)
	}
	defer r.release()

	for {
		if i := bytes.IndexByte(r.pending, '\n'); i >= 0 {
			line := r.pending[: i+1 : i+1]
			r.pending = r.pending[i+1:]
			return line, nil
		}
		if r.err != nil {
			if len(r.pending) > 0 {
				line := r.pending
				r.pending = nil
				return line, nil
			}
			return nil, r.err
		}
		if !r.receive(ctx) {
			return nil, stopped(ctx)
		}
	}
}

// ReadAll returns all input up to EOF, like io.ReadAll. It returns an error
// wrapping ctx.Err() when ctx is done first; the input received so far stays
// for the next request.
func (r *StdinReader) ReadAll(ctx context.Context) ([]byte, error) {
	if !r.acquire(ctx) {
		return nil, stopped(ctx)
	}
	defer r.release()

	for r.err == nil {
		if !r.receive(ctx) {
			return nil, stopped(ctx)
		}
	}

	data := r.pending
	r.pending = nil
	if data == nil {
		data = []byte{}
	}
	if errors.Is(r.err, io.EOF) {
		return data, nil
	}
	return data, r.err
}

// acquire waits for this node's turn to read, or for ctx to be done.
// A done ctx wins even when the turn is free, so a cancelled node takes no input.
func (r *StdinReader) acquire(ctx context.Context) bool {
	select {
	case r.turn <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	if ctx.Err() != nil {
		r.release()
		return false
	}
	return true
}

// stopped reports that a read ended because ctx is done; errors.Is still
// matches context.Canceled or context.DeadlineExceeded.
func stopped(ctx context.Context) error {
	return fmt.Errorf("stdin read stopped: %w", ctx.Err())
}

// release ends the current node's turn.
func (r *StdinReader) release() {
	<-r.turn
}

// receive appends the next chunk to pending, starting the reader goroutine on
// first use. It returns false when ctx is done first. The caller holds the
// turn and has checked that err is nil, so a chunk will still arrive.
func (r *StdinReader) receive(ctx context.Context) bool {
	r.startOnce.Do(func() {
		go r.readLoop()
	})

	select {
	case <-ctx.Done():
		return false
	case chunk := <-r.chunks:
		if len(r.pending) == 0 {
			r.pending = chunk.data
		} else {
			r.pending = append(r.pending, chunk.data...)
		}
		r.err = chunk.err
		return true
	}
}

// readLoop reads src until the first error and hands every result to a node.
// The channel is unbuffered, so it reads at most one chunk ahead of the nodes.
func (r *StdinReader) readLoop() {
	for {
		buf := make([]byte, stdinChunkSize)
		n, err := r.src.Read(buf)
		if n == 0 && err == nil {
			continue
		}
		r.chunks <- stdinChunk{data: buf[:n], err: err}
		if err != nil {
			return
		}
	}
}
