package runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func TestFormatTraceHopFlow_NormalizesSendToReceive(t *testing.T) {
	senderAddr := PortAddr{Path: "http/in", Port: "req"}
	receiverAddr := PortAddr{Path: "parse/in", Port: "data"}
	hop := &TraceHop{
		sender: &PortSlotAddr{PortAddr: senderAddr},
	}
	hop.received(&PortSlotAddr{PortAddr: receiverAddr})

	stats := collectTraceRenderStats(hop)
	got := formatTraceHopFlow(hop, stats, false)
	if got != "parse:data <- http" {
		t.Fatalf("unexpected hop flow: %s", got)
	}
}

func sendAndReceive(t *testing.T, ctx context.Context, src, dst PortAddr, text string) OrderedMsg {
	t.Helper()

	ch := make(chan OrderedMsg, 1)
	out := NewSingleOutport(src, NoEffectInterceptor{}, ch)
	in := NewSingleInport(ch, dst, NoEffectInterceptor{})
	if !out.Send(ctx, messages.NewStringMsg(text)) {
		t.Fatalf("send from %s:%s failed", src.Path, src.Port)
	}
	msg, ok := in.Receive(ctx)
	if !ok {
		t.Fatalf("receive at %s:%s failed", dst.Path, dst.Port)
	}
	return msg
}

func TestFormatTerminationTrace_FanInRendersAllParents(t *testing.T) {
	ctx := context.Background()
	firstMsg := sendAndReceive(t, ctx, PortAddr{Path: "first/out", Port: "res"}, PortAddr{Path: "fanin/in", Port: "first"}, "a")
	secondMsg := sendAndReceive(t, ctx, PortAddr{Path: "second/out", Port: "res"}, PortAddr{Path: "fanin/in", Port: "second"}, "b")
	thirdMsg := sendAndReceive(t, ctx, PortAddr{Path: "third/out", Port: "res"}, PortAddr{Path: "fanin/in", Port: "third"}, "c")

	resCh := make(chan OrderedMsg, 1)
	resOut := NewSingleOutport(PortAddr{Path: "fanin/out", Port: "res"}, NoEffectInterceptor{}, resCh)
	resIn := NewSingleInport(resCh, PortAddr{Path: "prog/out", Port: "stop"}, NoEffectInterceptor{})
	if !resOut.Send(ctx, messages.NewStringMsg("abc"), firstMsg, secondMsg, thirdMsg) {
		t.Fatalf("result send failed")
	}
	out, ok := resIn.Receive(ctx)
	if !ok {
		t.Fatalf("result receive failed")
	}

	formatted := FormatTerminationTrace("panic cause dataflow trace", out)
	for _, want := range []string{"sink: prog:stop", "component: prog", "prog:stop <- fanin"} {
		if !strings.Contains(formatted, want) {
			t.Fatalf("expected %q in formatted trace, got:\n%s", want, formatted)
		}
	}
	if strings.Count(formatted, "fanin:first <- first")+strings.Count(formatted, "fanin:second <- second")+strings.Count(formatted, "fanin:third <- third") < 3 {
		t.Fatalf("expected all fan-in parents, got:\n%s", formatted)
	}
}

func TestFormatTerminationTrace_MissingTracePanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic on missing termination trace")
		}
	}()

	_ = FormatTerminationTrace("panic cause dataflow trace", OrderedMsg{})
}

func TestFormatTerminationTrace_ContainsSinkAndComponent(t *testing.T) {
	ctx := context.Background()
	ch := make(chan OrderedMsg, 1)
	out := NewSingleOutport(PortAddr{Path: "producer/out", Port: "res"}, NoEffectInterceptor{}, ch)
	in := NewSingleInport(ch, PortAddr{Path: "prog/out", Port: "stop"}, NoEffectInterceptor{})

	if !out.Send(ctx, messages.NewStringMsg("hello")) {
		t.Fatalf("send failed")
	}
	msg, ok := in.Receive(ctx)
	if !ok {
		t.Fatalf("receive failed")
	}

	got := FormatTerminationTrace("panic cause dataflow trace", msg)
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

// TestFormatTerminationTrace_LongLoopShowsTraceDepth checks that a message at
// the end of a long loop prints TraceDepth hops and marks older ones omitted.
func TestFormatTerminationTrace_LongLoopShowsTraceDepth(t *testing.T) {
	ctx := context.Background()
	ch := make(chan OrderedMsg, 1)
	out := NewSingleOutport(PortAddr{Path: "acc/out", Port: "cur"}, NoEffectInterceptor{}, ch)
	in := NewSingleInport(ch, PortAddr{Path: "acc/in", Port: "upd"}, NoEffectInterceptor{})

	var prev OrderedMsg
	for i := range 3*TraceDepth + 5 {
		if !out.Send(ctx, messages.NewIntMsg(int64(i)), prev) {
			t.Fatalf("send failed")
		}
		received, ok := in.Receive(ctx)
		if !ok {
			t.Fatalf("receive failed")
		}
		prev = received
	}

	got := FormatTerminationTrace("panic cause dataflow trace", prev)
	if hops := strings.Count(got, " <- acc"); hops != TraceDepth {
		t.Fatalf("printed %d hops, want %d:\n%s", hops, TraceDepth, got)
	}
	if !strings.HasSuffix(got, "└─ "+omittedTraceHops) {
		t.Fatalf("expected the trace to end with the omission marker, got:\n%s", got)
	}
}
