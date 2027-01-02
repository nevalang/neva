package funcs

import (
	"context"
	"fmt"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type fileWriteAllHandle struct{}

func (c fileWriteAllHandle) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	fileIn, err := rio.In.Single("file")
	if err != nil {
		return nil, fmt.Errorf("resolve file inport: %w", err)
	}

	dataIn, err := rio.In.Single("data")
	if err != nil {
		return nil, fmt.Errorf("resolve data inport: %w", err)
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
			fileMsg, dataMsg, received := receive2(ctx, fileIn, dataIn)
			if !received {
				return
			}

			if !c.handleFileMessage(ctx, handles, fileMsg, dataMsg, resOut, errOut) {
				return
			}
		}
	}, nil
}

// handleFileMessage writes one payload to one handle. It sends the handle on
// success or only the error on failure.
func (c fileWriteAllHandle) handleFileMessage(
	ctx context.Context,
	handles *runtime.FileHandles,
	fileMsg runtime.OrderedMsg,
	dataMsg runtime.OrderedMsg,
	resOut runtime.SingleOutport,
	errOut runtime.SingleOutport,
) bool {
	handleID, err := parseFileHandleID(fileMsg.Msg)
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), fileMsg, dataMsg)
	}

	file, err := handles.Get(handleID)
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), fileMsg, dataMsg)
	}

	if _, err := file.Write(dataMsg.Bytes()); err != nil {
		return errOut.Send(ctx, errFromErr(err), fileMsg, dataMsg)
	}

	return resOut.Send(ctx, messages.NewIntMsg(handleID), fileMsg, dataMsg)
}
