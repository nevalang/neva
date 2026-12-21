package funcs

import (
	"context"
	"strings"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type stringJoin struct{}

func (stringJoin) Create(runtimeIO runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	dataIn, err := singleInport(runtimeIO, "data")
	if err != nil {
		return nil, err
	}

	sepIn, err := singleInport(runtimeIO, "sep")
	if err != nil {
		return nil, err
	}

	resOut, err := singleOutport(runtimeIO, "res")
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) {
		runStringJoin(ctx, dataIn, sepIn, resOut)
	}, nil
}

// joinedStream accumulates the items of one input stream.
type joinedStream struct {
	sep      string
	builder  strings.Builder
	hasItems bool
}

// add appends an item, preceded by the separator unless it is the first one.
// Tracking items instead of the builder length keeps leading empty items.
func (j *joinedStream) add(item string) {
	if j.hasItems {
		j.builder.WriteString(j.sep)
	}
	j.builder.WriteString(item)
	j.hasItems = true
}

func (j *joinedStream) reset() {
	j.builder.Reset()
	j.hasItems = false
}

// runStringJoin joins a stream<string> as it arrives. A stream reaches the data
// port as separate messages: Open, one Data per item, then Close. Each Data item
// is appended as soon as it is received; the joined string is sent on Close.
// One separator is taken per stream, together with its Open.
func runStringJoin(
	ctx context.Context,
	dataIn, sepIn runtime.SingleInport,
	resOut runtime.SingleOutport,
) {
	var (
		joined joinedStream
		hasSep bool
		// sep is the separator message of the current stream; with Close it
		// causes the joined string, like the Close frame of a collected list.
		sep runtime.OrderedMsg
	)

	for {
		var msg runtime.OrderedMsg
		if !hasSep {
			sepMsg, dataMsg, received := receive2(ctx, sepIn, dataIn)
			if !received {
				return
			}
			joined.sep = sepMsg.Str()
			sep = sepMsg
			hasSep = true
			msg = dataMsg
		} else {
			dataMsg, received := dataIn.Receive(ctx)
			if !received {
				return
			}
			msg = dataMsg
		}

		switch {
		case messages.IsStreamOpen(msg.Msg):
			joined.reset()
		case messages.IsStreamData(msg.Msg):
			joined.add(messages.StreamDataValue(msg.Msg).Str())
		case messages.IsStreamClose(msg.Msg):
			if !resOut.Send(ctx, messages.NewStringMsg(joined.builder.String()), sep, msg) {
				return
			}
			joined.reset()
			hasSep = false
		default:
			panic("strings_join: unexpected stream tag")
		}
	}
}
