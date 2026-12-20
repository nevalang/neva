package runtime

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// newPipeStdin returns a StdinReader over a fresh pipe and the pipe's writer.
func newPipeStdin(t *testing.T) (*StdinReader, *os.File) {
	t.Helper()

	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		t.Fatalf("Pipe() error = %v", err)
	}
	t.Cleanup(func() {
		_ = pipeW.Close()
		_ = pipeR.Close()
	})
	return NewStdinReader(pipeR), pipeW
}

// write sends data to the pipe and fails the test on error.
func write(t *testing.T, pipeW *os.File, data string) {
	t.Helper()

	if _, err := pipeW.WriteString(data); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
}

// readLine calls ReadLine with a one-second limit and returns its text.
func readLine(t *testing.T, stdin *StdinReader) (string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	line, err := stdin.ReadLine(ctx)
	return string(line), err
}

func TestStdinReaderReadsLinesThenEOF(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	write(t, pipeW, "first\nsecond\nlast")
	if err := pipeW.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	for _, want := range []string{"first\n", "second\n", "last"} {
		got, err := readLine(t, stdin)
		if err != nil || got != want {
			t.Fatalf("ReadLine() = (%q, %v), want (%q, nil)", got, err, want)
		}
	}
	if got, err := readLine(t, stdin); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadLine() at end = (%q, %v), want io.EOF", got, err)
	}
	if got, err := readLine(t, stdin); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadLine() after EOF = (%q, %v), want io.EOF", got, err)
	}
}

// TestStdinReaderCancelWhileBlocked checks that a waiting ReadLine returns
// promptly on cancellation, and that input written later reaches the next
// request instead of being lost with the cancelled one.
func TestStdinReaderCancelWhileBlocked(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := stdin.ReadLine(ctx)
		result <- err
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ReadLine() after cancel error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ReadLine() did not return within 1s of cancellation")
	}

	write(t, pipeW, "after\n")
	if got, err := readLine(t, stdin); err != nil || got != "after\n" {
		t.Fatalf("ReadLine() after cancelled read = (%q, %v), want (%q, nil)", got, err, "after\n")
	}
}

func TestStdinReaderReadAllAfterLine(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	write(t, pipeW, "line\nrest\nof input")
	if err := pipeW.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got, err := readLine(t, stdin); err != nil || got != "line\n" {
		t.Fatalf("ReadLine() = (%q, %v), want (%q, nil)", got, err, "line\n")
	}
	data, err := stdin.ReadAll(t.Context())
	if err != nil || string(data) != "rest\nof input" {
		t.Fatalf("ReadAll() = (%q, %v), want (%q, nil)", data, err, "rest\nof input")
	}
	data, err = stdin.ReadAll(t.Context())
	if err != nil || len(data) != 0 {
		t.Fatalf("ReadAll() at EOF = (%q, %v), want empty and nil", data, err)
	}
}

// TestStdinReaderReadAllCancelKeepsInput checks that input received by a
// cancelled ReadAll is returned by the next one.
func TestStdinReaderReadAllCancelKeepsInput(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	write(t, pipeW, "before ")

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := stdin.ReadAll(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ReadAll() error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("ReadAll() returned after %v, want within 1s", elapsed)
	}

	write(t, pipeW, "after")
	if err := pipeW.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	data, err := stdin.ReadAll(t.Context())
	if err != nil || string(data) != "before after" {
		t.Fatalf("ReadAll() = (%q, %v), want (%q, nil)", data, err, "before after")
	}
}

// TestStdinReaderLongLine checks a line longer than one Read chunk.
func TestStdinReaderLongLine(t *testing.T) {
	t.Parallel()

	stdin, pipeW := newPipeStdin(t)
	long := strings.Repeat("x", 3*stdinChunkSize)
	go func() {
		if _, err := pipeW.WriteString(long + "\n"); err != nil {
			t.Errorf("Write() error = %v", err)
		}
		if err := pipeW.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	got, err := readLine(t, stdin)
	if err != nil || got != long+"\n" {
		t.Fatalf("ReadLine() = (len %d, %v), want len %d", len(got), err, len(long)+1)
	}
}
