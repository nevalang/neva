package funcs

import (
	"context"
	"testing"
	"time"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// len_causes_test.go pins that a length creator reports the message it read as the
// cause of the number it sends, which the runtime-function protocol requires for a
// derived result (AGENTS.md, docs/developer/runtime-functions.md).

func TestStringLenKeepsTheInputCause(t *testing.T) {
	t.Parallel()

	io, dataIn, resOut := newUnaryIO()
	handler, err := (stringlen{}).Create(io, nil)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	cancel, done := runHandler(handler)
	ctx := context.Background()
	tracer := runtime.TracerFromIO(io)
	cause := sendTracked(t, ctx, tracer, runtime.PortAddr{Path: "src/out", Port: "data"}, messages.NewStringMsg("héllo"), dataIn)

	select {
	case out := <-resOut:
		if !messages.Equal(out.Msg, messages.NewIntMsg(5)) {
			t.Fatalf("payload = %v, want 5", out)
		}
		assertHopCauseIndexes(t, tracer, out, []runtime.OrderedMsg{cause})
	case <-time.After(time.Second):
		t.Fatal("timeout waiting result")
	}

	cancel()
	<-done
}

func TestMapLenKeepsTheInputCause(t *testing.T) {
	t.Parallel()

	io, dataIn, resOut := newUnaryIO()
	handler, err := (maplen{}).Create(io, nil)
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	cancel, done := runHandler(handler)
	ctx := context.Background()
	tracer := runtime.TracerFromIO(io)
	cause := sendTracked(t, ctx, tracer, runtime.PortAddr{Path: "src/out", Port: "data"},
		messages.NewDictMsg(map[string]messages.Msg{"a": messages.NewIntMsg(1), "b": messages.NewIntMsg(2)}), dataIn)

	select {
	case out := <-resOut:
		if !messages.Equal(out.Msg, messages.NewIntMsg(2)) {
			t.Fatalf("payload = %v, want 2", out)
		}
		assertHopCauseIndexes(t, tracer, out, []runtime.OrderedMsg{cause})
	case <-time.After(time.Second):
		t.Fatal("timeout waiting result")
	}

	cancel()
	<-done
}
