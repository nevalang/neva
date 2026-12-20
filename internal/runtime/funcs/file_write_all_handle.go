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

	contentIn, err := rio.In.Single("content")
	if err != nil {
		return nil, fmt.Errorf("resolve content inport: %w", err)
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
			fileMsg, contentMsg, received := receive2(ctx, fileIn, contentIn)
			if !received {
				return
			}

			if !c.handleFileMessage(ctx, handles, fileMsg, contentMsg, resOut, errOut) {
				return
			}
		}
	}, nil
}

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
		if !resOut.Send(ctx, messages.NewIntMsg(handleID), fileMsg, dataMsg) {
			return false
		}
		return errOut.Send(ctx, errFromErr(err), fileMsg, dataMsg)
	}

	return resOut.Send(ctx, messages.NewIntMsg(handleID), fileMsg, dataMsg)
}
