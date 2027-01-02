package funcs

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamZipMany struct{}

//nolint:cyclop,funlen,gocognit,gocyclo // Coordinated collection and emission across all streams form one operation.
func (streamZipMany) Create(
	runtimeIO runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	dataIn, err := runtimeIO.In.Array("data")
	if err != nil {
		return nil, fmt.Errorf("get data inport: %w", err)
	}

	resOut, err := singleOutport(runtimeIO, "res")
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		streamsCount := dataIn.Len()
		if streamsCount == 0 {
			return
		}

		for {
			type streamState struct {
				openMsg  runtime.OrderedMsg
				closeMsg runtime.OrderedMsg
				data     []runtime.OrderedMsg
			}

			states := make([]streamState, streamsCount)
			var aborted atomic.Bool

			var group sync.WaitGroup
			group.Add(streamsCount)

			for streamIdx := range streamsCount {
				idx := streamIdx

				go func() {
					defer group.Done()

					openMsg, ok := waitStreamOpen(ctx, &dataInSlot{arr: dataIn, idx: idx})
					if !ok {
						aborted.Store(true)
						return
					}

					collected := make([]runtime.OrderedMsg, 0, streamOpenHintCapacity(openMsg.Msg))

					for {
						msg, ok := dataIn.Receive(ctx, idx)
						if !ok {
							aborted.Store(true)
							return
						}

						switch {
						case messages.IsStreamData(msg.Msg):
							collected = append(collected, msg)
						case messages.IsStreamClose(msg.Msg):
							states[idx] = streamState{
								openMsg:  openMsg,
								closeMsg: msg,
								data:     collected,
							}
							return
						}
					}
				}()
			}

			group.Wait()

			if aborted.Load() {
				return
			}

			count := len(states[0].data)
			for streamIdx := 1; streamIdx < streamsCount; streamIdx++ {
				if l := len(states[streamIdx].data); l < count {
					count = l
				}
			}

			openCauses := make([]runtime.OrderedMsg, streamsCount)
			closeCauses := make([]runtime.OrderedMsg, streamsCount)
			for streamIdx := range streamsCount {
				openCauses[streamIdx] = states[streamIdx].openMsg
				closeCauses[streamIdx] = states[streamIdx].closeMsg
			}

			if !resOut.Send(ctx, messages.NewStreamOpenWithSizeHintMsg(int64(count)), openCauses...) {
				return
			}

			dataCauses := make([]runtime.OrderedMsg, streamsCount)
			for idx := range count {
				zipped := make([]messages.Msg, streamsCount)
				for streamIdx := range streamsCount {
					item := states[streamIdx].data[idx]
					zipped[streamIdx] = messages.StreamDataValue(item.Msg)
					dataCauses[streamIdx] = item
				}

				if !resOut.Send(ctx, messages.NewStreamDataMsg(messages.NewListMsg(zipped)), dataCauses...) {
					return
				}
			}

			if !resOut.Send(ctx, messages.NewStreamCloseMsg(), closeCauses...) {
				return
			}
		}
	}, nil
}

type dataInSlot struct {
	arr runtime.ArrayInport
	idx int
}

func (slot *dataInSlot) Receive(ctx context.Context) (runtime.OrderedMsg, bool) {
	return slot.arr.Receive(ctx, slot.idx)
}
