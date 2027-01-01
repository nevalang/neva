package funcs

import (
	"context"
	"os"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type writeAll struct{}

//nolint:gocognit // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (c writeAll) Create(rio runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	pathIn, err := rio.In.Single("path")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	contentIn, err := rio.In.Single("content")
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
			pathMsg, contentMsg, ok := receive2(ctx, pathIn, contentIn)
			if !ok {
				return
			}

			// #nosec G306 -- file is user-controlled output
			err := os.WriteFile(pathMsg.Str(), contentMsg.Bytes(), 0o644)
			if err != nil {
				if !errOut.Send(ctx, errFromErr(err), pathMsg, contentMsg) {
					return
				}
				continue
			}

			if !resOut.Send(ctx, emptyStruct(), pathMsg, contentMsg) {
				return
			}
		}
	}, nil
}
