package runtime

import (
	"context"
	goruntime "runtime"
	"slices"
	"sync"
	"testing"

	"github.com/nevalang/neva/internal/runtime/messages"
)

func resetRuntimeTraceStateForTests() { counter.Store(0) }

//nolint:gocyclo,cyclop // test intentionally validates full hop shape in one place.
func TestTraceStore_Linear(t *testing.T) {
	resetRuntimeTraceStateForTests()
	ch := make(chan OrderedMsg, 1)
	out := NewSingleOutport(PortAddr{Path: "producer/out", Port: "res"},
		NoEffectInterceptor{},
		ch,
	)
	in := NewSingleInport(ch,
		PortAddr{Path: "consumer/in", Port: "data"},
		NoEffectInterceptor{},
	)

	ctx := context.Background()
	if !out.Send(ctx, messages.NewStringMsg("hello")) {
		t.Fatalf("send failed")
	}

	got, ok := in.Receive(ctx)
	if !ok {
		t.Fatalf("receive failed")
	}

	if got.index == 0 {
		t.Fatalf("expected ordered message index")
	}

	hop := got.TraceHop()
	if hop == nil {
		t.Fatalf("expected trace hop")
	}
	if len(hop.Causes()) != 0 {
		t.Fatalf("expected root hop parents to be empty, got %v", hop.causeIndexes())
	}
	if sender := hop.Sender(); sender.Path != "producer/out" || sender.Port != "res" {
		t.Fatalf("unexpected sender hop: %#v", sender)
	}
	if receiver, ok := hop.Receiver(); !ok || receiver.Path != "consumer/in" || receiver.Port != "data" {
		t.Fatalf("unexpected receiver hop: %#v", receiver)
	}
}

func TestTraceStore_ForwardedMessageTracksParent(t *testing.T) {
	resetRuntimeTraceStateForTests()
	ctx := context.Background()
	ch1 := make(chan OrderedMsg, 1)
	ch2 := make(chan OrderedMsg, 1)

	out1 := NewSingleOutport(PortAddr{Path: "step1/out", Port: "res"},
		NoEffectInterceptor{},
		ch1,
	)
	in1 := NewSingleInport(ch1,
		PortAddr{Path: "step2/in", Port: "data"},
		NoEffectInterceptor{},
	)
	out2 := NewSingleOutport(PortAddr{Path: "step2/out", Port: "res"},
		NoEffectInterceptor{},
		ch2,
	)
	in2 := NewSingleInport(ch2,
		PortAddr{Path: "step3/in", Port: "data"},
		NoEffectInterceptor{},
	)

	if !out1.Send(ctx, messages.NewStringMsg("x")) {
		t.Fatalf("first send failed")
	}
	mid, ok := in1.Receive(ctx)
	if !ok {
		t.Fatalf("first receive failed")
	}
	if !out2.Send(ctx, mid) {
		t.Fatalf("second send failed")
	}
	last, ok := in2.Receive(ctx)
	if !ok {
		t.Fatalf("second receive failed")
	}

	hop := last.TraceHop()
	if hop == nil {
		t.Fatalf("expected trace hop")
	}
	if len(hop.Causes()) != 1 {
		t.Fatalf("expected one parent for hop %d, got ids=%v", hop.Index(), hop.causeIndexes())
	}
	if hop.Causes()[0] != mid.TraceHop() {
		t.Fatalf("expected parent link to forwarded message hop, got ids=%v parent=%d", hop.causeIndexes(), mid.index)
	}
}

type testFanInCreator struct{}

func (testFanInCreator) Create(io IO, _ messages.Msg) (func(context.Context), error) {
	firstIn, err := io.In.Single("first")
	if err != nil {
		return nil, err
	}
	secondIn, err := io.In.Single("second")
	if err != nil {
		return nil, err
	}
	thirdIn, err := io.In.Single("third")
	if err != nil {
		return nil, err
	}
	resOut, err := io.Out.Single("res")
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		var firstMsg, secondMsg, thirdMsg OrderedMsg
		var firstOK, secondOK, thirdOK bool

		var waitGroup sync.WaitGroup
		waitGroup.Go(func() {
			firstMsg, firstOK = firstIn.Receive(ctx)
		})
		waitGroup.Go(func() {
			secondMsg, secondOK = secondIn.Receive(ctx)
		})
		waitGroup.Go(func() {
			thirdMsg, thirdOK = thirdIn.Receive(ctx)
		})
		waitGroup.Wait()

		if !firstOK || !secondOK || !thirdOK {
			return
		}

		outMsg := messages.NewListMsg([]messages.Msg{firstMsg, secondMsg, thirdMsg})
		_ = resOut.Send(ctx, outMsg, firstMsg, secondMsg, thirdMsg)
	}, nil
}

