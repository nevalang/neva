package funcs

import (
	"context"
	"math"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamIntRange struct{}

func (streamIntRange) Create(runtimeIO runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	fromIn, err := singleInport(runtimeIO, "from")
	if err != nil {
		return nil, err
	}

	toIn, err := singleInport(runtimeIO, "to")
	if err != nil {
		return nil, err
	}

	resOut, err := singleOutport(runtimeIO, "res")
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			fromMsg, toMsg, received := receive2(ctx, fromIn, toIn)
			if !received {
				return
			}

			if !sendIntRange(ctx, resOut, fromMsg, toMsg) {
				return
			}
		}
	}, nil
}

// sendIntRange sends one range stream; every frame is caused by both bounds.
func sendIntRange(
	ctx context.Context,
	resOut runtime.SingleOutport,
	fromMsg, toMsg runtime.OrderedMsg,
) bool {
	from, toValue := fromMsg.Int(), toMsg.Int()
	openMsg := rangeOpenMsg(from, toValue)
	if !resOut.Send(ctx, openMsg, fromMsg, toMsg) {
		return false
	}

	if from < toValue {
		return sendAscendingIntRange(ctx, resOut, fromMsg, toMsg)
	}

	if from > toValue {
		return sendDescendingIntRange(ctx, resOut, fromMsg, toMsg)
	}

	return resOut.Send(ctx, messages.NewStreamCloseMsg(), fromMsg, toMsg)
}

func sendAscendingIntRange(
	ctx context.Context,
	resOut runtime.SingleOutport,
	fromMsg, toMsg runtime.OrderedMsg,
) bool {
	for data, toValue := fromMsg.Int(), toMsg.Int(); data < toValue; data++ {
		if !resOut.Send(ctx, messages.NewStreamDataMsg(messages.NewIntMsg(data)), fromMsg, toMsg) {
			return false
		}
	}

	return resOut.Send(ctx, messages.NewStreamCloseMsg(), fromMsg, toMsg)
}

func sendDescendingIntRange(
	ctx context.Context,
	resOut runtime.SingleOutport,
	fromMsg, toMsg runtime.OrderedMsg,
) bool {
	for data, toValue := fromMsg.Int(), toMsg.Int(); data > toValue; data-- {
		if !resOut.Send(ctx, messages.NewStreamDataMsg(messages.NewIntMsg(data)), fromMsg, toMsg) {
			return false
		}
	}

	return resOut.Send(ctx, messages.NewStreamCloseMsg(), fromMsg, toMsg)
}

func rangeOpenMsg(from, toValue int64) messages.UnionMsg {
	var dist uint64
	if from <= toValue {
		dist = uint64(toValue) - uint64(from)
	} else {
		dist = uint64(from) - uint64(toValue)
	}
	if dist > math.MaxInt64 {
		return messages.NewStreamOpenMsg()
	}
	return messages.NewStreamOpenWithSizeHintMsg(int64(dist))
}
