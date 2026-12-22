package runtime

import (
	"context"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func assertPanicEquals(t *testing.T, want string, fn func()) {
	t.Helper()

	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("expected panic %q, got none", want)
		}
		got, ok := recovered.(string)
		if !ok || got != want {
			t.Fatalf("panic mismatch:\n got: %v\nwant: %q", recovered, want)
		}
	}()

	fn()
}

func TestEnablePortTypeValidationSingleOutport(t *testing.T) {
	t.Parallel()

	self := int64(0)
	errType := messages.ReflectType{Nodes: []messages.ReflectTypeNode{
		{
			Kind: messages.ReflectTypeStruct,
			Fields: []messages.ReflectStructField{
				{Name: "child", Node: 1},
				{Name: "text", Node: 2},
			},
		},
		{
			Kind: messages.ReflectTypeUnion,
			Cases: []messages.ReflectUnionCase{
				{Tag: "None"},
				{Tag: "Some", Data: &self},
			},
		},
		{Kind: messages.ReflectTypeString},
	}}

	ch := make(chan OrderedMsg, 1)
	addr := PortAddr{Path: "submatch/out", Port: "err"}
	out := NewSingleOutport(NewTracer(), addr, NoEffectInterceptor{}, ch)

	prog := Program{
		FuncCalls: []FuncCall{
			{
				Ref: "regexp_submatch",
				IO: IO{
					Out: NewOutports(map[string]Outport{
						"err": NewOutport(out, nil),
					}),
				},
			},
		},
	}

	EnablePortTypeValidation(prog, map[PortAddr]messages.ReflectType{
		addr: errType,
	})

	// Valid error message succeeds.
	validErr := messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("text", messages.NewStringMsg("bad pattern")),
		messages.NewStructField("child", messages.NewUnionMsg("None", nil)),
	})
	if !out.Send(context.Background(), validErr) {
		t.Fatal("expected valid error send to succeed")
	}
	<-ch

	// Mismatched StringMsg on error port panics before entering the channel.
	assertPanicEquals(
		t,
		"runtime type mismatch on port submatch/out:err: expected struct{child: union{None, Some <recursive>}, text: string}, got string",
		func() {
			out.Send(context.Background(), messages.NewStringMsg("bad pattern"))
		},
	)
	if len(ch) != 0 {
		t.Fatal("invalid message must not be delivered to channel")
	}
}

func TestEnablePortTypeValidationArrayOutport(t *testing.T) {
	t.Parallel()

	ch0 := make(chan OrderedMsg, 1)
	ch1 := make(chan OrderedMsg, 1)
	addr := PortAddr{Path: "fan_out/out", Port: "data"}
	arrOut := NewArrayOutport(NewTracer(), addr, NoEffectInterceptor{}, []chan<- OrderedMsg{ch0, ch1})

	prog := Program{
		FuncCalls: []FuncCall{
			{
				Ref: "fan_out",
				IO: IO{
					Out: NewOutports(map[string]Outport{
						"data": NewOutport(nil, arrOut),
					}),
				},
			},
		},
	}

	EnablePortTypeValidation(prog, map[PortAddr]messages.ReflectType{
		addr: {Nodes: []messages.ReflectTypeNode{{Kind: messages.ReflectTypeInt}}},
	})

	if !arrOut.Send(context.Background(), 0, messages.NewIntMsg(1)) {
		t.Fatal("expected valid array send to succeed")
	}
	<-ch0

	assertPanicEquals(
		t,
		"runtime type mismatch on port fan_out/out:data[1]: expected int, got string",
		func() {
			arrOut.Send(context.Background(), 1, messages.NewStringMsg("bad"))
		},
	)

	if !arrOut.SendAll(context.Background(), messages.NewIntMsg(2)) {
		t.Fatal("expected valid SendAll to succeed")
	}
	<-ch0
	<-ch1

	assertPanicEquals(
		t,
		"runtime type mismatch on port fan_out/out:data: expected int, got bool",
		func() {
			arrOut.SendAll(context.Background(), messages.NewBoolMsg(true))
		},
	)
	if len(ch0) != 0 || len(ch1) != 0 {
		t.Fatal("invalid SendAll message must not be delivered to any slot")
	}
}

func TestEnablePortTypeValidationRejectsNilOnAnyPort(t *testing.T) {
	t.Parallel()

	ch := make(chan OrderedMsg, 1)
	addr := PortAddr{Path: "in", Port: "start"}
	start := NewSingleOutport(NewTracer(), addr, NoEffectInterceptor{}, ch)

	EnablePortTypeValidation(Program{Start: start}, nil)

	if !start.Send(context.Background(), messages.NewStructMsg(nil)) {
		t.Fatal("expected valid start send to succeed")
	}
	<-ch

	assertPanicEquals(
		t,
		"runtime type mismatch on port in:start: expected any, got <nil>",
		func() {
			start.Send(context.Background(), nil)
		},
	)
}