//nolint:gocyclo,cyclop // test intentionally exercises multi-parent fan-in setup end to end.
func TestTraceStore_FanInTracksAllParents(t *testing.T) {
	resetRuntimeTraceStateForTests()
	baseCtx := context.Background()
	handlerCtx := baseCtx
	sendCtx := baseCtx
	recvCtx := baseCtx
	firstCh := make(chan OrderedMsg, 1)
	secondCh := make(chan OrderedMsg, 1)
	thirdCh := make(chan OrderedMsg, 1)
	resCh := make(chan OrderedMsg, 1)

	firstOut := NewSingleOutport(PortAddr{Path: "first/out", Port: "res"}, NoEffectInterceptor{}, firstCh)
	secondOut := NewSingleOutport(PortAddr{Path: "second/out", Port: "res"}, NoEffectInterceptor{}, secondCh)
	thirdOut := NewSingleOutport(PortAddr{Path: "third/out", Port: "res"}, NoEffectInterceptor{}, thirdCh)
	resIn := NewSingleInport(resCh, PortAddr{Path: "prog/out", Port: "stop"}, NoEffectInterceptor{})

	firstIn := NewSingleInport(firstCh, PortAddr{Path: "fanin/in", Port: "first"}, NoEffectInterceptor{})
	secondIn := NewSingleInport(secondCh, PortAddr{Path: "fanin/in", Port: "second"}, NoEffectInterceptor{})
	thirdIn := NewSingleInport(thirdCh, PortAddr{Path: "fanin/in", Port: "third"}, NoEffectInterceptor{})
	resOut := NewSingleOutport(PortAddr{Path: "fanin/out", Port: "res"}, NoEffectInterceptor{}, resCh)

	handler, err := testFanInCreator{}.Create(IO{
		In: NewInports(map[string]Inport{
			"first":  NewInport(nil, firstIn),
			"second": NewInport(nil, secondIn),
			"third":  NewInport(nil, thirdIn),
		}),
		Out: NewOutports(map[string]Outport{
			"res": NewOutport(resOut, nil),
		}),
	}, nil)
	if err != nil {
		t.Fatalf("create handler failed: %v", err)
	}

	go handler(handlerCtx)
	if !firstOut.Send(sendCtx, messages.NewStringMsg("a")) {
		t.Fatalf("first send failed")
	}
	if !secondOut.Send(sendCtx, messages.NewStringMsg("b")) {
		t.Fatalf("second send failed")
	}
	if !thirdOut.Send(sendCtx, messages.NewStringMsg("c")) {
		t.Fatalf("third send failed")
	}

	last, ok := resIn.Receive(recvCtx)
	if !ok {
		t.Fatalf("receive failed")
	}

	hop := last.TraceHop()
	if hop == nil {
		t.Fatalf("expected trace hop")
	}
	if len(hop.Causes()) != 3 {
		t.Fatalf("expected 3 parent indexes, got %v", hop.causeIndexes())
	}
	for _, parentHop := range hop.Causes() {
		if parentHop.Index() == 0 {
			t.Fatalf("expected non-zero parent hop index")
		}
	}
}

func TestTraceStore_ExplicitSendCausesTrackSynthesizedOutput(t *testing.T) {
	resetRuntimeTraceStateForTests()
	ctx := context.Background()
	firstCh := make(chan OrderedMsg, 1)
	secondCh := make(chan OrderedMsg, 1)
	resCh := make(chan OrderedMsg, 1)

	firstOut := NewSingleOutport(PortAddr{Path: "first/out", Port: "res"}, NoEffectInterceptor{}, firstCh)
	secondOut := NewSingleOutport(PortAddr{Path: "second/out", Port: "res"}, NoEffectInterceptor{}, secondCh)
	firstIn := NewSingleInport(firstCh, PortAddr{Path: "join/in", Port: "first"}, NoEffectInterceptor{})
	secondIn := NewSingleInport(secondCh, PortAddr{Path: "join/in", Port: "second"}, NoEffectInterceptor{})
	resOut := NewSingleOutport(PortAddr{Path: "join/out", Port: "res"}, NoEffectInterceptor{}, resCh)
	resIn := NewSingleInport(resCh, PortAddr{Path: "prog/out", Port: "stop"}, NoEffectInterceptor{})

	if !firstOut.Send(ctx, messages.NewStringMsg("a")) {
		t.Fatalf("first send failed")
	}
	if !secondOut.Send(ctx, messages.NewStringMsg("b")) {
		t.Fatalf("second send failed")
	}

	firstOrdered, ok := firstIn.Receive(ctx)
	if !ok {
		t.Fatalf("first receive failed")
	}
	secondOrdered, ok := secondIn.Receive(ctx)
	if !ok {
		t.Fatalf("second receive failed")
	}

	if !resOut.Send(
		ctx,
		messages.NewStringMsg(firstOrdered.Str()+secondOrdered.Str()),
		firstOrdered,
		secondOrdered,
	) {
		t.Fatalf("result send failed")
	}

	last, ok := resIn.Receive(ctx)
	if !ok {
		t.Fatalf("result receive failed")
	}

	hop := last.TraceHop()
	if hop == nil {
		t.Fatalf("expected trace hop")
	}
	want := []*TraceHop{firstOrdered.TraceHop(), secondOrdered.TraceHop()}
	if !slices.Equal(hop.Causes(), want) {
		t.Fatalf("expected 2 explicit parents in send order, got %v", hop.causeIndexes())
	}
}

