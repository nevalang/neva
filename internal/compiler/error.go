package compiler

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nevalang/neva/pkg/core"
)

// Error is a compiler diagnostic. Its parts follow
// docs/developer/compiler-errors.md: Meta is where it happened, Message is the
// headline, Note is the language rule, and each Help entry is one concrete fix.
//
//nolint:recvcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
type Error struct {
	Meta    *core.Meta
	child   *Error
	Message string
	Note    string
	Help    []string
}

func (e Error) Wrap(child *Error) *Error {
	e.child = child
	return &e
}

func (e Error) Unwrap() *Error {
	for e.child != nil {
		e = *e.child
	}
	return &e
}

// Error renders the deepest error in the chain for terminal output:
//
//	<location>: error: <message>
//	  note: <note>
//	  help: <help>
func (e *Error) Error() string {
	current := e.Unwrap()

	var builder strings.Builder
	if current.Meta != nil {
		// Packages and manifests have no source position, only a location.
		if current.Meta.Start.Line == 0 {
			fmt.Fprintf(&builder, "%v: ", current.Meta.Location)
		} else {
			fmt.Fprintf(&builder, "%v:%v: ", current.Meta.Location, current.Meta.Start)
		}
	}
	builder.WriteString("error: ")
	builder.WriteString(current.Message)
	if current.Note != "" {
		builder.WriteString("\n  note: ")
		builder.WriteString(current.Note)
	}
	for _, help := range current.Help {
		builder.WriteString("\n  help: ")
		builder.WriteString(help)
	}

	return builder.String()
}

// NewInternalError reports an impossible compiler state. It must never be used
// for a mistake in the user's program.
func NewInternalError(format string, args ...any) *Error {
	return &Error{
		Message: "internal compiler error: " + fmt.Sprintf(format, args...),
		Note:    "this is a bug in the Neva compiler, not in your program.",
		Help:    []string{"report it with the program that triggered it"},
	}
}

// NewInternalErrorFromPanic turns a recovered panic into an internal compiler
// error. Call it from the deferred function that called recover, while the
// panicking frames are still on the stack.
func NewInternalErrorFromPanic(recovered any) *Error {
	if site := panicSite(); site != "" {
		return NewInternalError("%v (at %s)", recovered, site)
	}
	return NewInternalError("%v", recovered)
}

// panicSite returns the function and source line that panicked, so a bug
// report identifies the failing compiler code without a full stack trace.
func panicSite() string {
	pcs := make([]uintptr, 32)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(1, pcs)])

	afterPanic := false
	for {
		frame, more := frames.Next()
		if frame.Function == "runtime.gopanic" {
			afterPanic = true
		} else if afterPanic && !strings.HasPrefix(frame.Function, "runtime.") {
			name := frame.Function[strings.LastIndex(frame.Function, "/")+1:]
			return fmt.Sprintf("%s, %s:%d", name, filepath.Base(frame.File), frame.Line)
		}
		if !more {
			return ""
		}
	}
}
