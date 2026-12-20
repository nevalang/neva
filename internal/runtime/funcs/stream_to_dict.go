package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type streamToDict struct{}

func (streamToDict) Create(
	//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	io runtime.IO,
	_ messages.Msg,
) (func(ctx context.Context), error) {
	dataIn, err := io.In.Single("data")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	resOut, err := io.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		collectStreamDict(ctx, dataIn, resOut)
	}, nil
}

func collectStreamDict(ctx context.Context, dataIn runtime.SingleInport, resOut runtime.SingleOutport) {
	var dict map[string]messages.Msg

	for {
		dataMsg, ok := dataIn.Receive(ctx)
		if !ok {
			return
		}

		if messages.IsStreamOpen(dataMsg.Msg) {
			dict = nil
			continue
		}
		if dict == nil {
			dict = make(map[string]messages.Msg)
		}

		switch {
		case messages.IsStreamData(dataMsg.Msg):
			entryMsg := messages.StreamDataValue(dataMsg.Msg).Struct()
			key := messages.StructGetField(entryMsg, "key").Str()
			valueMsg := messages.StructGetField(entryMsg, "value")

			// Duplicate key policy: last message for the key wins.
			dict[key] = valueMsg
			continue
		case !messages.IsStreamClose(dataMsg.Msg):
			continue
		}

		if !resOut.Send(ctx, messages.NewDictMsg(dict)) {
			return
		}
		// A boxed dictionary retains the map; later frames need new storage.
		dict = nil
	}
}
