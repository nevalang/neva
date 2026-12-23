package funcs

import (
	"context"
	"sync"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// accumulator backs the private streams.Accumulate node of streams.Reduce.
// It reads the stream itself and waits for the reducer's update of every Data
// frame before it reads the next frame, so Close is only handled after the
// update of the last element has arrived, however long the reducer takes.
type accumulator struct{}

// accumulatorPorts holds the resolved ports of one Accumulate node.
type accumulatorPorts struct {
	initIn   runtime.SingleInport
	dataIn   runtime.SingleInport
	updIn    runtime.SingleInport
	leftOut  runtime.SingleOutport
	rightOut runtime.SingleOutport
	resOut   runtime.SingleOutport
}

// Create resolves the ports and reduces one stream after another.
func (accumulator) Create(runtimeIO runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	var (
		ports accumulatorPorts
		err   error
	)

	for name, inport := range map[string]*runtime.SingleInport{
		"init": &ports.initIn,
		"data": &ports.dataIn,
		"upd":  &ports.updIn,
	} {
		if *inport, err = singleInport(runtimeIO, name); err != nil {
			return nil, err
		}
	}

	for name, outport := range map[string]*runtime.SingleOutport{
		"left":  &ports.leftOut,
		"right": &ports.rightOut,
		"res":   &ports.resOut,
	} {
		if *outport, err = singleOutport(runtimeIO, name); err != nil {
			return nil, err
		}
	}

	return func(ctx context.Context) {
		for ports.reduceStream(ctx) {
		}
	}, nil
}

// reduceStream reduces one stream into one res message and reports whether
// the node may continue. The initial value and the first frame are received
// concurrently because their senders are independent. A stream may start with
// Data instead of Open; an Open inside a stream carries no value and is
// skipped, since there is no new initial value to restart from.
func (p *accumulatorPorts) reduceStream(ctx context.Context) bool {
	acc, frame, received := receive2(ctx, p.initIn, p.dataIn)
	if !received {
		return false
	}

	for {
		switch {
		case messages.IsStreamData(frame.Msg):
			if acc, received = p.step(ctx, acc, frame); !received {
				return false
			}
		case messages.IsStreamClose(frame.Msg):
			// The result is the last update (or the initial value of an empty
			// stream), published because the stream closed.
			return p.resOut.Send(ctx, acc.Msg, acc, frame)
		}

		if frame, received = p.dataIn.Receive(ctx); !received {
			return false
		}
	}
}

// step sends the current value on left and the element of a Data frame on
// right, and receives the reducer's update. The three operations run
// concurrently: a reducer may read left and right in any order, and it may
// pass one of them to its result before it reads the other. Both senders are
// joined before step returns, so none can outlive the element.
func (p *accumulatorPorts) step(
	ctx context.Context,
	acc runtime.OrderedMsg,
	frame runtime.OrderedMsg,
) (runtime.OrderedMsg, bool) {
	var (
		leftOK, rightOK bool
		group           sync.WaitGroup
	)

	group.Go(func() {
		leftOK = p.leftOut.Send(ctx, acc.Msg, acc)
	})
	group.Go(func() {
		rightOK = p.rightOut.Send(ctx, messages.StreamDataValue(frame.Msg), frame)
	})
	upd, updOK := p.updIn.Receive(ctx)
	group.Wait()

	return upd, leftOK && rightOK && updOK
}