// sendCausalChain sends count messages where each one is caused by the
// previous, as an accumulator loop does, and returns the last one received.
func sendCausalChain(t *testing.T, count int) OrderedMsg {
	t.Helper()

	ch := make(chan OrderedMsg, 1)
	out := NewSingleOutport(PortAddr{Path: "acc/out", Port: "cur"}, NoEffectInterceptor{}, ch)
	in := NewSingleInport(ch, PortAddr{Path: "acc/in", Port: "upd"}, NoEffectInterceptor{})
	ctx := context.Background()

	var prev OrderedMsg
	for i := range count {
		if !out.Send(ctx, messages.NewIntMsg(int64(i)), prev) {
			t.Fatalf("send %d failed", i)
		}
		received, ok := in.Receive(ctx)
		if !ok {
			t.Fatalf("receive %d failed", i)
		}
		prev = received
	}
	return prev
}

// TestTraceHop_LoopChainIsCapped checks that a message at the end of a long
// causal chain keeps at least TraceDepth levels and at most twice as many.
func TestTraceHop_LoopChainIsCapped(t *testing.T) {
	last := sendCausalChain(t, 10*TraceDepth+7)

	levels := 0
	var bottom *TraceHop
	for hop := last.TraceHop(); hop != nil; levels++ {
		if _, ok := hop.Receiver(); !ok {
			t.Fatalf("hop at level %d lost its receiver", levels+1)
		}
		bottom = hop
		causes := hop.Causes()
		if len(causes) > 1 {
			t.Fatalf("chain hop at level %d has %d causes", levels+1, len(causes))
		}
		hop = nil
		if len(causes) == 1 {
			hop = causes[0]
		}
	}

	if levels < TraceDepth || levels > 2*TraceDepth {
		t.Fatalf("retained %d levels, want between %d and %d", levels, TraceDepth, 2*TraceDepth)
	}
	if !bottom.Truncated() {
		t.Fatalf("expected the oldest retained hop to be marked truncated")
	}
}

// TestTraceHop_CapSharesDiamonds checks that cutting a graph where two causes
// share an ancestor copies that ancestor once.
func TestTraceHop_CapSharesDiamonds(t *testing.T) {
	sender := &PortSlotAddr{PortAddr: PortAddr{Path: "n", Port: "out"}}
	// The chain is 2*TraceDepth-1 levels deep, so left and right stay under
	// the cap and join is the first hop to exceed it.
	chain := OrderedMsg{hop: newTraceHop(1, sender, nil)}
	for i := range 2*TraceDepth - 2 {
		chain = OrderedMsg{hop: newTraceHop(uint64(i+2), sender, []OrderedMsg{chain})}
	}
	left := OrderedMsg{hop: newTraceHop(1000, sender, []OrderedMsg{chain})}
	right := OrderedMsg{hop: newTraceHop(1001, sender, []OrderedMsg{chain})}
	join := newTraceHop(1002, sender, []OrderedMsg{left, right})

	if join.depth > TraceDepth {
		t.Fatalf("join depth = %d, want at most %d", join.depth, TraceDepth)
	}
	if join.Causes()[0].Causes()[0] != join.Causes()[1].Causes()[0] {
		t.Fatalf("expected the shared ancestor to be copied once")
	}
}

// TestTraceHop_LoopMemoryIsBounded checks that a long-running loop does not
// grow the heap with every message it has ever sent.
func TestTraceHop_LoopMemoryIsBounded(t *testing.T) {
	heapAfter := func(count int) uint64 {
		last := sendCausalChain(t, count)
		goruntime.GC()
		var stats goruntime.MemStats
		goruntime.ReadMemStats(&stats)
		goruntime.KeepAlive(last)
		return stats.HeapAlloc
	}

	small := heapAfter(10_000)
	large := heapAfter(200_000)
	// An unbounded trace keeps about 100 bytes per message, 19 MB here.
	const allowedGrowth = 2 << 20
	if large > small+allowedGrowth {
		t.Fatalf("heap grew from %d to %d bytes after 190000 more messages", small, large)
	}
}
