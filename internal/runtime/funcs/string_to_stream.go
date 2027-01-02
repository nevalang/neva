package funcs

import (
	"context"
	"unicode/utf8"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type stringToStream struct{}

//nolint:gocognit // Stream framing and rune emission belong to one state machine.
func (stringToStream) Create(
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
		for {
			dataMsg, ok := dataIn.Receive(ctx)
			if !ok {
				return
			}

			str := dataMsg.Str()
			// Ranging over a string splits it by Unicode code points (runes), not bytes.
			if !resOut.Send(ctx, messages.NewStreamOpenWithSizeHintMsg(int64(utf8.RuneCountInString(str))), dataMsg) {
				return
			}

			for _, runeValue := range str {
				if !resOut.Send(ctx, messages.NewStreamDataMsg(messages.NewStringMsg(string(runeValue))), dataMsg) {
					return
				}
			}

			if !resOut.Send(ctx, messages.NewStreamCloseMsg(), dataMsg) {
				return
			}
		}
	}, nil
}
