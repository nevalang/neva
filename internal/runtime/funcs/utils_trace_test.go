package funcs

import (
	"context"
	"strings"
	"testing"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

func TestTraceFromOrderedMsg_ReconstructsFanInTree(t *testing.T) {
	ctx := context.Background()
	firstCh := make(chan runtime.OrderedMsg, 1)
	secondCh := make(chan runtime.OrderedMsg, 1)
	resCh := make(chan runtime.OrderedMsg, 1)

	firstOut := runtime.NewSingleOutport(runtime.PortAddr{Path: "first/out", Port: "res"}, runtime.NoEffectInterceptor{}, firstCh)
	secondOut := runtime.NewSingleOutport(runtime.PortAddr{Path: "second/out", Port: "res"}, runtime.NoEffectInterceptor{}, secondCh)
	firstIn := runtime.NewSingleInport(firstCh, runtime.PortAddr{Path: "join/in", Port: "first"}, runtime.NoEffectInterceptor{})
	secondIn := runtime.NewSingleInport(secondCh, runtime.PortAddr{Path: "join/in", Port: "second"}, runtime.NoEffectInterceptor{})
	resOut := runtime.NewSingleOutport(runtime.PortAddr{Path: "join/out", Port: "res"}, runtime.NoEffectInterceptor{}, resCh)
	resIn := runtime.NewSingleInport(resCh, runtime.PortAddr{Path: "prog/out", Port: "stop"}, runtime.NoEffectInterceptor{})

	if !firstOut.Send(ctx, messages.NewStringMsg("a")) {
		t.Fatalf("first send failed")
	}
	if !secondOut.Send(ctx, messages.NewStringMsg("b")) {
		t.Fatalf("second send failed")
	}

	firstMsg, ok := firstIn.Receive(ctx)
	if !ok {
		t.Fatalf("first receive failed")
	}
	secondMsg, ok := secondIn.Receive(ctx)
	if !ok {
		t.Fatalf("second receive failed")
	}

	if !resOut.Send(ctx, messages.NewStringMsg("ab"), firstMsg, secondMsg) {
		t.Fatalf("result send failed")
	}
	out, ok := resIn.Receive(ctx)
	if !ok {
		t.Fatalf("result receive failed")
	}

	tree, ok := traceFromOrderedMsg(out)
	if !ok {
		t.Fatalf("expected trace tree")
	}
	if len(tree.Parents) != 2 {
		t.Fatalf("expected 2 parents, got %d", len(tree.Parents))
	}
}

func TestFormatTerminationDataflowTrace_MissingTracePanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic on missing termination trace")
		}
	}()

	_ = formatTerminationDataflowTrace("panic cause dataflow trace", runtime.OrderedMsg{})
}

func TestFormatTerminationDataflowTrace_ContainsSinkAndComponent(t *testing.T) {
	ctx := context.Background()
	ch := make(chan runtime.OrderedMsg, 1)
	out := runtime.NewSingleOutport(runtime.PortAddr{Path: "producer/out", Port: "res"}, runtime.NoEffectInterceptor{}, ch)
	in := runtime.NewSingleInport(ch, runtime.PortAddr{Path: "prog/out", Port: "stop"}, runtime.NoEffectInterceptor{})

	if !out.Send(ctx, messages.NewStringMsg("hello")) {
		t.Fatalf("send failed")
	}
	msg, ok := in.Receive(ctx)
	if !ok {
		t.Fatalf("receive failed")
	}

	got := formatTerminationDataflowTrace("panic cause dataflow trace", msg)
	if !strings.Contains(got, "sink: prog:stop") {
		t.Fatalf("expected sink in formatted trace, got:\n%s", got)
	}
	if !strings.Contains(got, "component: prog") {
		t.Fatalf("expected component in formatted trace, got:\n%s", got)
	}
	if !strings.Contains(got, "prog:stop <- producer") {
		t.Fatalf("expected rtl flow in formatted trace, got:\n%s", got)
	}
}

// TestFormatTerminationDataflowTrace_LongLoopShowsTraceDepth checks that a
// message at the end of a long loop prints runtime.TraceDepth hops and marks
// the older ones as omitted.
func TestFormatTerminationDataflowTrace_LongLoopShowsTraceDepth(t *testing.T) {
	ctx := context.Background()
	ch := make(chan runtime.OrderedMsg, 1)
	out := runtime.NewSingleOutport(runtime.PortAddr{Path: "acc/out", Port: "cur"}, runtime.NoEffectInterceptor{}, ch)
	in := runtime.NewSingleInport(ch, runtime.PortAddr{Path: "acc/in", Port: "upd"}, runtime.NoEffectInterceptor{})

	var prev runtime.OrderedMsg
	for i := range 3*runtime.TraceDepth + 5 {
		if !out.Send(ctx, messages.NewIntMsg(int64(i)), prev) {
			t.Fatalf("send failed")
		}
		received, ok := in.Receive(ctx)
		if !ok {
			t.Fatalf("receive failed")
		}
		prev = received
	}

	got := formatTerminationDataflowTrace("panic cause dataflow trace", prev)
	if hops := strings.Count(got, " <- acc"); hops != runtime.TraceDepth {
		t.Fatalf("printed %d hops, want %d:\n%s", hops, runtime.TraceDepth, got)
	}
	if !strings.HasSuffix(got, "└─ "+omittedTraceHops) {
		t.Fatalf("expected the trace to end with the omission marker, got:\n%s", got)
	}
}
