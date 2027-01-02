package funcs

import (
	"context"
	"fmt"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

// scanln reads one line per signal through the shared stdin reader, so a node
// waiting for input returns when its run is cancelled.
type scanln struct {
	stdin *runtime.StdinReader
}

// Create resolves the ports of one Scanln node.
func (r scanln) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	sigIn, err := rio.In.Single("sig")
	if err != nil {
		return nil, fmt.Errorf("resolve sig inport: %w", err)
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
		for {
			sigMsg, ok := sigIn.Receive(ctx)
			if !ok {
				return
			}
			if !r.handleSignal(ctx, sigMsg, resOut, errOut) {
				return
			}
		}
	}, nil
}

// handleSignal reads one line for sigMsg and sends it or the read error. It
// returns false when the run is cancelled.
func (r scanln) handleSignal(
	ctx context.Context,
	sigMsg runtime.OrderedMsg,
	resOut runtime.SingleOutport,
	errOut runtime.SingleOutport,
) bool {
	input, err := r.scanLine(ctx)
	if ctx.Err() != nil {
		return false
	}
	if err != nil {
		return errOut.Send(ctx, errFromErr(err), sigMsg)
	}
	return resOut.Send(ctx, messages.NewStringMsg(input), sigMsg)
}

// scanLine reads one line and parses it like fmt.Scanln into a single string:
// one word, surrounded by optional spaces.
func (r scanln) scanLine(ctx context.Context) (string, error) {
	line, err := r.stdin.ReadLine(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // io.EOF and ctx errors keep their identity.
	}

	var input string
	if _, err := fmt.Sscanln(string(line), &input); err != nil {
		return "", err //nolint:wrapcheck // fmt scan errors are the public error text.
	}
	return input, nil
}
