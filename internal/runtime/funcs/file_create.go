package funcs

import (
	"context"
	"fmt"
	"os"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type fileCreate struct{}

func (c fileCreate) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	filenameIn, err := rio.In.Single("filename")
	if err != nil {
		return nil, fmt.Errorf("resolve filename inport: %w", err)
	}

	resOut, err := rio.Out.Single("res")
	if err != nil {
		return nil, fmt.Errorf("resolve res outport: %w", err)
	}

	errOut, err := rio.Out.Single("err")
	if err != nil {
		return nil, fmt.Errorf("resolve err outport: %w", err)
	}

	return func(ctx context.Context) {
		handles := runtime.FileHandlesFromContext(ctx)
		for {
			nameMsg, received := filenameIn.Receive(ctx)
			if !received {
				return
			}

			if !c.handleFileMessage(ctx, handles, nameMsg, resOut, errOut) {
				return
			}
		}
	}, nil
}

func (c fileCreate) handleFileMessage(
	ctx context.Context,
	handles *runtime.FileHandles,
	nameMsg runtime.OrderedMsg,
	resOut runtime.SingleOutport,
	errOut runtime.SingleOutport,
) bool {
	// #nosec G304 -- filename is user-controlled by design.
	file, err := os.OpenFile(nameMsg.Str(), os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), nameMsg)
	}

	return storeAndSendFileHandle(ctx, handles, file, nameMsg, resOut, errOut)
}
