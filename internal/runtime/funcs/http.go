package funcs

import (
	"context"
	"io"
	"net/http"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type httpGet struct{}

//nolint:cyclop,gocognit,gocyclo // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (httpGet) Create(funcIO runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	urlIn, err := funcIO.In.Single("url")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	resOut, err := funcIO.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	errOut, err := funcIO.Out.Single("err")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return func(ctx context.Context) {
		for {
			urlMsg, ok := urlIn.Receive(ctx)
			if !ok {
				return
			}

			// The request carries ctx, so cancellation aborts both the
			// connection and the body read below.
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlMsg.Str(), nil)
			if err != nil {
				if !errOut.Send(ctx, errFromErr(err), urlMsg) {
					return
				}
				continue
			}

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				// A request aborted by a stopping program is not a user-visible error.
				if ctx.Err() != nil {
					return
				}
				if !errOut.Send(ctx, errFromErr(err), urlMsg) {
					return
				}
				continue
			}

			body, err := io.ReadAll(resp.Body)
			closeErr := resp.Body.Close()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				if !errOut.Send(ctx, errFromErr(err), urlMsg) {
					return
				}
				continue
			}
			if closeErr != nil {
				if !errOut.Send(ctx, errFromErr(closeErr), urlMsg) {
					return
				}
				continue
			}

			if !resOut.Send(
				ctx,
				respMsg(resp.StatusCode, body),
				urlMsg,
			) {
				return
			}
		}
	}, nil
}

func respMsg(statusCode int, body []byte) messages.StructMsg {
	return messages.NewStructMsg([]messages.StructField{
		messages.NewStructField("body", messages.NewBytesMsg(body)),
		messages.NewStructField("statusCode", messages.NewIntMsg(int64(statusCode))),
	})
}
