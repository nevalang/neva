package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type ternarySelector struct{}

//nolint:gocognit,varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (p ternarySelector) Create(io runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	ifIn, err := io.In.Single("if")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	thenIn, err := io.In.Single("then")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	elseIn, err := io.In.Single("else")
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
			dataMsg, thenMsg, elseMsg, ok := receive3(ctx, ifIn, thenIn, elseIn)
			if !ok {
				return
			}

			selected := elseMsg
			if dataMsg.Bool() {
				selected = thenMsg
			}

			if !resOut.Send(ctx, selected.Msg, dataMsg, selected) {
				return
			}
		}
	}, nil
}
