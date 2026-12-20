package funcs

import (
	"context"
	"fmt"
	"io"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type fileReadAllHandle struct{}

func (c fileReadAllHandle) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	fileIn, err := rio.In.Single("file")
	if err != nil {
		return nil, fmt.Errorf("resolve file inport: %w", err)
	}

	resOut, err := rio.Out.Single("res")
	if err != nil {
		return nil, fmt.Errorf("resolve res outport: %w", err)
	}

	handleOut, err := rio.Out.Single("handle")
	if err != nil {
		return nil, fmt.Errorf("resolve handle outport: %w", err)
	}

	errOut, err := rio.Out.Single("err")
	if err != nil {
		return nil, fmt.Errorf("resolve err outport: %w", err)
	}

	return func(ctx context.Context) {
		handles := runtime.FileHandlesFromContext(ctx)
		for {
			fileMsg, received := fileIn.Receive(ctx)
			if !received {
				return
			}

			if !c.handleFileMessage(ctx, handles, fileMsg, resOut, handleOut, errOut) {
				return
			}
		}
	}, nil
}

// handleFileMessage reads one handle to completion. On success it sends the
// bytes and the handle; on failure it sends only the error.
func (c fileReadAllHandle) handleFileMessage(
	ctx context.Context,
	handles *runtime.FileHandles,
	fileMsg runtime.OrderedMsg,
	resOut runtime.SingleOutport,
	handleOut runtime.SingleOutport,
	errOut runtime.SingleOutport,
) bool {
	handleID, err := parseFileHandleID(fileMsg.Msg)
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), fileMsg)
	}

	file, err := handles.Get(handleID)
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), fileMsg)
	}

	data, err := io.ReadAll(file)
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), fileMsg)
	}

	if !resOut.Send(ctx, messages.NewBytesMsg(data), fileMsg) {
		return false
	}

	return handleOut.Send(ctx, messages.NewIntMsg(handleID), fileMsg)
}
