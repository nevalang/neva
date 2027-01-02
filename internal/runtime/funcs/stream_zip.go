package funcs

import (
	"context"
	"sync"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamZip struct{}

//nolint:cyclop,gocognit,gocyclo // Zip synchronizes two stream lifecycles in one state machine.
func (streamZip) Create(
	runtimeIO runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	leftIn, err := singleInport(runtimeIO, "left")
	if err != nil {
		return nil, err
	}

	rightIn, err := singleInport(runtimeIO, "right")
	if err != nil {
		return nil, err
	}

	resOut, err := singleOutport(runtimeIO, "res")
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			leftOpen, rightOpen, ok := waitStreamOpens(ctx, leftIn, rightIn)
			if !ok {
				return
			}
			if !resOut.Send(ctx, zipOpenMsg(leftOpen.Msg, rightOpen.Msg), leftOpen, rightOpen) {
				return
			}

			for {
				left, right, received := receiveStreamPairDataOrClose(ctx, leftIn, rightIn)
				if !received {
					return
				}

				if left.closed || right.closed {
					if !resOut.Send(ctx, messages.NewStreamCloseMsg(), left.ordered, right.ordered) {
						return
					}
					if !left.closed {
						drainStreamUntilClose(ctx, leftIn)
					}
					if !right.closed {
						drainStreamUntilClose(ctx, rightIn)
					}
					break
				}

				zipped := messages.NewStructMsg(
					[]messages.StructField{
						messages.NewStructField("left", left.data),
						messages.NewStructField("right", right.data),
					},
				)

				if !resOut.Send(ctx, messages.NewStreamDataMsg(zipped), left.ordered, right.ordered) {
					return
				}
			}
		}
	}, nil
}

func zipOpenMsg(leftOpen, rightOpen messages.Msg) messages.UnionMsg {
	leftHint, leftOK := messages.StreamOpenSizeHint(leftOpen)
	rightHint, rightOK := messages.StreamOpenSizeHint(rightOpen)
	if (leftOK && leftHint == 0) || (rightOK && rightHint == 0) {
		return messages.NewStreamOpenWithSizeHintMsg(0)
	}
	if leftOK && rightOK {
		return messages.NewStreamOpenWithSizeHintMsg(max(0, min(leftHint, rightHint)))
	}
	return messages.NewStreamOpenMsg()
}

type streamEvent struct {
	data    messages.Msg
	ordered runtime.OrderedMsg
	closed  bool
}

// waitStreamOpens receives the opening event from both streams concurrently.
func waitStreamOpens(
	ctx context.Context,
	leftIn, rightIn runtime.SingleInport,
) (runtime.OrderedMsg, runtime.OrderedMsg, bool) {
	var (
		leftOpen, rightOpen runtime.OrderedMsg
		leftOK, rightOK     bool
		group               sync.WaitGroup
	)

	group.Go(func() {
		leftOpen, leftOK = waitStreamOpen(ctx, leftIn)
	})
	group.Go(func() {
		rightOpen, rightOK = waitStreamOpen(ctx, rightIn)
	})
	group.Wait()

	return leftOpen, rightOpen, leftOK && rightOK
}

type streamReceiver interface {
	Receive(ctx context.Context) (runtime.OrderedMsg, bool)
}

func waitStreamOpen(ctx context.Context, in streamReceiver) (runtime.OrderedMsg, bool) {
	for {
		msg, ok := in.Receive(ctx)
		if !ok {
			return runtime.OrderedMsg{}, false
		}
		if messages.IsStreamOpen(msg.Msg) {
			return msg, true
		}
	}
}

// receiveStreamPairDataOrClose receives the next relevant event from both streams concurrently.
func receiveStreamPairDataOrClose(
	ctx context.Context,
	leftIn, rightIn runtime.SingleInport,
) (streamEvent, streamEvent, bool) {
	for {
		leftMsg, rightMsg, received := receive2(ctx, leftIn, rightIn)
		if !received {
			return streamEvent{}, streamEvent{}, false
		}

		leftData, leftClosed, leftAccepted := decodeStreamDataOrClose(leftMsg.Msg)
		rightData, rightClosed, rightAccepted := decodeStreamDataOrClose(rightMsg.Msg)
		if leftAccepted && rightAccepted {
			return streamEvent{ordered: leftMsg, data: leftData, closed: leftClosed},
				streamEvent{ordered: rightMsg, data: rightData, closed: rightClosed},
				true
		}
	}
}

// decodeStreamDataOrClose classifies a stream event relevant to zip processing.
//
//nolint:ireturn // Stream payloads are messages.Msg values by contract.
func decodeStreamDataOrClose(msg messages.Msg) (messages.Msg, bool, bool) {
	switch {
	case messages.IsStreamData(msg):
		return messages.StreamDataValue(msg), false, true
	case messages.IsStreamClose(msg):
		return nil, true, true
	default:
		return nil, false, false
	}
}

func drainStreamUntilClose(ctx context.Context, in streamReceiver) {
	for {
		msg, ok := in.Receive(ctx)
		if !ok {
			return
		}
		if messages.IsStreamClose(msg.Msg) {
			return
		}
	}
}
