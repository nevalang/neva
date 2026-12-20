package funcs

import (
	"context"

	"github.com/nevalang/neva/internal/runtime"
	"github.com/nevalang/neva/internal/runtime/messages"
)

type waitGroup struct{}

//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
func (g waitGroup) Create(io runtime.IO, _ messages.Msg) (func(ctx context.Context), error) {
	countIn, err := io.In.Single("count")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	sigIn, err := io.In.Single("sig")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	resOut, err := io.Out.Single("res")
	if err != nil {
		//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
		return nil, err
	}

	return g.Handle(countIn, sigIn, resOut), nil
}

func (waitGroup) Handle(
	countIn runtime.SingleInport,
	sigIn runtime.SingleInport,
	resOut runtime.SingleOutport,
) func(ctx context.Context) {
	return func(ctx context.Context) {
		for {
			//nolint:varnamelen // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
			n, ok := countIn.Receive(ctx)
			if !ok {
				return
			}

			causes := [2]runtime.OrderedMsg{n}
			causeCount := 1
			for range n.Int() {
				sigMsg, ok := sigIn.Receive(ctx)
				if !ok {
					return
				}
				causes[1] = sigMsg
				causeCount = 2
			}

			if !resOut.Send(ctx, emptyStruct(), causes[:causeCount]...) {
				return
			}
		}
	}
}
