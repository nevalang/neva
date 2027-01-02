package funcs

import (
	"context"
	"fmt"
	"math"
	"sync"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamProduct struct{}

//nolint:cyclop,funlen,gocognit,gocyclo // Collecting both stream lifecycles and emitting the product are one operation.
func (streamProduct) Create(
	runtimeIO runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	firstIn, err := runtimeIO.In.Single("first")
	if err != nil {
		return nil, fmt.Errorf("get first inport: %w", err)
	}

	secondIn, err := runtimeIO.In.Single("second")
	if err != nil {
		return nil, fmt.Errorf("get second inport: %w", err)
	}

	resOut, err := runtimeIO.Out.Single("res")
	if err != nil {
		return nil, fmt.Errorf("get res outport: %w", err)
	}

	// TODO: make sure it's not possible to do processing on the fly so we don't have to wait for both streams to complete
	return func(ctx context.Context) {
		for {
			var (
				firstOk, secondOk       bool
				firstOpen, firstClose   runtime.OrderedMsg
				secondOpen, secondClose runtime.OrderedMsg
				firstData               []runtime.OrderedMsg
				secondData              []runtime.OrderedMsg
			)

			var group sync.WaitGroup

			group.Go(func() {
				firstOpen, firstOk = waitStreamOpen(ctx, firstIn)
				if !firstOk {
					return
				}
				firstData = make([]runtime.OrderedMsg, 0, streamOpenHintCapacity(firstOpen.Msg))
			readFirst:
				for {
					firstOrdered, ok := firstIn.Receive(ctx)
					firstOk = ok
					if !firstOk {
						return
					}

					switch {
					case messages.IsStreamData(firstOrdered.Msg):
						firstData = append(firstData, firstOrdered)
					case messages.IsStreamClose(firstOrdered.Msg):
						firstClose = firstOrdered
						break readFirst
					}
				}
			})

			group.Go(func() {
				secondOpen, secondOk = waitStreamOpen(ctx, secondIn)
				if !secondOk {
					return
				}
				secondData = make([]runtime.OrderedMsg, 0, streamOpenHintCapacity(secondOpen.Msg))
			readSecond:
				for {
					secondOrdered, ok := secondIn.Receive(ctx)
					secondOk = ok
					if !secondOk {
						return
					}

					switch {
					case messages.IsStreamData(secondOrdered.Msg):
						secondData = append(secondData, secondOrdered)
					case messages.IsStreamClose(secondOrdered.Msg):
						secondClose = secondOrdered
						break readSecond
					}
				}
			})

			group.Wait()

			if !firstOk || !secondOk {
				return
			}

			if !resOut.Send(ctx, productOpenMsg(len(firstData), len(secondData)), firstOpen, secondOpen) {
				return
			}

			for _, firstOrdered := range firstData {
				firstVal := messages.StreamDataValue(firstOrdered.Msg)
				for _, secondOrdered := range secondData {
					if !resOut.Send(
						ctx,
						messages.NewStreamDataMsg(messages.NewStructMsg([]messages.StructField{
							messages.NewStructField("first", firstVal),
							messages.NewStructField("second", messages.StreamDataValue(secondOrdered.Msg)),
						})),
						firstOrdered,
						secondOrdered,
					) {
						return
					}
				}
			}

			if !resOut.Send(ctx, messages.NewStreamCloseMsg(), firstClose, secondClose) {
				return
			}
		}
	}, nil
}

func productOpenMsg(firstLen, secondLen int) messages.UnionMsg {
	if firstLen == 0 || secondLen == 0 {
		return messages.NewStreamOpenWithSizeHintMsg(0)
	}
	if int64(firstLen) > math.MaxInt64/int64(secondLen) {
		return messages.NewStreamOpenMsg()
	}
	return messages.NewStreamOpenWithSizeHintMsg(int64(firstLen) * int64(secondLen))
}
