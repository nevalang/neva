package funcs

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type fileReadAllHandle struct {
	// stdin serves reads of the stdin handle so that cancellation can stop them.
	stdin *runtime.StdinReader
}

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

	data, err := c.readAll(ctx, handleID, file)
	if ctx.Err() != nil {
		return false
	}
	if err != nil {
		if !handleOut.Send(ctx, messages.NewIntMsg(handleID), fileMsg) {
			return false
		}
		return errOut.Send(ctx, errFromErr(err), fileMsg)
	}

	if !resOut.Send(ctx, messages.NewBytesMsg(data), fileMsg) {
		return false
	}

	return handleOut.Send(ctx, messages.NewIntMsg(handleID), fileMsg)
}

// readAll reads file to EOF. Stdin goes through the shared stdin reader so a
// cancelled run stops waiting; other files are read directly because their
// reads terminate on their own.
func (c fileReadAllHandle) readAll(ctx context.Context, handleID int64, file *os.File) ([]byte, error) {
	if handleID == runtime.StdinFileHandleID {
		return c.stdin.ReadAll(ctx) //nolint:wrapcheck // io errors keep their public text.
	}
	return io.ReadAll(file) //nolint:wrapcheck // io errors keep their public text.
}
