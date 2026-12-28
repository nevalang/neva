package funcs

import (
	"context"
	"fmt"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type scanln struct{}

// TODO add `:err` outport
//
//nolint:godoclint // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (r scanln) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) { //nolint:gocognit,lll // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	sigIn, err := rio.In.Single("sig")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	resOut, err := rio.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	errOut, err := rio.Out.Single("err")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			sigMsg, ok := sigIn.Receive(ctx)
			if !ok {
				return
			}

			var input string
			if _, err := fmt.Scanln(&input); err != nil {
				if !errOut.Send(ctx, errFromErr(err), sigMsg) {
					return
				}
				continue
			}

			if !resOut.Send(ctx, messages.NewStringMsg(input), sigMsg) {
				return
			}
		}
	}, nil
}
